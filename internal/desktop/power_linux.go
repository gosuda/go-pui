package desktop

import (
	"context"
	"log/slog"

	"github.com/godbus/dbus/v5"
)

const portalInhibit = "org.freedesktop.portal.Inhibit"

// PreventSleep keeps the computer awake until the function it returns is called.
func (a *App) PreventSleep(reason string) (release func()) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() { // the portal may have to start first
		if err := inhibitSleep(ctx, reason); err != nil && ctx.Err() == nil {
			slog.Warn("go-pui: keep the computer awake", "error", err)
		}
	}()
	return cancel
}

// inhibitSleep returns when ctx ends. The portal drops the request when the
// connection closes.
func inhibitSleep(ctx context.Context, reason string) error {
	session, err := sessionBus(ctx)
	if err != nil {
		return err
	}
	defer session.Close()
	const suspend = uint32(4)
	options := map[string]dbus.Variant{"reason": dbus.MakeVariant(reason)}
	err = session.Object("org.freedesktop.portal.Desktop", portalPath).
		CallWithContext(ctx, portalInhibit+".Inhibit", 0, "", suspend, options).Err
	if err != nil {
		return err
	}
	<-ctx.Done()
	return nil
}
