package platform

// Menu is a menu of the menu bar.
type Menu struct {
	Name  string
	Items []MenuItem
}

// MenuItem is an item of a menu. Without a name, it is a line between others.
type MenuItem struct {
	Name    string
	ID      int // given to the functions of SetMenus
	Edit    EditCommand
	Checked bool
	Submenu []MenuItem // if not nil, the item opens these
}

// EditCommand is a command that the text fields of the system also know.
type EditCommand int

const (
	EditNone EditCommand = iota
	EditCut
	EditCopy
	EditPaste
	EditSelectAll
)

// MenuState is what changes about a menu item with the focus.
type MenuState struct {
	Enabled   bool
	Key       string // of the shortcut, named as in KeyEvent, or empty
	Modifiers Modifiers
}
