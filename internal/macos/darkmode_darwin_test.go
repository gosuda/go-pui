package macos

func init() {
	scenarios["the app follows dark mode"] = func() error {
		var failed *error
		err := Run(func(a *App) error {
			calls := 0
			a.OnDarkModeChange(func() { calls = -1 }) // replaced by the next one
			a.OnDarkModeChange(func() { calls++ })
			// Setting the appearance of the app changes what the system asks for.
			look := func(name string) func() {
				return func() {
					calls = 0
					a.native.Send(sel("setAppearance:"), class("NSAppearance").Send(sel("appearanceNamed:"), nsString(name)))
				}
			}
			is := func(dark bool) func() bool { return func() bool { return a.DarkMode() == dark && calls > 0 } }
			failed = runSteps(a, []step{
				// It may have been light before, which is no change.
				{"start light", look("NSAppearanceNameAqua"), func() bool { return !a.DarkMode() }},
				{"dark", look("NSAppearanceNameDarkAqua"), is(true)},
				// These are the plain ones unless the user wants more contrast.
				{"high contrast light", look("NSAppearanceNameAccessibilityAqua"), is(false)},
				{"high contrast dark", look("NSAppearanceNameAccessibilityDarkAqua"), is(true)},
				{"light", look("NSAppearanceNameAqua"), is(false)},
			})
			return nil
		})
		if err != nil {
			return err
		}
		return *failed
	}
}
