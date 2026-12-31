package harness

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/testenv"
)

func readAgentObject(t *testing.T, path string) map[string]any {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err := json.Unmarshal(body, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestPiWritesNoCredential(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(t.TempDir(), "agent"))
	paths, err := NativeConfigPaths("pi")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(paths[0])
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	auth := filepath.Join(dir, "auth.json")
	const saved = `{"other":{"type":"api_key","key":"keep"},"bifrost":{"type":"oauth","access":"stale"}}`
	for path, body := range map[string]string{
		paths[0]: `{"providers":{"other":{"baseUrl":"keep"},"bifrost":{"headers":{"Authorization":"stale"}}}}`,
		paths[1]: `{"theme":"keep","extensions":["mine.ts"]}`,
		auth:     saved,
	} {
		if err := os.WriteFile(path, []byte(body), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	command := []string{"/bin/bifrost", "auth", "print-token"}
	if err := piWriteCommandConfig("https://gateway/openai/v1", command, "provider/model", nil); err != nil {
		t.Fatal(err)
	}
	models := readAgentObject(t, paths[0])["providers"].(map[string]any)
	if models["other"].(map[string]any)["baseUrl"] != "keep" {
		t.Fatal("lost other provider")
	}
	provider := models["bifrost"].(map[string]any)
	if provider["baseUrl"] != "https://gateway/openai/v1" || provider["apiKey"] != "bifrost-extension" || provider["headers"] != nil {
		t.Fatalf("bad provider: %v", provider)
	}
	if body, err := os.ReadFile(paths[2]); err != nil || !strings.Contains(string(body), `const configured: string[] = ["/bin/bifrost","auth","print-token"];`) {
		t.Fatalf("extension = %s (%v)", body, err)
	}

	env, cleanup, err := piPreLaunch("https://runtime/openai", "runtime-key", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	temp := strings.TrimPrefix(env[0], "PI_CODING_AGENT_DIR=")
	extension := filepath.Join(temp, PiExtensionName)
	listed := readAgentObject(t, filepath.Join(temp, "settings.json"))["extensions"].([]any)
	if len(listed) != 2 || listed[0] != extension || listed[1] != "mine.ts" {
		t.Fatalf("extensions = %v", listed)
	}
	if target, err := os.Readlink(filepath.Join(temp, "auth.json")); err != nil || target != auth {
		t.Fatalf("auth.json link = %q (%v)", target, err)
	}
	for _, name := range []string{"models.json", "settings.json", PiExtensionName} {
		body, err := os.ReadFile(filepath.Join(temp, name))
		if err != nil || strings.Contains(string(body), "runtime-key") {
			t.Fatalf("%s = %s (%v)", name, body, err)
		}
	}
	cleanup()
	if _, err := os.Stat(temp); !os.IsNotExist(err) {
		t.Fatal("temporary directory retained")
	}
	if body, err := os.ReadFile(auth); err != nil || string(body) != saved {
		t.Fatalf("auth.json changed: %s (%v)", body, err)
	}
}

// TestPiReconfigureKeepsSavedProjectSelector keeps a saved project header when
// configure runs again without project flags, as Claude, Codex and OpenCode
// do, while still dropping stale non-project headers.
func TestPiReconfigureKeepsSavedProjectSelector(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(t.TempDir(), "agent"))
	paths, err := NativeConfigPaths("pi")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(paths[0]), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths[0], []byte(`{"providers":{"bifrost":{"headers":{"Authorization":"stale","X-BF-Project-Name":"alpha"}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := piWriteCommandConfig("https://gateway/openai", []string{"bifrost"}, "provider/model", nil); err != nil {
		t.Fatal(err)
	}
	headers, _ := readAgentObject(t, paths[0])["providers"].(map[string]any)["bifrost"].(map[string]any)["headers"].(map[string]any)
	if len(headers) != 1 || headers["X-BF-Project-Name"] != "alpha" {
		t.Fatalf("headers = %v, want only the saved project selector", headers)
	}
}

func TestEveryAgentInstallsWithNPMAndAcceptsSSO(t *testing.T) {
	for _, id := range IDs() {
		if h, _ := Get(id); h.InstallPkg == "" || h.AgentTokenEnv == "" {
			t.Errorf("%s: InstallPkg = %q, AgentTokenEnv = %q", id, h.InstallPkg, h.AgentTokenEnv)
		}
	}
}

// Pi saves trust decisions there; the launch's directory is deleted afterwards.
func TestPiLaunchKeepsTrustDecisions(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	source := filepath.Join(t.TempDir(), "agent")
	t.Setenv("PI_CODING_AGENT_DIR", source)
	for _, saved := range []string{`{"/first":true}`, `{"/second":true}`} {
		env, cleanup, err := piPreLaunch("https://gateway/openai", "", "provider/model", nil)
		if err != nil {
			t.Fatal(err)
		}
		dir := strings.TrimPrefix(env[0], "PI_CODING_AGENT_DIR=")
		if err := os.WriteFile(filepath.Join(dir, "trust.json"), []byte(saved), 0o600); err != nil {
			t.Fatal(err)
		}
		cleanup()
		if body, err := os.ReadFile(filepath.Join(source, "trust.json")); err != nil || string(body) != saved {
			t.Fatalf("trust.json = %q, %v", body, err)
		}
	}
}
