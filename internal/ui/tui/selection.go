package tui

import (
	"strings"

	"github.com/maximhq/bifrost/cli/internal/harness"
)

// Selection is every choice the chooser holds.
type Selection struct {
	BaseURL, VirtualKey, Harness, Model, Worktree string
	ClaudeModels                                  map[string]string // by role
}

// Edits is what the user changed. A nil field is unchanged, which is not the
// same as an empty one: only an edit may clear a stored value.
type Edits struct {
	BaseURL, VirtualKey, Harness, Model, Worktree *string
	// ClaudeModels holds the changed roles only; "" clears one.
	ClaudeModels map[string]string
}

// choice ties a value of the selection to its edit.
type choice struct {
	name      string
	value     func(*Selection) *string
	edit      func(*Edits) **string
	perLaunch bool // never stored, so there is nothing to save
}

// choices lists the single-value choices. Role models are compared by role.
func choices() []choice {
	return []choice{
		{name: "gateway URL", value: func(s *Selection) *string { return &s.BaseURL }, edit: func(e *Edits) **string { return &e.BaseURL }},
		{name: "virtual key", value: func(s *Selection) *string { return &s.VirtualKey }, edit: func(e *Edits) **string { return &e.VirtualKey }},
		{name: "coding agent", value: func(s *Selection) *string { return &s.Harness }, edit: func(e *Edits) **string { return &e.Harness }},
		{name: "model", value: func(s *Selection) *string { return &s.Model }, edit: func(e *Edits) **string { return &e.Model }},
		{name: "worktree", value: func(s *Selection) *string { return &s.Worktree }, edit: func(e *Edits) **string { return &e.Worktree }, perLaunch: true},
	}
}

// Unsaved names the edits that would be lost if they were not saved.
func (e Edits) Unsaved() []string {
	var names []string
	for _, c := range choices() {
		if !c.perLaunch && *c.edit(&e) != nil {
			names = append(names, c.name)
		}
	}
	if len(e.ClaudeModels) > 0 {
		names = append(names, "Claude models")
	}
	return names
}

// editsTo returns the edits that turn s into target.
func (s Selection) editsTo(target Selection) Edits {
	var edits Edits
	for _, c := range choices() {
		if value := *c.value(&target); value != *c.value(&s) {
			*c.edit(&edits) = &value
		}
	}
	roles := map[string]string{}
	for _, role := range harness.ClaudeRoles() {
		if model := target.ClaudeModels[role]; model != s.ClaudeModels[role] {
			roles[role] = model
		}
	}
	if len(roles) > 0 {
		edits.ClaudeModels = roles
	}
	return edits
}

// with returns s changed by edits.
func (s Selection) with(edits Edits) Selection {
	for _, c := range choices() {
		if value := *c.edit(&edits); value != nil {
			*c.value(&s) = strings.TrimSpace(*value)
		}
	}
	for role, model := range edits.ClaudeModels {
		s = s.withClaudeModel(role, model)
	}
	return s
}

// withClaudeModel returns s with the model of role set, or cleared when empty.
func (s Selection) withClaudeModel(role, model string) Selection {
	s.ClaudeModels = harness.WithClaudeModel(s.ClaudeModels, role, model)
	return s
}
