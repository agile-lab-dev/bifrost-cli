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
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/testenv"
)

// vscodeModels lists two chat models, out of order, and one embedding model.
const vscodeModels = `{"data":[
 {"id":"b/chat","max_input_tokens":2000,"max_output_tokens":200},
 {"id":"a/chat","max_input_tokens":1000,"max_output_tokens":100},
 {"id":"a/embed","max_input_tokens":500}]}`

// vscodeHandMade is a user's own file: comments, another provider, and a Bifrost entry.
const vscodeHandMade = `[
	// kept by VS Code
	{"name":"Copilot","vendor":"copilot","settings":{"gpt":{"effort":"high"}}},
	{"name":"Bifrost","vendor":"customendpoint","apiKey":"${input:chat.lm.secret.0a0a0a0a}",
	 "apiType":"responses","models":[{"id":"old"}],"settings":{"a/chat":{"effort":"low"}}},
]`

type vscodeFixture struct {
	t        *testing.T
	runner   *Runner
	out      *bytes.Buffer
	secrets  memorySecretStore
	path     string
	models   string
	status   int
	requests []*http.Request
	opened   []string
	onList   func() // runs while the model list is being served
}

// newVSCodeFixture isolates the VS Code user directory and serves a model list.
func newVSCodeFixture(t *testing.T) *vscodeFixture {
	t.Helper()
	home := t.TempDir()
	testenv.SetHome(t, home)
	userDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	fixture := &vscodeFixture{t: t, path: filepath.Join(userDir, "Code", "User", "chatLanguageModels.json"), models: vscodeModels, status: http.StatusOK}
	fixture.runner, fixture.out, fixture.secrets = newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		fixture.requests = append(fixture.requests, request)
		if fixture.onList != nil {
			fixture.onList()
		}
		response := jsonResponse(request, fixture.models)
		response.StatusCode = fixture.status
		return response, nil
	}))
	fixture.runner.OpenBrowser = func(target string) error {
		fixture.opened = append(fixture.opened, target)
		return nil
	}
	fixture.secrets["test:virtual-key"] = "sk-bf-vscode"
	return fixture
}

func (f *vscodeFixture) run(args ...string) error {
	f.out.Reset()
	return f.runner.Run(context.Background(), args)
}

func (f *vscodeFixture) mustRun(args ...string) string {
	f.t.Helper()
	f.out.Reset()
	runOK(f.t, f.runner, args...)
	return f.out.String()
}

func (f *vscodeFixture) write(body string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(f.path, []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *vscodeFixture) read() []byte {
	f.t.Helper()
	body, err := os.ReadFile(f.path)
	if err != nil {
		f.t.Fatal(err)
	}
	return body
}

// entries decodes the written file, which carries no comments.
func (f *vscodeFixture) entries() []map[string]any {
	f.t.Helper()
	var entries []map[string]any
	if err := json.Unmarshal(f.read(), &entries); err != nil {
		f.t.Fatalf("decode %s: %v", f.path, err)
	}
	return entries
}

func (f *vscodeFixture) save(entries []map[string]any) {
	f.t.Helper()
	body, err := json.Marshal(entries)
	if err != nil {
		f.t.Fatal(err)
	}
	f.write(string(body))
}

func (f *vscodeFixture) entry(name string) map[string]any {
	f.t.Helper()
	for _, entry := range f.entries() {
		if entry["name"] == name {
			return entry
		}
	}
	return nil
}

func (f *vscodeFixture) modelIDs() []string {
	f.t.Helper()
	var ids []string
	entry := f.entry("Bifrost")
	if entry == nil {
		f.t.Fatal("no Bifrost entry")
	}
	for _, model := range entry["models"].([]any) {
		ids = append(ids, model.(map[string]any)["id"].(string))
	}
	return ids
}

func (f *vscodeFixture) receipt() string {
	return filepath.Join(filepath.Dir(f.runner.StatePath), "receipts", "test-vscode.json")
}

func (f *vscodeFixture) assertAbsent(paths ...string) {
	f.t.Helper()
	for _, path := range paths {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			f.t.Fatalf("unexpected file %s: %v", path, err)
		}
	}
}

// link makes the VS Code file a symlink to target.
func (f *vscodeFixture) link(target string) {
	f.t.Helper()
	if runtime.GOOS == "windows" {
		f.t.Skip("symlinks need privileges on Windows")
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.Symlink(target, f.path); err != nil {
		f.t.Fatal(err)
	}
}

func TestConfigureVSCodeMergesBifrostEntry(t *testing.T) {
	f := newVSCodeFixture(t)
	f.write(vscodeHandMade)
	output := f.mustRun("configure", "vscode")

	entries := f.entries()
	if len(entries) != 2 || entries[0]["name"] != "Copilot" || entries[1]["name"] != "Bifrost" {
		t.Fatalf("providers reordered or lost: %v", entries)
	}
	if want := map[string]any{"name": "Copilot", "vendor": "copilot", "settings": map[string]any{"gpt": map[string]any{"effort": "high"}}}; !reflect.DeepEqual(entries[0], want) {
		t.Fatalf("other provider changed: %v", entries[0])
	}
	var want map[string]any
	if err := json.Unmarshal([]byte(`{"name":"Bifrost","vendor":"customendpoint",
		"apiKey":"${input:chat.lm.secret.0a0a0a0a}","apiType":"chat-completions","models":[
		{"id":"a/chat","name":"a/chat","url":"https://gateway.example/openai/v1/chat/completions","toolCalling":true,"vision":true,"maxInputTokens":1000,"maxOutputTokens":100,"supportsReasoningEffort":["none","low","medium","high","xhigh","max"]},
		{"id":"b/chat","name":"b/chat","url":"https://gateway.example/openai/v1/chat/completions","toolCalling":true,"vision":true,"maxInputTokens":2000,"maxOutputTokens":200,"supportsReasoningEffort":["none","low","medium","high","xhigh","max"]}],
		"settings":{"a/chat":{"effort":"low"}}}`), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(entries[1], want) {
		t.Fatalf("Bifrost entry = %v", entries[1])
	}
	if !strings.Contains(output, "a/embed") {
		t.Fatalf("skipped model not reported: %s", output)
	}
	if len(f.requests) != 1 || f.requests[0].URL.Path != "/v1/models" || f.requests[0].Header.Get("x-bf-vk") != "sk-bf-vscode" {
		t.Fatalf("unexpected requests: %v", f.requests)
	}
	receipt, err := os.ReadFile(f.receipt())
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range [][]byte{f.read(), receipt} {
		if bytes.Contains(body, []byte("sk-bf-vscode")) {
			t.Fatal("virtual key was persisted")
		}
	}
	if info, err := os.Stat(f.path); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o644) {
		t.Fatalf("file mode not kept: %v %v", info, err)
	}
}

var allEfforts = []any{"none", "low", "medium", "high", "xhigh", "max"}

// effortModels covers a reporting model and each way of reporting nothing.
const effortModels = `{"data":[
 {"id":"a/listed","max_input_tokens":9,"max_output_tokens":9,"reasoning":{"supported_efforts":["low","high"]}},
 {"id":"b/none","max_input_tokens":9,"max_output_tokens":9},
 {"id":"c/nofield","max_input_tokens":9,"max_output_tokens":9,"reasoning":{}},
 {"id":"d/empty","max_input_tokens":9,"max_output_tokens":9,"reasoning":{"supported_efforts":[]}}]}`

var wantEfforts = map[string]any{
	"a/listed": []any{"low", "high"}, "b/none": allEfforts, "c/nofield": allEfforts, "d/empty": allEfforts,
}

func TestConfigureVSCodeListsReasoningEfforts(t *testing.T) {
	f := newVSCodeFixture(t)
	f.models = effortModels
	f.mustRun("configure", "vscode")
	got := map[string]any{}
	for _, item := range f.entry("Bifrost")["models"].([]any) {
		model := item.(map[string]any)
		got[model["id"].(string)] = model["supportsReasoningEffort"]
	}
	if !reflect.DeepEqual(got, wantEfforts) {
		t.Errorf("efforts = %v", got)
	}
}

// A chosen effort survives a rerun without --force.
func TestConfigureVSCodeRerunKeepsChosenEffort(t *testing.T) {
	f := newVSCodeFixture(t)
	f.mustRun("configure", "vscode")
	entries := f.entries()
	chosen := map[string]any{"a/chat": map[string]any{"reasoningEffort": "high"}}
	entries[0]["settings"] = chosen
	f.save(entries)
	f.mustRun("configure", "vscode")
	if got := f.entry("Bifrost")["settings"]; !reflect.DeepEqual(got, chosen) {
		t.Errorf("settings = %v", got)
	}
}

func TestConfigureVSCodeFiltersBySupportedMethods(t *testing.T) {
	f := newVSCodeFixture(t)
	// Every model has both limits except f/nolimits, so only the methods decide the rest.
	limits := `"max_input_tokens":5,"max_output_tokens":5`
	f.models = `{"data":[
		{"id":"a/bifrost","supported_methods":["chat_completion","responses"],` + limits + `},
		{"id":"b/cohere","supported_methods":["chat"],` + limits + `},
		{"id":"c/gemini","supported_methods":["generateContent","countTokens"],` + limits + `},
		{"id":"d/embed","supported_methods":["embedding"],` + limits + `},
		{"id":"e/embed","supported_methods":["embedContent"],` + limits + `},
		{"id":"f/nolimits","supported_methods":["chat_completion"]}]}`
	output := f.mustRun("configure", "vscode")
	if got := f.modelIDs(); !reflect.DeepEqual(got, []string{"a/bifrost", "b/cohere", "c/gemini"}) {
		t.Fatalf("models = %v", got)
	}
	if !strings.Contains(output, "d/embed, e/embed, f/nolimits") {
		t.Fatalf("skipped models not reported: %s", output)
	}
}

func TestConfigureVSCodeModelFlag(t *testing.T) {
	f := newVSCodeFixture(t)
	t.Setenv("BIFROST_MODEL", "b/chat")
	f.mustRun("configure", "vscode")
	if got := f.modelIDs(); !reflect.DeepEqual(got, []string{"a/chat", "b/chat"}) {
		t.Fatalf("BIFROST_MODEL narrowed the list: %v", got)
	}
	f.mustRun("configure", "vscode", "--model", "b/chat")
	if got := f.modelIDs(); !reflect.DeepEqual(got, []string{"b/chat"}) {
		t.Fatalf("models = %v", got)
	}
	f.mustRun("configure", "vscode", "--model", "b/chat", "--model", "a/chat", "--model", "b/chat")
	if got := f.modelIDs(); !reflect.DeepEqual(got, []string{"a/chat", "b/chat"}) {
		t.Fatalf("models = %v", got)
	}
	before := f.read()
	for _, model := range []string{"missing/model", "a/embed"} {
		if err := f.run("configure", "vscode", "--model", "a/chat", "--model", model); err == nil || !strings.Contains(err.Error(), model) {
			t.Fatalf("%s: err = %v", model, err)
		}
	}
	if !bytes.Equal(before, f.read()) {
		t.Fatal("rejected model changed the file")
	}
}

func TestConfigureVSCodeCreatesMissingFile(t *testing.T) {
	f := newVSCodeFixture(t)
	f.mustRun("configure", "vscode")
	key, _ := f.entry("Bifrost")["apiKey"].(string)
	if !regexp.MustCompile(`^\$\{input:chat\.lm\.secret\.[0-9a-f]{8}\}$`).MatchString(key) {
		t.Fatalf("apiKey = %q", key)
	}
	if info, err := os.Stat(f.path); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
		t.Fatalf("new file mode: %v %v", info, err)
	}
	f.mustRun("unconfigure", "vscode")
	if entries := f.entries(); len(entries) != 0 {
		t.Fatalf("entries after unconfigure: %v", entries)
	}
	f.assertAbsent(f.receipt())
	if err := f.run("unconfigure", "vscode"); err == nil {
		t.Fatal("second unconfigure succeeded")
	}
}

func TestConfigureVSCodeRerunChangesNothing(t *testing.T) {
	f := newVSCodeFixture(t)
	f.write(`[]`)
	first := f.mustRun("configure", "vscode")
	if !strings.Contains(first, "Update API Key") {
		t.Fatalf("first run printed no key steps: %s", first)
	}
	body, past := f.read(), time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(f.path, past, past); err != nil {
		t.Fatal(err)
	}
	second := f.mustRun("configure", "vscode")
	info, err := os.Stat(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(body, f.read()) || !info.ModTime().Equal(past) {
		t.Fatal("rerun rewrote an unchanged file")
	}
	if strings.Contains(second, "Update API Key") {
		t.Fatalf("rerun asked for the key again: %s", second)
	}
}

func TestUnconfigureVSCodeRestoresOnlyItsEntry(t *testing.T) {
	for name, original := range map[string]string{"existing entry": vscodeHandMade, "no entry": `[{"name":"Copilot","vendor":"copilot"}]`} {
		t.Run(name, func(t *testing.T) {
			f := newVSCodeFixture(t)
			f.write(original)
			f.mustRun("configure", "vscode")
			// A rerun must not replace the first original.
			f.mustRun("configure", "vscode", "--model", "a/chat")

			// What VS Code does afterwards: Update API Key, per-model choices, a new provider.
			entries := f.entries()
			bifrost := entries[len(entries)-1]
			bifrost["apiKey"] = "${input:chat.lm.secret.1b1b1b1b}"
			bifrost["settings"] = map[string]any{"a/chat": map[string]any{"effort": "max"}}
			f.save(append(entries, map[string]any{"name": "Later", "vendor": "ollama"}))

			f.mustRun("unconfigure", "vscode")
			if f.entry("Later") == nil || f.entry("Copilot") == nil {
				t.Fatalf("other providers lost: %v", f.entries())
			}
			restored := f.entry("Bifrost")
			if name == "no entry" {
				if restored != nil {
					t.Fatalf("entry not removed: %v", restored)
				}
				return
			}
			want := map[string]any{
				"name": "Bifrost", "vendor": "customendpoint", "apiType": "responses",
				"apiKey":   "${input:chat.lm.secret.1b1b1b1b}",
				"models":   []any{map[string]any{"id": "old"}},
				"settings": map[string]any{"a/chat": map[string]any{"effort": "max"}},
			}
			if !reflect.DeepEqual(restored, want) {
				t.Fatalf("restored = %v", restored)
			}
		})
	}
}

func TestVSCodeRefusesEditedEntry(t *testing.T) {
	edits := map[string]func(f *vscodeFixture){
		"edited": func(f *vscodeFixture) {
			entries := f.entries()
			entries[1]["models"].([]any)[0].(map[string]any)["vision"] = false
			f.save(entries)
		},
		"removed": func(f *vscodeFixture) { f.save(f.entries()[:1]) },
	}
	for name, edit := range edits {
		t.Run(name, func(t *testing.T) {
			f := newVSCodeFixture(t)
			f.write(vscodeHandMade)
			f.mustRun("configure", "vscode")
			edit(f)
			edited := f.read()
			for _, command := range []string{"unconfigure", "configure"} {
				if err := f.run(command, "vscode"); err == nil || !strings.Contains(err.Error(), "changed after Bifrost configured it") {
					t.Fatalf("%s: err = %v", command, err)
				}
				if !bytes.Equal(edited, f.read()) {
					t.Fatalf("%s overwrote a user edit", command)
				}
			}
			f.mustRun("configure", "vscode", "--force")
			if got := f.modelIDs(); len(got) != 2 {
				t.Fatalf("models = %v", got)
			}
			edit(f)
			f.mustRun("unconfigure", "vscode", "--force")
			if restored := f.entry("Bifrost"); restored == nil || restored["apiType"] != "responses" {
				t.Fatalf("restored = %v", restored)
			}
		})
	}
}

func TestConfigureVSCodeMalformedFileStaysUntouched(t *testing.T) {
	for _, body := range []string{`[{"name":`, `{"name":"Bifrost"}`} {
		f := newVSCodeFixture(t)
		f.write(body)
		if err := f.run("configure", "vscode"); err == nil || !strings.Contains(err.Error(), "parse") {
			t.Fatalf("%q: err = %v", body, err)
		}
		if got := string(f.read()); got != body {
			t.Fatalf("file changed: %q", got)
		}
		f.assertAbsent(f.receipt())
	}
}

func TestConfigureVSCodeFailuresWriteNothing(t *testing.T) {
	cases := map[string]struct {
		change func(f *vscodeFixture)
		args   []string
		want   string
	}{
		"gateway rejects":  {change: func(f *vscodeFixture) { f.status = http.StatusUnauthorized }, want: "401"},
		"no chat models":   {change: func(f *vscodeFixture) { f.models = `{"data":[{"id":"a/embed"}]}` }, want: "no chat models"},
		"project id":       {args: []string{"--project-id", "p"}, want: "project-id"},
		"project name":     {args: []string{"--project-name", "p"}, want: "project-name"},
		"stray argument":   {args: []string{"extra"}, want: "unexpected configure arguments"},
		"empty model flag": {args: []string{"--model", " "}, want: "model"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			f := newVSCodeFixture(t)
			if test.change != nil {
				test.change(f)
			}
			err := f.run(append([]string{"configure", "vscode"}, test.args...)...)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("err = %v, want %q", err, test.want)
			}
			f.assertAbsent(f.path, f.receipt())
		})
	}
}

func TestConfigureVSCodeUnwritableFileLeavesNoReceipt(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs POSIX directory permissions")
	}
	f := newVSCodeFixture(t)
	f.write(`[]`)
	dir := filepath.Dir(f.path)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if err := f.run("configure", "vscode"); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("err = %v", err)
	}
	f.assertAbsent(f.receipt())
}

func TestConfigureVSCodeKeyPage(t *testing.T) {
	const page = "https://gateway.example/workspace/governance/virtual-keys"
	sso := func(t *testing.T) *vscodeFixture {
		f := newVSCodeFixture(t)
		delete(f.secrets, "test:virtual-key")
		f.secrets["test:agent-token"] = "sso-session-token"
		return f
	}
	t.Run("SSO only opens the page once", func(t *testing.T) {
		f := sso(t)
		output := f.mustRun("configure", "vscode")
		if !reflect.DeepEqual(f.opened, []string{page}) || !strings.Contains(output, page) || !strings.Contains(output, "Update API Key") {
			t.Fatalf("opened = %v, output = %s", f.opened, output)
		}
		if got := f.requests[0].Header.Get("Authorization"); got != "Bearer sso-session-token" {
			t.Fatalf("Authorization = %q", got)
		}
		if bytes.Contains(f.read(), []byte("sso-session-token")) {
			t.Fatal("SSO token was persisted")
		}
		f.mustRun("configure", "vscode")
		if len(f.opened) != 1 {
			t.Fatalf("rerun opened the page again: %v", f.opened)
		}
	})
	t.Run("no-browser prints only", func(t *testing.T) {
		f := sso(t)
		output := f.mustRun("configure", "vscode", "--no-browser")
		if len(f.opened) != 0 || !strings.Contains(output, page) {
			t.Fatalf("opened = %v, output = %s", f.opened, output)
		}
	})
	t.Run("browser failure is not an error", func(t *testing.T) {
		f := sso(t)
		f.runner.OpenBrowser = func(string) error { return errors.New("no display") }
		if output := f.mustRun("configure", "vscode"); !strings.Contains(output, page) {
			t.Fatalf("output = %s", output)
		}
	})
	t.Run("virtual key keeps the browser closed", func(t *testing.T) {
		f := newVSCodeFixture(t)
		output := f.mustRun("configure", "vscode")
		if len(f.opened) != 0 || strings.Contains(output, page) || !strings.Contains(output, "Update API Key") {
			t.Fatalf("opened = %v, output = %s", f.opened, output)
		}
	})
}

func TestConfigureVSCodeRefusesSecondContext(t *testing.T) {
	f := newVSCodeFixture(t)
	state, err := config.LoadState(f.runner.StatePath)
	if err != nil {
		t.Fatal(err)
	}
	state.Profiles = append(state.Profiles, config.Profile{ID: "other", Name: "Other", BaseURL: "https://other.example"})
	if err := config.SaveState(f.runner.StatePath, state); err != nil {
		t.Fatal(err)
	}
	f.secrets["other:virtual-key"] = "sk-bf-other"
	f.mustRun("configure", "vscode")
	configured := f.read()
	err = f.run("--context", "other", "configure", "vscode", "--force")
	if err == nil || !strings.Contains(err.Error(), "bifrost --context test unconfigure vscode") || !strings.Contains(err.Error(), "bifrost context add test ") {
		t.Fatalf("err = %v", err)
	}
	if !bytes.Equal(configured, f.read()) {
		t.Fatal("second context changed the file")
	}
	f.mustRun("--context", "test", "unconfigure", "vscode")
	f.mustRun("--context", "other", "configure", "vscode")
}

func TestConfigureVSCodeKeepsSymlink(t *testing.T) {
	f := newVSCodeFixture(t)
	target := filepath.Join(t.TempDir(), "models.json")
	if err := os.WriteFile(target, []byte(`[]`), 0o600); err != nil {
		t.Fatal(err)
	}
	f.link(target)
	for _, command := range []string{"configure", "unconfigure"} {
		f.mustRun(command, "vscode")
		if link, err := os.Readlink(f.path); err != nil || link != target {
			t.Fatalf("%s replaced the symlink: %q %v", command, link, err)
		}
	}
}

func TestVSCodeUsageListsAgent(t *testing.T) {
	f := newVSCodeFixture(t)
	for want, args := range map[string][]string{"configure vscode": {"configure", "--help"}, "|vscode> [--force]": {"unconfigure", "--help"}, "VS Code": {"help"}} {
		if output := f.mustRun(args...); !strings.Contains(output, want) {
			t.Fatalf("%v does not mention VS Code: %s", args, output)
		}
	}
	f.runner.ErrOut = io.Discard
	f.mustRun("configure", "vscode", "--help")
	f.mustRun("unconfigure", "vscode", "--help")
	f.assertAbsent(f.path, f.receipt())
}

func TestConfigureVSCodeRefusalForAdHocGateway(t *testing.T) {
	f := newVSCodeFixture(t)
	t.Setenv("BIFROST_VIRTUAL_KEY", "sk-bf-adhoc")
	f.mustRun("--base-url", "https://adhoc.example", "configure", "vscode")
	err := f.run("--context", "test", "configure", "vscode")
	if err == nil || !strings.Contains(err.Error(), "bifrost --base-url <url> unconfigure vscode") {
		t.Fatalf("err = %v", err)
	}
	f.mustRun("--base-url", "https://adhoc.example", "unconfigure", "vscode")
}

func TestConfigureVSCodeKeepsEditMadeWhileListing(t *testing.T) {
	f := newVSCodeFixture(t)
	f.write(`[]`)
	f.onList = func() { f.write(`[{"name":"Mine","vendor":"ollama"}]`) }
	f.mustRun("configure", "vscode")
	if f.entry("Mine") == nil || f.entry("Bifrost") == nil {
		t.Fatalf("providers = %v", f.entries())
	}
}

func TestConfigureVSCodeKeepsDanglingSymlink(t *testing.T) {
	f := newVSCodeFixture(t)
	target := filepath.Join(t.TempDir(), "unmounted", "models.json")
	f.link(target)
	if err := f.run("configure", "vscode"); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("err = %v", err)
	}
	if link, err := os.Readlink(f.path); err != nil || link != target {
		t.Fatalf("symlink replaced: %q %v", link, err)
	}
	f.assertAbsent(f.receipt())
}

// A kept key reference must not move to another gateway without notice.
func TestVSCodeWarnsWhenKeyCrossesGateways(t *testing.T) {
	const original = `[{"name":"Bifrost","vendor":"customendpoint","apiKey":"${input:chat.lm.secret.0a0a0a0a}",
		"models":[{"id":"old","url":"https://old.example/openai/v1/chat/completions"}]}]`
	f := newVSCodeFixture(t)
	f.write(original)
	if output := f.mustRun("configure", "vscode"); !strings.Contains(output, "https://old.example") || !strings.Contains(output, "Update API Key") {
		t.Fatalf("no warning: %s", output)
	}
	if output := f.mustRun("configure", "vscode"); strings.Contains(output, "Update API Key") {
		t.Fatalf("warned for the same gateway: %s", output)
	}
	// The key was never replaced, so the original entry gets its own key back.
	if output := f.mustRun("unconfigure", "vscode"); strings.Contains(output, "Update API Key") {
		t.Fatalf("warned for an unchanged key: %s", output)
	}
	f.write(original)
	f.mustRun("configure", "vscode")
	entries := f.entries()
	entries[0]["apiKey"] = "${input:chat.lm.secret.1b1b1b1b}"
	f.save(entries)
	if output := f.mustRun("unconfigure", "vscode"); !strings.Contains(output, "https://old.example") || !strings.Contains(output, "Update API Key") {
		t.Fatalf("no warning on restore: %s", output)
	}
}

func TestConfigureVSCodeEscapesSkippedModelIDs(t *testing.T) {
	f := newVSCodeFixture(t)
	f.models = `{"data":[{"id":"a/chat","max_input_tokens":1,"max_output_tokens":1},{"id":"b\u001b[2J\nforged"}]}`
	output := f.mustRun("configure", "vscode")
	if strings.Contains(output, "\x1b") || strings.Contains(output, "\nforged") || !strings.Contains(output, `b\x1b[2J\nforged`) {
		t.Fatalf("output = %q", output)
	}
}

func TestConfigureVSCodeHandsOverTheKey(t *testing.T) {
	const onClipboard = "The virtual key is on your clipboard."
	const page = "https://gateway.example/workspace/governance/virtual-keys"
	focus := []string{"vscode://"}
	interactive := func(t *testing.T) (*vscodeFixture, *[]string) {
		f := newVSCodeFixture(t)
		copied := &[]string{}
		f.runner.atTerminal = func() bool { return true }
		f.runner.copyToClipboard = func(text string) error {
			*copied = append(*copied, text)
			return nil
		}
		return f, copied
	}
	assert := func(t *testing.T, f *vscodeFixture, copied *[]string, wantCopied, wantOpened []string) {
		t.Helper()
		if !slices.Equal(*copied, wantCopied) || !slices.Equal(f.opened, wantOpened) {
			t.Fatalf("copied = %v, opened = %v", *copied, f.opened)
		}
		if got := strings.Contains(f.out.String(), onClipboard); got != (len(wantCopied) > 0) {
			t.Fatalf("output = %s", f.out)
		}
		if strings.Contains(f.out.String(), "sk-bf-vscode") {
			t.Fatal("the key was printed")
		}
	}
	key := []string{"sk-bf-vscode"}

	t.Run("new key reference", func(t *testing.T) {
		f, copied := interactive(t)
		f.mustRun("configure", "vscode")
		assert(t, f, copied, key, focus)
	})
	t.Run("gateway changed", func(t *testing.T) {
		f, copied := interactive(t)
		f.save([]map[string]any{{
			"name": "Bifrost", "vendor": "customendpoint", "apiKey": "${input:chat.lm.secret.0a0a0a0a}",
			"models": []any{map[string]any{"url": "https://old.example/v1"}},
		}})
		f.mustRun("configure", "vscode")
		assert(t, f, copied, key, focus)
	})
	t.Run("nothing to paste", func(t *testing.T) {
		f, copied := interactive(t)
		f.mustRun("configure", "vscode")
		*copied, f.opened = nil, nil
		f.mustRun("configure", "vscode")
		assert(t, f, copied, nil, nil)
	})
	t.Run("not a terminal", func(t *testing.T) {
		f, copied := interactive(t)
		f.runner.atTerminal = nil
		f.mustRun("configure", "vscode")
		assert(t, f, copied, nil, nil)
	})
	t.Run("SSO only", func(t *testing.T) {
		f, copied := interactive(t)
		delete(f.secrets, "test:virtual-key")
		f.secrets["test:agent-token"] = "sso-session-token"
		f.mustRun("configure", "vscode")
		assert(t, f, copied, nil, []string{page})
	})
	t.Run("no-clipboard", func(t *testing.T) {
		f, copied := interactive(t)
		f.mustRun("configure", "vscode", "--no-clipboard")
		assert(t, f, copied, nil, focus)
	})
	t.Run("no-browser", func(t *testing.T) {
		f, copied := interactive(t)
		f.mustRun("configure", "vscode", "--no-browser")
		assert(t, f, copied, key, nil)
	})
	t.Run("copy and open failures", func(t *testing.T) {
		f, _ := interactive(t)
		f.runner.copyToClipboard = func(string) error { return errors.New("no clipboard") }
		f.runner.OpenBrowser = func(string) error { return errors.New("no display") }
		output := f.mustRun("configure", "vscode")
		if strings.Contains(output, onClipboard) || !strings.Contains(output, "Update API Key") {
			t.Fatalf("output = %s", output)
		}
	})
}

func TestVSCodeKeyBanner(t *testing.T) {
	if got := vscodeKeyBanner(false); got != vscodeKeySteps {
		t.Fatalf("plain = %q", got)
	}
	banner := vscodeKeyBanner(true)
	for i, action := range vscodeKeyActions {
		if !strings.Contains(banner, strconv.Itoa(i+1)+"."+styleReset+" "+action) {
			t.Fatalf("banner = %q", banner)
		}
	}
	if !strings.Contains(banner, "\x1b[") || !strings.Contains(banner, "ACTION NEEDED") {
		t.Fatalf("banner = %q", banner)
	}
}

func TestConfigureVSCodeSuggestsStoringAKey(t *testing.T) {
	const hint = "bifrost auth set-virtual-key"
	f := newVSCodeFixture(t)
	delete(f.secrets, "test:virtual-key")
	f.secrets["test:agent-token"] = "sso-session-token"
	f.runner.atTerminal = func() bool { return true }
	if output := f.mustRun("configure", "vscode"); !strings.Contains(output, hint) || strings.Contains(output, "\x1b[") {
		t.Fatalf("output = %q", output)
	}
}

// The key page is printed without user info and opened with it.
func TestConfigureVSCodePrintsKeyPageWithoutUserInfo(t *testing.T) {
	f := newVSCodeFixture(t)
	state, err := config.LoadState(f.runner.StatePath)
	if err != nil {
		t.Fatal(err)
	}
	state.Profiles[0].BaseURL = "https://canary:canary@gateway.example"
	if err := config.SaveState(f.runner.StatePath, state); err != nil {
		t.Fatal(err)
	}
	delete(f.secrets, "test:virtual-key")
	f.secrets["test:agent-token"] = "ck-bf-agent-vscode"

	output := f.mustRun("configure", "vscode")

	const page = "gateway.example/workspace/governance/virtual-keys"
	if strings.Contains(output, "canary") || !strings.Contains(output, "https://"+page) {
		t.Errorf("output = %q", output)
	}
	if !slices.Equal(f.opened, []string{"https://canary:canary@" + page}) {
		t.Errorf("opened = %q, want the URL as configured", f.opened)
	}
}
