package app

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/harness"
	cliruntime "github.com/maximhq/bifrost/cli/internal/runtime"
	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/testenv"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
	"github.com/maximhq/bifrost/cli/internal/update"
	"github.com/zalando/go-keyring"
)

const testGateway = "https://gw.example"

type chooserStep func(tui.ChooserConfig) (tui.ChooserResult, error)

// runFixture drives App.Run with every collaborator replaced. calls records, in
// order, what Run asked of them.
type runFixture struct {
	t      *testing.T
	app    *App
	home   string
	bin    string // the whole PATH; a file here is an installed agent
	store  testSessionStore
	out    bytes.Buffer
	errOut bytes.Buffer

	calls    []string
	choosers []chooserStep // answers in order; once exhausted the user quits
	configs  []tui.ChooserConfig
	updates  []string // the version each chooser learned of
	specs    []cliruntime.LaunchSpec

	updateResult *update.CheckResult
	sessions     []error // what each launched session returns

	idpConfigured bool
	logoutStatus  int
	userJSON      string
	requestsMu    sync.Mutex // the gateway check asks two things at once
	requests      []string
	projects      []string // the URL and project of each models request
}

func newRunFixture(t *testing.T, opts Options) *runFixture {
	t.Helper()
	keyring.MockInit()
	f := &runFixture{
		t: t, home: t.TempDir(), bin: t.TempDir(), store: testSessionStore{},
		logoutStatus: http.StatusOK, userJSON: `{"email":"dev@example.com"}`,
	}
	testenv.SetHome(t, f.home)
	t.Setenv("PATH", f.bin) // no real agent or npm is ever found or run
	for _, id := range harness.IDs() {
		h, _ := harness.Get(id)
		f.install(h.Binary) // Start refuses a missing agent
	}
	opts.Version, opts.Commit = "v1.0.0", "abc123"
	f.app = New(&f.out, &f.errOut, opts)
	f.app.sessionStore = f.store
	f.app.httpClient = &http.Client{Transport: testRoundTripper(f.roundTrip)}
	f.app.openBrowser = f.browse
	f.app.collaborators = collaborators{
		runChooser: f.choose,
		confirmInstall: func(string, string) (bool, error) {
			t.Error("unexpected install prompt")
			return false, nil
		},
		runInteractive: f.runSession,
		attachMCP: func(_ context.Context, out, errOut io.Writer, h harness.Harness, baseURL, vk, dir string) bool {
			f.writers(out, errOut)
			f.call("attachMCP %s %s %q %s", h.ID, baseURL, vk, dir)
			return h.ID == "claude"
		},
		ensureNPM: func() error {
			t.Error("unexpected npm lookup")
			return nil
		},
		runInstall: func(context.Context, io.Writer, io.Writer, harness.Harness) error {
			t.Error("unexpected install")
			return nil
		},
		checkUpdate: func(version, statePath string) <-chan *update.CheckResult {
			f.call("checkUpdate %s %s", version, filepath.ToSlash(strings.TrimPrefix(statePath, f.home)))
			ch := make(chan *update.CheckResult, 1)
			ch <- f.updateResult
			return ch
		},
		selfUpdate: func(out io.Writer, version string) (bool, error) {
			f.writers(out, &f.errOut)
			f.call("selfUpdate %s", version)
			return true, nil
		},
		reexec: func(string, []string, []string) error {
			t.Error("unexpected re-exec")
			return nil
		},
	}
	return f
}

func (f *runFixture) call(format string, args ...any) {
	f.calls = append(f.calls, fmt.Sprintf(format, args...))
}

func (f *runFixture) writers(out, errOut io.Writer) {
	f.t.Helper()
	if out != io.Writer(&f.out) || errOut != io.Writer(&f.errOut) {
		f.t.Error("collaborator did not receive the application writers")
	}
}

// choose stands in for the chooser. Like the real one it runs the update and
// gateway checks while it is open; the user answers once they are done.
func (f *runFixture) choose(cfg tui.ChooserConfig) (tui.ChooserResult, error) {
	f.call("chooser")
	f.configs = append(f.configs, cfg)
	f.updates = append(f.updates, cfg.AwaitUpdate())
	cfg.CheckGateway(context.Background(), cfg.Saved.BaseURL, cfg.Saved.VirtualKey, cfg.Saved.Project)
	if len(f.choosers) == 0 {
		return tui.ChooserResult{Exit: tui.ExitDiscard}, nil
	}
	step := f.choosers[0]
	f.choosers = f.choosers[1:]
	return step(cfg)
}

func (f *runFixture) runSession(_ context.Context, out, errOut io.Writer, spec cliruntime.LaunchSpec) error {
	f.writers(out, errOut)
	f.call("run %s", spec.Harness.ID)
	f.specs = append(f.specs, spec)
	if len(f.sessions) == 0 {
		return nil
	}
	err := f.sessions[0]
	f.sessions = f.sessions[1:]
	return err
}

// roundTrip is the gateway: SSO discovery, token exchange, logout and models.
func (f *runFixture) roundTrip(request *http.Request) (*http.Response, error) {
	f.requestsMu.Lock()
	f.requests = append(f.requests, request.Method+" "+request.URL.String()+" "+request.Header.Get("Authorization"))
	f.requestsMu.Unlock()
	status, body := http.StatusOK, `{}`
	switch request.URL.Path {
	case "/api/agent/auth/status":
		body = fmt.Sprintf(`{"idp_configured":%t}`, f.idpConfigured)
	case "/api/agent/auth/token":
		body = `{"agent_access_token":"ck-bf-agent-new","refresh_token":"refresh-new","user":` + f.userJSON + `}`
	case "/api/agent/auth/logout":
		status = f.logoutStatus
	case "/v1/models":
		body = `{"data":[{"id":"p/m"}]}`
		f.requestsMu.Lock()
		f.projects = append(f.projects, request.URL.Host+" "+request.Header.Get(config.ProjectIDHeader))
		f.requestsMu.Unlock()
	default:
		f.t.Errorf("unexpected request to %s", request.URL)
	}
	return &http.Response{
		StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(body)), Request: request,
	}, nil
}

// browse stands in for the user signing in: it follows the redirect back to the
// loopback callback.
func (f *runFixture) browse(target string) error {
	f.call("openBrowser")
	authorize, err := url.Parse(target)
	if err != nil {
		return err
	}
	callback := authorize.Query().Get("redirect_uri") + "?code=one-time&state=" + url.QueryEscape(authorize.Query().Get("state"))
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, callback, nil)
	if err != nil {
		return err
	}
	response, err := http.DefaultTransport.RoundTrip(request)
	if err != nil {
		return err
	}
	return response.Body.Close()
}

// uninstallAll leaves no agent on PATH.
func (f *runFixture) uninstallAll() {
	f.bin = f.t.TempDir()
	f.t.Setenv("PATH", f.bin)
}

// install puts a stub agent on PATH.
func (f *runFixture) install(binary string) {
	f.t.Helper()
	script := "#!/bin/sh\necho stub\n"
	if runtime.GOOS == "windows" {
		script = "@echo stub\r\n"
	}
	f.installScript(binary, script)
}

// installScript puts an agent that runs script on PATH.
func (f *runFixture) installScript(binary, script string) {
	f.t.Helper()
	name := binary
	if runtime.GOOS == "windows" {
		name += ".bat"
	}
	if err := os.WriteFile(filepath.Join(f.bin, name), []byte(script), 0o755); err != nil {
		f.t.Fatal(err)
	}
}

func (f *runFixture) statePath() string  { return filepath.Join(f.home, ".bifrost", "state.json") }
func (f *runFixture) configPath() string { return filepath.Join(f.home, ".bifrost", "config.json") }

// blockState makes every write of state.json fail, on every OS, by putting a
// directory in its place.
func (f *runFixture) blockState() {
	f.t.Helper()
	if err := os.Mkdir(f.statePath(), 0o700); err != nil {
		f.t.Fatal(err)
	}
}

func (f *runFixture) writeConfig(cfg string) {
	f.t.Helper()
	f.writeFile(f.configPath(), cfg)
}

func (f *runFixture) writeFile(path, content string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

func (f *runFixture) saveState(state *config.State) {
	f.t.Helper()
	if err := config.SaveState(f.statePath(), state); err != nil {
		f.t.Fatal(err)
	}
}

func (f *runFixture) state() *config.State {
	f.t.Helper()
	state, err := config.LoadState(f.statePath())
	if err != nil {
		f.t.Fatal(err)
	}
	return state
}

func (f *runFixture) config() config.FileConfig {
	f.t.Helper()
	cfg, _, err := config.LoadFile(f.configPath())
	if err != nil || cfg == nil {
		f.t.Fatalf("load config = %v, %v", cfg, err)
	}
	return *cfg
}

// nothingPersisted fails if Run saved preferences.
func (f *runFixture) nothingPersisted() {
	f.t.Helper()
	if _, err := os.Stat(f.statePath()); !os.IsNotExist(err) {
		f.t.Errorf("state.json was written (stat error %v)", err)
	}
}

func (f *runFixture) keyringKey() string {
	f.t.Helper()
	value, err := secrets.Get("default", secrets.VirtualKey)
	if err != nil {
		f.t.Fatal(err)
	}
	return value
}

func (f *runFixture) run() {
	f.t.Helper()
	if err := f.app.Run(context.Background()); err != nil {
		f.t.Fatalf("Run() = %v", err)
	}
}

func (f *runFixture) wantCalls(want ...string) {
	f.t.Helper()
	got := strings.Join(f.calls, "\n")
	if got != strings.Join(want, "\n") {
		f.t.Fatalf("calls:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}
}

// choice is how a test user leaves the chooser. An empty value is left as the
// chooser shows it, and the exit is a launch unless another one is given.
type choice struct {
	exit                                tui.Exit
	baseURL, virtualKey, harness, model string
	claudeModels                        map[string]string
}

// pick answers the chooser with a choice, at testGateway unless it names another.
func pick(c choice) chooserStep {
	if c.exit == tui.ExitDiscard {
		c.exit = tui.ExitLaunch
	}
	return func(cfg tui.ChooserConfig) (tui.ChooserResult, error) {
		if c.baseURL == "" && cfg.Saved.BaseURL == "" {
			c.baseURL = testGateway
		}
		result := tui.ChooserResult{Exit: c.exit, Edits: tui.Edits{ClaudeModels: c.claudeModels}}
		for _, field := range []struct {
			shown, picked string
			edit          **string
		}{
			{cfg.Saved.BaseURL, c.baseURL, &result.Edits.BaseURL},
			{cfg.Saved.VirtualKey, c.virtualKey, &result.Edits.VirtualKey},
			{cfg.Saved.Harness, c.harness, &result.Edits.Harness},
			{cfg.Saved.Model, c.model, &result.Edits.Model},
		} {
			if field.picked != "" && field.picked != field.shown {
				*field.edit = &field.picked
			}
		}
		return result, nil
	}
}

const checked = "checkUpdate v1.0.0 /.bifrost/state.json"
