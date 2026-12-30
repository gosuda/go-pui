package gui

import (
	"slices"

	"github.com/gosuda/go-pui/internal/platform"
)

// PromptLevel is how serious a prompt is. It changes the icon.
type PromptLevel int

const (
	PromptInfo PromptLevel = iota
	PromptWarning
	PromptCritical
)

// PromptButton is an answer to a prompt.
type PromptButton struct {
	Label string
	// Cancel makes Escape press the button.
	Cancel bool
}

// PromptOptions configures Window.Prompt.
type PromptOptions struct {
	Level   PromptLevel
	Message string
	// Detail is smaller text below the message.
	Detail string
	// Buttons are the possible answers. Enter presses the first one, unless the
	// user moves the focus. Without buttons, there is one that says OK.
	Buttons []PromptButton
}

// Prompt asks the user a question and returns at once. Until the answer, the
// content of the window gets no input, and the user cannot close the window.
// Later, done gets the index of the button, or -1 if Close closes the window
// first. Further prompts wait for the earlier ones.
//
// macOS shows its own dialog. On Linux and Windows, the prompt is drawn inside
// the window.
func (w *Window) Prompt(options PromptOptions, done func(button int, cx *App)) {
	p := &prompt{level: options.Level, message: options.Message, detail: options.Detail, done: done}
	p.buttons = slices.Clone(options.Buttons)
	if len(p.buttons) == 0 {
		p.buttons = []PromptButton{{Label: "OK"}}
	}
	// The current event still needs the elements of the last frame.
	w.app.push(func() {
		if w.closed {
			done(-1, w.app)
			return
		}
		if w.nativePrompt != nil && w.nativePrompt(p.native(), func(button int) {
			w.app.update(func() { done(button, w.app) })
		}) {
			return
		}
		for range p.buttons {
			p.focus = append(p.focus, w.app.FocusHandle())
		}
		w.prompts = append(w.prompts, p)
		if len(w.prompts) == 1 {
			w.showPrompt()
		}
	})
}

// prompt is a question that is drawn inside the window.
type prompt struct {
	level           PromptLevel
	message, detail string
	buttons         []PromptButton
	done            func(button int, cx *App)

	focus  []FocusHandle // of the buttons
	before FocusHandle   // had the focus before the prompt
	scroll ScrollHandle  // of the detail
}

func (p *prompt) native() platform.Prompt {
	native := platform.Prompt{Level: platform.PromptLevel(p.level), Message: p.message, Detail: p.detail}
	for _, b := range p.buttons {
		native.Buttons = append(native.Buttons, platform.PromptButton(b))
	}
	return native
}

// showPrompt takes the input from the content. The next frame gives it to the
// first prompt.
func (w *Window) showPrompt() {
	m := &w.mouse
	m.active, m.pressed, m.dragPress, m.scrollbar = nil, nil, nil, nil
	w.StopDrag()
	m.tooltip.cancelWait()
	m.tooltip.hide()
	m.hitboxes = nil
	w.keys.reset()
	w.native.SetInput(nil)
	w.Refresh()
}

// answer closes p, unless that has happened already.
func (w *Window) answer(p *prompt, button int) {
	if len(w.prompts) == 0 || w.prompts[0] != p {
		return
	}
	w.prompts = w.prompts[1:]
	if p.focused(w) {
		w.Focus(p.before)
	}
	w.Refresh()
	if len(w.prompts) > 0 {
		w.app.push(func() {
			if len(w.prompts) > 0 {
				w.showPrompt()
			}
		})
	}
	p.done(button, w.app)
}

// cancelPrompts answers the open prompts of a closed window.
func (w *Window) cancelPrompts() {
	prompts := w.prompts
	w.prompts = nil
	for _, p := range prompts {
		p.done(-1, w.app)
	}
}

func (p *prompt) focused(w *Window) bool {
	return slices.ContainsFunc(p.focus, func(h FocusHandle) bool { return h.IsFocused(w) })
}

// paintPrompt draws the first prompt over the content, which then gets no
// input. It returns the hitboxes of the content, or nil if there is no prompt.
func (w *Window) paintPrompt(c *Canvas) (covered []hitbox) {
	if len(w.prompts) == 0 {
		return nil
	}
	p, k := w.prompts[0], &w.keys
	covered, w.mouse.hitboxes = w.mouse.hitboxes, nil
	k.reset()
	w.native.SetInput(nil)
	if !p.focused(w) { // the prompt is new, or the app moved the focus
		p.before, k.focus = k.focus, p.focus[0]
		k.generation++
	}
	c.paintElement(w, p.element(w))
	return covered
}

// promptColors are the colors of a prompt, apart from those that are the same
// in dark mode.
type promptColors struct{ panel, text, detail, border, button, hover Color }

var (
	lightPrompt = promptColors{RGB(0xffffff), RGB(0x111827), RGB(0x4b5563), RGB(0xd1d5db), RGB(0xffffff), RGB(0xf3f4f6)}
	darkPrompt  = promptColors{RGB(0x1f2937), RGB(0xf9fafb), RGB(0xd1d5db), RGB(0x4b5563), RGB(0x374151), RGB(0x4b5563)}
)

func (p *prompt) element(w *Window) Element {
	colors := lightPrompt
	if w.app.dark {
		colors = darkPrompt
	}
	header := Div().Flex().ItemsCenter().Gap(Px(12))
	if p.level != PromptInfo {
		color := RGB(0xd97706)
		if p.level == PromptCritical {
			color = RGB(0xdc2626)
		}
		header.Child(Div().Flex().FlexNone().ItemsCenter().JustifyCenter().Size(Px(28)).Rounded(14).
			Bg(color).TextColor(RGB(0xffffff)).FontWeight(Bold).Child(Text("!")))
	}
	header.Child(Div().Flex1().MinW(Px(0)).FontWeight(Semibold).Child(Text(p.message)))

	buttons := Div().Flex().FlexNone().FlexWrap().JustifyEnd().Gap(Px(8))
	for i, b := range p.buttons {
		background, hover, color := colors.button, colors.hover, colors.text
		if i == 0 {
			background, hover, color = RGB(0x2563eb), RGB(0x1d4ed8), RGB(0xffffff)
		}
		buttons.Child(Div().Px(Px(16)).Py(Px(6)).Rounded(6).Border(2).BorderColor(colors.border).
			Bg(background).TextColor(color).TextSm().
			Hover(func(d *DivElement) { d.Bg(hover) }).
			TrackFocus(p.focus[i]).TabIndex(0).
			FocusStyle(func(d *DivElement) { d.BorderColor(RGB(0x93c5fd)) }).
			OnClick(func(_ ClickEvent, w *Window, _ *App) { w.answer(p, i) }).
			Child(Text(b.Label)))
	}

	panel := Div().Flex().FlexCol().Gap(Px(16)).W(Px(420)).MaxW(Relative(1)).MaxH(Relative(1)).P(Px(20)).
		Rounded(12).Bg(colors.panel).TextColor(colors.text).
		Child(header)
	if p.detail != "" {
		panel.Child(Div().MinH(Px(0)).OverflowYScroll().TrackScroll(&p.scroll).
			TextSm().TextColor(colors.detail).Child(Text(p.detail)))
	}
	panel.Child(buttons)

	// The ID keeps its elements apart from those of the content.
	return Div().ID("go-pui prompt").SizeFull().Flex().ItemsCenter().JustifyCenter().P(Px(16)).
		Bg(RGBA(0x00000066)).OnKeyDown(p.keyDown).Child(panel)
}

func (p *prompt) keyDown(e KeyDownEvent, w *Window, cx *App) {
	switch {
	case e.Key == "tab" && e.Modifiers == Modifiers{}:
		w.FocusNext()
	case e.Key == "tab" && e.Modifiers == Modifiers{Shift: true}:
		w.FocusPrev()
	case e.Key == "escape" && !e.Held: // a held key can be what opened the prompt
		if i := slices.IndexFunc(p.buttons, func(b PromptButton) bool { return b.Cancel }); i >= 0 {
			w.answer(p, i)
		}
	default:
		return
	}
	cx.StopPropagation()
}
