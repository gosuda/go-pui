package gui

import (
	"image"
	"image/color"
	"image/gif"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

var gifPalette = color.Palette{color.Transparent, color.RGBA{255, 0, 0, 255}, color.RGBA{0, 255, 0, 255}, color.RGBA{0, 0, 255, 255}}

// gifFrame fills r with a color of the palette.
func gifFrame(r image.Rectangle, index uint8) *image.Paletted {
	m := image.NewPaletted(r, gifPalette)
	for i := range m.Pix {
		m.Pix[i] = index
	}
	return m
}

// testGIF is red for 200 ms, green for 100 ms and blue for 300 ms.
func testGIF(loopCount int) *Image {
	r := image.Rect(0, 0, 1, 1)
	return NewGIF(&gif.GIF{
		Image:     []*image.Paletted{gifFrame(r, 1), gifFrame(r, 2), gifFrame(r, 3)},
		Delay:     []int{20, 10, 30},
		LoopCount: loopCount,
	})
}

// letters names the color of each pixel.
func letters(i *Image) string {
	var s []byte
	for p := range slices.Chunk(i.texture.Pixels, 4) {
		switch [4]byte(p) {
		case [4]byte{}:
			s = append(s, '.')
		case [4]byte{255, 0, 0, 255}:
			s = append(s, 'r')
		case [4]byte{0, 255, 0, 255}:
			s = append(s, 'g')
		case [4]byte{0, 0, 255, 255}:
			s = append(s, 'b')
		default:
			s = append(s, '?')
		}
	}
	return string(s)
}

func TestGIFFramesBuildOnEachOther(t *testing.T) {
	all, left, right := image.Rect(0, 0, 3, 1), image.Rect(0, 0, 1, 1), image.Rect(2, 0, 3, 1)
	hole := gifFrame(all, 0)
	hole.Pix[1] = 3
	i := NewGIF(&gif.GIF{
		Image:    []*image.Paletted{gifFrame(all, 1), gifFrame(left, 2), gifFrame(right, 3), gifFrame(right, 2), hole},
		Delay:    make([]int, 5),
		Disposal: []byte{gif.DisposalNone, gif.DisposalPrevious, gif.DisposalBackground, 0, 0},
	})
	var got []string
	for _, f := range i.playback.frames {
		got = append(got, letters(f))
	}
	if want := []string{"rrr", "grr", "rrb", "rrg", "rbg"}; !slices.Equal(got, want) {
		t.Errorf("frames %q, want %q", got, want)
	}

	i = NewGIF(&gif.GIF{
		Image:    []*image.Paletted{gifFrame(left, 1), gifFrame(left, 0)},
		Delay:    []int{1, 2},
		Disposal: []byte{gif.DisposalBackground, 0},
		Config:   image.Config{Width: 2, Height: 1},
	})
	if a, b := letters(i.playback.frames[0]), letters(i.playback.frames[1]); a != "r." || b != ".." {
		t.Errorf("frames %q, %q, want r. and ..", a, b)
	}
	if want := []time.Duration{100 * time.Millisecond, 120 * time.Millisecond}; !slices.Equal(i.playback.ends, want) {
		t.Errorf("ends %v, want %v", i.playback.ends, want)
	}
}

func TestGIFWithoutAnimation(t *testing.T) {
	if w, h := NewGIF(&gif.GIF{}).Size(); w != 0 || h != 0 {
		t.Errorf("empty GIF is %dx%d", w, h)
	}
	i := NewGIF(&gif.GIF{Image: []*image.Paletted{gifFrame(image.Rect(0, 0, 2, 1), 2)}, Delay: []int{5}})
	if i.playback != nil || letters(i) != "gg" {
		t.Errorf("one frame: %q, playback %v", letters(i), i.playback)
	}
}

func TestGIFRounds(t *testing.T) {
	const ms = time.Millisecond
	for _, tt := range []struct {
		loopCount int
		elapsed   time.Duration
		want      string
		next      time.Duration
	}{
		{0, 0, "r", 200 * ms},
		{0, 199 * ms, "r", 1 * ms},
		{0, 200 * ms, "g", 100 * ms},
		{0, 300 * ms, "b", 300 * ms},
		{0, 6250 * ms, "g", 50 * ms},
		{-1, 299 * ms, "g", 1 * ms},
		{-1, 300 * ms, "b", 0},
		{-1, time.Hour, "b", 0},
		{1, 600 * ms, "r", 200 * ms},
		{1, 899 * ms, "g", 1 * ms},
		{1, 900 * ms, "b", 0},
	} {
		frame, next := testGIF(tt.loopCount).playback.at(tt.elapsed)
		if got := letters(frame); got != tt.want || next != tt.next {
			t.Errorf("loop count %d after %v: %s for %v, want %s for %v", tt.loopCount, tt.elapsed, got, next, tt.want, tt.next)
		}
	}
}

func TestImgPlaysAGIF(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const ms = time.Millisecond
		image, other := testGIF(0), testGIF(0)
		left, moving := Px(0), false
		var waits []time.Duration
		stopped := 0
		m := newMouseTest(func(m *mouseTest) Element {
			m.w.app.after = func(d time.Duration, _ func()) func() {
				waits = append(waits, d)
				return func() { stopped++ }
			}
			root := Div().SizeFull().Child(Img(image).Absolute().Top(Px(0)).Left(left).Size(Px(10)))
			if moving {
				root.Child(m.record("a", Animation{Duration: time.Hour}))
			}
			return root
		})
		check := func(step, want string, wait ...time.Duration) {
			t.Helper()
			waits, stopped = nil, 0
			m.draw()
			got := ""
			for _, texture := range m.scene.Textures {
				got += letters(&Image{texture: texture})
			}
			if got != want || !slices.Equal(waits, wait) {
				t.Errorf("%s: %q, waits %v, want %q, %v", step, got, waits, want, wait)
			}
		}
		check("start", "r", 200*ms)
		if stopped != 1 {
			t.Errorf("stopped %d waits of the frame before, want 1", stopped)
		}
		time.Sleep(250 * ms)
		check("second frame", "g", 50*ms)
		left = Px(200)
		check("outside the window", "")
		if stopped != 1 {
			t.Errorf("stopped %d waits when it left the window, want 1", stopped)
		}
		check("still outside", "")
		if stopped != 0 {
			t.Errorf("stopped %d waits again, want 0", stopped)
		}
		time.Sleep(100 * ms)
		left = Px(0)
		check("back in the window", "b", 250*ms)
		moving = true
		check("with an animation", "b")
		moving = false
		image = other
		check("another image", "r", 200*ms)
		time.Sleep(200 * ms)
		m.w.app.reduceMotion = func() bool { return true }
		check("reduced motion", "r")
	})
}

func TestFinishedGIFDoesNotStopAnother(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		once, endless := testGIF(-1), testGIF(0)
		var waits []time.Duration
		m := newMouseTest(func(m *mouseTest) Element {
			m.w.app.after = func(d time.Duration, _ func()) func() { waits = append(waits, d); return func() {} }
			return Div().Child(Img(endless).Size(Px(10))).Child(Img(once).Size(Px(10)))
		})
		time.Sleep(400 * time.Millisecond)
		waits = nil
		m.draw()
		if want := []time.Duration{200 * time.Millisecond}; !slices.Equal(waits, want) {
			t.Errorf("waits %v, want %v", waits, want)
		}
	})
}

func TestEarliestGIFFrameIsNext(t *testing.T) {
	r := image.Rect(0, 0, 1, 1)
	fast := NewGIF(&gif.GIF{Image: []*image.Paletted{gifFrame(r, 1), gifFrame(r, 2)}, Delay: []int{3, 3}})
	for _, images := range [][]*Image{{testGIF(0), fast}, {fast, testGIF(0)}} {
		var waits []time.Duration
		newMouseTest(func(m *mouseTest) Element {
			m.w.app.after = func(d time.Duration, _ func()) func() { waits = append(waits, d); return func() {} }
			return Div().Child(Img(images[0]).Size(Px(10))).Child(Img(images[1]).Size(Px(10)))
		})
		if want := []time.Duration{30 * time.Millisecond}; !slices.Equal(waits, want) {
			t.Errorf("waits %v, want %v", waits, want)
		}
	}
}
