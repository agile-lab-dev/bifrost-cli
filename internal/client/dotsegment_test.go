package client

import (
	"strings"
	"testing"
)

// TestBuildEndpointRejectsDotSegments verifies "." and ".." segments of the
// decoded path are refused, and lookalikes are not.
func TestBuildEndpointRejectsDotSegments(t *testing.T) {
	for _, path := range []string{
		".", "..", "/v1/./models", "/v1/../models", "/api/x/..", "/api/..?q=1",
		"/api/%2e/x", "/api/%2E%2e/x", "/api/.%2e/x", "/api/..%2f", "/api/a%2F..%2Fb",
	} {
		_, err := BuildEndpoint("https://gateway.example", path, nil)
		if err == nil || !strings.Contains(err.Error(), `"." and ".." segments are not allowed`) {
			t.Errorf("BuildEndpoint(%q) error = %v, want the dot-segment rule", path, err)
		}
	}
	for _, path := range []string{
		"/api/openai%2Fgpt-4", "/api/%252e%252e", "/api/.well-known", "/api/..x/a..b/...", "/api/x?file=../y",
	} {
		if _, err := BuildEndpoint("https://gateway.example", path, nil); err != nil {
			t.Errorf("BuildEndpoint(%q) error = %v, want accepted", path, err)
		}
	}
}
