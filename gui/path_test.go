package gui

import (
	"errors"
	"math"
	"testing"

	"github.com/gosuda/go-pui/internal/scene"
	"github.com/gosuda/go-pui/internal/text"
)

// maskLog is an atlas that remembers the images of shapes.
type maskLog struct {
	fakeText
	tiles map[scene.MaskKey]scene.Tile
	added int
	err   error
}

func (l *maskLog) Mask(key scene.MaskKey) (scene.Tile, bool) {
	tile, ok := l.tiles[key]
	return tile, ok
}

func (l *maskLog) AddMask(key scene.MaskKey, b text.Bitmap) (scene.Tile, error) {
	l.added++
	tile := scene.Tile{Page: 2, X: 7 * l.added, Y: 5, Width: b.Width, Height: b.Height}
	if l.err != nil {
		tile = scene.Tile{}
	}
	l.tiles[key] = tile
	return tile, l.err
}

func newMaskLog() *maskLog { return &maskLog{tiles: map[scene.MaskKey]scene.Tile{}} }

func rectangle(width, height Pixels) *Path {
	p := new(Path)
	p.LineTo(Point{X: width})
	p.LineTo(Point{X: width, Y: height})
	p.LineTo(Point{Y: height})
	p.Close()
	return p
}

func TestFillPath(t *testing.T) {
	log, s := newMaskLog(), &scene.Scene{}
	c := newCanvas(s, Size{100, 100}, 2, log)
	c.faded(0.5).FillPath(rectangle(10.25, 5), Point{3.2, 4.2}, ink)
	if len(s.Glyphs) != 1 {
		t.Fatalf("%d images, want 1", len(s.Glyphs))
	}
	color := scene.Color(ink)
	color.A /= 2
	want := scene.Glyph{
		Bounds:      scene.Rect{X: 6, Y: 8, Width: 21, Height: 10},
		ContentMask: scene.Rect{Width: 200, Height: 200},
		Tile:        scene.Rect{X: 7, Y: 5, Width: 21, Height: 10},
		Color:       color,
	}
	if s.Glyphs[0] != want {
		t.Errorf("image %+v, want %+v", s.Glyphs[0], want)
	}
	if b := s.Batches[0]; b.Kind != scene.Glyphs || b.Page != 2 {
		t.Errorf("batch %+v", b)
	}
}

func TestPathImagesAreKept(t *testing.T) {
	log, s := newMaskLog(), &scene.Scene{}
	c := newCanvas(s, Size{100, 100}, 1, log)
	c.FillPath(rectangle(10, 10), Point{}, ink)
	c.FillPath(rectangle(10, 10), Point{20, 30}, RGB(0xff0000)) // another path with the same points
	if log.added != 1 || len(s.Glyphs) != 2 {
		t.Errorf("%d images drawn %d times, want 1 and 2", log.added, len(s.Glyphs))
	}
	c.FillPath(rectangle(10, 11), Point{}, ink)
	for _, stroke := range []Stroke{{Width: 1}, {Width: 2}, {Width: 1, Cap: RoundCap}, {Width: 1, Join: RoundJoin}, {Width: 1, Dash: []Pixels{2}}} {
		c.StrokePath(rectangle(10, 10), Point{30, 30}, stroke, ink)
	}
	if log.added != 7 {
		t.Errorf("%d images, want 7", log.added)
	}
}

func TestStrokePath(t *testing.T) {
	log, s := newMaskLog(), &scene.Scene{}
	line := new(Path)
	line.LineTo(Point{X: 20})
	newCanvas(s, Size{100, 100}, 2, log).StrokePath(line, Point{10, 10}, Stroke{Width: 2, Join: BevelJoin}, ink)
	if want := (scene.Rect{X: 18, Y: 18, Width: 44, Height: 4}); len(s.Glyphs) != 1 || s.Glyphs[0].Bounds != want {
		t.Errorf("images %+v, want one at %v", s.Glyphs, want)
	}
}

func TestLargePathsDrawOnlyWhatIsVisible(t *testing.T) {
	log, s := newMaskLog(), &scene.Scene{}
	c := newCanvas(s, Size{300, 100}, 1, log)
	large := rectangle(100_000, 100_000)
	c.FillPath(large, Point{-1000, -1000}, ink)
	// Columns 3 to 5 start at -232, 24 and 280; rows 3 and 4 at -232 and 24.
	if len(s.Glyphs) != 6 || log.added != 6 {
		t.Fatalf("%d images, want 6", len(s.Glyphs))
	}
	if got, want := s.Glyphs[0].Bounds, (scene.Rect{X: -232, Y: -232, Width: 256, Height: 256}); got != want {
		t.Errorf("first image at %v, want %v", got, want)
	}
	c.FillPath(large, Point{-1001, -1001}, ink)
	if log.added != 6 {
		t.Errorf("moving the path drew %d new images", log.added-6)
	}
	// Images without coverage are not drawn, and not tried again.
	s.Glyphs, log.added = nil, 0
	ring := rectangle(300, 300)
	for range 2 {
		newCanvas(s, Size{1000, 1000}, 3, log).StrokePath(ring, Point{10, 10}, Stroke{Width: 1}, ink)
	}
	if log.added != 16 || len(s.Glyphs) != 2*12 {
		t.Errorf("%d images drawn %d times, want 16 and 24", log.added, len(s.Glyphs))
	}
}

func TestInvisiblePaths(t *testing.T) {
	log, s := newMaskLog(), &scene.Scene{}
	c := newCanvas(s, Size{100, 100}, 1, log)
	c.FillPath(new(Path), Point{}, ink)
	c.FillPath(rectangle(10, 10), Point{}, Color{})
	c.FillPath(rectangle(10, 10), Point{200, 0}, ink)
	c.FillPath(rectangle(10, 10), Point{-50, 0}, ink)
	c.FillPath(rectangle(10, 10), Point{-50, -50}, ink)
	c.FillPath(rectangle(10, 0), Point{}, ink)
	c.FillPath(rectangle(Pixels(math.NaN()), 10), Point{}, ink)
	c.StrokePath(rectangle(10, 10), Point{}, Stroke{}, ink)
	c.clipped(Bounds{Size: Size{5, 5}}).FillPath(rectangle(10, 10), Point{6, 6}, ink)
	if log.added != 0 || len(s.Glyphs) != 0 {
		t.Errorf("%d images drawn %d times", log.added, len(s.Glyphs))
	}
	log.err = errors.New("no room")
	c.FillPath(rectangle(10, 10), Point{}, ink)
	c.FillPath(rectangle(10, 10), Point{}, ink)
	if log.added != 1 || len(s.Glyphs) != 0 {
		t.Errorf("after an error, %d images drawn %d times", log.added, len(s.Glyphs))
	}
}

func BenchmarkStrokePathKept(b *testing.B) {
	log := newMaskLog()
	p := new(Path)
	for i := range 200 {
		p.LineTo(Point{Pixels(i), Pixels(50 + 40*math.Sin(float64(i)/5))})
	}
	for b.Loop() {
		newCanvas(&scene.Scene{}, Size{200, 100}, 2, log).StrokePath(p, Point{}, Stroke{Width: 2}, ink)
	}
}
