package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/maximhq/bifrost/cli/internal/apis"
	"github.com/maximhq/bifrost/cli/internal/browserauth"
	"github.com/maximhq/bifrost/cli/internal/client"
	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/sessionauth"
)

var errUpdateRequested = errors.New("update requested")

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
// answered is false when the gateway could not be asked.
func (a *App) enterpriseSSOAvailable(ctx context.Context, baseURL string) (available, answered bool) {
	if strings.TrimSpace(baseURL) == "" {
		return false, false
	}
	checkCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	status, err := a.browserAuthClient(baseURL).CheckStatus(checkCtx)
	var refused *client.APIError
	return err == nil && status.IDPConfigured, err == nil || errors.As(err, &refused)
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
		_, _ = fmt.Fprintln(a.errOut, apis.StripUserInfo(target))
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

// listModels gives the chooser the same authentication and refresh semantics as
// non-interactive CLI inference commands.
func (l *launcher) listModels(ctx context.Context, baseURL, virtualKey string, project config.Project) ([]string, error) {
	body, err := l.fetchModels(ctx, baseURL, virtualKey, project)
	if err != nil {
		return nil, err
	}
	return apis.ParseModels(body)
}

// fetchModels returns the /v1/models response of baseURL for project.
func (l *launcher) fetchModels(ctx context.Context, baseURL, virtualKey string, project config.Project) ([]byte, error) {
	a := l.app
	credentials, err := l.credentialsFor(baseURL, virtualKey)
	if err != nil {
		return nil, err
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
		Store: a.agentSessionStore(), ProfileID: l.profile.ID, StatePath: a.statePath, Client: browserClient,
	}
	api.RefreshAgentToken = refresher.Refresh
	response, err := api.Do(ctx, client.Request{Path: "/v1/models", Headers: project.Apply(nil), Auth: client.AuthInference})
	if err != nil {
		return nil, err
	}
	return response.Body, nil
}
