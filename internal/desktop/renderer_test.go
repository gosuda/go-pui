//go:build linux || windows

package desktop

import (
	"fmt"
	"math"
	"os"
	"testing"
	"unsafe"

	"github.com/Zyko0/go-sdl3/sdl"

	"github.com/gosuda/go-pui/internal/scene"
)

const side = 100

type pixel struct{ R, G, B int }

var testDevice *sdl.GPUDevice

const scenarioEnv = "GOPUI_TEST_SCENARIO"

// TestMain runs one scenario if the environment names it, as Run works once per
// process. Otherwise it loads SDL for the tests of the renderer.
func TestMain(m *testing.M) {
	if name := os.Getenv(scenarioEnv); name != "" {
		if err := scenarios[name](); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	err := loadSDL()
	if err == nil {
		err = sdl.Init(sdl.INIT_VIDEO)
	}
	if err == nil {
		testDevice, err = sdl.CreateGPUDevice(shaderFormats, true, "")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := m.Run()
	testDevice.Destroy()
	sdl.Quit()
	os.Exit(code)
}

func newTestRenderer(t *testing.T) *renderer {
	t.Helper()
	r, err := newRenderer(testDevice, sdl.GPU_TEXTUREFORMAT_B8G8R8A8_UNORM)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.release)
	return r
}

// render draws s offscreen and returns a function that reads its pixels.
// Primitives without a content mask are not clipped.
func render(t *testing.T, s *scene.Scene) func(x, y int) pixel {
	t.Helper()
	return renderWith(t, newTestRenderer(t), s)
}

func renderWith(t *testing.T, r *renderer, s *scene.Scene) func(x, y int) pixel {
	t.Helper()
	data := renderBytes(t, r, false, s)
	return func(x, y int) pixel {
		p := data[(y*side+x)*4:]
		return pixel{int(p[2]), int(p[1]), int(p[0])}
	}
}

// renderBytes returns the pixels as blue, green, red and alpha.
func renderBytes(t *testing.T, r *renderer, transparent bool, s *scene.Scene) []byte {
	t.Helper()
	unclipped := scene.Rect{Width: side, Height: side}
	for i := range s.Quads {
		if s.Quads[i].ContentMask == (scene.Rect{}) {
			s.Quads[i].ContentMask = unclipped
		}
	}
	for i := range s.Shadows {
		if s.Shadows[i].ContentMask == (scene.Rect{}) {
			s.Shadows[i].ContentMask = unclipped
		}
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	texture, err := r.device.CreateTexture(&sdl.GPUTextureCreateInfo{
		Format: sdl.GPU_TEXTUREFORMAT_B8G8R8A8_UNORM, Usage: sdl.GPU_TEXTUREUSAGE_COLOR_TARGET,
		Width: side, Height: side, LayerCountOrDepth: 1, NumLevels: 1,
	})
	check(err)
	defer r.device.ReleaseTexture(texture)
	result, err := r.device.CreateTransferBuffer(&sdl.GPUTransferBufferCreateInfo{Usage: sdl.GPU_TRANSFERBUFFERUSAGE_DOWNLOAD, Size: side * side * 4})
	check(err)
	defer r.device.ReleaseTransferBuffer(result)
	commands, err := r.device.AcquireCommandBuffer()
	check(err)
	check(r.encode(commands, texture, side, side, transparent, s))
	pass := commands.BeginCopyPass()
	pass.DownloadFromGPUTexture(&sdl.GPUTextureRegion{Texture: texture, W: side, H: side, D: 1}, &sdl.GPUTextureTransferInfo{TransferBuffer: result})
	pass.End()
	check(commands.Submit())
	check(r.device.WaitForIdle())
	address, err := r.device.MapTransferBuffer(result, false)
	check(err)
	data := append([]byte(nil), unsafe.Slice(*(**byte)(unsafe.Pointer(&address)), side*side*4)...)
	r.device.UnmapTransferBuffer(result)
	return data
}

func TestTransparentBackground(t *testing.T) {
	r := newTestRenderer(t)
	for _, transparent := range []bool{false, true} {
		var s scene.Scene
		s.AddQuad(scene.Quad{Bounds: scene.Rect{Width: side / 2, Height: side}, Background: scene.Color{R: 1, A: 0.5}})
		data := renderBytes(t, r, transparent, &s)
		at := func(x int) [4]int {
			p := data[(side/2*side+x)*4:]
			return [4]int{int(p[2]), int(p[1]), int(p[0]), int(p[3])}
		}
		half, empty := [4]int{128, 0, 0, 255}, [4]int{0, 0, 0, 255}
		if transparent { // the colors are premultiplied
			half[3], empty[3] = 128, 0
		}
		got := at(side / 4)
		for i := range got {
			if d := got[i] - half[i]; d < -1 || d > 1 {
				t.Errorf("transparent %v: half covered pixel %v, want %v", transparent, got, half)
				break
			}
		}
		if got := at(side * 3 / 4); got != empty {
			t.Errorf("transparent %v: empty pixel %v, want %v", transparent, got, empty)
		}
	}
}

func expect(t *testing.T, at func(x, y int) pixel, x, y int, want pixel) {
	t.Helper()
	got := at(x, y)
	for _, d := range []int{got.R - want.R, got.G - want.G, got.B - want.B} {
		if d < -1 || d > 1 {
			t.Errorf("pixel (%d,%d) = %v, want %v", x, y, got, want)
			return
		}
	}
}

var (
	red   = scene.Color{R: 1, A: 1}
	green = scene.Color{G: 1, A: 1}
	white = scene.Color{R: 1, G: 1, B: 1, A: 1}
	black = pixel{}
)

func TestQuadEdgesAndBorders(t *testing.T) {
	var s scene.Scene
	s.AddQuad(scene.Quad{
		Bounds:       scene.Rect{X: 10, Y: 20, Width: 60, Height: 40},
		BorderWidths: scene.Edges{Top: 1, Right: 2, Bottom: 3, Left: 4},
		Background:   red,
		BorderColor:  green,
	})
	at := render(t, &s)
	r, g := pixel{R: 255}, pixel{G: 255}
	for _, c := range []struct {
		x, y int
		want pixel
	}{
		{9, 40, black}, {10, 40, g}, {13, 40, g}, {14, 40, r}, // left
		{67, 40, r}, {68, 40, g}, {69, 40, g}, {70, 40, black}, // right
		{40, 19, black}, {40, 20, g}, {40, 21, r}, // top
		{40, 56, r}, {40, 57, g}, {40, 59, g}, {40, 60, black}, // bottom
	} {
		expect(t, at, c.x, c.y, c.want)
	}
}

func TestDashedBorders(t *testing.T) {
	var s scene.Scene
	// Periods are 12 pixels long, and fit without changes to the gaps.
	s.AddDashedQuad(scene.Quad{
		Bounds:       scene.Rect{X: 10, Y: 10, Width: 80, Height: 56},
		BorderWidths: scene.Edges{Top: 4, Right: 4, Bottom: 4, Left: 4},
		Background:   red,
		BorderColor:  green,
	})
	at := render(t, &s)
	r, g := pixel{R: 255}, pixel{G: 255}
	for i := range 80 {
		want := g
		if i%12 >= 8 {
			want = r
		}
		expect(t, at, 10+i, 11, want)
		expect(t, at, 10+i, 64, want)
		if i < 56 {
			expect(t, at, 11, 10+i, want)
			expect(t, at, 88, 10+i, want)
		}
	}
	expect(t, at, 50, 40, r)

	// One side only, and a side too short for a gap.
	s = scene.Scene{}
	s.AddDashedQuad(scene.Quad{Bounds: scene.Rect{X: 10, Y: 10, Width: 60, Height: 56}, BorderWidths: scene.Edges{Left: 4}, Background: red, BorderColor: green})
	s.AddDashedQuad(scene.Quad{Bounds: scene.Rect{X: 80, Y: 10, Width: 14, Height: 56}, BorderWidths: scene.Edges{Top: 4}, Background: red, BorderColor: green})
	at = render(t, &s)
	for i := range 4 {
		expect(t, at, 10+i, 10, g)
		expect(t, at, 10+i, 65, g)
		expect(t, at, 10+i, 20, r)
	}
	for i := range 14 {
		expect(t, at, 80+i, 11, g)
	}

	// A gap of 4.33 pixels ends within a pixel.
	s = scene.Scene{}
	s.AddDashedQuad(scene.Quad{Bounds: scene.Rect{X: 10, Y: 10, Width: 82, Height: 56}, BorderWidths: scene.Edges{Top: 4}, Background: red, BorderColor: green})
	// These are too small for a gap.
	s.AddDashedQuad(scene.Quad{Bounds: scene.Rect{X: 10, Y: 70, Width: 8, Height: 20}, BorderWidths: scene.Edges{Top: 4}, Background: red, BorderColor: green})
	s.AddDashedQuad(scene.Quad{
		Bounds:       scene.Rect{X: 30, Y: 70, Width: 10, Height: 10},
		CornerRadii:  scene.Corners{TopLeft: 2, TopRight: 2, BottomRight: 2, BottomLeft: 2},
		BorderWidths: scene.Edges{Top: 20, Right: 20, Bottom: 20, Left: 20},
		Background:   red,
		BorderColor:  green,
	})
	at = render(t, &s)
	expect(t, at, 21, 11, r)
	expect(t, at, 22, 11, pixel{R: 85, G: 170})
	expect(t, at, 23, 11, g)
	for i := range 8 {
		expect(t, at, 10+i, 71, g)
		expect(t, at, 31+i, 71+i, g)
	}
}

// TestDashesRunAroundRoundedCorners follows the border clockwise from the left
// end of the top side.
func TestDashesRunAroundRoundedCorners(t *testing.T) {
	const x, y, width, height = 10, 10, 80, 70
	radii := [4]float64{14, 18, 22, 10} // at the end of the top, right, bottom and left side
	for _, widths := range [][4]float64{{3, 4, 5, 6}, {6, 5, 4, 3}, {3, 4, 5, 0}, {0, 5, 4, 3}} {
		var s scene.Scene
		s.AddDashedQuad(scene.Quad{
			Bounds:       scene.Rect{X: x, Y: y, Width: width, Height: height},
			CornerRadii:  scene.Corners{TopLeft: float32(radii[3]), TopRight: float32(radii[0]), BottomRight: float32(radii[1]), BottomLeft: float32(radii[2])},
			BorderWidths: scene.Edges{Top: float32(widths[0]), Right: float32(widths[1]), Bottom: float32(widths[2]), Left: float32(widths[3])},
			Background:   red,
			BorderColor:  green,
		})
		at := render(t, &s)

		// Lengths are in pixels, and widths are those of the dashes.
		type segment struct {
			length, width float64
			at            func(distance float64) (x, y float64)
			skip          bool
		}
		var segments []segment
		ends := [4][2]float64{{x + width, y}, {x + width, y + height}, {x, y + height}, {x, y}}
		const depth = 1.5
		for i := range 4 {
			sin, cos := math.Sincos(float64(i) * math.Pi / 2) // the direction of the side
			before, after, next := radii[(i+3)%4], radii[i], widths[(i+1)%4]
			whole := width*math.Abs(cos) + height*math.Abs(sin)
			end := ends[i]
			segments = append(segments, segment{whole - before - after, widths[i], func(d float64) (float64, float64) {
				back := whole - before - d
				return end[0] - cos*back - sin*depth, end[1] - sin*back + cos*depth
			}, widths[i] == 0})
			centerX, centerY := end[0]-cos*after-sin*after, end[1]-sin*after+cos*after
			segments = append(segments, segment{after * math.Pi / 2, max(widths[i], next), func(d float64) (float64, float64) {
				sin, cos := math.Sincos(float64(i)*math.Pi/2 - math.Pi/2 + d/after)
				return centerX + cos*(after-depth), centerY + sin*(after-depth)
			}, widths[i] == 0 || next == 0})
		}
		periods := 0.0
		for _, s := range segments {
			if s.width > 0 {
				periods += s.length / (3 * s.width)
			}
		}
		period, start, checked := periods/math.Floor(periods), 0.0, [2]int{}
		for _, s := range segments {
			if s.width == 0 {
				continue
			}
			for d := 2.0; d < s.length-2 && !s.skip; d++ {
				position := math.Mod(start+d/(3*s.width), period)
				// Skip pixels close to the end of a dash.
				if min(position, math.Abs(position-2./3), period-position)*3*s.width < 1.5 {
					continue
				}
				want, kind := pixel{G: 255}, 0
				if position > 2./3 {
					want, kind = pixel{R: 255}, 1
				}
				px, py := s.at(d)
				expect(t, at, int(px), int(py), want)
				checked[kind]++
			}
			start += s.length / (3 * s.width)
		}
		if checked[0] < 40 || checked[1] < 5 {
			t.Errorf("widths %v: only checked %v pixels", widths, checked)
		}
	}
}

func TestQuadCornersAreIndependent(t *testing.T) {
	var s scene.Scene
	s.AddQuad(scene.Quad{
		Bounds:       scene.Rect{X: 10, Y: 10, Width: 80, Height: 80},
		CornerRadii:  scene.Corners{TopLeft: 30, BottomRight: 30},
		BorderWidths: scene.Edges{Top: 5, Right: 5, Bottom: 5, Left: 5},
		Background:   red,
		BorderColor:  green,
	})
	at := render(t, &s)
	expect(t, at, 12, 12, black)
	expect(t, at, 87, 87, black)
	expect(t, at, 87, 12, pixel{G: 255})
	expect(t, at, 12, 87, pixel{G: 255})
	// On the diagonal, the top left arc spans 18.8 to 22.3 from the origin.
	expect(t, at, 20, 20, pixel{G: 255})
	expect(t, at, 25, 25, pixel{R: 255})
}

func TestPaintOrderAndBlending(t *testing.T) {
	var s scene.Scene
	bounds := scene.Rect{Width: side, Height: side}
	half := scene.Rect{Width: side / 2, Height: side}
	s.AddQuad(scene.Quad{Bounds: bounds, Background: red})
	s.AddShadow(scene.Shadow{Bounds: bounds, Color: green})
	s.AddQuad(scene.Quad{Bounds: half, Background: scene.Color{B: 1, A: 0.5}})
	at := render(t, &s)
	expect(t, at, 75, 50, pixel{G: 255})
	expect(t, at, 25, 50, pixel{G: 128, B: 128})
}

func TestWave(t *testing.T) {
	var s scene.Scene
	all := scene.Rect{Width: side, Height: side}
	// A period is 90 pixels, and the middle of the line moves by 8.
	s.AddWave(scene.Wave{Bounds: scene.Rect{X: 5, Y: 35, Width: 90, Height: 30}, Color: red, Thickness: 4, ContentMask: all})
	s.AddWave(scene.Wave{Bounds: scene.Rect{X: 5, Width: 90, Height: 30}, Color: green, Thickness: 4,
		ContentMask: scene.Rect{X: 50, Width: 50, Height: side}})
	at := render(t, &s)
	r, g := pixel{R: 255}, pixel{G: 255}
	for _, c := range []struct {
		x, y int
		want pixel
	}{
		{4, 50, black}, {5, 50, r}, {94, 50, r}, {95, 50, black}, // ends
		{27, 55, black}, {27, 56, r}, {27, 59, r}, {27, 60, black}, // lowest point
		{72, 39, black}, {72, 40, r}, {72, 43, r}, {72, 44, black}, // highest point
		{49, 44, black}, {49, 49, r}, {50, 50, r}, {50, 55, black}, // middle
		{72, 7, g}, {27, 23, black}, // clipped
		{50, 47, pixel{R: 143}}, // as thick on the slope as elsewhere
	} {
		expect(t, at, c.x, c.y, c.want)
	}
}

func TestGradient(t *testing.T) {
	all := scene.Rect{Width: side, Height: side}
	across := func(g scene.Gradient) scene.Gradient {
		g.Bounds, g.AxisX = all, 1./side
		if g.ContentMask == (scene.Rect{}) {
			g.ContentMask = all
		}
		return g
	}
	var s scene.Scene
	s.AddGradient(across(scene.Gradient{From: red, To: green}))
	at := render(t, &s)
	for x := range side {
		share := (float64(x) + 0.5) / side
		expect(t, at, x, x, pixel{R: int(math.Round(255 * (1 - share))), G: int(math.Round(255 * share))})
	}

	// The color runs along both axes and stays the same past the ends.
	s = scene.Scene{}
	s.AddGradient(scene.Gradient{Bounds: scene.Rect{X: 10, Y: 20, Width: 80, Height: 40}, From: red, To: green, ContentMask: all,
		AxisX: 1. / 80, AxisY: 1. / 40, Offset: -0.5})
	at = render(t, &s)
	r, g := pixel{R: 255}, pixel{G: 255}
	expect(t, at, 10, 20, r)
	expect(t, at, 29, 29, r)
	expect(t, at, 89, 59, g)
	expect(t, at, 70, 50, g)
	expect(t, at, 9, 40, black)
	expect(t, at, 50, 60, black)
	expect(t, at, 50, 40, pixel{R: 122, G: 133})

	// A transparent end does not tint the other color.
	s = scene.Scene{}
	s.AddQuad(scene.Quad{Bounds: all, Background: white})
	s.AddGradient(across(scene.Gradient{From: red}))
	at = render(t, &s)
	expect(t, at, 25, 50, pixel{255, 65, 65})
	expect(t, at, 75, 50, pixel{255, 193, 193})

	// Halfway between black and white, the lightness is 0.5.
	s = scene.Scene{}
	s.AddGradient(across(scene.Gradient{From: scene.Color{A: 1}, To: scene.Color{R: 1, A: 1}, Oklab: 1}))
	at = render(t, &s)
	expect(t, at, 50, 50, pixel{100, 100, 100})
	expect(t, at, 99, 50, pixel{254, 254, 254})

	// Corners and the mask cut it off.
	s = scene.Scene{}
	s.AddGradient(across(scene.Gradient{From: red, To: red, CornerRadii: scene.Corners{TopLeft: 30},
		ContentMask: scene.Rect{Width: 60, Height: side}}))
	at = render(t, &s)
	expect(t, at, 5, 5, black)
	expect(t, at, 5, 94, r)
	expect(t, at, 59, 5, r)
	expect(t, at, 60, 5, black)

	// Colors within the range stay the same past the ends too.
	s = scene.Scene{}
	s.AddGradient(scene.Gradient{Bounds: all, From: scene.Color{R: 0.4, A: 1}, To: scene.Color{R: 0.6, A: 1}, ContentMask: all,
		AxisX: 1. / 20, Offset: -2})
	at = render(t, &s)
	expect(t, at, 5, 50, pixel{R: 102})
	expect(t, at, 95, 50, pixel{R: 153})
}

// TestGradientDither checks that colors and alpha between two steps of the
// screen become a pattern of both.
func TestGradientDither(t *testing.T) {
	all := scene.Rect{Width: side, Height: side}
	for name, c := range map[string]struct {
		below, color scene.Color
		low          int
	}{
		"color": {scene.Color{A: 1}, scene.Color{R: 100.5 / 255, A: 1}, 100},
		"alpha": {white, scene.Color{A: 1 - 127.2/255}, 127},
	} {
		var s scene.Scene
		s.AddQuad(scene.Quad{Bounds: all, Background: c.below})
		s.AddGradient(scene.Gradient{Bounds: all, From: c.color, To: c.color, ContentMask: all})
		at := render(t, &s)
		counts := map[int]int{}
		for y := range side {
			for x := range side {
				counts[at(x, y).R]++
			}
		}
		if len(counts) != 2 || counts[c.low] < 1000 || counts[c.low+1] < 1000 {
			t.Errorf("%s: pixels by value %v, want both %d and %d", name, counts, c.low, c.low+1)
		}
	}
}

func TestShadowBlur(t *testing.T) {
	var s scene.Scene
	s.AddShadow(scene.Shadow{Bounds: scene.Rect{X: 30, Y: 30, Width: 40, Height: 40}, Color: white, BlurRadius: 5})
	at := render(t, &s)
	if c := at(50, 50).R; c < 250 {
		t.Errorf("center = %d, want nearly opaque", c)
	}
	// A Gaussian blur is half strength at a straight edge.
	if edge := (at(29, 50).R + at(30, 50).R) / 2; edge < 118 || edge > 138 {
		t.Errorf("edge = %d, want about 128", edge)
	}
	for x := 16; x < 50; x++ {
		if at(x, 50).R < at(x-1, 50).R {
			t.Errorf("brightness falls towards the center at x=%d", x)
		}
		if d := at(x, 50).R - at(side-1-x, 50).R; d < -1 || d > 1 {
			t.Errorf("shadow is not symmetric at x=%d", x)
		}
	}
	expect(t, at, 14, 50, black)
}

func TestInsetShadow(t *testing.T) {
	all := scene.Rect{Width: side, Height: side}
	bounds := scene.Rect{X: 10, Y: 10, Width: 80, Height: 80}
	var s scene.Scene
	s.AddInsetShadow(scene.InsetShadow{Bounds: bounds, CornerRadii: scene.Corners{BottomLeft: 30},
		Hole: scene.Rect{X: 15, Y: 25, Width: 70, Height: 70}, HoleRadii: scene.Corners{TopRight: 20}, Color: red, ContentMask: all})
	at := render(t, &s)
	r := pixel{R: 255}
	for _, c := range []struct {
		x, y int
		want pixel
	}{
		{9, 50, black}, {10, 50, r}, {14, 50, r}, {15, 50, black}, // left
		{84, 50, black}, {85, 50, r}, {89, 50, r}, {90, 50, black}, // right
		{50, 9, black}, {50, 10, r}, {50, 24, r}, {50, 25, black}, // top
		{50, 89, black}, {50, 90, black}, // the hole reaches past the bottom
		{83, 26, r}, {16, 26, black}, // corners of the hole
		{11, 88, black}, {88, 88, r}, // corners of the shape
	} {
		expect(t, at, c.x, c.y, c.want)
	}

	// Nothing is left at the corners of a hole that covers the shape.
	round := scene.Corners{TopLeft: 30, TopRight: 30, BottomRight: 30, BottomLeft: 30}
	s = scene.Scene{}
	s.AddInsetShadow(scene.InsetShadow{Bounds: bounds, CornerRadii: round, Hole: bounds, HoleRadii: round, Color: red, ContentMask: all})
	at = render(t, &s)
	for y := range side {
		for x := range side {
			expect(t, at, x, y, black)
		}
	}

	// The blur is half strength at the edge and stays inside the shape and the mask.
	s = scene.Scene{}
	s.AddInsetShadow(scene.InsetShadow{Bounds: bounds, Hole: bounds, Color: white, BlurRadius: 5,
		ContentMask: scene.Rect{Width: side, Height: 60}})
	at = render(t, &s)
	expect(t, at, 9, 50, black)
	if edge := at(10, 50).R; edge < 107 || edge > 128 {
		t.Errorf("edge = %d, want a little less than 128", edge)
	}
	for x := 11; x < 50; x++ {
		if at(x, 50).R > at(x-1, 50).R {
			t.Errorf("brightness grows towards the center at x=%d", x)
		}
	}
	expect(t, at, 50, 50, black)
	if at(10, 59).R == 0 {
		t.Error("nothing is drawn at the end of the mask")
	}
	expect(t, at, 10, 60, black)

	// Rounded corners cut off a blurred shadow too.
	s = scene.Scene{}
	s.AddInsetShadow(scene.InsetShadow{Bounds: bounds, CornerRadii: round, Hole: bounds, HoleRadii: round, Color: white, BlurRadius: 5, ContentMask: all})
	at = render(t, &s)
	expect(t, at, 12, 12, black)
	if at(11, 50).R == 0 {
		t.Error("nothing is drawn at the edge of a rounded shape")
	}
}

func TestEmptyScene(t *testing.T) {
	expect(t, render(t, &scene.Scene{}), 50, 50, black)
}

func TestContentMaskClips(t *testing.T) {
	var s scene.Scene
	mask := scene.Rect{X: 20, Y: 30, Width: 30, Height: 20}
	s.AddQuad(scene.Quad{Bounds: scene.Rect{X: 10, Y: 10, Width: 80, Height: 80}, Background: red, ContentMask: mask})
	at := render(t, &s)
	for _, p := range [][2]int{{20, 30}, {49, 49}} {
		expect(t, at, p[0], p[1], pixel{R: 255})
	}
	for _, p := range [][2]int{{19, 30}, {20, 29}, {50, 49}, {49, 50}} {
		expect(t, at, p[0], p[1], black)
	}

	s = scene.Scene{}
	s.AddShadow(scene.Shadow{Bounds: scene.Rect{X: 30, Y: 30, Width: 40, Height: 40}, Color: white, BlurRadius: 4,
		ContentMask: scene.Rect{X: 50, Width: 50, Height: 100}})
	at = render(t, &s)
	expect(t, at, 49, 50, black)
	expect(t, at, 50, 50, pixel{255, 255, 255})
}

func TestBuffersAreReused(t *testing.T) {
	r := newTestRenderer(t)
	for _, count := range []int{1, 3, 1000, 2} {
		var s scene.Scene
		for range count - 1 {
			s.AddQuad(scene.Quad{Bounds: scene.Rect{Width: side, Height: side}, Background: red})
		}
		s.AddQuad(scene.Quad{Bounds: scene.Rect{Width: 50, Height: side}, Background: green})
		at := renderWith(t, r, &s)
		expect(t, at, 25, 50, pixel{G: 255})
		if count > 1 {
			expect(t, at, 75, 50, pixel{R: 255})
		} else {
			expect(t, at, 75, 50, black)
		}
	}
}
