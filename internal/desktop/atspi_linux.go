package desktop

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/godbus/dbus/v5"

	"github.com/gosuda/go-pui/internal/platform"
)

const (
	ifaceAccessible   = "org.a11y.atspi.Accessible"
	ifaceApplication  = "org.a11y.atspi.Application"
	ifaceComponent    = "org.a11y.atspi.Component"
	ifaceAction       = "org.a11y.atspi.Action"
	ifaceValue        = "org.a11y.atspi.Value"
	ifaceText         = "org.a11y.atspi.Text"
	ifaceEditableText = "org.a11y.atspi.EditableText"
)

// The numbers of AT-SPI.
const (
	coordScreen uint32 = 0
	coordWindow uint32 = 1
	coordParent uint32 = 2

	roleFrame       uint32 = 23
	rolePanel       uint32 = 39
	roleApplication uint32 = 75

	stateActive        = 1
	stateChecked       = 4
	stateEditable      = 7
	stateEnabled       = 8
	stateExpandable    = 9
	stateExpanded      = 10
	stateFocusable     = 11
	stateFocused       = 12
	stateSelectable    = 22
	stateSelected      = 23
	stateSensitive     = 24
	stateShowing       = 25
	stateVisible       = 30
	stateIndeterminate = 32
	stateCheckable     = 41
)

var stateNames = map[int]string{
	stateActive: "active", stateChecked: "checked", stateEditable: "editable", stateEnabled: "enabled",
	stateExpandable: "expandable", stateExpanded: "expanded", stateFocusable: "focusable", stateFocused: "focused",
	stateSelectable: "selectable", stateSelected: "selected", stateSensitive: "sensitive", stateShowing: "showing",
	stateVisible: "visible", stateIndeterminate: "indeterminate", stateCheckable: "checkable",
}

var accessibleRoles = map[platform.Role]uint32{
	platform.RoleText:        29,
	platform.RoleButton:      43,
	platform.RoleCheckBox:    7,
	platform.RoleSwitch:      62,
	platform.RoleRadioButton: 44,
	platform.RoleLink:        88,
	platform.RoleHeading:     83,
	platform.RoleImage:       27,
	platform.RoleList:        31,
	platform.RoleListItem:    32,
	platform.RoleTab:         37,
	platform.RoleTabList:     38,
	platform.RoleMenu:        33,
	platform.RoleMenuItem:    35,
	platform.RoleSlider:      51,
	platform.RoleProgressBar: 42,
	platform.RoleDialog:      16,
	platform.RoleTextField:   79,
}

var roleNames = map[uint32]string{
	7: "check box", 16: "dialog", 23: "frame", 27: "image", 29: "label", 31: "list", 32: "list item", 33: "menu",
	35: "menu item", 37: "page tab", 38: "page tab list", 39: "panel", 42: "progress bar", 43: "button",
	44: "radio button", 51: "slider", 62: "toggle button", 75: "application", 79: "entry", 83: "heading", 88: "link",
}

func accessibleRole(r platform.Role) uint32 {
	if role, ok := accessibleRoles[r]; ok {
		return role
	}
	return rolePanel
}

func states(bits ...int) (set uint64) {
	for _, bit := range bits {
		set |= 1 << bit
	}
	return set
}

func nodeStates(n *platform.AccessibleNode, active bool) uint64 {
	set := states(stateVisible)
	for _, s := range []struct {
		on  bool
		bit int
	}{
		{!n.Disabled, stateEnabled},
		{!n.Disabled, stateSensitive},
		{n.Visible.Width > 0 && n.Visible.Height > 0, stateShowing},
		{n.Focusable, stateFocusable},
		{n.Focused && active, stateFocused},
		{n.Checked != 0, stateCheckable},
		{n.Checked == 2, stateChecked},
		{n.Checked == 3, stateIndeterminate},
		{n.Expanded != 0, stateExpandable},
		{n.Expanded == 2, stateExpanded},
		{n.Selected || n.Role == platform.RoleTab, stateSelectable},
		{n.Selected, stateSelected},
		{n.Input != nil && !n.Disabled, stateEditable},
	} {
		if s.on {
			set |= states(s.bit)
		}
	}
	return set
}

func nodeInterfaces(n *platform.AccessibleNode) []string {
	all := []string{ifaceAccessible, ifaceComponent}
	if n.Press || n.Adjust {
		all = append(all, ifaceAction)
	}
	if n.Range != nil {
		all = append(all, ifaceValue)
	}
	if n.Input != nil {
		all = append(all, ifaceText)
		if !n.Disabled {
			all = append(all, ifaceEditableText)
		}
	}
	return all
}

type accessibleAction struct {
	name   string
	action platform.AccessibleAction
}

func (i *accessibleItem) actions() (all []accessibleAction) {
	if i.node.Press {
		all = append(all, accessibleAction{"click", platform.AccessiblePress})
	}
	if i.node.Adjust {
		all = append(all, accessibleAction{"increment", platform.AccessibleIncrement}, accessibleAction{"decrement", platform.AccessibleDecrement})
	}
	return all
}

func (i *accessibleItem) act(action platform.AccessibleAction) bool {
	return i.window != nil && i.window.accessibility.act != nil && i.window.accessibility.act(i.node.ID, action)
}

// cacheItem is how the Cache interface describes an object.
type cacheItem struct {
	Object, App, Parent objectRef
	Index, Children     int32
	Interfaces          []string
	Name                string
	Role                uint32
	Description         string
	States              []uint32
}

func (a *App) cacheItem(i *accessibleItem) cacheItem {
	return cacheItem{
		a.ref(i.path), a.ref(rootPath), a.parentRef(i), int32(i.index), int32(len(i.children)),
		i.interfaces, i.name, i.role, i.description, stateWords(i.states),
	}
}

func (a *App) parentRef(i *accessibleItem) objectRef {
	if i.path != rootPath {
		return a.ref(i.parent)
	}
	if a.accessibility.desktop.Path == "" { // the registry has not answered yet
		return objectRef{"", nullPath}
	}
	return a.accessibility.desktop
}

func stateWords(set uint64) []uint32 { return []uint32{uint32(set), uint32(set >> 32)} }

// onMain runs fn on the main thread and waits for it.
func (a *App) onMain(fn func()) *dbus.Error {
	done := make(chan struct{})
	a.Dispatch(func() { fn(); close(done) })
	select {
	case <-done:
		return nil
	case <-a.accessibility.ctx.Done():
		return dbus.MakeFailedError(errors.New("the app has quit"))
	}
}

// with calls fn on the main thread with the object that a message is for, if
// the object has the interface.
func (a *App) with(m dbus.Message, iface string, fn func(i *accessibleItem)) *dbus.Error {
	path, _ := m.Headers[dbus.FieldPath].Value().(dbus.ObjectPath)
	var failed *dbus.Error
	err := a.onMain(func() {
		i := a.findAccessible(path)
		switch {
		case i == nil:
			e := dbus.MakeNoObjectError(path)
			failed = &e
		case !slices.Contains(i.interfaces, iface):
			e := dbus.MakeUnknownInterfaceError(iface)
			failed = &e
		default:
			fn(i)
		}
	})
	if err != nil {
		return err
	}
	return failed
}

// exportAccessible answers the calls of assistive technology.
func (a *App) exportAccessible(conn *dbus.Conn) error {
	for iface, methods := range map[string]map[string]any{
		"org.freedesktop.DBus.Properties": a.propertyMethods(),
		ifaceAccessible:                   a.accessibleMethods(),
		ifaceApplication:                  {"GetLocale": func(uint32) (string, *dbus.Error) { return "", nil }},
		ifaceComponent:                    a.componentMethods(),
		ifaceAction:                       a.actionMethods(),
		ifaceText:                         a.textMethods(),
		ifaceEditableText:                 a.editableTextMethods(),
	} {
		if err := conn.ExportSubtreeMethodTable(methods, "/org/a11y/atspi/accessible", iface); err != nil {
			return err
		}
	}
	return conn.ExportMethodTable(map[string]any{
		"GetItems": func() (items []cacheItem, err *dbus.Error) {
			err = a.onMain(func() {
				items = append(items, a.cacheItem(a.rootItem()))
				for _, w := range a.sortedWindows() {
					for i := range w.accessibility.items {
						items = append(items, a.cacheItem(&w.accessibility.items[i]))
					}
				}
			})
			return items, err
		},
	}, cachePath, "org.a11y.atspi.Cache")
}

// properties returns the properties of an interface.
func (a *App) properties(i *accessibleItem, iface string) map[string]dbus.Variant {
	values := map[string]any{}
	switch iface {
	case ifaceAccessible:
		values = map[string]any{
			"Name": i.name, "Description": i.description, "Parent": a.parentRef(i), "ChildCount": int32(len(i.children)),
			"Locale": "", "AccessibleId": "",
		}
	case ifaceApplication:
		values = map[string]any{"ToolkitName": "go-pui", "Version": "", "AtspiVersion": "2.1", "Id": a.accessibility.id}
	case ifaceAction:
		values = map[string]any{"NActions": int32(len(i.actions()))}
	case ifaceValue:
		r := i.node.Range
		values = map[string]any{
			"MinimumValue": r.Min, "MaximumValue": r.Max, "CurrentValue": r.Value, "MinimumIncrement": 0.0, "Text": i.node.Value,
		}
	case ifaceText:
		_, caret := i.selection()
		values = map[string]any{"CharacterCount": int32(len([]rune(i.node.Value))), "CaretOffset": int32(caret)}
	}
	variants := make(map[string]dbus.Variant, len(values))
	for name, value := range values {
		variants[name] = dbus.MakeVariant(value)
	}
	return variants
}

func (a *App) propertyMethods() map[string]any {
	getAll := func(m dbus.Message, iface string) (all map[string]dbus.Variant, err *dbus.Error) {
		err = a.with(m, iface, func(i *accessibleItem) { all = a.properties(i, iface) })
		return all, err
	}
	return map[string]any{
		"GetAll": getAll,
		"Get": func(m dbus.Message, iface, name string) (dbus.Variant, *dbus.Error) {
			all, err := getAll(m, iface)
			value, ok := all[name]
			if err == nil && !ok {
				err = dbus.MakeFailedError(errors.New("there is no property " + name))
			}
			return value, err
		},
		"Set": func(m dbus.Message, iface, name string, value dbus.Variant) *dbus.Error {
			id, ok := value.Value().(int32)
			if iface != ifaceApplication || name != "Id" || !ok {
				return dbus.MakeFailedError(errors.New("the property cannot be set"))
			}
			return a.with(m, iface, func(*accessibleItem) { a.accessibility.id = id })
		},
	}
}

type relation struct {
	Type    uint32
	Targets []objectRef
}

func (a *App) accessibleMethods() map[string]any {
	const iface = ifaceAccessible
	roleName := func(m dbus.Message) (name string, err *dbus.Error) {
		err = a.with(m, iface, func(i *accessibleItem) { name = roleNames[i.role] })
		return name, err
	}
	return map[string]any{
		"GetChildAtIndex": func(m dbus.Message, index int32) (child objectRef, err *dbus.Error) {
			err = a.with(m, iface, func(i *accessibleItem) {
				child = objectRef{"", nullPath}
				if index >= 0 && int(index) < len(i.children) {
					child = a.ref(i.children[index])
				}
			})
			return child, err
		},
		"GetChildren": func(m dbus.Message) (children []objectRef, err *dbus.Error) {
			err = a.with(m, iface, func(i *accessibleItem) {
				for _, c := range i.children {
					children = append(children, a.ref(c))
				}
			})
			return children, err
		},
		"GetIndexInParent": func(m dbus.Message) (index int32, err *dbus.Error) {
			err = a.with(m, iface, func(i *accessibleItem) { index = int32(i.index) })
			return index, err
		},
		"GetRelationSet": func(m dbus.Message) ([]relation, *dbus.Error) {
			return nil, a.with(m, iface, func(*accessibleItem) {})
		},
		"GetRole": func(m dbus.Message) (role uint32, err *dbus.Error) {
			err = a.with(m, iface, func(i *accessibleItem) { role = i.role })
			return role, err
		},
		"GetRoleName":          roleName,
		"GetLocalizedRoleName": roleName,
		"GetState": func(m dbus.Message) (set []uint32, err *dbus.Error) {
			err = a.with(m, iface, func(i *accessibleItem) { set = stateWords(i.states) })
			return set, err
		},
		"GetAttributes": func(m dbus.Message) (attributes map[string]string, err *dbus.Error) {
			err = a.with(m, iface, func(i *accessibleItem) {
				attributes = map[string]string{"toolkit": "go-pui"}
				if i.node.Level > 0 {
					attributes["level"] = strconv.Itoa(i.node.Level)
				}
				if i.node.Value != "" && i.node.Input == nil {
					attributes["valuetext"] = i.node.Value
				}
			})
			return attributes, err
		},
		"GetApplication": func(m dbus.Message) (app objectRef, err *dbus.Error) {
			err = a.with(m, iface, func(*accessibleItem) { app = a.ref(rootPath) })
			return app, err
		},
		"GetInterfaces": func(m dbus.Message) (all []string, err *dbus.Error) {
			err = a.with(m, iface, func(i *accessibleItem) { all = i.interfaces })
			return all, err
		},
	}
}

func (a *App) componentMethods() map[string]any {
	const iface = ifaceComponent
	extents := func(m dbus.Message, coordinates uint32) (r [4]int32, err *dbus.Error) {
		err = a.with(m, iface, func(i *accessibleItem) { r = i.screenRect(i.node.Bounds, coordinates) })
		return r, err
	}
	return map[string]any{
		"Contains": func(m dbus.Message, x, y int32, coordinates uint32) (bool, *dbus.Error) {
			r, err := extents(m, coordinates)
			return x >= r[0] && x < r[0]+r[2] && y >= r[1] && y < r[1]+r[3], err
		},
		"GetAccessibleAtPoint": func(m dbus.Message, x, y int32, coordinates uint32) (at objectRef, err *dbus.Error) {
			err = a.with(m, iface, func(i *accessibleItem) {
				at = objectRef{"", nullPath}
				if found := i.itemAt(x, y, coordinates); found != nil {
					at = a.ref(found.path)
				}
			})
			return at, err
		},
		"GetExtents": func(m dbus.Message, coordinates uint32) (struct{ X, Y, Width, Height int32 }, *dbus.Error) {
			r, err := extents(m, coordinates)
			return struct{ X, Y, Width, Height int32 }{r[0], r[1], r[2], r[3]}, err
		},
		"GetPosition": func(m dbus.Message, coordinates uint32) (x, y int32, err *dbus.Error) {
			r, err := extents(m, coordinates)
			return r[0], r[1], err
		},
		"GetSize": func(m dbus.Message) (width, height int32, err *dbus.Error) {
			r, err := extents(m, coordWindow)
			return r[2], r[3], err
		},
		"GetLayer": func(m dbus.Message) (layer uint32, err *dbus.Error) {
			err = a.with(m, iface, func(i *accessibleItem) {
				layer = 3 // a widget
				if i.parent == rootPath {
					layer = 7 // a window
				}
			})
			return layer, err
		},
		"GetMDIZOrder": func(dbus.Message) (int16, *dbus.Error) { return 0, nil },
		"GetAlpha":     func(dbus.Message) (float64, *dbus.Error) { return 1, nil },
		"GrabFocus": func(m dbus.Message) (done bool, err *dbus.Error) {
			err = a.with(m, iface, func(i *accessibleItem) { done = i.node.Focusable && i.act(platform.AccessibleFocus) })
			return done, err
		},
	}
}

func (a *App) actionMethods() map[string]any {
	const iface = ifaceAction
	name := func(m dbus.Message, index int32) (name string, err *dbus.Error) {
		err = a.with(m, iface, func(i *accessibleItem) {
			if all := i.actions(); index >= 0 && int(index) < len(all) {
				name = all[index].name
			}
		})
		return name, err
	}
	none := func(dbus.Message, int32) (string, *dbus.Error) { return "", nil }
	type description struct{ Name, Description, KeyBinding string }
	return map[string]any{
		"GetName":          name,
		"GetLocalizedName": name,
		"GetDescription":   none,
		"GetKeyBinding":    none,
		"GetActions": func(m dbus.Message) (all []description, err *dbus.Error) {
			err = a.with(m, iface, func(i *accessibleItem) {
				for _, action := range i.actions() {
					all = append(all, description{Name: action.name})
				}
			})
			return all, err
		},
		"DoAction": func(m dbus.Message, index int32) (done bool, err *dbus.Error) {
			err = a.with(m, iface, func(i *accessibleItem) {
				if all := i.actions(); index >= 0 && int(index) < len(all) {
					done = i.act(all[index].action)
				}
			})
			return done, err
		},
	}
}

// Units of text.
const (
	unitCharacter = iota
	unitWord
	unitLine // the whole paragraph, as InputHandler does not know where lines wrap
)

// oldUnit converts the boundary types of GetTextAtOffset.
func oldUnit(boundary uint32) int {
	switch boundary {
	case 0:
		return unitCharacter
	case 1, 2:
		return unitWord
	}
	return unitLine
}

// textUnit returns the unit of text around a character.
func textUnit(text []rune, offset, unit int) (start, end int) {
	offset = min(max(offset, 0), len(text))
	start, end = offset, offset
	switch unit {
	case unitCharacter:
		return start, min(offset+1, len(text))
	case unitWord: // with the space after it
		space := func(i int) bool { return unicode.IsSpace(text[i]) }
		for start > 0 && (start == len(text) || space(start) || !space(start-1)) {
			start--
		}
		end = start
		for end < len(text) && !space(end) {
			end++
		}
		for end < len(text) && space(end) {
			end++
		}
	default:
		for start > 0 && text[start-1] != '\n' {
			start--
		}
		for end < len(text) && text[end] != '\n' {
			end++
		}
		end = min(end+1, len(text))
	}
	return start, end
}

func (a *App) textMethods() map[string]any {
	const iface = ifaceText
	// unitAt finds the unit of text that choose picks.
	unitAt := func(m dbus.Message, choose func(text []rune) (start, end int)) (s string, start, end int32, err *dbus.Error) {
		err = a.with(m, iface, func(i *accessibleItem) {
			text := []rune(i.node.Value)
			from, to := choose(text)
			s, start, end = string(text[from:to]), int32(from), int32(to)
		})
		return s, start, end, err
	}
	extents := func(m dbus.Message, start, end int32, coordinates uint32) (x, y, width, height int32, err *dbus.Error) {
		err = a.with(m, iface, func(i *accessibleItem) {
			if left, top, w, h, ok := i.node.Input.Bounds(i.unitRange(int(start), int(end))); ok {
				r := i.screenRect(platform.Rect{X: left, Y: top, Width: w, Height: h}, coordinates)
				x, y, width, height = r[0], r[1], r[2], r[3]
			}
		})
		return x, y, width, height, err
	}
	no := func(dbus.Message, int32) (bool, *dbus.Error) { return false, nil }
	noRange := func(dbus.Message, int32, int32) (bool, *dbus.Error) { return false, nil }
	attributes := func(m dbus.Message) (all map[string]string, start, end int32, err *dbus.Error) {
		err = a.with(m, iface, func(i *accessibleItem) { end = int32(len([]rune(i.node.Value))) })
		return map[string]string{}, 0, end, err
	}
	noAttributes := func(dbus.Message) (map[string]string, *dbus.Error) { return map[string]string{}, nil }
	return map[string]any{
		"GetText": func(m dbus.Message, start, end int32) (string, *dbus.Error) {
			s, _, _, err := unitAt(m, func(text []rune) (int, int) {
				to := int(end)
				if to < 0 || to > len(text) {
					to = len(text)
				}
				return min(max(int(start), 0), to), to
			})
			return s, err
		},
		"GetCharacterAtOffset": func(m dbus.Message, offset int32) (character int32, err *dbus.Error) {
			err = a.with(m, iface, func(i *accessibleItem) {
				if text := []rune(i.node.Value); offset >= 0 && int(offset) < len(text) {
					character = text[offset]
				}
			})
			return character, err
		},
		"GetStringAtOffset": func(m dbus.Message, offset int32, granularity uint32) (string, int32, int32, *dbus.Error) {
			unit := min(int(granularity), unitLine) // sentences, lines and paragraphs
			return unitAt(m, func(text []rune) (int, int) { return textUnit(text, int(offset), unit) })
		},
		"GetTextAtOffset": func(m dbus.Message, offset int32, boundary uint32) (string, int32, int32, *dbus.Error) {
			return unitAt(m, func(text []rune) (int, int) { return textUnit(text, int(offset), oldUnit(boundary)) })
		},
		"GetTextBeforeOffset": func(m dbus.Message, offset int32, boundary uint32) (string, int32, int32, *dbus.Error) {
			return unitAt(m, func(text []rune) (int, int) {
				start, _ := textUnit(text, int(offset), oldUnit(boundary))
				if start == 0 {
					return 0, 0
				}
				return textUnit(text, start-1, oldUnit(boundary))
			})
		},
		"GetTextAfterOffset": func(m dbus.Message, offset int32, boundary uint32) (string, int32, int32, *dbus.Error) {
			return unitAt(m, func(text []rune) (int, int) {
				_, end := textUnit(text, int(offset), oldUnit(boundary))
				if end == len(text) {
					return end, end
				}
				return textUnit(text, end, oldUnit(boundary))
			})
		},
		"GetNSelections": func(m dbus.Message) (n int32, err *dbus.Error) {
			err = a.with(m, iface, func(i *accessibleItem) {
				if start, end := i.selection(); start != end {
					n = 1
				}
			})
			return n, err
		},
		"GetSelection": func(m dbus.Message, index int32) (start, end int32, err *dbus.Error) {
			err = a.with(m, iface, func(i *accessibleItem) {
				if index == 0 {
					from, to := i.selection()
					start, end = int32(from), int32(to)
				}
			})
			return start, end, err
		},
		// InputHandler cannot move the caret.
		"SetCaretOffset":  no,
		"RemoveSelection": no,
		"AddSelection":    noRange,
		"SetSelection":    func(dbus.Message, int32, int32, int32) (bool, *dbus.Error) { return false, nil },
		"GetCharacterExtents": func(m dbus.Message, offset int32, coordinates uint32) (x, y, width, height int32, err *dbus.Error) {
			return extents(m, offset, offset+1, coordinates)
		},
		"GetRangeExtents": extents,
		"GetOffsetAtPoint": func(m dbus.Message, x, y int32, coordinates uint32) (offset int32, err *dbus.Error) {
			err = a.with(m, iface, func(i *accessibleItem) {
				offset = -1
				// The size of a point on the screen gives the scale.
				origin, unit := i.screenRect(platform.Rect{}, coordinates), i.screenRect(platform.Rect{Width: 1000, Height: 1000}, coordWindow)
				if unit[2] == 0 {
					return
				}
				ratio := float64(unit[2]) / 1000
				at, ok := i.node.Input.IndexAt(float64(x-origin[0])/ratio, float64(y-origin[1])/ratio)
				if ok {
					before := platform.AccessibleNode{Value: i.node.Value, Selection: platform.Range{End: at}}
					_, end := (&accessibleItem{node: before}).selection()
					offset = int32(end)
				}
			})
			return offset, err
		},
		"GetAttributes": func(m dbus.Message, _ int32) (map[string]string, int32, int32, *dbus.Error) { return attributes(m) },
		"GetAttributeRun": func(m dbus.Message, _ int32, _ bool) (map[string]string, int32, int32, *dbus.Error) {
			return attributes(m)
		},
		"GetAttributeValue":      func(dbus.Message, int32, string) (string, *dbus.Error) { return "", nil },
		"GetDefaultAttributes":   noAttributes,
		"GetDefaultAttributeSet": noAttributes,
	}
}

func (a *App) editableTextMethods() map[string]any {
	replace := func(m dbus.Message, start, end int32, text string) (done bool, err *dbus.Error) {
		err = a.with(m, ifaceEditableText, func(i *accessibleItem) {
			if end < 0 {
				end = int32(len([]rune(i.node.Value)))
			}
			if start < 0 || start > end {
				return
			}
			r := i.unitRange(int(start), int(end))
			i.node.Input.Replace(&r, text)
			done = true
		})
		return done, err
	}
	return map[string]any{
		"SetTextContents": func(m dbus.Message, text string) (bool, *dbus.Error) { return replace(m, 0, -1, text) },
		"DeleteText":      func(m dbus.Message, start, end int32) (bool, *dbus.Error) { return replace(m, start, end, "") },
		"InsertText": func(m dbus.Message, at int32, text string, length int32) (bool, *dbus.Error) {
			if length >= 0 && int(length) < len(text) { // in bytes
				text = strings.ToValidUTF8(text[:length], "")
			}
			return replace(m, at, at, text)
		},
	}
}
