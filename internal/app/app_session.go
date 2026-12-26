package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/maximhq/bifrost/cli/internal/apis"
	"github.com/maximhq/bifrost/cli/internal/browserauth"
	"github.com/maximhq/bifrost/cli/internal/client"
	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/runtime"
	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/sessionauth"
)

type interactiveSessionRunner func(context.Context, io.Writer, io.Writer, runtime.LaunchSpec) error

// runNativeSession opens one chooser and gives the selected harness direct PTY
// passthrough. The bool reports whether a harness was launched, allowing the
// caller to return session failures to the chooser instead of exiting Bifrost.
func runNativeSession(ctx context.Context, out, errOut io.Writer, choose runtime.NewTabFunc, run interactiveSessionRunner) (bool, error) {
	spec, err := choose(ctx, nil, nil, nil, nil)
	if err != nil {
		return false, err
	}
	if spec == nil {
		return false, runtime.ErrQuit
	}
	return true, run(ctx, out, errOut, *spec)
}

func (a *App) agentSessionStore() sessionauth.SessionStore {
	if a.sessionStore != nil {
		return a.sessionStore
	}
	return secrets.Keyring{}
}

// browserAuthClient creates the same hardened HTTP transport used by the
// non-interactive CLI before any SSO credential is sent.
func (a *App) browserAuthClient(baseURL string) *browserauth.Client {
	api := client.New(baseURL, client.Credentials{}, 30*time.Second)
	if a.httpClient != nil {
		api.HTTPClient = a.httpClient
	}
	userAgent := "bifrost-cli/" + a.opts.Version
	return &browserauth.Client{
		BaseURL: baseURL, HTTPClient: api.HTTPClient, UserAgent: userAgent,
		Version: a.opts.Version, OpenBrowser: a.openBrowser,
	}
}

// enterpriseSSOAvailable reports whether the gateway explicitly advertises
// browser-based agent authentication. Capability discovery is deliberately
// short so an unavailable Enterprise endpoint cannot stall the launch TUI.
func (a *App) enterpriseSSOAvailable(ctx context.Context, baseURL string) bool {
	if strings.TrimSpace(baseURL) == "" {
		return false
	}
	checkCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	status, err := a.browserAuthClient(baseURL).CheckStatus(checkCtx)
	return err == nil && status.IDPConfigured
}

func (a *App) enterpriseAuthenticator(profileID, baseURL string) sessionauth.Authenticator {
	return sessionauth.Authenticator{
		Store: a.agentSessionStore(), ProfileID: profileID, Client: a.browserAuthClient(baseURL),
	}
}

// loginEnterpriseSSO runs browser PKCE outside the full-screen chooser. The
// chooser is reopened after completion with the updated profile-scoped state.
// Pasting the callback is not offered here: a stdin reader left blocked after
// sign-in would swallow the chooser's keystrokes, so remote users are pointed
// at `bifrost auth login` instead.
func (a *App) loginEnterpriseSSO(ctx context.Context, profileID, baseURL string) (string, error) {
	callbackPort, err := browserauth.ParseCallbackPort(os.Getenv(envvar.CallbackPort))
	if err != nil {
		return "", fmt.Errorf("%s: %w", envvar.CallbackPort, err)
	}
	authenticator := a.enterpriseAuthenticator(profileID, baseURL)
	authenticator.Client.CallbackPort = callbackPort
	authenticator.Client.Authorization = func(target string) {
		_, _ = fmt.Fprintln(a.errOut, "Opening your browser to sign in to Bifrost...")
		_, _ = fmt.Fprintln(a.errOut, "If the browser does not open, use this URL:")
		_, _ = fmt.Fprintln(a.errOut, target)
		_, _ = fmt.Fprintln(a.errOut, "Over SSH or in a container? Run 'bifrost auth login' to paste the redirected address instead.")
		_, _ = fmt.Fprintln(a.errOut, "Waiting for authentication...")
	}
	authenticator.Client.Warning = func(err error) {
		_, _ = fmt.Fprintf(a.errOut, "Warning: %v\n", err)
	}
	response, err := authenticator.SignIn(ctx, false)
	if err != nil {
		return "", err
	}
	return sessionauth.UserLabel(response.User), nil
}

// listModels gives the chooser the same SSO-first authentication and refresh
// semantics as non-interactive CLI inference commands.
func (a *App) listModels(ctx context.Context, profileID, trustedBaseURL, baseURL, virtualKey string) ([]string, error) {
	body, err := a.fetchModels(ctx, profileID, trustedBaseURL, baseURL, virtualKey)
	if err != nil {
		return nil, err
	}
	return apis.ParseModels(body)
}

// fetchModels returns the /v1/models response of baseURL. The Enterprise SSO agent
// bearer is only attached when baseURL matches the profile's configured
// (trusted) base URL — never to an edited or typo'd URL the user has not
// confirmed, since that would leak a live credential to an arbitrary host.
func (a *App) fetchModels(ctx context.Context, profileID, trustedBaseURL, baseURL, virtualKey string) ([]byte, error) {
	store := a.agentSessionStore()
	credentials := client.Credentials{VirtualKey: virtualKey}
	if strings.TrimSpace(baseURL) == strings.TrimSpace(trustedBaseURL) {
		agentToken, err := store.Get(profileID, secrets.AgentToken)
		if err != nil {
			return nil, err
		}
		selectedID, err := store.Get(profileID, secrets.AgentVirtualKeyID)
		if err != nil {
			return nil, err
		}
		credentials.AgentToken = agentToken
		credentials.AgentVirtualKeyID = selectedID
	}
	api := client.New(baseURL, credentials, 20*time.Second)
	if a.httpClient != nil {
		api.HTTPClient = a.httpClient
	}
	api.UserAgent = "bifrost-cli/" + a.opts.Version
	browserClient := &browserauth.Client{
		BaseURL: baseURL, HTTPClient: api.HTTPClient, UserAgent: api.UserAgent, Version: a.opts.Version,
	}
	refresher := sessionauth.Refresher{
		Store: store, ProfileID: profileID, StatePath: a.statePath, Client: browserClient,
	}
	api.RefreshAgentToken = refresher.Refresh
	response, err := api.Do(ctx, client.Request{Path: "/v1/models", Auth: client.AuthInference})
	if err != nil {
		return nil, err
	}
	return response.Body, nil
}

// launchAgentToken returns the Enterprise SSO agent token to carry into a
// LaunchSpec, or empty if the launch's base URL was edited away from the
// profile's trusted origin. A launched coding agent sends every inference
// request — including this bearer token — to its configured base URL for
// the whole session, so carrying it to an edited/unvalidated URL would leak
// a live credential (CWE-522). PrepareLaunchAuthentication then naturally
// falls back to the virtual key alone when this returns empty.
func launchAgentToken(agentToken, trustedBaseURL, launchBaseURL string) string {
	if strings.TrimSpace(launchBaseURL) != strings.TrimSpace(trustedBaseURL) {
		return ""
	}
	return agentToken
}
