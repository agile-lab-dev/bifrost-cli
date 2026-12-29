package command

import (
	"testing"

	"github.com/maximhq/bifrost/cli/internal/testenv"
	"github.com/maximhq/bifrost/cli/internal/worktree"
)

// TestDocsWorktreeDiagram keeps the flow diagram in step with the flow table.
func TestDocsWorktreeDiagram(t *testing.T) {
	diagram := worktree.NewFlow().RenderMermaid()
	testenv.CheckGenerated(t, docsRoot+"guides/worktrees.md", "worktree-diagram", "```mermaid\n"+diagram+"```\n", *updateGolden)
}
