package path

import (
	"bytes"
	"math"
	"testing"
)

func polygon(points ...Point) *Path {
	p := new(Path)
	p.MoveTo(points[0])
	for _, to := range points[1:] {
		p.LineTo(to)
	}
	return p
}

func draw(p *Path, stroke *Stroke, scale float32, width, height int) []byte {
	s := NewShape(p, stroke, scale)
	pixels := s.Draw(0, 0, width, height)
	if pixels == nil {
		pixels = make([]byte, width*height)
	}
	return pixels
}

// area returns the covered area in pixels.
func area(pixels []byte) (sum float64) {
	for _, p := range pixels {
		sum += float64(p) / 255
	}
	return sum
}

func expectArea(t *testing.T, name string, pixels []byte, want, tolerance float64) {
	t.Helper()
	if got := area(pixels); math.Abs(got-want) > tolerance {
		t.Errorf("%s: area %.2f, want %.2f", name, got, want)
	}
}

func TestFill(t *testing.T) {
	// Not closed, and half a pixel off on the left.
	got := draw(polygon(Point{0.5, 1}, Point{3, 1}, Point{3, 2}, Point{0.5, 2}), nil, 1, 4, 3)
	want := []byte{0, 0, 0, 0, 127, 255, 255, 0, 0, 0, 0, 0}
	for i := range want {
		if d := int(got[i]) - int(want[i]); d < -1 || d > 1 {
			t.Fatalf("pixels %v, want %v", got, want)
		}
	}
	expectArea(t, "scaled", draw(polygon(Point{1, 1}, Point{5, 1}, Point{5, 4}), nil, 2, 20, 20), 24, 0.2)
}

func TestCurves(t *testing.T) {
	quad := new(Path)
	quad.MoveTo(Point{10, 70})
	quad.QuadTo(Point{40, 10}, Point{70, 70})
	// The lines are up to 0.1 pixels away from a curve, and 0.07 on average.
	expectArea(t, "quadratic", draw(quad, nil, 1, 80, 80), 60*60/3.0, 0.07*90)

	const k = 0.5522848
	circle := new(Path)
	circle.MoveTo(Point{70, 40})
	circle.CubicTo(Point{70, 40 + 30*k}, Point{40 + 30*k, 70}, Point{40, 70})
	circle.CubicTo(Point{40 - 30*k, 70}, Point{10, 40 + 30*k}, Point{10, 40})
	circle.CubicTo(Point{10, 40 - 30*k}, Point{40 - 30*k, 10}, Point{40, 10})
	circle.CubicTo(Point{40 + 30*k, 10}, Point{70, 40 - 30*k}, Point{70, 40})
	expectArea(t, "circle", draw(circle, nil, 1, 80, 80), math.Pi*900, 0.07*math.Pi*60)
	expectArea(t, "ring", draw(circle, &Stroke{Width: 4}, 1, 80, 80), math.Pi*(32*32-28*28), 6)
}

func TestContours(t *testing.T) {
	p := polygon(Point{1, 1}, Point{9, 1}, Point{9, 9}, Point{1, 9})
	p.Close()
	for _, to := range []Point{{3, 3}, {3, 7}, {7, 7}, {7, 3}} { // the other way around
		if to == (Point{3, 3}) {
			p.MoveTo(to)
		} else {
			p.LineTo(to)
		}
	}
	expectArea(t, "hole", draw(p, nil, 1, 10, 10), 64-16, 0.1)

	// A line after Close starts where the closed contour did.
	p = polygon(Point{2, 2}, Point{8, 2}, Point{8, 8})
	p.Close()
	p.Close()
	if got := len(p.verbs); got != 4 {
		t.Errorf("%d steps after closing twice, want 4", got)
	}
	p.LineTo(Point{8, 8})
	p.LineTo(Point{2, 8})
	expectArea(t, "after Close", draw(p, nil, 1, 10, 10), 36, 0.1)
	p = new(Path)
	p.LineTo(Point{4, 0})
	p.LineTo(Point{4, 4})
	expectArea(t, "without MoveTo", draw(p, nil, 1, 5, 5), 8, 0.1)
}

func TestStroke(t *testing.T) {
	line := polygon(Point{10, 10}, Point{30, 10})
	corner := polygon(Point{10, 30}, Point{10, 10}, Point{30, 10})
	closed := polygon(Point{10, 10}, Point{30, 10}, Point{30, 30}, Point{10, 30})
	closed.Close()
	for _, tt := range []struct {
		name   string
		path   *Path
		stroke Stroke
		want   float64
	}{
		{"butt", line, Stroke{Width: 4}, 80},
		{"round cap", line, Stroke{Width: 4, Cap: RoundCap}, 80 + math.Pi*4},
		{"square cap", line, Stroke{Width: 4, Cap: SquareCap}, 96},
		{"miter", corner, Stroke{Width: 4}, 160},
		{"round join", corner, Stroke{Width: 4, Join: RoundJoin}, 156 + math.Pi},
		{"bevel", corner, Stroke{Width: 4, Join: BevelJoin}, 158},
		{"closed", closed, Stroke{Width: 4}, 24*24 - 16*16},
		{"dashes", line, Stroke{Width: 4, Dash: []float32{3, 2}}, 48},
		{"one dash", line, Stroke{Width: 4, Dash: []float32{5, 50}}, 20},
		{"odd dashes", line, Stroke{Width: 4, Dash: []float32{5}}, 40},
		{"dashes without length", line, Stroke{Width: 4, Dash: []float32{0, 0}}, 80},
		{"negative dash", line, Stroke{Width: 4, Dash: []float32{3, -1}}, 80},
	} {
		expectArea(t, tt.name, draw(tt.path, &tt.stroke, 1, 40, 40), tt.want, 0.5)
		expectArea(t, tt.name+" at scale 2", draw(tt.path, &tt.stroke, 2, 80, 80), 4*tt.want, 1.5)
	}
}

func star() *Path {
	p := new(Path)
	for i := range 40 {
		sin, cos := math.Sincos(float64(i) * 2.4)
		r := 20 + 7*float64(i)
		to := Point{float32(150 + r*cos), float32(150 + r*sin)}
		if i%5 == 0 {
			p.MoveTo(to)
		} else if i%5 == 3 {
			p.QuadTo(Point{to.Y, to.X}, to)
		} else {
			p.LineTo(to)
		}
	}
	return p
}

// Images of parts must fit together, although lines outside of them are cut.
func TestPartsMatchTheWhole(t *testing.T) {
	const size, part = 300, 50
	for name, stroke := range map[string]*Stroke{"fill": nil, "stroke": {Width: 5, Join: RoundJoin}} {
		whole := draw(star(), stroke, 1, size, size)
		s := NewShape(star(), stroke, 1)
		worst := 0
		for y := 0; y < size; y += part {
			for x := 0; x < size; x += part {
				pixels := s.Draw(x, y, part, part)
				for i := range part * part {
					got := 0
					if pixels != nil {
						got = int(pixels[i])
					}
					want := int(whole[(y+i/part)*size+x+i%part])
					worst = max(worst, got-want, want-got)
				}
			}
		}
		if worst > 3 {
			t.Errorf("%s: a pixel differs by %d", name, worst)
		}
	}
}

func TestDrawFarAway(t *testing.T) {
	const far = 1e7
	p := polygon(Point{-far, -far}, Point{far, -far}, Point{far, far}, Point{-far, far})
	if got := area(draw(p, nil, 1, 10, 10)); got != 100 {
		t.Errorf("area %v inside of a huge shape, want 100", got)
	}
	// Sloped lines, further away than an int32 can count pixels.
	const further = 1e12
	p = polygon(Point{0, -further}, Point{further, 0}, Point{0, further}, Point{-further, 0})
	if got := area(draw(p, nil, 1, 10, 10)); got != 100 {
		t.Errorf("area %v inside of a huge diamond, want 100", got)
	}
	for _, at := range [][2]int{{-20, 0}, {20, 0}, {0, -20}, {0, 20}} {
		s := NewShape(polygon(Point{0, 0}, Point{10, 0}, Point{10, 10}, Point{0, 10}), nil, 1)
		if s.Draw(at[0], at[1], 10, 10) != nil {
			t.Errorf("something was drawn at %v", at)
		}
	}
}

func TestBounds(t *testing.T) {
	nan, inf := float32(math.NaN()), float32(math.Inf(1))
	line := polygon(Point{10, 20}, Point{30, 25})
	for _, tt := range []struct {
		name      string
		path      *Path
		stroke    *Stroke
		low, high Point
		ok        bool
	}{
		{"fill", line, nil, Point{20, 40}, Point{60, 50}, true},
		{"miter", line, &Stroke{Width: 2}, Point{12, 32}, Point{68, 58}, true},
		{"round", line, &Stroke{Width: 2, Join: RoundJoin}, Point{18, 38}, Point{62, 52}, true},
		{"no width", line, &Stroke{}, Point{}, Point{}, false},
		{"NaN width", line, &Stroke{Width: nan}, Point{}, Point{}, false},
		{"empty", new(Path), nil, Point{}, Point{}, false},
	} {
		s := NewShape(tt.path, tt.stroke, 2)
		if low, high, ok := s.Bounds(); low != tt.low || high != tt.high || ok != tt.ok {
			t.Errorf("%s: %v to %v, %v", tt.name, low, high, ok)
		}
	}
	for _, bad := range []float32{nan, inf, -inf} {
		s := NewShape(polygon(Point{0, 0}, Point{bad, 1}, Point{2, 2}), nil, 1)
		if _, _, ok := s.Bounds(); ok {
			t.Errorf("a path with %v can be drawn", bad)
		}
	}
}

// Nothing may be drawn outside of the bounds, as it would be cut off.
func TestStrokeStaysInBounds(t *testing.T) {
	sharp := polygon(Point{100, 100}, Point{140, 110}, Point{100, 121})
	for _, join := range []Join{MiterJoin, RoundJoin, BevelJoin} {
		for _, lineCap := range []Cap{ButtCap, RoundCap, SquareCap} {
			s := NewShape(sharp, &Stroke{Width: 12, Join: join, Cap: lineCap}, 1)
			low, high, _ := s.Bounds()
			all := area(s.Draw(0, 0, 250, 250))
			x, y := int(math.Floor(float64(low.X))), int(math.Floor(float64(low.Y)))
			inside := area(s.Draw(x, y, int(math.Ceil(float64(high.X)))-x, int(math.Ceil(float64(high.Y)))-y))
			if math.Abs(all-inside) > 0.5 {
				t.Errorf("join %d, cap %d: area %.1f in bounds, %.1f in total", join, lineCap, inside, all)
			}
		}
	}
}

func TestHash(t *testing.T) {
	hash := func(p *Path, stroke *Stroke, scale float32) uint64 {
		s := NewShape(p, stroke, scale)
		return s.Hash()
	}
	line := func() *Path { return polygon(Point{1, 2}, Point{3, 4}) }
	if hash(line(), &Stroke{Width: 1, Dash: []float32{1, 2}}, 1) != hash(line(), &Stroke{Width: 1, Dash: []float32{1, 2}}, 1) {
		t.Error("equal shapes have different hashes")
	}
	closed := line()
	closed.Close()
	// The same points and the same number of steps.
	curveFirst, lineFirst := line(), line()
	curveFirst.QuadTo(Point{5, 1}, Point{6, 2})
	curveFirst.LineTo(Point{7, 3})
	lineFirst.LineTo(Point{5, 1})
	lineFirst.QuadTo(Point{6, 2}, Point{7, 3})
	seen := map[uint64]string{}
	for name, h := range map[string]uint64{
		"fill":        hash(line(), nil, 1),
		"scale":       hash(line(), nil, 2),
		"point":       hash(polygon(Point{1, 2}, Point{3, 5}), nil, 1),
		"closed":      hash(closed, nil, 1),
		"curve first": hash(curveFirst, nil, 1),
		"line first":  hash(lineFirst, nil, 1),
		"stroke":      hash(line(), &Stroke{Width: 1}, 1),
		"width":       hash(line(), &Stroke{Width: 2}, 1),
		"cap":         hash(line(), &Stroke{Width: 1, Cap: RoundCap}, 1),
		"join":        hash(line(), &Stroke{Width: 1, Join: RoundJoin}, 1),
		"dash":        hash(line(), &Stroke{Width: 1, Dash: []float32{1}}, 1),
	} {
		if other, ok := seen[h]; ok {
			t.Errorf("%s and %s have the same hash", name, other)
		}
		seen[h] = name
	}
}

func TestDrawAgain(t *testing.T) {
	s := NewShape(star(), nil, 1)
	first := s.Draw(0, 0, 300, 300)
	copied := bytes.Clone(first)
	second := s.Draw(0, 0, 300, 300)
	if !bytes.Equal(first, copied) || !bytes.Equal(first, second) {
		t.Error("the second image changed the first or differs from it")
	}
}

func chart(n int) *Path {
	p := new(Path)
	for i := range n {
		p.LineTo(Point{float32(i) * 400 / float32(n), 100 + 80*float32(math.Sin(float64(i)*0.3))})
	}
	return p
}

func BenchmarkHash(b *testing.B) {
	p := chart(1000)
	for b.Loop() {
		s := NewShape(p, &Stroke{Width: 2}, 2)
		s.Hash()
	}
}

func BenchmarkStroke(b *testing.B) {
	p := chart(200)
	for b.Loop() {
		s := NewShape(p, &Stroke{Width: 2}, 2)
		for x := 0; x < 800; x += 256 {
			for y := 0; y < 400; y += 256 {
				s.Draw(x, y, 256, 256)
			}
		}
	}
}
