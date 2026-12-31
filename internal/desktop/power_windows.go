package desktop

import (
	"fmt"
	"log/slog"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	powerCreateRequest = kernel32.NewProc("PowerCreateRequest")
	powerSetRequest    = kernel32.NewProc("PowerSetRequest")
)

// powerReason is a REASON_CONTEXT with a simple string.
type powerReason struct {
	version, flags uint32
	text           *uint16
	_              [2]uintptr // the rest of the union
}

// PreventSleep keeps the computer awake until the function it returns is called,
// once.
func (a *App) PreventSleep(reason string) (release func()) {
	request, err := newPowerRequest(reason)
	if err != nil {
		slog.Warn("go-pui: keep the computer awake", "error", err)
		return func() {}
	}
	return func() { windows.CloseHandle(request) } // this also ends the request
}

func newPowerRequest(reason string) (windows.Handle, error) {
	text, err := windows.UTF16PtrFromString(reason)
	if err != nil {
		return 0, err
	}
	const simpleString = 1
	created, _, err := powerCreateRequest.Call(uintptr(unsafe.Pointer(&powerReason{flags: simpleString, text: text})))
	request := windows.Handle(created)
	if request == windows.InvalidHandle || request == 0 {
		return 0, fmt.Errorf("create a power request: %w", err)
	}
	const systemRequired = 1
	if ok, _, err := powerSetRequest.Call(created, systemRequired); ok == 0 {
		windows.CloseHandle(request)
		return 0, fmt.Errorf("set the power request: %w", err)
	}
	return request, nil
}
