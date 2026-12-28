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
	message      string // what the chooser says first
	afterSession bool
	edits        tui.Edits // made in the last chooser and not saved
}

// loop opens choosers and runs sessions until the user quits.
func (l *launcher) loop(ctx context.Context) error {
	a := l.app
	// Main loop — each iteration opens the chooser, gives the selected harness
	// direct access to the terminal, then returns to the chooser after exit.
	var request chooserRequest
	for {
		spec, err := l.chooseAndPrepare(ctx, request)
		if errors.Is(err, errUpdateRequested) {
			if installed, err := a.updateAndRestart(); installed || err != nil {
				return err
			}
			l.updateVersion = ""
			request.message = "" // an earlier session's error is old news
			continue
		}
		if err != nil {
			return err
		}
		if spec == nil {
			_, _ = io.WriteString(a.out, "\x1b[2J\x1b[H") // drop the Home screen's last frame
			return nil
		}
		request = chooserRequest{afterSession: true}
		if err := a.runInteractive(ctx, a.out, a.errOut, *spec); err != nil {
			request.message = err.Error()
		}
	}
}

// chooseAndPrepare runs the chooser TUI until the user launches or quits. Each
// round saves the edits first, then does what the user left the chooser for.
func (l *launcher) chooseAndPrepare(ctx context.Context, request chooserRequest) (*runtime.LaunchSpec, error) {
	a := l.app
	for {
		choice, err := a.runChooser(l.chooserConfig(ctx, request))
		if err != nil {
			return nil, err
		}
		if choice.Exit == tui.ExitDiscard {
			return nil, nil
		}
		if err := l.save(ctx, choice.Edits); err != nil {
			if len(choice.Edits.Unsaved()) > 0 {
				request = chooserRequest{message: "Changes not saved: " + err.Error(), edits: choice.Edits}
				continue
			}
			_, _ = fmt.Fprintf(a.errOut, "warning: %v\n", err) // nothing of the user's is lost
		}
		request.edits = tui.Edits{}

		switch choice.Exit {
		case tui.ExitSave:
			return nil, nil
		case tui.ExitUpdate:
			return nil, errUpdateRequested
		case tui.ExitLogin, tui.ExitLogout:
			request = chooserRequest{message: l.signInOrOut(ctx, choice.Exit == tui.ExitLogin)}
			continue
		}

		h, ok := harness.Get(l.selection.Harness)
		if !ok {
			request = chooserRequest{message: "invalid harness selected"}
			continue
		}
		if choice.Exit == tui.ExitInstall {
			request.message, err = a.installHarness(ctx, h)
			if err != nil {
				return nil, err
			}
			continue
		}
		spec, authErr := l.prepareLaunch(ctx, h)
		if authErr != nil {
			request = chooserRequest{message: authErr.Error()}
			continue
		}
		return spec, nil
	}
}

// save applies and stores edits. On an error the profile and the selection stay
// as they were, so the edits still differ from them.
func (l *launcher) save(ctx context.Context, edits tui.Edits) error {
	profile, selection := *l.profile, l.selection
	if err := l.apply(ctx, edits); err != nil {
		*l.profile, l.selection = profile, selection
		return err
	}
	return nil
}

func (l *launcher) apply(ctx context.Context, edits tui.Edits) error {
	if edits.Worktree != nil {
		l.worktree = *edits.Worktree
	}
	if edits.BaseURL != nil {
		if err := l.changeGateway(ctx, *edits.BaseURL); err != nil {
			return fmt.Errorf("change gateway URL: %w", err)
		}
	}
	if edits.VirtualKey != nil {
		if err := secrets.SetVirtualKey(l.profile.ID, *edits.VirtualKey); err != nil {
			return err
		}
		l.virtualKey = *edits.VirtualKey
	}
	if edits.Harness != nil {
		l.selection.Harness = *edits.Harness
	}
	if edits.Model != nil {
		l.selection.Model = *edits.Model
	}
	return l.app.persistChooserPreferences(l.profile, l.selection, edits.ClaudeModels)
}

// chooserConfig describes the next chooser: the choices made so far.
func (l *launcher) chooserConfig(ctx context.Context, request chooserRequest) tui.ChooserConfig {
	a := l.app
	harnesses := a.harnessOptions()
	enterpriseSSOAvailable := l.discoverSSO(ctx)
	agentToken, agentIdentity := a.storedSession(l.profile.ID)

	a.reloadClaudeModels()
	l.virtualKey = a.loadVirtualKey(l.profile.ID, l.virtualKey) // it may have changed outside
	return tui.ChooserConfig{
		Version:                a.opts.Version,
		Commit:                 a.opts.Commit,
		ConfigSrc:              a.configSource,
		Message:                request.message,
		UpdateVersion:          l.updateVersion,
		BaseURL:                l.profile.BaseURL,
		VirtualKey:             l.virtualKey,
		EnterpriseSSOAvailable: enterpriseSSOAvailable,
		AgentSignedIn:          strings.TrimSpace(agentToken) != "",
		AgentIdentity:          agentIdentity,
		Harness:                l.selection.Harness,
		Model:                  l.selection.Model,
		Worktree:               l.worktree,
		AfterSession:           request.afterSession,
		Harnesses:              harnesses,
		ClaudeModels:           l.profile.ClaudeModels,
		Edits:                  request.edits,
		OpenBrowser:            a.browserAuthClient(l.profile.BaseURL).Open,
		FetchModels: func(fetchCtx context.Context, requestedBaseURL, requestedVirtualKey string) ([]string, error) {
			return a.listModels(fetchCtx, l.profile.ID, l.profile.BaseURL, requestedBaseURL, requestedVirtualKey)
		},
	}
}

// discoverSSO reports whether the profile's gateway offers Enterprise SSO.
func (l *launcher) discoverSSO(ctx context.Context) bool {
	baseURL := strings.TrimSpace(l.profile.BaseURL)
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

// prepareLaunch attaches the MCP server and builds the spec for h.
func (l *launcher) prepareLaunch(ctx context.Context, h harness.Harness) (*runtime.LaunchSpec, error) {
	a := l.app
	a.attachMCP(ctx, a.out, a.errOut, h, l.profile.BaseURL, l.virtualKey)
	agentToken, tokenErr := a.agentSessionStore().Get(l.profile.ID, secrets.AgentToken)
	if tokenErr != nil {
		fmt.Fprintf(a.errOut, "warning: load Enterprise SSO session: %v\n", tokenErr)
		agentToken = ""
	}
	tokenHelperCommand, err := runtime.PrepareLaunchAuthentication(h, agentToken, l.virtualKey)
	if err != nil {
		return nil, err
	}

	models := ModelLookup(func() ([]byte, error) {
		return a.fetchModels(ctx, l.profile.ID, l.profile.BaseURL, l.profile.BaseURL, l.virtualKey)
	}, a.errOut)

	return &runtime.LaunchSpec{
		Harness: h, BaseURL: l.profile.BaseURL, VirtualKey: l.virtualKey, AgentToken: agentToken,
		Context: l.profile.ID, StatePath: a.statePath, TokenHelperCommand: tokenHelperCommand,
		Model: l.selection.Model, ClaudeModels: l.profile.ClaudeModels, Worktree: l.worktree,
		Models: models,
	}, nil
}
