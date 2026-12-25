package apis

import (
	"strings"
	"testing"
)

// TestBuildEndpointErrorsDropUserInfo verifies an invalid base URL is reported
// without its user:password.
func TestBuildEndpointErrorsDropUserInfo(t *testing.T) {
	for _, baseURL := range []string{
		"canary:canary@gateway.example",
		"https://canary:canary pass@gateway.example",
		"https://canary:canary/pass@gateway.example",
	} {
		_, err := BuildEndpoint(baseURL, "/x")
		if err == nil || strings.Contains(err.Error(), "canary") || !strings.Contains(err.Error(), "gateway.example") {
			t.Errorf("BuildEndpoint(%q) error = %v, want it without user info", baseURL, err)
		}
	}
}
