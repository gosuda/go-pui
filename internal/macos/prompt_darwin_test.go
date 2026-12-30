package macos

import (
	"errors"
	"fmt"

	"github.com/ebitengine/purego/objc"

	"github.com/gosuda/go-pui/internal/platform"
)

// findButton returns the button with the title in view, or 0.
func findButton(view objc.ID, title string) objc.ID {
	if objc.Send[bool](view, sel("isKindOfClass:"), class("NSButton")) && goString(view.Send(sel("title"))) == title {
		return view
	}
	views := view.Send(sel("subviews"))
	for i := range objc.Send[uint](views, sel("count")) {
		if b := findButton(views.Send(sel("objectAtIndex:"), i), title); b != 0 {
			return b
		}
	}
	return 0
}

func init() {
	scenarios["prompts ask questions"] = func() error {
		var failed *error
		var answers []int
		err := Run(func(a *App) error {
			w, err := openWindow(a, "prompts", 600, 400)
			if err != nil {
				return err
			}
			prompt := platform.Prompt{Message: "저장할까요?", Detail: "detail", Buttons: []platform.PromptButton{
				{Label: "Save"}, {Label: "Discard"}, {Label: "Back", Cancel: true},
			}}
			for level, style := range map[platform.PromptLevel]int{
				platform.PromptInfo:     alertStyleInformational,
				platform.PromptWarning:  alertStyleWarning,
				platform.PromptCritical: alertStyleCritical,
			} {
				prompt.Level = level
				alert := newAlert(prompt)
				if got := objc.Send[int](alert, sel("alertStyle")); got != style {
					return fmt.Errorf("level %d has style %d, want %d", level, got, style)
				}
				message, detail := goString(alert.Send(sel("messageText"))), goString(alert.Send(sel("informativeText")))
				if message != prompt.Message || detail != prompt.Detail {
					return fmt.Errorf("the alert says %q and %q", message, detail)
				}
				alert.Send(sel("release"))
			}

			sheet := func() objc.ID { return w.native.Send(sel("attachedSheet")) }
			button := func(title string) objc.ID { return findButton(sheet().Send(sel("contentView")), title) }
			key := func(title string) string { return goString(button(title).Send(sel("keyEquivalent"))) }
			ask := func() {
				answers = nil
				w.Prompt(prompt, func(button int) { answers = append(answers, button) })
			}
			shown := func() bool {
				return sheet() != 0 && sheet().Send(sel("defaultButtonCell")) == button("Save").Send(sel("cell")) && key("Discard") == "" && key("Back") == "\x1b" &&
					sheet().Send(sel("initialFirstResponder")) == button("Discard")
			}
			click := func(title string) func() {
				return func() { button(title).Send(sel("performClick:"), objc.ID(0)) }
			}
			answered := func(want int) func() bool {
				return func() bool { return len(answers) == 1 && answers[0] == want && (w.native == 0 || sheet() == 0) }
			}
			failed = runSteps(a, []step{
				{"ask", ask, shown},
				{"first button", click("Save"), answered(0)},
				{"ask again", ask, shown},
				{"second button", click("Discard"), answered(1)},
				{"ask a third time", ask, shown},
				{"cancel", click("Back"), answered(2)},
				{"ask before closing", ask, shown},
				{"close", w.Close, answered(-1)},
				{"after closing", ask, answered(-1)},
			})
			return nil
		})
		if err != nil {
			return err
		}
		if *failed != nil {
			return errors.Join(*failed, fmt.Errorf("answers: %v", answers))
		}
		return nil
	}
}
