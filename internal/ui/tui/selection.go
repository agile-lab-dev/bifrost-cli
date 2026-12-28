package tui

import (
	"maps"
	"strings"
)

// selection is every choice the chooser holds.
type selection struct {
	baseURL, virtualKey, harness, model, worktree string
	claudeModels                                  map[string]string // by role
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
	value     func(*selection) *string
	edit      func(*Edits) **string
	perLaunch bool // never stored, so there is nothing to save
}

// choices lists the single-value choices. Role models are compared by role.
func choices() []choice {
	return []choice{
		{name: "gateway URL", value: func(s *selection) *string { return &s.baseURL }, edit: func(e *Edits) **string { return &e.BaseURL }},
		{name: "virtual key", value: func(s *selection) *string { return &s.virtualKey }, edit: func(e *Edits) **string { return &e.VirtualKey }},
		{name: "coding agent", value: func(s *selection) *string { return &s.harness }, edit: func(e *Edits) **string { return &e.Harness }},
		{name: "model", value: func(s *selection) *string { return &s.model }, edit: func(e *Edits) **string { return &e.Model }},
		{name: "worktree", value: func(s *selection) *string { return &s.worktree }, edit: func(e *Edits) **string { return &e.Worktree }, perLaunch: true},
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
func (s selection) editsTo(target selection) Edits {
	var edits Edits
	for _, c := range choices() {
		if value := *c.value(&target); value != *c.value(&s) {
			*c.edit(&edits) = &value
		}
	}
	roles := map[string]string{}
	for role, model := range s.claudeModels {
		if model != "" && target.claudeModels[role] == "" {
			roles[role] = ""
		}
	}
	for role, model := range target.claudeModels {
		if model != s.claudeModels[role] {
			roles[role] = model
		}
	}
	if len(roles) > 0 {
		edits.ClaudeModels = roles
	}
	return edits
}

// with returns s changed by edits.
func (s selection) with(edits Edits) selection {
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
func (s selection) withClaudeModel(role, model string) selection {
	roles := maps.Clone(s.claudeModels)
	if roles == nil {
		roles = map[string]string{}
	}
	if model == "" {
		delete(roles, role)
	} else {
		roles[role] = model
	}
	s.claudeModels = roles
	return s
}
