package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/resolve"
	"github.com/maximhq/bifrost/cli/internal/sessionauth"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
)

// updateProfileBaseURL invalidates the session at its issuing gateway before
// making the edited URL the profile's trusted destination. Local credentials
// are cleared even if remote revocation fails.
func (a *App) updateProfileBaseURL(ctx context.Context, profile *config.Profile, baseURL string) error {
	previousBaseURL := strings.TrimSpace(profile.BaseURL)
	newBaseURL := strings.TrimSpace(baseURL)
	if newBaseURL == previousBaseURL {
		return nil
	}
	err := a.enterpriseAuthenticator(profile.ID, previousBaseURL).Logout(ctx)
	if err != nil {
		var revocationErr *sessionauth.RevocationError
		if !errors.As(err, &revocationErr) {
			return err
		}
	}
	profile.BaseURL = newBaseURL
	return err
}

// persistChooserPreferences stores the selection, the picked model and the
// changed role models in state.json. The current context also becomes current
// and gives config.json its defaults; a failure to write those is a warning.
func (a *App) persistChooserPreferences(use contextUse, profile *config.Profile, selection config.Selection, edits tui.Edits) error {
	a.reloadProfiles()
	applyProfileEdits(profile, edits)
	previous, current := a.state.Selections[profile.ID], a.state.LastProfileID
	if use == currentContext {
		a.state.LastProfileID = profile.ID
	}
	a.state.Selections[profile.ID] = selection
	if err := config.SaveState(a.statePath, a.state); err != nil {
		a.state.Selections[profile.ID], a.state.LastProfileID = previous, current
		return err
	}
	if use != currentContext || (edits.BaseURL == nil && edits.Harness == nil) {
		return nil
	}
	if a.cfgFile == nil {
		a.cfgFile = &config.FileConfig{}
	}
	a.cfgFile.BaseURL = profile.BaseURL
	a.cfgFile.DefaultHarness = selection.Harness
	if a.configPath != "" {
		if err := config.SaveConfig(a.configPath, a.cfgFile); err != nil {
			_, _ = fmt.Fprintf(a.errOut, "warning: save config: %v\n", err)
		}
	}
	return nil
}

// unsavedProfile reports that state.json can be read and lacks the profile.
func (a *App) unsavedProfile(id string) bool {
	saved, err := config.LoadState(a.statePath)
	return err == nil && saved.ProfileByID(id) == nil
}

// applyProfileEdits sets the picked model and role models on profile.
func applyProfileEdits(profile *config.Profile, edits tui.Edits) {
	if edits.Model != nil {
		profile.DefaultModel = *edits.Model
	}
	for role, model := range edits.ClaudeModels {
		profile.ClaudeModels = harness.WithClaudeModel(profile.ClaudeModels, role, model)
	}
}

// reloadProfiles picks up the models saved by other commands. Edits are applied
// on top of them, so disk is authoritative.
func (a *App) reloadProfiles() {
	saved, err := config.LoadState(a.statePath)
	if err != nil {
		return
	}
	for i := range a.state.Profiles {
		if p := saved.ProfileByID(a.state.Profiles[i].ID); p != nil {
			a.state.Profiles[i].ClaudeModels = p.ClaudeModels
			a.state.Profiles[i].DefaultModel = p.DefaultModel
		}
	}
}

// loadStateAndConfig loads configuration from saved state from the last run
func (a *App) loadStateAndConfig() error {
	statePath := a.opts.StatePath
	if statePath == "" {
		var err error
		if statePath, err = resolve.StatePath(); err != nil {
			return err
		}
	}
	a.statePath = statePath

	s, err := config.LoadState(statePath)
	if err != nil {
		return err
	}
	a.state = s

	cfgPath := strings.TrimSpace(a.opts.Config)
	if cfgPath == "" {
		p, err := config.DefaultConfigPath()
		if err == nil {
			cfgPath = p
		}
	}

	if cfgPath != "" {
		cfg, source, err := config.LoadFile(cfgPath)
		if err != nil {
			return err
		}
		a.cfgFile = cfg
		a.configPath = cfgPath
		if source != "" {
			a.configSource = source
		}
	}
	if a.configPath == "" {
		if p, err := config.DefaultConfigPath(); err == nil {
			a.configPath = p
		}
	}
	if a.configSource == "" {
		a.configSource = "none"
	}
	return nil
}

// getOrCreateProfile fetches or creates a new Bifrost CLI profile
func (a *App) getOrCreateProfile() *config.Profile {
	if !a.opts.NoResume && strings.TrimSpace(a.state.LastProfileID) != "" {
		if p := a.state.ProfileByID(a.state.LastProfileID); p != nil {
			return p
		}
	}
	if len(a.state.Profiles) > 0 && !a.opts.NoResume {
		return &a.state.Profiles[0]
	}

	p := config.Profile{ID: "default", Name: "Default"}
	if a.cfgFile != nil {
		p.BaseURL = strings.TrimSpace(a.cfgFile.BaseURL)
	}

	if existing := a.state.ProfileByID("default"); existing != nil {
		if strings.TrimSpace(existing.BaseURL) == "" {
			existing.BaseURL = p.BaseURL
		}
		return existing
	}
	a.state.Profiles = append(a.state.Profiles, p)
	return &a.state.Profiles[len(a.state.Profiles)-1]
}
