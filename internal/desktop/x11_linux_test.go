package desktop

import (
	"testing"
	"unsafe"
)

func TestButtonFilter(t *testing.T) {
	const mouse, pointer = 4, 2
	event := func(evtype, device, button int32, time uintptr) *x11DeviceEvent {
		return &x11DeviceEvent{evtype: evtype, device: device, source: mouse, detail: button, time: time, window: 1}
	}
	down, up := int32(x11ButtonPressed), int32(x11ButtonReleased)
	otherWindow := event(down, pointer, 1, 10)
	otherWindow.window = 2
	type step struct {
		event *x11DeviceEvent
		keep  bool
	}
	for name, steps := range map[string][]step{
		"alternating":   {{event(down, mouse, 1, 10), true}, {event(down, pointer, 1, 10), false}, {event(up, mouse, 1, 90), true}, {event(up, pointer, 1, 90), false}},
		"held back":     {{event(down, mouse, 1, 10), true}, {event(up, mouse, 1, 10), true}, {event(down, pointer, 1, 10), false}, {event(up, pointer, 1, 10), false}},
		"pointer only":  {{event(down, pointer, 1, 10), true}, {event(up, pointer, 1, 11), true}},
		"other time":    {{event(down, mouse, 1, 10), true}, {event(down, pointer, 1, 11), true}},
		"left-handed":   {{event(down, mouse, 1, 10), true}, {event(down, pointer, 3, 10), false}},
		"two buttons":   {{event(down, mouse, 1, 10), true}, {event(down, mouse, 3, 10), true}, {event(down, pointer, 1, 10), false}, {event(down, pointer, 3, 10), false}},
		"other change":  {{event(down, mouse, 1, 10), true}, {event(up, pointer, 1, 10), true}},
		"other window":  {{event(down, mouse, 1, 10), true}, {otherWindow, true}},
		"only one more": {{event(down, mouse, 1, 10), true}, {event(down, pointer, 1, 10), false}, {event(down, pointer, 1, 10), true}},
		"after a gap":   {{event(down, mouse, 1, 10), true}, {event(down, mouse, 1, 20), true}, {event(down, pointer, 1, 20), false}, {event(down, pointer, 1, 10), true}},
	} {
		f := &buttonFilter{}
		for i, s := range steps {
			if got := f.keep(s.event, false); got != s.keep {
				t.Errorf("%s: event %d: keep = %v, want %v", name, i, got, s.keep)
			}
		}
	}

	f := &buttonFilter{}
	for i := range uintptr(1000) {
		f.keep(event(down, mouse, 1, i), false)
	}
	if len(f.unmatched) != maxUnmatchedClicks {
		t.Errorf("%d unmatched events are kept, want %d", len(f.unmatched), maxUnmatchedClicks)
	}
	if f.keep(event(down, pointer, 1, 999), false) {
		t.Error("the newest event is not matched after many others")
	}
}

func TestButtonFilterMovesWindow(t *testing.T) {
	const mouse, pointer = 4, 2
	f := &buttonFilter{}
	for i, s := range []struct {
		evtype, device, button int32
		time                   uintptr
		moves, keep            bool
	}{
		{x11ButtonPressed, mouse, 1, 10, true, false},
		{x11ButtonReleased, mouse, 1, 20, false, false}, // also dropped once the area is left
		{x11ButtonPressed, pointer, 1, 10, true, true},
		{x11ButtonReleased, pointer, 1, 20, true, true},
		{x11ButtonPressed, mouse, 4, 30, true, true}, // the wheel
		{x11ButtonPressed, pointer, 4, 30, true, false},
		{x11ButtonPressed, mouse, 1, 40, true, false}, // the window manager keeps the release
		{x11ButtonPressed, pointer, 1, 40, true, true},
		{x11ButtonPressed, mouse, 1, 50, false, true},
		{x11ButtonPressed, pointer, 1, 50, false, false},
		{x11ButtonReleased, mouse, 1, 60, true, true},
		{x11ButtonReleased, pointer, 1, 60, true, false},
	} {
		e := &x11DeviceEvent{evtype: s.evtype, device: s.device, source: mouse, detail: s.button, time: s.time, window: 1}
		if got := f.keep(e, s.moves); got != s.keep {
			t.Errorf("event %d: keep = %v, want %v", i, got, s.keep)
		}
	}
}

func TestKeyFilter(t *testing.T) {
	type step struct {
		keycode                      uint32
		takesText, taken, asks, keep bool
	}
	for name, steps := range map[string][]step{
		"typing":            {{39, true, true, false, true}, {0, true, true, false, true}, {39, true, true, false, true}},
		"flag is set":       {{0, false, true, false, true}, {39, true, false, true, true}, {45, true, true, false, true}},
		"flag is not set":   {{0, false, true, false, true}, {39, true, true, true, false}, {45, true, true, false, true}},
		"key without field": {{0, false, true, false, true}, {39, false, true, false, true}, {45, true, true, true, false}},
		"text in between":   {{0, false, true, false, true}, {0, true, true, false, true}, {39, true, true, true, false}},
	} {
		f := &keyFilter{}
		for i, s := range steps {
			asked := false
			keep := f.keep(s.keycode, s.takesText, func() bool { asked = true; return s.taken })
			if keep != s.keep || asked != s.asks {
				t.Errorf("%s: press %d: keep = %v, asked = %v, want %v, %v", name, i, keep, asked, s.keep, s.asks)
			}
		}
	}
	var e x11KeyEvent
	if window, keycode := unsafe.Offsetof(e.window), unsafe.Offsetof(e.keycode); window != 32 || keycode != 84 {
		t.Errorf("window at %d, keycode at %d, want 32 and 84 as in XKeyEvent", window, keycode)
	}
}
