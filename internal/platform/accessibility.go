package platform

// Role says what an accessible element is.
type Role uint8

const (
	RoleNone Role = iota
	RoleText
	RoleGroup
	RoleButton
	RoleCheckBox
	RoleSwitch
	RoleRadioButton
	RoleLink
	RoleHeading
	RoleImage
	RoleList
	RoleListItem
	RoleTab
	RoleTabList
	RoleMenu
	RoleMenuItem
	RoleSlider
	RoleProgressBar
	RoleDialog
	RoleTextField
)

// AccessibleNode is an element that assistive technology can see.
type AccessibleNode struct {
	ID     uint64 // the same in each frame
	Parent int    // index of the node around it, which comes earlier, or -1

	Role        Role
	Label       string
	Description string
	Value       string
	Checked     uint8 // 0 if it cannot be checked, or else 1 for off, 2 for on and 3 for mixed
	Expanded    uint8 // 0 if it cannot be expanded, or else 1 for no and 2 for yes
	Selected    bool
	Disabled    bool
	Level       int
	Range       *AccessibleRange

	Input     InputHandler // of a text field, whose text is Value, or nil
	Selection Range        // in Value, if there is an Input

	Bounds    Rect // in the window, in logical pixels
	Visible   Rect // the part of Bounds that is not clipped
	Focusable bool
	Focused   bool
	Press     bool // AccessiblePress does something
	Adjust    bool // so do AccessibleIncrement and AccessibleDecrement
}

// AccessibleRange is the value of a slider or progress bar.
type AccessibleRange struct{ Value, Min, Max float64 }

// AccessibleAction is something that assistive technology does to an element.
type AccessibleAction uint8

const (
	AccessiblePress AccessibleAction = iota
	AccessibleFocus
	AccessibleIncrement
	AccessibleDecrement
)
