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

// writeSummaryRows writes the Ready screen's rows, section by section.
func (m chooserModel) writeSummaryRows(body *strings.Builder, st chooserStyles) {
	section := sectionStart
	var inline []string // the links, side by side
	flush := func() {
		if len(inline) > 0 {
			body.WriteString(wrapItems(inline, m.panelWidth()+gutter) + "\n")
			inline = nil
		}
	}
	for _, row := range m.visibleRows() {
		if row.section != section {
			flush()
			section = row.section
			body.WriteString(m.sectionHeading(section, st))
		}
		switch section {
		case sectionStart:
			body.WriteString(m.startRow(row, st) + "\n")
		case sectionLinks, sectionExits:
			mark, key, text := m.rowStyles(row, st)
			item := mark + key.Render(row.key) + " " + text.Render(row.label)
			if section == sectionExits {
				body.WriteString(item + "\n")
				continue
			}
			inline = append(inline, item)
		default:
			body.WriteString(m.valueRow(row, st) + "\n")
			if row.note != nil {
				body.WriteString(row.note(m, st))
			}
		}
	}
	flush()
	for _, notice := range m.notices(st) {
		body.WriteString("\n" + indent(notice, gutter) + "\n")
	}
	m.writeUnsaved(body, st)
}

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
	return "\n" + strings.Repeat(" ", gutter) + st.label.Render(name+rule+source) + "\n"
}

// rowStyles returns the gutter of row and the styles of its key and text.
func (m chooserModel) rowStyles(row summaryRow, st chooserStyles) (mark string, key, text lipgloss.Style) {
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
	if row.action == m.currentSummaryAction() {
		mark, key, text = cursorMark(), key.Bold(true), text.Bold(true)
	}
	return mark, key, text
}

// valueRow is a row with its key, label and value.
func (m chooserModel) valueRow(row summaryRow, st chooserStyles) string {
	mark, key, text := m.rowStyles(row, st)
	label, value := text, row.value(m, st)
	if m.readiness(row) == met {
		label = st.label
		if row.action == m.currentSummaryAction() {
			label = text
		}
	} else {
		value = ansi.Strip(value) // a nested style would end the row's style
	}
	return mark + key.Render(row.key) + "  " + label.Render(row.label) +
		strings.Repeat(" ", labelWidth-len(row.label)) + text.Render(value)
}

// startRow is the Start button, with why it does not start yet.
func (m chooserModel) startRow(row summaryRow, st chooserStyles) string {
	mark, _, _ := m.rowStyles(row, st)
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
		if row.action == m.currentSummaryAction() {
			hint = "↵ enter"
		}
	}
	return mark + button.Render("  ▶  "+row.label+" "+m.currentHarness().Label+"  ") + "  " + st.hint.Render(hint)
}

// wrapItems joins items, and breaks the line before one that would pass width.
func wrapItems(items []string, width int) string {
	lines := []string{items[0]}
	for _, item := range items[1:] {
		last := &lines[len(lines)-1]
		if lipgloss.Width(*last)+1+lipgloss.Width(item) > width {
			lines = append(lines, item)
			continue
		}
		*last += " " + item
	}
	return strings.Join(lines, "\n")
}

// gatewayDot says how the gateway answered.
func (m chooserModel) gatewayDot(st chooserStyles) string {
	switch m.gateway.Status {
	case GatewayChecking:
		return "  " + st.hint.Render(m.pendingMark()+" checking")
	case GatewayAccepted:
		return "  " + st.success.Render("●") + st.hint.Render(" connected")
	case GatewayUnreachable:
		return "  " + st.warnStyle.Render("●") + st.hint.Render(" unreachable")
	case GatewayRejected:
		return "  " + st.errorStyle.Render("●") + st.hint.Render(" rejected")
	}
	return ""
}

// baseURLSummary is the gateway URL, or its input while it is edited.
func (m chooserModel) baseURLSummary(st chooserStyles) string {
	if m.editing == fieldBaseURL {
		return m.baseInput.View()
	}
	dot := m.gatewayDot(st)
	room := m.screenWidth() - m.panelLeft() - valueColumn - lipgloss.Width(dot)
	return ansi.Truncate(m.chosen.BaseURL, max(1, room), "…") + dot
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
	return m.chosen.Model
}

// modelWarning warns about a model the agent does not work well with.
func (m chooserModel) modelWarning(st chooserStyles) string {
	if !m.isClaude() || !strings.Contains(strings.ToLower(m.chosen.Model), "gemini") {
		return ""
	}
	indent := strings.Repeat(" ", valueColumn)
	return indent + st.warnStyle.Render("⚠ Gemini function calling is not compatible with") + "\n" +
		indent + st.warnStyle.Render("  Claude Code and may not work as intended") + "\n"
}

// writeUnsaved names the edits that Quit & Discard would drop.
func (m chooserModel) writeUnsaved(body *strings.Builder, st chooserStyles) {
	edits := m.edits()
	names := edits.Unsaved()
	if len(names) == 0 {
		return
	}
	body.WriteString("\n" + indent(renderWrapped(st.hint, "Unsaved: "+strings.Join(names, ", "), m.panelWidth()), gutter) + "\n")
	if m.cfg.AgentSignedIn && edits.BaseURL != nil {
		body.WriteString(indent(renderWrapped(st.hint, "Saving the new gateway URL signs you out of Enterprise SSO.", m.panelWidth()), gutter) + "\n")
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
	return st.hint.Render("↑↓ move   enter select   letters jump")
}
