// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_apple/src/text_system.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/color.rs

package macos

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync"
	"unicode/utf16"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/gosuda/go-pui/internal/scene"
	"github.com/gosuda/go-pui/internal/text"
)

const (
	imageAlphaPremultipliedLast = 1
	imageAlphaOnly              = 7

	fontTraitItalic      = 1 << 0
	fontTraitColorGlyphs = 1 << 13

	paragraphTabStops           = 4
	paragraphDefaultTabInterval = 5

	invalidGlyph = 0xffff
)

type cfRange struct{ Location, Length int }

type paragraphSetting struct {
	spec  uint32
	size  uintptr
	value unsafe.Pointer
}

var (
	cfEqual   func(a, b objc.ID) bool
	cfHash    func(objc.ID) uint
	cfRelease func(objc.ID)

	ctLineCreate          func(attributed objc.ID) objc.ID
	ctLineGetGlyphRuns    func(line objc.ID) objc.ID
	ctLineGetBounds       func(line objc.ID, ascent, descent, leading *float64) float64
	ctRunGetAttributes    func(run objc.ID) objc.ID
	ctRunGetGlyphCount    func(run objc.ID) int
	ctRunGetGlyphs        func(run objc.ID, r cfRange, glyphs *uint16)
	ctRunGetPositions     func(run objc.ID, r cfRange, positions *point)
	ctRunGetStringIndices func(run objc.ID, r cfRange, indices *int)
	ctFontGetAscent       func(font objc.ID) float64
	ctFontGetDescent      func(font objc.ID) float64
	ctFontGetTraits       func(font objc.ID) uint32
	ctFontGetGlyphBounds  func(font objc.ID, orientation uint32, glyphs *uint16, rects *rect, count int) rect
	ctFontDrawGlyphs      func(font objc.ID, glyphs *uint16, positions *point, count uint, context uintptr)
	ctParagraphCreate     func(settings *paragraphSetting, count uint) objc.ID
	ctFontManagerRegister func(font objc.ID, nsErr *objc.ID) bool

	cgDataProviderCreate func(data objc.ID) objc.ID
	cgFontCreate         func(provider objc.ID) objc.ID

	cgColorSpaceCreateRGB     func() uintptr
	cgColorSpaceCreateGray    func() uintptr
	cgColorSpaceRelease       func(uintptr)
	cgBitmapContextCreate     func(data *byte, width, height, bits, bytesPerRow uint, space uintptr, info uint32) uintptr
	cgContextRelease          func(uintptr)
	cgContextTranslate        func(context uintptr, x, y float64)
	cgContextScale            func(context uintptr, x, y float64)
	cgContextSetGrayFill      func(context uintptr, gray, alpha float64)
	cgContextAllowAntialias   func(context uintptr, on bool)
	cgContextAntialias        func(context uintptr, on bool)
	cgContextAllowSubpixel    func(context uintptr, on bool)
	cgContextSubpixel         func(context uintptr, on bool)
	cgContextAllowQuantize    func(context uintptr, on bool)
	cgContextQuantize         func(context uintptr, on bool)
	cgContextSetSmoothing     func(context uintptr, on bool)
	fontAttribute, paragraphs objc.ID // attribute names
)

var loadCoreText = sync.OnceValue(func() error {
	const frameworks = "/System/Library/Frameworks/"
	for _, f := range []struct {
		path      string
		functions map[string]any
	}{
		{"CoreFoundation.framework/CoreFoundation", map[string]any{
			"CFEqual": &cfEqual, "CFHash": &cfHash, "CFRelease": &cfRelease,
		}},
		{"CoreText.framework/CoreText", map[string]any{
			"CTLineCreateWithAttributedString":  &ctLineCreate,
			"CTLineGetGlyphRuns":                &ctLineGetGlyphRuns,
			"CTLineGetTypographicBounds":        &ctLineGetBounds,
			"CTRunGetAttributes":                &ctRunGetAttributes,
			"CTRunGetGlyphCount":                &ctRunGetGlyphCount,
			"CTRunGetGlyphs":                    &ctRunGetGlyphs,
			"CTRunGetPositions":                 &ctRunGetPositions,
			"CTRunGetStringIndices":             &ctRunGetStringIndices,
			"CTFontGetAscent":                   &ctFontGetAscent,
			"CTFontGetDescent":                  &ctFontGetDescent,
			"CTFontGetSymbolicTraits":           &ctFontGetTraits,
			"CTFontGetBoundingRectsForGlyphs":   &ctFontGetGlyphBounds,
			"CTFontDrawGlyphs":                  &ctFontDrawGlyphs,
			"CTParagraphStyleCreate":            &ctParagraphCreate,
			"CTFontManagerRegisterGraphicsFont": &ctFontManagerRegister,
		}},
		{"CoreGraphics.framework/CoreGraphics", map[string]any{
			"CGDataProviderCreateWithCFData":             &cgDataProviderCreate,
			"CGFontCreateWithDataProvider":               &cgFontCreate,
			"CGColorSpaceCreateDeviceRGB":                &cgColorSpaceCreateRGB,
			"CGColorSpaceCreateDeviceGray":               &cgColorSpaceCreateGray,
			"CGColorSpaceRelease":                        &cgColorSpaceRelease,
			"CGBitmapContextCreate":                      &cgBitmapContextCreate,
			"CGContextRelease":                           &cgContextRelease,
			"CGContextTranslateCTM":                      &cgContextTranslate,
			"CGContextScaleCTM":                          &cgContextScale,
			"CGContextSetGrayFillColor":                  &cgContextSetGrayFill,
			"CGContextSetAllowsAntialiasing":             &cgContextAllowAntialias,
			"CGContextSetShouldAntialias":                &cgContextAntialias,
			"CGContextSetAllowsFontSubpixelPositioning":  &cgContextAllowSubpixel,
			"CGContextSetShouldSubpixelPositionFonts":    &cgContextSubpixel,
			"CGContextSetAllowsFontSubpixelQuantization": &cgContextAllowQuantize,
			"CGContextSetShouldSubpixelQuantizeFonts":    &cgContextQuantize,
			"CGContextSetShouldSmoothFonts":              &cgContextSetSmoothing,
		}},
	} {
		lib, err := purego.Dlopen(frameworks+f.path, purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		if err != nil {
			return fmt.Errorf("load %s: %w", f.path, err)
		}
		for name, fn := range f.functions {
			purego.RegisterLibFunc(fn, lib, name)
		}
	}
	// These are the values of kCTFontAttributeName and
	// kCTParagraphStyleAttributeName, which are also AppKit's names.
	fontAttribute = nsString("NSFont").Send(sel("retain"))
	paragraphs = nsString("NSParagraphStyle").Send(sel("retain"))
	return nil
})

type sizedFont struct {
	text.Font
	size float32
}

type loadedFont struct {
	native    objc.ID
	paragraph objc.ID // sets the distance between tabs
}

// TextSystem shapes and draws text with Core Text. Use it on one thread.
type TextSystem struct {
	requested map[sizedFont]loadedFont
	fonts     []objc.ID // by FontID
	ids       map[uint][]text.FontID
	smoothing bool
	atlas     *atlas // set when the text system belongs to an App
}

func NewTextSystem() (*TextSystem, error) {
	if err := loadAppKit(); err != nil {
		return nil, err
	}
	pool := class("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))
	if err := loadCoreText(); err != nil {
		return nil, err
	}
	setting := class("NSUserDefaults").Send(sel("standardUserDefaults")).
		Send(sel("objectForKey:"), nsString("AppleFontSmoothing"))
	number := setting != 0 && objc.Send[bool](setting, sel("isKindOfClass:"), class("NSNumber"))
	return &TextSystem{
		requested: map[sizedFont]loadedFont{},
		ids:       map[uint][]text.FontID{},
		// Only an explicit 0 turns smoothing off.
		smoothing: !number || objc.Send[int](setting, sel("integerValue")) != 0,
	}, nil
}

// Shape turns s, which must not contain line breaks, into glyphs. An unknown
// font family falls back to the system font. The changes are in text order, and
// do not affect the ascent and descent of the line.
func (t *TextSystem) Shape(s string, font text.Font, size float32, changes ...text.FontChange) *text.Line {
	pool := class("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))

	loaded := t.load(sizedFont{font, size})
	line := &text.Line{
		Ascent:  float32(ctFontGetAscent(loaded.native)),
		Descent: float32(ctFontGetDescent(loaded.native)),
	}
	if s == "" {
		return line
	}
	var fonts []nativeChange
	for _, c := range changes {
		fonts = append(fonts, nativeChange{c.Start, t.load(sizedFont{c.Font, size}).native})
	}
	native := newLine(s, loaded, fonts...)
	defer cfRelease(native)
	line.Width = float32(ctLineGetBounds(native, nil, nil, nil))

	// offsets maps UTF-16 indices to byte offsets.
	var offsets []int
	for i, r := range s {
		for range utf16.RuneLen(r) {
			offsets = append(offsets, i)
		}
	}
	runs := ctLineGetGlyphRuns(native)
	for i := range objc.Send[uint](runs, sel("count")) {
		run := runs.Send(sel("objectAtIndex:"), i)
		count := ctRunGetGlyphCount(run)
		if count == 0 {
			continue
		}
		ids, positions, indices := make([]uint16, count), make([]point, count), make([]int, count)
		ctRunGetGlyphs(run, cfRange{}, &ids[0])
		ctRunGetPositions(run, cfRange{}, &positions[0])
		ctRunGetStringIndices(run, cfRange{}, &indices[0])
		used := ctRunGetAttributes(run).Send(sel("objectForKey:"), fontAttribute)
		shaped := text.Run{Font: t.id(used), Color: ctFontGetTraits(used)&fontTraitColorGlyphs != 0}
		for j, id := range ids {
			if id == invalidGlyph {
				continue
			}
			shaped.Glyphs = append(shaped.Glyphs, text.Glyph{
				ID:    id,
				X:     float32(positions[j].X),
				Y:     -float32(positions[j].Y),
				Index: offsets[indices[j]],
			})
		}
		if len(shaped.Glyphs) > 0 {
			line.Runs = append(line.Runs, shaped)
		}
	}
	return line
}

type nativeChange struct {
	start int // byte offset
	font  objc.ID
}

// newLine returns a CTLine that the caller releases.
func newLine(s string, font loadedFont, changes ...nativeChange) objc.ID {
	units := utf16.Encode([]rune(s))
	native := class("NSString").Send(sel("alloc")).
		Send(sel("initWithCharacters:length:"), unsafe.Pointer(&units[0]), uint(len(units)))
	defer native.Send(sel("release"))
	attributes := class("NSMutableDictionary").Send(sel("dictionary"))
	attributes.Send(sel("setObject:forKey:"), font.native, fontAttribute)
	if font.paragraph != 0 {
		attributes.Send(sel("setObject:forKey:"), font.paragraph, paragraphs)
	}
	attributed := class("NSMutableAttributedString").Send(sel("alloc")).
		Send(sel("initWithString:attributes:"), native, attributes)
	defer attributed.Send(sel("release"))
	unit := 0
	for i, r := range s {
		for len(changes) > 0 && changes[0].start <= i {
			rest := nsRange{uint(unit), uint(len(units) - unit)}
			attributed.Send(sel("addAttribute:value:range:"), fontAttribute, changes[0].font, rest)
			changes = changes[1:]
		}
		unit += utf16.RuneLen(r)
	}
	return ctLineCreate(attributed)
}

func (t *TextSystem) load(key sizedFont) loadedFont {
	if font, ok := t.requested[key]; ok {
		return font
	}
	size, weight := float64(key.size), nativeWeight(key.Weight)
	system := class("NSFont").Send(sel("systemFontOfSize:weight:"), size, weight)
	// The first installed font is the main one, and the others are its fallbacks.
	var native objc.ID
	fallbacks := class("NSMutableArray").Send(sel("array"))
	for name := range strings.SplitSeq(key.Family, "\n") {
		descriptor := system.Send(sel("fontDescriptor"))
		if name != "" {
			descriptor = familyDescriptor(name, weight)
		}
		if native != 0 {
			fallbacks.Send(sel("addObject:"), descriptor)
		} else {
			native = class("NSFont").Send(sel("fontWithDescriptor:size:"), descriptor, size)
		}
	}
	if native == 0 {
		native = system
	}
	if key.Italic {
		traits := ctFontGetTraits(native) | fontTraitItalic
		descriptor := native.Send(sel("fontDescriptor")).Send(sel("fontDescriptorWithSymbolicTraits:"), traits)
		if italic := class("NSFont").Send(sel("fontWithDescriptor:size:"), descriptor, size); italic != 0 {
			native = italic
		}
	}
	features := featureSettings(key.Font)
	if objc.Send[uint](fallbacks, sel("count")) > 0 || features != 0 {
		attributes := class("NSMutableDictionary").Send(sel("dictionary"))
		attributes.Send(sel("setObject:forKey:"), fallbacks, nsString("NSCTFontCascadeListAttribute"))
		if features != 0 {
			attributes.Send(sel("setObject:forKey:"), features, nsString("NSCTFontFeatureSettingsAttribute"))
		}
		descriptor := native.Send(sel("fontDescriptor")).Send(sel("fontDescriptorByAddingAttributes:"), attributes)
		if font := class("NSFont").Send(sel("fontWithDescriptor:size:"), descriptor, size); font != 0 {
			native = font
		}
	}
	font := loadedFont{native: native.Send(sel("retain"))}
	font.paragraph = newParagraph(font)
	t.requested[key] = font
	return font
}

// featureSettings returns an array for a font descriptor, or 0 if there are no
// features.
func featureSettings(font text.Font) objc.ID {
	if font.Features == "" {
		return 0
	}
	settings := class("NSMutableArray").Send(sel("array"))
	font.EachFeature(func(tag string, value int) {
		setting := class("NSMutableDictionary").Send(sel("dictionary"))
		setting.Send(sel("setObject:forKey:"), nsString(tag), nsString("CTFeatureOpenTypeTag"))
		setting.Send(sel("setObject:forKey:"), class("NSNumber").Send(sel("numberWithInt:"), int32(value)), nsString("CTFeatureOpenTypeValue"))
		settings.Send(sel("addObject:"), setting)
	})
	return settings
}

func familyDescriptor(name string, weight float64) objc.ID {
	traits := class("NSDictionary").Send(sel("dictionaryWithObject:forKey:"),
		class("NSNumber").Send(sel("numberWithDouble:"), weight), nsString("NSCTFontWeightTrait"))
	attributes := class("NSMutableDictionary").Send(sel("dictionary"))
	attributes.Send(sel("setObject:forKey:"), nsString(name), nsString("NSFontFamilyAttribute"))
	attributes.Send(sel("setObject:forKey:"), traits, nsString("NSCTFontTraitsAttribute"))
	return class("NSFontDescriptor").Send(sel("fontDescriptorWithFontAttributes:"), attributes)
}

// newParagraph returns a style that puts a tab stop every four spaces.
func newParagraph(font loadedFont) objc.ID {
	space := newLine(" ", font)
	defer cfRelease(space)
	interval := 4 * ctLineGetBounds(space, nil, nil, nil)
	stops := class("NSArray").Send(sel("array"))
	var pinner runtime.Pinner
	defer pinner.Unpin()
	pinner.Pin(&interval)
	pinner.Pin(&stops)
	settings := []paragraphSetting{
		{paragraphTabStops, unsafe.Sizeof(stops), unsafe.Pointer(&stops)},
		{paragraphDefaultTabInterval, unsafe.Sizeof(interval), unsafe.Pointer(&interval)},
	}
	return ctParagraphCreate(&settings[0], uint(len(settings)))
}

// nativeWeight converts a CSS weight to the scale of NSFontWeight.
func nativeWeight(weight float32) float64 {
	weights := [...]float64{-0.8, -0.6, -0.4, 0, 0.23, 0.3, 0.4, 0.56, 0.62} // 100 to 900
	at := min(max(float64(weight)/100-1, 0), float64(len(weights)-1))
	low := int(at)
	high := min(low+1, len(weights)-1)
	return weights[low] + (weights[high]-weights[low])*(at-float64(low))
}

// id returns the FontID of native, which may be a fallback font.
func (t *TextSystem) id(native objc.ID) text.FontID {
	hash := cfHash(native)
	for _, id := range t.ids[hash] {
		if cfEqual(t.fonts[id], native) {
			return id
		}
	}
	id := text.FontID(len(t.fonts))
	t.fonts = append(t.fonts, native.Send(sel("retain")))
	t.ids[hash] = append(t.ids[hash], id)
	return id
}

// Dilation returns how much Core Graphics thickens glyphs of an sRGB color.
func (t *TextSystem) Dilation(r, g, b float32) uint8 {
	if !t.smoothing {
		return 0
	}
	luminance := 0.2126*r + 0.7152*g + 0.0722*b
	return uint8(min(max(math.Floor(float64(4*luminance)+0.5), 0), 4))
}

// Glyph returns the image of a glyph in the atlas, which is valid for one frame.
func (t *TextSystem) Glyph(p text.Raster) (scene.Tile, error) {
	if tile, ok := t.atlas.tiles[p]; ok {
		return tile, nil
	}
	bitmap, err := t.Rasterize(p)
	if err != nil {
		return scene.Tile{}, err
	}
	tile, err := t.atlas.add(bitmap, p.Color)
	if err != nil {
		return scene.Tile{}, err
	}
	t.atlas.tiles[p] = tile
	return tile, nil
}

// Rasterize draws a glyph. The bitmap is empty if the glyph has no outline.
func (t *TextSystem) Rasterize(p text.Raster) (text.Bitmap, error) {
	font, glyph, scale := t.fonts[p.Font], p.Glyph, float64(p.Scale)
	var bounds rect
	ctFontGetGlyphBounds(font, 0, &glyph, &bounds, 1)
	if bounds.Size.Width == 0 || bounds.Size.Height == 0 {
		return text.Bitmap{}, nil
	}
	// Core Text's y axis points up. Leave a pixel on each side for antialiasing.
	left := int(math.Floor(bounds.Origin.X*scale)) - 1
	top := int(math.Floor(-(bounds.Origin.Y+bounds.Size.Height)*scale)) - 1
	right := int(math.Ceil((bounds.Origin.X+bounds.Size.Width)*scale)) + 1
	bottom := int(math.Ceil(-bounds.Origin.Y*scale)) + 1
	if p.Shift > 0 {
		right++
	}
	b := text.Bitmap{X: left, Y: top, Width: right - left, Height: bottom - top}

	pixelSize, info := 1, uint32(imageAlphaOnly)
	newSpace := cgColorSpaceCreateGray
	if p.Color {
		pixelSize, info, newSpace = 4, imageAlphaPremultipliedLast, cgColorSpaceCreateRGB
	}
	b.Pixels = make([]byte, b.Width*b.Height*pixelSize)
	var pinner runtime.Pinner // the context keeps a pointer to the pixels
	defer pinner.Unpin()
	pinner.Pin(&b.Pixels[0])
	space := newSpace()
	defer cgColorSpaceRelease(space)
	context := cgBitmapContextCreate(&b.Pixels[0], uint(b.Width), uint(b.Height), 8, uint(b.Width*pixelSize), space, info)
	if context == 0 {
		return text.Bitmap{}, fmt.Errorf("Core Graphics could not create a %dx%d bitmap", b.Width, b.Height)
	}
	defer cgContextRelease(context)

	cgContextTranslate(context, float64(-left), float64(bottom))
	cgContextScale(context, scale, scale)
	cgContextAllowAntialias(context, true)
	cgContextAntialias(context, true)
	cgContextAllowSubpixel(context, true)
	cgContextSubpixel(context, true)
	cgContextAllowQuantize(context, false)
	cgContextQuantize(context, false)
	if p.Dilation > 0 {
		cgContextSetSmoothing(context, true)
	}
	cgContextSetGrayFill(context, float64(p.Dilation)/4, 1)
	origin := point{X: float64(p.Shift) / 4 / scale}
	ctFontDrawGlyphs(font, &glyph, &origin, 1, context)
	if p.Color {
		for i := 0; i < len(b.Pixels); i += 4 {
			toStraightBGRA(b.Pixels[i : i+4])
		}
	}
	return b, nil
}

// toStraightBGRA converts a pixel from RGBA with premultiplied alpha.
func toStraightBGRA(p []byte) {
	p[0], p[2] = p[2], p[0]
	if p[3] == 0 || p[3] == 255 {
		return
	}
	for i := range 3 {
		p[i] = byte(min(255, float32(p[i])*255/float32(p[3])+0.5))
	}
}
