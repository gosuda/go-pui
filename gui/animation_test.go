package gui

import (
	"fmt"
	"testing"
	"testing/synctest"
	"time"
)

// animate draws m after each delay and returns the progress of the animation
// in those frames.
func (m *mouseTest) animate(delays ...time.Duration) (log []string) {
	m.log = nil
	for _, d := range delays {
		time.Sleep(d)
		m.draw()
	}
	return m.log
}

func (m *mouseTest) record(id string, a Animation) Element {
	return Animate(id, a, func(t float32) Element {
		m.log = append(m.log, fmt.Sprint(id, t))
		return Div()
	})
}

const quarter = 250 * time.Millisecond

func TestAnimationRunsOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMouseTest(func(m *mouseTest) Element { return m.record("a", Animation{Duration: time.Second}) })
		expectLog(t, m.log, "a0")
		expectLog(t, m.animate(quarter, 2*quarter), "a0.25", "a0.75")
		if !m.w.animations.running {
			t.Error("no further frame is requested before the end")
		}
		for _, d := range []time.Duration{quarter, time.Hour} {
			expectLog(t, m.animate(d), "a1")
			if m.w.animations.running {
				t.Errorf("still requests frames %v after the last one", d)
			}
		}
	})
}

func TestAnimationRepeats(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMouseTest(func(m *mouseTest) Element {
			return m.record("a", Animation{Duration: time.Second, Repeat: true})
		})
		expectLog(t, m.animate(quarter, 3*quarter, 10_000*time.Hour+quarter), "a0.25", "a0", "a0.25")
		if !m.w.animations.running {
			t.Error("a repeating animation stopped")
		}
	})
}

func TestAnimationStartsAgainAfterItWasGone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shown, id := true, "a"
		m := newMouseTest(func(m *mouseTest) Element {
			d := Div().Child(m.record("other", Animation{Duration: time.Second}))
			if shown {
				d.Child(m.record(id, Animation{Duration: time.Second}))
			}
			return d
		})
		expectLog(t, m.animate(quarter), "other0.25", "a0.25")
		shown = false
		expectLog(t, m.animate(quarter), "other0.5")
		shown = true
		expectLog(t, m.animate(0, quarter), "other0.5", "a0", "other0.75", "a0.25")
		id = "b"
		expectLog(t, m.animate(0), "other0.75", "b0")
	})
}

func TestAnimationWithoutMotion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var a Animation
		m := newMouseTest(func(m *mouseTest) Element { return m.record("a", a) })
		check := func(name, want string) {
			t.Helper()
			t.Log(name)
			expectLog(t, m.animate(quarter), want)
			if m.w.animations.running {
				t.Errorf("%s: requests frames", name)
			}
		}
		check("no duration", "a1")
		a.Repeat = true
		check("no duration, repeating", "a0")
		m.w.app.reduceMotion = func() bool { return true }
		a.Duration = time.Second
		check("reduced, repeating", "a0")
		a.Repeat = false
		m.w.animations = animations{}
		check("reduced", "a1")
	})
}

func TestAnimatedElementKeepsItsState(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMouseTest(func(m *mouseTest) Element {
			return Animate("a", Animation{Duration: time.Second, Easing: EaseIn}, func(t float32) Element {
				return Div().Size(Px(100 * t)).Bg(RGB(0x111111)).OnClick(m.onClick("click"))
			})
		})
		m.animate(2 * quarter)
		if got := m.scene.Quads[0].Bounds.Width; got != 50 { // 25 at scale 2
			t.Errorf("width %v, want 50", got)
		}
		m.down(10, 10)
		m.animate(quarter)
		m.up(10, 10)
		expectLog(t, m.log, "click")
	})
}

func TestEasing(t *testing.T) {
	for name, test := range map[string]struct {
		easing func(float32) float32
		want   [5]float32 // at 0, 1/4, 1/2, 3/4 and 1
	}{
		"EaseIn":       {EaseIn, [5]float32{0, 0.0625, 0.25, 0.5625, 1}},
		"EaseInOut":    {EaseInOut, [5]float32{0, 0.125, 0.5, 0.875, 1}},
		"EaseOut":      {EaseOut, [5]float32{0, 0.7626953125, 0.96875, 0.9990234375, 1}},
		"ThereAndBack": {ThereAndBack(EaseIn), [5]float32{0, 0.25, 1, 0.25, 0}},
	} {
		for i, want := range test.want {
			if got := test.easing(float32(i) / 4); got != want {
				t.Errorf("%s(%v) = %v, want %v", name, float32(i)/4, got, want)
			}
		}
	}
}
