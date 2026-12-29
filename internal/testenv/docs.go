package testenv

import (
	"os"
	"strings"
	"testing"
)

// CheckGenerated keeps the text between the markers of name in the file at path
// in step with want, and rewrites it when update is set.
func CheckGenerated(t *testing.T, path, name, want string, update bool) {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	begin, end := "<!-- generated:"+name+" -->\n", "<!-- /generated -->"
	before, rest, found := strings.Cut(string(body), begin)
	got, after, closed := strings.Cut(rest, end)
	if !found || !closed {
		t.Fatalf("%s has no %q block", path, name)
	}
	if got == want {
		return
	}
	if !update {
		t.Errorf("%s: block %q is stale; run 'go test ./internal/command ./internal/ui/tui ./internal/worktree -run Docs -update'", path, name)
		return
	}
	if err := os.WriteFile(path, []byte(before+begin+want+end+after), 0o644); err != nil { //nolint:gosec // G306: a documentation page
		t.Fatal(err)
	}
}

// MarkdownTable renders a header and its rows.
func MarkdownTable(header []string, rows [][]string) string {
	var table strings.Builder
	line := func(cells []string) { table.WriteString("| " + strings.Join(cells, " | ") + " |\n") }
	line(header)
	table.WriteString(strings.Repeat("|---", len(header)) + "|\n")
	for _, row := range rows {
		line(row)
	}
	return table.String()
}
