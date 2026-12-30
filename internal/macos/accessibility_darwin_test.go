package macos

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/ebitengine/purego/objc"
	"github.com/gosuda/go-pui/internal/platform"
)

func init() {
	scenarios["assistive technology sees the elements"] = func() error {
		var result error
		err := Run(func(a *App) error {
			w, err := openWindow(a, "accessible", 300, 200)
			if err != nil {
				return err
			}
			result = checkAccessible(w)
			if result == nil {
				result = checkAccessibleText(w)
			}
			w.Close()
			if n := len(a.accessibles); result == nil && n != 0 {
				result = fmt.Errorf("%d elements left after closing", n)
			}
			a.Quit()
			return nil
		})
		return errors.Join(err, result)
	}
}

func checkAccessible(w *Window) error {
	var log []string
	starts := 0
	w.OnAccessible(func() { starts++ }, func(id uint64, action platform.AccessibleAction) bool {
		log = append(log, fmt.Sprint(id, " ", action))
		return id == 2
	})
	list := func(of objc.ID) []objc.ID {
		array := of.Send(sel("accessibilityChildren"))
		var all []objc.ID
		for i := range objc.Send[uint](array, sel("count")) {
			all = append(all, array.Send(sel("objectAtIndex:"), i))
		}
		return all
	}
	str := func(of objc.ID, name string) string {
		if s := of.Send(sel(name)); s != 0 {
			return goString(s)
		}
		return ""
	}
	if got := list(w.view); len(got) != 0 || starts != 1 {
		return fmt.Errorf("%d elements and %d starts before the first frame", len(got), starts)
	}
	all := platform.Rect{Width: 300, Height: 200}
	button := platform.Rect{X: 10, Y: 20, Width: 30, Height: 40}
	nodes := []platform.AccessibleNode{
		{ID: 1, Parent: -1, Role: platform.RoleGroup, Label: "group", Bounds: all, Visible: all},
		{ID: 2, Parent: 0, Role: platform.RoleSwitch, Label: "버튼", Description: "help", Checked: 2, Bounds: button, Visible: button, Press: true, Focusable: true, Focused: true},
		{ID: 3, Parent: 0, Role: platform.RoleText, Label: "text"},
		{ID: 4, Parent: -1, Role: platform.RoleSlider, Disabled: true, Range: &platform.AccessibleRange{Value: 3, Min: 1, Max: 5}},
	}
	w.SetAccessible(nodes)
	top := list(w.view)
	if len(top) != 2 || starts != 1 {
		return fmt.Errorf("%d elements in the window, %d starts", len(top), starts)
	}
	group, slider := top[0], top[1]
	inside := list(group)
	if len(inside) != 2 || len(list(slider)) != 0 {
		return fmt.Errorf("%d elements in the group", len(inside))
	}
	toggle, label := inside[0], inside[1]
	for _, c := range []struct {
		of         objc.ID
		name, want string
	}{
		{group, "accessibilityRole", "AXGroup"},
		{toggle, "accessibilityRole", "AXCheckBox"},
		{toggle, "accessibilitySubrole", "AXSwitch"},
		{toggle, "accessibilityLabel", "버튼"},
		{toggle, "accessibilityHelp", "help"},
		{label, "accessibilityValue", "text"},
		{label, "accessibilityLabel", ""},
	} {
		if got := str(c.of, c.name); got != c.want {
			return fmt.Errorf("%s is %q, want %q", c.name, got, c.want)
		}
	}
	for _, c := range []struct {
		of   objc.ID
		name string
		want float64
	}{
		{toggle, "accessibilityValue", 1},
		{slider, "accessibilityValue", 3},
		{slider, "accessibilityMinValue", 1},
		{slider, "accessibilityMaxValue", 5},
	} {
		if got := objc.Send[float64](c.of.Send(sel(c.name)), sel("doubleValue")); got != c.want {
			return fmt.Errorf("%s is %v, want %v", c.name, got, c.want)
		}
	}
	if toggle.Send(sel("accessibilityParent")) != group || group.Send(sel("accessibilityParent")) != w.view {
		return errors.New("wrong parents")
	}
	if objc.Send[bool](slider, sel("isAccessibilityEnabled")) || !objc.Send[bool](toggle, sel("isAccessibilityEnabled")) {
		return errors.New("only the slider is disabled")
	}
	content := w.contentRect()
	frame := flip(objc.Send[rect](toggle, sel("accessibilityFrame")))
	if want := (platform.Rect{X: content.X + 10, Y: content.Y + 20, Width: 30, Height: 40}); frame != want {
		return fmt.Errorf("frame %v, want %v", frame, want)
	}
	at := func(x, y float64) objc.ID {
		p := flip(rect{point{content.X + x, content.Y + y}, size{}}) // flipping twice gives AppKit's position
		return objc.Send[objc.ID](w.view, sel("accessibilityHitTest:"), point{p.X, p.Y})
	}
	if at(15, 25) != toggle || at(200, 100) != group {
		return errors.New("wrong element at a position")
	}
	if w.view.Send(sel("accessibilityFocusedUIElement")) != toggle {
		return errors.New("wrong element with the focus")
	}
	allows := func(of objc.ID, name string) bool {
		return objc.Send[bool](of, sel("isAccessibilitySelectorAllowed:"), sel(name))
	}
	if !allows(toggle, "accessibilityPerformPress") || allows(label, "accessibilityPerformPress") ||
		allows(toggle, "accessibilityPerformIncrement") || !allows(label, "accessibilityValue") {
		return errors.New("wrong methods are allowed")
	}
	if !objc.Send[bool](toggle, sel("accessibilityPerformPress")) || objc.Send[bool](slider, sel("accessibilityPerformIncrement")) {
		return errors.New("wrong results of actions")
	}
	toggle.Send(sel("setAccessibilityFocused:"), true)
	toggle.Send(sel("setAccessibilityFocused:"), false)
	if want := []string{"2 0", "4 2", "2 1"}; !slices.Equal(log, want) {
		return fmt.Errorf("actions %q, want %q", log, want)
	}

	type note struct {
		element objc.ID
		name    string
	}
	var notes []note
	post := notify
	notify = func(element objc.ID, name string) {
		notes = append(notes, note{element, name})
		post(element, name)
	}
	defer func() { notify = post }()
	w.SetAccessible(slices.Clone(nodes))
	if len(notes) != 0 {
		return fmt.Errorf("notifications %v without a change", notes)
	}
	nodes = slices.Clone(nodes)
	nodes[1].Checked, nodes[1].Focused = 1, false
	w.SetAccessible(nodes)
	if want := []note{{toggle, "AXValueChanged"}, {w.view, "AXFocusedUIElementChanged"}}; !slices.Equal(notes, want) {
		return fmt.Errorf("notifications %v, want %v", notes, want)
	}
	notes = nil

	label.Send(sel("retain")) // as assistive technology does
	defer label.Send(sel("release"))
	w.SetAccessible(nodes[:2])
	if got := list(list(w.view)[0]); len(got) != 1 || got[0] != toggle {
		return errors.New("the element did not stay the same")
	}
	if !slices.Contains(notes, note{w.view, "AXLayoutChanged"}) || !slices.Contains(notes, note{label, "AXUIElementDestroyed"}) {
		return fmt.Errorf("notifications %v after elements are gone", notes)
	}
	if str(label, "accessibilityValue") != "" || objc.Send[bool](label, sel("accessibilityPerformPress")) {
		return errors.New("an element that is gone still answers")
	}
	return nil
}

func checkAccessibleText(w *Window) error {
	input := &fakeInput{}
	node := platform.AccessibleNode{
		ID: 9, Parent: -1, Role: platform.RoleTextField, Label: "name", Value: "a😀", Input: input, Selection: platform.Range{Start: 1, End: 3},
	}
	button := platform.AccessibleNode{ID: 10, Parent: -1, Role: platform.RoleButton, Label: "button"}
	w.SetAccessible([]platform.AccessibleNode{node, button})
	field, other := w.accessibility.elements[9], w.accessibility.elements[10]
	str := func(id objc.ID) string {
		if id == 0 {
			return ""
		}
		return goString(id)
	}
	characters := nsRange{0, 1}
	for _, c := range []struct{ name, got, want string }{
		{"role", str(field.Send(sel("accessibilityRole"))), "AXTextField"},
		{"value", str(field.Send(sel("accessibilityValue"))), "a😀"},
		{"selected text", str(field.Send(sel("accessibilitySelectedText"))), "한"},
		{"text in a range", str(field.Send(sel("accessibilityStringForRange:"), characters)), "한"},
		{"text of a button", str(other.Send(sel("accessibilityStringForRange:"), characters)), ""},
	} {
		if c.got != c.want {
			return fmt.Errorf("%s is %q, want %q", c.name, c.got, c.want)
		}
	}
	if n := objc.Send[int](field, sel("accessibilityNumberOfCharacters")); n != 3 {
		return fmt.Errorf("%d characters, want 3 UTF-16 units", n)
	}
	if r := objc.Send[nsRange](field, sel("accessibilitySelectedTextRange")); r != (nsRange{1, 2}) {
		return fmt.Errorf("selected range %v", r)
	}
	content := w.contentRect()
	frame := flip(objc.Send[rect](field, sel("accessibilityFrameForRange:"), characters))
	if want := (platform.Rect{X: content.X + 10, Y: content.Y + 20, Width: 30, Height: 40}); frame != want {
		return fmt.Errorf("frame of a range %v, want %v", frame, want)
	}

	allows := func(of objc.ID, name string) bool {
		return objc.Send[bool](of, sel("isAccessibilitySelectorAllowed:"), sel(name))
	}
	if !allows(field, "accessibilitySelectedText") || allows(other, "accessibilitySelectedText") ||
		!allows(field, "setAccessibilityValue:") || allows(other, "setAccessibilityValue:") {
		return errors.New("wrong text methods are allowed")
	}
	field.Send(sel("setAccessibilityValue:"), nsString("new"))
	field.Send(sel("setAccessibilityValue:"), number(1)) // not text
	other.Send(sel("setAccessibilityValue:"), nsString("new"))
	if want := []string{fmt.Sprintf("replace %v new", &platform.Range{End: math.MaxInt32})}; !slices.Equal(input.log, want) {
		return fmt.Errorf("changes %q, want %q", input.log, want)
	}

	var notes []string
	post := notify
	notify = func(element objc.ID, name string) { notes = append(notes, name) }
	defer func() { notify = post }()
	node.Selection = platform.Range{}
	w.SetAccessible([]platform.AccessibleNode{node, button})
	if want := []string{"AXSelectedTextChanged"}; !slices.Equal(notes, want) {
		return fmt.Errorf("notifications %q, want %q", notes, want)
	}
	node.Disabled = true
	w.SetAccessible([]platform.AccessibleNode{node, button})
	field.Send(sel("setAccessibilityValue:"), nsString("disabled"))
	if len(input.log) != 1 || allows(field, "setAccessibilityValue:") {
		return errors.New("a disabled text field can be changed")
	}
	node.Value = ""
	w.SetAccessible([]platform.AccessibleNode{node, button})
	if field.Send(sel("accessibilityValue")) == 0 {
		return errors.New("an empty text field has no value")
	}
	return nil
}
