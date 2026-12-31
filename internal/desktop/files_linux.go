package desktop

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

const (
	xdndVersion  = 5
	xdndStepTime = 10 * time.Millisecond
	xdndTimeout  = 3 * time.Second // for an app that does not answer after the release

	// maxFileList is a bit less than what fits in one request to the X server.
	maxFileList = 256 << 10
)

// DragFiles lets the user drop files on other apps while the left button is
// pressed, and reports whether the drag has started. The window then gets no
// mouse events until FilesEnded.
func (w *Window) DragFiles(paths []string) bool {
	a := w.app
	if w.native == nil || a.drag != nil {
		return false
	}
	if buttons, _, _ := sdl.GetMouseState(); pressedButton(buttons) != 0 {
		return false
	}
	var found []string
	for _, path := range paths {
		if filepath.IsAbs(path) {
			found = append(found, path)
		}
	}
	if len(found) == 0 {
		return false
	}
	var source dragSource
	var err error
	if sdl.GetCurrentVideoDriver() == "wayland" {
		source, err = w.newWaylandSource(found)
	} else {
		source, err = newXdndSource(found)
	}
	if err != nil {
		slog.Error("go-pui: drag files", "error", err)
		return false
	}
	drag := &fileDrag{window: w, paths: found, cancel: source.cancel, refused: true} // until a target takes the files
	a.drag = drag
	w.showCursor()
	accepted := func(accepted bool) {
		a.Dispatch(func() {
			if a.drag == drag && w.native != nil {
				drag.refused = !accepted
				w.showCursor()
			}
		})
	}
	go func() {
		source.run(accepted)
		a.Dispatch(a.endDrag)
	}()
	return true
}

// dragSource gives files to other apps.
type dragSource interface {
	// run returns at the end of the drag. It calls onAccepted when it changes
	// whether the target takes the files.
	run(onAccepted func(bool))
	// cancel ends the drag without a drop. It can be called at any time.
	cancel()
}

// fileList returns files in the format text/uri-list.
func fileList(paths []string) []byte {
	var list strings.Builder
	for _, path := range paths {
		list.WriteString((&url.URL{Scheme: "file", Path: path}).String() + "\r\n")
	}
	return []byte(list.String())
}

// xdndAtoms are the names that the XDND protocol uses.
type xdndAtoms struct {
	aware, selection, enter, position, status, leave, drop, finished, copy, targets, uriList xproto.Atom
}

// xdndSource is the source of a drag in the XDND protocol. It has its own
// connection to the X server and its own window, so it needs nothing from SDL
// and looks like another app to the windows of this one.
type xdndSource struct {
	conn       *xgb.Conn
	root       xproto.Window
	window     xproto.Window // never shown
	atoms      xdndAtoms
	list       []byte
	time       xproto.Timestamp // when the drag started
	events     chan xgb.Event
	canceled   chan struct{}
	onAccepted func(bool) // called when it changes whether the target takes the files

	x, y     int16
	target   xproto.Window // under the pointer, or 0
	version  uint32        // of the protocol that the target uses
	accepted bool
	waiting  bool // for the answer to the last position
	moved    bool // since the last position was sent
}

func newXdndSource(paths []string) (s *xdndSource, err error) {
	list := fileList(paths)
	if len(list) > maxFileList-1024 {
		return nil, fmt.Errorf("%d files are too many for one drag", len(paths))
	}
	conn, err := xgb.NewConn()
	if err != nil {
		return nil, fmt.Errorf("connect to the X server: %w", err)
	}
	defer func() {
		if err != nil {
			conn.Close()
		}
	}()
	s = &xdndSource{conn: conn, list: list, events: make(chan xgb.Event, 64), canceled: make(chan struct{}, 1), onAccepted: func(bool) {}}
	for name, atom := range map[string]*xproto.Atom{
		"XdndAware": &s.atoms.aware, "XdndSelection": &s.atoms.selection, "XdndEnter": &s.atoms.enter,
		"XdndPosition": &s.atoms.position, "XdndStatus": &s.atoms.status, "XdndLeave": &s.atoms.leave,
		"XdndDrop": &s.atoms.drop, "XdndFinished": &s.atoms.finished, "XdndActionCopy": &s.atoms.copy,
		"TARGETS": &s.atoms.targets, "text/uri-list": &s.atoms.uriList,
	} {
		reply, err := xproto.InternAtom(conn, false, uint16(len(name)), name).Reply()
		if err != nil {
			return nil, fmt.Errorf("look up %s: %w", name, err)
		}
		*atom = reply.Atom
	}
	screen := xproto.Setup(conn).DefaultScreen(conn)
	s.root = screen.Root
	if s.window, err = xproto.NewWindowId(conn); err != nil {
		return nil, err
	}
	err = xproto.CreateWindowChecked(conn, 0, s.window, s.root, -1, -1, 1, 1, 0, xproto.WindowClassInputOnly, screen.RootVisual,
		xproto.CwOverrideRedirect|xproto.CwEventMask, []uint32{1, xproto.EventMaskPropertyChange}).Check()
	if err != nil {
		return nil, fmt.Errorf("create the source window: %w", err)
	}
	// A change of a property is the way to learn the time of the X server.
	xproto.ChangeProperty(conn, xproto.PropModeReplace, s.window, s.atoms.selection, xproto.AtomInteger, 8, 0, nil)
	for s.time == 0 {
		event, xerr := conn.WaitForEvent()
		if event == nil && xerr == nil {
			return nil, errors.New("the X server closed the connection")
		}
		if e, ok := event.(xproto.PropertyNotifyEvent); ok {
			s.time = e.Time
		}
	}
	xproto.SetSelectionOwner(conn, s.window, s.atoms.selection, s.time)
	owner, err := xproto.GetSelectionOwner(conn, s.atoms.selection).Reply()
	if err != nil {
		return nil, err
	}
	if owner.Owner != s.window {
		return nil, errors.New("another drag is in progress")
	}
	return s, nil
}

func (s *xdndSource) cancel() {
	select {
	case s.canceled <- struct{}{}:
	default:
	}
}

func (s *xdndSource) run(onAccepted func(bool)) {
	s.onAccepted = onAccepted
	done := make(chan struct{})
	defer close(done)
	defer s.conn.Close()
	go func() {
		defer close(s.events)
		for {
			event, err := s.conn.WaitForEvent()
			if event == nil && err == nil {
				return
			}
			if event == nil { // such as a target that has closed
				continue
			}
			select {
			case s.events <- event:
			case <-done:
				return
			}
		}
	}()
	tick := time.NewTicker(xdndStepTime)
	defer tick.Stop()
	first := true
	for {
		select {
		case <-s.canceled:
			s.leave()
			return
		case event, ok := <-s.events:
			if !ok {
				return
			}
			s.handle(event)
		case <-tick.C:
			// SDL has the mouse until the button is released, so the pointer is
			// asked for its position.
			p, err := xproto.QueryPointer(s.conn, s.root).Reply()
			if err != nil {
				slog.Error("go-pui: drag files", "error", err)
				s.leave()
				return
			}
			if first || p.RootX != s.x || p.RootY != s.y {
				first = false
				s.x, s.y, s.moved = p.RootX, p.RootY, true
				s.enter(s.findTarget())
			}
			if p.Mask&xproto.ButtonMask1 == 0 {
				s.finish()
				return
			}
			s.sendPosition()
		}
	}
}

// findTarget returns the window under the pointer that takes part in the
// protocol, and its version of it. The frame of a window manager does not.
func (s *xdndSource) findTarget() (xproto.Window, uint32) {
	for window := s.root; ; {
		p, err := xproto.TranslateCoordinates(s.conn, s.root, window, s.x, s.y).Reply()
		if err != nil || p.Child == 0 {
			return 0, 0
		}
		window = p.Child
		aware, err := xproto.GetProperty(s.conn, false, window, s.atoms.aware, xproto.GetPropertyTypeAny, 0, 1).Reply()
		if err == nil && aware.Format == 32 && len(aware.Value) >= 4 {
			return window, min(xgb.Get32(aware.Value), xdndVersion)
		}
	}
}

// enter makes a window the target, or none if it is 0.
func (s *xdndSource) enter(target xproto.Window, version uint32) {
	if target == s.target {
		return
	}
	s.leave()
	s.target, s.version = target, version
	if target != 0 {
		s.send(s.atoms.enter, version<<24, uint32(s.atoms.uriList), 0, 0)
	}
}

func (s *xdndSource) leave() {
	if s.target != 0 {
		s.send(s.atoms.leave, 0, 0, 0, 0)
	}
	s.target, s.waiting = 0, false
	s.accept(false)
}

func (s *xdndSource) accept(accepted bool) {
	if s.accepted != accepted {
		s.accepted = accepted
		s.onAccepted(accepted)
	}
}

// sendPosition tells the target about a move once it has answered the last one.
func (s *xdndSource) sendPosition() {
	if s.target == 0 || s.waiting || !s.moved {
		return
	}
	s.waiting, s.moved = true, false
	s.send(s.atoms.position, 0, uint32(uint16(s.x))<<16|uint32(uint16(s.y)), uint32(s.time), uint32(s.atoms.copy))
}

// finish drops the files on the target after its answer to the last position.
func (s *xdndSource) finish() {
	timeout := time.After(xdndTimeout)
	dropped := false
	for s.target != 0 {
		if !dropped {
			s.sendPosition()
			if !s.waiting {
				if !s.accepted {
					break
				}
				s.send(s.atoms.drop, 0, uint32(s.time), 0, 0)
				dropped = true
			}
		}
		select {
		case event, ok := <-s.events:
			if !ok || s.handle(event) && dropped {
				return
			}
		case <-s.canceled:
			if !dropped {
				s.leave()
			}
			return
		case <-timeout:
			if !dropped {
				s.leave()
			}
			return
		}
	}
	s.leave()
}

// handle handles an event, and reports whether the target has the files.
func (s *xdndSource) handle(event xgb.Event) (finished bool) {
	switch e := event.(type) {
	case xproto.ClientMessageEvent:
		data := e.Data.Data32
		if len(data) < 2 || s.target == 0 || xproto.Window(data[0]) != s.target {
			return false // from an earlier target
		}
		switch e.Type {
		case s.atoms.status:
			s.waiting = false
			s.accept(data[1]&1 != 0)
		case s.atoms.finished:
			return true
		}
	case xproto.SelectionRequestEvent:
		s.answer(e)
	}
	return false
}

// answer gives the files to an app that asks for them.
func (s *xdndSource) answer(e xproto.SelectionRequestEvent) {
	property := e.Property
	if property == 0 { // from an old app
		property = e.Target
	}
	switch {
	case e.Selection != s.atoms.selection:
		property = 0
	case e.Target == s.atoms.uriList:
		xproto.ChangeProperty(s.conn, xproto.PropModeReplace, e.Requestor, property, e.Target, 8, uint32(len(s.list)), s.list)
	case e.Target == s.atoms.targets:
		formats := make([]byte, 8)
		xgb.Put32(formats, uint32(s.atoms.targets))
		xgb.Put32(formats[4:], uint32(s.atoms.uriList))
		xproto.ChangeProperty(s.conn, xproto.PropModeReplace, e.Requestor, property, xproto.AtomAtom, 32, 2, formats)
	default:
		property = 0 // refuses
	}
	reply := xproto.SelectionNotifyEvent{Time: e.Time, Requestor: e.Requestor, Selection: e.Selection, Target: e.Target, Property: property}
	xproto.SendEvent(s.conn, false, e.Requestor, 0, string(reply.Bytes()))
}

// send sends a message of the protocol to the target.
func (s *xdndSource) send(kind xproto.Atom, data ...uint32) {
	message := xproto.ClientMessageEvent{
		Format: 32, Window: s.target, Type: kind,
		Data: xproto.ClientMessageDataUnionData32New(append([]uint32{uint32(s.window)}, data...)),
	}
	xproto.SendEvent(s.conn, false, s.target, 0, string(message.Bytes()))
}
