package worktree

import (
	"strings"
	"testing"
)

// TestMermaidDrawsEveryStep checks the diagram has a node for every step, and
// leaves out the failing arrows the docs caption explains.
func TestMermaidDrawsEveryStep(t *testing.T) {
	f := NewFlow()
	diagram := f.RenderMermaid()
	if !strings.HasPrefix(diagram, "flowchart TD\n") {
		t.Fatalf("diagram = %q", diagram)
	}
	for _, step := range f.table.Steps {
		if !strings.Contains(diagram, nodeID(step.Name)) {
			t.Errorf("diagram has no node for step %q", step.Name)
		}
	}
	for _, edge := range f.Links() {
		if edge.Key == "fails" {
			if strings.Contains(diagram, "-->|fails|") {
				t.Errorf("diagram has a failing arrow from %q", edge.From)
			}
			continue
		}
		if !strings.Contains(diagram, nodeID(edge.From)+" -->|"+edge.Key+"| "+nodeID(edge.To)) {
			t.Errorf("diagram has no arrow %s -->|%s| %s", edge.From, edge.Key, edge.To)
		}
	}
}
