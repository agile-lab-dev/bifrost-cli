package command

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/envvar"
)

// exportedKeyFixture has a stored SSO session and an exported virtual key.
func exportedKeyFixture(t *testing.T, status int) (*Runner, *bytes.Buffer, *[]*http.Request) {
	t.Helper()
	requests := &[]*http.Request{}
	runner, out, store := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		*requests = append(*requests, request)
		response := jsonResponse(request, `{"data":[]}`)
		if request.URL.Path == "/v1/models" || request.URL.Path == "/v1/chat/completions" {
			response.StatusCode = status
		}
		return response, nil
	}))
	store["test:agent-token"] = "ck-bf-agent-old"
	store["test:agent-refresh-token"] = "refresh"
	store["test:agent-virtual-key-id"] = "vk-1"
	t.Setenv(envvar.VirtualKey, "sk-bf-env")
	return runner, out, requests
}

// AC-9: the exported key is sent alone, and a rejection refreshes nothing.
func TestExportedVirtualKeyBeatsTheStoredSession(t *testing.T) {
	for _, args := range [][]string{
		{"chat", "p/m", "--message", "hi"},
		{"infer", "embeddings", "--body", "{}"},
		{"request", "GET", "/v1/models"},
		{"chat", "p/m", "--message", "hi", "--stream"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			status := http.StatusOK
			if args[0] != "infer" {
				status = http.StatusUnauthorized
			}
			runner, _, requests := exportedKeyFixture(t, status)
			_ = runner.Run(context.Background(), args)
			if len(*requests) != 1 {
				t.Fatalf("requests = %d, want 1", len(*requests))
			}
			header := (*requests)[0].Header
			if header.Get("x-bf-vk") != "sk-bf-env" || header.Get("Authorization") != "" || header.Get("x-bf-agent-vk-id") != "" {
				t.Errorf("headers = %v", header)
			}
		})
	}
}

// AC-9 and AC-10: which credential print-token prints.
func TestPrintTokenCredentialOrder(t *testing.T) {
	for _, test := range []struct {
		name, agentEnv string
		args           []string
		want           string
	}{
		{name: "helper", args: []string{"--allow-virtual-key"}, want: "sk-bf-env\n"},
		{name: "helper headers", args: []string{"--allow-virtual-key", "--format", "headers"}, want: `{"Authorization":"Bearer sk-bf-env"}` + "\n"},
		{name: "desktop", args: []string{"--allow-virtual-key", "--format", "claude-desktop"}, want: `{"headers":{},"token":"sk-bf-env"}` + "\n"},
		{name: "SSO only", want: "ck-bf-agent-old\n"},
		{name: "both exported", agentEnv: "ck-bf-agent-env", args: []string{"--allow-virtual-key"}, want: "ck-bf-agent-env\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			runner, out, requests := exportedKeyFixture(t, http.StatusOK)
			t.Setenv(envvar.AgentToken, test.agentEnv)
			runOK(t, runner, append([]string{"auth", "print-token"}, test.args...)...)
			if out.String() != test.want {
				t.Errorf("stdout = %q, want %q", out, test.want)
			}
			for _, request := range *requests {
				if request.Header.Get("x-bf-vk") != "" {
					t.Error("the SSO session was checked with the virtual key")
				}
			}
		})
	}
}

// AC-9: status names the key and still reports the session.
func TestAuthStatusReportsTheExportedKey(t *testing.T) {
	runner, out, _ := exportedKeyFixture(t, http.StatusOK)
	runOK(t, runner, "auth", "status", "--output", "json")
	var status map[string]any
	if err := json.Unmarshal(out.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if status["inference_credential_type"] != "virtual-key" || status["has_enterprise_sso_session"] != true {
		t.Errorf("status = %v", status)
	}
}
