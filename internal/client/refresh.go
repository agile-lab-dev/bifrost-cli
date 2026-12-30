package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/secrets"
)

var agentPolicyRejectionMarkers = []string{"virtual_key_not_found", "virtual_key_required"}

// shouldRefreshAgent reports whether a failed request used a refreshable agent token.
func (c *Client) shouldRefreshAgent(input Request, err error, usedAgentToken string) bool {
	if c.RefreshAgentToken == nil || !strings.HasPrefix(usedAgentToken, secrets.AgentAccessTokenPrefix) {
		return false
	}
	mode := ResolveAuthMode(input.Auth, input.Path)
	if input.Headers.Get("Authorization") != "" || (mode == AuthInference && input.Headers.Get("x-bf-vk") != "") {
		return false
	}
	// A request sent with the virtual key says nothing about the session.
	if kind, _ := c.CredentialsSnapshot().Inference(); mode == AuthInference && kind == VirtualKeyCredential {
		return false
	}
	var apiErr *APIError
	if (mode != AuthInference && mode != AuthAgent) || !errors.As(err, &apiErr) {
		return false
	}
	if mode == AuthAgent {
		return apiErr.StatusCode == http.StatusUnauthorized || apiErr.Header.Get(agentAuthRejectedHeader) != ""
	}
	return isAgentTokenRejection(apiErr)
}

// isAgentTokenRejection distinguishes a stale bearer from virtual-key policy failures.
func isAgentTokenRejection(apiErr *APIError) bool {
	if apiErr == nil || (apiErr.StatusCode != http.StatusUnauthorized && apiErr.StatusCode != http.StatusForbidden) {
		return false
	}
	if apiErr.Header.Get(agentAuthRejectedHeader) != "" {
		return true
	}
	// Current gateways mark rejected agent credentials explicitly. Preserve a
	// bare-401 fallback for older gateways, but never rotate a refresh token for
	// an unmarked 403 because it may be a model, budget, or application policy.
	if apiErr.StatusCode == http.StatusForbidden {
		return false
	}
	body := strings.ToLower(apiErr.Body)
	for _, marker := range agentPolicyRejectionMarkers {
		if strings.Contains(body, marker) {
			return false
		}
	}
	return true
}

// refreshRejectedAgent performs the common one-shot authentication recovery
// used by buffered and streaming requests. usedAgentToken is the token the
// failed request actually carried, captured before the request was sent, so
// a rejection processed after a concurrent request has already rotated the
// token is not mistaken for a fresh one that still needs refreshing.
func (c *Client) refreshRejectedAgent(ctx context.Context, input Request, requestErr error, usedAgentToken string) (bool, error) {
	if !c.shouldRefreshAgent(input, requestErr, usedAgentToken) {
		return false, nil
	}
	if _, err := c.RefreshAgent(ctx, usedAgentToken); err != nil {
		return false, fmt.Errorf("refresh Enterprise SSO session: %w", err)
	}
	return true, nil
}

// RefreshAgent serializes token rotation and reuses a token refreshed by another request.
func (c *Client) RefreshAgent(ctx context.Context, staleToken string) (string, error) {
	c.refreshMu.Lock()
	defer c.refreshMu.Unlock()
	if c.RefreshAgentToken == nil {
		return "", errors.New("token refresh is unavailable")
	}
	if current := strings.TrimSpace(c.CredentialsSnapshot().AgentToken); current != "" && current != staleToken {
		return current, nil
	}
	refreshed, err := c.RefreshAgentToken(ctx, staleToken)
	if err != nil {
		return "", err
	}
	refreshed = strings.TrimSpace(refreshed)
	if refreshed == "" {
		return "", errors.New("token refresh returned an empty access token")
	}
	c.SetAgentToken(refreshed)
	return refreshed, nil
}
