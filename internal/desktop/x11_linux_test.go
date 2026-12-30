package desktop

import "testing"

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
			if got := f.keep(s.event); got != s.keep {
				t.Errorf("%s: event %d: keep = %v, want %v", name, i, got, s.keep)
			}
		}
	}

	f := &buttonFilter{}
	for i := range uintptr(1000) {
		f.keep(event(down, mouse, 1, i))
	}
	if len(f.unmatched) != maxUnmatchedClicks {
		t.Errorf("%d unmatched events are kept, want %d", len(f.unmatched), maxUnmatchedClicks)
	}
	if f.keep(event(down, pointer, 1, 999)) {
		t.Error("the newest event is not matched after many others")
	}
}
