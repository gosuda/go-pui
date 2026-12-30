package desktop

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/gosuda/go-pui/internal/platform"
)

// listenEnv has the handle of the window whose events this process prints.
const listenEnv = "GOPUI_TEST_LISTEN"

func init() {
	if hwnd, err := strconv.ParseUint(os.Getenv(listenEnv), 10, 64); err == nil {
		// Not here, as Go holds back callbacks of other threads until all init
		// functions have returned.
		scenarios["listen"] = func() error { return printEvents(uintptr(hwnd)) }
	}
	scenarios["assistive technology sees and uses the elements"] = func() error {
		var result error
		err := Run(func(a *App) error {
			w, err := openWindow(a, "accessible", 300, 200)
			if err != nil {
				return err
			}
			c := &accessibleClient{app: a, window: w}
			w.OnAccessible(func() { c.starts++ }, func(id uint64, action platform.AccessibleAction) bool {
				c.log = append(c.log, fmt.Sprint(id, " ", action))
				return true
			})
			go func() {
				result = c.check()
				a.Dispatch(a.Quit)
			}()
			return nil
		})
		return errors.Join(err, result)
	}
}

// comObject is an object of the system.
type comObject struct{ methods *[100]uintptr }

// call calls a method by its position after those of IUnknown.
//
//go:uintptrescapes
func (o *comObject) call(method int, args ...uintptr) error {
	all := append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)
	if result, _, _ := syscall.SyscallN(o.methods[3+method], all...); int32(result) < 0 {
		return fmt.Errorf("method %d: %#x", method, uint32(result))
	}
	return nil
}

// clientObjects are those that object has returned. They belong to one thread.
var clientObjects []*comObject

func releaseObjects() {
	for _, o := range clientObjects {
		syscall.SyscallN(o.methods[2], o.pointer())
	}
	clientObjects = nil
}

func (o *comObject) object(method int, args ...uintptr) (*comObject, error) {
	out := new(*comObject)
	err := o.call(method, append(args, uintptr(unsafe.Pointer(out)))...)
	runtime.KeepAlive(out)
	if err == nil && *out == nil {
		err = fmt.Errorf("method %d returned nothing", method)
	}
	if err == nil {
		clientObjects = append(clientObjects, *out)
	}
	return *out, err
}

func (o *comObject) pointer() uintptr { return uintptr(unsafe.Pointer(o)) }

// property returns the value of a property of an element.
func (o *comObject) property(id int32) (any, error) {
	v := new(variant)
	err := o.call(7, uintptr(id), uintptr(unsafe.Pointer(v)))
	return v.read(), err
}

func (v *variant) read() any {
	switch v.kind {
	case variantInt:
		return int32(v.value)
	case variantDouble:
		return math.Float64frombits(v.value)
	case variantBool:
		return uint16(v.value) != 0
	case variantString:
		return windows.UTF16PtrToString(*(**uint16)(unsafe.Pointer(&v.value)))
	}
	return nil
}

// accessibleClient uses the app through UI Automation. It must not run on the
// main thread, which answers it.
type accessibleClient struct {
	app        *App
	window     *Window
	starts     int
	log        []string
	automation *comObject
	walker     *comObject

	mu     sync.Mutex
	events []string
}

func (c *accessibleClient) main(fn func()) {
	done := make(chan struct{})
	c.app.Dispatch(func() { fn(); close(done) })
	<-done
}

func waitFor(what string, done func() bool) error {
	for range 200 {
		if done() {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return errors.New("no " + what)
}

func newAutomation() (automation *comObject, err error) {
	if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err != nil {
		return nil, err
	}
	class := windows.GUID{Data1: 0xff48dba4, Data2: 0x60ef, Data3: 0x4201, Data4: [8]byte{0xaa, 0x87, 0x54, 0x10, 0x3e, 0xef, 0x59, 0x4e}}
	id := windows.GUID{Data1: 0x30cbe57d, Data2: 0xd9d0, Data3: 0x452a, Data4: [8]byte{0xab, 0x13, 0x7a, 0xc5, 0xac, 0x48, 0x25, 0xee}}
	create := windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	result, _, _ := create.Call(uintptr(unsafe.Pointer(&class)), 0, 1, uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&automation)))
	if int32(result) < 0 {
		return nil, fmt.Errorf("create the client: %#x", uint32(result))
	}
	return automation, nil
}

// connect returns the element of the window.
func (c *accessibleClient) connect() (window *comObject, err error) {
	if c.automation, err = newAutomation(); err != nil {
		return nil, err
	}
	time.Sleep(300 * time.Millisecond)
	var starts int
	var hwnd uintptr
	c.main(func() { starts, hwnd = c.starts, c.window.accessibility.hwnd })
	if starts != 0 {
		return nil, errors.New("the tree was built although nobody uses it")
	}
	window, err = c.automation.object(3, hwnd)
	if err != nil {
		return nil, fmt.Errorf("find the window: %w", err)
	}
	if err := waitFor("start", func() bool { c.main(func() { starts = c.starts }); return starts == 1 }); err != nil {
		return nil, err
	}
	c.main(func() { c.window.showAccessible(); starts = c.starts })
	if starts != 1 {
		return nil, fmt.Errorf("start was called %d times", starts)
	}
	c.walker, err = c.automation.object(13)
	return window, err
}

// children returns the elements inside o without the title bar.
func (c *accessibleClient) children(o *comObject) (all []*comObject) {
	child, err := c.walker.object(1, o.pointer())
	for err == nil {
		if kind, _ := child.property(propertyControlType); kind != int32(50037) {
			all = append(all, child)
		}
		child, err = c.walker.object(3, child.pointer())
	}
	return all
}

func (c *accessibleClient) check() error {
	runtime.LockOSThread()
	window, err := c.connect()
	if err != nil {
		return err
	}
	input := &textField{}
	button := platform.Rect{X: 10, Y: 20, Width: 30, Height: 40}
	all := platform.Rect{Width: 300, Height: 200}
	nodes := []platform.AccessibleNode{
		{ID: 1, Parent: -1, Role: platform.RoleGroup, Label: "group", Bounds: all, Visible: all},
		{ID: 1<<40 + 2, Parent: 0, Role: platform.RoleSwitch, Label: "버튼", Description: "help", Checked: 2, Bounds: button, Visible: button, Press: true, Focusable: true},
		{ID: 3, Parent: -1, Role: platform.RoleSlider, Label: "slider", Adjust: true, Range: &platform.AccessibleRange{Value: 3, Min: 1, Max: 5}},
		{ID: 4, Parent: -1, Role: platform.RoleTextField, Label: "text", Value: "a😀 b", Input: input, Selection: platform.Range{Start: 1, End: 3},
			Bounds: textArea, Visible: textArea},
	}
	set := func(n []platform.AccessibleNode) { c.main(func() { c.window.SetAccessible(slices.Clone(n)) }) }
	set(nodes)
	top := c.children(window)
	if len(top) != 3 {
		return fmt.Errorf("%d elements in the window, want 3", len(top))
	}
	inside := c.children(top[0])
	if len(inside) != 1 {
		return fmt.Errorf("%d elements in the group, want 1", len(inside))
	}
	toggle, slider, text := inside[0], top[1], top[2]
	same := new(int32)
	if err := c.automation.call(0, toggle.pointer(), slider.pointer(), uintptr(unsafe.Pointer(same))); err != nil || *same != 0 {
		return fmt.Errorf("the switch and the slider count as the same element (%v)", err)
	}
	if parent, err := c.walker.object(0, toggle.pointer()); err != nil {
		return fmt.Errorf("parent of the switch: %w", err)
	} else if name, _ := parent.property(propertyName); name != "group" {
		return fmt.Errorf("the parent of the switch is %v", name)
	}
	if last, err := c.walker.object(4, text.pointer()); err != nil {
		return fmt.Errorf("element before the text: %w", err)
	} else if name, _ := last.property(propertyName); name != "slider" {
		return fmt.Errorf("%v is before the text", name)
	}
	for _, q := range []struct {
		of       *comObject
		property int32
		want     any
	}{
		{window, propertyName, "accessible"},
		{toggle, propertyControlType, int32(50000)},
		{toggle, propertyName, "버튼"},
		{toggle, propertyDescription, "help"},
		{toggle, propertyToggled, int32(1)},
		{toggle, propertyFocusable, true},
		{toggle, propertyEnabled, true},
		{toggle, propertyOffscreen, false},
		{slider, propertyOffscreen, true},
		{slider, propertyRangeValue, 3.0},
		{slider, propertyRangeMin, 1.0},
		{slider, propertyRangeMax, 5.0},
		{text, propertyValue, "a😀 b"},
		{text, propertyValueReadOnly, false},
	} {
		if got, err := q.of.property(q.property); err != nil || got != q.want {
			return fmt.Errorf("property %d = %v (%v), want %v", q.property, got, err, q.want)
		}
	}
	if err := c.checkPosition(toggle, button); err != nil {
		return err
	}
	if err := c.checkText(slider, text); err != nil {
		return fmt.Errorf("text: %w", err)
	}
	if err := c.checkActions(toggle, slider, text, &input.field); err != nil {
		return err
	}
	return c.checkEvents(window, toggle, nodes, set)
}

func (c *accessibleClient) checkPosition(toggle *comObject, button platform.Rect) error {
	var want uiaRect
	c.main(func() { want = c.window.screenRect(button) })
	r := new([4]int32) // a RECT
	if err := toggle.call(40, uintptr(unsafe.Pointer(r))); err != nil {
		return fmt.Errorf("bounds: %w", err)
	}
	if got := (uiaRect{float64(r[0]), float64(r[1]), float64(r[2] - r[0]), float64(r[3] - r[1])}); got != want {
		return fmt.Errorf("bounds %v, want %v", got, want)
	}
	point := uintptr(uint32(r[0]+5)) | uintptr(uint32(r[1]+5))<<32 // a POINT
	at, err := c.automation.object(4, point)
	if err != nil {
		return fmt.Errorf("element at a point: %w", err)
	}
	if name, _ := at.property(propertyName); name != "버튼" {
		return fmt.Errorf("%v is at the position of the switch", name)
	}
	return nil
}

func (c *accessibleClient) checkActions(toggle, slider, text *comObject, input *field) error {
	if err := toggle.call(0); err != nil {
		return fmt.Errorf("focus: %w", err)
	}
	if slider.call(0) == nil {
		return errors.New("an element took the focus although it cannot")
	}
	pattern := func(o *comObject, id uintptr) *comObject {
		p, err := o.object(13, id)
		if err != nil {
			return nil
		}
		return p
	}
	toggles, values, texts := pattern(toggle, 10015), pattern(slider, 10003), pattern(text, 10002)
	if toggles == nil || values == nil || texts == nil {
		return errors.New("a control pattern is missing")
	}
	if pattern(slider, 10015) != nil || pattern(toggle, 10000) != nil {
		return errors.New("an element has a control pattern that does not fit")
	}
	replacement := newBSTR("new")
	defer sysFreeString.Call(replacement)
	// SyscallN also passes the first arguments in floating point registers on amd64.
	err := errors.Join(toggles.call(0), values.call(0, uintptr(math.Float64bits(4.5))), values.call(0, uintptr(math.Float64bits(1.5))),
		texts.call(0, replacement))
	if err != nil {
		return fmt.Errorf("actions: %w", err)
	}
	var log []string
	c.main(func() { log = append(slices.Clone(c.log), input.log...) })
	const focus = "1099511627778 1"
	if len(log) > 1 && log[0] == focus && log[1] == focus {
		log = log[1:] // the system may ask for the focus twice, but must not press twice
	}
	want := []string{focus, "1099511627778 0", "3 2", "3 3", `replace &{0 5} "new"`}
	if !slices.Equal(log, want) {
		return fmt.Errorf("actions %q, want %q", log, want)
	}
	return nil
}

// eventHandler is a COM object that gets events.
type eventHandler struct {
	methods *[4]uintptr
	id      windows.GUID
}

func (h *eventHandler) pointer() uintptr { return uintptr(unsafe.Pointer(h)) }

var eventHandlers []*eventHandler // keeps them from the garbage collector

func newEventHandler(id windows.GUID, handle any) *eventHandler {
	h := &eventHandler{id: id, methods: &[4]uintptr{
		windows.NewCallback(func(this *eventHandler, id *windows.GUID, out **eventHandler) uintptr {
			if *id != unknownID && *id != this.id {
				*out = nil
				return resultNoInterface
			}
			*out = this
			return resultOK
		}),
		windows.NewCallback(func(*eventHandler) uintptr { return 1 }),
		windows.NewCallback(func(*eventHandler) uintptr { return 1 }),
		windows.NewCallback(handle),
	}}
	eventHandlers = append(eventHandlers, h)
	return h
}

// listen starts a process that listens to the window, as assistive technology
// does. The function it returns ends the process.
func (c *accessibleClient) listen() (stop func() error, err error) {
	var hwnd uintptr
	c.main(func() { hwnd = c.window.accessibility.hwnd })
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), fmt.Sprint(listenEnv, "=", hwnd), scenarioEnv+"=listen")
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = os.Stderr
	output, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	lines := bufio.NewScanner(output)
	for lines.Scan() && lines.Text() != "ready" {
		if !strings.HasPrefix(lines.Text(), "focus ") { // of another window
			return nil, fmt.Errorf("the listener says %q", lines.Text())
		}
	}
	if lines.Text() != "ready" {
		return nil, fmt.Errorf("the listener has ended: %w", errors.Join(lines.Err(), cmd.Wait()))
	}
	read := make(chan struct{})
	go func() {
		defer close(read)
		for lines.Scan() {
			c.mu.Lock()
			c.events = append(c.events, lines.Text())
			c.mu.Unlock()
		}
	}()
	return func() error {
		input.Close()
		<-read
		return cmd.Wait()
	}, nil
}

// printEvents prints the events of a window until the standard input ends.
func printEvents(hwnd uintptr) error {
	runtime.LockOSThread()
	automation, err := newAutomation()
	if err != nil {
		return err
	}
	window, err := automation.object(3, hwnd)
	if err != nil {
		return fmt.Errorf("find the window: %w", err)
	}
	var mu sync.Mutex
	report := func(event string) uintptr {
		mu.Lock()
		defer mu.Unlock()
		fmt.Println(event)
		return resultOK
	}
	if err := listenTo(automation, window, report); err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	report("ready")
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		return err
	}
	return automation.call(38)
}

func listenTo(automation, window *comObject, report func(event string) uintptr) error {
	const subtree = 7
	properties := []int32{propertyName, propertyValue, propertyRangeValue, propertyToggled}
	changed := newEventHandler(
		windows.GUID{Data1: 0x40cd37d4, Data2: 0xc756, Data3: 0x4b0c, Data4: [8]byte{0x8c, 0x6f, 0xbd, 0xdf, 0xee, 0xb1, 0x3b, 0x50}},
		func(_ *eventHandler, _ *comObject, property int32, value *variant) uintptr { // by reference on amd64
			return report(fmt.Sprint(property, " ", value.read()))
		})
	structure := newEventHandler(
		windows.GUID{Data1: 0xe81d1b4e, Data2: 0x11c5, Data3: 0x42f8, Data4: [8]byte{0x97, 0x54, 0xe7, 0x03, 0x6c, 0x79, 0xf0, 0x54}},
		func(_ *eventHandler, sender *comObject, change int32, _ uintptr) uintptr {
			name, _ := sender.property(propertyName)
			return report(fmt.Sprint("structure ", name, " ", change))
		})
	focus := newEventHandler(
		windows.GUID{Data1: 0xc270f6b5, Data2: 0x5c69, Data3: 0x4290, Data4: [8]byte{0x97, 0x45, 0x7a, 0x7f, 0x97, 0x16, 0x94, 0x68}},
		func(_ *eventHandler, sender *comObject) uintptr {
			name, _ := sender.property(propertyName)
			return report(fmt.Sprint("focus ", name))
		})
	text := newEventHandler(
		windows.GUID{Data1: 0x146c3c17, Data2: 0xf12e, Data3: 0x4e22, Data4: [8]byte{0x8c, 0x27, 0xf8, 0x94, 0xb9, 0xb7, 0x9c, 0x69}},
		func(_ *eventHandler, sender *comObject, event int32) uintptr {
			name, _ := sender.property(propertyName)
			return report(fmt.Sprint("event ", name, " ", event))
		})
	return errors.Join(
		automation.call(29, eventTextChanged, window.pointer(), subtree, 0, text.pointer()),
		automation.call(29, eventTextSelected, window.pointer(), subtree, 0, text.pointer()),
		automation.call(31, window.pointer(), subtree, 0, changed.pointer(), uintptr(unsafe.Pointer(&properties[0])), uintptr(len(properties))),
		automation.call(34, window.pointer(), subtree, 0, structure.pointer()),
		automation.call(36, 0, focus.pointer()),
	)
}

// expectEvents compares the events since the last call. The focus is left out,
// as the system also reports that of other windows.
func (c *accessibleClient) expectEvents(want ...string) error {
	other := func(e string) bool { return strings.HasPrefix(e, "focus ") }
	_ = waitFor("events", func() bool { // a missing one is reported below
		c.mu.Lock()
		defer c.mu.Unlock()
		c.events = slices.DeleteFunc(c.events, other)
		return len(c.events) >= len(want)
	})
	time.Sleep(300 * time.Millisecond) // for events that should not come
	c.mu.Lock()
	defer c.mu.Unlock()
	got := slices.DeleteFunc(c.events, other)
	c.events = nil
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		return fmt.Errorf("events %q, want %q", got, want)
	}
	return nil
}

func (c *accessibleClient) checkEvents(window, toggle *comObject, nodes []platform.AccessibleNode, set func([]platform.AccessibleNode)) error {
	stop, err := c.listen()
	if err != nil {
		return err
	}
	set(nodes)
	if err := c.expectEvents(); err != nil {
		return fmt.Errorf("without a change: %w", err)
	}
	nodes[1].Label, nodes[1].Checked = "off", 1
	nodes[2].Range = &platform.AccessibleRange{Value: 4, Min: 1, Max: 5}
	nodes[3].Value = "a한 b"
	set(nodes)
	if err := c.expectEvents("30005 off", "30086 0", "30047 4", "30045 a한 b", "event text 20015"); err != nil {
		return err
	}
	nodes[3].Selection = platform.Range{Start: 2, End: 2}
	set(nodes)
	if err := c.expectEvents("event text 20014"); err != nil {
		return err
	}
	c.main(c.window.Activate)
	nodes[1].Focused = true
	err = waitFor("focus event", func() bool {
		set(nodes)
		c.mu.Lock()
		defer c.mu.Unlock()
		return slices.Contains(c.events, "focus off")
	})
	if err != nil {
		c.mu.Lock()
		defer c.mu.Unlock()
		return fmt.Errorf("%w, but %q", err, c.events)
	}
	if err := c.expectEvents(); err != nil {
		return fmt.Errorf("after the focus: %w", err)
	}
	set(nodes[:3]) // without the text
	if err := c.expectEvents("structure accessible 2"); err != nil {
		return err
	}
	if n := len(c.children(window)); n != 2 {
		return fmt.Errorf("%d elements are left, want 2", n)
	}
	if err := stop(); err != nil {
		return fmt.Errorf("stop listening: %w", err)
	}
	c.main(c.window.Close)
	if name, err := toggle.property(propertyName); err == nil {
		return fmt.Errorf("an element of a closed window is still called %v", name)
	}
	releaseObjects()
	var left []string
	err = waitFor("release", func() bool {
		left = nil
		uiaElements.Range(func(e, _ any) bool {
			left = append(left, fmt.Sprint(e.(*uiaElement).id, " has ", e.(*uiaElement).refs.Load()))
			return true
		})
		uiaRanges.Range(func(r, _ any) bool {
			left = append(left, fmt.Sprint("range ", r.(*uiaRange).span, " has ", r.(*uiaRange).refs.Load()))
			return true
		})
		return len(left) == 0
	})
	if err != nil {
		return fmt.Errorf("elements of a closed window are left, with references: %q", left)
	}
	return nil
}

// textArea is where a textField is in the window.
var textArea = platform.Rect{X: 60, Y: 20, Width: 45, Height: 40}

// textField is a field with a text whose UTF-16 code units are 10 points wide.
type textField struct{ field }

func (*textField) Bounds(r platform.Range) (x, y, width, height float64, ok bool) {
	return textArea.X + 10*float64(r.Start), textArea.Y, 10 * float64(r.End-r.Start), 16, true
}

func (*textField) IndexAt(x, y float64) (int, bool) {
	return int((x - textArea.X) / 10), x >= textArea.X && y >= textArea.Y
}

// textRange is an IUIAutomationTextRange.
type textRange struct{ *comObject }

func (r textRange) text(limit int32) (string, error) {
	out := new(*uint16)
	if err := r.call(9, uintptr(limit), uintptr(unsafe.Pointer(out))); err != nil {
		return "", err
	}
	defer sysFreeString.Call(uintptr(unsafe.Pointer(*out)))
	return windows.UTF16PtrToString(*out), nil
}

// number calls a method that returns an int or a BOOL.
func (r textRange) number(method int, args ...uintptr) (int32, error) {
	out := new(int32)
	err := r.call(method, append(args, uintptr(unsafe.Pointer(out)))...)
	runtime.KeepAlive(out)
	return *out, err
}

// expect checks the text of the range after an action.
func (r textRange) expect(what, want string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	if got, err := r.text(-1); err != nil || got != want {
		return fmt.Errorf("%s: got %q (%v), want %q", what, got, err, want)
	}
	return nil
}

// only returns the range in an array with one.
func (c *accessibleClient) only(pattern *comObject, method int) (textRange, error) {
	array, err := pattern.object(method)
	if err != nil {
		return textRange{}, err
	}
	if n, err := (textRange{array}).number(0); err != nil || n != 1 {
		return textRange{}, fmt.Errorf("%d ranges (%v), want 1", n, err)
	}
	r, err := array.object(1, 0)
	return textRange{r}, err
}

// checkText reads the text "a😀 b", in which the emoji is selected.
func (c *accessibleClient) checkText(slider, text *comObject) error {
	const character, word, line, document = 0, 2, 3, 6
	if p, err := slider.object(13, 10014); err == nil {
		return fmt.Errorf("a slider has a text: %v", p)
	}
	pattern, err := text.object(13, 10014)
	if err != nil {
		return err
	}
	if kind, err := (textRange{pattern}).number(5); err != nil || kind != 1 {
		return fmt.Errorf("supported selection %d (%v), want 1", kind, err)
	}
	selection, err := c.only(pattern, 2)
	if err := selection.expectIf("selection", "😀", err); err != nil {
		return err
	}
	visible, err := c.only(pattern, 3)
	if err := visible.expectIf("visible text", "a😀 b", err); err != nil {
		return err
	}
	o, err := pattern.object(4)
	all := textRange{o}
	if err := all.expectIf("whole text", "a😀 b", err); err != nil {
		return err
	}
	for limit, want := range []string{"", "a", "a", "a😀"} { // never half an emoji
		if got, err := all.text(int32(limit)); err != nil || got != want {
			return fmt.Errorf("%d units: %q (%v), want %q", limit, got, err, want)
		}
	}
	if element, err := all.object(8); err != nil {
		return fmt.Errorf("element: %w", err)
	} else if name, _ := element.property(propertyName); name != "text" {
		return fmt.Errorf("the range belongs to %v", name)
	}

	o, err = all.object(0)
	part := textRange{o}
	if err := part.expectIf("copy", "a😀 b", err); err != nil {
		return err
	}
	if same, err := part.number(1, all.pointer()); err != nil || same != 1 {
		return fmt.Errorf("the copy is not the same (%v)", err)
	}
	if err := part.expect("first character", "a", part.call(3, character)); err != nil {
		return err
	}
	if same, err := part.number(1, all.pointer()); err != nil || same != 0 {
		return fmt.Errorf("the first character is the same as the text (%v)", err)
	}
	if n, err := part.number(2, 1, all.pointer(), 1); err != nil || n >= 0 {
		return fmt.Errorf("the first character ends %d after the text (%v)", n, err)
	}
	for _, step := range []struct {
		what   string
		method int
		args   []uintptr
		moved  int32
		want   string
	}{
		{"next character", 10, []uintptr{character, 1}, 1, "😀"},
		{"last word", 10, []uintptr{word, 5}, 1, "b"},
		{"word before", 10, []uintptr{word, ^uintptr(0)}, -1, "a😀 "},
		{"end a character earlier", 11, []uintptr{1, character, ^uintptr(0)}, -1, "a😀"},
		{"start a character later", 11, []uintptr{0, character, 1}, 1, "😀"},
	} {
		moved, err := part.number(step.method, step.args...)
		if err := part.expect(step.what, step.want, err); err != nil {
			return err
		}
		if moved != step.moved {
			return fmt.Errorf("%s: moved by %d, want %d", step.what, moved, step.moved)
		}
	}
	if err := c.checkTextBounds(pattern, part); err != nil {
		return err
	}
	if err := part.expect("end at that of the text", "😀 b", part.call(12, 1, all.pointer(), 1)); err != nil {
		return err
	}
	if err := part.expect("line", "a😀 b", part.call(3, line)); err != nil {
		return err
	}
	if err := part.expect("document", "a😀 b", part.call(3, document)); err != nil {
		return err
	}

	what := newBSTR("B")
	defer sysFreeString.Call(what)
	if _, err := all.object(5, what, 0, 0); err == nil {
		return errors.New("found B, which is not in the text")
	}
	o, err = all.object(5, what, 0, 1)
	if err := (textRange{o}).expectIf("find in any case", "b", err); err != nil {
		return err
	}
	readOnly := new(variant)
	if err := all.call(6, attributeReadOnly, uintptr(unsafe.Pointer(readOnly))); err != nil || readOnly.read() != false {
		return fmt.Errorf("read only: %v (%v), want false", readOnly.read(), err)
	}
	font := new(variant)
	if err := all.call(6, 40005, uintptr(unsafe.Pointer(font))); err != nil || font.kind != variantUnknown {
		return fmt.Errorf("font: kind %d (%v), want an object for no support", font.kind, err)
	}
	clientObjects = append(clientObjects, *(**comObject)(unsafe.Pointer(&font.value)))
	if all.call(13) == nil {
		return errors.New("selected a text although that is not supported")
	}
	return nil
}

// expectIf is expect for a range that may be missing because of an error.
func (r textRange) expectIf(what, want string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return r.expect(what, want, nil)
}

// checkTextBounds checks the position of the emoji, and what is there.
func (c *accessibleClient) checkTextBounds(pattern *comObject, emoji textRange) error {
	var want uiaRect
	c.main(func() {
		want = c.window.screenRect(platform.Rect{X: textArea.X + 10, Y: textArea.Y, Width: 20, Height: 16})
	})
	array := new(uintptr)
	if err := emoji.call(7, uintptr(unsafe.Pointer(array))); err != nil {
		return fmt.Errorf("bounds: %w", err)
	}
	defer oleAut32.NewProc("SafeArrayDestroy").Call(*array)
	var got uiaRect
	for i, number := range []*float64{&got.left, &got.top, &got.width, &got.height} {
		index := int32(i)
		result, _, _ := oleAut32.NewProc("SafeArrayGetElement").Call(*array, uintptr(unsafe.Pointer(&index)), uintptr(unsafe.Pointer(number)))
		if int32(result) < 0 {
			return fmt.Errorf("bounds: number %d: %#x", i, uint32(result))
		}
	}
	if got != want {
		return fmt.Errorf("bounds %v, want %v", got, want)
	}
	x, y := int32(want.left+want.width+want.width/4), int32(want.top+want.height/2)
	o, err := pattern.object(0, uintptr(uint32(x))|uintptr(uint32(y))<<32) // a POINT
	if err != nil {
		return fmt.Errorf("range at a point: %w", err)
	}
	at := textRange{o}
	return at.expect("character at a point", " ", at.call(3, 0))
}
