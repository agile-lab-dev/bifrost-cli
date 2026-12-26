package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/maximhq/bifrost/cli/internal/ui/logo"
)

// chooserStyles are the text styles the chooser shares between phases.
type chooserStyles struct {
	hint, label, errorStyle, accent, brand lipgloss.Style
}

// headingStyle is the style of popup and section titles.
func headingStyle() lipgloss.Style {
	return lipgloss.NewStyle().Bold(true).Foreground(logo.BrandColor)
}

// newChooserStyles returns the colours of the chooser.
func newChooserStyles() chooserStyles {
	return chooserStyles{
		hint:       lipgloss.NewStyle().Foreground(lipgloss.Color("241")),
		label:      lipgloss.NewStyle().Foreground(lipgloss.Color("241")),
		errorStyle: lipgloss.NewStyle().Foreground(lipgloss.Color("196")),
		accent:     lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("28")),
		brand:      lipgloss.NewStyle().Foreground(logo.BrandColor),
	}
}

// View implements tea.Model. It renders the current phase of the chooser TUI.
func (m chooserModel) View() string {
	st := newChooserStyles()

	w := m.width
	if w == 0 {
		w = 80
	}

	// Build the phase content as two parts: a centered title and a left-aligned body
	var body strings.Builder
	m.writeViewNotices(&body, st)
	title, footer := m.viewPhase(&body, st, w)

	return m.layoutView(st, title, body.String(), footer, w)
}

// writeViewNotices writes what goes above the content of every phase.
func (m chooserModel) writeViewNotices(body *strings.Builder, st chooserStyles) {
	if m.message != "" && m.cfg.Notify == nil {
		body.WriteString(st.hint.Render(m.message))
		body.WriteString("\n\n")
	}
	if updateVersion := strings.TrimSpace(m.cfg.UpdateVersion); updateVersion != "" {
		body.WriteString(st.accent.Render("Update available: "))
		body.WriteString(st.hint.Render("bifrost " + updateVersion + "  "))
		body.WriteString(st.accent.Render("press y to update now"))
		body.WriteString("\n\n")
	}
	// Notifications are not visible behind a popup, so popups show load errors.
	if m.loadErr != "" && (m.cfg.Notify == nil || m.returnToSummary) {
		body.WriteString(st.errorStyle.Render(m.loadErr))
		body.WriteString("\n\n")
	}
}

// layoutView places the logo, title, body and footer on a screen w columns wide.
func (m chooserModel) layoutView(st chooserStyles, title, bodyStr, footer string, w int) string {
	h := m.height
	if h == 0 {
		h = 24
	}

	hideLogo := m.phase == phaseClaudeModels ||
		m.returnToSummary && (m.phase == phaseHarness || m.phase == phaseModel || m.phase == phaseWorktree)
	logoBlock := ""
	if !hideLogo {
		logoBlock = st.brand.Render(logo.Render(w))
	}

	// Meta line
	meta := st.hint.Render(fmt.Sprintf("%s (%s)  config=%s", m.cfg.Version, m.cfg.Commit, m.cfg.ConfigSrc))

	// Compose: vertically center logo+content, footer at bottom
	// Center body: per-line for input phases, block-aligned for harness/summary
	var alignedBody string
	switch m.phase {
	case phaseBaseURL, phaseVirtualKey, phaseWorktree, phaseModel:
		alignedBody = centerBlock(bodyStr, w)
	default:
		alignedBody = centerBlockLeft(bodyStr, w)
	}

	// Combine title (if any) + body into content
	var content strings.Builder
	if title != "" {
		content.WriteString(centerLine(title, w))
		content.WriteString("\n\n")
	}
	content.WriteString(alignedBody)
	contentStr := content.String()

	if m.plainLayout {
		return renderPlainChooserView(title, bodyStr, footer)
	}

	logoLines := 0
	if logoBlock != "" {
		logoLines = strings.Count(logoBlock, "\n") + 1
	}
	contentLines := strings.Count(contentStr, "\n") + 1

	// Calculate how many lines the footer will occupy after wrapping
	footerLines := 1
	if lipgloss.Width(footer) > w {
		footerLines = strings.Count(wrapFooter(footer, w), "\n") + 1
	}

	bodyHeight := logoLines + contentLines
	if logoBlock != "" {
		bodyHeight += 2 // meta line and blank gap after logo
	}
	topPad := (h - bodyHeight - footerLines) / 2
	if topPad < 0 {
		topPad = 0
	}
	bottomPad := h - topPad - bodyHeight - footerLines
	if bottomPad < 1 {
		bottomPad = 1
	}

	centeredMeta := centerLine(meta, w)

	var out strings.Builder
	if topPad > 0 {
		out.WriteString(strings.Repeat("\n", topPad))
	}
	if logoBlock != "" {
		out.WriteString(centerBlock(logoBlock, w))
		out.WriteString("\n")
		out.WriteString(centeredMeta)
		out.WriteString("\n\n")
	}
	out.WriteString(contentStr)
	// N newlines between two text blocks produce N-1 visible blank lines,
	// so emit bottomPad+1 to get exactly bottomPad blank lines.
	out.WriteString(strings.Repeat("\n", bottomPad+1))
	// Wrap footer into multiple centered lines if it exceeds terminal width
	if lipgloss.Width(footer) > w {
		out.WriteString(wrapFooter(footer, w))
	} else {
		out.WriteString(centerLine(footer, w))
	}

	// Append the tab bar so it is part of Bubble Tea's render and survives
	// screen clears on resize.
	if m.cfg.TabBarLine != nil {
		out.WriteString("\n\n")
		out.WriteString(m.cfg.TabBarLine())
	}

	return out.String()
}

func renderPlainChooserView(title, body, footer string) string {
	var out strings.Builder

	out.WriteString("BIFROST CLI\n\n")
	if title != "" {
		out.WriteString(title)
		out.WriteString("\n\n")
	}

	trimmedBody := strings.TrimRight(body, "\n")
	if trimmedBody != "" {
		out.WriteString(trimmedBody)
		out.WriteString("\n")
	}

	if footer != "" {
		out.WriteString("\n")
		out.WriteString(strings.TrimSpace(footer))
	}

	return out.String()
}

// renderChooserPopup wraps chooser content in a bordered box so summary actions
// can open as overlays instead of visually replacing the Ready screen.
func renderChooserPopup(title, content string, width int) string {
	boxWidth := 84
	if width > 0 && width < boxWidth+8 {
		boxWidth = width - 8
	}
	if boxWidth < 36 {
		boxWidth = 36
	}
	box := lipgloss.NewStyle().
		Width(boxWidth).
		Padding(0, 1).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("240"))

	var b strings.Builder
	b.WriteString(headingStyle().Render(title))
	b.WriteString("\n")
	b.WriteString(strings.TrimRight(content, "\n"))
	return box.Render(b.String())
}
