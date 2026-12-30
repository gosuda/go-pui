package desktop

import (
	"math"
	"sync"
	"sync/atomic"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/gosuda/go-pui/internal/platform"
)

const (
	resultInvalidArgument = 0x80070057
	variantUnknown        = 13
	attributeReadOnly     = 40015
)

var (
	uiaNotSupported = uiaCore.NewProc("UiaGetReservedNotSupportedValue")
	rangeID         = windows.GUID{Data1: 0x5347ad7b, Data2: 0xc355, Data3: 0x46f8, Data4: [8]byte{0xaf, 0xf5, 0x90, 0x90, 0x33, 0x58, 0x2f, 0x63}}
)

// uiaRange is a part of the text of a field, as a COM object.
type uiaRange struct {
	methods *uintptr
	element *uiaElement
	span    textSpan
	refs    atomic.Int32
}

// uiaRanges keeps the ranges that UI Automation has pointers to, like
// uiaElements.
var uiaRanges sync.Map

// newRange returns a range that the receiver has to release.
func (e *uiaElement) newRange(s textSpan) *uiaRange {
	r := &uiaRange{methods: &rangeMethods[0], element: e, span: s}
	r.refs.Store(1)
	uiaRanges.Store(r, nil)
	return r
}

func (r *uiaRange) pointer() uintptr { return uintptr(unsafe.Pointer(r)) }

func (r *uiaRange) release() int32 {
	n := r.refs.Add(-1)
	if n == 0 {
		uiaRanges.Delete(r)
	}
	return n
}

// findText returns the window, the node and the text of a text field.
func (e *uiaElement) findText() (w *Window, n *platform.AccessibleNode, text []rune, ok bool) {
	w, n, ok = e.find()
	if !ok || n == nil || n.Input == nil {
		return nil, nil, nil, false
	}
	return w, n, []rune(n.Value), true
}

// find is findText for a range, which it keeps inside the text.
func (r *uiaRange) find() (w *Window, n *platform.AccessibleNode, text []rune, ok bool) {
	w, n, text, ok = r.element.findText()
	if ok {
		r.span.clamp(len(text))
	}
	return w, n, text, ok
}

// findOther prepares a range that is an argument of a method of r.
func (r *uiaRange) findOther(other *uiaRange) (result uintptr) {
	if _, ok := uiaRanges.Load(other); !ok || other.element != r.element {
		return resultInvalidArgument
	}
	if _, _, _, ok := r.find(); !ok {
		return resultNotAvailable
	}
	other.find()
	return resultOK
}

// newArray returns a SAFEARRAY of pointers to COM objects.
func newArray(objects ...uintptr) uintptr {
	array, _, _ := safeArrayCreate.Call(variantUnknown, 0, uintptr(len(objects)))
	for i, object := range objects {
		index := int32(i)
		safeArrayPut.Call(array, uintptr(unsafe.Pointer(&index)), object) // adds a reference
	}
	return array
}

func (e *uiaElement) rangeArray(s textSpan) uintptr {
	r := e.newRange(s)
	defer r.release()
	return newArray(r.pointer())
}

func getSelection(this *uiaFace, out *uintptr) uintptr {
	*out = 0
	_, n, _, ok := this.element.findText()
	if !ok {
		return resultNotAvailable
	}
	start, end := selectedCharacters(n)
	*out = this.element.rangeArray(textSpan{min(start, end), max(start, end)})
	return resultOK
}

// getVisibleRanges returns the whole text, as InputHandler does not know which
// part is visible.
func getVisibleRanges(this *uiaFace, out *uintptr) uintptr {
	*out = 0
	_, _, text, ok := this.element.findText()
	if !ok {
		return resultNotAvailable
	}
	*out = this.element.rangeArray(textSpan{0, len(text)})
	return resultOK
}

func rangeFromChild(_ *uiaFace, _ uintptr, out *uintptr) uintptr {
	*out = 0
	return resultInvalidArgument // there are no elements in the text
}

func rangeFromPoint(this *uiaFace, x, y uint64, out *uintptr) uintptr {
	*out = 0
	w, n, text, ok := this.element.findText()
	if !ok {
		return resultNotAvailable
	}
	left, top, ok := w.fromScreen(math.Float64frombits(x), math.Float64frombits(y))
	if !ok {
		return resultNotAvailable
	}
	units, ok := n.Input.IndexAt(left, top)
	if !ok {
		return resultInvalidArgument
	}
	at := characterIndex(text, units)
	*out = this.element.newRange(textSpan{at, at}).pointer()
	return resultOK
}

func getDocumentRange(this *uiaFace, out *uintptr) uintptr {
	*out = 0
	_, _, text, ok := this.element.findText()
	if !ok {
		return resultNotAvailable
	}
	*out = this.element.newRange(textSpan{0, len(text)}).pointer()
	return resultOK
}

func getSupportedSelection(_ *uiaFace, out *int32) uintptr {
	*out = 1 // a single one, which can only be read
	return resultOK
}

// rangeMethods has the methods of ITextRangeProvider in the order of COM.
var rangeMethods []uintptr

// createRangeMethods sets rangeMethods. It must run once, like
// createFaceMethods.
func createRangeMethods() {
	// InputHandler can neither select nor scroll.
	unsupported := windows.NewCallback(func(*uiaRange) uintptr { return resultInvalidOperation })
	rangeMethods = []uintptr{
		windows.NewCallback(queryRange),
		windows.NewCallback(func(r *uiaRange) uintptr { return uintptr(r.refs.Add(1)) }),
		windows.NewCallback(func(r *uiaRange) uintptr { return uintptr(r.release()) }),
		windows.NewCallback(cloneRange), windows.NewCallback(compareRanges), windows.NewCallback(compareEndpoints),
		windows.NewCallback(expandRange), windows.NewCallback(findAttribute), windows.NewCallback(findInRange),
		windows.NewCallback(getAttribute), windows.NewCallback(getRangeBounds), windows.NewCallback(getEnclosingElement),
		windows.NewCallback(getRangeText), windows.NewCallback(moveRange), windows.NewCallback(moveEndpoint),
		windows.NewCallback(moveEndpointToRange), unsupported, unsupported, unsupported,
		windows.NewCallback(func(*uiaRange, int32) uintptr { return resultInvalidOperation }),
		windows.NewCallback(getRangeChildren),
	}
}

func queryRange(this *uiaRange, id *windows.GUID, out *uintptr) uintptr {
	if *id != unknownID && *id != rangeID {
		*out = 0
		return resultNoInterface
	}
	this.refs.Add(1)
	*out = this.pointer()
	return resultOK
}

func cloneRange(this *uiaRange, out *uintptr) uintptr {
	*out = this.element.newRange(this.span).pointer()
	return resultOK
}

func compareRanges(this, other *uiaRange, out *int32) uintptr {
	*out = 0
	switch result := this.findOther(other); {
	case result == resultInvalidArgument:
		return resultOK // a range of something else is not the same
	case result != resultOK:
		return result
	}
	if this.span == other.span {
		*out = 1
	}
	return resultOK
}

// endpoint returns the start for 0 and the end for 1.
func (r *uiaRange) endpoint(which int32) int {
	if which == 0 {
		return r.span.start
	}
	return r.span.end
}

func (r *uiaRange) setEndpoint(which int32, at int) {
	if which == 0 {
		r.span.setStart(at)
	} else {
		r.span.setEnd(at)
	}
}

func compareEndpoints(this *uiaRange, which int32, other *uiaRange, otherWhich int32, out *int32) uintptr {
	*out = 0
	if result := this.findOther(other); result != resultOK {
		return result
	}
	*out = int32(this.endpoint(which) - other.endpoint(otherWhich))
	return resultOK
}

// uiaUnit converts a TextUnit. One that go-pui does not have becomes the next
// larger one, as UI Automation requires.
func uiaUnit(unit int32) int {
	switch unit {
	case 0:
		return unitCharacter
	case 2:
		return unitWord
	case 3, 4: // lines and paragraphs
		return unitLine
	}
	return unitDocument // also the format, which is the same everywhere
}

func expandRange(this *uiaRange, unit int32) uintptr {
	_, _, text, ok := this.find()
	if !ok {
		return resultNotAvailable
	}
	this.span.start, this.span.end = textUnit(text, this.span.start, uiaUnit(unit))
	return resultOK
}

// findAttribute finds nothing, as the attributes are the same everywhere. The
// value is a VARIANT, which is passed by reference.
func findAttribute(_ *uiaRange, _ int32, _ uintptr, _ int32, out *uintptr) uintptr {
	*out = 0
	return resultOK
}

func findInRange(this *uiaRange, what *uint16, backward, ignoreCase int32, out *uintptr) uintptr {
	*out = 0
	_, _, text, ok := this.find()
	if !ok {
		return resultNotAvailable
	}
	if s, ok := this.span.find(text, []rune(windows.UTF16PtrToString(what)), backward != 0, ignoreCase != 0); ok {
		*out = this.element.newRange(s).pointer()
	}
	return resultOK
}

func getAttribute(this *uiaRange, attribute int32, out *variant) uintptr {
	*out = variant{}
	_, n, _, ok := this.find()
	if !ok {
		return resultNotAvailable
	}
	if attribute == attributeReadOnly {
		*out = newVariant(!editable(n))
		return resultOK
	}
	result, _, _ := uiaNotSupported.Call(uintptr(unsafe.Pointer(&out.value)))
	if result == resultOK {
		out.kind = variantUnknown
	}
	return result
}

// getRangeBounds returns the visible part of each line as four numbers.
func getRangeBounds(this *uiaRange, out *uintptr) uintptr {
	*out = 0
	w, n, text, ok := this.find()
	if !ok {
		return resultNotAvailable
	}
	var numbers []float64
	units := utf16Len(text[:this.span.start])
	for start := this.span.start; start < this.span.end; {
		_, end := textUnit(text, start, unitLine)
		end = min(end, this.span.end)
		next := units + utf16Len(text[start:end])
		line := platform.Range{Start: units, End: next}
		if text[end-1] == '\n' {
			line.End--
		}
		if line.Start < line.End {
			if x, y, width, height, ok := n.Input.Bounds(line); ok {
				v := n.Visible
				left, top := max(x, v.X), max(y, v.Y)
				right, bottom := min(x+width, v.X+v.Width), min(y+height, v.Y+v.Height)
				if left < right && top < bottom {
					r := w.screenRect(platform.Rect{X: left, Y: top, Width: right - left, Height: bottom - top})
					numbers = append(numbers, r.left, r.top, r.width, r.height)
				}
			}
		}
		start, units = end, next
	}
	array, _, _ := safeArrayCreate.Call(variantDouble, 0, uintptr(len(numbers)))
	for i := range numbers {
		index := int32(i)
		safeArrayPut.Call(array, uintptr(unsafe.Pointer(&index)), uintptr(unsafe.Pointer(&numbers[i])))
	}
	*out = array
	return resultOK
}

func getEnclosingElement(this *uiaRange, out *uintptr) uintptr {
	*out = 0
	if _, _, _, ok := this.find(); !ok {
		return resultNotAvailable
	}
	*out = this.element.share(faceSimple)
	return resultOK
}

// getRangeText returns at most limit UTF-16 code units, or all if it is
// negative.
func getRangeText(this *uiaRange, limit int32, out *uintptr) uintptr {
	*out = 0
	_, _, text, ok := this.find()
	if !ok {
		return resultNotAvailable
	}
	part := text[this.span.start:this.span.end]
	if limit >= 0 {
		units := int(limit)
		for i, r := range part {
			if units -= utf16.RuneLen(r); units < 0 { // do not cut a character in half
				part = part[:i]
				break
			}
		}
	}
	*out = newBSTR(string(part))
	return resultOK
}

func moveRange(this *uiaRange, unit, count int32, out *int32) uintptr {
	*out = 0
	_, _, text, ok := this.find()
	if !ok {
		return resultNotAvailable
	}
	*out = int32(this.span.move(text, uiaUnit(unit), int(count)))
	return resultOK
}

func moveEndpoint(this *uiaRange, which, unit, count int32, out *int32) uintptr {
	*out = 0
	_, _, text, ok := this.find()
	if !ok {
		return resultNotAvailable
	}
	at, moved := moveByUnit(text, this.endpoint(which), uiaUnit(unit), int(count))
	if moved != 0 {
		this.setEndpoint(which, at)
	}
	*out = int32(moved)
	return resultOK
}

func moveEndpointToRange(this *uiaRange, which int32, other *uiaRange, otherWhich int32) uintptr {
	if result := this.findOther(other); result != resultOK {
		return result
	}
	this.setEndpoint(which, other.endpoint(otherWhich))
	return resultOK
}

func getRangeChildren(_ *uiaRange, out *uintptr) uintptr {
	*out = newArray()
	return resultOK
}
