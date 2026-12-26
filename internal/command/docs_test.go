package command

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestCLIReferenceListsEveryCommand keeps the documentation site's command
// table in step with `bifrost help`.
func TestCLIReferenceListsEveryCommand(t *testing.T) {
	reference, err := os.ReadFile("../../website/src/content/docs/reference/cli.md")
	if err != nil {
		t.Fatal(err)
	}
	_, commands, _ := strings.Cut(runTranscript(t, []string{"help"}), "\nCommands:\n")
	commands, _, ok := strings.Cut(commands, "\n\n")
	if !ok {
		t.Fatal("bifrost help has no Commands section")
	}
	// A line is "  name, alias      description".
	names := regexp.MustCompile(`(?m)^  (\S.*?)\s{2,}`)
	for _, match := range names.FindAllStringSubmatch(commands, -1) {
		for _, name := range strings.Split(match[1], ", ") {
			if !strings.Contains(string(reference), "`"+name+"`") {
				t.Errorf("command %q is missing from the CLI reference page", name)
			}
		}
	}
}
