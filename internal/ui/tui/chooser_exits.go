package tui

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// Exit is a way out of the chooser. The zero value saves nothing, so a chooser
// that ends unexpectedly loses edits instead of storing half of them.
type Exit int

const (
	// ExitDiscard quits without the edits.
	ExitDiscard Exit = iota
	// ExitSave quits with the edits.
	ExitSave
	// ExitLaunch starts the selected harness.
	ExitLaunch
	// ExitInstall installs the selected harness, which is missing.
	ExitInstall
	// ExitLogin signs in with Enterprise SSO.
	ExitLogin
	// ExitLogout signs out of Enterprise SSO.
	ExitLogout
	// ExitUpdate installs the available Bifrost update.
	ExitUpdate
)

// exitRule says what an exit does with the edits. The docs list the rules.
type exitRule struct {
	exit  Exit
	how   string
	saves bool
}

// exitRules lists every exit.
func exitRules() []exitRule {
	return []exitRule{
		{ExitLaunch, "Start a coding agent", true},
		{ExitInstall, "Choose a coding agent that is not installed", true},
		{ExitLogin, "Sign in with Enterprise SSO", true},
		{ExitLogout, "Sign out of Enterprise SSO", true},
		{ExitUpdate, "Install an available update", true},
		{ExitSave, "Quit & Save", true},
		{ExitDiscard, "Quit & Discard, or `Ctrl+C` at any time", false},
	}
}

// saves reports whether the edits leave the chooser with e.
func (e Exit) saves() bool {
	return slices.ContainsFunc(exitRules(), func(rule exitRule) bool { return rule.exit == e && rule.saves })
}

// leave ends the chooser.
func (m chooserModel) leave(exit Exit) (chooserModel, tea.Cmd) {
	m.exit = exit
	return m, tea.Quit
}

// promptKind names a question that covers the screen.
type promptKind int

const (
	promptNone promptKind = iota
	promptSignOut
)

// answer is one button of a prompt.
type answer struct {
	label string
	keys  []string
	stay  bool // closes the prompt only
	exit  Exit // where the answer leads, unless it stays
}

// prompt is a question with its answers.
type prompt struct {
	title   string
	text    func(chooserModel) string
	hint    string
	start   int // the answer highlighted first
	answers []answer
}

// prompts holds the questions the chooser asks.
func prompts() map[promptKind]prompt {
	return map[promptKind]prompt{
		promptSignOut: {
			title: "Sign out", text: chooserModel.signOutText, start: 1,
			hint: "left/right: choose  enter: confirm  y/n: quick choice  esc: cancel",
			answers: []answer{
				{label: "Yes", keys: []string{"y", "Y"}, exit: ExitLogout},
				{label: "No", keys: []string{"n", "N", "q", "esc"}, stay: true},
			},
		},
	}
}

// ask opens a prompt over the current screen.
func (m chooserModel) ask(kind promptKind) chooserModel {
	m.prompt, m.promptIdx = kind, prompts()[kind].start
	return m
}

// updatePrompt handles a key while a prompt is open.
func (m chooserModel) updatePrompt(key string) (chooserModel, tea.Cmd) {
	answers := prompts()[m.prompt].answers
	picked := -1
	switch key {
	case "left", "h":
		m.promptIdx = (m.promptIdx + len(answers) - 1) % len(answers)
	case "right", "l", "tab":
		m.promptIdx = (m.promptIdx + 1) % len(answers)
	case "enter":
		picked = m.promptIdx
	default:
		picked = slices.IndexFunc(answers, func(a answer) bool { return slices.Contains(a.keys, key) })
	}
	if picked < 0 {
		return m, nil
	}
	m.prompt, m.promptIdx = promptNone, 0
	if answers[picked].stay {
		return m, nil
	}
	return m.leave(answers[picked].exit)
}

// signOutText asks to end the Enterprise SSO session.
func (m chooserModel) signOutText() string {
	identity := strings.TrimSpace(m.cfg.AgentIdentity)
	if identity == "" {
		identity = "Enterprise SSO"
	}
	return "Sign out of " + identity + "?"
}
