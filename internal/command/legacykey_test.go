package command

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/mcp"
	cliruntime "github.com/maximhq/bifrost/cli/internal/runtime"
	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/testenv"
	"github.com/zalando/go-keyring"
)

const legacyKey = "sk-bf-legacy"

// legacyAgents are the agents that got no legacy key from a direct launch.
var legacyAgents = []string{"codex", "opencode", "copilot", "pi"}

// legacyFixture is a home whose config.json holds base_url and virtual_key.
type legacyFixture struct {
	runner      *Runner
	out, stderr *bytes.Buffer
	config      string
	spec        *cliruntime.LaunchSpec // nil until an agent starts
}

// newLegacyFixture saves one context per id, the first one current.
func newLegacyFixture(t *testing.T, ids ...string) *legacyFixture {
	t.Helper()
	if mcp.Managed() {
		t.Skip("this machine has a managed-mcp.json")
	}
	home := t.TempDir()
	testenv.SetHome(t, home)
	keyring.MockInit()
	stubAgents(t)
	runner, out, _ := newTestRunner(t, modelListTransport(nil))
	runner.Secrets = secrets.Keyring{}
	f := &legacyFixture{runner: runner, out: out, stderr: &bytes.Buffer{}, config: filepath.Join(home, ".bifrost", "config.json")}
	runner.ErrOut = f.stderr
	runner.runSession = func(_ context.Context, _, _ io.Writer, spec cliruntime.LaunchSpec) error {
		f.spec = &spec
		return nil
	}
	state := &config.State{Selections: map[string]config.Selection{}}
	for _, id := range ids {
		state.Profiles = append(state.Profiles, config.Profile{ID: id, Name: id, BaseURL: "https://gateway.example"})
	}
	if len(ids) > 0 {
		state.LastProfileID = ids[0]
	}
	var err error
	if len(ids) == 0 {
		err = os.Remove(runner.StatePath) // newTestRunner saved one
	} else {
		err = config.SaveState(runner.StatePath, state)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(f.config), 0o700); err != nil {
		t.Fatal(err)
	}
	f.writeConfig(t, `{"base_url":"https://gateway.example","virtual_key":"  `+legacyKey+`  "}`)
	return f
}

func (f *legacyFixture) writeConfig(t *testing.T, body string) {
	t.Helper()
	if err := os.WriteFile(f.config, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (f *legacyFixture) configKey(t *testing.T) string {
	t.Helper()
	file, _, err := config.LoadFile(f.config)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(file.VirtualKey)
}

func (f *legacyFixture) state(t *testing.T) *config.State {
	t.Helper()
	state, err := config.LoadState(f.runner.StatePath)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func storedKey(t *testing.T, profileID string) string {
	t.Helper()
	key, err := secrets.Get(profileID, secrets.VirtualKey)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// forms are the two direct launches of agent, after flags.
func forms(agent string, flags ...string) [][]string {
	return [][]string{append(slices.Clone(flags), agent), append(slices.Clone(flags), "run", agent)}
}

func TestDirectLaunchMovesTheConfigKey(t *testing.T) {
	for _, agent := range legacyAgents {
		for _, args := range forms(agent) {
			t.Run(strings.Join(args, " "), func(t *testing.T) {
				f := newLegacyFixture(t, "test")
				runOK(t, f.runner, args...)
				if f.spec == nil || f.spec.VirtualKey != legacyKey {
					t.Fatalf("launch = %+v", f.spec)
				}
				if got := storedKey(t, "test"); got != legacyKey {
					t.Errorf("stored key = %q", got)
				}
				if got := f.configKey(t); got != "" {
					t.Errorf("config key = %q", got)
				}
			})
		}
	}
}

func TestDirectLaunchSavesTheDefaultContext(t *testing.T) {
	for _, stored := range []bool{false, true} {
		for _, agent := range legacyAgents {
			for _, args := range forms(agent) {
				t.Run(fmt.Sprintf("%s stored=%t", strings.Join(args, " "), stored), func(t *testing.T) {
					f := newLegacyFixture(t)
					want := legacyKey
					if stored {
						want = "sk-bf-stored"
						if err := secrets.SetVirtualKey("default", want); err != nil {
							t.Fatal(err)
						}
					}
					runOK(t, f.runner, args...)
					state := f.state(t)
					if state.LastProfileID != "default" || len(state.Profiles) != 1 || state.Profiles[0].BaseURL != "https://gateway.example" {
						t.Fatalf("state = %+v", state)
					}
					if f.spec == nil || f.spec.Context != "default" || f.spec.VirtualKey != want {
						t.Fatalf("launch = %+v", f.spec)
					}
					// The agent's credential command reads the same key.
					command := cliruntime.AuthCommand("bifrost", f.spec.Context, f.spec.BaseURL)
					f.out.Reset()
					runOK(t, f.runner, command[1:]...)
					if got := strings.TrimSpace(f.out.String()); got != want {
						t.Errorf("%v printed %q, want %q", command, got, want)
					}
				})
			}
		}
	}
}

func TestDirectLaunchLeavesTheConfigKey(t *testing.T) {
	for _, test := range []struct {
		name     string
		contexts []string
		flags    []string
		env      map[string]string
	}{
		{name: "context flag", contexts: []string{"test", "work"}, flags: []string{"--context", "work"}},
		{name: "context variable", contexts: []string{"test", "work"}, env: map[string]string{envvar.Context: "work"}},
		{name: "base URL flag", flags: []string{"--base-url", "https://other.example"}},
		{name: "base URL variable", env: map[string]string{envvar.BaseURL: "https://other.example"}},
	} {
		for _, args := range forms("codex", test.flags...) {
			t.Run(test.name+" "+strings.Join(args, " "), func(t *testing.T) {
				f := newLegacyFixture(t, test.contexts...)
				for name, value := range test.env {
					t.Setenv(name, value)
				}
				runOK(t, f.runner, args...)
				if f.spec == nil || f.spec.VirtualKey != "" {
					t.Fatalf("launch = %+v", f.spec)
				}
				if got := f.configKey(t); got != legacyKey {
					t.Errorf("config key = %q", got)
				}
				for _, id := range []string{"default", "test", "work"} {
					if got := storedKey(t, id); got != "" {
						t.Errorf("%s key = %q", id, got)
					}
				}
				if got := len(f.state(t).Profiles); got != len(test.contexts) {
					t.Errorf("contexts = %d", got)
				}
			})
		}
	}
}

func TestDirectLaunchKeepsTheConfigKeyWhenTheKeyringFails(t *testing.T) {
	for _, readErr := range []error{nil, errors.New("keyring locked")} {
		f := newLegacyFixture(t, "test")
		f.runner.Secrets = &recordingSecretStore{getErr: readErr, setErr: errors.New("keyring locked")}
		err := f.runner.Run(context.Background(), []string{"codex"})
		// An unreadable keyring stops a direct launch, as before.
		if (err != nil) != (readErr != nil) {
			t.Errorf("err = %v", err)
		}
		if got := f.stderr.String(); !strings.Contains(got, "warning: keyring locked") {
			t.Errorf("stderr = %q", got)
		}
		if got := f.configKey(t); got != legacyKey {
			t.Errorf("config key = %q", got)
		}
	}
}

func TestDirectLaunchKeepsTheStoredKey(t *testing.T) {
	f := newLegacyFixture(t, "test")
	if err := secrets.SetVirtualKey("test", "sk-bf-stored"); err != nil {
		t.Fatal(err)
	}
	runOK(t, f.runner, "codex")
	if f.spec == nil || f.spec.VirtualKey != "sk-bf-stored" || storedKey(t, "test") != "sk-bf-stored" {
		t.Errorf("launch = %+v, stored = %q", f.spec, storedKey(t, "test"))
	}
	if got := f.configKey(t); got != legacyKey {
		t.Errorf("config key = %q", got)
	}
}

func TestDirectLaunchUsesTheStoredKeyOfTheDefaultContext(t *testing.T) {
	for _, args := range forms("codex") {
		f := newLegacyFixture(t)
		f.writeConfig(t, `{"base_url":"https://gateway.example"}`)
		if err := secrets.SetVirtualKey("default", "sk-bf-stored"); err != nil {
			t.Fatal(err)
		}
		runOK(t, f.runner, args...)
		if f.spec == nil || f.spec.Context != "default" || f.spec.VirtualKey != "sk-bf-stored" {
			t.Errorf("%v: launch = %+v", args, f.spec)
		}
	}
}

// A saved context makes a launch read the keyring, so an unreadable one saves none.
func TestDirectLaunchSavesNoContextWhenTheKeyringCannotBeRead(t *testing.T) {
	for _, key := range []string{"", legacyKey} {
		for _, token := range []string{"", "ck-bf-agent-env"} {
			for _, args := range forms("codex") {
				t.Run(fmt.Sprintf("%s key=%q token=%q", strings.Join(args, " "), key, token), func(t *testing.T) {
					f := newLegacyFixture(t)
					f.writeConfig(t, `{"base_url":"https://gateway.example","virtual_key":"`+key+`"}`)
					f.runner.Secrets = &recordingSecretStore{getErr: errors.New("keyring locked")}
					t.Setenv(envvar.AgentToken, token)
					for range 2 { // the first launch must not break the next one
						f.spec = nil
						runOK(t, f.runner, args...)
						if f.spec == nil || f.spec.Context != "" || f.spec.VirtualKey != "" || f.spec.AgentToken != token {
							t.Fatalf("launch = %+v", f.spec)
						}
					}
					if _, err := os.Stat(f.runner.StatePath); !errors.Is(err, os.ErrNotExist) {
						t.Errorf("state was saved: %v", err)
					}
					if got := f.configKey(t); got != key {
						t.Errorf("config key = %q", got)
					}
					if got := f.stderr.String(); !strings.Contains(got, "warning: keyring locked") {
						t.Errorf("stderr = %q", got)
					}
				})
			}
		}
	}
}
