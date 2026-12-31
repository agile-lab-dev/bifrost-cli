package harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/testenv"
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
		"quotes closing with quotes": "m = [\n\"\"\"a\"\"\"\"]\n",
		"backslash in literal":       "a = [\n'C:\\']\n",
		"multi-line inline table":    "t = {\n  a = 1,\n}\n",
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

func TestCodexConfigHeaderCommentWithBracket(t *testing.T) {
	t.Parallel()

	out := writeCodexConfig(t, "[projects.x] # see [1]\ntrust_level = \"trusted\"\n\n"+
		"[model_providers.bifrost] # see [docs]\nbase_url = \"http://old\"\n")

	before, _, _ := strings.Cut(out, "[projects.x]")
	if !strings.Contains(before, `model_provider = "bifrost"`) {
		t.Errorf("model_provider not at top level:\n%s", out)
	}
	if strings.Count(out, "[model_providers.bifrost]") != 1 || strings.Contains(out, "http://old") {
		t.Errorf("provider table not replaced:\n%s", out)
	}
}

func TestCodexConfigRefusesInvalidTOML(t *testing.T) {
	t.Parallel()

	for name, content := range map[string]string{
		"unclosed string on model": "model = \"\"\"\n\n[projects.x]\na = 1\n",
		"unclosed array in table":  "[model_providers.bifrost]\nq = [\n\n[projects.x]\na = 1\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "config.toml")
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			for writer, write := range map[string]func() error{
				"configure": func() error { return codexWriteConfigTOML(path, path, "http://gw.example", nil, "openai/gpt-5") },
				"project": func() error {
					return WriteProjectConfig("codex", []string{path}, config.Project{ID: "p1"})
				},
			} {
				if err := write(); err == nil || !strings.Contains(err.Error(), path) {
					t.Errorf("%s error = %v, want one naming %s", writer, err, path)
				}
				out, err := os.ReadFile(path)
				if err != nil || string(out) != content {
					t.Errorf("%s changed the file (%v):\n%s", writer, err, out)
				}
			}
		})
	}
}

// A valid file that the provider edit would break is refused too, and a launch
// names the user's file rather than its temporary copy.
func TestCodexPreLaunchNamesRefusedUserConfig(t *testing.T) {
	for name, content := range map[string]string{
		"invalid input":         "a = [\n",
		"edit would be invalid": "model_providers.bifrost.name = \"x\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			testenv.SetHome(t, home)
			t.Setenv("CODEX_HOME", home)
			path := filepath.Join(home, "config.toml")
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}

			_, _, err := codexPreLaunch("http://gw.example", "[]", "openai/gpt-5", nil)
			if err == nil || !strings.Contains(err.Error(), path) {
				t.Fatalf("error = %v, want one naming %s", err, path)
			}
		})
	}
}

func TestCodexConfigRefusesEditThatBreaksValidTOML(t *testing.T) {
	t.Parallel()

	content := "model_providers.bifrost.name = \"secret-value\"\n"
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	err := codexWriteConfigTOML(path, path, "http://gw.example", []string{"secret-command"}, "openai/gpt-5")
	if err == nil {
		t.Fatal("expected the edit to be refused")
	}
	message := err.Error()
	for _, want := range []string{path, "nothing was changed", "model_providers.bifrost", "[table]"} {
		if !strings.Contains(message, want) {
			t.Errorf("error %q lacks %q", message, want)
		}
	}
	for _, unwanted := range []string{"is not valid TOML", "at line", "secret-value", "secret-command"} {
		if strings.Contains(message, unwanted) {
			t.Errorf("error %q must not say %q", message, unwanted)
		}
	}
	if out, err := os.ReadFile(path); err != nil || string(out) != content {
		t.Errorf("file changed (%v):\n%s", err, out)
	}
}

func TestCodexConfigKeepsByteOrderMark(t *testing.T) {
	t.Parallel()

	out := writeCodexConfig(t, "\ufeffmodel = \"old\"\n")

	if !strings.HasPrefix(out, "\ufeffmodel = \"openai/gpt-5\"\n") || strings.Count(out, "\ufeff") != 1 {
		t.Fatalf("expected the mark kept and model replaced:\n%q", out)
	}
}

// writeCodexConfig configures a Codex config holding content and returns the result.
func writeCodexConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := codexWriteConfigTOML(path, path, "http://gw.example", nil, "openai/gpt-5"); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
