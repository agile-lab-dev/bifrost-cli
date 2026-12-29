package tui

import "github.com/maximhq/bifrost/cli/internal/worktree"

// worktreeTableKeys returns the keys the flow table gives screen.
func worktreeTableKeys(screen string) []string {
	flow := worktree.NewFlow()
	step, ok := flow.Step(screen)
	if !ok {
		return nil
	}
	var keys []string
	for _, edge := range step.Keys {
		keys = append(keys, edge.Key)
	}
	return keys
}
