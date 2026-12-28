package tui

import (
	"strings"

	textInput "github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

// textField is a choice the user types. Its input is a draft: enter keeps it,
// and any other way out leaves the choice as it was.
type textField int

const (
	fieldNone textField = iota
	fieldBaseURL
	fieldVirtualKey
	fieldWorktree
)

// fieldSpec ties the input of a field to the choice it edits.
type fieldSpec struct {
	input    func(*chooserModel) *textInput.Model
	chosen   func(*Selection) *string
	required bool
}

// fieldSpecs describes every text field.
func fieldSpecs() map[textField]fieldSpec {
	return map[textField]fieldSpec{
		fieldBaseURL: {
			input:    func(m *chooserModel) *textInput.Model { return &m.baseInput },
			chosen:   func(s *Selection) *string { return &s.BaseURL },
			required: true,
		},
		fieldVirtualKey: {
			input:  func(m *chooserModel) *textInput.Model { return &m.vkInput },
			chosen: func(s *Selection) *string { return &s.VirtualKey },
		},
		fieldWorktree: {
			input:  func(m *chooserModel) *textInput.Model { return &m.worktreeInput },
			chosen: func(s *Selection) *string { return &s.Worktree },
		},
	}
}

// openField starts a draft from the current choice.
func (m chooserModel) openField(field textField) chooserModel {
	spec := fieldSpecs()[field]
	input := spec.input(&m)
	input.SetValue(*spec.chosen(&m.chosen))
	input.CursorEnd()
	input.Focus()
	return m
}

// keepField makes the draft the choice. It reports false, and keeps the field
// open, when a required value is missing.
func (m chooserModel) keepField(field textField) (chooserModel, bool) {
	spec := fieldSpecs()[field]
	value := strings.TrimSpace(spec.input(&m).Value())
	if spec.required && value == "" {
		m.urlRejected = true
		return m, false
	}
	*spec.chosen(&m.chosen) = value
	return m.closeField(field), true
}

// closeField ends the draft without keeping it.
func (m chooserModel) closeField(field textField) chooserModel {
	fieldSpecs()[field].input(&m).Blur()
	m.urlRejected = false
	return m
}

// typeInField passes a key to the input of field.
func (m chooserModel) typeInField(field textField, msg tea.KeyMsg) (chooserModel, tea.Cmd) {
	input := fieldSpecs()[field].input(&m)
	var cmd tea.Cmd
	*input, cmd = input.Update(msg)
	return m, cmd
}
