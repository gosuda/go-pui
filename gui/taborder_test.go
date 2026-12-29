package gui

import (
	"slices"
	"testing"
)

func TestTabOrder(t *testing.T) {
	h := newHandles(6)
	stop := func(i, index int) *DivElement { return Div().TrackFocus(h[i]).TabIndex(index) }
	skipped := func(i int) *DivElement { return Div().TrackFocus(h[i]) }
	for _, tt := range []struct {
		name string
		root *DivElement
		want []int
	}{
		{"order of the elements", Div().Children(stop(0, 0), Div().Child(stop(1, 0)), stop(2, 0)), []int{0, 1, 2}},
		{"indexes", Div().Children(stop(0, 2), stop(1, -1), stop(2, 1)), []int{1, 2, 0}},
		{"not a stop", Div().Children(stop(0, 0), skipped(1), stop(2, 0)), []int{0, 2}},
		{"index without a focus", Div().Children(Div().TabIndex(0), stop(0, 0)), []int{0}},
		{"parent before child", stop(0, 0).Child(stop(1, 0)), []int{0, 1}},
		{"group", Div().Children(stop(0, 3), Div().TabGroup(2).Children(stop(1, 9), stop(2, 8)), stop(3, 1)), []int{3, 2, 1, 0}},
		{"groups with the same index", Div().Children(
			Div().TabGroup(0).Children(stop(0, 1), stop(1, 0)),
			stop(2, 0),
			Div().TabGroup(0).Children(stop(3, 1), stop(4, 0)),
		), []int{1, 0, 2, 4, 3}},
		{"nested groups", Div().Children(
			Div().TabGroup(1).Children(stop(0, 5), Div().TabGroup(2).Child(Div().Child(stop(1, 7))), stop(2, 1)),
			stop(3, 0),
		), []int{3, 2, 1, 0}},
		{"element of a group", Div().Children(stop(0, 1), stop(1, 0).TabGroup(2).Child(stop(2, 0))), []int{0, 1, 2}},
		{"hidden", Div().Children(stop(0, 0), Div().Hidden().Child(stop(1, 0)), stop(2, 0)), []int{0, 2}},
		{"one element", stop(0, 0), []int{0}},
		{"handle used twice", Div().Children(stop(0, 0), stop(1, 0), stop(0, 0), stop(2, 0)), []int{1, 0, 2}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := newMouseTest(func(*mouseTest) Element { return tt.root })
			visit := func(move func()) (got []int) {
				m.w.Blur()
				for range len(tt.want) + 1 { // the last step goes around
					move()
					got = append(got, slices.IndexFunc(h, func(h FocusHandle) bool { return h.IsFocused(m.w) }))
				}
				return got
			}
			want := append(slices.Clone(tt.want), tt.want[0])
			if got := visit(m.w.FocusNext); !slices.Equal(got, want) {
				t.Errorf("next: %v, want %v", got, want)
			}
			slices.Reverse(want)
			want = append(want[1:], want[1])
			if got := visit(m.w.FocusPrev); !slices.Equal(got, want) {
				t.Errorf("previous: %v, want %v", got, want)
			}
		})
	}
}

func TestTabOrderFromAnElementThatIsNotAStop(t *testing.T) {
	h := newHandles(4)
	m := newMouseTest(func(*mouseTest) Element {
		return Div().Children(
			Div().TrackFocus(h[0]).TabIndex(0),
			Div().TrackFocus(h[1]),
			Div().TrackFocus(h[2]).TabIndex(0),
		)
	})
	for _, tt := range []struct {
		name       string
		from       int
		next, prev int
	}{
		{"between stops", 1, 2, 0},
		{"not in the window", 3, 0, 2},
	} {
		m.w.Focus(h[tt.from])
		m.w.FocusNext()
		if !h[tt.next].IsFocused(m.w) {
			t.Errorf("%s: next is not %d", tt.name, tt.next)
		}
		m.w.Focus(h[tt.from])
		m.w.FocusPrev()
		if !h[tt.prev].IsFocused(m.w) {
			t.Errorf("%s: previous is not %d", tt.name, tt.prev)
		}
	}
}

func TestTabOrderWithoutStops(t *testing.T) {
	h := newHandles(1)[0]
	m := newMouseTest(func(*mouseTest) Element { return Div().TrackFocus(h) })
	m.w.FocusNext()
	m.w.FocusPrev()
	if h.IsFocused(m.w) {
		t.Error("an element without a TabIndex got the focus")
	}
	m.w.Focus(h)
	m.w.FocusNext()
	if !h.IsFocused(m.w) {
		t.Error("the focus went away")
	}
}
