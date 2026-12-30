package command

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	fake := userScope(home)
	runner.runClaude = func(cmd *exec.Cmd) ([]byte, error) {
		calls = append(calls, strings.Join(cmd.Args[1:3], " "))
		return fake(cmd)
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

// userScope fakes `claude mcp` for the user scope, in the configuration
// directory that the command runs with.
func userScope(home string) mcp.Run {
	return func(cmd *exec.Cmd) ([]byte, error) {
		dir := home
		for _, entry := range cmd.Environ() {
			if value, ok := strings.CutPrefix(entry, "CLAUDE_CONFIG_DIR="); ok && value != "" {
				dir = value
			}
		}
		body := `{}`
		if cmd.Args[2] == "add-json" {
			body = `{"mcpServers":{"bifrost":` + cmd.Args[len(cmd.Args)-1] + `}}`
		}
		return nil, os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(body), 0o600)
	}
}

func mcpFixture(t *testing.T) (*Runner, *bytes.Buffer, string) {
	t.Helper()
	if mcp.Managed() {
		t.Skip("this machine has a managed-mcp.json")
	}
	home := t.TempDir()
	testenv.SetHome(t, home)
	runner, out, store := newTestRunner(t, nil)
	store["test:virtual-key"] = "sk-bf-test"
	store["other:virtual-key"] = "sk-bf-other"
	runner.runClaude = userScope(home)
	return runner, out, home
}

func readServer(t *testing.T, dir string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(dir, ".claude.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestUnconfigureSaysItKeptAChangedMCPServer(t *testing.T) {
	runner, out, home := mcpFixture(t)
	runOK(t, runner, "configure", "claude")
	changed := `{"mcpServers":{"bifrost":{"type":"http","url":"https://mine.example/mcp"}}}`
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	runOK(t, runner, "unconfigure", "claude")
	if want := "MCP: kept your user-scope server 'bifrost', because it changed since configure.\n"; !strings.Contains(out.String(), want) {
		t.Errorf("output = %q, want %q", out, want)
	}
	if readServer(t, home) != changed {
		t.Error("the changed server was not kept")
	}
}

func TestUnconfigureRemovesTheServerFromTheConfiguredDirectory(t *testing.T) {
	runner, _, home := mcpFixture(t)
	configured := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", configured)
	runOK(t, runner, "configure", "claude")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	runOK(t, runner, "unconfigure", "claude")
	if got := readServer(t, configured); got != `{}` {
		t.Errorf("configured directory = %s", got)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude.json")); err == nil {
		t.Error("the default directory was touched")
	}
}

func TestUnconfigureSaysWhichContextLostTheMCPServer(t *testing.T) {
	runner, out, _ := mcpFixture(t)
	runOK(t, runner, "context", "add", "other", "--base-url", "https://other.example")
	runOK(t, runner, "--context=test", "configure", "claude")
	runOK(t, runner, "--context=other", "configure", "claude")
	out.Reset()
	runOK(t, runner, "--context=other", "unconfigure", "claude")
	if want := "MCP: context \"test\" is still configured; run 'bifrost --context test configure claude' to restore its MCP server.\n"; !strings.Contains(out.String(), want) {
		t.Errorf("output = %q, want %q", out, want)
	}
}

func TestUnconfigureNamesOnlyContextsOfTheSameDirectory(t *testing.T) {
	runner, out, _ := mcpFixture(t)
	runOK(t, runner, "context", "add", "other", "--base-url", "https://other.example")
	kept, removed := t.TempDir(), t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", kept)
	runOK(t, runner, "--context=test", "configure", "claude")
	before := readServer(t, kept)
	t.Setenv("CLAUDE_CONFIG_DIR", removed)
	runOK(t, runner, "--context=other", "configure", "claude")
	out.Reset()
	runOK(t, runner, "--context=other", "unconfigure", "claude")
	if strings.Contains(out.String(), "still configured") {
		t.Errorf("output = %q", out)
	}
	if got := readServer(t, removed); got != `{}` {
		t.Errorf("unconfigured directory = %s, want no server", got)
	}
	if got := readServer(t, kept); got != before || !strings.Contains(got, "bifrost") {
		t.Errorf("other directory = %s, want %s", got, before)
	}
}

func TestUnconfigureRecoveryCommandNamesTheConfiguredDirectory(t *testing.T) {
	runner, _, _ := mcpFixture(t)
	stderr := &bytes.Buffer{}
	runner.ErrOut = stderr
	configured := filepath.Join(t.TempDir(), "it's here")
	if err := os.Mkdir(configured, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", configured)
	runOK(t, runner, "configure", "claude")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	runner.runClaude = func(*exec.Cmd) ([]byte, error) { return nil, errors.New("exit status 1") }
	runOK(t, runner, "unconfigure", "claude")
	want := "CLAUDE_CONFIG_DIR='" + strings.ReplaceAll(configured, "'", `'\''`) + "' claude mcp remove -s user bifrost"
	if runtime.GOOS == "windows" {
		want = "$env:CLAUDE_CONFIG_DIR='" + strings.ReplaceAll(configured, "'", "''") + "'; claude mcp remove -s user bifrost"
	}
	if !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
}
