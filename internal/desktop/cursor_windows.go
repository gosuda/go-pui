package desktop

import "unsafe"

const spiGetMouseVanish = 0x1020

// hidesPointer reports whether the user wants typing to hide the pointer.
func hidesPointer() bool {
	hides := int32(1) // a BOOL, which stays true if the call fails
	_, _, _ = systemParametersInfo.Call(spiGetMouseVanish, 0, uintptr(unsafe.Pointer(&hides)), 0)
	return hides != 0
}
