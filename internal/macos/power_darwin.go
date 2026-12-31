package macos

// activityUserInitiated also keeps macOS from slowing down the app.
const activityUserInitiated = 0x00ffffff | 1<<20

// PreventSleep keeps the computer awake until the function it returns is called
// on the main thread, once.
func (a *App) PreventSleep(reason string) (release func()) {
	process := class("NSProcessInfo").Send(sel("processInfo"))
	if reason == "" {
		reason = "The app is working" // AppKit does not take an empty one
	}
	activity := process.Send(sel("beginActivityWithOptions:reason:"), uint64(activityUserInitiated), nsString(reason))
	activity.Send(sel("retain"))
	return func() {
		process.Send(sel("endActivity:"), activity)
		activity.Send(sel("release"))
	}
}
