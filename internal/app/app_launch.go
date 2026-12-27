package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/installer"
	"github.com/maximhq/bifrost/cli/internal/runtime"
	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/sessionauth"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
)

// launcher is what Run carries from one chooser to the next.
type launcher struct {
	app             *App
	profile         *config.Profile
	virtualKey      string
	selection       config.Selection
	worktree        string
	updateVersion   string
	ssoAvailability map[string]bool // by gateway URL, each asked once
}

// chooserRequest is what one request for a launch spec brings.
type chooserRequest struct {
	notify       func(runtime.TabNoticeLevel, string) // nil outside tab mode
	tabBarLine   func() string                        // nil outside tab mode
	input        io.Reader                            // nil outside tab mode
	seed         *runtime.LaunchSpec                  // the tab being edited, or nil
	message      string                               // what the chooser says first
	afterSession bool
}

// loop opens choosers and runs sessions until the user quits.
func (l *launcher) loop(ctx context.Context) error {
	a := l.app
	// Main loop — each iteration opens the chooser, gives the selected harness
	// direct access to the terminal, then returns to the chooser after exit.
	message := ""
	afterSession := false
	newTab := func(sessionCtx context.Context, notify func(runtime.TabNoticeLevel, string), tabBarLine func() string, stdinReader io.Reader, seed *runtime.LaunchSpec) (*runtime.LaunchSpec, error) {
		return l.chooseAndPrepare(ctx, sessionCtx, chooserRequest{
			notify: notify, tabBarLine: tabBarLine, input: stdinReader, seed: seed,
			message: message, afterSession: afterSession,
		})
	}

	for {
		launched := false
		var err error
		if a.opts.Tabs {
			err = a.runTabbed(ctx, a.out, a.errOut, a.opts.Version, l.updateVersion, newTab)
		} else {
			launched, err = runNativeSession(ctx, a.out, a.errOut, newTab, a.runInteractive)
		}

		if errors.Is(err, runtime.ErrUpdateRequested) {
			if installed, err := a.updateAndRestart(); installed || err != nil {
				return err
			}
			l.updateVersion = ""
			continue
		}

		if errors.Is(err, runtime.ErrQuit) {
			_, _ = io.WriteString(a.out, "\x1b[2J\x1b[H") // drop the Home screen's last frame
			return nil
		}
		if launched {
			afterSession = true
			message = ""
			if err != nil {
				message = err.Error()
			}
			continue
		}
		if err != nil {
			return err
		}

		message = ""
		afterSession = true
	}
}

// chooseAndPrepare runs the chooser TUI, handles installation flows,
// persists state, and returns a launch spec. Loops internally until
// the user picks a valid harness or quits.
func (l *launcher) chooseAndPrepare(ctx, chooserCtx context.Context, request chooserRequest) (*runtime.LaunchSpec, error) {
	a := l.app
	for {
		choice, err := a.runChooser(l.chooserConfig(chooserCtx, request))
		request.seed = nil // a seed prefills the first chooser only
		if err != nil {
			return nil, err
		}
		if choice.BackToTabs {
			return nil, runtime.ErrBackToTabs
		}
		if choice.UpdateRequested {
			return nil, runtime.ErrUpdateRequested
		}
		if choice.Quit {
			return nil, nil
		}

		if err := l.changeGateway(ctx, choice.BaseURL); err != nil {
			request.message = "Could not change gateway URL: " + err.Error()
			request.afterSession = false
			continue
		}
		l.selection.Harness = strings.TrimSpace(choice.Harness)
		l.selection.Model = strings.TrimSpace(choice.Model)
		l.virtualKey = strings.TrimSpace(choice.VirtualKey)
		l.worktree = strings.TrimSpace(choice.Worktree)

		if choice.LoginRequested || choice.LogoutRequested {
			a.persistChooserPreferences(l.profile, l.selection, l.virtualKey)
			request.message = l.signInOrOut(ctx, choice.LoginRequested)
			request.afterSession = false
			continue
		}

		h, ok := harness.Get(l.selection.Harness)
		if !ok {
			request.message = "invalid harness selected"
			request.afterSession = false
			continue
		}

		// Handle install request
		if choice.InstallHarness {
			request.message, err = a.installHarness(ctx, h)
			if err != nil {
				return nil, err
			}
			continue
		}

		spec, authErr := l.prepareLaunch(ctx, h, choice.BaseURL, request.notify)
		if authErr != nil {
			request.message = authErr.Error()
			request.afterSession = false
			continue
		}
		return spec, nil
	}
}

// chooserConfig describes the next chooser: the choices made so far, or those
// of the tab being edited.
func (l *launcher) chooserConfig(ctx context.Context, request chooserRequest) tui.ChooserConfig {
	a := l.app
	harnesses := a.harnessOptions()
	baseURL := l.profile.BaseURL
	currentVK := l.virtualKey
	currentSelection := l.selection
	currentWorktree := l.worktree
	if seed := request.seed; seed != nil {
		baseURL = seed.BaseURL
		currentVK = seed.VirtualKey
		currentSelection.Harness = seed.Harness.ID
		currentSelection.Model = seed.Model
		currentWorktree = seed.Worktree
	}
	enterpriseSSOAvailable := l.discoverSSO(ctx, baseURL)
	agentToken, agentIdentity := a.storedSession(l.profile.ID)

	a.reloadClaudeModels()
	reservedRows := 0
	if request.tabBarLine != nil {
		reservedRows = 1
	}
	return tui.ChooserConfig{
		Version:                a.opts.Version,
		Commit:                 a.opts.Commit,
		ConfigSrc:              a.configSource,
		Message:                request.message,
		UpdateVersion:          l.updateVersion,
		BaseURL:                baseURL,
		VirtualKey:             currentVK,
		EnterpriseSSOAvailable: enterpriseSSOAvailable,
		AgentSignedIn: strings.TrimSpace(agentToken) != "" &&
			strings.TrimSpace(baseURL) == strings.TrimSpace(l.profile.BaseURL),
		AgentIdentity: agentIdentity,
		Harness:       currentSelection.Harness,
		Model:         currentSelection.Model,
		Worktree:      currentWorktree,
		AfterSession:  request.afterSession,
		ReservedRows:  reservedRows,
		Harnesses:     harnesses,
		TabBarLine:    request.tabBarLine,
		ClaudeModels:  l.profile.ClaudeModels,
		SaveClaudeModel: func(role, model string) (map[string]string, error) {
			return a.saveClaudeModel(l.profile, role, model)
		},
		FetchModels: func(fetchCtx context.Context, requestedBaseURL, requestedVirtualKey string) ([]string, error) {
			return a.listModels(fetchCtx, l.profile.ID, l.profile.BaseURL, requestedBaseURL, requestedVirtualKey)
		},
		Input: request.input,
		Notify: func(message string, isError bool) {
			level := runtime.TabNoticeInfo
			if isError {
				level = runtime.TabNoticeError
			}
			if request.notify != nil {
				request.notify(level, message)
			}
		},
	}
}

// discoverSSO reports whether the gateway at baseURL offers Enterprise SSO.
func (l *launcher) discoverSSO(ctx context.Context, baseURL string) bool {
	baseURL = strings.TrimSpace(baseURL)
	if available, checked := l.ssoAvailability[baseURL]; checked {
		return available
	}
	available := l.app.enterpriseSSOAvailable(ctx, baseURL)
	l.ssoAvailability[baseURL] = available
	return available
}

// storedSession returns the profile's Enterprise SSO token and user label,
// warning about what cannot be read.
func (a *App) storedSession(profileID string) (agentToken, agentIdentity string) {
	agentToken, tokenErr := a.agentSessionStore().Get(profileID, secrets.AgentToken)
	if tokenErr != nil {
		_, _ = fmt.Fprintf(a.errOut, "warning: load Enterprise SSO session: %v\n", tokenErr)
	}
	if strings.TrimSpace(agentToken) != "" {
		identity, identityErr := sessionauth.StoredUserLabel(a.agentSessionStore(), profileID)
		if identityErr != nil {
			_, _ = fmt.Fprintf(a.errOut, "warning: load Enterprise SSO identity: %v\n", identityErr)
		} else {
			agentIdentity = identity
		}
	}
	return agentToken, agentIdentity
}

// changeGateway makes baseURL the profile's gateway. An error means the URL
// stays as it was; a failed revocation is only warned about.
func (l *launcher) changeGateway(ctx context.Context, baseURL string) error {
	previousBaseURL := strings.TrimSpace(l.profile.BaseURL)
	newBaseURL := strings.TrimSpace(baseURL)
	if newBaseURL == previousBaseURL {
		l.profile.BaseURL = newBaseURL
		return nil
	}
	// A session belongs to the origin where it was issued. Revoke it
	// against the old gateway and clear local state before persisting
	// the edited URL, so a later chooser cycle cannot reuse it.
	if logoutErr := l.app.updateProfileBaseURL(ctx, l.profile, newBaseURL); logoutErr != nil {
		var revocationErr *sessionauth.RevocationError
		if !errors.As(logoutErr, &revocationErr) {
			return logoutErr
		}
		_, _ = fmt.Fprintf(l.app.errOut, "warning: %v\n", logoutErr)
	}
	return nil
}

// signInOrOut runs the Enterprise SSO action the chooser asked for and returns
// the message for the next chooser.
func (l *launcher) signInOrOut(ctx context.Context, signIn bool) string {
	a := l.app
	if signIn {
		identity, loginErr := a.loginEnterpriseSSO(ctx, l.profile.ID, l.profile.BaseURL)
		if loginErr != nil {
			return "Enterprise SSO sign-in failed: " + loginErr.Error()
		}
		if identity != "" {
			return "Signed in with Enterprise SSO as " + identity
		}
		return "Signed in with Enterprise SSO"
	}
	if logoutErr := a.enterpriseAuthenticator(l.profile.ID, l.profile.BaseURL).Logout(ctx); logoutErr != nil {
		return logoutErr.Error()
	}
	return "Signed out of Enterprise SSO"
}

// installHarness offers to install h and returns the message for the next
// chooser. Only a failed prompt is an error.
func (a *App) installHarness(ctx context.Context, h harness.Harness) (string, error) {
	if h.InstallPkg == "" {
		msg := h.Label + " requires manual installation"
		if h.InstallURL != "" {
			msg += "; see " + h.InstallURL
		}
		return msg, nil
	}
	cmd, args := installer.InstallCommand(h)
	shouldInstall, err := a.confirmInstall(a.bootHeader, h.Label, cmd+" "+strings.Join(args, " "))
	if err != nil {
		return "", err
	}
	if !shouldInstall {
		return h.Label + " installation skipped", nil
	}
	if err := a.ensureNPM(); err != nil {
		return err.Error(), nil
	}
	fmt.Fprintf(a.out, "\nInstalling %s...\n", h.Label)
	if err := a.runInstall(ctx, a.out, a.errOut, h); err != nil {
		return err.Error(), nil
	}
	if !installer.IsInstalled(h) {
		return h.Label + " installed but binary still not in PATH", nil
	}
	return h.Label + " installed successfully", nil
}

// prepareLaunch saves the choices, attaches the MCP server and builds the spec
// for h. chosenBaseURL is the URL the chooser returned. notify is nil outside
// tab mode.
func (l *launcher) prepareLaunch(ctx context.Context, h harness.Harness, chosenBaseURL string, notify func(runtime.TabNoticeLevel, string)) (*runtime.LaunchSpec, error) {
	a := l.app
	a.persistChooserPreferences(l.profile, l.selection, l.virtualKey)

	a.attachMCP(ctx, a.out, a.errOut, h, l.profile.BaseURL, l.virtualKey)
	agentToken, tokenErr := a.agentSessionStore().Get(l.profile.ID, secrets.AgentToken)
	if tokenErr != nil {
		fmt.Fprintf(a.errOut, "warning: load Enterprise SSO session: %v\n", tokenErr)
		agentToken = ""
	}
	agentToken = launchAgentToken(agentToken, l.profile.BaseURL, chosenBaseURL)
	tokenHelperCommand, err := runtime.PrepareLaunchAuthentication(h, agentToken, l.virtualKey)
	if err != nil {
		return nil, err
	}

	profileID, baseURL, virtualKey := l.profile.ID, l.profile.BaseURL, l.virtualKey
	warnings := a.errOut
	if notify != nil {
		warnings = noticeWriter(notify) // the next frame would paint over stderr
	}
	models := ModelLookup(func() ([]byte, error) {
		return a.fetchModels(ctx, profileID, baseURL, baseURL, virtualKey)
	}, warnings)

	return &runtime.LaunchSpec{
		Harness: h, BaseURL: l.profile.BaseURL, VirtualKey: l.virtualKey, AgentToken: agentToken,
		Context: l.profile.ID, StatePath: a.statePath, TokenHelperCommand: tokenHelperCommand,
		Model: l.selection.Model, ClaudeModels: l.profile.ClaudeModels, Worktree: l.worktree,
		Models: models,
	}, nil
}
