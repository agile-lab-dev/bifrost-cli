package command

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/runtime"
	"github.com/maximhq/bifrost/cli/internal/testenv"
)

// claudeSSOFixture configures Claude Code in a temporary home.
type claudeSSOFixture struct {
	t       *testing.T
	runner  *Runner
	secrets memorySecretStore
	path    string
}

func newClaudeSSOFixture(t *testing.T) *claudeSSOFixture {
	t.Helper()
	home := t.TempDir()
	testenv.SetHome(t, home)
	f := &claudeSSOFixture{t: t, path: filepath.Join(home, ".claude", "settings.json")}
	f.runner, _, f.secrets = newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		t.Fatalf("configure unexpectedly called %s", request.URL)
		return nil, nil
	}))
	return f
}

func (f *claudeSSOFixture) run(args ...string) error {
	return f.runner.Run(context.Background(), args)
}

func (f *claudeSSOFixture) configure(args ...string) (body string, helper any, env map[string]any) {
	f.t.Helper()
	if err := f.run(append(args, "configure", "claude")...); err != nil {
		f.t.Fatal(err)
	}
	raw, err := os.ReadFile(f.path)
	if err != nil {
		f.t.Fatal(err)
	}
	var settings struct {
		APIKeyHelper any            `json:"apiKeyHelper"`
		Env          map[string]any `json:"env"`
	}
	if err := json.Unmarshal(raw, &settings); err != nil {
		f.t.Fatal(err)
	}
	return string(raw), settings.APIKeyHelper, settings.Env
}

func claudeTokenHelper(t *testing.T) string {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return runtime.BuildCommandString(runtime.AuthCommand(executable, "test", "")...)
}

func TestConfigureClaudeWithSSOStoresNoCredential(t *testing.T) {
	f := newClaudeSSOFixture(t)
	f.secrets["test:agent-token"] = "sso-session-token"
	f.secrets["test:virtual-key"] = "sk-bf-stored"
	body, helper, env := f.configure()
	if helper != claudeTokenHelper(t) {
		t.Errorf("apiKeyHelper = %v", helper)
	}
	if env["ANTHROPIC_AUTH_TOKEN"] != "" || strings.Contains(body, "sso-session-token") || strings.Contains(body, "sk-bf-stored") {
		t.Errorf("settings hold a credential: %s", body)
	}
}

func TestConfigureClaudeStoresNoCredential(t *testing.T) {
	for name, stored := range map[string]map[string]string{
		"virtual key": {"test:virtual-key": "sk-bf-stored"},
		"SSO session": {"test:agent-token": "sso-session-token"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newClaudeSSOFixture(t)
			original := []byte(`{"env":{"ANTHROPIC_AUTH_TOKEN":"old-key"}}`)
			if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(f.path, original, 0o600); err != nil {
				t.Fatal(err)
			}
			for key, value := range stored {
				f.secrets[key] = value
			}
			body, helper, env := f.configure()
			if helper != claudeTokenHelper(t) || env["ANTHROPIC_AUTH_TOKEN"] != "" {
				t.Fatalf("helper = %v, env = %v", helper, env)
			}
			for _, secret := range []string{"sk-bf-stored", "sso-session-token", "old-key"} {
				if strings.Contains(body, secret) {
					t.Errorf("settings hold %q: %s", secret, body)
				}
			}
			if err := f.run("unconfigure", "claude"); err != nil {
				t.Fatal(err)
			}
			if restored, err := os.ReadFile(f.path); err != nil || !bytes.Equal(restored, original) {
				t.Fatalf("restored = %q, %v", restored, err)
			}
		})
	}
}

// The helper reads the context's credential, so it must not reach another gateway.
func TestConfigureClaudeRefusesAnotherGateway(t *testing.T) {
	f := newClaudeSSOFixture(t)
	f.secrets["test:virtual-key"] = "sk-bf-stored"
	err := f.run("--context", "test", "--base-url", "https://other.example", "configure", "claude")
	if err == nil || !strings.Contains(err.Error(), "--base-url") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(f.path); !os.IsNotExist(err) {
		t.Fatalf("settings were written: %v", err)
	}
}

// The helper reads the context's stored session and its saved URL, so neither an
// environment token nor another URL can use it.
func TestConfigureClaudeWithoutUsableSession(t *testing.T) {
	for name, test := range map[string]struct {
		token, envToken string
		args            []string
	}{
		"environment token only": {envToken: "sso-env-token"},
		"no credential":          {},
	} {
		t.Run(name, func(t *testing.T) {
			f := newClaudeSSOFixture(t)
			t.Setenv("BIFROST_AGENT_TOKEN", test.envToken)
			if test.token != "" {
				f.secrets["test:agent-token"] = test.token
			}
			err := f.run(append(test.args, "configure", "claude")...)
			if err == nil || !strings.Contains(err.Error(), "auth login") || !strings.Contains(err.Error(), "set-virtual-key") {
				t.Fatalf("err = %v", err)
			}
		})
	}
}
