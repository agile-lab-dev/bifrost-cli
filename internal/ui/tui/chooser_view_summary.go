package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/maximhq/bifrost/cli/internal/harness"
)

// viewSummary renders the Ready screen.
func (m chooserModel) viewSummary(body *strings.Builder, st chooserStyles) (title, footer string) {
	m.writeSummaryRows(body, st)
	return st.accent.Render("Ready to launch"), m.summaryFooter(st)
}

// writeSummaryRows writes the Ready screen's rows.
func (m chooserModel) writeSummaryRows(body *strings.Builder, st chooserStyles) {
	const labelWidth = len("Enterprise SSO")

	current := m.currentSummaryAction()
	for _, row := range m.visibleRows() {
		cursor, nameStyle, valueStyle := "  ", st.label, lipgloss.NewStyle()
		value, state := row.value(m, st), m.readiness(row)
		if row.action == current {
			cursor = st.accent.Render("> ")
			nameStyle = lipgloss.NewStyle().Bold(true)
			valueStyle = lipgloss.NewStyle().Bold(true)
			if row.accented {
				value = st.accent.Render(value)
			}
		}
		if state != met {
			value = ansi.Strip(value) // a nested style would end the row's style
		}
		switch state {
		case pending: // dimmed only: it is usually over within a few frames
			highlighted := row.action == current
			nameStyle, valueStyle = st.hint.Bold(highlighted), st.hint.Bold(highlighted)
		case unmet:
			cursor, nameStyle, valueStyle = st.errorStyle.Render("✗ "), st.blocked, st.blocked
		}
		if row.gap {
			body.WriteString("\n")
		}
		body.WriteString(cursor + nameStyle.Render(row.label) + strings.Repeat(" ", labelWidth-len(row.label)+1) + valueStyle.Render(value) + "\n")
		if row.note != nil {
			body.WriteString(row.note(m, st))
		}
	}
	for _, notice := range m.notices(st) {
		body.WriteString("\n" + notice + "\n")
	}
	m.writeUnsaved(body, st)
}

// baseURLSummary is the gateway URL, or its input while it is edited.
func (m chooserModel) baseURLSummary(st chooserStyles) string {
	if m.editing == fieldBaseURL {
		return m.baseInput.View()
	}
	if m.gateway.Status == GatewayChecking {
		return m.chosen.BaseURL + "  " + st.hint.Render(m.pendingMark()+" checking")
	}
	return m.chosen.BaseURL
}

// harnessSummary names the agent and its version.
func (m chooserModel) harnessSummary(chooserStyles) string {
	ho := m.currentHarness()
	switch {
	case ho.Version == "" && m.versionsPending:
		return ho.Label + " " + m.pendingMark()
	case ho.Version == "":
		return ho.Label
	}
	return ho.Label + " (" + ho.Version + ")"
}

// modelSummary is the model, or who manages it.
func (m chooserModel) modelSummary(st chooserStyles) string {
	if m.modelManaged() {
		return st.hint.Render("managed by " + m.currentHarness().Label)
	}
	return m.chosen.Model
}

// modelWarning warns about a model the agent does not work well with.
func (m chooserModel) modelWarning(st chooserStyles) string {
	if !m.isClaude() || !strings.Contains(strings.ToLower(m.chosen.Model), "gemini") {
		return ""
	}
	indent := st.label.Render("               ") + " "
	return indent + st.warnStyle.Render("⚠ Gemini function calling is not compatible with") + "\n" +
		indent + st.warnStyle.Render("  Claude Code and may not work as intended") + "\n"
}

// startSummary names the agent, and why it does not start yet.
func (m chooserModel) startSummary(chooserStyles) string {
	label := m.currentHarness().Label
	switch {
	case m.startQueued:
		return label + "  starting when ready"
	case m.gateway.Status == GatewayChecking:
		return label + "  checking the gateway"
	}
	return label
}

func (m chooserModel) dashboardSummary(chooserStyles) string { return m.chosen.BaseURL }

// writeUnsaved names the edits that Quit & Discard would drop.
func (m chooserModel) writeUnsaved(body *strings.Builder, st chooserStyles) {
	edits := m.edits()
	names := edits.Unsaved()
	if len(names) == 0 {
		return
	}
	body.WriteString("\n" + st.hint.Render("Unsaved: "+strings.Join(names, ", ")) + "\n")
	if m.cfg.AgentSignedIn && edits.BaseURL != nil {
		body.WriteString(st.hint.Render("Saving the new gateway URL signs you out of Enterprise SSO.") + "\n")
	}
}

// claudeRolesSummary counts the Claude role models that are set.
func (m chooserModel) claudeRolesSummary(chooserStyles) string {
	set := 0
	for _, role := range harness.ClaudeRoles() {
		if strings.TrimSpace(m.chosen.ClaudeModels[role]) != "" {
			set++
		}
	}
	if set > 0 {
		return fmt.Sprintf("%d set", set)
	}
	return "none set"
}

// enterpriseSSOSummary describes the Enterprise SSO session.
func (m chooserModel) enterpriseSSOSummary(st chooserStyles) string {
	switch {
	case m.enterpriseSSOVisible():
	case m.gateway.Status == GatewayChecking:
		return st.hint.Render(m.pendingMark())
	default:
		return st.hint.Render("not available")
	}
	if !m.enterpriseSignedIn() {
		return "sign in"
	}
	if identity := strings.TrimSpace(m.cfg.AgentIdentity); identity != "" {
		return "signed in as " + identity
	}
	return "signed in"
}

// virtualKeySummary is the masked virtual key, or its input while it is edited.
func (m chooserModel) virtualKeySummary(chooserStyles) string {
	if m.editing == fieldVirtualKey {
		return m.vkInput.View()
	}
	if m.chosen.VirtualKey != "" {
		return maskVirtualKey(m.chosen.VirtualKey)
	}
	return "none"
}

// summaryFooter is the Ready screen's hint line.
func (m chooserModel) summaryFooter(st chooserStyles) string {
	if m.editing != fieldNone {
		return st.hint.Render("editing  enter: save  esc: cancel")
	}
	if m.startQueued {
		return st.hint.Render("any other key: cancel the start")
	}
	if m.currentSummaryAction() == summaryActionEnterpriseSSO && m.enterpriseSignedIn() {
		return st.hint.Render("Press Enter to sign out")
	}
	var shortcuts []string
	for _, key := range readyKeys() {
		if key.hinted != nil && key.hinted(m) {
			shortcuts = append(shortcuts, key.keys[0])
		}
	}
	return st.hint.Render("up/down: move  enter: select  shortcuts: " + strings.Join(shortcuts, "/"))
}
