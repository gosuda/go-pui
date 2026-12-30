package macos

import (
	"math"
	"slices"
	"sync"
	"unicode/utf16"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/gosuda/go-pui/internal/platform"
)

// accessibility is what assistive technology knows about a window.
type accessibility struct {
	start    func()
	act      func(id uint64, action platform.AccessibleAction) bool
	started  bool
	nodes    []platform.AccessibleNode
	elements map[uint64]objc.ID // GoPUIAccessible objects by node ID
}

// accessible is the node that a GoPUIAccessible object stands for.
type accessible struct {
	window *Window
	index  int // in the nodes of the window
}

var postNotification = sync.OnceValue(func() (post func(element, name objc.ID)) {
	purego.RegisterLibFunc(&post, purego.RTLD_DEFAULT, "NSAccessibilityPostNotification")
	return post
})

// notify tells assistive technology about a change. Tests replace it.
var notify = func(element objc.ID, name string) { postNotification()(element, nsString(name)) }

// OnAccessible sets the functions for assistive technology. Start is called once
// it asks for the content of the window, which SetAccessible then has to set for
// each frame. Act does something to an element.
func (w *Window) OnAccessible(start func(), act func(id uint64, action platform.AccessibleAction) bool) {
	w.accessibility.start, w.accessibility.act = start, act
}

// SetAccessible sets the accessible elements of the window.
func (w *Window) SetAccessible(nodes []platform.AccessibleNode) {
	if w.native == 0 {
		return
	}
	a := &w.accessibility
	old, before := a.nodes, a.elements
	a.nodes, a.elements = nodes, make(map[uint64]objc.ID, len(nodes))
	for i, n := range nodes {
		element := before[n.ID]
		if element == 0 {
			element = current.accessibleClass.Send(sel("new"))
		}
		a.elements[n.ID] = element
		current.accessibles[element] = accessible{w, i}
	}
	for id, element := range before {
		if a.elements[id] == 0 {
			dropAccessible(element)
		}
	}
	if !slices.EqualFunc(old, nodes, sameElement) {
		notify(w.view, "AXLayoutChanged")
	}
	values := make(map[uint64]platform.AccessibleNode, len(old))
	for _, n := range old {
		values[n.ID] = n
	}
	for _, n := range nodes {
		if o, ok := values[n.ID]; ok && !sameValue(o, n) {
			notify(a.elements[n.ID], "AXValueChanged")
		}
		if o, ok := values[n.ID]; ok && o.Selection != n.Selection {
			notify(a.elements[n.ID], "AXSelectedTextChanged")
		}
	}
	if focus := focusedNode(nodes); focus != focusedNode(old) {
		element := a.elements[focus]
		if element == 0 {
			element = w.view
		}
		notify(element, "AXFocusedUIElementChanged")
	}
}

func sameElement(a, b platform.AccessibleNode) bool {
	return a.ID == b.ID && a.Parent == b.Parent && a.Role == b.Role && a.Label == b.Label && a.Bounds == b.Bounds
}

func sameValue(a, b platform.AccessibleNode) bool {
	sameRange := a.Range == b.Range || a.Range != nil && b.Range != nil && *a.Range == *b.Range
	return a.Value == b.Value && a.Checked == b.Checked && sameRange
}

// focusedNode returns the ID of the node with the focus, or 0.
func focusedNode(nodes []platform.AccessibleNode) uint64 {
	for _, n := range nodes {
		if n.Focused {
			return n.ID
		}
	}
	return 0
}

// dropAccessible forgets an element that is gone. Others can still hold it.
func dropAccessible(element objc.ID) {
	delete(current.accessibles, element)
	notify(element, "AXUIElementDestroyed")
	element.Send(sel("autorelease"))
}

// closeAccessible forgets the elements of a closed window.
func (w *Window) closeAccessible() {
	for _, element := range w.accessibility.elements {
		dropAccessible(element)
	}
}

// startAccessible asks for the content once assistive technology needs it.
func (w *Window) startAccessible() {
	if a := &w.accessibility; !a.started && a.start != nil {
		a.started = true
		a.start()
	}
}

// children returns the elements directly inside a node, or those of the window
// if parent is -1.
func (w *Window) children(parent int) objc.ID {
	array := class("NSMutableArray").Send(sel("array"))
	for _, n := range w.accessibility.nodes {
		if n.Parent == parent {
			array.Send(sel("addObject:"), w.accessibility.elements[n.ID])
		}
	}
	return array
}

// accessibleViewMethods make the view the parent of the elements.
func accessibleViewMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: sel("accessibilityChildren"), Fn: func(view objc.ID, _ objc.SEL) objc.ID {
			w := current.views[view]
			if w == nil {
				return 0
			}
			w.startAccessible()
			return w.children(-1)
		}},
		{Cmd: sel("accessibilityFocusedUIElement"), Fn: func(view objc.ID, _ objc.SEL) objc.ID {
			w := current.views[view]
			if w == nil {
				return 0
			}
			w.startAccessible()
			if element := w.accessibility.elements[focusedNode(w.accessibility.nodes)]; element != 0 {
				return element
			}
			return view
		}},
		{Cmd: sel("accessibilityHitTest:"), Fn: func(view objc.ID, _ objc.SEL, screen point) objc.ID {
			w := current.views[view]
			if w == nil {
				return 0
			}
			w.startAccessible()
			p := objc.Send[point](w.native, sel("convertPointFromScreen:"), screen)
			p.Y = objc.Send[rect](view, sel("bounds")).Size.Height - p.Y
			for _, n := range slices.Backward(w.accessibility.nodes) { // the last one is in front
				if v := n.Visible; p.X >= v.X && p.X < v.X+v.Width && p.Y >= v.Y && p.Y < v.Y+v.Height {
					return w.accessibility.elements[n.ID]
				}
			}
			return view
		}},
	}
}

// find returns the node of an element, or nil if it is gone.
func find(element objc.ID) (*Window, *platform.AccessibleNode) {
	a, ok := current.accessibles[element]
	if !ok {
		return nil, nil
	}
	return a.window, &a.window.accessibility.nodes[a.index]
}

// getter returns a method that reads a node, and the zero value once it is gone.
func getter[T any](name string, get func(w *Window, n *platform.AccessibleNode) T) objc.MethodDef {
	return objc.MethodDef{Cmd: sel(name), Fn: func(element objc.ID, _ objc.SEL) (value T) {
		if w, n := find(element); n != nil {
			value = get(w, n)
		}
		return value
	}}
}

// performer returns a method that does something to an element.
func performer(name string, action platform.AccessibleAction) objc.MethodDef {
	return objc.MethodDef{Cmd: sel(name), Fn: func(element objc.ID, _ objc.SEL) bool {
		w, n := find(element)
		return n != nil && w.accessibility.act != nil && w.accessibility.act(n.ID, action)
	}}
}

// stringOrNil returns nil for an empty string.
func stringOrNil(s string) objc.ID {
	if s == "" {
		return 0
	}
	return nsString(s)
}

// inputFor returns the text field that an element stands for, or nil.
func inputFor(element objc.ID) (*Window, platform.InputHandler) {
	if w, n := find(element); n != nil {
		return w, n.Input
	}
	return nil, nil
}

// textMethods are the methods that only text fields have.
func textMethods() []objc.MethodDef {
	return []objc.MethodDef{
		getter("accessibilityNumberOfCharacters", func(_ *Window, n *platform.AccessibleNode) int {
			return len(utf16.Encode([]rune(n.Value)))
		}),
		getter("accessibilitySelectedTextRange", func(_ *Window, n *platform.AccessibleNode) nsRange {
			return newNSRange(n.Selection, true)
		}),
		getter("accessibilitySelectedText", func(_ *Window, n *platform.AccessibleNode) objc.ID {
			if n.Input == nil {
				return 0
			}
			s, _, _ := n.Input.Text(n.Selection)
			return nsString(s)
		}),
		{Cmd: sel("accessibilityStringForRange:"), Fn: func(element objc.ID, _ objc.SEL, characters nsRange) objc.ID {
			_, input := inputFor(element)
			r := characters.toRange()
			if input == nil || r == nil {
				return 0
			}
			s, _, ok := input.Text(*r)
			if !ok {
				return 0
			}
			return nsString(s)
		}},
		{Cmd: sel("accessibilityFrameForRange:"), Fn: func(element objc.ID, _ objc.SEL, characters nsRange) rect {
			w, input := inputFor(element)
			r := characters.toRange()
			if input == nil || r == nil {
				return rect{}
			}
			x, y, width, height, ok := input.Bounds(*r)
			if !ok {
				return rect{}
			}
			return w.toScreen(platform.Rect{X: x, Y: y, Width: width, Height: height})
		}},
		{Cmd: sel("setAccessibilityValue:"), Fn: func(element objc.ID, _ objc.SEL, value objc.ID) {
			_, n := find(element)
			if n == nil || n.Input == nil || n.Disabled || value == 0 || !objc.Send[bool](value, sel("isKindOfClass:"), class("NSString")) {
				return
			}
			n.Input.Replace(&platform.Range{End: math.MaxInt32}, goString(value))
		}},
	}
}

// toScreen converts an area of the content to AppKit's screen coordinates.
func (w *Window) toScreen(b platform.Rect) rect {
	bottom := objc.Send[rect](w.view, sel("bounds")).Size.Height - b.Y - b.Height
	return objc.Send[rect](w.native, sel("convertRectToScreen:"), rect{point{b.X, bottom}, size{b.Width, b.Height}})
}

func number(v float64) objc.ID { return class("NSNumber").Send(sel("numberWithDouble:"), v) }

// accessibleMethods implement NSAccessibility for a node.
func accessibleMethods() []objc.MethodDef {
	return append(textMethods(), []objc.MethodDef{
		getter("isAccessibilityElement", func(*Window, *platform.AccessibleNode) bool { return true }),
		getter("accessibilityRole", func(_ *Window, n *platform.AccessibleNode) objc.ID {
			role, _ := accessibleRole(n.Role)
			return nsString(role)
		}),
		getter("accessibilitySubrole", func(_ *Window, n *platform.AccessibleNode) objc.ID {
			_, subrole := accessibleRole(n.Role)
			return stringOrNil(subrole)
		}),
		getter("accessibilityLabel", func(_ *Window, n *platform.AccessibleNode) objc.ID {
			if n.Role == platform.RoleText { // its text is the value
				return 0
			}
			return stringOrNil(n.Label)
		}),
		getter("accessibilityHelp", func(_ *Window, n *platform.AccessibleNode) objc.ID { return stringOrNil(n.Description) }),
		getter("accessibilityValue", accessibleValue),
		getter("accessibilityMinValue", func(_ *Window, n *platform.AccessibleNode) objc.ID {
			if n.Range == nil {
				return 0
			}
			return number(n.Range.Min)
		}),
		getter("accessibilityMaxValue", func(_ *Window, n *platform.AccessibleNode) objc.ID {
			if n.Range == nil {
				return 0
			}
			return number(n.Range.Max)
		}),
		getter("accessibilityFrame", func(w *Window, n *platform.AccessibleNode) rect {
			return w.toScreen(n.Bounds)
		}),
		getter("accessibilityParent", func(w *Window, n *platform.AccessibleNode) objc.ID {
			if n.Parent < 0 {
				return w.view
			}
			return w.accessibility.elements[w.accessibility.nodes[n.Parent].ID]
		}),
		getter("accessibilityChildren", func(w *Window, n *platform.AccessibleNode) objc.ID {
			return w.children(slices.IndexFunc(w.accessibility.nodes, func(o platform.AccessibleNode) bool { return o.ID == n.ID }))
		}),
		getter("accessibilityWindow", func(w *Window, _ *platform.AccessibleNode) objc.ID { return w.native }),
		getter("accessibilityTopLevelUIElement", func(w *Window, _ *platform.AccessibleNode) objc.ID { return w.native }),
		getter("isAccessibilityEnabled", func(_ *Window, n *platform.AccessibleNode) bool { return !n.Disabled }),
		getter("isAccessibilityFocused", func(_ *Window, n *platform.AccessibleNode) bool { return n.Focused }),
		getter("isAccessibilitySelected", func(_ *Window, n *platform.AccessibleNode) bool { return n.Selected }),
		getter("isAccessibilityExpanded", func(_ *Window, n *platform.AccessibleNode) bool { return n.Expanded == 2 }),
		performer("accessibilityPerformPress", platform.AccessiblePress),
		performer("accessibilityPerformIncrement", platform.AccessibleIncrement),
		performer("accessibilityPerformDecrement", platform.AccessibleDecrement),
		{Cmd: sel("setAccessibilityFocused:"), Fn: func(element objc.ID, _ objc.SEL, focused bool) {
			if w, n := find(element); focused && n != nil && w.accessibility.act != nil {
				w.accessibility.act(n.ID, platform.AccessibleFocus)
			}
		}},
		{Cmd: sel("isAccessibilitySelectorAllowed:"), Fn: func(element objc.ID, _ objc.SEL, method objc.SEL) bool {
			_, n := find(element)
			return n != nil && allowed(n, method)
		}},
	}...)
}

// allowed reports whether a method means anything for a node. AppKit does not
// offer the others to assistive technology.
func allowed(n *platform.AccessibleNode, method objc.SEL) bool {
	switch method {
	case sel("accessibilityPerformPress"):
		return n.Press
	case sel("accessibilityPerformIncrement"), sel("accessibilityPerformDecrement"):
		return n.Adjust
	case sel("setAccessibilityFocused:"):
		return n.Focusable
	case sel("isAccessibilityExpanded"):
		return n.Expanded != 0
	case sel("setAccessibilityValue:"):
		return n.Input != nil && !n.Disabled
	case sel("accessibilityMinValue"), sel("accessibilityMaxValue"):
		return n.Range != nil
	}
	isMethod := func(def objc.MethodDef) bool { return def.Cmd == method }
	if slices.ContainsFunc(textMethods(), isMethod) {
		return n.Input != nil
	}
	return slices.ContainsFunc(accessibleMethods(), isMethod)
}

func accessibleValue(_ *Window, n *platform.AccessibleNode) objc.ID {
	switch {
	case n.Role == platform.RoleText:
		return stringOrNil(n.Label)
	case n.Role == platform.RoleHeading:
		return number(float64(n.Level))
	case n.Checked != 0: // off, on or mixed
		return number(float64(n.Checked - 1))
	case n.Value != "" || n.Input != nil:
		return nsString(n.Value)
	case n.Range != nil:
		return number(n.Range.Value)
	}
	return 0
}

func accessibleRole(r platform.Role) (role, subrole string) {
	switch r {
	case platform.RoleText:
		return "AXStaticText", ""
	case platform.RoleButton:
		return "AXButton", ""
	case platform.RoleCheckBox:
		return "AXCheckBox", ""
	case platform.RoleSwitch:
		return "AXCheckBox", "AXSwitch"
	case platform.RoleRadioButton:
		return "AXRadioButton", ""
	case platform.RoleLink:
		return "AXLink", ""
	case platform.RoleHeading:
		return "AXHeading", ""
	case platform.RoleImage:
		return "AXImage", ""
	case platform.RoleList:
		return "AXList", "AXContentList"
	case platform.RoleTab:
		return "AXRadioButton", "AXTabButton"
	case platform.RoleTabList:
		return "AXTabGroup", ""
	case platform.RoleMenu:
		return "AXMenu", ""
	case platform.RoleMenuItem:
		return "AXMenuItem", ""
	case platform.RoleSlider:
		return "AXSlider", ""
	case platform.RoleProgressBar:
		return "AXProgressIndicator", ""
	case platform.RoleTextField:
		return "AXTextField", ""
	case platform.RoleDialog:
		return "AXGroup", "AXDialog"
	}
	return "AXGroup", ""
}
