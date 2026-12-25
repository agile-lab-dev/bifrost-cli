package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/ui/logo"
)

// View implements tea.Model. It renders the current phase of the chooser TUI.
func (m chooserModel) View() string {
	hint := lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	label := lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	errorStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	accent := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("28"))
	cyan := lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	logoColor := lipgloss.NewStyle().Foreground(lipgloss.Color("245"))

	w := m.width
	if w == 0 {
		w = 80
	}
	h := m.height
	if h == 0 {
		h = 24
	}

	hideLogo := m.phase == phaseClaudeModels ||
		m.returnToSummary && (m.phase == phaseHarness || m.phase == phaseModel || m.phase == phaseWorktree)
	logoBlock := ""
	if !hideLogo {
		logoBlock = logoColor.Render(logo.Render(w))
	}

	// Meta line
	meta := hint.Render(fmt.Sprintf("%s (%s)  config=%s", m.cfg.Version, m.cfg.Commit, m.cfg.ConfigSrc))

	// Build the phase content as two parts: a centered title and a left-aligned body
	var title string
	var body strings.Builder
	var footer string

	if m.message != "" && m.cfg.Notify == nil {
		body.WriteString(hint.Render(m.message))
		body.WriteString("\n\n")
	}
	if updateVersion := strings.TrimSpace(m.cfg.UpdateVersion); updateVersion != "" {
		body.WriteString(accent.Render("Update available: "))
		body.WriteString(hint.Render("bifrost " + updateVersion + "  "))
		body.WriteString(accent.Render("press y to update now"))
		body.WriteString("\n\n")
	}
	// Notifications are not visible behind a popup, so popups show load errors.
	if m.loadErr != "" && (m.cfg.Notify == nil || m.returnToSummary) {
		body.WriteString(errorStyle.Render(m.loadErr))
		body.WriteString("\n\n")
	}

	switch m.phase {
	case phaseBaseURL:
		title = accent.Render("Base URL (Bifrost Base URL)")
		body.WriteString(m.baseInput.View())
		if m.returnToSummary {
			footer = hint.Render("enter: update  esc: cancel")
		} else {
			footer = hint.Render("enter: continue  ctrl+c: quit")
		}

	case phaseVirtualKey:
		title = accent.Render("Virtual Key") + label.Render(" (optional)")
		if m.enterpriseSSOVisible() {
			title = accent.Render("Virtual Key") + label.Render(" (optional; Enterprise SSO is used when signed in)")
		}
		body.WriteString(m.vkInput.View())
		ssoAction := ""
		if m.enterpriseSSOVisible() {
			ssoAction = "  f2: sign in with Enterprise SSO"
			if m.enterpriseSignedIn() {
				ssoAction = "  f2: sign out of Enterprise SSO"
			}
		}
		if m.returnToSummary {
			footer = hint.Render("enter: update" + ssoAction + "  esc: cancel  f1: open dashboard")
		} else {
			footer = hint.Render("enter: continue" + ssoAction + "  esc: back  f1: open dashboard")
		}

	case phaseHarness:
		title = accent.Render("Choose Harness")
		body.WriteString("\n")
		for i, ho := range m.cfg.Harnesses {
			cursor := "  "
			style := label
			if i == m.harnessIdx {
				cursor = accent.Render("> ")
				style = lipgloss.NewStyle().Bold(true)
			}
			status := cyan.Render("installed")
			if !ho.Installed {
				status = hint.Render("not installed")
			}
			ver := ""
			if ho.Version != "" {
				ver = hint.Render(" " + ho.Version)
			}
			fmt.Fprintf(&body, "%s%s%s  %s\n", cursor, style.Render(ho.Label), ver, status)
		}
		if m.returnToSummary {
			footer = hint.Render("up/down: move  enter: select  esc: cancel")
			bodyStr := body.String()
			body.Reset()
			body.WriteString(renderChooserPopup("Choose Harness", bodyStr, w))
			title = accent.Render("Bifrost CLI")
		} else {
			footer = hint.Render("up/down: move  enter: select  esc: back")
		}

	case phaseModel:
		name := "Model"
		if m.pickerRole != "" {
			name = "Model: " + m.pickerRole
		}
		title = accent.Render(name)
		if m.loading {
			body.WriteString(hint.Render("loading models from /v1/models..."))
			footer = hint.Render("esc: back")
			if m.returnToSummary {
				bodyStr := body.String()
				body.Reset()
				body.WriteString(renderChooserPopup(name, bodyStr, w))
				title = accent.Render("Bifrost CLI")
				footer = hint.Render("esc: cancel")
			}
		} else {
			body.WriteString(m.renderModelPicker(accent, label, hint))
			if m.returnToSummary {
				footer = hint.Render("type: filter  up/down: move  enter: select  esc: cancel")
				bodyStr := body.String()
				body.Reset()
				body.WriteString(renderChooserPopup(name, bodyStr, w))
				title = accent.Render("Bifrost CLI")
			} else {
				footer = hint.Render("type: filter  up/down: move  enter: select  esc: back")
			}
		}

	case phaseClaudeModels:
		for i, role := range harness.ClaudeRoleValues(m.currentModel(), m.cfg.ClaudeModels) {
			cursor := "  "
			style := label
			if i == m.roleIdx {
				cursor = accent.Render("> ")
				style = lipgloss.NewStyle().Bold(true)
			}
			value := role.Model
			switch {
			case value == "":
				value = hint.Render("(not set)")
			case role.Inherited:
				value = hint.Render(value + " (main model)")
			}
			fmt.Fprintf(&body, "%s%s %s\n", cursor, style.Render(fmt.Sprintf("%-10s", role.Name)), value)
		}
		body.WriteString("\n" + hint.Render("If you ran 'bifrost configure claude', rerun it after changing roles."))
		if m.roleErr != "" {
			body.WriteString("\n\n" + errorStyle.Render(m.roleErr))
		}
		bodyStr := body.String()
		body.Reset()
		body.WriteString(renderChooserPopup("Claude models", bodyStr, w))
		title = accent.Render("Bifrost CLI")
		footer = hint.Render("up/down: move  enter: pick model  x: clear  esc: back")

	case phaseWorktree:
		title = accent.Render("Worktree") + label.Render(" (optional)")
		body.WriteString(m.worktreeInput.View())
		footer = hint.Render("enter: update  esc: cancel")
		if m.returnToSummary {
			bodyStr := body.String()
			body.Reset()
			body.WriteString(renderChooserPopup("Worktree", bodyStr, w))
			title = accent.Render("Bifrost CLI")
		}

	case phaseSummary:
		const summaryLabelWidth = len("Enterprise SSO")

		ho := m.currentHarness()
		baseURL := strings.TrimSpace(m.baseInput.Value())
		model := m.currentModel()
		harnessStr := ho.Label
		if ho.Version != "" {
			harnessStr += " (" + ho.Version + ")"
		}

		title = accent.Render("Ready to launch")
		renderSummaryLine := func(action summaryAction, name, value string) {
			cursor := "  "
			nameStyle := label
			valueStyle := lipgloss.NewStyle()
			if action == m.currentSummaryAction() {
				cursor = accent.Render("> ")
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
				modelValue = accent.Render(model)
			}
			renderSummaryLine(summaryActionModel, "Model", modelValue)
		} else {
			renderSummaryLine(summaryActionModel, "Model", hint.Render("managed by "+ho.Label))
		}
		if ho.ID == "claude" && strings.Contains(strings.ToLower(model), "gemini") {
			warnStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("208"))
			body.WriteString(label.Render("               ") + " " + warnStyle.Render("⚠ Gemini function calling is not compatible with") + "\n")
			body.WriteString(label.Render("               ") + " " + warnStyle.Render("  Claude Code and may not work as intended") + "\n")
		}
		if ho.ID == "claude" {
			set := 0
			for _, role := range harness.ClaudeRoles() {
				if strings.TrimSpace(m.cfg.ClaudeModels[role]) != "" {
					set++
				}
			}
			value := "none set"
			if set > 0 {
				value = fmt.Sprintf("%d set", set)
			}
			renderSummaryLine(summaryActionClaudeModels, "Claude models", value)
		}
		if m.enterpriseSSOVisible() {
			ssoValue := "sign in"
			if m.enterpriseSignedIn() {
				ssoValue = "signed in"
				if identity := strings.TrimSpace(m.cfg.AgentIdentity); identity != "" {
					ssoValue += " as " + identity
				}
			}
			renderSummaryLine(summaryActionEnterpriseSSO, "Enterprise SSO", ssoValue)
		}
		authValue := "none"
		if strings.TrimSpace(m.vkInput.Value()) != "" {
			authValue = maskVirtualKey(strings.TrimSpace(m.vkInput.Value()))
		}
		if m.summaryEditing && m.currentSummaryAction() == summaryActionVirtualKey {
			authValue = m.vkInput.View()
		}
		renderSummaryLine(summaryActionVirtualKey, "Virtual key", authValue)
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

		if m.confirmingLogout {
			yes := label.Render("[ Yes ]")
			no := label.Render("[ No ]")
			if m.logoutConfirmIdx == 0 {
				yes = accent.Render("[ Yes ]")
			} else {
				no = accent.Render("[ No ]")
			}
			logoutIdentity := strings.TrimSpace(m.cfg.AgentIdentity)
			if logoutIdentity == "" {
				logoutIdentity = "Enterprise SSO"
			}
			body.Reset()
			body.WriteString(renderChooserPopup("Sign out", "Sign out of "+logoutIdentity+"?\n\n"+yes+"  "+no, w))
			title = accent.Render("Bifrost CLI")
			footer = hint.Render("left/right: choose  enter: confirm  y/n: quick choice  esc: cancel")
		} else if m.summaryEditing {
			footer = hint.Render("editing  enter: save  esc: cancel")
		} else if m.currentSummaryAction() == summaryActionEnterpriseSSO && m.enterpriseSignedIn() {
			footer = hint.Render("Press Enter to sign out")
		} else {
			shortcuts := "u/v/h/m/d/r/i/s/q"
			if m.enterpriseSSOVisible() {
				shortcuts = "u/a/v/h/m/d/r/i/s/q"
			}
			if ho.ID == "claude" {
				shortcuts = strings.Replace(shortcuts, "/m/", "/m/c/", 1)
			}
			footer = hint.Render("up/down: move  enter: select  shortcuts: " + shortcuts)
		}
	}

	// Compose: vertically center logo+content, footer at bottom
	bodyStr := body.String()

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
	b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6")).Render(title))
	b.WriteString("\n")
	b.WriteString(strings.TrimRight(content, "\n"))
	return box.Render(b.String())
}
