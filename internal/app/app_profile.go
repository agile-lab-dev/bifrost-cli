package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/sessionauth"
	"github.com/maximhq/bifrost/cli/internal/ui/logo"
	"golang.org/x/term"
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

func (a *App) persistChooserPreferences(profile *config.Profile, selection config.Selection, virtualKey string) {
	if err := secrets.SetVirtualKey(profile.ID, virtualKey); err != nil {
		_, _ = fmt.Fprintf(a.errOut, "warning: %v\n", err)
	}
	a.reloadClaudeModels()
	a.state.LastProfileID = profile.ID
	a.state.Selections[profile.ID] = selection
	if err := config.SaveState(a.statePath, a.state); err != nil {
		_, _ = fmt.Fprintf(a.errOut, "warning: %v\n", err)
	}
	if a.cfgFile == nil {
		a.cfgFile = &config.FileConfig{}
	}
	a.cfgFile.BaseURL = profile.BaseURL
	a.cfgFile.DefaultHarness = selection.Harness
	a.cfgFile.DefaultModel = selection.Model
	if a.configPath != "" {
		if err := config.SaveConfig(a.configPath, a.cfgFile); err != nil {
			_, _ = fmt.Fprintf(a.errOut, "warning: save config: %v\n", err)
		}
	}
}

// reloadClaudeModels picks up role models saved by other commands. They are
// always written through to disk, so disk is authoritative.
func (a *App) reloadClaudeModels() {
	saved, err := config.LoadState(a.statePath)
	if err != nil {
		return
	}
	for i := range a.state.Profiles {
		if p := saved.ProfileByID(a.state.Profiles[i].ID); p != nil {
			a.state.Profiles[i].ClaudeModels = p.ClaudeModels
		}
	}
}

// saveClaudeModel sets or, for an empty model, clears a role model of profile,
// leaving the rest of the state on disk as it is.
func (a *App) saveClaudeModel(profile *config.Profile, role, model string) (map[string]string, error) {
	state, err := config.LoadState(a.statePath)
	if err != nil {
		return nil, err
	}
	saved := state.ProfileByID(profile.ID)
	if saved == nil {
		state.Profiles = append(state.Profiles, *profile)
		saved = &state.Profiles[len(state.Profiles)-1]
	}
	models := maps.Clone(saved.ClaudeModels)
	if models == nil {
		models = map[string]string{}
	}
	if model == "" {
		delete(models, role)
	} else {
		models[role] = model
	}
	saved.ClaudeModels = models
	if err := config.SaveState(a.statePath, state); err != nil {
		return nil, err
	}
	profile.ClaudeModels = models
	return models, nil
}

// loadStateAndConfig loads configuration from saved state from the last run
func (a *App) loadStateAndConfig() error {
	statePath, err := config.DefaultStatePath()
	if err != nil {
		return err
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

	width := 120
	if w, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil {
		width = w
	}
	noColor := strings.TrimSpace(os.Getenv("NO_COLOR")) != ""
	a.bootHeader = logo.BootHeader(width, a.opts.Version, a.opts.Commit, a.configSource, noColor)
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
