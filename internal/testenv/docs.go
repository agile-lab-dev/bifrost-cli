package testenv

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// Regenerate is the command that rewrites what is stale.
const Regenerate = "go test ./internal/command ./internal/ui/tui ./internal/worktree -run Docs -update"

const regenerate = "run '" + Regenerate + "'"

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
		t.Errorf("%s: block %q is stale; "+regenerate, path, name)
		return
	}
	if err := os.WriteFile(path, []byte(before+begin+want+end+after), 0o644); err != nil { //nolint:gosec // G306: a documentation page
		t.Fatal(err)
	}
}

// CheckSays fails on each fact that the file at path does not say, however it
// wraps its lines.
func CheckSays(t *testing.T, path string, facts ...string) {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(body)), " ")
	for _, fact := range facts {
		if !strings.Contains(text, fact) {
			t.Errorf("%s does not say %q", path, fact)
		}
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

// CheckGeneratedFile keeps the file at path equal to want, and rewrites it when
// update is set.
func CheckGeneratedFile(t *testing.T, path string, want []byte, update bool) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err == nil && bytes.Equal(got, want) {
		return
	}
	if !update {
		t.Errorf("%s is stale; "+regenerate, path)
		return
	}
	if err := os.WriteFile(path, want, 0o644); err != nil { //nolint:gosec // G306: documentation data
		t.Fatal(err)
	}
}
