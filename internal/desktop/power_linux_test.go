package desktop

import (
	"errors"
	"fmt"
	"os"

	"github.com/godbus/dbus/v5"
)

type inhibitRequest struct {
	sender, window, reason string
	flags                  uint32
}

// fakeInhibit answers like a portal that lets apps keep the computer awake.
type fakeInhibit struct{ asked chan inhibitRequest }

func (p fakeInhibit) Inhibit(sender dbus.Sender, window string, flags uint32, options map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
	reason, _ := options["reason"].Value().(string)
	p.asked <- inhibitRequest{string(sender), window, reason, flags}
	return portalPath + "/request/test", nil
}

func init() {
	scenarios["the portal keeps the computer awake"] = func() error {
		dir := os.Getenv("GOPUI_TEST_DIR")
		if dir == "" {
			return restartWithBus()
		}
		defer os.RemoveAll(dir)
		bus, err := dbus.ConnectSessionBus()
		if err != nil {
			return err
		}
		defer bus.Close()
		portal := fakeInhibit{make(chan inhibitRequest, 8)}
		if err := bus.Export(portal, portalPath, portalInhibit); err != nil {
			return err
		}
		if _, err := bus.RequestName("org.freedesktop.portal.Desktop", dbus.NameFlagDoNotQueue); err != nil {
			return err
		}
		var result error
		err = Run(func(a *App) error {
			go func() {
				result = checkInhibit(a, bus, portal)
				a.Dispatch(a.Quit)
			}()
			return nil
		})
		return errors.Join(err, result)
	}
}

func checkInhibit(a *App, bus *dbus.Conn, portal fakeInhibit) error {
	connected := func(name string) (has bool) {
		_ = bus.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, name).Store(&has)
		return has
	}
	var senders []string
	var releases []func()
	for _, reason := range []string{"one", "two"} {
		releases = append(releases, a.PreventSleep(reason))
		var got inhibitRequest
		if err := waitFor("request "+reason, func() bool {
			select {
			case got = <-portal.asked:
				return true
			default:
				return false
			}
		}); err != nil {
			return err
		}
		if want := (inhibitRequest{got.sender, "", reason, 4}); got != want {
			return fmt.Errorf("asked for %+v, want %+v", got, want)
		}
		senders = append(senders, got.sender)
	}
	for i, release := range releases {
		if !connected(senders[i]) {
			return fmt.Errorf("request %d ended early", i)
		}
		release()
		if err := waitFor(fmt.Sprintf("end of request %d", i), func() bool { return !connected(senders[i]) }); err != nil {
			return err
		}
	}
	return nil
}
