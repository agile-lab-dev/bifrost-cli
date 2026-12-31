package command

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/testenv"
)

const opencodeUserConfig = "{\n // mine\n \"theme\": \"keep\",\n}\n"

// openCodeFixture is an OpenCode 2.7.0 with a user config.
type openCodeFixture struct {
	t               *testing.T
	runner          *Runner
	secrets         memorySecretStore
	config, receipt string
}

func newOpenCodeFixture(t *testing.T) *openCodeFixture {
	t.Helper()
	testenv.SetHome(t, t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	testenv.StubAgent(t, "opencode", "opencode v2.7.0")
	paths, err := nativeConfigPaths("opencode")
	if err != nil {
		t.Fatal(err)
	}
	f := &openCodeFixture{t: t, config: paths[0]}
	f.runner, _, f.secrets = newTestRunner(t, testRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		return jsonResponse(req, `{"data":[]}`), nil
	}))
	f.receipt = filepath.Join(filepath.Dir(f.runner.StatePath), "receipts", "test-opencode.json")
	if err := os.MkdirAll(filepath.Dir(f.config), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.config, []byte(opencodeUserConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *openCodeFixture) run(args ...string) error { return f.runner.Run(context.Background(), args) }

func (f *openCodeFixture) read(path string) string {
	f.t.Helper()
	body, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		f.t.Fatal(err)
	}
	return string(body)
}

func TestConfigureOpenCodeStoresNoCredential(t *testing.T) {
	for name, stored := range map[string]struct{ kind, value string }{
		"session":     {"test:agent-token", "ck-bf-agent-secret"},
		"virtual key": {"test:virtual-key", "sk-bf-secret"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newOpenCodeFixture(t)
			f.secrets[stored.kind] = stored.value
			if err := f.run("configure", "opencode", "--model", "p/m"); err != nil {
				t.Fatal(err)
			}
			got := f.read(f.config)
			for _, want := range []string{
				`"--context=test"`, `"--base-url="`, `"--allow-virtual-key"`, `"--format=json"`, `Bearer {identity:bifrost}`,
			} {
				if !strings.Contains(got, want) {
					t.Fatalf("config lacks %q:\n%s", want, got)
				}
			}
			if strings.Contains(got, "apiKey") || strings.Contains(got, stored.value) || strings.Contains(f.read(f.receipt), stored.value) {
				t.Fatalf("credential stored:\n%s", got)
			}
			if err := f.run("unconfigure", "opencode"); err != nil {
				t.Fatal(err)
			}
			if f.read(f.config) != opencodeUserConfig {
				t.Fatalf("config not restored:\n%s", f.read(f.config))
			}
		})
	}
}

func TestConfigureOpenCodeFailuresChangeNothing(t *testing.T) {
	for name, test := range map[string]struct {
		version, key string
		args         []string
		want         string
	}{
		"no credential": {version: "2.7.0", want: errNoInferenceCredential.Error()},
		"another URL":   {version: "2.7.0", key: "sk-bf-secret", args: []string{"--context", "test", "--base-url", "https://other.example"}, want: "--base-url"},
		"1.x":           {version: "1.19.6", key: "sk-bf-secret", want: "1.19.6"},
		"2.5":           {version: "2.5.0", key: "sk-bf-secret", want: "2.6.0"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newOpenCodeFixture(t)
			testenv.StubAgent(t, "opencode", test.version)
			if test.key != "" {
				f.secrets["test:virtual-key"] = test.key
			}
			err := f.run(append(test.args, "configure", "opencode", "--model", "p/m")...)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("err = %v", err)
			}
			if f.read(f.config) != opencodeUserConfig || f.read(f.receipt) != "" {
				t.Fatal("files written")
			}
		})
	}
}

// An OpenCode that is not installed yet can be configured.
func TestConfigureOpenCodeBeforeInstalling(t *testing.T) {
	f := newOpenCodeFixture(t)
	t.Setenv("PATH", t.TempDir())
	f.secrets["test:virtual-key"] = "sk-bf-secret"
	if err := f.run("configure", "opencode", "--model", "p/m"); err != nil {
		t.Fatal(err)
	}
}

// unconfigure also restores what an older Bifrost and OpenCode left.
func TestUnconfigureOpenCodeWithAnyVersion(t *testing.T) {
	for _, version := range []string{"1.19.6", "2.7.0", ""} {
		t.Run(version, func(t *testing.T) {
			f := newOpenCodeFixture(t)
			f.secrets["test:virtual-key"] = "sk-bf-secret"
			if err := f.run("configure", "opencode", "--model", "p/m"); err != nil {
				t.Fatal(err)
			}
			if version == "" {
				t.Setenv("PATH", t.TempDir())
			} else {
				testenv.StubAgent(t, "opencode", version)
			}
			if err := f.run("unconfigure", "opencode"); err != nil {
				t.Fatal(err)
			}
			if f.read(f.config) != opencodeUserConfig {
				t.Fatal("config not restored")
			}
		})
	}
}

// A refused version creates no worktree and starts nothing.
func TestRunRefusesAnOlderOpenCode(t *testing.T) {
	for name, args := range map[string][]string{
		"alias":         {"opencode", "--model", "p/m"},
		"skip verify":   {"run", "opencode", "--skip-verify"},
		"with worktree": {"opencode", "--worktree", "feature/x"},
	} {
		t.Run(name, func(t *testing.T) {
			calls := worktreeCalls{}
			runner := worktreeRunner(t, &calls)
			testenv.StubAgent(t, "opencode", "1.19.6")
			err := runner.Run(context.Background(), args)
			if err == nil || !strings.Contains(err.Error(), "2.6.0") {
				t.Fatalf("err = %v", err)
			}
			if len(calls.created) != 0 || errors.Is(err, errNoInferenceCredential) {
				t.Errorf("worktrees = %v", calls.created)
			}
		})
	}
}
