package harness

import (
	"fmt"
	"maps"
	"strings"
)

// claudeRoles maps each configurable role to the Claude Code variable it drives.
// Slot roles fall back to the main model; the others are only set explicitly.
var claudeRoles = []struct {
	name, env string
	slot      bool
}{
	{"opus", "ANTHROPIC_DEFAULT_OPUS_MODEL", true},
	{"sonnet", "ANTHROPIC_DEFAULT_SONNET_MODEL", true},
	{"haiku", "ANTHROPIC_DEFAULT_HAIKU_MODEL", true},
	{"fable", "ANTHROPIC_DEFAULT_FABLE_MODEL", true},
	{"subagent", "CLAUDE_CODE_SUBAGENT_MODEL", false},
	{"auto_mode", "CLAUDE_CODE_AUTO_MODE_MODEL", false},
	{"web_search", "CLAUDE_CODE_WEB_SEARCH_MODEL", false},
}

// ClaudeRoles returns the configurable role names.
func ClaudeRoles() []string {
	names := make([]string, len(claudeRoles))
	for i, role := range claudeRoles {
		names[i] = role.name
	}
	return names
}

// WithClaudeModel returns a copy of roles with role set to model, or cleared
// when model is empty.
func WithClaudeModel(roles map[string]string, role, model string) map[string]string {
	roles = maps.Clone(roles)
	if roles == nil {
		roles = map[string]string{}
	}
	if model == "" {
		delete(roles, role)
	} else {
		roles[role] = model
	}
	return roles
}

// claudeAlias returns the Claude Code alias named by model, or "" for a real model.
func claudeAlias(model string) string {
	name := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(model)), "[1m]")
	switch name {
	case "default", "best", "opus", "sonnet", "haiku", "fable", "opusplan":
		return name
	}
	return ""
}

// claudeModelEnv returns the variables implied by the main model and roles.
func claudeModelEnv(main string, roles map[string]string) map[string]string {
	if main = strings.TrimSpace(main); claudeAlias(main) != "" {
		main = ""
	}
	env := map[string]string{}
	for _, role := range claudeRoles {
		value := strings.TrimSpace(roles[role.name])
		if value == "" && role.slot {
			value = main
		}
		if value != "" {
			env[role.env] = value
		}
	}
	return env
}

// ClaudeRoleValue is the model a role resolves to; Model is empty when unset.
type ClaudeRoleValue struct {
	Name, Model string
	Inherited   bool // taken from the main model
}

// ClaudeRoleValues returns every role's effective model, in ClaudeRoles order.
func ClaudeRoleValues(main string, roles map[string]string) []ClaudeRoleValue {
	env := claudeModelEnv(main, roles)
	values := make([]ClaudeRoleValue, len(claudeRoles))
	for i, role := range claudeRoles {
		model := env[role.env]
		values[i] = ClaudeRoleValue{role.name, model, model != "" && strings.TrimSpace(roles[role.name]) == ""}
	}
	return values
}

// ResolveClaudeModels is claudeModelEnv plus validation of the main model.
func ResolveClaudeModels(main string, roles map[string]string) (map[string]string, error) {
	if claudeAlias(main) == "opusplan" {
		for _, name := range []string{"opus", "sonnet"} {
			if value := strings.TrimSpace(roles[name]); value == "" || claudeAlias(value) != "" {
				return nil, fmt.Errorf("model %q requires real opus and sonnet models; run 'bifrost context set-model %s <model>'", strings.TrimSpace(main), name)
			}
		}
	}
	return claudeModelEnv(main, roles), nil
}

// ClaudeManagedEnv infers what an earlier Bifrost, which kept no record, wrote
// to the settings file: the main model and the tiers copied from it.
func ClaudeManagedEnv(path string) (map[string]string, error) {
	settings, err := readNativeJSON(path)
	if err != nil {
		return nil, err
	}
	env, _ := settings["env"].(map[string]any)
	managed := map[string]string{}
	// Every slot, even for an alias: earlier versions copied those too.
	if main, _ := env["ANTHROPIC_MODEL"].(string); main != "" {
		managed["ANTHROPIC_MODEL"] = main
		for _, role := range claudeRoles {
			if role.slot && env[role.env] == main {
				managed[role.env] = main
			}
		}
	}
	return managed, nil
}

// claudeOriginalEnv returns the pre-Bifrost env: that of the original settings,
// overridden by inherited, where a nil value means the key was absent.
func claudeOriginalEnv(path string, original []byte, inherited map[string]any) (map[string]any, error) {
	settings, err := parseNativeJSON(path, original)
	if err != nil {
		return nil, err
	}
	env := map[string]any{}
	if values, ok := settings["env"].(map[string]any); ok {
		maps.Copy(env, values)
	}
	for key, value := range inherited {
		if value == nil {
			delete(env, key)
		} else {
			env[key] = value
		}
	}
	return env, nil
}

// ReleaseClaudeModels reverts the role variables that another context's
// configure wrote (theirs, not also ours) to their pre-Bifrost values, taken
// from that context's original and inherited. Those values are added to
// released, since the caller's own original snapshot does not have them.
func ReleaseClaudeModels(path string, theirs, ours map[string]string, original []byte, inherited, released map[string]any) error {
	settings, err := readNativeJSON(path)
	if err != nil {
		return err
	}
	env, _ := settings["env"].(map[string]any)
	originalEnv, err := claudeOriginalEnv(path, original, inherited)
	if err != nil {
		return err
	}
	changed := false
	for _, role := range claudeRoles {
		written, ok := theirs[role.env]
		if !ok || env[role.env] != written || env[role.env] == ours[role.env] {
			continue
		}
		previous, existed := originalEnv[role.env]
		if existed {
			env[role.env] = previous
		} else {
			delete(env, role.env)
		}
		released[role.env], changed = previous, true
	}
	if !changed {
		return nil
	}
	return writeNativeJSON(path, settings)
}

// WriteClaudeModels applies the roles to a settings file already written by
// claudeWriteNativeConfig and returns what Bifrost now owns there. A key in
// managed that is no longer resolved, and still holds what Bifrost wrote,
// reverts to its value in original (the pre-Bifrost file) as amended by inherited.
func WriteClaudeModels(path, model string, roles, managed map[string]string, original []byte, inherited map[string]any) (map[string]string, error) {
	settings, err := readNativeJSON(path)
	if err != nil {
		return nil, err
	}
	env, err := nativeObject(settings, "env")
	if err != nil {
		return nil, err
	}
	originalEnv, err := claudeOriginalEnv(path, original, inherited)
	if err != nil {
		return nil, err
	}
	// Without a new main model, the previously configured one stays in effect.
	if model = strings.TrimSpace(model); model == "" {
		if previous := managed["ANTHROPIC_MODEL"]; env["ANTHROPIC_MODEL"] == previous {
			model = previous
		}
	}
	values, err := ResolveClaudeModels(model, roles)
	if err != nil {
		return nil, err
	}
	for _, role := range claudeRoles {
		if value, ok := values[role.env]; ok {
			env[role.env] = value
		} else if previous, ok := managed[role.env]; ok && env[role.env] == previous {
			if value, existed := originalEnv[role.env]; existed {
				env[role.env] = value
			} else {
				delete(env, role.env)
			}
		}
	}
	owned := maps.Clone(values)
	if model != "" {
		owned["ANTHROPIC_MODEL"] = model
	}
	return owned, writeNativeJSON(path, settings)
}
