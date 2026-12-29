package macos

import (
	"strings"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

const pasteboardText = "public.utf8-plain-text"

// ReadClipboard returns the text on the system clipboard, and whether there is
// any.
func ReadClipboard() (string, bool) {
	return readText(class("NSPasteboard").Send(sel("generalPasteboard")))
}

// WriteClipboard replaces the content of the system clipboard with text.
func WriteClipboard(text string) {
	writeText(class("NSPasteboard").Send(sel("generalPasteboard")), text)
}

func readText(pasteboard objc.ID) (string, bool) {
	data := pasteboard.Send(sel("dataForType:"), nsString(pasteboardText))
	if data == 0 {
		return "", false
	}
	text := unsafe.Slice(objc.Send[*byte](data, sel("bytes")), objc.Send[uint](data, sel("length")))
	return strings.ToValidUTF8(string(text), "\uFFFD"), true
}

// writeText uses NSData, as an NSString made from a C string ends at a zero byte.
func writeText(pasteboard objc.ID, text string) {
	text = strings.ToValidUTF8(text, "\uFFFD")
	data := class("NSData").Send(sel("dataWithBytes:length:"), unsafe.Pointer(unsafe.StringData(text)), uint(len(text)))
	pasteboard.Send(sel("clearContents"))
	pasteboard.Send(sel("setData:forType:"), data, nsString(pasteboardText))
}
