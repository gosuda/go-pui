package desktop

import (
	"context"
	"log/slog"

	"github.com/godbus/dbus/v5"
)

const (
	portalSettings  = "org.freedesktop.portal.Settings"
	portalPath      = dbus.ObjectPath("/org/freedesktop/portal/desktop")
	appearanceSpace = "org.freedesktop.appearance"
	gnomeSpace      = "org.gnome.desktop.interface"
)

// ReduceMotion reports whether the user has asked the system for less motion.
// It is false until the desktop portal has answered, and without a portal.
func (a *App) ReduceMotion() bool { return a.reduceMotion }

// motionSettings are the settings of the portal that ask for less motion.
type motionSettings struct {
	reduced bool
	still   bool // set by desktops whose portal does not know the first one
}

func (m *motionSettings) set(namespace, key string, value any) {
	switch {
	case namespace == appearanceSpace && key == "reduced-motion":
		m.reduced = value == uint32(1)
	case namespace == gnomeSpace && key == "enable-animations":
		m.still = value == false
	}
}

// watchMotion follows the settings in the background. The function it returns
// ends the connection.
func (a *App) watchMotion() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		if err := a.readMotion(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("go-pui: follow the setting for less motion", "error", err)
		}
	}()
	return cancel
}

func (a *App) readMotion(ctx context.Context) error {
	session, err := dbus.SessionBusPrivateNoAutoStartup(dbus.WithContext(ctx))
	if err != nil {
		return nil // there is no session bus
	}
	defer session.Close()
	if err := session.Auth(nil); err != nil {
		return err
	}
	if err := session.Hello(); err != nil {
		return err
	}
	// Listen first, so that no change is lost.
	changes := make(chan *dbus.Signal, 8)
	session.Signal(changes)
	err = session.AddMatchSignalContext(ctx, dbus.WithMatchObjectPath(portalPath),
		dbus.WithMatchInterface(portalSettings), dbus.WithMatchMember("SettingChanged"))
	if err != nil {
		return err
	}
	var all map[string]map[string]dbus.Variant
	portal := session.Object("org.freedesktop.portal.Desktop", portalPath)
	err = portal.CallWithContext(ctx, portalSettings+".ReadAll", 0, []string{appearanceSpace, gnomeSpace}).Store(&all)
	if err != nil {
		return nil // there is no portal
	}
	var settings motionSettings
	for namespace, values := range all {
		for key, value := range values {
			settings.set(namespace, key, value.Value())
		}
	}
	a.setReduceMotion(settings.reduced || settings.still)
	for change := range changes {
		var namespace, key string
		var value dbus.Variant
		if dbus.Store(change.Body, &namespace, &key, &value) != nil {
			continue // another signal, or one of another form
		}
		settings.set(namespace, key, value.Value())
		a.setReduceMotion(settings.reduced || settings.still)
	}
	return nil
}

func (a *App) setReduceMotion(reduce bool) {
	a.Dispatch(func() {
		if a.reduceMotion == reduce {
			return
		}
		a.reduceMotion = reduce
		for _, w := range a.windows {
			w.Refresh() // starts or stops the animations
		}
	})
}
