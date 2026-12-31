package gui

import (
	"slices"
	"testing"
)

func TestOnActiveChange(t *testing.T) {
	w := &Window{}
	w.setActive(true) // without a function
	var got []bool
	w.OnActiveChange(func(active bool) { got = append(got, active) })
	for _, active := range []bool{true, false, false, true, true} {
		w.setActive(active)
	}
	if want := []bool{false, true}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
