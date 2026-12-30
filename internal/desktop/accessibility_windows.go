package desktop

import (
	"errors"
	"log/slog"
	"slices"
	"sync/atomic"
	"unicode/utf16"

	"github.com/Zyko0/go-sdl3/sdl"
	"golang.org/x/sys/windows"

	"github.com/gosuda/go-pui/internal/platform"
)

// appAccessibility is empty, as UI Automation asks each window.
type appAccessibility struct{}

// windowAccessibility is what assistive technology knows about a window.
type windowAccessibility struct {
	start   func()
	act     func(id uint64, action platform.AccessibleAction) bool
	asked   bool // assistive technology wants to know the content
	started bool // start has been called

	hwnd     uintptr
	proc     uintptr // handles the messages of the window for SDL
	nodes    []platform.AccessibleNode
	at       map[uint64]int         // where each node is in nodes
	elements map[uint64]*uiaElement // that UI Automation may use
	focused  uint64                 // the last element reported to have the keyboard
}

// windowID stands for the window itself among the IDs of its nodes.
const windowID = 0

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	setWindowLongPtr = user32.NewProc("SetWindowLongPtrW")
	callWindowProc   = user32.NewProc("CallWindowProcW")
	defWindowProc    = user32.NewProc("DefWindowProcW")

	// accessibleWindows is only used on the main thread.
	accessibleWindows  = map[uintptr]*Window{}
	accessibleCallback uintptr
)

const (
	gwlpWndProc     = ^uintptr(4 - 1) // -4
	wmGetObject     = 0x3d
	uiaRootObjectID = -25
)

func (a *App) startAccessible() (stop func()) { return func() {} }

// openAccessible starts to answer assistive technology. It must be called
// before the window is shown, as assistive technology may ask only once.
func (w *Window) openAccessible() {
	hwnd, err := w.handle()
	if err != nil {
		slog.Error("go-pui: describe the window to assistive technology", "error", err)
		return
	}
	if accessibleCallback == 0 {
		accessibleCallback = windows.NewCallback(accessibleProc)
		createFaceMethods()
		createRangeMethods()
	}
	x := &w.accessibility
	x.hwnd, x.elements = hwnd, map[uint64]*uiaElement{}
	accessibleWindows[hwnd] = w
	x.proc, _, err = setWindowLongPtr.Call(hwnd, gwlpWndProc, accessibleCallback)
	if x.proc == 0 {
		delete(accessibleWindows, hwnd)
		slog.Error("go-pui: describe the window to assistive technology", "error", err)
	}
}

func (w *Window) handle() (uintptr, error) {
	properties, err := w.native.Properties()
	if err != nil {
		return 0, err
	}
	hwnd := uintptr(properties.PointerProperty(sdl.PROP_WINDOW_WIN32_HWND_POINTER))
	if hwnd == 0 {
		return 0, errors.New("the window has no handle")
	}
	return hwnd, nil
}

// accessibleProc gets the messages of all windows before SDL.
func accessibleProc(hwnd uintptr, message uint32, wparam, lparam uintptr) uintptr {
	if dropSource.app != nil {
		n, _ := diagMessages.LoadOrStore(message, new(atomic.Uint32))
		n.(*atomic.Uint32).Add(1)
	}
	w := accessibleWindows[hwnd]
	if w == nil {
		result, _, _ := defWindowProc.Call(hwnd, uintptr(message), wparam, lparam)
		return result
	}
	if message == wmGetObject && int32(lparam) == uiaRootObjectID {
		if !w.accessibility.asked {
			w.accessibility.asked = true
			w.app.Dispatch(w.showAccessible)
		}
		return returnProvider(hwnd, wparam, lparam, w.element(windowID))
	}
	result, _, _ := callWindowProc.Call(w.accessibility.proc, hwnd, uintptr(message), wparam, lparam)
	return result
}

// OnAccessible sets the functions for assistive technology. Start is called once
// it is in use, and SetAccessible then has to set the content of the window for
// each frame. Act does something to an element.
func (w *Window) OnAccessible(start func(), act func(id uint64, action platform.AccessibleAction) bool) {
	w.accessibility.start, w.accessibility.act = start, act
	w.showAccessible()
}

func (w *Window) showAccessible() {
	if x := &w.accessibility; x.asked && !x.started && x.start != nil {
		x.started = true
		x.start()
	}
}

// SetAccessible sets the accessible elements of the window, and tells assistive
// technology what has changed.
func (w *Window) SetAccessible(nodes []platform.AccessibleNode) {
	x := &w.accessibility
	if x.proc == 0 { // the window is closed, or assistive technology cannot see it
		return
	}
	old, before := x.nodes, x.at
	x.nodes, x.at = nodes, make(map[uint64]int, len(nodes))
	for i := range nodes {
		x.at[nodes[i].ID] = i
	}
	// UI Automation can ask for elements during the calls below, so everything
	// must be up to date before the first one.
	var gone []*uiaElement
	for id, e := range x.elements {
		if _, ok := x.at[id]; !ok && id != windowID {
			gone = append(gone, e)
			delete(x.elements, id)
		}
	}
	for _, e := range gone {
		e.drop()
	}
	if !clientsListen() {
		return
	}
	w.reportStructure(old, nodes)
	for i := range nodes {
		if j, ok := before[nodes[i].ID]; ok {
			w.reportChanges(&old[j], &nodes[i])
		}
	}
	w.reportFocus()
}

// reportStructure reports the elements that have other children than before.
func (w *Window) reportStructure(old, nodes []platform.AccessibleNode) {
	same := func(a, b platform.AccessibleNode) bool { return a.ID == b.ID && a.Parent == b.Parent }
	if slices.EqualFunc(old, nodes, same) {
		return
	}
	before, after := accessibleChildren(old), accessibleChildren(nodes)
	report := func(id uint64) {
		if _, ok := w.accessibility.at[id]; ok || id == windowID {
			w.element(id).raiseStructure()
		}
	}
	for id, children := range after {
		if !slices.Equal(before[id], children) {
			report(id)
		}
	}
	for id := range before {
		if len(after[id]) == 0 {
			report(id)
		}
	}
}

// accessibleChildren returns the IDs of the children of each node that has some.
func accessibleChildren(nodes []platform.AccessibleNode) map[uint64][]uint64 {
	children := map[uint64][]uint64{}
	for i := range nodes {
		parent := uint64(windowID)
		if nodes[i].Parent >= 0 {
			parent = nodes[nodes[i].Parent].ID
		}
		children[parent] = append(children[parent], nodes[i].ID)
	}
	return children
}

// reportChanges reports the properties and the text of an element that have
// changed.
func (w *Window) reportChanges(old, n *platform.AccessibleNode) {
	for _, property := range reportedProperties {
		value := nodeProperty(n, property)
		if value == nil || value == nodeProperty(old, property) {
			continue
		}
		e := w.element(n.ID)
		e.raiseProperty(property, value)
		if property == propertyIsSelected && value == true {
			e.raise(eventSelected)
		}
	}
	if n.Input == nil || old.Input == nil {
		return
	}
	if n.Value != old.Value {
		w.element(n.ID).raise(eventTextChanged)
	}
	if n.Selection != old.Selection {
		w.element(n.ID).raise(eventTextSelected)
	}
}

// reportFocus reports the element that has got the keyboard.
func (w *Window) reportFocus() {
	x := &w.accessibility
	focused := uint64(windowID)
	if w.has(sdl.WINDOW_INPUT_FOCUS) {
		if i := x.focusedNode(); i >= 0 {
			focused = x.nodes[i].ID
		}
	}
	if focused == x.focused {
		return
	}
	x.focused = focused
	if focused != windowID {
		w.element(focused).raise(eventFocus)
	}
}

func (x *windowAccessibility) focusedNode() int {
	return slices.IndexFunc(x.nodes, func(n platform.AccessibleNode) bool { return n.Focused })
}

// updateAccessible does nothing, as the system knows the title of the window.
func (w *Window) updateAccessible() {}

// focusAccessible reports that the window has got or lost the keyboard.
func (w *Window) focusAccessible() {
	if w.accessibility.started {
		w.reportFocus()
	}
}

// closeAccessible takes the window away from assistive technology.
func (w *Window) closeAccessible() {
	x := w.accessibility
	w.accessibility = windowAccessibility{}
	if x.proc == 0 {
		return
	}
	for _, e := range x.elements {
		e.window = nil // UI Automation can still ask for elements during the calls below
	}
	setWindowLongPtr.Call(x.hwnd, gwlpWndProc, x.proc)
	delete(accessibleWindows, x.hwnd)
	if x.asked {
		returnProvider(x.hwnd, 0, 0, nil) // frees what UI Automation keeps for the window
	}
	for _, e := range x.elements {
		e.drop()
	}
}

// request does something to an element after the current event, as assistive
// technology must not wait for it.
func (w *Window) request(id uint64, action platform.AccessibleAction, event int32) {
	w.app.Dispatch(func() {
		x := &w.accessibility
		if x.act == nil || !x.act(id, action) || event == 0 {
			return
		}
		if _, ok := x.at[id]; ok && clientsListen() {
			w.element(id).raise(event)
		}
	})
}

// replaceText replaces the whole text of a text field.
func (w *Window) replaceText(id uint64, text string) {
	w.app.Dispatch(func() {
		x := &w.accessibility
		if i, ok := x.at[id]; ok && editable(&x.nodes[i]) {
			n := &x.nodes[i]
			n.Input.Replace(&platform.Range{End: len(utf16.Encode([]rune(n.Value)))}, text)
		}
	})
}

// screenRect converts an area of the window to pixels of the screen.
func (w *Window) screenRect(b platform.Rect) (r uiaRect) {
	left, top, err := w.native.Position()
	if err != nil {
		return r
	}
	x, y, err := w.toNative(b.X, b.Y)
	if err != nil {
		return r
	}
	width, height, err := w.toNative(b.Width, b.Height)
	if err != nil {
		return r
	}
	return uiaRect{float64(left + x), float64(top + y), float64(width), float64(height)}
}

// fromScreen converts a position on the screen to points in the window.
func (w *Window) fromScreen(x, y float64) (left, top float64, ok bool) {
	windowX, windowY, err := w.native.Position()
	if err != nil {
		return 0, 0, false
	}
	left, top = w.toPoints(float32(x-float64(windowX)), float32(y-float64(windowY)))
	return left, top, true
}

// nodeAt returns the element in front at a position on the screen, or the window.
func (w *Window) nodeAt(x, y float64) uint64 {
	x, y, ok := w.fromScreen(x, y)
	if !ok {
		return windowID
	}
	for _, n := range slices.Backward(w.accessibility.nodes) {
		if v := n.Visible; x >= v.X && x < v.X+v.Width && y >= v.Y && y < v.Y+v.Height {
			return n.ID
		}
	}
	return windowID
}
