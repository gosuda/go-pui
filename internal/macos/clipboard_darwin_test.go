package macos

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

func TestClipboardText(t *testing.T) {
	if err := loadAppKit(); err != nil {
		t.Fatal(err)
	}
	runtime.LockOSThread() // autorelease pools belong to a thread
	defer runtime.UnlockOSThread()
	pool := class("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))
	// Not the user's clipboard.
	pasteboard := class("NSPasteboard").Send(sel("pasteboardWithUniqueName"))
	defer pasteboard.Send(sel("releaseGlobally"))

	if s, ok := readText(pasteboard); ok {
		t.Errorf("a new pasteboard has %q", s)
	}
	for _, tt := range []struct{ write, want string }{
		{"한글 😀\nsecond", "한글 😀\nsecond"},
		{"a\x00b", "a\x00b"},
		{"a\xffb", "a\uFFFDb"},
		{"", ""},
	} {
		writeText(pasteboard, tt.write)
		if s, ok := readText(pasteboard); s != tt.want || !ok {
			t.Errorf("wrote %q, read %q %v", tt.write, s, ok)
		}
		// Other apps need valid UTF-8.
		data := pasteboard.Send(sel("dataForType:"), nsString(pasteboardText))
		if n := objc.Send[uint](data, sel("length")); n != uint(len(tt.want)) {
			t.Errorf("wrote %q as %d bytes, want %d", tt.write, n, len(tt.want))
		}
	}
	// Another app can write bytes that are not valid UTF-8.
	raw := []byte("a\xffb")
	pasteboard.Send(sel("clearContents"))
	pasteboard.Send(sel("setData:forType:"), class("NSData").Send(sel("dataWithBytes:length:"), unsafe.Pointer(&raw[0]), uint(len(raw))), nsString(pasteboardText))
	if s, ok := readText(pasteboard); s != "a\uFFFDb" || !ok {
		t.Errorf("read %q %v from invalid UTF-8", s, ok)
	}
	pasteboard.Send(sel("clearContents"))
	pasteboard.Send(sel("setData:forType:"), class("NSData").Send(sel("data")), nsString("public.png"))
	if s, ok := readText(pasteboard); ok {
		t.Errorf("a pasteboard with an image has the text %q", s)
	}
}
