package command

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/harness"
)

// TestEveryHarnessIsListed names every hand-written list that misses a harness
// of the registry.
func TestEveryHarnessIsListed(t *testing.T) {
	read := func(path, pattern string) string {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		found := regexp.MustCompile(pattern).Find(body)
		if found == nil {
			t.Fatalf("%s: nothing matches %s", path, pattern)
		}
		return string(found)
	}
	script := "../../scripts/testconfigure.py"
	agents := read(script, `(?m)^AGENTS = \(.*\)$`)
	configPaths := read(script, `(?s)def config_paths\(.*?\}\[agent\]`)
	sources := read("../../HARNESS_SOURCES.md", `(?s).*`)
	usage := map[string]string{
		"help (root_help.go)":                runTranscript(t, []string{"help"}),
		"run usage (infer.go)":               runTranscript(t, []string{"run", "--help"}),
		"configure usage (agentconfig.go)":   runTranscript(t, []string{"configure", "--help"}),
		"unconfigure usage (agentconfig.go)": runTranscript(t, []string{"unconfigure", "--help"}),
	}
	for _, id := range harness.IDs() {
		word := `\b` + regexp.QuoteMeta(id) + `\b`
		for list, text := range usage {
			if !regexp.MustCompile(word).MatchString(text) {
				t.Errorf("harness %q is missing from %s", id, list)
			}
		}
		if !strings.Contains(agents, `"`+id+`"`) {
			t.Errorf("harness %q is missing from AGENTS (%s)", id, script)
		}
		if !strings.Contains(configPaths, `"`+id+`":`) {
			t.Errorf("harness %q is missing from config_paths() (%s)", id, script)
		}
		// Prose capitalizes the name: "Pi", "Claude Code".
		if !regexp.MustCompile(`(?i)` + word).MatchString(sources) {
			t.Errorf("harness %q is missing from HARNESS_SOURCES.md", id)
		}
	}
}
