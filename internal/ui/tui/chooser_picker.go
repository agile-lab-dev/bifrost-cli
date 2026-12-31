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
func (m chooserModel) openPicker(role string) (chooserModel, tea.Cmd) {
	m = m.clearPicker()
	m.pickerRole = role
	m.phase = phaseModel
	m.loading = true
	m.fetchSeq++
	return m, m.commands.fetchModels(m.fetchSeq, m.chosen.BaseURL, m.chosen.VirtualKey, m.chosen.Project)
}

// clearPicker drops the list, the search and the highlight.
func (m chooserModel) clearPicker() chooserModel {
	m.models = nil
	m.loading = false
	return m.clearSearch()
}

// clearSearch drops the search and the highlight.
func (m chooserModel) clearSearch() chooserModel {
	m.filterInput.SetValue("")
	m.filtered = nil
	m.modelIdx = 0
	m.modelManualSelected = false
	m.message = ""
	m.loadErr = ""
	return m
}

// closePicker leaves the model picker for the phase that opened it, or for next
// in the first run.
func (m chooserModel) closePicker(next chooserPhase) chooserModel {
	m = m.clearPicker()
	m.filterInput.Blur()
	m.pickerRole = ""
	return m.step(next)
}

// updateModelPicker handles a key in the model picker.
func (m chooserModel) updateModelPicker(msg tea.KeyMsg) (chooserModel, tea.Cmd) {
	s := msg.String()
	if m.loading {
		if s == "esc" {
			return m.closePicker(phaseHarness), nil
		}
		return m, nil
	}

	switch s {
	case "esc":
		if m.manualModelName() != "" || m.filtered != nil || m.modelManualSelected || m.message != "" {
			return m.clearSearch(), nil
		}
		return m.closePicker(phaseHarness), nil
	case "up":
		return m.selectPreviousModel(), nil
	case "down":
		return m.selectNextModel(), nil
	case "enter":
		return m.pickModel(), nil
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

// selectPreviousModel moves up the list, over the manual entry at its end.
func (m chooserModel) selectPreviousModel() chooserModel {
	last := len(m.visibleModels()) - 1
	switch {
	case m.modelManualSelected:
		m.modelManualSelected = false
		m.modelIdx = max(m.modelIdx, last)
	case m.modelIdx > 0:
		m.modelIdx--
	case m.manualModelName() != "":
		m.modelManualSelected = true
	case last >= 0:
		m.modelIdx = last
	}
	return m
}

// selectNextModel moves down the list, over the manual entry at its end.
func (m chooserModel) selectNextModel() chooserModel {
	visible := m.visibleModels()
	if m.modelManualSelected {
		m.modelManualSelected = false
		m.modelIdx = 0
		return m
	}
	if m.modelIdx < len(visible)-1 {
		m.modelIdx++
	} else if m.manualModelName() != "" {
		m.modelManualSelected = true
	} else {
		m.modelIdx = 0
	}
	return m
}

// highlightedModel returns the listed or typed model under the cursor.
func (m chooserModel) highlightedModel() string {
	visible := m.visibleModels()
	if m.modelManualSelected || m.modelIdx >= len(visible) {
		return m.manualModelName()
	}
	return strings.TrimSpace(visible[m.modelIdx])
}

// pickModel takes the highlighted model and closes the picker.
func (m chooserModel) pickModel() chooserModel {
	model := m.highlightedModel()
	if model == "" {
		m.message = "select a model"
		return m
	}
	if m.pickerRole != "" {
		m.chosen = m.chosen.withClaudeModel(m.pickerRole, model)
	} else {
		m.chosen.Model = model
	}
	return m.closePicker(phaseSummary)
}

// updateClaudeModels handles a key on the Claude role models popup.
func (m chooserModel) updateClaudeModels(s string) (chooserModel, tea.Cmd) {
	roles := harness.ClaudeRoles()
	switch s {
	case "up", "k":
		m.roleIdx = wrap(m.roleIdx, -1, len(roles))
	case "down", "j":
		m.roleIdx = wrap(m.roleIdx, 1, len(roles))
	case "enter":
		m.roleErr = ""
		m.returnTo = phaseClaudeModels
		return m.openPicker(roles[m.roleIdx])
	case "x", "backspace", "delete":
		m.chosen = m.chosen.withClaudeModel(roles[m.roleIdx], "")
	case "esc", "q":
		m.roleErr = ""
		m.phase = phaseSummary
	}
	return m, nil
}

// renderModelPicker renders the model search box with the input above the
// filtered results.
func (m chooserModel) renderModelPicker(accent, label, hint lipgloss.Style) string {
	section := headingStyle()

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
		writeScrolled(&content, hint, m.modelIdx, len(visible), maxShow, func(i int) string {
			if i == m.modelIdx && !m.modelManualSelected {
				return cursorMark() + accent.Render(visible[i])
			}
			return "  " + visible[i]
		})
		content.WriteString(hint.Render(fmt.Sprintf("  %d/%d models", len(visible), len(m.models))))
		content.WriteString("\n")
	}

	manual := m.manualModelName()
	if manual != "" {
		if len(visible) > 0 {
			content.WriteString("\n")
		}
		if m.modelManualSelected {
			content.WriteString(cursorMark() + accent.Render("Use \""+manual+"\""))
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

// writeScrolled writes the rows of a list that fit in maxRows around cursor,
// with a hint for those above and below.
func writeScrolled(b *strings.Builder, hint lipgloss.Style, cursor, total, maxRows int, row func(i int) string) {
	start, end := scrollWindow(cursor, total, maxRows)
	if start > 0 {
		b.WriteString(hint.Render(fmt.Sprintf("  ... %d more above", start)) + "\n")
	}
	for i := start; i < end; i++ {
		b.WriteString(row(i) + "\n")
	}
	if end < total {
		b.WriteString(hint.Render(fmt.Sprintf("  ... %d more below", total-end)) + "\n")
	}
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
