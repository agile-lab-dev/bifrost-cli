package tui

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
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

// promptKind names a question with buttons.
type promptKind int

const (
	promptNone promptKind = iota
	promptSignOut
	promptInstall // a dialog of its own, before the installation
	promptUpdate  // a dialog of its own, before the chooser
	promptRemoveWorktree
)

// answer is one button of a prompt.
type answer struct {
	label   string
	keys    []string
	accepts bool // false only closes the prompt
	exit    Exit // where accepting leads from the chooser
}

// prompt is a question with its answers.
type prompt struct {
	title   string
	text    func(chooserModel) string // nil when the caller has the question
	hint    string
	start   int // the answer highlighted first
	answers []answer
	// then, when set, is what accepting does instead of leaving the chooser.
	then func(chooserModel) (chooserModel, tea.Cmd)
}

// yesNo are the answers of a prompt; exit is where yes leads from the chooser.
func yesNo(exit Exit) []answer {
	return []answer{
		{label: "Yes", keys: []string{"y", "Y"}, accepts: true, exit: exit},
		{label: "No", keys: []string{"n", "N", "q", "esc"}},
	}
}

// prompts holds the questions the CLI asks with buttons.
func prompts() map[promptKind]prompt {
	return map[promptKind]prompt{
		promptSignOut: {
			title: "Sign out", text: chooserModel.signOutText, start: 1,
			hint:    "left/right: choose  enter: confirm  y/n: quick choice  esc: cancel",
			answers: yesNo(ExitLogout),
		},
		promptRemoveWorktree: {
			title: "Delete worktree", text: chooserModel.removeWorktreeText, start: 1,
			hint:    "left/right: choose  enter: confirm  y/n: quick choice  esc: cancel",
			answers: yesNo(ExitDiscard), then: chooserModel.removeWorktree,
		},
		promptInstall: {
			title: "Install coding agent",
			hint:  "enter: confirm  y/n: quick choice  q: cancel", answers: yesNo(ExitDiscard),
		},
		promptUpdate: {
			title: "Update available", start: 1, // No, so users can continue into Home
			hint: "enter: confirm  y/n: quick choice  q: cancel", answers: yesNo(ExitDiscard),
		},
	}
}

// press handles a key with the answer at index highlighted. It returns the
// answer to highlight, and the one the key picked or -1.
func (p prompt) press(index int, key string) (highlighted, picked int) {
	switch key {
	case "left", "h":
		return wrap(index, -1, len(p.answers)), -1
	case "right", "l", "tab":
		return wrap(index, 1, len(p.answers)), -1
	case "enter":
		return index, index
	}
	return index, slices.IndexFunc(p.answers, func(a answer) bool { return slices.Contains(a.keys, key) })
}

// buttons renders the answers, with the one at index highlighted.
func (p prompt) buttons(index int, highlighted, normal lipgloss.Style) string {
	buttons := make([]string, len(p.answers))
	for i, answer := range p.answers {
		style := normal
		if i == index {
			style = highlighted
		}
		buttons[i] = style.Render("[ " + answer.label + " ]")
	}
	return strings.Join(buttons, "  ")
}

// ask opens a prompt over the current screen.
func (m chooserModel) ask(kind promptKind) chooserModel {
	m.prompt, m.promptIdx = kind, prompts()[kind].start
	return m
}

// updatePrompt handles a key while a prompt is open.
func (m chooserModel) updatePrompt(key string) (chooserModel, tea.Cmd) {
	p := prompts()[m.prompt]
	highlighted, picked := p.press(m.promptIdx, key)
	if picked < 0 {
		m.promptIdx = highlighted
		return m, nil
	}
	m.prompt, m.promptIdx = promptNone, 0
	if !p.answers[picked].accepts {
		return m, nil
	}
	if p.then != nil {
		return p.then(m)
	}
	return m.leave(p.answers[picked].exit)
}

// wrap moves index by delta through n items, wrapping at both ends.
func wrap(index, delta, n int) int { return (index + delta + n) % n }

// signOutText asks to end the Enterprise SSO session.
func (m chooserModel) signOutText() string {
	identity := strings.TrimSpace(m.cfg.AgentIdentity)
	if identity == "" {
		identity = "Enterprise SSO"
	}
	return "Sign out of " + identity + "?"
}
