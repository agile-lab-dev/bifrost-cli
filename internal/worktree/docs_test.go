package worktree

import (
	"flag"
	"fmt"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/testenv"
)

var updateGolden = flag.Bool("update", false, "rewrite the generated doc blocks")

const docsRoot = "../../website/src/content/docs/"

// TestDocsWorktreeDiagram keeps the flow diagram in step with the flow table.
func TestDocsWorktreeDiagram(t *testing.T) {
	diagram := renderMermaid(NewFlow())
	want := "`" + "`" + "`" + "mermaid\n" + diagram + "`" + "`" + "`" + "\n"
	testenv.CheckGenerated(t, docsRoot+"guides/worktrees.md", "worktree-diagram", want, *updateGolden)
}

// TestDocsDefaultBase keeps the order in which the guide names the bases.
func TestDocsDefaultBase(t *testing.T) {
	last := len(preferredBases) - 1
	testenv.CheckSays(t, docsRoot+"guides/worktrees.md",
		"first that exists of `"+strings.Join(preferredBases[:last], "`, `")+"` and `"+preferredBases[last]+"`")
}

// TestMermaidDrawsEveryStep checks the diagram has a node for every step, and
// leaves out the failing arrows the docs caption explains.
func TestMermaidDrawsEveryStep(t *testing.T) {
	f := NewFlow()
	diagram := renderMermaid(f)
	if !strings.HasPrefix(diagram, "flowchart TD\n") {
		t.Fatalf("diagram = %q", diagram)
	}
	for _, step := range f.table.Steps {
		if !strings.Contains(diagram, nodeID(step.Name)) {
			t.Errorf("diagram has no node for step %q", step.Name)
		}
	}
	for _, link := range links(f) {
		if link.key == "fails" {
			if strings.Contains(diagram, "-->|fails|") {
				t.Errorf("diagram has a failing arrow from %q", link.from)
			}
			continue
		}
		if !strings.Contains(diagram, nodeID(link.from)+" -->|"+link.key+"| "+nodeID(link.to)) {
			t.Errorf("diagram has no arrow %s -->|%s| %s", link.from, link.key, link.to)
		}
	}
}

// renderMermaid returns the docs diagram: the flow as a Mermaid flowchart.
// Failing arrows are left out; the docs caption says that any failure returns
// to Ready with the error.
func renderMermaid(f *Flow) string {
	var b strings.Builder
	b.WriteString("flowchart TD\n")
	for _, link := range links(f) {
		if link.key == "fails" {
			continue
		}
		fmt.Fprintf(&b, "    %s -->|%s| %s\n", nodeID(link.from), link.key, nodeID(link.to))
	}
	return b.String()
}

// nodeID is the Mermaid identifier of step: letters, digits and underscores.
func nodeID(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}
