package harness

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveClaudeModels(t *testing.T) {
	const (
		opus   = "ANTHROPIC_DEFAULT_OPUS_MODEL"
		sonnet = "ANTHROPIC_DEFAULT_SONNET_MODEL"
		haiku  = "ANTHROPIC_DEFAULT_HAIKU_MODEL"
		fable  = "ANTHROPIC_DEFAULT_FABLE_MODEL"
	)
	for _, test := range []struct {
		name, main string
		roles      map[string]string
		want       map[string]string
	}{
		{name: "nothing", want: map[string]string{}},
		{
			name: "main fills slots", main: "p/m", roles: map[string]string{"haiku": "p/h"},
			want: map[string]string{opus: "p/m", sonnet: "p/m", haiku: "p/h", fable: "p/m"},
		},
		{
			name: "explicit without main", roles: map[string]string{"fable": "p/f", "subagent": "p/s", "auto_mode": "p/a", "web_search": "p/w"},
			want: map[string]string{fable: "p/f", "CLAUDE_CODE_SUBAGENT_MODEL": "p/s", "CLAUDE_CODE_AUTO_MODE_MODEL": "p/a", "CLAUDE_CODE_WEB_SEARCH_MODEL": "p/w"},
		},
		{name: "alias", main: "Sonnet[1m]", roles: map[string]string{"opus": "p/o"}, want: map[string]string{opus: "p/o"}},
		{
			name: "opusplan", main: "opusplan[1m]", roles: map[string]string{"opus": "p/o", "sonnet": "p/s"},
			want: map[string]string{opus: "p/o", sonnet: "p/s"},
		},
	} {
		got, err := ResolveClaudeModels(test.main, test.roles)
		if err != nil || !maps.Equal(got, test.want) {
			t.Errorf("%s: got %v, %v; want %v", test.name, got, err, test.want)
		}
	}
	for _, main := range []string{"default", "best", "opus", "sonnet", "haiku", "fable"} {
		for _, name := range []string{main, main + "[1m]"} {
			if got, err := ResolveClaudeModels(name, nil); err != nil || len(got) != 0 {
				t.Errorf("%s: got %v, %v", name, got, err)
			}
		}
	}
	for _, roles := range []map[string]string{nil, {"opus": "p/o"}, {"sonnet": "p/s"}, {"opus": "opus", "sonnet": "p/s"}} {
		if _, err := ResolveClaudeModels("opusplan", roles); err == nil || !strings.Contains(err.Error(), "requires real opus and sonnet") {
			t.Errorf("opusplan %v: error = %v", roles, err)
		}
	}
}

func TestWriteClaudeModelsRevertsOnlyOwnedKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	current := `{"env":{"ANTHROPIC_DEFAULT_HAIKU_MODEL":"ours","CLAUDE_CODE_SUBAGENT_MODEL":"ours","CLAUDE_CODE_AUTO_MODE_MODEL":"edited","CLAUDE_CODE_WEB_SEARCH_MODEL":"theirs"}}`
	if err := os.WriteFile(path, []byte(current), 0o600); err != nil {
		t.Fatal(err)
	}
	managed := map[string]string{"ANTHROPIC_DEFAULT_HAIKU_MODEL": "ours", "CLAUDE_CODE_SUBAGENT_MODEL": "ours", "CLAUDE_CODE_AUTO_MODE_MODEL": "ours"}
	original := []byte("{// jsonc\n\"env\":{\"ANTHROPIC_DEFAULT_HAIKU_MODEL\":\"before\",}}")
	owned, err := WriteClaudeModels(path, "", nil, managed, original, nil)
	if err != nil || len(owned) != 0 {
		t.Fatalf("owned = %v, %v", owned, err)
	}
	settings, err := readNativeJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"ANTHROPIC_DEFAULT_HAIKU_MODEL": "before", "CLAUDE_CODE_AUTO_MODE_MODEL": "edited", "CLAUDE_CODE_WEB_SEARCH_MODEL": "theirs"}
	if got := settings["env"].(map[string]any); !maps.Equal(got, want) {
		t.Fatalf("env = %v, want %v", got, want)
	}
}

func TestClaudeRoleValues(t *testing.T) {
	roles := map[string]string{"haiku": "p/h", "subagent": "p/s"}
	for _, test := range []struct{ main, opus string }{{"p/m", "p/m"}, {"opus", ""}, {"", ""}} {
		values := ClaudeRoleValues(test.main, roles)
		if len(values) != len(ClaudeRoles()) {
			t.Fatalf("values = %v", values)
		}
		want := map[string]ClaudeRoleValue{
			"opus":      {"opus", test.opus, test.opus != ""},
			"haiku":     {"haiku", "p/h", false},
			"subagent":  {"subagent", "p/s", false},
			"auto_mode": {"auto_mode", "", false},
		}
		for _, value := range values {
			if expected, ok := want[value.Name]; ok && value != expected {
				t.Errorf("main %q: got %+v, want %+v", test.main, value, expected)
			}
		}
	}
}
