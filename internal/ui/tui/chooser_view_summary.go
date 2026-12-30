package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/maximhq/bifrost/cli/internal/harness"
)

// gutter is the space left of the panel, where the highlight is marked.
const gutter = 2

// panelWidth is the width of the logo and the Ready screen, without the gutter.
func (m chooserModel) panelWidth() int { return max(1, min(60, m.screenWidth()-gutter)) }

// panelLeft is the space left of the gutter, which centers the panel.
func (m chooserModel) panelLeft() int { return max(0, (m.screenWidth()-m.panelWidth()-gutter)/2) }

// valueColumn is where the values start, counted from the gutter: after the
// key, two spaces and the longest label.
const valueColumn = gutter + 3 + labelWidth

// labelWidth is the width of the longest label and the space after it.
const labelWidth = len("Enterprise SSO") + 2

// viewSummary renders the Ready screen.
func (m chooserModel) viewSummary(body *strings.Builder, st chooserStyles) (title, footer string) {
	m.writeSummaryRows(body, st)
	return st.accent.Render("Ready to launch"), m.summaryFooter(st)
}

// panelText wraps text to the panel and places it there.
func (m chooserModel) panelText(style lipgloss.Style, text string) string {
	return indent(renderWrapped(style, text, m.panelWidth()), gutter)
}

// writeSummaryRows writes the Ready screen's rows, section by section.
func (m chooserModel) writeSummaryRows(body *strings.Builder, st chooserStyles) {
	current, section := m.currentSummaryAction(), sectionStart
	var links []string
	for _, row := range m.visibleRows() {
		highlighted := row.action == current
		if row.section != section {
			if section == sectionLinks {
				body.WriteString(wrapItems(links, " ", m.panelWidth()+gutter) + "\n")
			}
			section = row.section
			body.WriteString(m.sectionHeading(section, st))
		}
		switch section {
		case sectionStart:
			body.WriteString(m.startRow(row, highlighted, st) + "\n")
		case sectionLinks:
			links = append(links, m.shortRow(row, highlighted, st))
		case sectionExits:
			body.WriteString(m.shortRow(row, highlighted, st) + "\n")
		default:
			body.WriteString(m.valueRow(row, highlighted, st) + "\n")
			if row.note != nil {
				body.WriteString(row.note(m, st))
			}
		}
	}
	for _, notice := range m.notices(st) {
		body.WriteString("\n" + notice + "\n")
	}
	if !m.stores() {
		body.WriteString("\n" + m.panelText(st.hint, noContextNote) + "\n")
		return
	}
	m.writeUnsaved(body, st)
}

// noContextNote says why nothing is saved, and what to do about it.
const noContextNote = "No context: nothing is saved. Add one with 'bifrost context add'."

// sectionHeading is the line that opens section, with a blank one above it. The
// gateway's names the file its settings come from.
func (m chooserModel) sectionHeading(section summarySection, st chooserStyles) string {
	name, source := "", ""
	switch section {
	case sectionAgent:
		name = "AGENT "
	case sectionGateway:
		name = "GATEWAY "
		if m.cfg.ConfigSrc != "" && m.cfg.ConfigSrc != "none" {
			source = " " + m.cfg.ConfigSrc
		}
	case sectionLinks:
		name = "MORE "
	default:
		return ""
	}
	const minRule = 3
	room := max(0, m.panelWidth()-lipgloss.Width(name)-minRule)
	if over := lipgloss.Width(source) - room; over > 0 {
		source = ansi.TruncateLeft(source, over+2, " …") // the file name is at the end
	}
	rule := strings.Repeat("─", max(0, m.panelWidth()-lipgloss.Width(name)-lipgloss.Width(source)))
	return "\n" + indent(st.label.Render(name+rule+source), gutter) + "\n"
}

// rowStyles returns the gutter of row and the styles of its key and text.
func (m chooserModel) rowStyles(row summaryRow, highlighted bool, st chooserStyles) (mark string, key, text lipgloss.Style) {
	mark, key, text = "  ", st.brand, lipgloss.NewStyle()
	if row.inert != nil && row.inert(m) {
		key = st.hint
	}
	switch m.readiness(row) {
	case pending: // dimmed only: it is usually over within a few frames
		key, text = st.hint, st.hint
	case unmet:
		return st.errorStyle.Render("✗ "), st.blocked, st.blocked
	}
	if highlighted {
		mark, key, text = cursorMark(), key.Bold(true), text.Bold(true)
	}
	return mark, key, text
}

// shortRow is a row with its key and label only.
func (m chooserModel) shortRow(row summaryRow, highlighted bool, st chooserStyles) string {
	mark, key, text := m.rowStyles(row, highlighted, st)
	return mark + key.Render(row.key) + " " + text.Render(row.label)
}

// valueRow is a row with its key, label and value.
func (m chooserModel) valueRow(row summaryRow, highlighted bool, st chooserStyles) string {
	mark, key, text := m.rowStyles(row, highlighted, st)
	label, value := text, row.value(m, st)
	switch {
	case m.disabled(row):
		value = ansi.Strip(value) // a nested style would end the row's style
	case !highlighted:
		label = st.label
	}
	return mark + key.Render(row.key) + "  " + label.Render(row.label) +
		strings.Repeat(" ", labelWidth-len(row.label)) + text.Render(value)
}

// startRow is the Start button, with why it does not start yet.
func (m chooserModel) startRow(row summaryRow, highlighted bool, st chooserStyles) string {
	mark, _, _ := m.rowStyles(row, highlighted, st)
	button, hint := st.button, ""
	switch m.readiness(row) {
	case pending:
		button, hint = st.buttonPending, "checking the gateway"
		if m.startQueued {
			hint = "starting when ready"
		}
	case unmet:
		button = st.blocked
	case met:
		if highlighted {
			hint = "↵ enter"
		}
	}
	return mark + button.Render("  ▶  "+row.label+" "+m.currentHarness().Label+"  ") + "  " + st.hint.Render(hint)
}

// gatewayDot says how the gateway answered.
func (m chooserModel) gatewayDot(st chooserStyles) string {
	var dot, answer string
	switch m.gateway.Status {
	case GatewayChecking:
		dot, answer = st.hint.Render(m.pendingMark()), "checking"
	case GatewayAccepted:
		dot, answer = st.success.Render("●"), "connected"
	case GatewayUnreachable:
		dot, answer = st.warnStyle.Render("●"), "unreachable"
	case GatewayRejected:
		dot, answer = st.errorStyle.Render("●"), "rejected"
	default:
		return ""
	}
	return "  " + dot + st.hint.Render(" "+answer)
}

// baseURLSummary is the gateway URL, or its input while it is edited.
func (m chooserModel) baseURLSummary(st chooserStyles) string {
	if m.editing == fieldBaseURL {
		return m.baseInput.View()
	}
	dot := m.gatewayDot(st)
	room := m.screenWidth() - m.panelLeft() - valueColumn - lipgloss.Width(dot)
	source := m.sourceNote(st, m.cfg.Sources.BaseURL, m.chosen.BaseURL, m.saved.BaseURL)
	room -= lipgloss.Width(source)
	return ansi.Truncate(m.chosen.BaseURL, max(1, room), "…") + dot + source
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
	version := strings.TrimSuffix(ho.Version, " ("+ho.Label+")") // claude --version repeats its name
	if version[0] < '0' || version[0] > '9' {
		version = "(" + version + ")" // such as unknown
	}
	return ho.Label + " " + version
}

// modelSummary is the model, or who manages it.
func (m chooserModel) modelSummary(st chooserStyles) string {
	if m.modelManaged() {
		return st.hint.Render("managed by " + m.currentHarness().Label)
	}
	return m.chosen.Model + m.sourceNote(st, m.cfg.Sources.Model, m.chosen.Model, m.saved.Model)
}

// sourceNote says where an overridden value comes from, until it is edited.
func (m chooserModel) sourceNote(st chooserStyles, source, chosen, saved string) string {
	if source == "" || chosen != saved {
		return ""
	}
	return st.hint.Render("  from " + source)
}

// modelWarning warns about a model the agent does not work well with.
func (m chooserModel) modelWarning(st chooserStyles) string {
	if !m.isClaude() || !strings.Contains(strings.ToLower(m.chosen.Model), "gemini") {
		return ""
	}
	return indent(st.warnStyle.Render("⚠ Gemini function calling is not compatible with")+"\n"+
		st.warnStyle.Render("  Claude Code and may not work as intended"), valueColumn) + "\n"
}

// writeUnsaved names the edits that Quit & Discard would drop.
func (m chooserModel) writeUnsaved(body *strings.Builder, st chooserStyles) {
	edits := m.edits()
	names := edits.Unsaved()
	if len(names) == 0 {
		return
	}
	body.WriteString("\n" + m.panelText(st.hint, "Unsaved: "+strings.Join(names, ", ")) + "\n")
	if m.cfg.AgentSignedIn && edits.BaseURL != nil {
		body.WriteString(m.panelText(st.hint, "Saving the new gateway URL signs you out of Enterprise SSO.") + "\n")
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
	return "signed in" + m.sourceNote(st, m.cfg.Sources.SSO, m.chosen.BaseURL, m.saved.BaseURL)
}

// virtualKeySummary is the masked virtual key, or its input while it is edited.
func (m chooserModel) virtualKeySummary(st chooserStyles) string {
	if m.editing == fieldVirtualKey {
		return m.vkInput.View()
	}
	if m.chosen.VirtualKey != "" {
		return maskVirtualKey(m.chosen.VirtualKey) + m.sourceNote(st, m.cfg.Sources.VirtualKey, m.chosen.VirtualKey, m.saved.VirtualKey)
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
	return st.hint.Render("↑↓ move   enter select   letters jump")
}
