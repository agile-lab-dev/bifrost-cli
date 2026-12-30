package command

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/testenv"
)

// Every canary credential contains canaryMark, so a cut or re-quoted one is found.
const (
	canaryMark           = "CANARY"
	canaryVirtualKey     = "sk-bf-CANARY-virtual"
	canaryManagementKey  = "bfst-CANARY-management"
	canarySessionToken   = "CANARY-session"
	canaryAgentToken     = secrets.AgentAccessTokenPrefix + "CANARY-access"
	canaryRefreshToken   = "CANARY-refresh"
	canaryRotatedToken   = secrets.AgentAccessTokenPrefix + "CANARY-rotated"
	canaryRotatedRefresh = "CANARY-rotated-refresh"
	canaryPassword       = "CANARY-password"
	canaryProviderKey    = "sk-CANARY-provider"
	canaryTypedKey       = "CANARY-typed"
	canaryCookie         = "CANARY-cookie"
)

// canaryChild tells a child process which scenario to run.
const canaryChild = "CANARY_CHILD"

// canaryScenario is one gateway behaviour met with one set of credentials.
type canaryScenario struct {
	mode string // see canaryGateway
	sso  bool   // every credential, or only the virtual key and session token
}

var canaryScenarios = []canaryScenario{
	{"ok", true},
	{"error", true},
	{"expired", true},
	{"revoked", true},
	{"ok", false},
	{"error", false},
}

// canaryRow is one invocation, after the global flags.
type canaryRow struct {
	command string // split on spaces
	stdin   string
	setup   string // a command run first
}

// TestSecretCanary runs the non-interactive commands of canaryRows holding unique
// credentials, with table output and with JSON output and --debug, against a
// gateway that echoes what it was sent on errors. No credential may reach the output or a file, except the
// files configure writes (virtual key) and the stdout of auth print-token.
//
// Not run: the launcher (bare 'bifrost' and 'launch'), 'update' and browser
// login ('auth login' without --username, 'auth print-token --browser-login').
//
// Each scenario runs in its own child process: output which bypasses the
// Runner's streams is searched too, and the scenarios, which change the
// environment, can run at once. All of them must finish within 30 seconds.
func TestSecretCanary(t *testing.T) {
	if index := os.Getenv(canaryChild); index != "" {
		scenario, err := strconv.Atoi(index)
		if err != nil {
			t.Fatal(err)
		}
		runCanaryScenario(t, canaryScenarios[scenario], canaryRows())
		return
	}
	covered := map[string]bool{}
	for _, row := range canaryRows() {
		name, _, _ := strings.Cut(row.command, " ")
		covered[name] = true
	}
	for _, name := range slices.Sorted(maps.Keys(commandSpecs)) {
		if !covered[name] {
			t.Errorf("commandSpecs key %q has no canary row", name)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var running sync.WaitGroup
	for index := range canaryScenarios {
		running.Go(func() {
			child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSecretCanary$", "-test.v")
			child.Env = append(os.Environ(), canaryChild+"="+strconv.Itoa(index))
			child.WaitDelay = time.Second
			output, err := child.CombinedOutput()
			if err != nil || !bytes.Contains(output, []byte("--- PASS: TestSecretCanary")) {
				t.Errorf("canary scenario %v: %v, deadline: %v\n%s", canaryScenarios[index], err, ctx.Err(), output)
			} else if bytes.Contains(output, []byte(canaryMark)) {
				t.Errorf("canary scenario %v: a credential reached the process output:\n%s", canaryScenarios[index], output)
			}
		})
	}
	running.Wait()
}

// canaryRows lists the invocations of the canary.
func canaryRows() []canaryRow {
	rows := []canaryRow{
		{command: "auth status"},
		{command: "auth whoami"},
		{command: "auth print-token"},
		{command: "auth print-token --format claude-desktop --project-id p1"},
		{command: "auth login --username admin --password-stdin", stdin: canaryPassword},
		{command: "auth logout"},
		{command: "auth select-virtual-key vk-1"},
		{command: "auth clear-selection"},
		{command: "auth set-virtual-key --stdin", stdin: canaryTypedKey},
		{command: "auth set-management-key --stdin", stdin: canaryTypedKey},
		{command: "auth clear-virtual-key"},
		{command: "auth clear-management-key"},
		{command: "usage"},
		{command: "config get"},
		{command: "config set default-model test/model"},
		{command: "config unset default-model"},
		{command: "status"},
		{command: "doctor"},
		{command: "request GET /v1/models"},
		{command: "request GET /api/version --auth none"},
		{command: "request GET /api/agent/virtual-keys --auth agent"},
		{command: "request POST /v1/chat/completions --body {} --stream"},
		{command: "http request GET /api/teams"},
		{command: "api list"},
		{command: "api call listModels"},
		{command: "api call listProviders --stream"},
		{command: "api call listProviders --dry-run"},
		{command: "chat test/model --message hi"},
		{command: "chat test/model --message hi --stream"},
		{command: "infer embeddings --body {}"},
		{command: "infer embeddings --body {} --stream"},
		{command: "opencode --model test/model"}, // a harness alias
		{command: "unconfigure claude", setup: "configure claude --model test/model"},
		{command: "configure vscode --no-browser"}, // no harness, so not in the loop below
		{command: "unconfigure vscode", setup: "configure vscode --no-browser"},
		{command: "keys list"},
		{command: "keys generate --name dev"},
		// One resource command per auth mode: management, inference, agent, none.
		{command: "teams list"},
		{command: "models list"},
		{command: "virtual-keys assigned"},
		{command: "license status"},
		{command: "credentials create openai --name n --value-stdin", stdin: canaryProviderKey},
		{command: "credentials create openai --name n --dry-run"},
		{command: "context list"},
		{command: "context show"},
		{command: "context models"},
		{command: "context set-model opus test/model"},
		{command: "context unset-model opus"},
		{command: "context add other --base-url https://other.example"},
		{command: "context use canary"},
		{command: "context delete canary --yes"},
		{command: "resources list"},
		{command: "completion bash"},
		{command: "help"},
		{command: "version"},
	}
	for _, id := range harness.IDs() {
		rows = append(rows,
			canaryRow{command: "run " + id + " --model test/model"},
			canaryRow{command: "configure " + id + " --model test/model"})
	}
	return rows
}

// stubAgents puts a stub of every agent alone on PATH, so none starts for real.
func stubAgents(t *testing.T) {
	t.Helper()
	stubs := t.TempDir()
	for _, id := range harness.IDs() {
		agent, _ := harness.Get(id)
		name, script := agent.Binary, "#!/bin/sh\nexit 0\n"
		if goruntime.GOOS == "windows" {
			name, script = name+".cmd", "@exit /b 0\r\n"
		}
		if err := os.WriteFile(filepath.Join(stubs, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", stubs)
}

// runCanaryScenario runs every row with table output, then as JSON with --debug.
func runCanaryScenario(t *testing.T, scenario canaryScenario, rows []canaryRow) {
	stubAgents(t)
	t.Setenv("SHELL", "/bin/bash")

	credentials := map[secrets.Kind]string{secrets.VirtualKey: canaryVirtualKey, secrets.SessionToken: canarySessionToken}
	if scenario.sso {
		maps.Copy(credentials, map[secrets.Kind]string{
			secrets.ManagementKey: canaryManagementKey, secrets.AgentToken: canaryAgentToken,
			secrets.AgentRefreshToken: canaryRefreshToken, secrets.AgentUser: `{"email":"user@example.com"}`,
			secrets.AgentVirtualKeyID: "vk-1",
		})
	}
	var refreshes atomic.Int32
	gateway := canaryGateway(t, scenario.mode, &refreshes)
	defer gateway.Close()
	redacted := false
	for _, row := range rows {
		for _, globals := range []string{"", "--output json --debug "} {
			label := globals + row.command
			t.Log(label) // names the row a scenario was on when it was killed
			store := memorySecretStore{}
			for kind, value := range credentials {
				store["canary:"+string(kind)] = value
			}
			printed, err := runCanaryRow(t, label, gateway.URL, store, globals, row)
			redacted = redacted || strings.Contains(printed, "[redacted]")
			// A row that cannot work even here would leave nothing to search.
			if scenario.mode == "ok" && scenario.sso && err != nil {
				t.Errorf("%s: %v", label, err)
			}
		}
	}
	if scenario.mode == "error" && !redacted {
		t.Error("no gateway echo was printed")
	}
	if (scenario.mode == "expired" || scenario.mode == "revoked") && refreshes.Load() == 0 {
		t.Error("no session was refreshed")
	}
}

// runCanaryRow runs one row in a fresh home and temporary directory, searches
// what it printed and left behind, and returns the printed text.
func runCanaryRow(t *testing.T, label, gateway string, store memorySecretStore, globals string, row canaryRow) (string, error) {
	t.Helper()
	root := t.TempDir()
	home, tmp := filepath.Join(root, "home"), filepath.Join(root, "tmp")
	statePath := filepath.Join(home, ".bifrost", "state.json")
	state, err := json.Marshal(&config.State{
		Profiles:      []config.Profile{{ID: "canary", Name: "canary", BaseURL: gateway}},
		LastProfileID: "canary",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Not config.SaveState: it syncs to disk, and hundreds of concurrent syncs
	// stall every scenario.
	if err := os.MkdirAll(filepath.Dir(statePath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, state, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		t.Fatal(err)
	}
	testenv.SetHome(t, home)
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, tmp)
	}
	t.Chdir(root)

	var printed strings.Builder
	var runErr error
	for _, command := range []string{row.setup, row.command} {
		if command == "" {
			continue
		}
		var stdout, stderr bytes.Buffer
		runner := &Runner{
			In: strings.NewReader(row.stdin + "\n"), Out: &stdout, ErrOut: &stderr,
			Build: BuildInfo{Version: "test"}, Secrets: store, StatePath: statePath,
		}
		runErr = runner.Run(context.Background(), strings.Fields(globals+command))
		if runErr != nil {
			fmt.Fprintf(&stderr, "bifrost: %v\n", runErr)
		}
		visible := stdout.String()
		if strings.HasPrefix(command, "auth print-token") {
			visible = strings.NewReplacer(canaryAgentToken, "", canaryRotatedToken, "").Replace(visible)
		}
		if strings.Contains(visible+stderr.String(), canaryMark) {
			t.Errorf("%s: a credential was printed:\n%s%s", label, stdout.String(), stderr.String())
		}
		printed.WriteString(stdout.String() + stderr.String())
	}

	var configured []string
	// VS Code never holds the key, so its file is searched whole.
	if agent, ok := strings.CutPrefix(row.command, "configure "); ok && !strings.HasPrefix(agent, vscodeAgent) {
		agent, _, _ = strings.Cut(agent, " ")
		if configured, err = nativeConfigPaths(agent); err != nil {
			t.Fatal(err)
		}
	}
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		body, err := os.ReadFile(path)
		if slices.Contains(configured, path) {
			body = bytes.ReplaceAll(body, []byte(canaryVirtualKey), nil)
		}
		if bytes.Contains(body, []byte(canaryMark)) {
			t.Errorf("%s: a credential was left in %s", label, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return printed.String(), runErr
}

// canaryGateway answers like a gateway. On an error status it echoes the
// request, the worst a gateway can do with a credential. "error" fails every
// request; "expired" rejects the first agent token and refreshes it; "revoked"
// rejects the token and the refresh.
func canaryGateway(t *testing.T, mode string, refreshes *atomic.Int32) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		refresh := request.URL.Path == "/api/agent/auth/refresh"
		if refresh {
			refreshes.Add(1)
		}
		status := http.StatusOK
		switch {
		case mode == "error":
			status = http.StatusInternalServerError
		case (mode == "expired" || mode == "revoked") && request.Header.Get("Authorization") == "Bearer "+canaryAgentToken:
			status = http.StatusUnauthorized
		case mode == "revoked" && refresh:
			status = http.StatusBadRequest
		}
		if status != http.StatusOK {
			echo := bytes.NewBuffer(body)
			_ = request.Header.Write(echo)
			// Printed errors are cut at 1024 bytes, which would hide a leak.
			if echo.Len() > 1024 {
				t.Errorf("echo of %s is %d bytes", request.URL.Path, echo.Len())
			}
			writer.WriteHeader(status)
			_, _ = writer.Write(echo.Bytes())
			return
		}
		response := `{}`
		switch request.URL.Path {
		case "/api/agent/auth/status":
			response = `{"idp_configured":true}`
		case "/api/agent/auth/refresh":
			response = fmt.Sprintf(`{"agent_access_token":%q,"refresh_token":%q}`, canaryRotatedToken, canaryRotatedRefresh)
		case "/api/agent/virtual-keys":
			response = `{"virtual_keys":[{"id":"vk-1","name":"one","is_active":true}]}`
		case "/v1/models":
			response = `{"data":[{"id":"test/model","max_input_tokens":1000,"max_output_tokens":100}]}`
		case "/api/session/login":
			http.SetCookie(writer, &http.Cookie{Name: "token", Value: canaryCookie})
		}
		_, _ = io.WriteString(writer, response)
	}))
}
