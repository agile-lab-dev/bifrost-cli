package harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
)

// TestCodexConfigKeepsMultiLineValues verifies lines inside a multi-line
// string or array are never read as table headers or assignments.
func TestCodexConfigKeepsMultiLineValues(t *testing.T) {
	t.Parallel()

	for name, value := range map[string]string{
		"header in basic string":     "notes = \"\"\"\n[Style]\nbe brief\n\"\"\"\n",
		"header in literal string":   "notes = '''\n[Style]\n'''\n",
		"keys in string":             "notes = \"\"\"\nmodel = x\nenv_key = x\n\"\"\"\n",
		"own table in string":        "notes = \"\"\"\n[model_providers.bifrost]\nkeep\n\"\"\"\n",
		"auth table in string":       "notes = \"\"\"\n[model_providers.bifrost.auth]\nkeep\n\"\"\"\n",
		"array element lines":        "matrix = [\n  [1, 2]\n]\n",
		"escaped quotes in string":   "notes = \"\"\"\n\\\"\"\"\n[Style]\n\"\"\"\n",
		"quotes closing with quotes": "notes = \"\"\"\na \"quote\"\"\"\"\n",
		"brackets in quotes":         "a = \"[\\\"\" # [\nb = '{' # \"\"\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			out := writeCodexConfig(t, value+"\n[projects.x]\ntrust_level = \"trusted\"\n")

			before, after, _ := strings.Cut(out, "[projects.x]")
			if !strings.Contains(before, value) {
				t.Errorf("value changed:\n%s", out)
			}
			for _, key := range []string{`model = "openai/gpt-5"`, `model_provider = "bifrost"`} {
				if !strings.Contains(strings.Replace(before, value, "", 1), key+"\n") {
					t.Errorf("%s not at top level:\n%s", key, out)
				}
			}
			if !strings.Contains(after, "[model_providers.bifrost]\nname") {
				t.Errorf("provider table missing:\n%s", out)
			}
		})
	}
}

func TestCodexConfigReplacesMultiLineModel(t *testing.T) {
	t.Parallel()

	out := writeCodexConfig(t, "model = \"\"\"\nold\"\"\"\nopenai_base_url = '''\nold'''\n")

	if strings.Contains(out, "old") {
		t.Fatalf("expected both values gone as a whole:\n%s", out)
	}
}

func TestCodexProjectHeadersKeepMultiLineString(t *testing.T) {
	t.Parallel()

	value := "notes = \"\"\"\n[model_providers.bifrost.http_headers]\n\"\"\"\n"
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteProjectConfig("codex", []string{path}, config.Project{ID: "p1"}); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(out), value+"\n[model_providers.bifrost.http_headers]\n") {
		t.Fatalf("string changed:\n%s", out)
	}
}

// writeCodexConfig configures a Codex config holding content and returns the result.
func writeCodexConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := codexWriteConfigTOML(path, "http://gw.example", "", "openai/gpt-5"); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
