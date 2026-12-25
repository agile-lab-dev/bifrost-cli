// Package browserauth implements Enterprise browser SSO for the Bifrost CLI.
package browserauth

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/maximhq/bifrost/cli/internal/client"
)

const (
	// CallbackPortEnv names the environment variable that fixes the loopback
	// callback port, so it can be forwarded into a container ahead of sign-in.
	CallbackPortEnv        = "BIFROST_CALLBACK_PORT"
	clientID               = "bifrost-cli"
	callbackPath           = "/callback"
	defaultLoginWait       = 5 * time.Minute
	defaultExchangeTimeout = 30 * time.Second
	defaultShutdownTimeout = 2 * time.Second
	maxResponseBytes       = 1 << 20
)

// User is the Enterprise identity returned after browser authentication.
type User struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// TokenResponse contains the opaque agent credentials issued to the CLI.
type TokenResponse struct {
	AccessToken          string `json:"agent_access_token"`
	RefreshToken         string `json:"refresh_token"`
	ExpiresIn            int    `json:"expires_in"`
	RefreshExpiresIn     int    `json:"refresh_expires_in"`
	User                 User   `json:"user"`
	SelectedVirtualKeyID string `json:"selected_virtual_key_id"`
	ForcedVirtualKeyID   string `json:"forced_virtual_key_id"`
}

// Status describes the browser authentication capability of a gateway.
type Status struct {
	IDPConfigured         bool  `json:"idp_configured"`
	VirtualKeyAuthEnabled *bool `json:"virtual_key_auth_enabled"`
}

// Client performs the native browser authentication flow against one gateway.
type Client struct {
	BaseURL         string
	HTTPClient      *http.Client
	UserAgent       string
	Version         string
	DeviceName      string
	CallbackWait    time.Duration
	exchangeTimeout time.Duration
	shutdownTimeout time.Duration
	CallbackPort    int       // 0 lets the OS pick a free loopback port
	PastedCallback  io.Reader // optional source of pasted callback URLs
	OpenBrowser     func(string) error
	Authorization   func(string)
	Warning         func(error)
}

// CheckStatus discovers whether the gateway supports Enterprise browser SSO.
func (c *Client) CheckStatus(ctx context.Context) (Status, error) {
	var status Status
	if err := c.doJSON(ctx, http.MethodGet, "/api/agent/auth/status", nil, &status); err != nil {
		return status, err
	}
	return status, nil
}

// SignIn opens the browser and exchanges a loopback callback code using PKCE.
func (c *Client) SignIn(ctx context.Context, noBrowser bool) (TokenResponse, error) {
	var response TokenResponse
	status, err := c.CheckStatus(ctx)
	if err != nil {
		return response, fmt.Errorf("discover browser sign-in: %w", err)
	}
	if !status.IDPConfigured {
		return response, errors.New("browser SSO is not enabled on this gateway")
	}

	verifier, state, challenge, err := loginValues()
	if err != nil {
		return response, err
	}

	listener, err := c.listenForCallback(ctx)
	if err != nil {
		return response, err
	}
	defer func() { _ = listener.Close() }()
	redirectURI := "http://" + listener.Addr().String() + callbackPath
	resultChannel := make(chan callbackResult, 1)
	exchange := c.codeExchanger(ctx, verifier, redirectURI)
	server := callbackServer(state, resultChannel, exchange)
	go func() {
		_ = server.Serve(listener)
	}()
	signInDone := make(chan struct{})
	defer close(signInDone)
	if c.PastedCallback != nil {
		go c.readPastedCallbacks(signInDone, state, resultChannel, exchange)
	}
	defer c.shutdownCallbackServer(server)

	authorizeURL, err := c.authorizationURL(redirectURI, state, challenge)
	if err != nil {
		return response, err
	}
	c.presentAuthorization(authorizeURL, noBrowser)
	return c.awaitCallback(ctx, resultChannel)
}

// loginValues returns a new PKCE verifier, login state and the verifier's S256
// challenge.
func loginValues() (verifier, state, challenge string, err error) {
	verifier, err = randomValue(32)
	if err != nil {
		return "", "", "", fmt.Errorf("create PKCE verifier: %w", err)
	}
	state, err = randomValue(32)
	if err != nil {
		return "", "", "", fmt.Errorf("create login state: %w", err)
	}
	challengeBytes := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(challengeBytes[:])
	return verifier, state, challenge, nil
}

// codeExchanger returns the function that trades this sign-in's one-time code
// for a session.
func (c *Client) codeExchanger(ctx context.Context, verifier, redirectURI string) func(string) (TokenResponse, error) {
	deviceName := strings.TrimSpace(c.DeviceName)
	if deviceName == "" {
		deviceName = "Bifrost CLI"
	}
	// The loopback listener and a pasted callback race for the same one-time
	// code; only the first claimant exchanges it and reports the outcome.
	var claimed atomic.Bool
	return func(code string) (TokenResponse, error) {
		if !claimed.CompareAndSwap(false, true) {
			return TokenResponse{}, errCallbackAlreadyClaimed
		}
		payload := map[string]string{
			"code": code, "code_verifier": verifier, "redirect_uri": redirectURI,
			"platform": runtime.GOOS, "agent_version": c.Version, "device_name": deviceName,
		}
		var exchanged TokenResponse
		exchangeTimeout := c.exchangeTimeout
		if exchangeTimeout <= 0 {
			exchangeTimeout = defaultExchangeTimeout
		}
		exchangeCtx, cancelExchange := context.WithTimeout(ctx, exchangeTimeout)
		defer cancelExchange()
		if exchangeErr := c.doJSON(exchangeCtx, http.MethodPost, "/api/agent/auth/token", payload, &exchanged, code, verifier); exchangeErr != nil {
			return TokenResponse{}, fmt.Errorf("exchange browser authorization code: %w", exchangeErr)
		}
		if strings.TrimSpace(exchanged.AccessToken) == "" || strings.TrimSpace(exchanged.RefreshToken) == "" {
			return TokenResponse{}, errors.New("gateway returned an incomplete CLI session")
		}
		return exchanged, nil
	}
}

// shutdownCallbackServer lets the callback response finish, and closes the
// server if that takes too long.
func (c *Client) shutdownCallbackServer(server *http.Server) {
	shutdownTimeout := c.shutdownTimeout
	if shutdownTimeout <= 0 {
		shutdownTimeout = defaultShutdownTimeout
	}
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancelShutdown()
	if shutdownErr := server.Shutdown(shutdownCtx); shutdownErr != nil {
		_ = server.Close()
	}
}

// presentAuthorization reports the sign-in URL and, unless noBrowser, opens it.
func (c *Client) presentAuthorization(authorizeURL string, noBrowser bool) {
	if c.Authorization != nil {
		c.Authorization(authorizeURL)
	}
	if noBrowser {
		return
	}
	if err := c.Open(authorizeURL); err != nil {
		if c.Warning != nil {
			c.Warning(fmt.Errorf("could not open the browser automatically: %w", err))
		}
	}
}

// awaitCallback waits for the outcome of the sign-in.
func (c *Client) awaitCallback(ctx context.Context, results <-chan callbackResult) (TokenResponse, error) {
	wait := c.CallbackWait
	if wait <= 0 {
		wait = defaultLoginWait
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	var callback callbackResult
	select {
	case <-ctx.Done():
		return TokenResponse{}, ctx.Err()
	case <-timer.C:
		return TokenResponse{}, errors.New("timed out waiting for browser sign-in")
	case callback = <-results:
	}
	if callback.err != nil {
		return TokenResponse{}, callback.err
	}
	return callback.response, nil
}

// Refresh rotates an Enterprise agent session using its refresh token.
func (c *Client) Refresh(ctx context.Context, refreshToken string) (TokenResponse, error) {
	var response TokenResponse
	if strings.TrimSpace(refreshToken) == "" {
		return response, errors.New("no Enterprise SSO refresh token is stored")
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/agent/auth/refresh", map[string]string{"refresh_token": refreshToken}, &response, refreshToken); err != nil {
		return response, err
	}
	if strings.TrimSpace(response.AccessToken) == "" || strings.TrimSpace(response.RefreshToken) == "" {
		return response, errors.New("gateway returned an incomplete refreshed Enterprise SSO session")
	}
	return response, nil
}

// Logout revokes the supplied Enterprise agent access token.
func (c *Client) Logout(ctx context.Context, accessToken string) error {
	return c.doJSONWithToken(ctx, http.MethodPost, "/api/agent/auth/logout", nil, accessToken, nil)
}

// authorizationURL constructs the gateway URL without permitting a host override.
func (c *Client) authorizationURL(redirectURI, state, challenge string) (string, error) {
	return client.BuildEndpoint(c.BaseURL, "/api/agent/auth/authorize", url.Values{
		"client_id": {clientID}, "redirect_uri": {redirectURI}, "state": {state},
		"code_challenge": {challenge}, "code_challenge_method": {"S256"},
	})
}

// doJSON sends an unauthenticated JSON request.
func (c *Client) doJSON(ctx context.Context, method, path string, input any, output any, bodySecrets ...string) error {
	return c.doJSONWithToken(ctx, method, path, input, "", output, bodySecrets...)
}

// doJSONWithToken sends a bounded JSON request with an optional bearer token.
func (c *Client) doJSONWithToken(ctx context.Context, method, path string, input any, token string, output any, bodySecrets ...string) error {
	endpoint, err := client.BuildEndpoint(c.BaseURL, path, nil)
	if err != nil {
		return err
	}
	var body io.Reader
	if input != nil {
		encoded, marshalErr := json.Marshal(input)
		if marshalErr != nil {
			return marshalErr
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "application/json")
	if input != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if c.UserAgent != "" {
		request.Header.Set("User-Agent", c.UserAgent)
	}
	if strings.TrimSpace(token) != "" {
		request.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	}
	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	response, err := httpClient.Do(request)
	if err != nil {
		return client.TransportError(err)
	}
	defer func() { _ = response.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return err
	}
	if len(data) > maxResponseBytes {
		return errors.New("gateway authentication response is too large")
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return client.NewAPIError(request, response, data, bodySecrets...)
	}
	if output != nil && len(data) > 0 {
		if err := json.Unmarshal(data, output); err != nil {
			return fmt.Errorf("decode authentication response: %w", err)
		}
	}
	return nil
}

// randomValue returns a base64url token with the requested byte entropy.
func randomValue(length int) (string, error) {
	value := make([]byte, length)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

// Open shows target in the user's browser.
func (c *Client) Open(target string) error {
	if c.OpenBrowser != nil {
		return c.OpenBrowser(target)
	}
	return openBrowser(target)
}

// openBrowser launches the platform browser without invoking a shell.
func openBrowser(target string) error {
	var command *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		command = exec.CommandContext(context.Background(), "open", target)
	case "windows":
		command = exec.CommandContext(context.Background(), "rundll32", "url.dll,FileProtocolHandler", target)
	default:
		command = exec.CommandContext(context.Background(), "xdg-open", target)
	}
	if err := command.Start(); err != nil {
		return err
	}
	go func() { _ = command.Wait() }()
	return nil
}
