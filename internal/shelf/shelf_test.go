package shelf

import "testing"

func TestPagePlacesImagesWithoutOverlap(t *testing.T) {
	const size = 400
	p := Page{Size: size}
	var used [size][size]bool
	filled := 0
	for i := 0; ; i++ {
		w, h := 5+i*7%20, 5+i*11%30
		x, y, ok := p.Place(w, h)
		if !ok {
			break
		}
		filled += w * h
		for dy := range h {
			for dx := range w {
				if used[y+dy][x+dx] {
					t.Fatalf("image %d overlaps at %d,%d", i, x+dx, y+dy)
				}
				used[y+dy][x+dx] = true
			}
		}
	}
	if share := float64(filled) / (size * size); share < 0.5 {
		t.Errorf("filled only %.2f of the page", share)
	}
	if _, _, ok := (&Page{Size: 10}).Place(11, 1); ok {
		t.Error("placed an image wider than the page")
	}
}
