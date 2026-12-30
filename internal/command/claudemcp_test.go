package command

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/mcp"
	"github.com/maximhq/bifrost/cli/internal/testenv"
)

func TestConfigureClaudeAddsAndRemovesTheUserMCPServer(t *testing.T) {
	if mcp.Managed() {
		t.Skip("this machine has a managed-mcp.json")
	}
	home := t.TempDir()
	testenv.SetHome(t, home)
	runner, out, store := newTestRunner(t, nil)
	store["test:virtual-key"] = "sk-bf-test"
	saved := filepath.Join(home, ".claude.json")
	var calls []string
	// The fake keeps the entry where Claude Code would.
	runner.runClaude = func(cmd *exec.Cmd) ([]byte, error) {
		calls = append(calls, strings.Join(cmd.Args[1:3], " "))
		body := `{}`
		if cmd.Args[2] == "add-json" {
			body = `{"mcpServers":{"bifrost":` + cmd.Args[len(cmd.Args)-1] + `}}`
		}
		return nil, os.WriteFile(saved, []byte(body), 0o600)
	}

	runOK(t, runner, "configure", "claude")
	body, err := os.ReadFile(saved)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Servers map[string]mcp.Server `json:"mcpServers"`
	}
	if err := json.Unmarshal(body, &config); err != nil {
		t.Fatal(err)
	}
	server := config.Servers[mcp.Name]
	if server.URL != "https://gateway.example/mcp" {
		t.Errorf("url = %q", server.URL)
	}
	helper := testenv.Script(t, server.HeadersHelper)
	for _, want := range []string{"--format=headers", "--context=test"} {
		if !strings.Contains(helper, want) {
			t.Errorf("headersHelper %q has no %s", helper, want)
		}
	}
	// The decoded helper too: an encoded one would hide the key.
	if strings.Contains(string(body)+helper+out.String(), "sk-bf-test") {
		t.Error("the key was saved or printed")
	}
	runOK(t, runner, "configure", "claude")
	if err := runner.Run(context.Background(), []string{"unconfigure", "claude"}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"mcp add-json", "mcp remove"}; !slices.Equal(calls, want) {
		t.Errorf("claude ran %q, want %q", calls, want)
	}
}

func TestPrintTokenAsHeaders(t *testing.T) {
	for name, test := range map[string]struct {
		secrets map[string]string
		want    string
	}{
		"virtual key": {
			map[string]string{"test:virtual-key": "sk-bf-test", "test:agent-virtual-key-id": "vk-1"},
			`{"Authorization":"Bearer sk-bf-test"}` + "\n",
		},
		"SSO with a selected key": {
			map[string]string{"test:agent-token": "ck-bf-agent", "test:agent-virtual-key-id": "vk-1"},
			`{"Authorization":"Bearer ck-bf-agent","x-bf-agent-vk-id":"vk-1"}` + "\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			runner, out, store := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
				return jsonResponse(request, `{"data":[]}`), nil
			}))
			for account, value := range test.secrets {
				store[account] = value
			}
			runOK(t, runner, "auth", "print-token", "--allow-virtual-key", "--format=headers")
			if out.String() != test.want {
				t.Errorf("stdout = %q, want %q", out, test.want)
			}
		})
	}
}
