package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/installer"
	"github.com/maximhq/bifrost/cli/internal/resolve"
	"github.com/maximhq/bifrost/cli/internal/runtime"
	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/sessionauth"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
	"github.com/maximhq/bifrost/cli/internal/update"
	"github.com/maximhq/bifrost/cli/internal/worktree"
)

// launcher is what Run carries from one chooser to the next.
type launcher struct {
	app        *App
	profile    *config.Profile
	use        contextUse
	overrides  overrides
	virtualKey string           // the stored key
	selection  config.Selection // the agent
	// updateResult waits for the update check; update is its answer, once there.
	updateResult func() *update.CheckResult
	update       atomic.Pointer[update.CheckResult]
	// worktree is the chosen worktree name; it lasts until the launcher closes
	// and is never saved.
	worktree        string
	worktreeBase    string
	ssoAvailability sync.Map // bool by gateway URL, each asked once
	versions        sync.Map // string by harness ID, the last one detected
}

// chooserRequest is what one request for a launch spec brings.
type chooserRequest struct {
	message      string // what the chooser says first
	failure      string // an error it shows in red
	afterSession bool
	edits        tui.Edits // made in the last chooser and not saved
	// worktreeScreen is the screen a failed worktree flow reopens on.
	worktreeScreen tui.WorktreeScreen
	// worktreeFallback is the local base offered for one that was not fetched.
	worktreeFallback string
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
			// There was nothing to install: stop offering it.
			l.updateResult = func() *update.CheckResult { return nil }
			l.update.Store(nil)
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
		choice, err := a.runChooser(l.chooserConfig(request))
		l.recordUpdate()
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
		request.worktreeScreen, request.worktreeFallback = tui.WorktreeScreenNone, "" // shown once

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
		// A saved selection can name an agent that is gone: Start offers it too.
		if choice.Exit == tui.ExitInstall || !installer.IsInstalled(h) {
			request.message, err = a.installHarness(ctx, h)
			if err != nil {
				return nil, err
			}
			continue
		}
		if err := harness.ValidateProject(h.ID, a.opts.Project); err != nil {
			request = chooserRequest{message: err.Error()}
			continue
		}
		// The Start half of the worktree flow runs after the gateway check,
		// so a rejected credential creates nothing, nor does one the agent
		// cannot use.
		if l.worktree != "" {
			credentials := l.credentials()
			virtualKey, agentToken := credentials.Launch()
			if err := runtime.CheckLaunchAuthentication(h, agentToken, virtualKey); err != nil {
				request = chooserRequest{message: err.Error()}
				continue
			}
		}
		dir, flowErr := l.resolveWorktree()
		if flowErr != nil {
			request = chooserRequest{failure: flowErr.Error(), worktreeScreen: flowErr.screen, worktreeFallback: flowErr.fallback}
			continue
		}
		spec, authErr := l.prepareLaunch(ctx, h, dir)
		if authErr != nil {
			request = chooserRequest{message: authErr.Error()}
			continue
		}
		return spec, nil
	}
}

// worktreeFlow is the flow the chooser sends its keys through, or nil outside
// a git repository.
func (l *launcher) worktreeFlow() *tui.WorktreeFlow {
	locate := l.app.worktree
	if locate.Existing == nil {
		return nil
	}
	return &tui.WorktreeFlow{
		List: func() ([]tui.WorktreeOption, error) {
			list, err := worktree.List()
			if err != nil {
				return nil, err
			}
			root, _ := worktree.Root()
			options := make([]tui.WorktreeOption, 0, len(list))
			for i, item := range list {
				options = append(options, tui.WorktreeOption{
					Name: item.Branch, Path: item.Path, Current: sameDir(item.Path, root),
					Main: i == 0, // git lists it first
				})
			}
			return options, nil
		},
		Known: func(name string) (bool, error) {
			_, exists, err := locate.Existing(name)
			if err != nil || exists {
				return exists, err
			}
			return locate.Known(name)
		},
		DefaultBase: locate.DefaultBase,
		Bases:       locate.Bases,
		Remove:      worktree.Remove,
	}
}

// sameDir reports whether a and b are one directory, however each is spelled.
func sameDir(a, b string) bool {
	left, leftErr := os.Stat(a)
	right, rightErr := os.Stat(b)
	return leftErr == nil && rightErr == nil && os.SameFile(left, right)
}

// worktreeError is a failed worktree flow: the message, and the screen the
// chooser reopens on.
type worktreeError struct {
	err      error
	screen   tui.WorktreeScreen
	fallback string // the local base offered for one that was not fetched
}

// Error is the message the chooser shows.
func (e *worktreeError) Error() string { return e.err.Error() }

// resolveWorktree is the Start half of the flow: the chosen worktree is
// reused, or a new one is created from the base. It returns the directory the
// agent runs in, or "" for the current directory.
func (l *launcher) resolveWorktree() (string, *worktreeError) {
	a := l.app
	name := strings.TrimSpace(l.worktree)
	if name == "" {
		return "", nil
	}
	if a.worktree.Existing == nil {
		return "", &worktreeError{err: errors.New("worktrees are not available here"), screen: tui.WorktreeScreenList}
	}
	path, exists, existsErr := a.worktree.Existing(name)
	if existsErr != nil {
		return "", &worktreeError{err: existsErr, screen: tui.WorktreeScreenList}
	}
	// The flow's Start half, which the create walks, adds .worktrees/ to the
	// git exclude when it is not ignored yet.
	if exists {
		l.worktreeBase = ""
		return path, nil
	}
	_, _ = fmt.Fprintln(a.errOut, "Creating the worktree...") // a fetch takes a while
	path, err := a.worktree.Create(name, l.worktreeBase)
	if err != nil {
		return "", createError(err)
	}
	l.worktreeBase = "" // the branch exists now
	return path, nil
}

// createError is a failed create, with the screen the flow table gives it. An
// unfetched base offers its local counterpart.
func createError(err error) *worktreeError {
	var unfetched *worktree.UnfetchedBase
	switch {
	case errors.As(err, &unfetched):
		return &worktreeError{err: err, screen: tui.WorktreeScreenBase, fallback: unfetched.Local}
	case errors.Is(err, worktree.ErrInvalidName):
		return &worktreeError{err: err, screen: tui.WorktreeScreenName}
	}
	return &worktreeError{err: err, screen: tui.WorktreeScreenNone}
}

// save applies and stores edits. On an error the profile and the selection stay
// as they were, so the edits still differ from them.
func (l *launcher) save(ctx context.Context, edits tui.Edits) error {
	profile, selection, over := *l.profile, l.selection, l.overrides
	if err := l.apply(ctx, edits); err != nil {
		*l.profile, l.selection, l.overrides = profile, selection, over
		return err
	}
	return nil
}

func (l *launcher) apply(ctx context.Context, edits tui.Edits) error {
	if edits.BaseURL != nil {
		if err := l.changeGateway(ctx, *edits.BaseURL); err != nil {
			return fmt.Errorf("change gateway URL: %w", err)
		}
		l.overrides.gateway = resolve.Value{}
	}
	if edits.VirtualKey != nil {
		if err := secrets.SetVirtualKey(l.profile.ID, *edits.VirtualKey); err != nil {
			return err
		}
		l.virtualKey = *edits.VirtualKey
		l.overrides.exported = false
	}
	if edits.Harness != nil {
		l.selection.Harness = *edits.Harness
	}
	if edits.Model != nil {
		l.overrides.model = resolve.Value{}
	}
	if edits.Worktree != nil {
		l.worktree = *edits.Worktree
	}
	if edits.WorktreeBase != nil {
		l.worktreeBase = *edits.WorktreeBase
	}
	if l.worktree == "" {
		l.worktreeBase = ""
	}
	if l.use == noContext {
		applyProfileEdits(l.profile, edits)
		return nil
	}
	if edits.BaseURL == nil && edits.VirtualKey == nil && edits.Harness == nil && edits.Model == nil && len(edits.ClaudeModels) == 0 {
		return nil
	}
	return l.app.persistChooserPreferences(l.use, l.profile, l.selection, edits)
}

// chooserConfig describes the next chooser: the values in effect.
func (l *launcher) chooserConfig(request chooserRequest) tui.ChooserConfig {
	a := l.app
	a.reloadProfiles()
	if l.use != noContext {
		l.virtualKey = a.loadVirtualKey(l.use, l.profile.ID, l.virtualKey) // it may have changed outside
	}
	agentToken, agentIdentity := l.session()
	baseURL := l.gatewayURL()
	return tui.ChooserConfig{
		Version:       a.opts.Version,
		Commit:        a.opts.Commit,
		ConfigSrc:     a.configSource,
		Message:       request.message,
		Failure:       request.failure,
		UpdateVersion: l.availableUpdate(),
		AwaitUpdate:   l.awaitUpdate,
		Saved: tui.Selection{
			BaseURL: baseURL, VirtualKey: l.virtualKeyInEffect(), Harness: l.selection.Harness,
			Model: l.model(), ClaudeModels: l.profile.ClaudeModels, Worktree: l.worktree,
			WorktreeBase: l.worktreeBase,
		},
		Sources:                l.sources(),
		SavesNothing:           l.use == noContext,
		EnterpriseSSOAvailable: l.knownSSO(baseURL),
		AgentSignedIn:          strings.TrimSpace(agentToken) != "",
		AgentIdentity:          agentIdentity,
		AfterSession:           request.afterSession,
		Harnesses:              l.harnessOptions(),
		DetectVersions:         l.detectVersions,
		Edits:                  request.edits,
		Worktree:               l.worktreeFlow(),
		WorktreeFallback:       request.worktreeFallback,
		WorktreeScreen:         request.worktreeScreen,
		OpenBrowser:            a.browserAuthClient(baseURL).Open,
		FetchModels:            l.listModels,
		CheckGateway:           l.checkGateway,
	}
}

// discoverSSO reports whether baseURL offers Enterprise SSO.
func (l *launcher) discoverSSO(ctx context.Context, baseURL string) bool {
	baseURL = strings.TrimSpace(baseURL)
	if available, checked := l.ssoAvailability.Load(baseURL); checked {
		return available.(bool)
	}
	available := l.app.enterpriseSSOAvailable(ctx, baseURL)
	l.ssoAvailability.Store(baseURL, available)
	return available
}

// session returns the Enterprise SSO token in effect and the stored user label,
// warning about what cannot be read.
func (l *launcher) session() (agentToken, agentIdentity string) {
	agentToken, err := l.sessionSecret(l.overrides.exported, secrets.AgentToken, envvar.AgentToken)
	if err != nil {
		_, _ = fmt.Fprintf(l.app.errOut, "warning: %v\n", err)
		return "", ""
	}
	if strings.TrimSpace(agentToken) == "" || l.exportedValue(envvar.AgentToken) != "" {
		return agentToken, ""
	}
	identity, err := sessionauth.StoredUserLabel(l.app.agentSessionStore(), l.profile.ID)
	if err != nil {
		_, _ = fmt.Fprintf(l.app.errOut, "warning: load Enterprise SSO identity: %v\n", err)
		return agentToken, ""
	}
	return agentToken, identity
}

// changeGateway makes baseURL the profile's gateway. An error means the URL
// stays as it was; a failed revocation is only warned about.
func (l *launcher) changeGateway(ctx context.Context, baseURL string) error {
	if l.use == noContext {
		l.profile.BaseURL = baseURL // no session to revoke
		return nil
	}
	// A session belongs to the origin where it was issued. Revoke it
	// against the old gateway and clear local state before persisting
	// the edited URL, so a later chooser cycle cannot reuse it.
	if logoutErr := l.app.updateProfileBaseURL(ctx, l.profile, baseURL); logoutErr != nil {
		var revocationErr *sessionauth.RevocationError
		if !errors.As(logoutErr, &revocationErr) {
			return logoutErr
		}
		_, _ = fmt.Fprintf(l.app.errOut, "warning: %v\n", logoutErr)
	}
	return nil
}

// signInOrOut runs the Enterprise SSO action the chooser asked for and returns
// the message for the next chooser. Afterwards the exported credentials no
// longer apply.
func (l *launcher) signInOrOut(ctx context.Context, signIn bool) string {
	a := l.app
	if signIn {
		identity, loginErr := a.loginEnterpriseSSO(ctx, l.profile.ID, l.gatewayURL())
		if loginErr != nil {
			return "Enterprise SSO sign-in failed: " + loginErr.Error()
		}
		l.overrides.exported = false
		if identity != "" {
			return "Signed in with Enterprise SSO as " + identity
		}
		return "Signed in with Enterprise SSO"
	}
	if logoutErr := a.enterpriseAuthenticator(l.profile.ID, l.gatewayURL()).Logout(ctx); logoutErr != nil {
		return logoutErr.Error()
	}
	l.overrides.exported = false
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
	shouldInstall, err := a.confirmInstall(h.Label, cmd+" "+strings.Join(args, " "))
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

// prepareLaunch prepares the MCP server for dir, the worktree the agent runs
// in, and builds the spec for h.
func (l *launcher) prepareLaunch(ctx context.Context, h harness.Harness, dir string) (*runtime.LaunchSpec, error) {
	a := l.app
	baseURL := l.gatewayURL()
	credentials := l.credentials()
	virtualKey, agentToken := credentials.Launch()
	passMCP := a.attachMCP(ctx, a.out, a.errOut, h, baseURL, virtualKey, dir)
	if err := runtime.CheckLaunchAuthentication(h, agentToken, virtualKey); err != nil {
		return nil, err
	}

	models := ModelLookup(func() ([]byte, error) {
		return l.fetchModels(ctx, baseURL, l.virtualKeyInEffect())
	}, a.errOut)

	return &runtime.LaunchSpec{
		MCP:     passMCP,
		Harness: h, BaseURL: baseURL, VirtualKey: virtualKey, AgentToken: agentToken,
		Context: l.profile.ID, StatePath: a.statePath,
		Model: l.model(), ClaudeModels: l.profile.ClaudeModels, Project: a.opts.Project,
		Dir: dir, Models: models,
	}, nil
}
