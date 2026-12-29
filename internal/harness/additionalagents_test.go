package harness

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

func TestAntigravityAliasesAndScopedShellCredentials(t *testing.T) {
	home := t.TempDir()
	testenv.SetHome(t, home)
	t.Setenv("SHELL", "/bin/bash")
	for _, alias := range []string{"antigravity", "anti-gravity", "agy", "AGUI"} {
		h, ok := Get(alias)
		if !ok || h.ID != "antigravity" || h.Binary != "agy" {
			t.Fatalf("bad alias %s", alias)
		}
	}
	key := "key'$(touch SHOULD_NOT_EXIST)"
	if err := antigravityWriteNativeConfig("https://gateway/genai", key, "provider/model", nil); err != nil {
		t.Fatal(err)
	}
	if err := antigravityWriteNativeConfig("https://gateway/genai", key, "provider/next", nil); err != nil {
		t.Fatal(err)
	}
	args := antigravityRunArgs("")
	if len(args) != 2 || args[0] != "--model" || args[1] != "provider/next" {
		t.Fatalf("saved model not forwarded: %v", args)
	}
	profile := filepath.Join(home, ".bashrc")
	body, err := os.ReadFile(profile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(body), agyBlockStart) != 1 {
		t.Fatal("duplicate managed block")
	}
	bin := filepath.Join(home, "bin")
	_ = os.MkdirAll(bin, 0o700)
	script := "#!/bin/sh\nprintf '%s\\n' \"$GEMINI_API_KEY\" \"$GOOGLE_GEMINI_BASE_URL\" \"$3\"\n"
	if err := os.WriteFile(filepath.Join(bin, "agy"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "--noprofile", "--norc", "-c", `source "$HOME/.bashrc"; agy 'argument with spaces'; printf '%s' "${GEMINI_API_KEY-unset}"`)
	cmd.Dir = home
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "GEMINI_API_KEY=parent-key")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("shell: %v: %s", err, out)
	}
	if string(out) != key+"\nhttps://gateway/genai\nargument with spaces\nparent-key" {
		t.Fatalf("wrong shell routing: %s", out)
	}
	if _, err := os.Stat(filepath.Join(home, "SHOULD_NOT_EXIST")); !os.IsNotExist(err) {
		t.Fatal("shell injection")
	}
}

func TestAntigravityLaunchRestoresSettingsAndKeepsNativeEdits(t *testing.T) {
	for _, edited := range []bool{false, true} {
		t.Run(map[bool]string{false: "unchanged", true: "native edits"}[edited], func(t *testing.T) {
			testenv.SetHome(t, t.TempDir())
			path, err := antigravitySettingsPath()
			if err != nil {
				t.Fatal(err)
			}
			_ = os.MkdirAll(filepath.Dir(path), 0o700)
			original := []byte("{\"model\":\"old\",\"theme\":\"keep\",\"customModelsConfig\":{\"customModels\":{\"other\":{\"modelName\":\"other\"}}}}\n")
			if err := os.WriteFile(path, original, 0o640); err != nil {
				t.Fatal(err)
			}
			_, cleanup, err := antigravityPreLaunch("https://gateway/genai", "key", "provider/model", nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := antigravityPreLaunch("url", "key", "other", nil); err == nil {
				t.Fatal("concurrent launch accepted")
			}
			cfg := readAgentObject(t, path)
			if cfg["modelProvider"] != "gemini" {
				t.Fatal("provider not selected")
			}
			if edited {
				cfg["theme"] = "native-change"
				if err := writeNativeJSON(path, cfg); err != nil {
					t.Fatal(err)
				}
			}
			cleanup()
			restored := readAgentObject(t, path)
			if restored["model"] != "old" || restored["modelProvider"] != nil {
				t.Fatal("startup fields not restored")
			}
			if edited && restored["theme"] != "native-change" {
				t.Fatal("lost native edits")
			}
			if _, ok := restored["customModelsConfig"].(map[string]any)["customModels"].(map[string]any)["provider/model"]; ok {
				t.Fatal("temporary model retained")
			}
			if !edited {
				body, _ := os.ReadFile(path)
				info, _ := os.Stat(path)
				// Windows reports only the read-only bit of a file's mode.
				if string(body) != string(original) || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o640) {
					t.Fatal("original bytes/mode not restored")
				}
			}
		})
	}
}

func TestManualInstallHarnessesNameInstallInstructions(t *testing.T) {
	for _, id := range IDs() {
		h, _ := Get(id)
		if h.InstallPkg == "" && h.InstallURL == "" {
			t.Errorf("%s has no npm package and no manual install URL", id)
		}
	}
	if h, _ := Get("agy"); h.InstallURL == "" {
		t.Fatal("antigravity must point at its manual install instructions")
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
