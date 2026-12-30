package desktop

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/gosuda/go-pui/internal/platform"
)

func init() {
	scenarios["assistive technology sees and uses the elements"] = func() error {
		dir := os.Getenv("GOPUI_TEST_DIR")
		if dir == "" {
			return restartWithBus()
		}
		defer os.RemoveAll(dir)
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

// restartWithBus starts the test again with its own session bus. The home
// directory is new, as the bus keeps there whether assistive technology is used.
func restartWithBus() error {
	run, err := exec.LookPath("dbus-run-session")
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "accessible")
	if err != nil {
		return err
	}
	for _, name := range []string{"GOPUI_TEST_DIR", "HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_RUNTIME_DIR"} {
		if err := os.Setenv(name, dir); err != nil {
			return err
		}
	}
	return syscall.Exec(run, append([]string{run, "--", self}, os.Args[1:]...), os.Environ())
}

// accessibleClient uses the app through the bus. It must not run on the main
// thread, which answers it.
type accessibleClient struct {
	app    *App
	window *Window
	starts int
	log    []string
	bus    *dbus.Conn
	events chan *dbus.Signal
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

func (c *accessibleClient) connect() error {
	session, err := dbus.ConnectSessionBus()
	if err != nil {
		return err
	}
	status := session.Object("org.a11y.Bus", "/org/a11y/bus")
	var address string
	if err := status.Call("org.a11y.Bus.GetAddress", 0).Store(&address); err != nil {
		return err
	}
	time.Sleep(300 * time.Millisecond)
	starts := 0
	c.main(func() { starts = c.starts })
	if starts != 0 {
		return errors.New("the tree was built although nobody uses it")
	}
	if err := status.SetProperty("org.a11y.Status.IsEnabled", dbus.MakeVariant(true)); err != nil {
		return err
	}
	if err := waitFor("start", func() bool { c.main(func() { starts = c.starts }); return starts == 1 }); err != nil {
		return err
	}
	if c.bus, err = dbus.Connect(address); err != nil {
		return err
	}
	c.events = make(chan *dbus.Signal, 100)
	c.bus.Signal(c.events)
	return c.bus.AddMatchSignal(dbus.WithMatchInterface("org.a11y.atspi.Event.Object"))
}

func (c *accessibleClient) object(r objectRef) dbus.BusObject { return c.bus.Object(r.Name, r.Path) }

func (c *accessibleClient) children(r objectRef) (all []objectRef) {
	_ = c.object(r).Call(ifaceAccessible+".GetChildren", 0).Store(&all)
	return all
}

// expectEvents compares the events since the last call.
func (c *accessibleClient) expectEvents(want ...string) error {
	time.Sleep(200 * time.Millisecond)
	var got []string
	for len(c.events) > 0 {
		e := <-c.events
		got = append(got, fmt.Sprint(e.Name[len("org.a11y.atspi.Event.Object."):], " ", e.Body[0], " ", e.Body[1], " ", e.Body[2]))
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		return fmt.Errorf("events %q, want %q", got, want)
	}
	return nil
}

func (c *accessibleClient) check() error {
	if err := c.connect(); err != nil {
		return err
	}
	input := &field{}
	button := platform.Rect{X: 10, Y: 20, Width: 30, Height: 40}
	all := platform.Rect{Width: 300, Height: 200}
	nodes := []platform.AccessibleNode{
		{ID: 1, Parent: -1, Role: platform.RoleGroup, Label: "group", Bounds: all, Visible: all},
		{ID: 2, Parent: 0, Role: platform.RoleSwitch, Label: "버튼", Description: "help", Checked: 2, Bounds: button, Visible: button, Press: true, Focusable: true},
		{ID: 3, Parent: -1, Role: platform.RoleSlider, Adjust: true, Range: &platform.AccessibleRange{Value: 3, Min: 1, Max: 5}},
		{ID: 4, Parent: -1, Role: platform.RoleTextField, Value: "a😀 b", Input: input, Selection: platform.Range{Start: 1, End: 3}},
	}
	set := func() { c.main(func() { c.window.SetAccessible(slices.Clone(nodes)) }) }
	set()
	var app, window objectRef
	var top []objectRef
	err := waitFor("app with elements on the bus", func() bool {
		apps := c.children(objectRef{"org.a11y.atspi.Registry", rootPath})
		if len(apps) != 1 {
			return false
		}
		app = apps[0]
		windows := c.children(app)
		if len(windows) != 1 {
			return false
		}
		window = windows[0]
		top = c.children(window)
		return len(top) == 3
	})
	if err != nil {
		return err
	}
	inside := c.children(top[0])
	if len(inside) != 1 {
		return fmt.Errorf("%d elements in the group", len(inside))
	}
	toggle, slider, text := inside[0], top[1], top[2]
	for _, q := range []struct {
		of     objectRef
		method string
		args   []any
		want   string
	}{
		{window, "Accessible.GetRole", nil, "[23]"},
		{toggle, "Accessible.GetRole", nil, "[62]"},
		{toggle, "Accessible.GetIndexInParent", nil, "[0]"},
		{slider, "Accessible.GetIndexInParent", nil, "[1]"},
		{toggle, "Component.GetExtents", []any{coordWindow}, "[[10 20 30 40]]"},
		{toggle, "Component.Contains", []any{int32(10), int32(59), coordWindow}, "[true]"},
		{toggle, "Component.Contains", []any{int32(10), int32(60), coordWindow}, "[false]"},
		{toggle, "Component.GrabFocus", nil, "[true]"},
		{slider, "Component.GrabFocus", nil, "[false]"},
		{toggle, "Action.DoAction", []any{int32(0)}, "[true]"},
		{toggle, "Action.DoAction", []any{int32(1)}, "[false]"},
		{slider, "Action.GetName", []any{int32(1)}, "[decrement]"},
		{slider, "Action.DoAction", []any{int32(1)}, "[true]"},
		{text, "Text.GetText", []any{int32(1), int32(-1)}, "[😀 b]"},
		{text, "Text.GetSelection", []any{int32(0)}, "[1 2]"},
		{text, "Text.GetCharacterAtOffset", []any{int32(1)}, "[128512]"},
		{text, "Text.GetStringAtOffset", []any{int32(3), uint32(1)}, "[b 3 4]"},
		{text, "Text.GetRangeExtents", []any{int32(0), int32(1), coordWindow}, "[10 20 1 16]"},
		{text, "EditableText.InsertText", []any{int32(2), "한글", int32(3)}, "[true]"},
		{text, "EditableText.DeleteText", []any{int32(0), int32(2)}, "[true]"},
		{text, "EditableText.SetTextContents", []any{"new"}, "[true]"},
	} {
		call := c.object(q.of).Call("org.a11y.atspi."+q.method, 0, q.args...)
		if got := fmt.Sprint(call.Body); call.Err != nil || got != q.want {
			return fmt.Errorf("%s%v = %s %v, want %s", q.method, q.args, got, call.Err, q.want)
		}
	}
	for _, q := range []struct {
		of   objectRef
		name string
		want any
	}{
		{window, "Accessible.Name", "accessible"},
		{toggle, "Accessible.Name", "버튼"},
		{toggle, "Accessible.Description", "help"},
		{slider, "Value.CurrentValue", 3.0},
		{slider, "Value.MaximumValue", 5.0},
		{text, "Text.CharacterCount", int32(4)},
		{text, "Text.CaretOffset", int32(2)},
	} {
		if got, err := c.object(q.of).GetProperty("org.a11y.atspi." + q.name); err != nil || got.Value() != q.want {
			return fmt.Errorf("%s = %v %v, want %v", q.name, got, err, q.want)
		}
	}
	if c.object(slider).Call(ifaceText+".GetText", 0, int32(0), int32(-1)).Err == nil {
		return errors.New("a slider has text")
	}
	var log []string
	c.main(func() { log = append(slices.Clone(c.log), input.log...) })
	want := []string{"2 1", "2 0", "3 3", `replace &{3 3} "한"`, `replace &{0 3} ""`, `replace &{0 5} "new"`}
	if !slices.Equal(log, want) {
		return fmt.Errorf("actions %q, want %q", log, want)
	}
	var at objectRef
	hit := c.object(window).Call(ifaceComponent+".GetAccessibleAtPoint", 0, int32(15), int32(25), coordWindow)
	if err := hit.Store(&at); err != nil || at != toggle {
		return fmt.Errorf("%v %v is at the position of the switch", at, err)
	}
	var cached []cacheItem
	if err := c.bus.Object(app.Name, cachePath).Call("org.a11y.atspi.Cache.GetItems", 0).Store(&cached); err != nil || len(cached) != 6 {
		return fmt.Errorf("%d cached objects, want 6: %v", len(cached), err)
	}
	if i := cached[3]; i.Object != toggle || i.Parent != top[0] || i.App != app || i.Name != "버튼" {
		return fmt.Errorf("cached switch %+v", i)
	}
	var states []uint32
	if err := c.object(toggle).Call(ifaceAccessible+".GetState", 0).Store(&states); err != nil {
		return err
	}
	if on := states[0]&(1<<stateChecked) != 0 && states[1]&(1<<(stateCheckable-32)) != 0; !on {
		return fmt.Errorf("states %b of a switch that is on", states)
	}
	return c.checkEvents(nodes, set, toggle)
}

func (c *accessibleClient) checkEvents(nodes []platform.AccessibleNode, set func(), toggle objectRef) error {
	time.Sleep(200 * time.Millisecond)
	for len(c.events) > 0 {
		<-c.events
	}
	set()
	if err := c.expectEvents(); err != nil {
		return fmt.Errorf("without a change: %w", err)
	}
	nodes[1].Label, nodes[1].Checked = "off", 1
	nodes[2].Range = &platform.AccessibleRange{Value: 4, Min: 1, Max: 5}
	nodes[3].Value, nodes[3].Selection = "a한 b", platform.Range{Start: 2, End: 2}
	set()
	if err := c.expectEvents("PropertyChange accessible-name 0 0", "StateChanged checked 0 0", "PropertyChange accessible-value 0 0",
		"TextChanged delete 1 1", "TextChanged insert 1 1", "TextSelectionChanged  0 0"); err != nil {
		return err
	}
	nodes[1], nodes[2] = nodes[2], nodes[1] // the switch moves out of the group and behind the slider
	nodes[1].Parent, nodes[2].Parent = -1, -1
	c.main(func() { c.window.SetAccessible(slices.Clone(nodes[:3])) })
	if err := c.expectEvents("ChildrenChanged remove 2 0", "ChildrenChanged remove 0 0", "ChildrenChanged add 2 0",
		"StateChanged defunct 1 0"); err != nil {
		return err
	}
	nodes[0], nodes[1], nodes[2] = nodes[1], nodes[2], nodes[0] // two move before the first one
	c.main(func() { c.window.SetAccessible(slices.Clone(nodes[:3])) })
	if err := c.expectEvents("ChildrenChanged remove 1 0", "ChildrenChanged add 0 0", "ChildrenChanged remove 2 0",
		"ChildrenChanged add 1 0"); err != nil {
		return err
	}
	c.main(c.window.Close)
	if err := c.expectEvents("ChildrenChanged remove 0 0", "StateChanged defunct 1 0", "StateChanged defunct 1 0",
		"StateChanged defunct 1 0", "StateChanged defunct 1 0"); err != nil {
		return err
	}
	if c.object(toggle).Call(ifaceAccessible+".GetRole", 0).Err == nil {
		return errors.New("an element of a closed window still answers")
	}
	return nil
}

func TestTextUnits(t *testing.T) {
	text := []rune("한글 ab  c\nnext")
	for _, tt := range []struct {
		offset, unit int
		want         string
	}{
		{0, unitCharacter, "한"}, {14, unitCharacter, ""}, {-1, unitCharacter, "한"},
		{0, unitWord, "한글 "}, {1, unitWord, "한글 "}, {2, unitWord, "한글 "}, {3, unitWord, "ab  "}, {6, unitWord, "ab  "},
		{7, unitWord, "c\n"}, {8, unitWord, "c\n"}, {9, unitWord, "next"}, {99, unitWord, "next"},
		{0, unitLine, "한글 ab  c\n"}, {8, unitLine, "한글 ab  c\n"}, {9, unitLine, "next"}, {13, unitLine, "next"},
	} {
		start, end := textUnit(text, tt.offset, tt.unit)
		if got := string(text[start:end]); got != tt.want {
			t.Errorf("unit %d at %d = %q, want %q", tt.unit, tt.offset, got, tt.want)
		}
	}
	if start, end := textUnit(nil, 0, unitWord); start != 0 || end != 0 {
		t.Errorf("unit of no text = %d, %d", start, end)
	}
}
