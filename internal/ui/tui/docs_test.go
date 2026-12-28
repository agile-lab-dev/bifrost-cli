package tui

import (
	"flag"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/testenv"
)

var updateDocs = flag.Bool("update", false, "rewrite the generated documentation blocks")

func TestDocsLauncherKeys(t *testing.T) {
	named := map[string]string{"enter": "Enter", "esc": "Esc"}
	var rows [][]string
	for _, key := range readyKeys() {
		names := make([]string, len(key.keys))
		for i, name := range key.keys {
			if label, ok := named[name]; ok {
				name = label
			}
			names[i] = "`" + name + "`"
		}
		rows = append(rows, []string{strings.Join(names, ", "), key.action})
	}
	testenv.CheckGenerated(t, "../../../website/src/content/docs/start/launcher.md", "launcher-keys",
		testenv.MarkdownTable([]string{"Key", "Action"}, rows), *updateDocs)
}

func TestDocsLauncherExits(t *testing.T) {
	var rows [][]string
	for _, rule := range exitRules() {
		changes := "Dropped"
		if rule.saves {
			changes = "Saved first"
		}
		rows = append(rows, []string{rule.how, changes})
	}
	testenv.CheckGenerated(t, "../../../website/src/content/docs/start/launcher.md", "launcher-exits",
		testenv.MarkdownTable([]string{"Way out", "Changes"}, rows), *updateDocs)
}
