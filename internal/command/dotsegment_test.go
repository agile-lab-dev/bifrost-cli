package command

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// TestDotSegmentPathsSendNothing verifies raw paths and path parameters with
// dot segments fail before any request.
func TestDotSegmentPathsSendNothing(t *testing.T) {
	for _, args := range [][]string{
		{"request", "GET", "/api/%2e%2e/x"},
		{"request", "GET", "/api/..%2fx", "--stream"},
		{"api", "call", "getVirtualKey", "--param", "vk_id=.."},
		{"api", "call", "getVirtualKey", "--param", "vk_id=a/../b", "--dry-run"},
		{"virtual-keys", "get", ".."},
		{"virtual-keys", "get", "a/../b"},
	} {
		runner, _, _ := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
			t.Errorf("%v sent %s", args, request.URL)
			return jsonResponse(request, `{}`), nil
		}))
		err := runner.Run(context.Background(), args)
		if err == nil || ExitCode(err) != ExitGeneral || !strings.Contains(err.Error(), `"." and ".." segments are not allowed`) {
			t.Errorf("%v error = %v, want the dot-segment rule", args, err)
		}
	}
}

// TestPathParametersKeepSlashesAndLiteralEscapes verifies parameters that only
// look like dot segments once escaped are still sent.
func TestPathParametersKeepSlashesAndLiteralEscapes(t *testing.T) {
	for value, escaped := range map[string]string{"openai/gpt-4": "openai%2Fgpt-4", "%2e%2e": "%252e%252e"} {
		var sent []string
		runner, _, _ := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
			sent = append(sent, request.URL.EscapedPath())
			return jsonResponse(request, `{}`), nil
		}))
		for _, args := range [][]string{
			{"api", "call", "getVirtualKey", "--param", "vk_id=" + value},
			{"virtual-keys", "get", value},
		} {
			if err := runner.Run(context.Background(), args); err != nil {
				t.Fatal(err)
			}
		}
		want := "/api/governance/virtual-keys/" + escaped
		if len(sent) != 2 || sent[0] != want || sent[1] != want {
			t.Errorf("parameter %q sent %q, want %q twice", value, sent, want)
		}
	}
}
