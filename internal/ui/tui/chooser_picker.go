package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/maximhq/bifrost/cli/internal/harness"
)

// openPicker shows the model picker for a Claude role, or for the main model
// when role is empty.
func (m chooserModel) openPicker(role string) (tea.Model, tea.Cmd) {
	m.pickerRole = role
	m.mainModel = m.currentModel()
	m.phase = phaseModel
	m.returnToSummary = true
	m.loading = true
	m.loadErr = ""
	m.models = nil
	m.filtered = nil
	m.modelIdx = 0
	m.modelManualSelected = false
	m.filterInput.SetValue("")
	cmd := m.fetchModelsCmd()
	return m, cmd
}

// closePicker returns from the model picker with model as the main model.
func (m *chooserModel) closePicker(model string) {
	m.phase = phaseSummary
	if m.pickerRole != "" {
		m.phase = phaseClaudeModels
	}
	m.pickerRole = ""
	m.returnToSummary = false
	m.models = nil
	if model != "" {
		m.models = []string{model}
	}
	m.modelIdx = 0
	m.modelManualSelected = false
	m.filtered = nil
	m.loadErr = ""
	m.filterInput.SetValue("")
	m.filterInput.Blur()
}

func (m *chooserModel) setClaudeModel(role, model string) {
	m.roleErr = ""
	if m.cfg.SaveClaudeModel == nil {
		m.roleErr = "saving role models is not configured"
		return
	}
	models, err := m.cfg.SaveClaudeModel(role, model)
	if err != nil {
		m.roleErr = err.Error()
		return
	}
	m.cfg.ClaudeModels = models
}

// updateModelPicker handles a key in the model picker.
func (m chooserModel) updateModelPicker(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := msg.String()
	if m.loading {
		if s == "esc" {
			if m.returnToSummary {
				m.closePicker(m.mainModel)
				return m, nil
			}
			m.phase = phaseHarness
			return m, nil
		}
		return m, nil
	}

	switch s {
	case "esc":
		m.clearSearchOrClosePicker()
		return m, nil
	case "up":
		m.selectPreviousModel()
		return m, nil
	case "down":
		m.selectNextModel()
		return m, nil
	case "enter":
		m.pickModel()
		return m, nil
	}

	// All other keys go to the filter input
	var cmd tea.Cmd
	m.filterInput, cmd = m.filterInput.Update(msg)
	m.filtered = filterModelIndices(m.models, m.filterInput.Value())
	m.modelIdx = 0
	m.modelManualSelected = false
	m.message = ""
	return m, cmd
}

// clearSearchOrClosePicker handles esc: it clears the search first, and closes
// the picker when there is nothing to clear.
func (m *chooserModel) clearSearchOrClosePicker() {
	if strings.TrimSpace(m.filterInput.Value()) != "" || m.filtered != nil || m.modelManualSelected || m.message != "" {
		m.filterInput.SetValue("")
		m.filtered = nil
		m.modelIdx = 0
		m.modelManualSelected = false
		m.message = ""
		m.loadErr = ""
		return
	}
	m.filterInput.Blur()
	if m.returnToSummary {
		m.closePicker(m.mainModel)
		return
	}
	m.phase = phaseHarness
}

// selectPreviousModel moves up the list, over the manual entry at its end.
func (m *chooserModel) selectPreviousModel() {
	visible := m.visibleModels()
	if m.modelManualSelected {
		m.modelManualSelected = false
		if len(visible) > 0 {
			m.modelIdx = len(visible) - 1
		}
		return
	}
	if m.modelIdx > 0 {
		m.modelIdx--
	} else if len(visible) > 0 {
		if m.manualModelName() != "" {
			m.modelManualSelected = true
		} else {
			m.modelIdx = len(visible) - 1
		}
	} else if m.manualModelName() != "" {
		m.modelManualSelected = true
	}
}

// selectNextModel moves down the list, over the manual entry at its end.
func (m *chooserModel) selectNextModel() {
	visible := m.visibleModels()
	if m.modelManualSelected {
		m.modelManualSelected = false
		m.modelIdx = 0
		return
	}
	if m.modelIdx < len(visible)-1 {
		m.modelIdx++
	} else if m.manualModelName() != "" {
		m.modelManualSelected = true
	} else {
		m.modelIdx = 0
	}
}

// pickModel takes the selected or typed model and closes the picker.
func (m *chooserModel) pickModel() {
	model := ""
	if m.modelManualSelected {
		model = m.manualModelName()
	} else {
		model = m.currentModel()
	}
	if model == "" {
		model = m.manualModelName()
	}
	if model == "" {
		m.notify("select a model", true)
		return
	}
	if m.pickerRole != "" {
		m.setClaudeModel(m.pickerRole, model)
		model = m.mainModel
	}
	m.closePicker(model)
}

// updateClaudeModels handles a key on the Claude role models popup.
func (m chooserModel) updateClaudeModels(s string) (tea.Model, tea.Cmd) {
	roles := harness.ClaudeRoles()
	switch s {
	case "up", "k":
		m.roleIdx = (m.roleIdx + len(roles) - 1) % len(roles)
	case "down", "j":
		m.roleIdx = (m.roleIdx + 1) % len(roles)
	case "enter":
		m.roleErr = ""
		return m.openPicker(roles[m.roleIdx])
	case "x", "backspace", "delete":
		m.setClaudeModel(roles[m.roleIdx], "")
	case "esc":
		m.roleErr = ""
		m.phase = phaseSummary
	}
	return m, nil
}

// renderModelPicker renders the model search box with the input above the
// filtered results.
func (m chooserModel) renderModelPicker(accent, label, hint lipgloss.Style) string {
	section := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6"))

	var content strings.Builder
	content.WriteString(section.Render("Search model"))
	content.WriteString("\n")
	content.WriteString("  ")
	content.WriteString(m.filterInput.View())
	content.WriteString("\n\n")
	content.WriteString(section.Render("Filtered results"))
	content.WriteString("\n")

	visible := m.visibleModels()
	maxShow := 10
	if len(visible) == 0 {
		if m.manualModelName() == "" {
			content.WriteString(hint.Render("  type to search models"))
		} else {
			content.WriteString(hint.Render("  no matching models"))
		}
		content.WriteString("\n")
	} else {
		start, end := scrollWindow(m.modelIdx, len(visible), maxShow)
		if start > 0 {
			content.WriteString(hint.Render(fmt.Sprintf("  ... %d more above", start)))
			content.WriteString("\n")
		}
		for i := start; i < end; i++ {
			if i == m.modelIdx && !m.modelManualSelected {
				content.WriteString(accent.Render("> " + visible[i]))
			} else {
				content.WriteString("  " + visible[i])
			}
			content.WriteString("\n")
		}
		if end < len(visible) {
			content.WriteString(hint.Render(fmt.Sprintf("  ... %d more below", len(visible)-end)))
			content.WriteString("\n")
		}
		content.WriteString(hint.Render(fmt.Sprintf("  %d/%d models", len(visible), len(m.models))))
		content.WriteString("\n")
	}

	manual := m.manualModelName()
	if manual != "" {
		if len(visible) > 0 {
			content.WriteString("\n")
		}
		if m.modelManualSelected {
			content.WriteString(accent.Render("> Use \"" + manual + "\""))
		} else {
			content.WriteString(label.Render("  Use \"" + manual + "\""))
		}
	}

	return content.String()
}

// manualModelName returns the typed model name from the search input.
func (m chooserModel) manualModelName() string {
	return strings.TrimSpace(m.filterInput.Value())
}

// visibleModels returns the model list to display. If a filter is active,
// returns only the matching subset; otherwise returns all models.
func (m chooserModel) visibleModels() []string {
	if m.filtered != nil {
		out := make([]string, 0, len(m.filtered))
		for _, idx := range m.filtered {
			if idx < 0 || idx >= len(m.models) {
				continue
			}
			out = append(out, m.models[idx])
		}
		return out
	}
	return m.models
}

// filterModelIndices returns model indices matching the current search query.
func filterModelIndices(models []string, query string) []int {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}

	terms := strings.Fields(query)
	indices := make([]int, 0, len(models))
	for i, model := range models {
		if modelMatchesTerms(model, terms) {
			indices = append(indices, i)
		}
	}
	return indices
}

// modelMatchesTerms reports whether every search term matches the model after
// punctuation-insensitive normalization.
func modelMatchesTerms(model string, terms []string) bool {
	normalizedModel := normalizeModelSearchText(model)
	for _, term := range terms {
		normalizedTerm := normalizeModelSearchText(term)
		if normalizedTerm == "" {
			continue
		}
		if !strings.Contains(normalizedModel, normalizedTerm) {
			return false
		}
	}
	return true
}

// normalizeModelSearchText lowercases text and removes punctuation so partial
// model names like "claude-4-8" match provider-qualified model IDs.
func normalizeModelSearchText(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	b.Grow(len(value))
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// scrollWindow calculates the visible range [start, end) for a scrollable list,
// keeping the cursor centered within the window when possible.
func scrollWindow(cursor, total, maxVisible int) (start, end int) {
	if total <= maxVisible {
		return 0, total
	}
	half := maxVisible / 2
	start = cursor - half
	if start < 0 {
		start = 0
	}
	end = start + maxVisible
	if end > total {
		end = total
		start = end - maxVisible
	}
	return start, end
}
