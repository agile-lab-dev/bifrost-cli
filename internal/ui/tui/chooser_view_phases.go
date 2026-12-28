package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/maximhq/bifrost/cli/internal/harness"
)

// viewPhase writes the content of the current phase into body and returns the
// title above it and the footer below. w is the screen width.
func (m chooserModel) viewPhase(body *strings.Builder, st chooserStyles, w int) (title, footer string) {
	if m.prompt != promptNone {
		return m.viewPrompt(body, st, w)
	}
	switch m.phase {
	case phaseBaseURL:
		return m.viewBaseURL(body, st)
	case phaseVirtualKey:
		return m.viewVirtualKey(body, st)
	case phaseHarness:
		return m.viewHarness(body, st, w)
	case phaseModel:
		return m.viewModelPicker(body, st, w)
	case phaseClaudeModels:
		return m.viewClaudeModels(body, st, w)
	case phaseWorktree:
		return m.viewWorktree(body, st, w)
	case phaseSummary:
		return m.viewSummary(body, st)
	}
	return "", ""
}

// viewPrompt renders the open prompt over the screen.
func (m chooserModel) viewPrompt(body *strings.Builder, st chooserStyles, w int) (title, footer string) {
	p := prompts()[m.prompt]
	buttons := make([]string, len(p.answers))
	for i, answer := range p.answers {
		style := st.label
		if i == m.promptIdx {
			style = st.accent
		}
		buttons[i] = style.Render("[ " + answer.label + " ]")
	}
	body.WriteString(renderChooserPopup(p.title, p.text(m)+"\n\n"+strings.Join(buttons, "  "), w))
	return st.accent.Render("Bifrost CLI"), st.hint.Render(p.hint)
}

// popUp replaces the content of body with a popup around it.
func popUp(body *strings.Builder, title string, width int) {
	content := body.String()
	body.Reset()
	body.WriteString(renderChooserPopup(title, content, width))
}

// viewBaseURL renders the base URL entry.
func (m chooserModel) viewBaseURL(body *strings.Builder, st chooserStyles) (title, footer string) {
	title = st.accent.Render("Base URL (Bifrost Base URL)")
	body.WriteString(m.baseInput.View())
	return title, st.hint.Render("enter: continue  ctrl+c: quit")
}

// viewVirtualKey renders the virtual key entry.
func (m chooserModel) viewVirtualKey(body *strings.Builder, st chooserStyles) (title, footer string) {
	title = st.accent.Render("Virtual Key") + st.label.Render(" (optional)")
	if m.enterpriseSSOVisible() {
		title = st.accent.Render("Virtual Key") + st.label.Render(" (optional; Enterprise SSO is used when signed in)")
	}
	body.WriteString(m.vkInput.View())
	ssoAction := ""
	if m.enterpriseSSOVisible() {
		ssoAction = "  f2: sign in with Enterprise SSO"
		if m.enterpriseSignedIn() {
			ssoAction = "  f2: sign out of Enterprise SSO"
		}
	}
	return title, st.hint.Render("enter: continue" + ssoAction + "  esc: back  f1: open dashboard")
}

// viewHarness renders the harness list; from the Ready screen it is a popup.
func (m chooserModel) viewHarness(body *strings.Builder, st chooserStyles, w int) (title, footer string) {
	body.WriteString("\n")
	for i, ho := range m.cfg.Harnesses {
		cursor := "  "
		style := st.label
		if i == m.harnessIdx {
			cursor = st.accent.Render("> ")
			style = lipgloss.NewStyle().Bold(true)
		}
		status := st.brand.Render("installed")
		if !ho.Installed {
			status = st.hint.Render("not installed")
		}
		ver := ""
		if ho.Version != "" {
			ver = st.hint.Render(" " + ho.Version)
		}
		fmt.Fprintf(body, "%s%s%s  %s\n", cursor, style.Render(ho.Label), ver, status)
	}
	if m.returnToSummary {
		popUp(body, "Choose Harness", w)
		return st.accent.Render("Bifrost CLI"), st.hint.Render("up/down: move  enter: select  esc: cancel")
	}
	return st.accent.Render("Choose Harness"), st.hint.Render("up/down: move  enter: select  esc: back")
}

// viewModelPicker renders the model search; from the Ready screen it is a popup.
func (m chooserModel) viewModelPicker(body *strings.Builder, st chooserStyles, w int) (title, footer string) {
	name := "Model"
	if m.pickerRole != "" {
		name = "Model: " + m.pickerRole
	}
	if m.loading {
		body.WriteString(st.hint.Render("loading models from /v1/models..."))
		if m.popupOverSummary() {
			popUp(body, name, w)
			return st.accent.Render("Bifrost CLI"), st.hint.Render("esc: cancel")
		}
		return st.accent.Render(name), st.hint.Render("esc: back")
	}
	body.WriteString(m.renderModelPicker(st.accent, st.label, st.hint))
	if m.popupOverSummary() {
		popUp(body, name, w)
		return st.accent.Render("Bifrost CLI"), st.hint.Render("type: filter  up/down: move  enter: select  esc: cancel")
	}
	return st.accent.Render(name), st.hint.Render("type: filter  up/down: move  enter: select  esc: back")
}

// viewClaudeModels renders the Claude role models popup.
func (m chooserModel) viewClaudeModels(body *strings.Builder, st chooserStyles, w int) (title, footer string) {
	for i, role := range harness.ClaudeRoleValues(m.chosen.model, m.chosen.claudeModels) {
		cursor := "  "
		style := st.label
		if i == m.roleIdx {
			cursor = st.accent.Render("> ")
			style = lipgloss.NewStyle().Bold(true)
		}
		value := role.Model
		switch {
		case value == "":
			value = st.hint.Render("(not set)")
		case role.Inherited:
			value = st.hint.Render(value + " (main model)")
		}
		fmt.Fprintf(body, "%s%s %s\n", cursor, style.Render(fmt.Sprintf("%-10s", role.Name)), value)
	}
	body.WriteString("\n" + st.hint.Render("If you ran 'bifrost configure claude', rerun it after changing roles."))
	if m.roleErr != "" {
		body.WriteString("\n\n" + st.errorStyle.Render(m.roleErr))
	}
	popUp(body, "Claude models", w)
	return st.accent.Render("Bifrost CLI"), st.hint.Render("up/down: move  enter: pick model  x: clear  esc: back")
}

// viewWorktree renders the worktree name entry.
func (m chooserModel) viewWorktree(body *strings.Builder, st chooserStyles, w int) (title, footer string) {
	title = st.accent.Render("Worktree") + st.label.Render(" (optional)")
	body.WriteString(m.worktreeInput.View())
	footer = st.hint.Render("enter: update  esc: cancel")
	if m.returnToSummary {
		popUp(body, "Worktree", w)
		title = st.accent.Render("Bifrost CLI")
	}
	return title, footer
}
