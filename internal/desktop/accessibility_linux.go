package desktop

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"unicode/utf16"

	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/godbus/dbus/v5"

	"github.com/gosuda/go-pui/internal/platform"
)

// appAccessibility connects the app to assistive technology through AT-SPI,
// which is a set of D-Bus interfaces.
type appAccessibility struct {
	ctx     context.Context // ends when the app stops
	conn    *dbus.Conn      // nil until assistive technology is in use
	desktop objectRef       // the parent of the app
	id      int32           // chosen by the registry
}

// windowAccessibility is what assistive technology knows about a window.
type windowAccessibility struct {
	start func()
	act   func(id uint64, action platform.AccessibleAction) bool
	nodes []platform.AccessibleNode
	items []accessibleItem // the window and its nodes; parents come first
	at    map[dbus.ObjectPath]int
}

// objectRef names an object of an app on the bus.
type objectRef struct {
	Name string
	Path dbus.ObjectPath
}

const (
	rootPath  = dbus.ObjectPath("/org/a11y/atspi/accessible/root")
	nullPath  = dbus.ObjectPath("/org/a11y/atspi/null")
	cachePath = dbus.ObjectPath("/org/a11y/atspi/cache")
)

// accessibleItem is the app, a window or a node as AT-SPI describes it.
type accessibleItem struct {
	path, parent      dbus.ObjectPath
	index             int // in the parent
	children          []dbus.ObjectPath
	interfaces        []string
	name, description string
	role              uint32
	states            uint64
	window            *Window                 // nil for the app
	node              platform.AccessibleNode // only has bounds for a window
}

// startAccessible waits for assistive technology in the background. The
// function it returns ends the connection.
func (a *App) startAccessible() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	a.accessibility.ctx = ctx
	go func() {
		if err := a.connectAccessible(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("go-pui: connect to assistive technology", "error", err)
		}
	}()
	return cancel
}

func (a *App) connectAccessible(ctx context.Context) error {
	address, err := accessibilityBus(ctx)
	if err != nil || address == "" {
		return err
	}
	conn, err := dbus.Connect(address, dbus.WithContext(ctx))
	if err != nil {
		return err
	}
	if err := a.exportAccessible(conn); err != nil {
		return err
	}
	a.Dispatch(func() {
		a.accessibility.conn = conn
		for _, w := range a.sortedWindows() {
			w.showAccessible()
		}
	})
	var desktop objectRef
	registry := conn.Object("org.a11y.atspi.Registry", rootPath)
	err = registry.CallWithContext(ctx, "org.a11y.atspi.Socket.Embed", 0, objectRef{conn.Names()[0], rootPath}).Store(&desktop)
	if err != nil {
		return err
	}
	a.Dispatch(func() { a.accessibility.desktop = desktop })
	return nil
}

// accessibilityBus waits until assistive technology is in use and returns the
// address of its bus. The address is empty if the system has none.
func accessibilityBus(ctx context.Context) (string, error) {
	session, err := dbus.SessionBusPrivateNoAutoStartup(dbus.WithContext(ctx))
	if err != nil {
		return "", nil // there is no session bus
	}
	defer session.Close()
	if err := session.Auth(nil); err != nil {
		return "", err
	}
	if err := session.Hello(); err != nil {
		return "", err
	}
	changes := make(chan *dbus.Signal, 8)
	session.Signal(changes)
	err = session.AddMatchSignalContext(ctx, dbus.WithMatchObjectPath("/org/a11y/bus"),
		dbus.WithMatchInterface("org.freedesktop.DBus.Properties"), dbus.WithMatchMember("PropertiesChanged"))
	if err != nil {
		return "", err
	}
	bus := session.Object("org.a11y.Bus", "/org/a11y/bus")
	for {
		enabled, err := bus.GetProperty("org.a11y.Status.IsEnabled")
		if err != nil {
			return "", nil // the system has no accessibility bus
		}
		reader, _ := bus.GetProperty("org.a11y.Status.ScreenReaderEnabled")
		if enabled.Value() == true || reader.Value() == true {
			break
		}
		select {
		case _, ok := <-changes:
			if !ok {
				return "", nil
			}
		case <-ctx.Done():
			return "", nil
		}
	}
	var address string
	err = bus.CallWithContext(ctx, "org.a11y.Bus.GetAddress", 0).Store(&address)
	return address, err
}

func (a *App) sortedWindows() []*Window {
	return slices.SortedFunc(maps.Values(a.windows), func(v, w *Window) int { return cmp.Compare(v.id, w.id) })
}

func (a *App) ref(path dbus.ObjectPath) objectRef {
	return objectRef{a.accessibility.conn.Names()[0], path}
}

// OnAccessible sets the functions for assistive technology. Start is called once
// it is in use, and SetAccessible then has to set the content of the window for
// each frame. Act does something to an element.
func (w *Window) OnAccessible(start func(), act func(id uint64, action platform.AccessibleAction) bool) {
	w.accessibility.start, w.accessibility.act = start, act
	if w.app.accessibility.conn != nil {
		w.showAccessible()
	}
}

// openAccessible does nothing, as the app connects to assistive technology.
func (w *Window) openAccessible() {}

func (w *Window) showAccessible() {
	if w.accessibility.start != nil {
		w.accessibility.start()
	}
	w.updateAccessible()
}

// SetAccessible sets the accessible elements of the window.
func (w *Window) SetAccessible(nodes []platform.AccessibleNode) {
	w.accessibility.nodes = nodes
	w.updateAccessible()
}

// updateAccessible tells assistive technology what has changed in the window.
func (w *Window) updateAccessible() {
	a := w.app
	if w.native == nil || a.accessibility.conn == nil {
		return
	}
	old, before := w.accessibility.items, w.accessibility.at
	items := w.accessibleItems()
	at := make(map[dbus.ObjectPath]int, len(items))
	for i, item := range items {
		at[item.path] = i
	}
	w.accessibility.items, w.accessibility.at = items, at

	for _, o := range old {
		if _, ok := at[o.path]; !ok {
			a.dropAccessible(o.path)
		}
	}
	if len(old) == 0 {
		index := slices.Index(a.sortedWindows(), w)
		a.emitCache("AddAccessible", a.cacheItem(&items[0]))
		a.emitObject(rootPath, "ChildrenChanged", "add", index, 0, a.ref(items[0].path))
		a.emitWindow(items[0].path, "Create", items[0].name)
	}
	for i := range items {
		item := &items[i]
		var children []dbus.ObjectPath
		if j, ok := before[item.path]; ok {
			children = old[j].children
			if !slices.Equal(old[j].interfaces, item.interfaces) {
				a.emitCache("AddAccessible", a.cacheItem(item))
			}
			a.emitChanges(&old[j], item)
		}
		a.emitChildren(item, children)
	}
}

// emitChildren reports how the children of an item differ from those before.
func (a *App) emitChildren(item *accessibleItem, before []dbus.ObjectPath) {
	if slices.Equal(before, item.children) {
		return
	}
	now := make(map[dbus.ObjectPath]bool, len(item.children))
	for _, c := range item.children {
		now[c] = true
	}
	var list []dbus.ObjectPath
	for _, c := range before {
		if now[c] {
			list = append(list, c)
		} else {
			a.emitObject(item.path, "ChildrenChanged", "remove", len(list), 0, a.ref(c))
		}
	}
	w := item.window
	for i, c := range item.children {
		if i < len(list) && list[i] == c {
			continue
		}
		if j := slices.Index(list, c); j >= 0 { // it has moved
			list = slices.Delete(list, j, j+1)
			a.emitObject(item.path, "ChildrenChanged", "remove", j, 0, a.ref(c))
		}
		list = slices.Insert(list, i, c)
		a.emitCache("AddAccessible", a.cacheItem(&w.accessibility.items[w.accessibility.at[c]]))
		a.emitObject(item.path, "ChildrenChanged", "add", i, 0, a.ref(c))
	}
}

// emitChanges reports how an item differs from what it was before.
func (a *App) emitChanges(o, n *accessibleItem) {
	if o.name != n.name {
		a.emitObject(n.path, "PropertyChange", "accessible-name", 0, 0, n.name)
	}
	if o.description != n.description {
		a.emitObject(n.path, "PropertyChange", "accessible-description", 0, 0, n.description)
	}
	if o.role != n.role {
		a.emitObject(n.path, "PropertyChange", "accessible-role", 0, 0, n.role)
	}
	if r := n.node.Range; r != nil && (o.node.Range == nil || *o.node.Range != *r) {
		a.emitObject(n.path, "PropertyChange", "accessible-value", 0, 0, r.Value)
	}
	if n.node.Input != nil && o.node.Input != nil {
		a.emitText(o, n)
	}
	for bit, name := range stateNames {
		if mask := uint64(1) << bit; (o.states^n.states)&mask != 0 {
			on := 0
			if n.states&mask != 0 {
				on = 1
			}
			a.emitObject(n.path, "StateChanged", name, on, 0, int32(0))
		}
	}
}

func (a *App) emitText(o, n *accessibleItem) {
	if o.node.Value != n.node.Value {
		before, now := []rune(o.node.Value), []rune(n.node.Value)
		start := 0
		for start < len(before) && start < len(now) && before[start] == now[start] {
			start++
		}
		end := 0
		for end < len(before)-start && end < len(now)-start && before[len(before)-1-end] == now[len(now)-1-end] {
			end++
		}
		if gone := before[start : len(before)-end]; len(gone) > 0 {
			a.emitObject(n.path, "TextChanged", "delete", start, len(gone), string(gone))
		}
		if added := now[start : len(now)-end]; len(added) > 0 {
			a.emitObject(n.path, "TextChanged", "insert", start, len(added), string(added))
		}
	}
	oldStart, oldEnd := o.selection()
	start, end := n.selection()
	if oldEnd != end {
		a.emitObject(n.path, "TextCaretMoved", "", end, 0, int32(0))
	}
	if (oldStart != start || oldEnd != end) && (oldStart != oldEnd || start != end) {
		a.emitObject(n.path, "TextSelectionChanged", "", 0, 0, int32(0))
	}
}

// dropAccessible reports that an object is gone.
func (a *App) dropAccessible(path dbus.ObjectPath) {
	a.emitObject(path, "StateChanged", "defunct", 1, 0, int32(0))
	a.emitCache("RemoveAccessible", a.ref(path))
}

// closeAccessible reports that the window is gone. It is no longer one of the
// windows of the app.
func (w *Window) closeAccessible() {
	a, items := w.app, w.accessibility.items
	w.accessibility = windowAccessibility{}
	if len(items) == 0 {
		return
	}
	index := 0
	for _, other := range a.windows {
		if other.id < w.id {
			index++
		}
	}
	a.emitWindow(items[0].path, "Destroy", items[0].name)
	a.emitObject(rootPath, "ChildrenChanged", "remove", index, 0, a.ref(items[0].path))
	for _, item := range items {
		a.dropAccessible(item.path)
	}
}

// focusAccessible reports that the window has got or lost the keyboard.
func (w *Window) focusAccessible() {
	w.updateAccessible()
	if items := w.accessibility.items; len(items) > 0 {
		event := "Deactivate"
		if w.has(sdl.WINDOW_INPUT_FOCUS) {
			event = "Activate"
		}
		w.app.emitWindow(items[0].path, event, items[0].name)
	}
}

func (a *App) emitObject(path dbus.ObjectPath, event, detail string, detail1, detail2 int, value any) {
	a.emit(path, "org.a11y.atspi.Event.Object."+event, detail, int32(detail1), int32(detail2), dbus.MakeVariant(value), map[string]dbus.Variant{})
}

func (a *App) emitWindow(path dbus.ObjectPath, event, name string) {
	a.emit(path, "org.a11y.atspi.Event.Window."+event, "", int32(0), int32(0), dbus.MakeVariant(name), map[string]dbus.Variant{})
}

func (a *App) emitCache(event string, value any) {
	a.emit(cachePath, "org.a11y.atspi.Cache."+event, value)
}

func (a *App) emit(path dbus.ObjectPath, name string, values ...any) {
	// This only fails once the connection is closed, and then nobody listens.
	_ = a.accessibility.conn.Emit(path, name, values...)
}

// accessibleItems describes the window and its nodes.
func (w *Window) accessibleItems() []accessibleItem {
	nodes := w.accessibility.nodes
	active := w.has(sdl.WINDOW_INPUT_FOCUS)
	path := dbus.ObjectPath(fmt.Sprintf("/org/a11y/atspi/accessible/w%d", w.id))
	items := make([]accessibleItem, 1, len(nodes)+1)
	window := accessibleItem{
		path: path, parent: rootPath, name: w.native.Title(), role: roleFrame, window: w,
		interfaces: []string{ifaceAccessible, ifaceComponent},
		states:     states(stateEnabled, stateSensitive, stateVisible, stateShowing),
	}
	if active {
		window.states |= states(stateActive)
	}
	if width, height, err := w.native.SizeInPixels(); err == nil {
		scale := float64(w.scale())
		window.node.Bounds = platform.Rect{Width: float64(width) / scale, Height: float64(height) / scale}
		window.node.Visible = window.node.Bounds
	}
	items[0] = window
	for _, n := range nodes {
		parent := &items[n.Parent+1] // the window is before the nodes
		item := accessibleItem{
			path: dbus.ObjectPath(fmt.Sprintf("%s/%d", path, n.ID)), parent: parent.path, index: len(parent.children),
			interfaces: nodeInterfaces(&n), name: n.Label, description: n.Description,
			role: accessibleRole(n.Role), states: nodeStates(&n, active), window: w, node: n,
		}
		parent.children = append(parent.children, item.path)
		items = append(items, item)
	}
	return items
}

// rootItem describes the app.
func (a *App) rootItem() *accessibleItem {
	item := &accessibleItem{
		path: rootPath, parent: a.accessibility.desktop.Path, name: filepath.Base(os.Args[0]), role: roleApplication,
		interfaces: []string{ifaceAccessible, ifaceApplication},
		states:     states(stateEnabled, stateSensitive, stateVisible, stateShowing),
	}
	for _, w := range a.sortedWindows() {
		if len(w.accessibility.items) > 0 {
			item.children = append(item.children, w.accessibility.items[0].path)
		}
	}
	return item
}

// findAccessible returns the item at a path, or nil if there is none.
func (a *App) findAccessible(path dbus.ObjectPath) *accessibleItem {
	if path == rootPath {
		return a.rootItem()
	}
	for _, w := range a.windows {
		if i, ok := w.accessibility.at[path]; ok {
			item := &w.accessibility.items[i]
			if i == 0 {
				item.index = slices.Index(a.rootItem().children, path)
			}
			return item
		}
	}
	return nil
}

// selection returns the selected characters of a text field. The caret is at
// the end.
func (i *accessibleItem) selection() (start, end int) {
	units := utf16.Encode([]rune(i.node.Value))
	characters := func(n int) int { return len(utf16.Decode(units[:min(max(n, 0), len(units))])) }
	return characters(i.node.Selection.Start), characters(i.node.Selection.End)
}

// unitRange converts a range of characters to UTF-16 code units.
func (i *accessibleItem) unitRange(start, end int) platform.Range {
	text := []rune(i.node.Value)
	units := func(n int) int { return len(utf16.Encode(text[:min(max(n, 0), len(text))])) }
	return platform.Range{Start: units(start), End: units(end)}
}

// screenRect converts an area of the window to the coordinates that AT-SPI asks
// for.
func (i *accessibleItem) screenRect(b platform.Rect, coordinates uint32) (r [4]int32) {
	w := i.window
	if w.native == nil {
		return r
	}
	var left, top int32
	switch coordinates {
	case coordScreen:
		// Wayland does not tell apps where they are.
		left, top, _ = w.native.Position()
	case coordParent:
		if at, ok := w.accessibility.at[i.parent]; ok {
			parent := w.accessibility.items[at].node.Bounds
			b.X, b.Y = b.X-parent.X, b.Y-parent.Y
		}
	}
	x, y, err := w.toNative(b.X, b.Y)
	if err != nil {
		return r
	}
	width, height, err := w.toNative(b.Width, b.Height)
	if err != nil {
		return r
	}
	return [4]int32{left + x, top + y, width, height}
}

// itemAt returns the item in front at a position.
func (i *accessibleItem) itemAt(x, y int32, coordinates uint32) *accessibleItem {
	items := i.window.accessibility.items
	for j := range slices.Backward(items) {
		r := items[j].screenRect(items[j].node.Visible, min(coordinates, coordWindow))
		if x >= r[0] && x < r[0]+r[2] && y >= r[1] && y < r[1]+r[3] {
			return &items[j]
		}
	}
	return nil
}
