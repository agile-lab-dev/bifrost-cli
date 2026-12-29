package worktree

import (
	"fmt"
	"strings"
)

// RenderMermaid returns the docs diagram: the flow as a Mermaid flowchart.
// Failing arrows are left out; the docs caption says that any failure returns
// to Ready with the error.
func (f *Flow) RenderMermaid() string {
	var b strings.Builder
	b.WriteString("flowchart TD\n")
	for _, step := range f.table.Steps {
		for _, edge := range stepEdges(step) {
			if edge.Key == "fails" {
				continue
			}
			fmt.Fprintf(&b, "    %s -->|%s| %s\n", nodeID(step.Name), edge.Key, nodeID(edge.To))
		}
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
