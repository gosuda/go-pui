// Package shelf arranges images in the square pages of a texture atlas.
package shelf

// Page is a square filled with rows of images, called shelves.
type Page struct {
	Size    int
	shelves []shelf
}

type shelf struct{ y, height, used int }

// Place finds room for an image on the shelf that fits it best. It opens a new
// shelf rather than waste more than half of an existing one.
func (p *Page) Place(width, height int) (x, y int, ok bool) {
	best, top := -1, 0
	for i, s := range p.shelves {
		top = s.y + s.height
		if s.height >= height && s.used+width <= p.Size && (best < 0 || s.height < p.shelves[best].height) {
			best = i
		}
	}
	hasRoom := top+height <= p.Size && width <= p.Size
	if hasRoom && (best < 0 || p.shelves[best].height > 2*height) {
		best = len(p.shelves)
		p.shelves = append(p.shelves, shelf{y: top, height: height})
	}
	if best < 0 {
		return 0, 0, false
	}
	s := &p.shelves[best]
	x = s.used
	s.used += width
	return x, s.y, true
}
