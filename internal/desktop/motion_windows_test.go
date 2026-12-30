package desktop

import "testing"

func TestReduceMotion(t *testing.T) {
	const spiSetClientAreaAnimation = 0x1043
	set := func(animations bool) {
		t.Helper()
		value := uintptr(0)
		if animations {
			value = 1
		}
		// Without flags, the change is not saved in the profile of the user.
		if ok, _, err := systemParametersInfo.Call(spiSetClientAreaAnimation, 0, value, 0); ok == 0 {
			t.Fatal(err)
		}
	}
	a := &App{}
	before := a.ReduceMotion()
	defer func() { set(!before) }()
	for _, animations := range []bool{false, true, false} {
		set(animations)
		if got := a.ReduceMotion(); got == animations {
			t.Errorf("less motion = %v with animations = %v", got, animations)
		}
	}
}
