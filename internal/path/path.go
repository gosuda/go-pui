// Package path draws shapes made of lines and curves as images of how much of
// each pixel they cover.
package path

import (
	"bytes"
	"hash/maphash"
	"image"
	"math"
	"sync"
	"unsafe"

	"github.com/xo/okage/path"
	"golang.org/x/image/vector"
)

// Point is a position. The y axis points down.
type Point struct{ X, Y float32 }

type verb uint8

const (
	moveTo verb = iota
	lineTo
	quadTo
	cubicTo
	closePath
)

// Path is a list of contours. The zero value is empty.
type Path struct {
	verbs  []verb
	points []Point
	start  Point // of the last contour
	open   bool  // whether the next line continues a contour
}

// MoveTo starts a new contour.
func (p *Path) MoveTo(to Point) {
	p.verbs = append(p.verbs, moveTo)
	p.points = append(p.points, to)
	p.start, p.open = to, true
}

// begin starts a contour for a line without one, where the last one started.
func (p *Path) begin() {
	if !p.open {
		p.MoveTo(p.start)
	}
}

func (p *Path) LineTo(to Point) {
	p.begin()
	p.verbs = append(p.verbs, lineTo)
	p.points = append(p.points, to)
}

func (p *Path) QuadTo(control, to Point) {
	p.begin()
	p.verbs = append(p.verbs, quadTo)
	p.points = append(p.points, control, to)
}

func (p *Path) CubicTo(control1, control2, to Point) {
	p.begin()
	p.verbs = append(p.verbs, cubicTo)
	p.points = append(p.points, control1, control2, to)
}

// Close draws a line back to the start of the contour.
func (p *Path) Close() {
	if p.open {
		p.verbs = append(p.verbs, closePath)
		p.open = false
	}
}

// Cap is the shape of the ends of a line.
type Cap uint8

const (
	ButtCap Cap = iota
	RoundCap
	SquareCap
)

// Join is the shape of the corners of a line.
type Join uint8

const (
	MiterJoin Join = iota
	RoundJoin
	BevelJoin
)

// miterLimit is how many times longer than the width of the line a sharp corner
// can be before it is cut off.
const miterLimit = 4

// Stroke describes a line along a path.
type Stroke struct {
	Width float32
	Cap   Cap
	Join  Join
	Dash  []float32 // lengths of dashes and gaps in turn
}

// Shape is the inside of a path, or a line along it, in pixels.
type Shape struct {
	path   *Path
	stroke *Stroke // nil for the inside
	scale  float32

	flat  bool
	lines []line // around the shape, once it is flat
}

type line struct{ a, b Point }

// NewShape returns the inside of p, or a line along it if stroke is not nil.
// Everything is multiplied by scale. Do not change p while the shape is in use.
func NewShape(p *Path, stroke *Stroke, scale float32) Shape {
	return Shape{path: p, stroke: stroke, scale: scale}
}

var seed = maphash.MakeSeed()

// Hash returns a number that is the same for equal shapes, until the program ends.
func (s *Shape) Hash() uint64 {
	var h maphash.Hash
	h.SetSeed(seed)
	maphash.WriteComparable(&h, [2]int{len(s.path.verbs), len(s.path.points)})
	maphash.WriteComparable(&h, s.scale)
	h.Write(bytesOf(s.path.verbs))
	h.Write(bytesOf(s.path.points))
	if s.stroke != nil {
		maphash.WriteComparable(&h, struct {
			width float32
			cap   Cap
			join  Join
		}{s.stroke.Width, s.stroke.Cap, s.stroke.Join})
		h.Write(bytesOf(s.stroke.Dash))
	}
	return h.Sum64()
}

func bytesOf[T verb | Point | float32](values []T) []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(values))), len(values)*int(unsafe.Sizeof(*new(T))))
}

// Bounds returns a rectangle around the shape, which can be larger than needed.
// It reports false if there is nothing to draw.
func (s *Shape) Bounds() (low, high Point, ok bool) {
	if len(s.path.points) == 0 || s.stroke != nil && !(s.stroke.Width > 0) {
		return Point{}, Point{}, false
	}
	low = s.path.points[0]
	high = low
	for _, p := range s.path.points {
		// Unlike comparisons, min and max keep NaN.
		low = Point{min(low.X, p.X), min(low.Y, p.Y)}
		high = Point{max(high.X, p.X), max(high.Y, p.Y)}
	}
	margin := float32(0)
	if s.stroke != nil {
		margin = s.stroke.Width / 2
		switch {
		case s.stroke.Join == MiterJoin:
			margin *= miterLimit
		case s.stroke.Cap == SquareCap:
			margin *= math.Sqrt2
		}
	}
	low = Point{(low.X - margin) * s.scale, (low.Y - margin) * s.scale}
	high = Point{(high.X + margin) * s.scale, (high.Y + margin) * s.scale}
	size := float64(high.X-low.X) + float64(high.Y-low.Y)
	return low, high, !math.IsNaN(size) && !math.IsInf(size, 0)
}

// Draw returns how much the shape covers each pixel of a rectangle, from 0 to
// 255. It returns nil if the shape does not touch the rectangle.
func (s *Shape) Draw(x, y, width, height int) []byte {
	if !s.flat {
		s.flatten()
		s.flat = true
	}
	r := rasterizers.Get().(*rasterizer)
	defer rasterizers.Put(r)
	r.Reset(width, height)
	r.width, r.height = float32(width), float32(height)
	left, top := float32(x), float32(y)
	for _, l := range s.lines {
		r.add(Point{l.a.X - left, l.a.Y - top}, Point{l.b.X - left, l.b.Y - top})
	}
	coverage := image.NewAlpha(image.Rect(0, 0, width, height))
	r.Rasterizer.Draw(coverage, coverage.Rect, image.Opaque, image.Point{})
	if len(bytes.TrimLeft(coverage.Pix, "\x00")) == 0 {
		return nil
	}
	return coverage.Pix
}

// flatten finds the lines around the shape.
func (s *Shape) flatten() {
	if s.stroke == nil {
		points := s.path.points
		s.outline(func(yield func(verb, []Point)) {
			for _, v := range s.path.verbs {
				n := [...]int{moveTo: 1, lineTo: 1, quadTo: 2, cubicTo: 3, closePath: 0}[v]
				yield(v, points[:n])
				points = points[n:]
			}
		}, s.scale)
		return
	}
	stroked := s.strokeOutline()
	if stroked == nil {
		return
	}
	points := stroked.Points()
	s.outline(func(yield func(verb, []Point)) {
		var buffer [3]Point
		for _, v := range stroked.Verbs() {
			kind, n := closePath, 0
			switch v {
			case path.PathVerbMove:
				kind, n = moveTo, 1
			case path.PathVerbLine:
				kind, n = lineTo, 1
			case path.PathVerbQuad:
				kind, n = quadTo, 2
			case path.PathVerbCubic:
				kind, n = cubicTo, 3
			}
			for i, p := range points[:n] {
				buffer[i] = Point{p.X, p.Y}
			}
			yield(kind, buffer[:n])
			points = points[n:]
		}
	}, 1)
}

// strokeOutline returns the outline of the line along the path in pixels.
func (s *Shape) strokeOutline() *path.Path {
	b := path.NewPathBuilderWithCapacity(len(s.path.verbs), len(s.path.points))
	points := s.path.points
	next := func() (x, y float32) {
		p := points[0]
		points = points[1:]
		return p.X * s.scale, p.Y * s.scale
	}
	for _, v := range s.path.verbs {
		switch v {
		case moveTo:
			b.MoveTo(next())
		case lineTo:
			b.LineTo(next())
		case quadTo:
			x1, y1 := next()
			x, y := next()
			b.QuadTo(x1, y1, x, y)
		case cubicTo:
			x1, y1 := next()
			x2, y2 := next()
			x, y := next()
			b.CubicTo(x1, y1, x2, y2, x, y)
		case closePath:
			b.Close()
		}
	}
	p, ok := b.Finish()
	if !ok {
		return nil
	}
	if dash := s.dash(); dash != nil {
		if p, ok = p.Dash(dash, 1); !ok {
			return nil
		}
	}
	stroke := path.Stroke{Width: s.stroke.Width * s.scale, MiterLimit: miterLimit}
	stroke.LineCap = [...]path.LineCap{ButtCap: path.LineCapButt, RoundCap: path.LineCapRound, SquareCap: path.LineCapSquare}[s.stroke.Cap]
	stroke.LineJoin = [...]path.LineJoin{MiterJoin: path.LineJoinMiter, RoundJoin: path.LineJoinRound, BevelJoin: path.LineJoinBevel}[s.stroke.Join]
	if p, ok = p.Stroke(&stroke, 1); !ok {
		return nil
	}
	return p
}

// dash returns nil for a solid line.
func (s *Shape) dash() *path.StrokeDash {
	var lengths []float32
	for _, length := range s.stroke.Dash {
		lengths = append(lengths, length*s.scale)
	}
	if len(lengths)%2 == 1 {
		lengths = append(lengths, lengths...) // dashes and gaps change places
	}
	dash, ok := path.NewStrokeDash(lengths, 0)
	if !ok {
		return nil
	}
	return dash
}

// outline adds the lines of closed contours.
func (s *Shape) outline(segments func(yield func(verb, []Point)), scale float32) {
	var start, pen Point
	to := func(p Point) {
		if p.Y != pen.Y { // others do not change the coverage
			s.lines = append(s.lines, line{pen, p})
		}
		pen = p
	}
	segments(func(v verb, points []Point) {
		var p [3]Point
		for i, point := range points {
			p[i] = Point{point.X * scale, point.Y * scale}
		}
		switch v {
		case moveTo:
			to(start)
			start, pen = p[0], p[0]
		case lineTo:
			to(p[0])
		case quadTo:
			a := pen
			n := steps(2.5 * bend(a, p[0], p[1]))
			for i := 1; i < n; i++ {
				t := float32(i) / float32(n)
				to(mix(mix(a, p[0], t), mix(p[0], p[1], t), t))
			}
			to(p[1])
		case cubicTo:
			a := pen
			n := steps(7.5 * max(bend(a, p[0], p[1]), bend(p[0], p[1], p[2])))
			for i := 1; i < n; i++ {
				t := float32(i) / float32(n)
				middle := mix(p[0], p[1], t)
				to(mix(mix(mix(a, p[0], t), middle, t), mix(middle, mix(p[1], p[2], t), t), t))
			}
			to(p[2])
		case closePath:
			to(start)
		}
	})
	to(start)
}

// bend returns how far three points are from being evenly spaced on a line. A
// curve cut into n lines is at most bend/4/n² away from them if it is quadratic,
// and 3*bend/4/n² if it is cubic.
func bend(a, b, c Point) float64 {
	return math.Hypot(float64(a.X)-2*float64(b.X)+float64(c.X), float64(a.Y)-2*float64(b.Y)+float64(c.Y))
}

// steps returns the number of lines for a curve that is square/10 pixels away
// from a single one, so that they are at most a tenth of a pixel away.
func steps(square float64) int {
	return int(min(math.Ceil(math.Sqrt(square)), 1<<12))
}

func mix(a, b Point, t float32) Point {
	return Point{a.X + (b.X-a.X)*t, a.Y + (b.Y-a.Y)*t}
}

var rasterizers = sync.Pool{New: func() any { return new(rasterizer) }}

type rasterizer struct {
	vector.Rasterizer
	width, height float32
}

// add adds a line around the shape. The time that vector.Rasterizer needs grows
// with the length of a line, so parts outside of the image are cut off above and
// below, and moved to the edge at the sides, where they still count for the row.
func (r *rasterizer) add(a, b Point) {
	if max(a.Y, b.Y) <= 0 || min(a.Y, b.Y) >= r.height {
		return
	}
	a, b = clipY(a, b, r.height), clipY(b, a, r.height)
	if inside := func(x float32) bool { return x >= 0 && x <= r.width }; inside(a.X) && inside(b.X) {
		r.segment(a, b)
		return
	}
	// Cut the line where it crosses the sides, the nearer one first.
	first, second := float32(0), r.width
	if a.X > b.X {
		first, second = second, first
	}
	for _, x := range [...]float32{first, second} {
		if (a.X < x) != (b.X < x) && a.X != x && b.X != x {
			cut := Point{x, a.Y + (b.Y-a.Y)*((x-a.X)/(b.X-a.X))}
			r.segment(a, cut)
			a = cut
		}
	}
	r.segment(a, b)
}

// clipY moves a along the line to b until it is between 0 and height.
func clipY(a, b Point, height float32) Point {
	y := min(max(0, a.Y), height)
	if y == a.Y {
		return a
	}
	return Point{a.X + (b.X-a.X)*((y-a.Y)/(b.Y-a.Y)), y}
}

// maxRows is how many rows a line may cross at once. For images up to 512 pixels,
// vector.Rasterizer rounds the position down by up to 1/512 pixel in every row,
// which would move the end of a long line by half a pixel.
const maxRows = 8

func (r *rasterizer) segment(a, b Point) {
	a.X, b.X = min(max(0, a.X), r.width), min(max(0, b.X), r.width)
	r.MoveTo(a.X, a.Y)
	n := math.Ceil(math.Abs(float64(b.Y-a.Y)) / maxRows)
	for i := 1; i < int(n); i++ {
		p := mix(a, b, float32(i)/float32(n))
		r.LineTo(p.X, p.Y)
	}
	r.LineTo(b.X, b.Y)
}
