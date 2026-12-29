// Package app runs the interactive launcher loop: choose, install, attach MCP and launch.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/installer"
	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/sessionauth"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
	"github.com/maximhq/bifrost/cli/internal/update"
	"github.com/maximhq/bifrost/cli/internal/worktree"
)

// Options holds the CLI flags and build metadata passed to the application.
type Options struct {
	Version  string
	Commit   string
	NoResume bool
	Config   string
	// Worktree is the worktree the launcher starts in, from --worktree.
	Worktree string
}

// App is the main Bifrost CLI application. It manages configuration, state,
// and the interactive TUI loop for selecting and launching harnesses.
type App struct {
	in      io.Reader
	out     io.Writer
	errOut  io.Writer
	opts    Options
	state   *config.State
	cfgFile *config.FileConfig
	// sessionStore and httpClient are injectable seams for the SSO-backed model
	// discovery path; production uses the OS keyring and default HTTP transport.
	sessionStore sessionauth.SessionStore
	httpClient   *http.Client
	openBrowser  func(string) error
	collaborators
	// worktree locates and creates the worktrees the launcher starts agents in.
	worktree worktree.Locate
	// excludeWorktrees adds .worktrees/ to .git/info/exclude before a new
	// worktree is created; a test seam.
	excludeWorktrees func() error

	statePath    string
	configPath   string
	configSource string
}

// excludeWorktreesDefault adds .worktrees/ to .git/info/exclude when New did
// not inject one.
func (a *App) excludeWorktreesDefault() error {
	if a.excludeWorktrees != nil {
		return a.excludeWorktrees()
	}
	return worktree.Exclude()
}

// New creates a new App instance with the given I/O streams and options.
func New(in io.Reader, out, errOut io.Writer, opts Options) *App {
	return &App{
		in:     in,
		out:    out,
		errOut: errOut,
		opts:   opts,

		collaborators:    realCollaborators(),
		worktree:         worktree.DefaultLocate(),
		excludeWorktrees: nil,
	}
}

// Run starts the interactive TUI loop. It loads config and state, then presents
// the chooser, launches the selected harness with native terminal passthrough
// and returns to the chooser when the harness exits.
func (a *App) Run(ctx context.Context) error {
	if err := a.loadStateAndConfig(); err != nil {
		return err
	}

	updateCh := a.checkUpdate(a.opts.Version, a.statePath)

	activeProfile := a.getOrCreateProfile()
	if activeProfile == nil {
		return errors.New("failed to initialize profile")
	}

	selection := a.initialSelection(activeProfile.ID)

	updateVersion := a.awaitUpdate(updateCh)
	if updateVersion != "" {
		shouldUpdate, err := a.confirmUpdate(updateVersion, a.in, a.out)
		if err != nil {
			return err
		}
		if shouldUpdate {
			if installed, err := a.updateAndRestart(); installed || err != nil {
				return err
			}
		}
		updateVersion = ""
	}

	l := &launcher{
		app: a, profile: activeProfile, selection: selection,
		updateVersion: updateVersion, worktree: strings.TrimSpace(a.opts.Worktree),
	}
	return l.loop(ctx)
}

// loadVirtualKey returns the profile's virtual key from the keyring, after
// moving one found in the config file there. When the keyring cannot be read it
// returns known, and writes nothing: a key may be stored.
func (a *App) loadVirtualKey(profileID, known string) string {
	vk, err := secrets.GetVirtualKey(profileID)
	if err != nil {
		fmt.Fprintf(a.errOut, "warning: %v\n", err)
		return known
	}
	if vk == "" && a.cfgFile != nil && strings.TrimSpace(a.cfgFile.VirtualKey) != "" {
		if err := secrets.SetVirtualKey(profileID, strings.TrimSpace(a.cfgFile.VirtualKey)); err == nil {
			vk = strings.TrimSpace(a.cfgFile.VirtualKey)
			a.cfgFile.VirtualKey = ""
			if a.configPath != "" {
				if err := config.SaveConfig(a.configPath, a.cfgFile); err != nil {
					fmt.Fprintf(a.errOut, "warning: save config after key migration: %v\n", err)
				}
			}
		} else {
			fmt.Fprintf(a.errOut, "warning: %v\n", err)
		}
	}
	return vk
}

// initialSelection is what the profile's first chooser starts from.
func (a *App) initialSelection(profileID string) config.Selection {
	selection := a.state.Selections[profileID]
	if a.opts.NoResume {
		selection = config.Selection{}
	}

	// Seed defaults from config if state has no selection
	if a.cfgFile != nil {
		if selection.Harness == "" {
			selection.Harness = strings.TrimSpace(a.cfgFile.DefaultHarness)
		}
		if selection.Model == "" {
			selection.Model = strings.TrimSpace(a.cfgFile.DefaultModel)
		}
	}
	return selection
}

// awaitUpdate waits for the background update check and records what it found.
// It returns the newer version, or "" when there is none to offer.
func (a *App) awaitUpdate(updateCh <-chan *update.CheckResult) string {
	// Wait for update check to complete (up to 4s — the HTTP request has a 3s timeout).
	select {
	case result := <-updateCh:
		if result != nil {
			a.saveVersionCheck(result.LatestVersion, result.CheckedAt)
			if result.UpdateAvailable {
				return result.LatestVersion
			}
		}
	case <-time.After(4 * time.Second):
	}
	return ""
}

// saveVersionCheck caches the latest version; an empty one forces a new check.
func (a *App) saveVersionCheck(latest string, checkedAt int64) {
	a.state.LastKnownVersion = latest
	a.state.LastVersionCheck = checkedAt
	_ = config.SaveState(a.statePath, a.state) // best-effort
}

// updateAndRestart installs the latest release and re-executes it. When there is
// nothing to install it drops the cached version and returns false.
func (a *App) updateAndRestart() (bool, error) {
	installed, err := a.selfUpdate(a.out, a.opts.Version)
	if err != nil {
		return false, fmt.Errorf("update failed: %w", err)
	}
	if !installed {
		a.saveVersionCheck("", 0)
		return false, nil
	}
	// Re-exec with the updated binary.
	execPath, err := os.Executable()
	if err != nil {
		fmt.Fprintf(a.out, "Updated successfully. Please restart bifrost.\n")
		return true, nil
	}
	return true, a.reexec(execPath, os.Args, os.Environ())
}

// harnessOptions responds with available harness options with states like installed/not installed etc.
// Version detection runs concurrently across all harnesses to avoid serial subprocess waits.
func (a *App) harnessOptions() []tui.HarnessOption {
	ids := harness.IDs()
	out := make([]tui.HarnessOption, len(ids))

	var wg sync.WaitGroup
	for i, id := range ids {
		h, _ := harness.Get(id)
		out[i] = tui.HarnessOption{
			ID:                    h.ID,
			Label:                 h.Label,
			SupportsModelOverride: h.RunArgsForMod != nil || h.ModelEnv != "" || h.PreLaunch != nil,
		}
		wg.Add(1)
		go func(idx int, h harness.Harness) {
			defer wg.Done()
			out[idx].Installed = installer.IsInstalled(h)
			out[idx].Version = harness.DetectVersion(h)
		}(i, h)
	}
	wg.Wait()
	return out
}
