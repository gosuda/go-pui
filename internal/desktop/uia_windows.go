package desktop

import (
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/gosuda/go-pui/internal/platform"
)

// Results of COM methods.
const (
	resultOK               = 0
	resultNoInterface      = 0x80004002
	resultNotEnabled       = 0x80040200
	resultNotAvailable     = 0x80040201
	resultInvalidOperation = 0x80131509
)

const (
	eventFocus        = 20005
	eventInvoked      = 20009
	eventSelected     = 20012
	eventTextSelected = 20014
	eventTextChanged  = 20015
)

const (
	propertyControlType         = 30003
	propertyName                = 30005
	propertyHasFocus            = 30008
	propertyFocusable           = 30009
	propertyEnabled             = 30010
	propertyIsControl           = 30016
	propertyIsContent           = 30017
	propertyOffscreen           = 30022
	propertyValue               = 30045
	propertyValueReadOnly       = 30046
	propertyRangeValue          = 30047
	propertyRangeReadOnly       = 30048
	propertyRangeMin            = 30049
	propertyRangeMax            = 30050
	propertyExpanded            = 30070
	propertyIsSelected          = 30079
	propertyToggled             = 30086
	propertyLevel               = 30154
	propertyDescription         = 30159
	propertyHeadingLevel        = 30173
	propertyIsDialog            = 30174
	headingLevelNone      int32 = 80050
)

// reportedProperties are those whose changes are reported.
var reportedProperties = []int32{
	propertyName, propertyDescription, propertyEnabled, propertyValue, propertyValueReadOnly,
	propertyRangeValue, propertyRangeMin, propertyRangeMax, propertyExpanded, propertyIsSelected, propertyToggled,
}

var controlTypes = map[platform.Role]int32{
	platform.RoleText:        50020,
	platform.RoleButton:      50000,
	platform.RoleCheckBox:    50002,
	platform.RoleSwitch:      50000, // a button that can be toggled
	platform.RoleRadioButton: 50013,
	platform.RoleLink:        50005,
	platform.RoleHeading:     50020, // text with a heading level
	platform.RoleImage:       50006,
	platform.RoleList:        50008,
	platform.RoleListItem:    50007,
	platform.RoleTab:         50019,
	platform.RoleTabList:     50018,
	platform.RoleMenu:        50009,
	platform.RoleMenuItem:    50011,
	platform.RoleSlider:      50015,
	platform.RoleProgressBar: 50012,
	platform.RoleDialog:      50033, // a pane that is a dialog
	platform.RoleTextField:   50004,
}

const controlTypeGroup int32 = 50026

func editable(n *platform.AccessibleNode) bool { return n.Input != nil && !n.Disabled }

func selectable(n *platform.AccessibleNode) bool {
	switch n.Role {
	case platform.RoleRadioButton, platform.RoleTab:
		return true
	case platform.RoleListItem, platform.RoleMenuItem:
		return n.Selected
	}
	return false
}

func toggles(n *platform.AccessibleNode) bool {
	return n.Checked != 0 && n.Role != platform.RoleRadioButton
}

func hasValue(n *platform.AccessibleNode) bool { return n.Input != nil || n.Value != "" }

// nodeProperty returns a bool, int32, float64 or string, or nil if the element
// does not have the property.
func nodeProperty(n *platform.AccessibleNode, property int32) any {
	switch property {
	case propertyControlType:
		if t, ok := controlTypes[n.Role]; ok {
			return t
		}
		return controlTypeGroup
	case propertyName:
		return n.Label
	case propertyDescription:
		return n.Description
	case propertyHasFocus:
		return n.Focused
	case propertyFocusable:
		return n.Focusable
	case propertyEnabled:
		return !n.Disabled
	case propertyIsControl, propertyIsContent:
		return true
	case propertyOffscreen:
		return n.Visible.Width <= 0 || n.Visible.Height <= 0
	case propertyIsDialog:
		return n.Role == platform.RoleDialog
	case propertyHeadingLevel:
		if n.Role == platform.RoleHeading && n.Level >= 1 && n.Level <= 9 {
			return headingLevelNone + int32(n.Level)
		}
	case propertyLevel:
		if n.Role != platform.RoleHeading && n.Level > 0 {
			return int32(n.Level)
		}
	case propertyValue:
		if hasValue(n) {
			return n.Value
		}
	case propertyValueReadOnly:
		if hasValue(n) {
			return !editable(n)
		}
	case propertyRangeValue, propertyRangeMin, propertyRangeMax, propertyRangeReadOnly:
		if n.Range == nil {
			return nil
		}
		switch property {
		case propertyRangeValue:
			return n.Range.Value
		case propertyRangeMin:
			return n.Range.Min
		case propertyRangeMax:
			return n.Range.Max
		}
		return !n.Adjust
	case propertyExpanded:
		if n.Expanded != 0 {
			return int32(n.Expanded) - 1
		}
	case propertyIsSelected:
		if selectable(n) {
			return n.Selected || n.Checked == 2
		}
	case propertyToggled:
		if toggles(n) {
			return int32(n.Checked) - 1
		}
	}
	return nil
}

var (
	uiaCore            = windows.NewLazySystemDLL("uiautomationcore.dll")
	uiaReturnProvider  = uiaCore.NewProc("UiaReturnRawElementProvider")
	uiaHostProvider    = uiaCore.NewProc("UiaHostProviderFromHwnd")
	uiaDisconnect      = uiaCore.NewProc("UiaDisconnectProvider")
	uiaListening       = uiaCore.NewProc("UiaClientsAreListening")
	uiaRaiseEvent      = uiaCore.NewProc("UiaRaiseAutomationEvent")
	uiaRaiseProperty   = uiaCore.NewProc("UiaRaiseAutomationPropertyChangedEvent")
	uiaRaiseStructure  = uiaCore.NewProc("UiaRaiseStructureChangedEvent")
	oleAut32           = windows.NewLazySystemDLL("oleaut32.dll")
	sysAllocStringLen  = oleAut32.NewProc("SysAllocStringLen")
	sysFreeString      = oleAut32.NewProc("SysFreeString")
	safeArrayCreate    = oleAut32.NewProc("SafeArrayCreateVector")
	safeArrayPut       = oleAut32.NewProc("SafeArrayPutElement")
	childrenChanged    = uintptr(2) // StructureChangeType_ChildrenInvalidated
	providerOptions    = int32(0x22)
	runtimeIDOfElement = int32(3) // UiaAppendRuntimeId
)

// variant is a VARIANT.
type variant struct {
	kind  uint16
	_     [3]uint16
	value uint64
	_     uint64
}

const (
	variantInt    = 3
	variantDouble = 5
	variantString = 8
	variantBool   = 11
)

// newVariant converts a value of nodeProperty. The receiver frees a string.
func newVariant(value any) variant {
	switch v := value.(type) {
	case int32:
		return variant{kind: variantInt, value: uint64(uint32(v))}
	case float64:
		return variant{kind: variantDouble, value: math.Float64bits(v)}
	case string:
		return variant{kind: variantString, value: uint64(newBSTR(v))}
	case bool:
		if v {
			return variant{kind: variantBool, value: 0xffff}
		}
		return variant{kind: variantBool}
	}
	return variant{}
}

func newBSTR(s string) uintptr {
	units := append(utf16.Encode([]rune(s)), 0)
	p, _, _ := sysAllocStringLen.Call(uintptr(unsafe.Pointer(&units[0])), uintptr(len(units)-1))
	return p
}

type uiaRect struct{ left, top, width, height float64 }

// The interfaces of an element.
const (
	faceSimple = iota
	faceFragment
	faceRoot
	faceInvoke
	faceToggle
	faceExpand
	faceSelection
	faceRange
	faceValue
	faceText
	faceCount
)

var faceIDs = [faceCount]windows.GUID{
	faceSimple:    {Data1: 0xd6dd68d1, Data2: 0x86fd, Data3: 0x4332, Data4: [8]byte{0x86, 0x66, 0x9a, 0xbe, 0xde, 0xa2, 0xd2, 0x4c}},
	faceFragment:  {Data1: 0xf7063da8, Data2: 0x8359, Data3: 0x439c, Data4: [8]byte{0x92, 0x97, 0xbb, 0xc5, 0x29, 0x9a, 0x7d, 0x87}},
	faceRoot:      {Data1: 0x620ce2a5, Data2: 0xab8f, Data3: 0x40a9, Data4: [8]byte{0x86, 0xcb, 0xde, 0x3c, 0x75, 0x59, 0x9b, 0x58}},
	faceInvoke:    {Data1: 0x54fcb24b, Data2: 0xe18e, Data3: 0x47a2, Data4: [8]byte{0xb4, 0xd3, 0xec, 0xcb, 0xe7, 0x75, 0x99, 0xa2}},
	faceToggle:    {Data1: 0x56d00bd0, Data2: 0xc4f4, Data3: 0x433c, Data4: [8]byte{0xa8, 0x36, 0x1a, 0x52, 0xa5, 0x7e, 0x08, 0x92}},
	faceExpand:    {Data1: 0xd847d3a5, Data2: 0xcab0, Data3: 0x4a98, Data4: [8]byte{0x8c, 0x32, 0xec, 0xb4, 0x5c, 0x59, 0xad, 0x24}},
	faceSelection: {Data1: 0x2acad808, Data2: 0xb2d4, Data3: 0x452d, Data4: [8]byte{0xa4, 0x07, 0x91, 0xff, 0x1a, 0xd1, 0x67, 0xb2}},
	faceRange:     {Data1: 0x36dc7aef, Data2: 0x33e6, Data3: 0x4691, Data4: [8]byte{0xaf, 0xe1, 0x2b, 0xe7, 0x27, 0x4b, 0x3d, 0x33}},
	faceValue:     {Data1: 0xc7935180, Data2: 0x6fb3, Data3: 0x4201, Data4: [8]byte{0xb1, 0x74, 0x7d, 0xf7, 0x3a, 0xdb, 0xf6, 0x4a}},
	faceText:      {Data1: 0x3589c92c, Data2: 0x63f3, Data3: 0x4367, Data4: [8]byte{0x99, 0xbb, 0xad, 0xa6, 0x53, 0xb7, 0x7c, 0xf2}},
}

var unknownID = windows.GUID{Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}

// uiaFace is a COM object: a pointer to it is one to the pointer to its methods.
type uiaFace struct {
	methods *uintptr
	element *uiaElement
}

// uiaElement is the window or a node as UI Automation sees it. UI Automation
// may keep it for longer than the window does.
type uiaElement struct {
	faces  [faceCount]uiaFace
	window *Window // nil once the element is gone; only used on the main thread
	id     uint64
	refs   atomic.Int32
}

// uiaElements keeps the elements that UI Automation has pointers to, which the
// garbage collector does not see.
var uiaElements sync.Map

// element returns the element of a node or of the window.
func (w *Window) element(id uint64) *uiaElement {
	if e := w.accessibility.elements[id]; e != nil {
		return e
	}
	e := &uiaElement{window: w, id: id}
	for i, methods := range faceMethods {
		e.faces[i] = uiaFace{&methods[0], e}
	}
	e.refs.Store(1)
	uiaElements.Store(e, nil)
	w.accessibility.elements[id] = e
	return e
}

func (e *uiaElement) pointer(face int) uintptr { return uintptr(unsafe.Pointer(&e.faces[face])) }

// share returns a pointer that the receiver has to release.
func (e *uiaElement) share(face int) uintptr {
	e.refs.Add(1)
	return e.pointer(face)
}

func (e *uiaElement) release() int32 {
	n := e.refs.Add(-1)
	if n == 0 {
		uiaElements.Delete(e)
	}
	return n
}

// drop makes UI Automation forget an element that is gone.
func (e *uiaElement) drop() {
	e.window = nil
	uiaDisconnect.Call(e.pointer(faceSimple))
	e.release()
}

// find returns the window and the node, which is nil for the window itself.
func (e *uiaElement) find() (w *Window, n *platform.AccessibleNode, ok bool) {
	w = e.window
	if w == nil || w.native == nil {
		return nil, nil, false
	}
	if e.id == windowID {
		return w, nil, true
	}
	i, ok := w.accessibility.at[e.id]
	if !ok {
		return nil, nil, false
	}
	return w, &w.accessibility.nodes[i], true
}

func (e *uiaElement) raise(event int32) {
	uiaRaiseEvent.Call(e.pointer(faceSimple), uintptr(event))
}

func (e *uiaElement) raiseStructure() {
	uiaRaiseStructure.Call(e.pointer(faceSimple), childrenChanged, 0, 0)
}

func (e *uiaElement) raiseProperty(property int32, value any) {
	// A VARIANT is too large for registers, so the callee gets a pointer to it.
	var before variant
	after := newVariant(value)
	uiaRaiseProperty.Call(e.pointer(faceSimple), uintptr(property), uintptr(unsafe.Pointer(&before)), uintptr(unsafe.Pointer(&after)))
	if after.kind == variantString {
		sysFreeString.Call(uintptr(after.value))
	}
}

func clientsListen() bool {
	listening, _, _ := uiaListening.Call()
	return int32(listening) != 0
}

// returnProvider answers a request for the content of a window.
func returnProvider(hwnd, wparam, lparam uintptr, e *uiaElement) uintptr {
	var provider uintptr
	if e != nil {
		provider = e.pointer(faceSimple)
	}
	result, _, _ := uiaReturnProvider.Call(hwnd, wparam, lparam, provider)
	return result
}

// These callbacks get floating point arguments as their bits from the thunks,
// which are in assembly.
var (
	pointCallback, textPointCallback, numberCallback uintptr
	pointThunk, textPointThunk, numberThunk          uintptr
)

// faceMethods has the methods of each interface in the order of COM.
var faceMethods [faceCount][]uintptr

// createFaceMethods sets faceMethods. It must run once, as callbacks are never
// freed.
func createFaceMethods() {
	pointCallback = windows.NewCallback(elementFromPoint)
	textPointCallback = windows.NewCallback(rangeFromPoint)
	numberCallback = windows.NewCallback(setRangeValue)
	unknown := []uintptr{windows.NewCallback(queryInterface), windows.NewCallback(addRef), windows.NewCallback(release)}
	for face, methods := range [faceCount][]uintptr{
		faceSimple: {
			windows.NewCallback(getProviderOptions), windows.NewCallback(getPattern),
			windows.NewCallback(getProperty), windows.NewCallback(getHost),
		},
		faceFragment: {
			windows.NewCallback(navigate), windows.NewCallback(getRuntimeID), windows.NewCallback(getBounds),
			windows.NewCallback(getNothing), windows.NewCallback(setFocus), windows.NewCallback(getRoot),
		},
		faceRoot:   {pointThunk, windows.NewCallback(getFocus)},
		faceInvoke: {method(func(w *Window, n *platform.AccessibleNode) uintptr { return w.press(n, eventInvoked) })},
		faceToggle: {method(pressNode), getter[int32](propertyToggled)},
		faceExpand: {
			method(func(w *Window, n *platform.AccessibleNode) uintptr { return w.expand(n, 2) }),
			method(func(w *Window, n *platform.AccessibleNode) uintptr { return w.expand(n, 1) }),
			getter[int32](propertyExpanded),
		},
		faceSelection: {
			method(selectNode), method(selectNode),
			method(func(*Window, *platform.AccessibleNode) uintptr { return resultInvalidOperation }),
			boolGetter(propertyIsSelected), windows.NewCallback(getNothing),
		},
		faceRange: {
			numberThunk, getter[float64](propertyRangeValue), boolGetter(propertyRangeReadOnly),
			getter[float64](propertyRangeMax), getter[float64](propertyRangeMin), rangePart(10), rangePart(100),
		},
		faceValue: {windows.NewCallback(setValue), windows.NewCallback(getValue), boolGetter(propertyValueReadOnly)},
		faceText: {
			windows.NewCallback(getSelection), windows.NewCallback(getVisibleRanges), windows.NewCallback(rangeFromChild),
			textPointThunk, windows.NewCallback(getDocumentRange), windows.NewCallback(getSupportedSelection),
		},
	} {
		faceMethods[face] = append(slices.Clone(unknown), methods...)
	}
}

func queryInterface(this *uiaFace, id *windows.GUID, out *uintptr) uintptr {
	face := slices.Index(faceIDs[:], *id)
	if *id == unknownID {
		face = faceSimple
	}
	if face < 0 || face == faceRoot && this.element.id != windowID {
		*out = 0
		return resultNoInterface
	}
	*out = this.element.share(face)
	return resultOK
}

func addRef(this *uiaFace) uintptr  { return uintptr(this.element.refs.Add(1)) }
func release(this *uiaFace) uintptr { return uintptr(this.element.release()) }

// method returns a method without arguments that acts on a node.
func method(do func(w *Window, n *platform.AccessibleNode) uintptr) uintptr {
	return windows.NewCallback(func(this *uiaFace) uintptr {
		w, n, ok := this.element.find()
		if !ok || n == nil {
			return resultNotAvailable
		}
		return do(w, n)
	})
}

// getter returns a method that returns a property of a node, or zero.
func getter[T any](property int32) uintptr {
	return windows.NewCallback(func(this *uiaFace, out *T) uintptr {
		_, n, ok := this.element.find()
		if !ok || n == nil {
			return resultNotAvailable
		}
		*out, _ = nodeProperty(n, property).(T)
		return resultOK
	})
}

// boolGetter is a getter for a BOOL, which is as large as an int32.
func boolGetter(property int32) uintptr {
	return windows.NewCallback(func(this *uiaFace, out *int32) uintptr {
		_, n, ok := this.element.find()
		if !ok || n == nil {
			return resultNotAvailable
		}
		*out = 0
		if nodeProperty(n, property) == true {
			*out = 1
		}
		return resultOK
	})
}

// rangePart returns a method that returns a part of a range as the suggested
// change. The size does not matter, as setRangeValue always makes one step.
func rangePart(parts float64) uintptr {
	return windows.NewCallback(func(this *uiaFace, out *float64) uintptr {
		_, n, ok := this.element.find()
		if !ok || n == nil || n.Range == nil {
			return resultNotAvailable
		}
		*out = (n.Range.Max - n.Range.Min) / parts
		return resultOK
	})
}

func getProviderOptions(_ *uiaFace, out *int32) uintptr {
	*out = providerOptions // in this process, and called on the main thread
	return resultOK
}

func getPattern(this *uiaFace, pattern int32, out *uintptr) uintptr {
	*out = 0
	_, n, ok := this.element.find()
	if !ok {
		return resultNotAvailable
	}
	if n == nil {
		return resultOK
	}
	if face, ok := patternFace(n, pattern); ok {
		*out = this.element.share(face)
	}
	return resultOK
}

// patternFace returns the interface for a control pattern of a node.
func patternFace(n *platform.AccessibleNode, pattern int32) (face int, ok bool) {
	switch pattern {
	case 10000:
		return faceInvoke, n.Press && !toggles(n) && n.Role != platform.RoleRadioButton && n.Role != platform.RoleTab
	case 10002:
		return faceValue, hasValue(n)
	case 10003:
		return faceRange, n.Range != nil
	case 10005:
		return faceExpand, n.Expanded != 0
	case 10010:
		return faceSelection, selectable(n)
	case 10014:
		return faceText, n.Input != nil
	case 10015:
		return faceToggle, toggles(n)
	}
	return 0, false
}

func getProperty(this *uiaFace, property int32, out *variant) uintptr {
	*out = variant{}
	_, n, ok := this.element.find()
	if !ok {
		return resultNotAvailable
	}
	if n != nil { // the system knows the properties of the window
		*out = newVariant(nodeProperty(n, property))
	}
	return resultOK
}

func getHost(this *uiaFace, out *uintptr) uintptr {
	*out = 0
	w, n, ok := this.element.find()
	if !ok {
		return resultNotAvailable
	}
	if n != nil {
		return resultOK
	}
	result, _, _ := uiaHostProvider.Call(w.accessibility.hwnd, uintptr(unsafe.Pointer(out)))
	return result
}

// Directions of navigate.
const (
	toParent = iota
	toNext
	toPrevious
	toFirstChild
	toLastChild
)

func navigate(this *uiaFace, direction int32, out *uintptr) uintptr {
	*out = 0
	w, _, ok := this.element.find()
	if !ok {
		return resultNotAvailable
	}
	if id, ok := w.accessibility.neighbor(this.element.id, direction); ok {
		*out = w.element(id).share(faceFragment)
	}
	return resultOK
}

// neighbor returns the element in a direction from a node or the window.
func (x *windowAccessibility) neighbor(id uint64, direction int32) (uint64, bool) {
	at := -1 // of the window, as the parent of nodes
	if id != windowID {
		at = x.at[id]
	}
	parent, from, step := at, 0, 1
	switch direction {
	case toFirstChild:
	case toLastChild:
		from, step = len(x.nodes)-1, -1
	default:
		if at < 0 {
			return 0, false // the system knows what is around the window
		}
		parent = x.nodes[at].Parent
		switch direction {
		case toParent:
			if parent < 0 {
				return windowID, true
			}
			return x.nodes[parent].ID, true
		case toNext:
			from = at + 1
		case toPrevious:
			from, step = at-1, -1
		default:
			return 0, false
		}
	}
	for i := from; i >= 0 && i < len(x.nodes); i += step {
		if x.nodes[i].Parent == parent {
			return x.nodes[i].ID, true
		}
	}
	return 0, false
}

func getRuntimeID(this *uiaFace, out *uintptr) uintptr {
	*out = 0
	id := this.element.id
	if id == windowID { // the system chooses it
		return resultOK
	}
	array, _, _ := safeArrayCreate.Call(variantInt, 0, 3)
	for i, part := range [3]int32{runtimeIDOfElement, int32(id >> 32), int32(id)} {
		index := int32(i)
		safeArrayPut.Call(array, uintptr(unsafe.Pointer(&index)), uintptr(unsafe.Pointer(&part)))
	}
	*out = array
	return resultOK
}

func getBounds(this *uiaFace, out *uiaRect) uintptr {
	*out = uiaRect{}
	w, n, ok := this.element.find()
	if !ok {
		return resultNotAvailable
	}
	if n != nil {
		*out = w.screenRect(n.Bounds)
		return resultOK
	}
	*out = w.screenRect(platform.Rect{})
	if width, height, err := w.native.Size(); err == nil {
		out.width, out.height = float64(width), float64(height)
	}
	return resultOK
}

// getNothing returns null for something that an element does not have.
func getNothing(_ *uiaFace, out *uintptr) uintptr {
	*out = 0
	return resultOK
}

func setFocus(this *uiaFace) uintptr {
	w, n, ok := this.element.find()
	switch {
	case !ok:
		return resultNotAvailable
	case n == nil:
		return resultOK // the system activates the window
	case !n.Focusable:
		return resultInvalidOperation
	}
	w.request(n.ID, platform.AccessibleFocus, 0)
	return resultOK
}

func getRoot(this *uiaFace, out *uintptr) uintptr {
	*out = 0
	w, _, ok := this.element.find()
	if !ok {
		return resultNotAvailable
	}
	*out = w.element(windowID).share(faceRoot)
	return resultOK
}

func elementFromPoint(this *uiaFace, x, y uint64, out *uintptr) uintptr {
	*out = 0
	w, _, ok := this.element.find()
	if !ok {
		return resultNotAvailable
	}
	*out = w.element(w.nodeAt(math.Float64frombits(x), math.Float64frombits(y))).share(faceFragment)
	return resultOK
}

func getFocus(this *uiaFace, out *uintptr) uintptr {
	*out = 0
	w, _, ok := this.element.find()
	if !ok {
		return resultNotAvailable
	}
	if i := w.accessibility.focusedNode(); i >= 0 {
		*out = w.element(w.accessibility.nodes[i].ID).share(faceFragment)
	}
	return resultOK
}

// press presses a node, and reports the event if it is not 0.
func (w *Window) press(n *platform.AccessibleNode, event int32) uintptr {
	if n.Disabled {
		return resultNotEnabled
	}
	if !n.Press {
		return resultInvalidOperation
	}
	w.request(n.ID, platform.AccessiblePress, event)
	return resultOK
}

func pressNode(w *Window, n *platform.AccessibleNode) uintptr { return w.press(n, 0) }

// expand presses a node unless its Expanded is already as wanted.
func (w *Window) expand(n *platform.AccessibleNode, want uint8) uintptr {
	if n.Expanded == want {
		return resultOK
	}
	return w.press(n, 0)
}

func selectNode(w *Window, n *platform.AccessibleNode) uintptr {
	if nodeProperty(n, propertyIsSelected) == true {
		return resultOK
	}
	return w.press(n, 0)
}

// setRangeValue moves one step towards the value, as elements only have actions
// for that.
func setRangeValue(this *uiaFace, value uint64) uintptr {
	w, n, ok := this.element.find()
	switch {
	case !ok || n == nil || n.Range == nil:
		return resultNotAvailable
	case n.Disabled:
		return resultNotEnabled
	case !n.Adjust:
		return resultInvalidOperation
	}
	switch v := math.Float64frombits(value); {
	case v > n.Range.Value:
		w.request(n.ID, platform.AccessibleIncrement, 0)
	case v < n.Range.Value:
		w.request(n.ID, platform.AccessibleDecrement, 0)
	}
	return resultOK
}

func setValue(this *uiaFace, text *uint16) uintptr {
	w, n, ok := this.element.find()
	switch {
	case !ok || n == nil:
		return resultNotAvailable
	case n.Disabled:
		return resultNotEnabled
	case !editable(n):
		return resultInvalidOperation
	}
	w.replaceText(n.ID, windows.UTF16PtrToString(text))
	return resultOK
}

func getValue(this *uiaFace, out *uintptr) uintptr {
	*out = 0
	_, n, ok := this.element.find()
	if !ok || n == nil {
		return resultNotAvailable
	}
	*out = newBSTR(n.Value)
	return resultOK
}
