package harness

import (
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/testenv"
)

// testPrices lists one priced model, p/m.
func testPrices(string) []Model {
	return []Model{{ID: "p/m", Price: &Price{Input: 0.6, Output: 2.2, CacheRead: 0.11, CacheWrite: 0.75}}}
}

// gateway lists two chat models: p/a has limits, p/b has only a context window.
func gateway(string) []Model {
	return []Model{{ID: "p/a", ContextWindow: 100, MaxOutput: 10}, {ID: "p/b", ContextWindow: 200}}
}

var (
	wantPiCost       = map[string]any{"input": 0.6, "output": 2.2, "cacheRead": 0.11, "cacheWrite": 0.75}
	wantOpencodeCost = map[string]any{"input": 0.6, "output": 2.2, "cache_read": 0.11, "cache_write": 0.75}
)

// piModel returns a Bifrost model entry in a Pi models.json.
func piModel(t *testing.T, path, id string) map[string]any {
	t.Helper()
	for _, model := range piList(t, path).([]any) {
		if entry := model.(map[string]any); entry["id"] == id {
			return entry
		}
	}
	t.Fatalf("no model %q in %s", id, path)
	return nil
}

// opencodeModel returns the p/m entry in an OpenCode config.
func opencodeModel(t *testing.T, path string) map[string]any {
	t.Helper()
	return opencodeList(t, path).(map[string]any)["p/m"].(map[string]any)
}

// piHome isolates Pi's native files and returns the models.json path.
func piHome(t *testing.T) string {
	t.Helper()
	testenv.SetHome(t, t.TempDir())
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(t.TempDir(), "agent"))
	paths, err := NativeConfigPaths("pi")
	if err != nil {
		t.Fatal(err)
	}
	return paths[0]
}

// TestPiWritesModelPrices covers configure, a reconfigure that keeps the saved
// model, and a launch (AC-1).
func TestPiWritesModelPrices(t *testing.T) {
	path := piHome(t)
	for _, model := range []string{"p/m", ""} {
		if err := piWriteCommandConfig("https://gateway/openai", []string{"bifrost"}, model, testPrices); err != nil {
			t.Fatal(err)
		}
		if got := piModel(t, path, "p/m")["cost"]; !reflect.DeepEqual(got, wantPiCost) {
			t.Errorf("configure %q: cost = %v, want %v", model, got, wantPiCost)
		}
	}
	env, cleanup, err := piPreLaunch("https://gateway/openai", "key", "", testPrices)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	dir := envValue(env, "PI_CODING_AGENT_DIR")
	if got := piModel(t, filepath.Join(dir, "models.json"), "p/m")["cost"]; !reflect.DeepEqual(got, wantPiCost) {
		t.Errorf("launch: cost = %v, want %v", got, wantPiCost)
	}
}

// TestPiWritesNoCostWithoutPrice covers an unpriced model and no lookup (AC-4).
func TestPiWritesNoCostWithoutPrice(t *testing.T) {
	path := piHome(t)
	for _, prices := range []ModelLookup{testPrices, nil} {
		if err := piWriteCommandConfig("https://gateway/openai", []string{"bifrost"}, "p/other", prices); err != nil {
			t.Fatal(err)
		}
		if cost, ok := piModel(t, path, "p/other")["cost"]; ok {
			t.Errorf("cost = %v, want none", cost)
		}
	}
}

// opencodeLaunchConfig launches OpenCode for model and returns its config path.
func opencodeLaunchConfig(t *testing.T, model string, prices ModelLookup) string {
	t.Helper()
	env, cleanup, err := opencodePreLaunch("https://gateway/openai", `["/bin/bifrost"]`, model, prices)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	return envValue(env, "OPENCODE_CONFIG")
}

// opencodeHome isolates OpenCode's native files and returns the config path.
func opencodeHome(t *testing.T) string {
	t.Helper()
	testenv.SetHome(t, t.TempDir())
	paths, err := NativeConfigPaths("opencode")
	if err != nil {
		t.Fatal(err)
	}
	return paths[0]
}

// TestOpencodeWritesModelPrices covers configure and launch (AC-2).
func TestOpencodeWritesModelPrices(t *testing.T) {
	path := opencodeHome(t)
	if err := opencodeWriteCommandConfig("https://gateway/openai", testCommand, "p/m", testPrices); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{"configure": path, "launch": opencodeLaunchConfig(t, "p/m", testPrices)} {
		if got := opencodeModel(t, path)["cost"]; !reflect.DeepEqual(got, wantOpencodeCost) {
			t.Errorf("%s: cost = %v, want %v", name, got, wantOpencodeCost)
		}
	}
}

// TestOpencodeWritesNoCostWithoutPrice covers configure and launch with no lookup (AC-4).
func TestOpencodeWritesNoCostWithoutPrice(t *testing.T) {
	path := opencodeHome(t)
	if err := opencodeWriteCommandConfig("https://gateway/openai", testCommand, "p/m", nil); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{"configure": path, "launch": opencodeLaunchConfig(t, "p/m", nil)} {
		if cost, ok := opencodeModel(t, path)["cost"]; ok {
			t.Errorf("%s: cost = %v, want none", name, cost)
		}
	}
}

// TestOpencodeConfigureUpdatesCostOfExistingModel keeps the entry's other keys (AC-5).
func TestOpencodeConfigureUpdatesCostOfExistingModel(t *testing.T) {
	path := opencodeHome(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	original := `{"model":"bifrost/p/m","provider":{"bifrost":{"models":{"p/m":{"name":"Mine","limit":{"context":9},"cost":{"input":99}}}}}}`
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	// The empty model is the saved one.
	if err := opencodeWriteCommandConfig("https://gateway/openai", testCommand, "", testPrices); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"name": "Mine", "limit": map[string]any{"context": 9.0}, "cost": wantOpencodeCost}
	if got := opencodeModel(t, path); !reflect.DeepEqual(got, want) {
		t.Errorf("model = %v, want %v", got, want)
	}
}

// wantPi and wantOpencode are the entries for gateway() with p/a selected.
var (
	wantPi = []any{
		map[string]any{"id": "p/a", "name": "p/a", "reasoning": true, "contextWindow": 100.0, "maxTokens": 10.0},
		map[string]any{"id": "p/b", "name": "p/b", "reasoning": true, "contextWindow": 200.0},
	}
	wantOpencode = map[string]any{
		"p/a": map[string]any{"name": "p/a", "limit": map[string]any{"context": 100.0, "output": 10.0}},
		"p/b": map[string]any{"name": "p/b"},
	}
)

func piList(t *testing.T, path string) any {
	t.Helper()
	return readAgentObject(t, path)["providers"].(map[string]any)["bifrost"].(map[string]any)["models"]
}

func opencodeList(t *testing.T, path string) any {
	t.Helper()
	return readAgentObject(t, path)["provider"].(map[string]any)["bifrost"].(map[string]any)["models"]
}

// TestPiWritesEveryGatewayModel covers configure and a launch, which leaves the
// native files alone.
func TestPiWritesEveryGatewayModel(t *testing.T) {
	path := piHome(t)
	if err := piWriteCommandConfig("https://gateway/openai", []string{"bifrost"}, "p/a", gateway); err != nil {
		t.Fatal(err)
	}
	native, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	env, cleanup, err := piPreLaunch("https://gateway/openai", "key", "p/b", gateway)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	dir := envValue(env, "PI_CODING_AGENT_DIR")
	for name, path := range map[string]string{"configure": path, "launch": filepath.Join(dir, "models.json")} {
		if got := piList(t, path); !reflect.DeepEqual(got, wantPi) {
			t.Errorf("%s: models = %v, want %v", name, got, wantPi)
		}
	}
	if after, err := os.ReadFile(path); err != nil || string(after) != string(native) {
		t.Errorf("launch changed the native file: %v", err)
	}
}

// TestOpencodeWritesEveryGatewayModel covers configure and launch.
func TestOpencodeWritesEveryGatewayModel(t *testing.T) {
	path := opencodeHome(t)
	if err := opencodeWriteCommandConfig("https://gateway/openai", testCommand, "p/a", gateway); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{"configure": path, "launch": opencodeLaunchConfig(t, "p/a", gateway)} {
		if got := opencodeList(t, path); !reflect.DeepEqual(got, wantOpencode) {
			t.Errorf("%s: models = %v, want %v", name, got, wantOpencode)
		}
		if got := readAgentObject(t, path)["model"]; got != "bifrost/p/a" {
			t.Errorf("%s: default = %v", name, got)
		}
	}
}

// TestWritesUnlistedSelectedModel keeps a selected model the gateway omits.
func TestWritesUnlistedSelectedModel(t *testing.T) {
	path := piHome(t)
	if err := piWriteCommandConfig("https://gateway/openai", []string{"bifrost"}, "p/z", gateway); err != nil {
		t.Fatal(err)
	}
	piModel(t, path, "p/a")
	piModel(t, path, "p/z")
}

// TestOpencodeConfigureMirrorsGateway removes unlisted models, keeps other keys
// and providers, and removes nothing when the list is unavailable.
func TestOpencodeConfigureMirrorsGateway(t *testing.T) {
	original := `{"provider":{"other":{"models":{"keep":{}}},"bifrost":{"models":{"p/stale":{},"p/b":{"name":"Mine","limit":{"input":5}}}}}}`
	mine := map[string]any{"name": "Mine", "limit": map[string]any{"input": 5.0}}
	for name, tc := range map[string]struct {
		lookup ModelLookup
		want   []string
	}{
		"listed":      {gateway, []string{"p/a", "p/b"}},
		"unavailable": {func(string) []Model { return nil }, []string{"p/a", "p/b", "p/stale"}},
	} {
		t.Run(name, func(t *testing.T) {
			path := opencodeHome(t)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := opencodeWriteCommandConfig("https://gateway/openai", testCommand, "p/a", tc.lookup); err != nil {
				t.Fatal(err)
			}
			models := opencodeList(t, path).(map[string]any)
			if got := slices.Sorted(maps.Keys(models)); !slices.Equal(got, tc.want) {
				t.Errorf("models = %v, want %v", got, tc.want)
			}
			if !reflect.DeepEqual(models["p/b"], mine) {
				t.Errorf("p/b = %v, want %v", models["p/b"], mine)
			}
			if _, ok := readAgentObject(t, path)["provider"].(map[string]any)["other"]; !ok {
				t.Error("lost the other provider")
			}
		})
	}
}

// TestPiKeepsModelsWithoutList covers configure and a launch when the gateway's
// model list is unavailable.
func TestPiKeepsModelsWithoutList(t *testing.T) {
	for name, tc := range map[string]struct {
		model string
		want  []any
	}{
		"new model":        {"p/z", append(slices.Clone(wantPi), map[string]any{"id": "p/z", "name": "p/z", "reasoning": true})},
		"configured model": {"p/a", wantPi},
	} {
		t.Run(name, func(t *testing.T) {
			path := piHome(t)
			if err := piWriteCommandConfig("https://gateway/openai", []string{"bifrost"}, "p/a", gateway); err != nil {
				t.Fatal(err)
			}
			native, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			env, cleanup, err := piPreLaunch("https://gateway/openai", "key", tc.model, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			launched := filepath.Join(envValue(env, "PI_CODING_AGENT_DIR"), "models.json")
			if got := piList(t, launched); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("launch: models = %v, want %v", got, tc.want)
			}
			if after, err := os.ReadFile(path); err != nil || string(after) != string(native) {
				t.Errorf("launch changed the native file: %v", err)
			}
			if err := piWriteCommandConfig("https://gateway/openai", []string{"bifrost"}, tc.model, nil); err != nil {
				t.Fatal(err)
			}
			if got := piList(t, path); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("configure: models = %v, want %v", got, tc.want)
			}
			settings := readAgentObject(t, filepath.Join(filepath.Dir(path), "settings.json"))
			if got := settings["defaultModel"]; got != tc.model {
				t.Errorf("defaultModel = %v, want %v", got, tc.model)
			}
		})
	}
}

// TestPiConfigureReplacesModelsWithList removes a model the gateway no longer lists.
func TestPiConfigureReplacesModelsWithList(t *testing.T) {
	path := piHome(t)
	if err := piWriteCommandConfig("https://gateway/openai", []string{"bifrost"}, "p/stale", nil); err != nil {
		t.Fatal(err)
	}
	if err := piWriteCommandConfig("https://gateway/openai", []string{"bifrost"}, "p/a", gateway); err != nil {
		t.Fatal(err)
	}
	if got := piList(t, path); !reflect.DeepEqual(got, wantPi) {
		t.Errorf("models = %v, want %v", got, wantPi)
	}
}
