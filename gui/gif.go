package gui

import (
	"hash/maphash"
	"image"
	"image/draw"
	"image/gif"
	"slices"
	"time"
)

// playback is how an image with several frames plays.
type playback struct {
	frames []*Image
	ends   []time.Duration // when each frame ends, from the start of a round
	rounds int             // 0 means without end
}

// NewGIF returns an image that Img plays, from the result of gif.DecodeAll. It
// can be called from any goroutine. All frames are kept in memory uncompressed.
//
// The image starts when its element first appears. PaintImage and users who
// have asked the system to reduce motion get the first frame.
func NewGIF(g *gif.GIF) *Image {
	size := image.Pt(g.Config.Width, g.Config.Height)
	if size == (image.Point{}) && len(g.Image) > 0 {
		size = g.Image[0].Rect.Max
	}
	canvas := image.NewRGBA(image.Rectangle{Max: size})
	if len(g.Image) == 0 {
		return NewImage(canvas)
	}
	p := &playback{}
	switch {
	case g.LoopCount < 0:
		p.rounds = 1
	case g.LoopCount > 0:
		p.rounds = g.LoopCount + 1
	}
	var end time.Duration
	for i, m := range g.Image {
		var disposal byte
		if g.Disposal != nil {
			disposal = g.Disposal[i]
		}
		var before []byte
		if disposal == gif.DisposalPrevious {
			before = slices.Clone(canvas.Pix)
		}
		draw.Draw(canvas, m.Rect, m, m.Rect.Min, draw.Over)
		p.frames = append(p.frames, NewImage(canvas))
		switch disposal {
		case gif.DisposalPrevious:
			copy(canvas.Pix, before)
		case gif.DisposalBackground: // browsers clear it instead of using the color
			draw.Draw(canvas, m.Rect, image.Transparent, image.Point{}, draw.Src)
		}
		delay := time.Duration(g.Delay[i]) * 10 * time.Millisecond
		if delay <= 10*time.Millisecond { // files with these delays rely on browsers, which do the same
			delay = 100 * time.Millisecond
		}
		end += delay
		p.ends = append(p.ends, end)
	}
	first := &Image{texture: p.frames[0].texture}
	if len(p.frames) > 1 {
		first.playback = p
	}
	return first
}

// at returns the frame to show, and the time until the next one, or 0 if there
// is none.
func (p *playback) at(elapsed time.Duration) (frame *Image, next time.Duration) {
	last := len(p.frames) - 1
	round := p.ends[last]
	if p.rounds > 0 && elapsed >= time.Duration(p.rounds)*round-(round-p.ends[last-1]) {
		return p.frames[last], 0
	}
	elapsed %= round
	i := 0
	for p.ends[i] <= elapsed {
		i++
	}
	return p.frames[i], p.ends[i] - elapsed
}

// currentFrame returns the frame of i that the element with the given key
// shows. If it is visible, the window redraws for the next one.
func (w *Window) currentFrame(i *Image, key elementKey, visible bool) *Image {
	a := &w.animations
	if i.playback == nil || a.reduced {
		return i
	}
	// Another image in the same element starts from its beginning.
	frame, next := i.playback.at(a.elapsed(elementKey(maphash.Comparable(keySeed, struct {
		key   elementKey
		image *Image
	}{key, i}))))
	if visible && next > 0 && (a.next == 0 || next < a.next) {
		a.next = next
	}
	return frame
}

// scheduleFrame requests the next frame that the animations need.
func (w *Window) scheduleFrame() {
	a := &w.animations
	if a.stopNext != nil {
		a.stopNext()
		a.stopNext = nil
	}
	switch {
	case a.running:
		w.RequestAnimationFrame()
	case a.next > 0:
		// A frame of the display, unlike Refresh, waits while the window is hidden.
		a.stopNext = w.app.after(a.next, w.RequestAnimationFrame)
	}
}
