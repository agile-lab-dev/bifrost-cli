package command

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/testenv"
)

func runOK(t *testing.T, runner *Runner, args ...string) {
	t.Helper()
	if err := runner.Run(context.Background(), args); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
}

func modelListTransport(err error) testRoundTripFunc {
	return func(request *http.Request) (*http.Response, error) {
		if err != nil {
			return nil, err
		}
		return jsonResponse(request, `{"data":[{"id":"p/known"}]}`), nil
	}
}

func TestContextModelCommands(t *testing.T) {
	runner, out, _ := newTestRunner(t, modelListTransport(nil))
	errOut := runner.ErrOut.(*bytes.Buffer)
	runOK(t, runner, "context", "set-model", "opus", "p/known")
	if errOut.Len() != 0 {
		t.Fatalf("unexpected warning %q", errOut)
	}
	runOK(t, runner, "context", "set-model", "auto_mode", "p/other")
	if !strings.Contains(errOut.String(), "does not list") {
		t.Fatalf("stderr = %q", errOut)
	}
	errOut.Reset()
	runOK(t, runner, "context", "set-model", "sonnet", "p/known[1m]")
	if errOut.Len() != 0 {
		t.Fatalf("unexpected warning %q", errOut)
	}
	runOK(t, runner, "context", "unset-model", "sonnet")
	out.Reset()
	runOK(t, runner, "--output", "json", "context", "models")
	var shown map[string]string
	if err := json.Unmarshal(out.Bytes(), &shown); err != nil {
		t.Fatal(err)
	}
	if shown["opus"] != "p/known" || shown["auto_mode"] != "p/other" || shown["context"] != "test" || len(shown) != 8 {
		t.Fatalf("models = %v", shown)
	}
	runOK(t, runner, "context", "unset-model", "opus")
	runOK(t, runner, "context", "unset-model", "auto_mode")
	body, err := os.ReadFile(runner.StatePath)
	if err != nil || strings.Contains(string(body), "claude_models") {
		t.Fatalf("state = %s, %v", body, err)
	}
	for _, args := range [][]string{{"context", "set-model", "main", "x"}, {"context", "set-model", "opus"}, {"context", "unset-model"}, {"context", "models", "missing"}} {
		if err := runner.Run(context.Background(), args); err == nil {
			t.Errorf("%v succeeded", args)
		}
	}
	out.Reset()
	runOK(t, runner, "context", "set-model", "--help")
	if !strings.Contains(out.String(), "web_search") {
		t.Fatalf("help = %q", out)
	}
}

func TestSetModelWithUnreachableGateway(t *testing.T) {
	runner, _, _ := newTestRunner(t, modelListTransport(errors.New("connection refused")))
	runOK(t, runner, "context", "set-model", "haiku", "p/h")
	if !strings.Contains(runner.ErrOut.(*bytes.Buffer).String(), "could not verify") {
		t.Fatal("expected a warning")
	}
	state, err := config.LoadState(runner.StatePath)
	if err != nil || state.Profiles[0].ClaudeModels["haiku"] != "p/h" {
		t.Fatalf("state = %+v, %v", state.Profiles, err)
	}
}

// claudeFixture isolates HOME and seeds settings.json with original.
func claudeFixture(t *testing.T, original string) (*Runner, string, func() map[string]any) {
	t.Helper()
	home := t.TempDir()
	testenv.SetHome(t, home)
	t.Setenv("BIFROST_MODEL", "")
	path := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	runner, _, secretStore := newTestRunner(t, modelListTransport(nil))
	runner.ErrOut = io.Discard
	secretStore["test:virtual-key"] = "sk-bf-test"
	return runner, path, func() map[string]any {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var settings struct{ Env map[string]any }
		if err := json.Unmarshal(body, &settings); err != nil {
			t.Fatal(err)
		}
		return settings.Env
	}
}

func assertEnv(t *testing.T, env map[string]any, want map[string]any) {
	t.Helper()
	for key, value := range want {
		if env[key] != value {
			t.Errorf("%s = %v, want %v", key, env[key], value)
		}
	}
}

func TestConfigureClaudeRolesSetAndCleared(t *testing.T) {
	original := `{"env":{"ANTHROPIC_DEFAULT_HAIKU_MODEL":"mine-haiku","CLAUDE_CODE_SUBAGENT_MODEL":"mine-sub","CLAUDE_CODE_WEB_SEARCH_MODEL":"mine-web"}}`
	runner, path, env := claudeFixture(t, original)
	runOK(t, runner, "context", "set-model", "subagent", "p/sub")
	runOK(t, runner, "context", "set-model", "auto_mode", "p/auto")
	runOK(t, runner, "context", "set-model", "opus", "p/opus")
	runOK(t, runner, "configure", "claude", "--model", "p/main")
	assertEnv(t, env(), map[string]any{
		"ANTHROPIC_DEFAULT_OPUS_MODEL": "p/opus", "ANTHROPIC_DEFAULT_HAIKU_MODEL": "p/main", "ANTHROPIC_DEFAULT_FABLE_MODEL": "p/main",
		"CLAUDE_CODE_SUBAGENT_MODEL": "p/sub", "CLAUDE_CODE_AUTO_MODE_MODEL": "p/auto", "CLAUDE_CODE_WEB_SEARCH_MODEL": "mine-web",
	})
	for _, role := range []string{"subagent", "auto_mode", "opus"} {
		runOK(t, runner, "context", "unset-model", role)
	}
	// No --model: the configured main model still fills the cleared slot.
	runOK(t, runner, "configure", "claude")
	got := env()
	assertEnv(t, got, map[string]any{
		"ANTHROPIC_DEFAULT_OPUS_MODEL": "p/main", "CLAUDE_CODE_SUBAGENT_MODEL": "mine-sub",
		"CLAUDE_CODE_AUTO_MODE_MODEL": nil, "CLAUDE_CODE_WEB_SEARCH_MODEL": "mine-web",
	})
	// An alias main model releases every slot Bifrost filled.
	runOK(t, runner, "configure", "claude", "--model", "sonnet")
	assertEnv(t, env(), map[string]any{
		"ANTHROPIC_MODEL": "sonnet", "ANTHROPIC_DEFAULT_OPUS_MODEL": nil, "ANTHROPIC_DEFAULT_SONNET_MODEL": nil,
		"ANTHROPIC_DEFAULT_HAIKU_MODEL": "mine-haiku", "ANTHROPIC_DEFAULT_FABLE_MODEL": nil,
	})
	// A rejected reconfigure keeps the last working configuration.
	before, _ := os.ReadFile(path)
	if err := runner.Run(context.Background(), []string{"configure", "claude", "--model", "opusplan"}); err == nil {
		t.Fatal("expected opusplan without slots to fail")
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Fatalf("not rolled back: %s", after)
	}
	runOK(t, runner, "unconfigure", "claude")
	if restored, _ := os.ReadFile(path); string(restored) != original {
		t.Fatalf("restored = %s", restored)
	}
}

func TestReconfigureClaudeWithReceiptLackingRecord(t *testing.T) {
	runner, path, env := claudeFixture(t, `{}`)
	runOK(t, runner, "configure", "claude", "--model", "p/main")
	receiptPath := filepath.Join(filepath.Dir(runner.StatePath), "receipts", "test-claude.json")
	receipt, err := loadConfigReceipt(receiptPath)
	if err != nil {
		t.Fatal(err)
	}
	receipt.ManagedEnv = nil
	// What earlier versions wrote for an alias main model.
	if err := os.WriteFile(path, []byte(`{"env":{"ANTHROPIC_MODEL":"opus","ANTHROPIC_DEFAULT_OPUS_MODEL":"opus","ANTHROPIC_DEFAULT_SONNET_MODEL":"opus","ANTHROPIC_DEFAULT_HAIKU_MODEL":"opus"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	receipt.Files[0].ConfiguredSHA256 = ""
	if err := saveConfigReceipt(receiptPath, receipt); err != nil {
		t.Fatal(err)
	}
	runOK(t, runner, "configure", "claude", "--model", "sonnet")
	assertEnv(t, env(), map[string]any{"ANTHROPIC_DEFAULT_OPUS_MODEL": nil, "ANTHROPIC_DEFAULT_SONNET_MODEL": nil, "ANTHROPIC_DEFAULT_HAIKU_MODEL": nil})
}

func TestConfigureClaudeRestoresFromSymlinkedOriginal(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges")
	}
	runner, path, env := claudeFixture(t, `{}`)
	target := filepath.Join(filepath.Dir(path), "dotfile.json")
	if err := os.WriteFile(target, []byte(`{"env":{"CLAUDE_CODE_SUBAGENT_MODEL":"mine"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("dotfile.json", path); err != nil {
		t.Fatal(err)
	}
	runOK(t, runner, "context", "set-model", "subagent", "p/sub")
	runOK(t, runner, "configure", "claude")
	runOK(t, runner, "context", "unset-model", "subagent")
	runOK(t, runner, "configure", "claude")
	assertEnv(t, env(), map[string]any{"CLAUDE_CODE_SUBAGENT_MODEL": "mine"})
}

func TestConfigureClaudeAcrossContexts(t *testing.T) {
	runner, _, env := claudeFixture(t, `{"env":{"CLAUDE_CODE_SUBAGENT_MODEL":"mine"}}`)
	runOK(t, runner, "context", "add", "b", "--base-url", "https://b.example.com")
	runner.Secrets.(memorySecretStore)["b:virtual-key"] = "sk-bf-b"
	runOK(t, runner, "context", "set-model", "subagent", "a/sub")
	runOK(t, runner, "context", "set-model", "auto_mode", "a/auto")
	runOK(t, runner, "configure", "claude", "--model", "a/main")

	runOK(t, runner, "context", "use", "b")
	runOK(t, runner, "configure", "claude", "--model", "sonnet")
	assertEnv(t, env(), map[string]any{
		"CLAUDE_CODE_SUBAGENT_MODEL": "mine", "CLAUDE_CODE_AUTO_MODE_MODEL": nil,
		"ANTHROPIC_DEFAULT_OPUS_MODEL": nil, "ANTHROPIC_DEFAULT_HAIKU_MODEL": nil,
	})
	runOK(t, runner, "context", "set-model", "web_search", "b/web")
	runOK(t, runner, "context", "set-model", "subagent", "b/sub")
	runOK(t, runner, "configure", "claude", "--model", "b/main")

	runOK(t, runner, "context", "use", "test")
	runOK(t, runner, "configure", "claude", "--model", "a/main", "--force")
	assertEnv(t, env(), map[string]any{"CLAUDE_CODE_WEB_SEARCH_MODEL": nil, "CLAUDE_CODE_SUBAGENT_MODEL": "a/sub"})

	// Clearing a role in B still reaches the pre-Bifrost value.
	runOK(t, runner, "context", "use", "b")
	runOK(t, runner, "configure", "claude", "--model", "b/main", "--force")
	runOK(t, runner, "context", "unset-model", "subagent")
	runOK(t, runner, "configure", "claude")
	assertEnv(t, env(), map[string]any{"CLAUDE_CODE_SUBAGENT_MODEL": "mine", "CLAUDE_CODE_AUTO_MODE_MODEL": nil})
}
