package gui

const (
	scrollbarWidth  = Pixels(10) // the area that reacts to the mouse
	scrollbarMargin = Pixels(2)  // around the thumb
	minThumbLength  = Pixels(24)
)

// Scrollbar shows a bar for each direction in which the element scrolls and
// its content does not fit. The bars cover the edge of the content and take no
// space. The user can drag the thumb, or press beside it to jump there. The
// element also needs one of the scrolling Overflow methods.
func (d *DivElement) Scrollbar(thumb Color) *DivElement {
	d.scrollbar = thumb
	return d
}

// scrollbar is the position of a bar along its axis in the window.
type scrollbar struct {
	start, length Pixels // of the track
	thumb         Pixels // the length of the thumb
}

// scrollbarDrag is a drag of a thumb.
type scrollbarDrag struct {
	scroll   *ScrollHandle
	vertical bool
	grab     Pixels // from the start of the thumb to the pointer
}

func (h *ScrollHandle) axis(vertical bool) (bar *scrollbar, offset *float64, max float64) {
	if vertical {
		return &h.barY, &h.offset.Y, h.max.Y
	}
	return &h.barX, &h.offset.X, h.max.X
}

// thumbStart returns where the thumb starts in the window.
func (h *ScrollHandle) thumbStart(vertical bool) Pixels {
	bar, offset, max := h.axis(vertical)
	if max <= 0 {
		return bar.start
	}
	return bar.start + Pixels(*offset/max*float64(bar.length-bar.thumb))
}

func along(p Point, vertical bool) Pixels {
	if vertical {
		return p.Y
	}
	return p.X
}

// moveTo scrolls so that the thumb follows the pointer.
func (s *scrollbarDrag) moveTo(position Point) {
	bar, offset, max := s.scroll.axis(s.vertical)
	if space := bar.length - bar.thumb; space > 0 {
		*offset = float64(along(position, s.vertical)-s.grab-bar.start) / float64(space) * max
		s.scroll.offset = s.scroll.limit(s.scroll.offset)
		s.scroll.item, s.scroll.bottom = 0, false
	}
}

// pressScrollbar starts a drag of the thumb, which first jumps to the pointer if
// that is beside it.
func (w *Window) pressScrollbar(h *ScrollHandle, vertical bool, position Point) {
	bar, _, _ := h.axis(vertical)
	drag := &scrollbarDrag{h, vertical, along(position, vertical) - h.thumbStart(vertical)}
	if drag.grab < 0 || drag.grab >= bar.thumb {
		drag.grab = bar.thumb / 2
		drag.moveTo(position)
	}
	w.mouse.scrollbar = drag
	w.Refresh()
}

// paintScrollbars draws the bars of a scrolling element over its content. View
// is the area in which the content is visible.
func (w *Window) paintScrollbars(c *Canvas, h *ScrollHandle, key elementKey, view Bounds, thumb Color) {
	corner := Pixels(0) // keeps the bars apart
	if h.max.X > 0 && h.max.Y > 0 {
		corner = scrollbarWidth
	}
	if h.max.X > 0 {
		h.barX = newScrollbar(view.Origin.X, view.Size.Width, corner, h.max.X)
		w.paintScrollbar(c, h, key, false, Bounds{
			Origin: Point{view.Origin.X, view.Origin.Y + view.Size.Height - scrollbarWidth},
			Size:   Size{h.barX.length, scrollbarWidth},
		}, thumb)
	}
	if h.max.Y > 0 {
		h.barY = newScrollbar(view.Origin.Y, view.Size.Height, corner, h.max.Y)
		w.paintScrollbar(c, h, key, true, Bounds{
			Origin: Point{view.Origin.X + view.Size.Width - scrollbarWidth, view.Origin.Y},
			Size:   Size{scrollbarWidth, h.barY.length},
		}, thumb)
	}
}

func newScrollbar(start, visible, corner Pixels, hidden float64) scrollbar {
	length := max(0, visible-corner)
	thumb := Pixels(float64(length) * float64(visible) / (float64(visible) + hidden))
	return scrollbar{start, length, min(length, max(minThumbLength, thumb))}
}

func (w *Window) paintScrollbar(c *Canvas, h *ScrollHandle, key elementKey, vertical bool, track Bounds, color Color) {
	bar, _, _ := h.axis(vertical)
	thumb := track
	if vertical {
		thumb.Origin.Y, thumb.Size.Height = h.thumbStart(true), bar.thumb
	} else {
		thumb.Origin.X, thumb.Size.Width = h.thumbStart(false), bar.thumb
	}
	thumb.Origin.X += scrollbarMargin
	thumb.Origin.Y += scrollbarMargin
	thumb.Size.Width -= 2 * scrollbarMargin
	thumb.Size.Height -= 2 * scrollbarMargin
	c.PaintQuad(Quad{Bounds: thumb, Background: color, CornerRadii: AllCorners(scrollbarWidth/2 - scrollbarMargin)})

	arrow := CursorArrow
	input := &interactivity{occlude: true, cursor: &arrow}
	input.mouseDown = append(input.mouseDown, func(e MouseDownEvent, w *Window, _ *App) {
		if e.Button == LeftButton {
			w.pressScrollbar(h, vertical, e.Position)
		}
	})
	w.mouse.hitboxes = append(w.mouse.hitboxes, hitbox{
		interactivity: input,
		key:           key.child("scrollbar", 0),
		bounds:        track,
		area:          intersect(c.mask, c.scaleBounds(track, round)),
		scroll:        h, // the wheel works over the bar too
		node:          w.keys.parent,
	})
}
