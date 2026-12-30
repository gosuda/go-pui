package desktop

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/gosuda/go-pui/internal/scene"
)

// fakePortal answers like a desktop whose user wants less motion.
type fakePortal struct{ asked chan []string }

func (p fakePortal) ReadAll(namespaces []string) (map[string]map[string]dbus.Variant, *dbus.Error) {
	p.asked <- namespaces
	return map[string]map[string]dbus.Variant{
		appearanceSpace: {"reduced-motion": dbus.MakeVariant(uint32(1)), "contrast": dbus.MakeVariant(uint32(0))},
		gnomeSpace:      {"enable-animations": dbus.MakeVariant(true)},
	}, nil
}

func init() {
	scenarios["the portal asks for less motion"] = func() error {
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
		portal := fakePortal{make(chan []string, 8)}
		if err := bus.Export(portal, portalPath, portalSettings); err != nil {
			return err
		}
		if _, err := bus.RequestName("org.freedesktop.portal.Desktop", dbus.NameFlagDoNotQueue); err != nil {
			return err
		}
		var result error
		err = Run(func(a *App) error {
			w, err := openWindow(a, "motion", 200, 100)
			if err != nil {
				return err
			}
			if a.ReduceMotion() {
				return errors.New("less motion before the portal was asked")
			}
			draws := 0
			w.OnDraw(func(*scene.Scene, float64, float64, float64) { draws++ })
			go func() {
				result = checkMotion(a, bus, portal, &draws)
				a.Dispatch(a.Quit)
			}()
			return nil
		})
		return errors.Join(err, result)
	}
}

func checkMotion(a *App, bus *dbus.Conn, portal fakePortal, draws *int) error {
	main := func(fn func()) {
		done := make(chan struct{})
		a.Dispatch(func() { fn(); close(done) })
		<-done
	}
	expect := func(want bool) error {
		return waitFor(fmt.Sprintf("change to %v", want), func() (ok bool) {
			main(func() { ok = a.ReduceMotion() == want })
			return ok
		})
	}
	if err := expect(true); err != nil {
		return err
	}
	if got := <-portal.asked; !slices.Equal(got, []string{appearanceSpace, gnomeSpace}) {
		return fmt.Errorf("asked for %q", got)
	}
	// A signal of another form must not end the watch.
	if err := bus.Emit(portalPath, portalSettings+".SettingChanged", "unknown"); err != nil {
		return err
	}
	for _, change := range []struct {
		namespace, key string
		value          any
		want, redraw   bool
	}{
		{appearanceSpace, "contrast", uint32(1), true, false},
		{gnomeSpace, "enable-animations", false, true, false},
		{appearanceSpace, "reduced-motion", uint32(0), true, false},
		{gnomeSpace, "enable-animations", true, false, true},
		{appearanceSpace, "reduced-motion", uint32(1), true, true},
	} {
		time.Sleep(200 * time.Millisecond) // for earlier frames
		before, after := 0, 0
		main(func() { before = *draws })
		if err := bus.Emit(portalPath, portalSettings+".SettingChanged", change.namespace, change.key, dbus.MakeVariant(change.value)); err != nil {
			return err
		}
		if err := expect(change.want); err != nil {
			return fmt.Errorf("%s = %v: %w", change.key, change.value, err)
		}
		time.Sleep(200 * time.Millisecond)
		got := false
		main(func() { after, got = *draws, a.ReduceMotion() })
		if got != change.want || (after > before) != change.redraw {
			return fmt.Errorf("%s = %v: less motion %v, %d new frames", change.key, change.value, got, after-before)
		}
	}
	if len(portal.asked) != 0 {
		return errors.New("the portal was asked again")
	}
	return nil
}

func TestMotionSettings(t *testing.T) {
	for _, tt := range []struct {
		namespace, key string
		value          any
		want           motionSettings
	}{
		{appearanceSpace, "reduced-motion", uint32(1), motionSettings{reduced: true}},
		{appearanceSpace, "reduced-motion", uint32(0), motionSettings{}},
		{appearanceSpace, "reduced-motion", uint32(2), motionSettings{}},
		{appearanceSpace, "reduced-motion", "1", motionSettings{}},
		{appearanceSpace, "enable-animations", false, motionSettings{}},
		{gnomeSpace, "enable-animations", false, motionSettings{still: true}},
		{gnomeSpace, "enable-animations", true, motionSettings{}},
		{gnomeSpace, "reduced-motion", uint32(1), motionSettings{}},
	} {
		var got motionSettings
		if got.set(tt.namespace, tt.key, tt.value); got != tt.want {
			t.Errorf("%s %s = %v gives %+v, want %+v", tt.namespace, tt.key, tt.value, got, tt.want)
		}
	}
}
