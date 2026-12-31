package command

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/testenv"
)

// codexFixture is a Codex home with a login and a user table.
type codexFixture struct {
	t                     *testing.T
	runner                *Runner
	secrets               memorySecretStore
	config, auth, receipt string
}

const (
	codexUserConfig = "model = \"keep\"\n\n[projects.x]\ntrust_level = \"trusted\"\n"
	codexLogin      = `{"tokens":"keep"}`
)

func newCodexFixture(t *testing.T) *codexFixture {
	t.Helper()
	testenv.SetHome(t, t.TempDir())
	dir := t.TempDir()
	t.Setenv("CODEX_HOME", dir)
	f := &codexFixture{t: t, config: filepath.Join(dir, "config.toml"), auth: filepath.Join(dir, "auth.json")}
	f.runner, _, f.secrets = newTestRunner(t, nil)
	f.receipt = filepath.Join(filepath.Dir(f.runner.StatePath), "receipts", "test-codex.json")
	for path, body := range map[string]string{f.config: codexUserConfig, f.auth: codexLogin} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f *codexFixture) run(args ...string) error { return f.runner.Run(context.Background(), args) }

func (f *codexFixture) read(path string) string {
	f.t.Helper()
	body, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		f.t.Fatal(err)
	}
	return string(body)
}

func TestConfigureCodexStoresNoCredential(t *testing.T) {
	for name, stored := range map[string]struct{ kind, value string }{
		"session":     {"test:agent-token", "ck-bf-agent-secret"},
		"virtual key": {"test:virtual-key", "sk-bf-secret"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newCodexFixture(t)
			f.secrets[stored.kind] = stored.value
			if err := f.run("configure", "codex", "--model", "p/m"); err != nil {
				t.Fatal(err)
			}
			got := f.read(f.config)
			executable, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{
				"[model_providers.bifrost.auth]\ncommand = ", filepath.Base(executable),
				`args = ["--context=test", "--base-url=", "auth", "print-token", "--allow-virtual-key"]`,
			} {
				if !strings.Contains(got, want) {
					t.Fatalf("config lacks %q:\n%s", want, got)
				}
			}
			for _, unwanted := range []string{"env_key", "experimental_bearer_token", stored.value} {
				if strings.Contains(got, unwanted) {
					t.Fatalf("config holds %q:\n%s", unwanted, got)
				}
			}
			if strings.Contains(f.read(f.receipt), stored.value) || f.read(f.auth) != codexLogin {
				t.Fatal("credential in the receipt, or auth.json changed")
			}
			if err := f.run("unconfigure", "codex"); err != nil {
				t.Fatal(err)
			}
			if f.read(f.config) != codexUserConfig {
				t.Fatalf("config not restored:\n%s", f.read(f.config))
			}
		})
	}
}

func TestConfigureCodexNeedsACredential(t *testing.T) {
	f := newCodexFixture(t)
	if err := f.run("configure", "codex"); !errors.Is(err, errNoInferenceCredential) {
		t.Fatalf("err = %v", err)
	}
	if f.read(f.config) != codexUserConfig || f.read(f.receipt) != "" {
		t.Fatal("files written")
	}
}

// An SSO token must not reach a gateway other than the context's saved one.
func TestConfigureCodexRefusesAnotherURLForTheContext(t *testing.T) {
	f := newCodexFixture(t)
	f.secrets["test:virtual-key"] = "sk-bf-secret"
	err := f.run("--context", "test", "--base-url", "https://other.example", "configure", "codex")
	if err == nil || f.read(f.config) != codexUserConfig {
		t.Fatalf("err = %v", err)
	}
}
