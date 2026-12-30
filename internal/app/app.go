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

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/resolve"
	"github.com/maximhq/bifrost/cli/internal/runtime"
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
	// ContextName is --context or BIFROST_CONTEXT.
	ContextName string
	// BaseURL is --base-url as given, nil without the flag.
	BaseURL *string
	// Project is the project of --project-id or --project-name.
	Project config.Project
	// StatePath replaces the state file, when not empty.
	StatePath string
	// HTTPClient replaces the default transport, when not nil.
	HTTPClient *http.Client
	// Chooser and Session replace the screen and the agent process, when not
	// nil; tests outside this package set them.
	Chooser Chooser
	Session Session
}

// Chooser shows the launcher's screen until the user leaves it.
type Chooser func(tui.ChooserConfig) (tui.ChooserResult, error)

// Session runs a coding agent in the terminal.
type Session func(context.Context, io.Writer, io.Writer, runtime.LaunchSpec) error

// App is the main Bifrost CLI application. It manages configuration, state,
// and the interactive TUI loop for selecting and launching harnesses.
type App struct {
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

	statePath    string
	configPath   string
	configSource string
}

// New creates a new App instance with the given I/O streams and options.
func New(out, errOut io.Writer, opts Options) *App {
	collaborators := realCollaborators()
	if opts.Chooser != nil {
		collaborators.runChooser = opts.Chooser
	}
	if opts.Session != nil {
		collaborators.runInteractive = opts.Session
	}
	return &App{
		httpClient: opts.HTTPClient,

		out:    out,
		errOut: errOut,
		opts:   opts,

		collaborators: collaborators,
		worktree:      worktree.DefaultLocate(),
	}
}

// Run starts the interactive TUI loop. It loads config and state, then presents
// the chooser, launches the selected harness with native terminal passthrough
// and returns to the chooser when the harness exits.
func (a *App) Run(ctx context.Context) error {
	if err := a.loadStateAndConfig(); err != nil {
		return err
	}

	profile, use, gateway, err := a.selectContext()
	if err != nil {
		return err
	}
	if profile == nil {
		return errors.New("failed to initialize profile")
	}

	updateCh := a.checkUpdate(a.opts.Version, a.statePath)

	l := &launcher{
		app: a, profile: profile, use: use, selection: a.initialSelection(profile.ID),
		overrides:    overrides{gateway: gateway, model: resolve.Override(nil, "", envvar.Model), exported: true},
		updateResult: sync.OnceValue(func() *update.CheckResult { return <-updateCh }),
		worktree:     strings.TrimSpace(a.opts.Worktree),
	}
	return l.loop(ctx)
}

// loadVirtualKey returns the profile's virtual key from the keyring, after
// moving one found in the config file there. When the keyring cannot be read it
// returns known, and writes nothing: a key may be stored.
func (a *App) loadVirtualKey(use contextUse, profileID, known string) string {
	vk, err := secrets.GetVirtualKey(profileID)
	if err != nil {
		fmt.Fprintf(a.errOut, "warning: %v\n", err)
		return known
	}
	if vk == "" && use == currentContext && a.cfgFile != nil && strings.TrimSpace(a.cfgFile.VirtualKey) != "" {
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

	// Seed the agent from config if state has no selection
	if a.cfgFile != nil && selection.Harness == "" {
		selection.Harness = strings.TrimSpace(a.cfgFile.DefaultHarness)
	}
	return selection
}

// saveVersionCheck caches the latest version; an empty one forces a new check.
// It changes nothing else in state.json, which another command may have
// written since the launcher read it.
func (a *App) saveVersionCheck(latest string, checkedAt int64) {
	a.state.LastKnownVersion, a.state.LastVersionCheck = latest, checkedAt
	saved, err := config.LoadState(a.statePath)
	if err != nil {
		return // best-effort: the next launch checks again
	}
	saved.LastKnownVersion, saved.LastVersionCheck = latest, checkedAt
	_ = config.SaveState(a.statePath, saved)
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
