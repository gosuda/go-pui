package gui

import (
	"math"
	"strings"

	"github.com/gosuda/go-pui/internal/platform"
)

// Role says what an element is to assistive technology, such as a screen reader.
type Role uint8

const (
	RoleNone        = Role(platform.RoleNone)
	RoleGroup       = Role(platform.RoleGroup)
	RoleButton      = Role(platform.RoleButton)
	RoleCheckBox    = Role(platform.RoleCheckBox)
	RoleSwitch      = Role(platform.RoleSwitch)
	RoleRadioButton = Role(platform.RoleRadioButton)
	RoleLink        = Role(platform.RoleLink)
	RoleHeading     = Role(platform.RoleHeading)
	RoleImage       = Role(platform.RoleImage)
	RoleList        = Role(platform.RoleList)
	RoleListItem    = Role(platform.RoleListItem)
	RoleTab         = Role(platform.RoleTab)
	RoleTabList     = Role(platform.RoleTabList)
	RoleMenu        = Role(platform.RoleMenu)
	RoleMenuItem    = Role(platform.RoleMenuItem)
	RoleSlider      = Role(platform.RoleSlider)
	RoleProgressBar = Role(platform.RoleProgressBar)
	RoleDialog      = Role(platform.RoleDialog)
	RoleTextField   = Role(platform.RoleTextField)
)

// named reports whether the text inside an element with the role is its label.
func (r Role) named() bool {
	switch r {
	case RoleButton, RoleCheckBox, RoleSwitch, RoleRadioButton, RoleLink, RoleHeading, RoleTab, RoleMenuItem:
		return true
	}
	return false
}

// Checked is the state of a check box, switch or radio button.
type Checked uint8

const (
	CheckedNone Checked = iota // cannot be checked
	CheckedOff
	CheckedOn
	CheckedMixed
)

// Expanded is the state of an element that shows and hides others.
type Expanded uint8

const (
	ExpandedNone Expanded = iota // cannot be expanded
	ExpandedNo
	ExpandedYes
)

// Range is the value of a slider or progress bar and its limits.
type Range struct{ Value, Min, Max float64 }

// Accessibility describes an element to assistive technology.
type Accessibility struct {
	// Role is needed for the other fields to have an effect, unless the element
	// has an OnClick function. It is then a button by default.
	Role Role
	// Label names the element. Buttons, headings and other elements that are
	// named by their content use the text inside them if it is empty.
	Label       string
	Description string
	// Value replaces the text of a text field, for example to hide a password.
	Value    string
	Checked  Checked
	Expanded Expanded
	Selected bool
	Disabled bool
	Level    int // of a heading, from 1
	Range    *Range
	// OnIncrement and OnDecrement change the value of a slider.
	OnIncrement func(w *Window, cx *App)
	OnDecrement func(w *Window, cx *App)
}

// Accessible describes the element to assistive technology. Text, elements with
// an OnClick function and text fields that use HandleInput are accessible
// without it. Give text fields a label.
func (d *DivElement) Accessible(a Accessibility) *DivElement {
	d.interactivity.accessible = &a
	return d
}

func (i *interactivity) role() Role {
	if i.accessible != nil && i.accessible.Role != RoleNone {
		return i.accessible.Role
	}
	if len(i.click) > 0 {
		return RoleButton
	}
	return RoleNone
}

// role is that of the element, which is a text field if it takes input.
func (n keyNode) role() Role {
	if n.input != nil && (n.accessible == nil || n.accessible.Role == RoleNone) {
		return RoleTextField
	}
	return n.interactivity.role()
}

// addInput makes the element around the canvas that tracks focus a text field.
func (k *keyState) addInput(focus FocusHandle, input platform.InputHandler) {
	for at := k.parent; at >= 0; at = k.nodes[at].parent {
		if k.nodes[at].focus == focus {
			k.nodes[at].input = input
			return
		}
	}
}

// accessibleNodes returns the accessible elements of the last frame. Parents
// come before the elements inside them.
func (w *Window) accessibleNodes() []platform.AccessibleNode {
	nodes := make([]platform.AccessibleNode, 0, len(w.keys.nodes))
	at := make([]int, len(w.keys.nodes)) // where each element, or the one around it, is in nodes
	texts := make(map[int][]string)      // inside elements that are named by it
	seen := make(map[elementKey]bool, len(w.keys.nodes))
	for i, n := range w.keys.nodes {
		parent := -1
		if n.parent >= 0 {
			parent = at[n.parent]
		}
		at[i] = parent
		if seen[n.key] { // siblings with the same ID
			continue
		}
		node := platform.AccessibleNode{ID: uint64(n.key), Parent: parent}
		node.Bounds, node.Visible = w.accessibleBounds(n)
		if n.text != "" {
			if parent >= 0 && Role(nodes[parent].Role).named() {
				texts[parent] = append(texts[parent], n.text)
				continue
			}
			node.Role, node.Label = platform.RoleText, n.text
		} else {
			role := n.role()
			if role == RoleNone {
				continue
			}
			node.Role = platform.Role(role)
			node.Focusable, node.Focused = n.focus.id != nil, n.focus.IsFocused(w)
			node.Press = len(n.click) > 0
			if a := n.accessible; a != nil {
				node.Label, node.Description, node.Value = a.Label, a.Description, a.Value
				node.Checked, node.Expanded = uint8(a.Checked), uint8(a.Expanded)
				node.Selected, node.Disabled, node.Level = a.Selected, a.Disabled, a.Level
				node.Range = (*platform.AccessibleRange)(a.Range)
				node.Press = node.Press && !a.Disabled
				node.Adjust = a.OnIncrement != nil && a.OnDecrement != nil && !a.Disabled
			}
		}
		if n.input != nil && node.Value == "" {
			node.Input = n.input
			node.Value, _, _ = n.input.Text(platform.Range{End: math.MaxInt32})
			node.Selection, _ = n.input.SelectedRange()
		}
		at[i], seen[n.key] = len(nodes), true
		nodes = append(nodes, node)
	}
	for i, text := range texts {
		if nodes[i].Label == "" {
			nodes[i].Label = strings.Join(text, " ")
		}
	}
	return nodes
}

// accessibleBounds returns the area of an element and the visible part of it.
func (w *Window) accessibleBounds(n keyNode) (bounds, visible platform.Rect) {
	bounds = platform.Rect{
		X: float64(n.bounds.Origin.X), Y: float64(n.bounds.Origin.Y),
		Width: float64(n.bounds.Size.Width), Height: float64(n.bounds.Size.Height),
	}
	scale := float64(w.mouse.scale)
	left, top := max(bounds.X, float64(n.mask.X)/scale), max(bounds.Y, float64(n.mask.Y)/scale)
	right := min(bounds.X+bounds.Width, float64(n.mask.X+n.mask.Width)/scale)
	bottom := min(bounds.Y+bounds.Height, float64(n.mask.Y+n.mask.Height)/scale)
	return bounds, platform.Rect{X: left, Y: top, Width: max(0, right-left), Height: max(0, bottom-top)}
}

// handleAccessible does what assistive technology asks of an element of the
// last frame, and reports whether the element can do it.
func (w *Window) handleAccessible(id uint64, action platform.AccessibleAction) bool {
	for _, n := range w.keys.nodes {
		if uint64(n.key) != id || n.text != "" || n.role() == RoleNone {
			continue
		}
		a := n.accessible
		if a == nil {
			a = &Accessibility{}
		}
		if action == platform.AccessibleFocus {
			if n.focus.id == nil {
				return false
			}
			w.Focus(n.focus)
			return true
		}
		if a.Disabled {
			return false
		}
		adjust := a.OnIncrement
		switch action {
		case platform.AccessiblePress:
			w.app.stopped, w.prevented = false, false
			for _, fn := range n.click {
				if w.closed {
					break
				}
				fn(ClickEvent{Keyboard: true}, w, w.app)
			}
			return len(n.click) > 0
		case platform.AccessibleDecrement:
			adjust = a.OnDecrement
		}
		if adjust != nil {
			adjust(w, w.app)
		}
		return adjust != nil
	}
	return false
}
