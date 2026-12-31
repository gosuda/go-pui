package desktop

import (
	"context"

	"github.com/godbus/dbus/v5"
)

// sessionBus opens a connection to the session bus. It closes when ctx ends.
func sessionBus(ctx context.Context) (*dbus.Conn, error) {
	session, err := dbus.SessionBusPrivateNoAutoStartup(dbus.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	if err := session.Auth(nil); err != nil {
		session.Close()
		return nil, err
	}
	if err := session.Hello(); err != nil {
		session.Close()
		return nil, err
	}
	return session, nil
}
