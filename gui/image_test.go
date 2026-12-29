package gui

import (
	"image"
	"image/color"
	"slices"
	"testing"

	"github.com/gosuda/go-pui/internal/scene"
)

func testImage(width, height int) *Image {
	return NewImage(image.NewNRGBA(image.Rect(0, 0, width, height)))
}

func paintImages(root Element) []scene.Image {
	var s scene.Scene
	newCanvas(&s, Size{100, 100}, 2, fakeText{}).paintElement(nil, root)
	return s.Images
}

func TestNewImage(t *testing.T) {
	m := image.NewNRGBA(image.Rect(5, 5, 8, 8))
	m.Set(6, 6, color.NRGBA{200, 100, 0, 255})
	m.Set(7, 6, color.NRGBA{200, 100, 0, 128})
	i := NewImage(m.SubImage(image.Rect(6, 6, 8, 7)))
	if w, h := i.Size(); w != 2 || h != 1 {
		t.Errorf("size = %d, %d, want 2, 1", w, h)
	}
	if want := []byte{200, 100, 0, 255, 100, 50, 0, 128}; !slices.Equal(i.texture.Pixels, want) {
		t.Errorf("pixels = %v, want %v", i.texture.Pixels, want)
	}
}

func TestImgSize(t *testing.T) {
	i := testImage(20, 10)
	for _, tt := range []struct {
		name          string
		img           *DivElement
		width, height float32 // of the box
	}{
		{"own size", Img(i), 20, 10},
		{"width", Img(i).W(Px(40)), 40, 20},
		{"height", Img(i).H(Px(30)), 60, 30},
		{"both, for a tall image", Img(testImage(10, 40)).Size(Px(30)), 30, 30},
		{"limited width", Img(i).MaxW(Px(10)), 10, 5},
		{"part of the width", Img(i).W(Relative(0.5)), 50, 25},
		{"part of the height", Img(i).H(Relative(0.4)), 80, 40},
		{"both", Img(i).W(Px(30)).H(Px(40)), 30, 40},
		{"ratio", Img(i).W(Px(30)).AspectRatio(1), 30, 30},
		{"auto", Img(i).W(Auto()).H(Px(30)), 60, 30},
		{"empty", Img(testImage(0, 3)).W(Px(30)).H(Px(5)), 30, 5},
	} {
		var got Bounds
		tt.img.FlexNone().Child(PaintFunc(func(_ *Canvas, b Bounds) { got = b }))
		var s scene.Scene
		newCanvas(&s, Size{100, 100}, 2, fakeText{}).paintElement(nil, Div().Flex().ItemsStart().SizeFull().Child(tt.img))
		if want := (Size{Pixels(tt.width), Pixels(tt.height)}); got.Size != want {
			t.Errorf("%s: %v, want %v", tt.name, got.Size, want)
		}
	}
}

func TestImgIsNotStretchedByItsParent(t *testing.T) {
	want := scene.Rect{Width: 80, Height: 40}
	for name, root := range map[string]*DivElement{
		"row":    Div().Flex().SizeFull().Child(Img(testImage(20, 10)).W(Px(40)).ObjectFit(FitFill)),
		"column": Div().Flex().FlexCol().SizeFull().Child(Img(testImage(20, 10)).H(Px(20)).ObjectFit(FitFill)),
	} {
		if got := paintImages(root); len(got) != 1 || got[0].Bounds != want {
			t.Errorf("%s: images = %v, want one at %v", name, got, want)
		}
	}
}

func TestObjectFit(t *testing.T) {
	whole := scene.Rect{Width: 1, Height: 1}
	small, large := testImage(20, 10), testImage(80, 160)
	for _, tt := range []struct {
		name           string
		image          *Image
		fit            ObjectFit
		bounds, source scene.Rect // bounds in device pixels
	}{
		{"contain", small, FitContain, scene.Rect{Y: 20, Width: 80, Height: 40}, whole},
		{"contain tall", large, FitContain, scene.Rect{X: 20, Width: 40, Height: 80}, whole},
		{"cover", small, FitCover, scene.Rect{Width: 80, Height: 80}, scene.Rect{X: 0.25, Width: 0.5, Height: 1}},
		{"cover tall", large, FitCover, scene.Rect{Width: 80, Height: 80}, scene.Rect{Y: 0.25, Width: 1, Height: 0.5}},
		{"fill", small, FitFill, scene.Rect{Width: 80, Height: 80}, whole},
		{"scale down small", small, FitScaleDown, scene.Rect{X: 20, Y: 30, Width: 40, Height: 20}, whole},
		{"scale down large", large, FitScaleDown, scene.Rect{X: 20, Width: 40, Height: 80}, whole},
		{"none small", small, FitNone, scene.Rect{X: 20, Y: 30, Width: 40, Height: 20}, whole},
		{"none large", large, FitNone, scene.Rect{Width: 80, Height: 80}, scene.Rect{X: 0.25, Y: 0.375, Width: 0.5, Height: 0.25}},
	} {
		got := paintImages(Div().Child(Img(tt.image).Size(Px(40)).ObjectFit(tt.fit)))
		if len(got) != 1 || got[0].Bounds != tt.bounds || got[0].Source != tt.source {
			t.Errorf("%s: %+v, want bounds %v, source %v", tt.name, got, tt.bounds, tt.source)
		}
	}
}

func TestImagePaint(t *testing.T) {
	i := testImage(20, 10)
	var s scene.Scene
	newCanvas(&s, Size{100, 100}, 2, fakeText{}).paintElement(nil, Div().Opacity(0.5).Child(
		Img(i).Size(Px(40)).Rounded(30).Bg(RGB(0xff0000)).Child(Div().Size(Px(5)).Bg(RGB(0x00ff00)))))
	if len(s.Images) != 1 || s.Images[0].Opacity != 0.5 {
		t.Fatalf("images = %+v, want one at half opacity", s.Images)
	}
	// Half the height of the visible part.
	if want := (scene.Corners{TopLeft: 20, TopRight: 20, BottomRight: 20, BottomLeft: 20}); s.Images[0].CornerRadii != want {
		t.Errorf("radii = %v, want %v", s.Images[0].CornerRadii, want)
	}
	var kinds []scene.Kind
	for _, b := range s.Batches {
		kinds = append(kinds, b.Kind)
	}
	if want := []scene.Kind{scene.Quads, scene.Images, scene.Quads}; !slices.Equal(kinds, want) {
		t.Errorf("order = %v, want %v", kinds, want)
	}
	for name, hidden := range map[string]Element{
		"empty image": Div().Child(Img(testImage(0, 0)).Size(Px(40))),
		"empty box":   Div().Child(Img(i).W(Px(0)).H(Px(40)).ObjectFit(FitNone)),
		"transparent": Div().Opacity(0).Child(Img(i)),
		"clipped":     Div().Size(Px(10)).OverflowHidden().Child(Img(i).Absolute().Left(Px(20)).Top(Px(0))),
	} {
		if got := paintImages(hidden); len(got) != 0 {
			t.Errorf("%s: %d images, want none", name, len(got))
		}
	}
}

func TestDifferentImagesKeepTheirTextures(t *testing.T) {
	a, b := testImage(1, 1), testImage(1, 1)
	var s scene.Scene
	newCanvas(&s, Size{100, 100}, 2, fakeText{}).paintElement(nil, Div().Children(Img(a), Img(b), Img(b), Img(a)))
	var got []*scene.Texture
	for _, batch := range s.Batches {
		for range batch.Count {
			got = append(got, s.Textures[batch.Page])
		}
	}
	if want := []*scene.Texture{a.texture, b.texture, b.texture, a.texture}; !slices.Equal(got, want) || len(s.Batches) != 3 {
		t.Errorf("textures = %v in %d batches, want %v in 3", got, len(s.Batches), want)
	}
}
