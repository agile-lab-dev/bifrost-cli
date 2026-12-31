package harness

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/testenv"
)

var testCommand = []string{"/bin/bifrost", "--context=test", "auth", "print-token"}

func TestOpencodeCheckVersion(t *testing.T) {
	agent, _ := Get("opencode")
	for version, refused := range map[string]string{
		"1.19.6": "1.19.6", "opencode v2.5.0": "2.5.0", "2.0.9": "2.0.9",
		"2.6.0": "", "opencode v2.7.0": "", "2.10.0": "", "3.0.0": "", "stub": "",
	} {
		t.Run(version, func(t *testing.T) {
			testenv.StubAgent(t, "opencode", version)
			err := agent.CheckVersion()
			if refused == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil {
				t.Fatal("accepted")
			}
			for _, want := range []string{
				refused, "2.6.0", "npm uninstall -g opencode-ai",
				"npm install -g --allow-scripts=@opencode/cli @opencode/cli",
			} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q lacks %q", err, want)
				}
			}
		})
	}
}

func TestCheckVersionWithoutOpencode(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	agent, _ := Get("opencode")
	if err := agent.CheckVersion(); err != nil {
		t.Fatal(err)
	}
}

func TestOpencodeRunArgs(t *testing.T) {
	agent, _ := Get("opencode")
	for _, model := range []string{"", "p/m"} {
		if got := agent.RunArgsForMod(model); !reflect.DeepEqual(got, []string{"--standalone"}) {
			t.Errorf("args(%q) = %v", model, got)
		}
	}
}

func TestOpencodeCommandConfigReplacesStoredCredentials(t *testing.T) {
	path := opencodeHome(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	const old = `{"identities":{"mine":{"type":"command"}},
		"providers":{"bifrost":{"apiKey":"old-native"},"other":{"name":"Other"}},
		"provider":{"bifrost":{"options":{"apiKey":"old-key","headers":{"authorization":"Bearer old","x-team":"keep"}}}}}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := opencodeWriteCommandConfig("https://gateway/openai", testCommand, "p/m", nil); err != nil {
		t.Fatal(err)
	}
	got := readAgentObject(t, path)
	wantIdentities := map[string]any{
		"mine": map[string]any{"type": "command"},
		"bifrost": map[string]any{
			"type": "command", "name": "Bifrost",
			"command": []any{"/bin/bifrost", "--context=test", "auth", "print-token", "--format=json"},
		},
	}
	if !reflect.DeepEqual(got["identities"], wantIdentities) {
		t.Errorf("identities = %v", got["identities"])
	}
	if want := map[string]any{"other": map[string]any{"name": "Other"}}; !reflect.DeepEqual(got["providers"], want) {
		t.Errorf("providers = %v", got["providers"])
	}
	options := got["provider"].(map[string]any)["bifrost"].(map[string]any)["options"].(map[string]any)
	want := map[string]any{
		"baseURL": "https://gateway/openai/v1",
		"headers": map[string]any{"Authorization": "Bearer {identity:bifrost}", "x-team": "keep"},
	}
	if !reflect.DeepEqual(options, want) {
		t.Errorf("options = %v", options)
	}
}

func TestOpencodeLaunchOverlay(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	for name, test := range map[string]struct {
		command, header string
		apiKey          any
		identity        bool
	}{
		"command":       {command: `["/bin/bifrost"]`, header: "Bearer {identity:bifrost}", identity: true},
		"no credential": {command: `[]`, header: "Bearer dummy-key", apiKey: "dummy-key"},
	} {
		t.Run(name, func(t *testing.T) {
			env, cleanup, err := opencodePreLaunch("https://gateway/openai", test.command, "p/m", nil)
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			if len(env) != 1 {
				t.Fatalf("env = %v", env)
			}
			got := readAgentObject(t, envValue(env, "OPENCODE_CONFIG"))
			options := got["provider"].(map[string]any)["bifrost"].(map[string]any)["options"].(map[string]any)
			if options["apiKey"] != test.apiKey || options["headers"].(map[string]any)["Authorization"] != test.header {
				t.Errorf("options = %v", options)
			}
			if _, ok := got["identities"]; ok != test.identity {
				t.Errorf("identities = %v", got["identities"])
			}
		})
	}
}

func TestOpencodeLaunchWithoutModelWritesNothing(t *testing.T) {
	env, cleanup, err := opencodePreLaunch("https://gateway/openai", `[]`, "", nil)
	if err != nil || len(env) != 0 || cleanup != nil {
		t.Fatalf("env = %v, err = %v", env, err)
	}
}
