package command

import (
	"fmt"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/resolve"
	"github.com/maximhq/bifrost/cli/internal/secrets"
)

// adoptConfigFile does for a direct launch what the launcher does with
// config.json: without a context it saves the default one, and it moves the
// legacy virtual_key of the current context into the keyring. A named context,
// a gateway named only by URL and an unreadable config.json change nothing. An
// unreadable keyring saves no context: a launch of one reads it, and would fail.
func (r *Runner) adoptConfigFile(options globalOptions) error {
	if r.checkOnly || strings.TrimSpace(options.ContextName) != "" ||
		resolve.Override(options.BaseURL, "--base-url", envvar.BaseURL).Value != "" {
		return nil
	}
	file, path := defaultConfigFile()
	if file == nil {
		return nil
	}
	baseURL, key := strings.TrimSpace(file.BaseURL), strings.TrimSpace(file.VirtualKey)
	if baseURL == "" && key == "" {
		return nil
	}
	statePath, err := r.resolveStatePath()
	if err != nil {
		return err
	}
	state, err := config.LoadState(statePath)
	if err != nil {
		return err
	}
	if len(state.Profiles) == 0 && baseURL != "" {
		profile := resolve.DefaultContext(baseURL)
		if _, err := r.Secrets.Get(profile.ID, secrets.VirtualKey); err != nil {
			_, _ = fmt.Fprintf(r.ErrOut, "warning: %v\n", err)
			return nil
		}
		state.Profiles = []config.Profile{profile}
		state.LastProfileID = profile.ID
		if err := config.SaveState(statePath, state); err != nil {
			return fmt.Errorf("save the default context: %w", err)
		}
	}
	profile, err := resolve.Context(state, "", "")
	if err != nil || profile == nil || key == "" {
		return err
	}
	if _, err := resolve.VirtualKey(r.Secrets, profile.ID, file, path, r.ErrOut); err != nil {
		_, _ = fmt.Fprintf(r.ErrOut, "warning: %v\n", err)
	}
	return nil
}
