package desktop

import "unsafe"

const spiGetClientAreaAnimation = 0x1042

var systemParametersInfo = user32.NewProc("SystemParametersInfoW")

// ReduceMotion reports whether the user has turned off animations in Windows.
func (a *App) ReduceMotion() bool {
	animations := int32(1) // a BOOL, which stays true if the call fails
	_, _, _ = systemParametersInfo.Call(spiGetClientAreaAnimation, 0, uintptr(unsafe.Pointer(&animations)), 0)
	return animations == 0
}

// watchMotion does nothing, as ReduceMotion asks Windows each time.
func (a *App) watchMotion() (stop func()) { return func() {} }
