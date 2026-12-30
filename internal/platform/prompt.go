package platform

// Prompt describes a question with buttons.
type Prompt struct {
	Level   PromptLevel
	Message string
	Detail  string // smaller text below the message, or empty
	Buttons []PromptButton
}

// PromptLevel is how serious a prompt is.
type PromptLevel int

const (
	PromptInfo PromptLevel = iota
	PromptWarning
	PromptCritical
)

// PromptButton is an answer to a prompt.
type PromptButton struct {
	Label  string
	Cancel bool // Escape presses it
}
