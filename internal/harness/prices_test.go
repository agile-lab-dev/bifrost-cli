package harness

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/testenv"
)

// testPrices knows one model, p/m.
func testPrices(model string) (Price, bool) {
	if model != "p/m" {
		return Price{}, false
	}
	return Price{Input: 0.6, Output: 2.2, CacheRead: 0.11, CacheWrite: 0.75}, true
}

var (
	wantPiCost       = map[string]any{"input": 0.6, "output": 2.2, "cacheRead": 0.11, "cacheWrite": 0.75}
	wantOpencodeCost = map[string]any{"input": 0.6, "output": 2.2, "cache_read": 0.11, "cache_write": 0.75}
)

// piModel returns the Bifrost model entry in a Pi models.json.
func piModel(t *testing.T, path string) map[string]any {
	t.Helper()
	provider := readAgentObject(t, path)["providers"].(map[string]any)["bifrost"].(map[string]any)
	return provider["models"].([]any)[0].(map[string]any)
}

// opencodeModel returns the p/m entry in an OpenCode config.
func opencodeModel(t *testing.T, path string) map[string]any {
	t.Helper()
	provider := readAgentObject(t, path)["provider"].(map[string]any)["bifrost"].(map[string]any)
	return provider["models"].(map[string]any)["p/m"].(map[string]any)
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
		if err := piWriteNativeConfig("https://gateway/openai", "key", model, testPrices); err != nil {
			t.Fatal(err)
		}
		if got := piModel(t, path)["cost"]; !reflect.DeepEqual(got, wantPiCost) {
			t.Errorf("configure %q: cost = %v, want %v", model, got, wantPiCost)
		}
	}
	env, cleanup, err := piPreLaunch("https://gateway/openai", "key", "", testPrices)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	dir := strings.TrimPrefix(env[0], "PI_CODING_AGENT_DIR=")
	if got := piModel(t, filepath.Join(dir, "models.json"))["cost"]; !reflect.DeepEqual(got, wantPiCost) {
		t.Errorf("launch: cost = %v, want %v", got, wantPiCost)
	}
}

// TestPiWritesNoCostWithoutPrice covers an unpriced model and no lookup (AC-4).
func TestPiWritesNoCostWithoutPrice(t *testing.T) {
	path := piHome(t)
	for _, prices := range []PriceLookup{testPrices, nil} {
		if err := piWriteNativeConfig("https://gateway/openai", "key", "p/other", prices); err != nil {
			t.Fatal(err)
		}
		if cost, ok := piModel(t, path)["cost"]; ok {
			t.Errorf("cost = %v, want none", cost)
		}
	}
}

// opencodeLaunchConfig launches OpenCode for model and returns its config path.
func opencodeLaunchConfig(t *testing.T, model string, prices PriceLookup) string {
	t.Helper()
	env, cleanup, err := opencodePreLaunch("https://gateway/openai", "key", model, prices)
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
	if err := opencodeWriteNativeConfig("https://gateway/openai", "key", "p/m", testPrices); err != nil {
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
	if err := opencodeWriteNativeConfig("https://gateway/openai", "key", "p/m", nil); err != nil {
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
	if err := opencodeWriteNativeConfig("https://gateway/openai", "key", "", testPrices); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"name": "Mine", "limit": map[string]any{"context": 9.0}, "cost": wantOpencodeCost}
	if got := opencodeModel(t, path); !reflect.DeepEqual(got, want) {
		t.Errorf("model = %v, want %v", got, want)
	}
}
