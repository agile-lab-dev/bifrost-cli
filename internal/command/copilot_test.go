package command

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/testenv"
)

const (
	copilotModels    = `{"data":[{"id":"openai/gpt-5","max_input_tokens":1000,"max_output_tokens":100},{"id":"anthropic/claude-x"}]}`
	copilotProviders = `{"providers":[{"name":"other","baseUrl":"http://other"}],"models":[{"id":"m","provider":"other"}]}`
	copilotSettings  = `{"beep":true,"model":"gpt-old"}`
)

type copilotFixture struct {
	t                   *testing.T
	runner              *Runner
	out                 *bytes.Buffer
	secrets             memorySecretStore
	providers, settings string
	status              int
}

func newCopilotFixture(t *testing.T) *copilotFixture {
	t.Helper()
	home := t.TempDir()
	testenv.SetHome(t, home)
	fixture := &copilotFixture{
		t: t, status: http.StatusOK,
		providers: filepath.Join(home, ".copilot", "providers.json"),
		settings:  filepath.Join(home, ".copilot", "settings.json"),
	}
	fixture.runner, fixture.out, fixture.secrets = newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		response := jsonResponse(request, copilotModels)
		response.StatusCode = fixture.status
		return response, nil
	}))
	fixture.secrets["test:virtual-key"] = "sk-bf-copilot"
	return fixture
}

func (f *copilotFixture) run(args ...string) error {
	f.out.Reset()
	return f.runner.Run(context.Background(), args)
}

func (f *copilotFixture) mustRun(args ...string) {
	f.t.Helper()
	runOK(f.t, f.runner, args...)
}

func (f *copilotFixture) configure(args ...string) {
	f.t.Helper()
	f.mustRun(append([]string{"configure", "copilot", "--model", "openai/gpt-5"}, args...)...)
}

func (f *copilotFixture) write(path, body string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// read returns the file, or "" when it does not exist.
func (f *copilotFixture) read(path string) string {
	f.t.Helper()
	body, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		f.t.Fatal(err)
	}
	return string(body)
}

// compact returns the file without its layout.
func (f *copilotFixture) compact(path string) string {
	f.t.Helper()
	var value any
	if err := json.Unmarshal([]byte(f.read(path)), &value); err != nil {
		f.t.Fatal(err)
	}
	body, err := json.Marshal(value)
	if err != nil {
		f.t.Fatal(err)
	}
	return string(body)
}

func (f *copilotFixture) replace(path, from, to string) {
	f.t.Helper()
	body := f.read(path)
	if !strings.Contains(body, from) {
		f.t.Fatalf("%s lacks %s: %s", path, from, body)
	}
	f.write(path, strings.Replace(body, from, to, 1))
}

func (f *copilotFixture) wantContains(path string, parts ...string) {
	f.t.Helper()
	body := f.compact(path)
	for _, part := range parts {
		if !strings.Contains(body, part) {
			f.t.Errorf("%s lacks %s: %s", filepath.Base(path), part, body)
		}
	}
}

func (f *copilotFixture) refused(want string, args ...string) {
	f.t.Helper()
	providers, settings := f.read(f.providers), f.read(f.settings)
	if err := f.run(args...); err == nil || !strings.Contains(err.Error(), want) {
		f.t.Errorf("%v: err = %v, want %q", args, err, want)
	}
	if f.read(f.providers) != providers || f.read(f.settings) != settings {
		f.t.Errorf("%v changed a file", args)
	}
}

func TestCopilotConfigure(t *testing.T) {
	f := newCopilotFixture(t)
	f.write(f.providers, copilotProviders)
	f.write(f.settings, copilotSettings)
	f.configure()

	f.wantContains(f.providers, `"apiKey":"sk-bf-copilot"`, `"baseUrl":"https://gateway.example/openai/v1"`, `"name":"other"`,
		`"id":"m","provider":"other"`, `"id":"openai/gpt-5","maxOutputTokens":100,"maxPromptTokens":1000,"provider":"bifrost"`,
		`"id":"anthropic/claude-x","provider":"bifrost"`, `"vision":true`)
	f.wantContains(f.settings, `"model":"bifrost/openai/gpt-5"`, `"beep":true`)
	for _, path := range []string{f.providers, f.settings} {
		if info, err := os.Stat(path); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
			t.Errorf("%s: %v, %v", path, info, err)
		}
	}

	providers, settings := f.read(f.providers), f.read(f.settings)
	f.configure()
	f.mustRun("configure", "copilot")
	if f.read(f.providers) != providers || f.read(f.settings) != settings {
		t.Error("a rerun changed a file")
	}
}

func TestCopilotConfigureRefusals(t *testing.T) {
	t.Run("no model", func(t *testing.T) {
		newCopilotFixture(t).refused("--model", "configure", "copilot")
	})
	t.Run("no virtual key", func(t *testing.T) {
		f := newCopilotFixture(t)
		delete(f.secrets, "test:virtual-key")
		f.secrets["test:agent-token"] = "sso"
		f.refused("a virtual key is required", "configure", "copilot", "--model", "openai/gpt-5")
	})
	for name, body := range map[string]string{"providers": `{"providers":{}}`, "models": `{"models":1}`, "syntax": `{`} {
		t.Run("malformed "+name, func(t *testing.T) {
			f := newCopilotFixture(t)
			f.write(f.providers, body)
			f.refused("providers.json", "configure", "copilot", "--model", "openai/gpt-5")
		})
	}
	t.Run("malformed settings", func(t *testing.T) {
		f := newCopilotFixture(t)
		f.write(f.settings, `{`)
		f.refused("settings.json", "configure", "copilot", "--model", "openai/gpt-5")
	})
	t.Run("malformed at unconfigure", func(t *testing.T) {
		f := newCopilotFixture(t)
		f.configure()
		f.write(f.settings, `{`)
		f.refused("settings.json", "unconfigure", "copilot", "--force")
	})
}

func TestCopilotUnconfigureKeepsLaterEdits(t *testing.T) {
	f := newCopilotFixture(t)
	f.write(f.providers, copilotProviders)
	f.write(f.settings, copilotSettings)
	f.configure()
	f.replace(f.providers, `"name": "other"`, `"name": "added"}, {"name": "other"`)
	f.replace(f.settings, `true`, `false`)

	f.mustRun("unconfigure", "copilot")

	if got := f.compact(f.providers); strings.Contains(got, "bifrost") || !strings.Contains(got, `"added"`) || !strings.Contains(got, `"other"`) {
		t.Errorf("providers = %s", got)
	}
	if got := f.compact(f.settings); got != `{"beep":false,"model":"gpt-old"}` {
		t.Errorf("settings = %s", got)
	}
}

func TestCopilotUnconfigureModelAndCreatedFiles(t *testing.T) {
	t.Run("created files are deleted", func(t *testing.T) {
		f := newCopilotFixture(t)
		f.configure()
		f.mustRun("unconfigure", "copilot")
		if f.read(f.providers) != "" || f.read(f.settings) != "" {
			t.Errorf("left %s %s", f.read(f.providers), f.read(f.settings))
		}
	})
	t.Run("another model is kept", func(t *testing.T) {
		f := newCopilotFixture(t)
		f.write(f.settings, copilotSettings)
		f.configure()
		f.replace(f.settings, "bifrost/openai/gpt-5", "gpt-new")
		f.mustRun("unconfigure", "copilot")
		f.wantContains(f.settings, `"model":"gpt-new"`)
	})
	t.Run("original bifrost entry returns", func(t *testing.T) {
		f := newCopilotFixture(t)
		original := `{"models":[{"id":"mine","provider":"bifrost"}],"providers":[{"baseUrl":"http://mine","name":"bifrost"}]}`
		f.write(f.providers, original)
		f.configure()
		f.mustRun("unconfigure", "copilot")
		if got := f.compact(f.providers); got != original {
			t.Errorf("providers = %s", got)
		}
	})
}

func TestCopilotEditedEntry(t *testing.T) {
	for _, command := range []string{"configure", "unconfigure"} {
		t.Run(command, func(t *testing.T) {
			f := newCopilotFixture(t)
			f.configure()
			f.replace(f.providers, "sk-bf-copilot", "mine")
			f.refused("--force", command, "copilot")
			f.refused("providers.json", command, "copilot")
			f.mustRun(command, "copilot", "--force")
		})
	}
}

func TestCopilotProject(t *testing.T) {
	f := newCopilotFixture(t)
	f.configure("--project-id", "p1")
	f.wantContains(f.providers, `"headers":{"x-bf-project-id":"p1"}`)
	f.configure()
	f.wantContains(f.providers, `"headers":{"x-bf-project-id":"p1"}`)
}

func TestCopilotLocations(t *testing.T) {
	t.Run("COPILOT_HOME", func(t *testing.T) {
		f := newCopilotFixture(t)
		home := t.TempDir()
		t.Setenv("COPILOT_HOME", home)
		f.configure()
		if f.read(filepath.Join(home, "providers.json")) == "" || f.read(filepath.Join(home, "settings.json")) == "" || f.read(f.providers) != "" {
			t.Error("COPILOT_HOME is ignored")
		}
	})
	t.Run("COPILOT_PROVIDERS_CONFIG", func(t *testing.T) {
		f := newCopilotFixture(t)
		path := filepath.Join(t.TempDir(), "mine.json")
		t.Setenv("COPILOT_PROVIDERS_CONFIG", path)
		f.configure()
		if f.read(path) == "" || f.read(f.providers) != "" {
			t.Error("COPILOT_PROVIDERS_CONFIG is ignored")
		}
	})
}

func TestCopilotListUnavailable(t *testing.T) {
	f := newCopilotFixture(t)
	f.configure()
	f.status = http.StatusInternalServerError
	f.mustRun("configure", "copilot", "--model", "m")
	f.wantContains(f.providers, `"anthropic/claude-x"`, `"openai/gpt-5"`, `"id":"m"`)
	f.wantContains(f.settings, `"model":"bifrost/m"`)
	if errOut := f.runner.ErrOut.(*bytes.Buffer).String(); !strings.Contains(errOut, "warning") {
		t.Errorf("stderr = %q", errOut)
	}
}

func TestCopilotSecondContext(t *testing.T) {
	f := newCopilotFixture(t)
	f.configure()
	f.mustRun("context", "add", "b", "--base-url", "https://b.example")
	f.secrets["b:virtual-key"] = "sk-bf-b"
	f.refused("unconfigure copilot", "--context", "b", "configure", "copilot", "--model", "openai/gpt-5")
	f.refused(`"test"`, "--context", "b", "configure", "copilot", "--model", "openai/gpt-5")
}

func TestCopilotSecondContextSharingSettings(t *testing.T) {
	f := newCopilotFixture(t)
	f.configure()
	f.mustRun("context", "add", "b", "--base-url", "https://b.example")
	f.secrets["b:virtual-key"] = "sk-bf-b"
	t.Setenv("COPILOT_PROVIDERS_CONFIG", filepath.Join(t.TempDir(), "other.json"))
	f.refused("unconfigure copilot", "--context", "b", "configure", "copilot", "--model", "openai/gpt-5")
}

func TestCopilotConfigurePrefixedModel(t *testing.T) {
	f := newCopilotFixture(t)
	f.mustRun("configure", "copilot", "--model", "bifrost/openai/gpt-5")
	f.wantContains(f.settings, `"model":"bifrost/openai/gpt-5"`)
	if strings.Contains(f.compact(f.providers), "bifrost/openai") {
		t.Errorf("providers = %s", f.compact(f.providers))
	}
}
