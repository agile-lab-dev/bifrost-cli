package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/maximhq/bifrost/cli/internal/harness"
)

// viewSummary renders the Ready screen, or the sign-out popup that covers it.
func (m chooserModel) viewSummary(body *strings.Builder, st chooserStyles, w int) (title, footer string) {
	m.writeSummaryRows(body, st)

	if m.confirmingLogout {
		yes := st.label.Render("[ Yes ]")
		no := st.label.Render("[ No ]")
		if m.logoutConfirmIdx == 0 {
			yes = st.accent.Render("[ Yes ]")
		} else {
			no = st.accent.Render("[ No ]")
		}
		logoutIdentity := strings.TrimSpace(m.cfg.AgentIdentity)
		if logoutIdentity == "" {
			logoutIdentity = "Enterprise SSO"
		}
		body.Reset()
		body.WriteString(renderChooserPopup("Sign out", "Sign out of "+logoutIdentity+"?\n\n"+yes+"  "+no, w))
		return st.accent.Render("Bifrost CLI"), st.hint.Render("left/right: choose  enter: confirm  y/n: quick choice  esc: cancel")
	}
	return st.accent.Render("Ready to launch"), m.summaryFooter(st)
}

// writeSummaryRows writes the Ready screen's rows, in summaryActions order.
func (m chooserModel) writeSummaryRows(body *strings.Builder, st chooserStyles) {
	const summaryLabelWidth = len("Enterprise SSO")

	ho := m.currentHarness()
	baseURL := strings.TrimSpace(m.baseInput.Value())
	model := m.currentModel()
	harnessStr := ho.Label
	if ho.Version != "" {
		harnessStr += " (" + ho.Version + ")"
	}

	renderSummaryLine := func(action summaryAction, name, value string) {
		cursor := "  "
		nameStyle := st.label
		valueStyle := lipgloss.NewStyle()
		if action == m.currentSummaryAction() {
			cursor = st.accent.Render("> ")
			nameStyle = lipgloss.NewStyle().Bold(true)
			valueStyle = lipgloss.NewStyle().Bold(true)
		}
		body.WriteString(cursor + nameStyle.Render(fmt.Sprintf("%-*s", summaryLabelWidth, name)) + " " + valueStyle.Render(value) + "\n")
	}
	baseURLValue := baseURL
	if m.summaryEditing && m.currentSummaryAction() == summaryActionBaseURL {
		baseURLValue = m.baseInput.View()
	}
	renderSummaryLine(summaryActionBaseURL, "Base URL", baseURLValue)
	renderSummaryLine(summaryActionHarness, "Harness", harnessStr)
	if ho.SupportsModelOverride {
		modelValue := model
		if summaryActionModel == m.currentSummaryAction() {
			modelValue = st.accent.Render(model)
		}
		renderSummaryLine(summaryActionModel, "Model", modelValue)
	} else {
		renderSummaryLine(summaryActionModel, "Model", st.hint.Render("managed by "+ho.Label))
	}
	if ho.ID == "claude" && strings.Contains(strings.ToLower(model), "gemini") {
		warnStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("208"))
		body.WriteString(st.label.Render("               ") + " " + warnStyle.Render("⚠ Gemini function calling is not compatible with") + "\n")
		body.WriteString(st.label.Render("               ") + " " + warnStyle.Render("  Claude Code and may not work as intended") + "\n")
	}
	if ho.ID == "claude" {
		renderSummaryLine(summaryActionClaudeModels, "Claude models", m.claudeRolesSummary())
	}
	if m.enterpriseSSOVisible() {
		renderSummaryLine(summaryActionEnterpriseSSO, "Enterprise SSO", m.enterpriseSSOSummary())
	}
	renderSummaryLine(summaryActionVirtualKey, "Virtual key", m.virtualKeySummary())
	if ho.SupportsWorktree {
		wtState := "no"
		if wt := strings.TrimSpace(m.worktreeInput.Value()); wt != "" {
			wtState = wt
		}
		renderSummaryLine(summaryActionWorktree, "Worktree", wtState)
	}
	body.WriteString("\n")
	renderSummaryLine(summaryActionLaunch, "Start", ho.Label)
	renderSummaryLine(summaryActionDashboard, "Dashboard", baseURL)
	renderSummaryLine(summaryActionDocs, "Docs", docsURL)
	renderSummaryLine(summaryActionIssues, "Report issue", issuesURL)
	renderSummaryLine(summaryActionRepo, "Star", repoURL)
	renderSummaryLine(summaryActionQuit, "Exit", "Bifrost CLI")
}

// claudeRolesSummary counts the Claude role models that are set.
func (m chooserModel) claudeRolesSummary() string {
	set := 0
	for _, role := range harness.ClaudeRoles() {
		if strings.TrimSpace(m.cfg.ClaudeModels[role]) != "" {
			set++
		}
	}
	if set > 0 {
		return fmt.Sprintf("%d set", set)
	}
	return "none set"
}

// enterpriseSSOSummary describes the Enterprise SSO session.
func (m chooserModel) enterpriseSSOSummary() string {
	if !m.enterpriseSignedIn() {
		return "sign in"
	}
	if identity := strings.TrimSpace(m.cfg.AgentIdentity); identity != "" {
		return "signed in as " + identity
	}
	return "signed in"
}

// virtualKeySummary is the masked virtual key, or its input while it is edited.
func (m chooserModel) virtualKeySummary() string {
	if m.summaryEditing && m.currentSummaryAction() == summaryActionVirtualKey {
		return m.vkInput.View()
	}
	if strings.TrimSpace(m.vkInput.Value()) != "" {
		return maskVirtualKey(strings.TrimSpace(m.vkInput.Value()))
	}
	return "none"
}

// summaryFooter is the Ready screen's hint line.
func (m chooserModel) summaryFooter(st chooserStyles) string {
	if m.summaryEditing {
		return st.hint.Render("editing  enter: save  esc: cancel")
	}
	if m.currentSummaryAction() == summaryActionEnterpriseSSO && m.enterpriseSignedIn() {
		return st.hint.Render("Press Enter to sign out")
	}
	shortcuts := "u/v/h/m/d/r/i/s/q"
	if m.enterpriseSSOVisible() {
		shortcuts = "u/a/v/h/m/d/r/i/s/q"
	}
	if m.currentHarness().ID == "claude" {
		shortcuts = strings.Replace(shortcuts, "/m/", "/m/c/", 1)
	}
	return st.hint.Render("up/down: move  enter: select  shortcuts: " + shortcuts)
}
