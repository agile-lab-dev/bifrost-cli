// Package resolve decides which context, gateway, model and credentials apply.
// The launcher and the direct commands share it.
package resolve

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
)

// Value is a resolved value. Source names the flag or variable that overrides
// the stored value, and is empty without one.
type Value struct {
	Value  string
	Source string
}

// Context returns the profile of the context name, else of the current one. A
// base URL without a context name selects none: stored credentials must not
// reach a host that only the URL names (CWE-200).
func Context(state *config.State, name, baseURL string) (*config.Profile, error) {
	if name = strings.TrimSpace(name); name != "" {
		if profile := state.ResolveProfile(name); profile != nil {
			return profile, nil
		}
		return nil, MissingContext(name)
	}
	if strings.TrimSpace(baseURL) != "" {
		return nil, nil
	}
	if profile := state.ProfileByID(state.LastProfileID); state.LastProfileID != "" && profile != nil {
		return profile, nil
	}
	if len(state.Profiles) > 0 {
		return &state.Profiles[0], nil
	}
	return nil, nil
}

// MissingContext is the error for a context name that matches none.
func MissingContext(name string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("no gateway context is configured")
	}
	return fmt.Errorf("context %q was not found; run 'bifrost context list'", name)
}

// Gateway returns the gateway URL: the flag, the environment, the context, then
// configured, the base_url of config.json. A nil flag was not given; an empty one
// still hides the environment.
func Gateway(flag *string, profile *config.Profile, configured func() string) Value {
	if value := Override(flag, "--base-url", envvar.BaseURL); value.Value != "" {
		return value
	}
	return Value{Value: StoredGateway(profile, configured)}
}

// StoredGateway is the URL without an override: the context's, then configured.
func StoredGateway(profile *config.Profile, configured func() string) string {
	if profile != nil && strings.TrimSpace(profile.BaseURL) != "" {
		return strings.TrimSpace(profile.BaseURL)
	}
	return strings.TrimSpace(configured())
}

// Model returns the model: the environment, then the context's default.
func Model(profile *config.Profile) Value {
	if value := Override(nil, "", envvar.Model); value.Value != "" {
		return value
	}
	return Value{Value: StoredModel(profile)}
}

// StoredModel is the context's default model.
func StoredModel(profile *config.Profile) string {
	if profile == nil {
		return ""
	}
	return strings.TrimSpace(profile.DefaultModel)
}

// Override returns the flag when it was given, else the variable.
func Override(flag *string, flagName, variable string) Value {
	if flag != nil {
		if value := strings.TrimSpace(*flag); value != "" {
			return Value{Value: value, Source: flagName}
		}
		return Value{}
	}
	if value := strings.TrimSpace(os.Getenv(variable)); value != "" {
		return Value{Value: value, Source: variable}
	}
	return Value{}
}

// StatePath returns the state file: BIFROST_STATE_PATH, else the default.
func StatePath() (string, error) {
	if path := Override(nil, "", envvar.StatePath).Value; path != "" {
		return path, nil
	}
	return config.DefaultStatePath()
}
