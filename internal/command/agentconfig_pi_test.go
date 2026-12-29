package command

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/testenv"
)

// piFixture configures Pi in a temporary home.
type piFixture struct {
	t                      *testing.T
	runner                 *Runner
	secrets                memorySecretStore
	models, settings, auth string
	extension, receipt     string
}

func newPiFixture(t *testing.T) *piFixture {
	t.Helper()
	testenv.SetHome(t, t.TempDir())
	dir := filepath.Join(t.TempDir(), "agent")
	t.Setenv("PI_CODING_AGENT_DIR", dir)
	f := &piFixture{
		t: t, models: filepath.Join(dir, "models.json"), settings: filepath.Join(dir, "settings.json"),
		auth: filepath.Join(dir, "auth.json"), extension: filepath.Join(dir, "extensions", "bifrost-auth.ts"),
	}
	f.runner, _, f.secrets = newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.URL.Path != "/v1/models" {
			t.Errorf("unexpected request to %s", request.URL.Path)
		}
		return jsonResponse(request, `{"data":[]}`), nil
	}))
	f.receipt = filepath.Join(filepath.Dir(f.runner.StatePath), "receipts", "test-pi.json")
	return f
}

func (f *piFixture) run(args ...string) error { return f.runner.Run(context.Background(), args) }

func (f *piFixture) must(args ...string) {
	f.t.Helper()
	if err := f.run(args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *piFixture) write(path, body string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

// read returns a file's content, or "" if it does not exist.
func (f *piFixture) read(path string) string {
	f.t.Helper()
	body, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		f.t.Fatal(err)
	}
	return string(body)
}

func TestConfigurePiStoresNoCredential(t *testing.T) {
	for name, stored := range map[string]struct{ kind, value string }{
		"session":     {"test:agent-token", "ck-bf-agent-secret"},
		"virtual key": {"test:virtual-key", "sk-bf-secret"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newPiFixture(t)
			f.secrets[stored.kind] = stored.value
			var sent []string
			f.runner.HTTPClient.Transport = testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
				sent = append(sent, request.Header.Get("Authorization")+request.Header.Get("x-bf-vk"))
				if request.URL.Path != "/v1/models" {
					t.Errorf("unexpected request to %s", request.URL.Path)
				}
				return jsonResponse(request, `{"data":[]}`), nil
			})
			const auth = `{"other":{"type":"api_key","key":"keep"}}`
			f.write(f.auth, auth)
			f.must("configure", "pi", "--model", "p/m")
			// The model list needs the credential.
			if len(sent) != 1 || !strings.Contains(sent[0], stored.value) {
				t.Fatalf("model list sent %q", sent)
			}
			if f.read(f.auth) != auth {
				t.Fatalf("auth.json = %s", f.read(f.auth))
			}
			if !strings.Contains(f.read(f.extension), `"--context=test","--base-url=","auth","print-token","--allow-virtual-key"`) {
				t.Fatalf("extension = %s", f.read(f.extension))
			}
			for _, path := range []string{f.models, f.settings, f.extension, f.receipt} {
				if strings.Contains(f.read(path), stored.value) {
					t.Fatalf("%s holds the credential", path)
				}
			}
			f.must("unconfigure", "pi")
			if f.read(f.models)+f.read(f.settings)+f.read(f.extension) != "" || f.read(f.auth) != auth {
				t.Fatal("files not restored")
			}
		})
	}
}

func TestConfigurePiNeedsACredential(t *testing.T) {
	f := newPiFixture(t)
	if err := f.run("configure", "pi", "--model", "p/m"); err == nil {
		t.Fatal("configured without a credential")
	}
	if f.read(f.models)+f.read(f.settings)+f.read(f.extension)+f.read(f.receipt) != "" {
		t.Fatal("files written")
	}
}

// An SSO token must not reach a gateway other than the context's saved one.
func TestConfigurePiRefusesAnotherURLForTheContext(t *testing.T) {
	f := newPiFixture(t)
	f.secrets["test:virtual-key"] = "sk-bf-secret"
	err := f.run("--context", "test", "--base-url", "https://other.example", "configure", "pi", "--model", "p/m")
	if err == nil || f.read(f.extension) != "" {
		t.Fatalf("err = %v", err)
	}
}

func TestConfigurePiForAnAdHocURLPinsIt(t *testing.T) {
	f := newPiFixture(t)
	t.Setenv("BIFROST_VIRTUAL_KEY", "sk-bf-env")
	f.must("--base-url", "https://other.example", "configure", "pi", "--model", "p/m")
	if body := f.read(f.extension); !strings.Contains(body, `"--context=","--base-url=https://other.example","auth"`) {
		t.Fatalf("extension = %s", body)
	}
}

// savedCommand returns the credential command in the extension, without the
// executable.
func (f *piFixture) savedCommand() []string {
	f.t.Helper()
	_, rest, _ := strings.Cut(f.read(f.extension), "const configured: string[] = ")
	line, _, _ := strings.Cut(rest, ";\n")
	var command []string
	if err := json.Unmarshal([]byte(line), &command); err != nil {
		f.t.Fatal(err)
	}
	return command[1:]
}

// The environment of a Bifrost session must not redirect the saved command.
func TestConfiguredPiCommandIgnoresTheSessionEnvironment(t *testing.T) {
	for name, test := range map[string]struct {
		globals         []string
		variable, value string
		want            string
	}{
		"ad hoc URL, inherited context": {[]string{"--base-url", "https://other.example"}, "BIFROST_CONTEXT", "test", "sk-bf-env"},
		"context, inherited URL":        {nil, "BIFROST_BASE_URL", "https://other.example", "ck-bf-agent-secret"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newPiFixture(t)
			f.secrets["test:virtual-key"] = "sk-bf-stored"
			if test.globals != nil {
				t.Setenv("BIFROST_VIRTUAL_KEY", "sk-bf-env")
			}
			f.must(append(test.globals, "configure", "pi", "--model", "p/m")...)
			f.secrets["test:agent-token"] = "ck-bf-agent-secret"
			t.Setenv(test.variable, test.value)
			out := &bytes.Buffer{}
			f.runner.Out = out
			f.runner.HTTPClient.Transport = testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
				if request.URL.Host != "gateway.example" || test.globals != nil {
					t.Errorf("credential sent to %s", request.URL.Host)
				}
				return jsonResponse(request, `{"data":[]}`), nil
			})
			f.must(f.savedCommand()...)
			if got := out.String(); got != test.want+"\n" {
				t.Fatalf("stdout = %q, want %q", got, test.want)
			}
		})
	}
}

// agentTokenLocked fails to read the SSO token, like a missing secret service.
type agentTokenLocked struct{ memorySecretStore }

func (s agentTokenLocked) Get(profileID string, kind secrets.Kind) (string, error) {
	if kind == secrets.AgentToken || kind == secrets.AgentVirtualKeyID {
		return "", errors.New("no secret service")
	}
	return s.memorySecretStore.Get(profileID, kind)
}

func TestConfigurePiWithoutAKeyringUsesTheEnvironmentKey(t *testing.T) {
	f := newPiFixture(t)
	f.runner.Secrets = agentTokenLocked{f.secrets}
	if err := f.run("configure", "pi", "--model", "p/m"); err == nil {
		t.Fatal("configured without any credential")
	}
	t.Setenv("BIFROST_VIRTUAL_KEY", "sk-bf-env")
	f.must("configure", "pi", "--model", "p/m")
	out := &bytes.Buffer{}
	f.runner.Out = out
	f.must(f.savedCommand()...)
	if got := out.String(); got != "sk-bf-env\n" {
		t.Fatalf("stdout = %q", got)
	}
}

// configureOld leaves what an earlier version's configure wrote: a key in
// auth.json and a receipt of the three JSON files.
func (f *piFixture) configureOld(originalAuth string) {
	f.t.Helper()
	paths := []string{f.models, f.settings, f.auth}
	f.write(f.settings, `{"theme":"original"}`)
	if originalAuth != "" {
		f.write(f.auth, originalAuth)
	}
	receipt, err := snapshotConfigFiles("test", "pi", paths)
	if err != nil {
		f.t.Fatal(err)
	}
	f.write(f.models, `{"providers":{"bifrost":{}}}`)
	f.write(f.settings, `{"defaultProvider":"bifrost","defaultModel":"p/m","theme":"original"}`)
	f.write(f.auth, `{"bifrost":{"type":"api_key","key":"sk-bf-old"}}`)
	if err := finalizeConfigReceipt(receipt, f.receipt); err != nil {
		f.t.Fatal(err)
	}
}

func TestReconfigurePiRemovesTheOldKey(t *testing.T) {
	for name, test := range map[string]struct{ original, want string }{
		"added by Bifrost": {"", ""},
		"the user's own":   {`{"bifrost":{"type":"api_key","key":"user-own"}}`, "user-own"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newPiFixture(t)
			f.secrets["test:virtual-key"] = "sk-bf-secret"
			f.configureOld(test.original)
			// Pi has since refreshed another provider's token.
			f.write(f.auth, `{"bifrost":{"type":"api_key","key":"sk-bf-old"},"other":{"access":"new"}}`)
			f.must("configure", "pi")
			auth := f.read(f.auth)
			if strings.Contains(auth, "sk-bf-old") || !strings.Contains(auth, `"new"`) || !strings.Contains(auth, test.want) {
				t.Fatalf("auth.json = %s", auth)
			}
			if strings.Contains(f.read(f.receipt), "auth.json") {
				t.Fatal("receipt still holds auth.json")
			}
			f.must("unconfigure", "pi")
			if f.read(f.settings) != `{"theme":"original"}` || f.read(f.extension) != "" || f.read(f.auth) != auth {
				t.Fatal("files not restored")
			}
		})
	}
}

// The earlier configure replaced a symlinked auth.json with a regular file.
func TestReconfigurePiRestoresTheAuthLink(t *testing.T) {
	for name, test := range map[string]struct {
		current string
		linked  bool
	}{
		"unchanged":                {`{"bifrost":{"key":"sk-bf-old"},"other":{"key":"keep"}}`, true},
		"another provider changed": {`{"bifrost":{"key":"sk-bf-old"},"other":{"key":"new"}}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := newPiFixture(t)
			f.secrets["test:virtual-key"] = "sk-bf-secret"
			const original = `{"other": {"key": "keep"}}`
			target := filepath.Join(t.TempDir(), "auth.json")
			f.write(target, original)
			if err := os.MkdirAll(filepath.Dir(f.auth), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, f.auth); err != nil {
				t.Skip(err)
			}
			receipt, err := snapshotConfigFiles("test", "pi", []string{f.models, f.settings, f.auth})
			if err != nil {
				t.Fatal(err)
			}
			f.write(f.models, `{"providers":{"bifrost":{}}}`)
			f.write(f.settings, `{"defaultProvider":"bifrost","defaultModel":"p/m"}`)
			if err := os.Remove(f.auth); err != nil {
				t.Fatal(err)
			}
			f.write(f.auth, test.current)
			if err := finalizeConfigReceipt(receipt, f.receipt); err != nil {
				t.Fatal(err)
			}
			f.must("configure", "pi")
			link, _ := os.Readlink(f.auth)
			if (link == target) != test.linked || f.read(target) != original || strings.Contains(f.read(f.auth), "sk-bf-old") {
				t.Fatalf("link = %q, auth.json = %s", link, f.read(f.auth))
			}
		})
	}
}

func TestUnconfigureOldPiSetup(t *testing.T) {
	f := newPiFixture(t)
	f.configureOld(`{"other":{}}`)
	f.must("unconfigure", "pi")
	if f.read(f.auth) != `{"other":{}}` || f.read(f.models) != "" {
		t.Fatalf("auth.json = %s", f.read(f.auth))
	}
}
