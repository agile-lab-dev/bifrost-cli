package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

var errKept = errors.New("contains modified or untracked files")

// listed opens the Worktree list on a main checkout, a worktree, a detached one
// and a pending one, with the cursor on row, recording what is removed.
func listed(t *testing.T, row int, removed *[]string, result error) *testChooser {
	t.Helper()
	c := newTestChooserWith(withWorktree(&WorktreeFlow{
		List: func() ([]WorktreeOption, error) {
			if errors.Is(result, errKept) {
				return []WorktreeOption{{Name: "feature/x", Path: "/repo/.worktrees/feature-x"}}, nil
			}
			return nil, nil
		},
		Remove: func(path string) error {
			*removed = append(*removed, path)
			return result
		},
	}))
	c.chooserModel = c.open(phaseWorktreeList)
	c.returnTo = phaseSummary
	c.chooserModel, _ = c.applyWorktrees(worktreesMsg{
		request: WorktreeRequest{Action: WorktreeList},
		list: []WorktreeOption{
			{Name: "main", Path: "/repo", Main: true},
			{Name: "feature/x", Path: "/repo/.worktrees/feature-x"},
			{Path: "/repo/.worktrees/detached"},
			{Name: "new", Pending: true},
			{Name: "here", Path: "/repo/.worktrees/here", Current: true},
		},
	})
	c.worktreeIdx = row
	return c
}

func TestWorktreeDeleteAsksFirst(t *testing.T) {
	var removed []string
	c := listed(t, 1, &removed, nil)
	next, cmd := c.updateKey(keyMsg("delete"))
	if next.prompt != promptRemoveWorktree || cmd != nil || len(removed) != 0 {
		t.Fatalf("prompt = %v, cmd = %v, removed = %v; want only the question", next.prompt, cmd != nil, removed)
	}
	view := next.View()
	for _, want := range []string{"Delete worktree", "feature-x", "ignored files"} {
		if !strings.Contains(view, want) {
			t.Errorf("the dialog does not say %q:\n%s", want, view)
		}
	}
	// No is highlighted: enter, like n and esc, removes nothing.
	for _, key := range []string{"enter", "n", "esc"} {
		got, cmd := next.updateKey(keyMsg(key))
		if got.prompt != promptNone || got.phase != phaseWorktreeList || cmd != nil {
			t.Errorf("%s: prompt = %v, phase = %v; want the list and no command", key, got.prompt, got.phase)
		}
	}
}

func TestWorktreeDeleteRemovesAndForgetsTheChoice(t *testing.T) {
	var removed []string
	c := listed(t, 1, &removed, nil)
	c.chosen.Worktree = "feature/x"
	next, _ := c.updateKey(keyMsg("delete"))
	next, cmd := next.updateKey(keyMsg("y"))
	if cmd == nil || !next.checking || len(removed) != 0 {
		t.Fatalf("cmd = %v, checking = %v, removed = %v; want git to run outside Update", cmd != nil, next.checking, removed)
	}
	got, _ := next.applyWorktrees(cmd().(worktreesMsg))
	if len(removed) != 1 || removed[0] != "/repo/.worktrees/feature-x" {
		t.Fatalf("removed = %v", removed)
	}
	if got.chosen.Worktree != "" || got.checking || got.phase != phaseWorktreeList {
		t.Errorf("chosen = %q, checking = %v, phase = %v", got.chosen.Worktree, got.checking, got.phase)
	}
	if len(got.worktrees) != 0 {
		t.Errorf("worktrees = %v, want the reloaded list", got.worktrees)
	}
}

func TestWorktreeDeleteShowsGitRefusal(t *testing.T) {
	var removed []string
	c := listed(t, 1, &removed, errKept)
	c.chosen.Worktree = "feature/x"
	next, _ := c.updateKey(keyMsg("delete"))
	next, cmd := next.updateKey(keyMsg("y"))
	got, _ := next.applyWorktrees(cmd().(worktreesMsg))
	if got.failure != errKept.Error() || got.chosen.Worktree != "feature/x" || got.phase != phaseWorktreeList {
		t.Errorf("message = %q, chosen = %q, phase = %v", got.failure, got.chosen.Worktree, got.phase)
	}
}

// Git can drop a worktree and then fail to delete its directory.
func TestWorktreeDeleteForgetsAHalfRemovedWorktree(t *testing.T) {
	var removed []string
	c := listed(t, 1, &removed, errors.New("permission denied"))
	c.chosen.Worktree = "feature/x"
	next, _ := c.updateKey(keyMsg("delete"))
	next, cmd := next.updateKey(keyMsg("y"))
	got, _ := next.applyWorktrees(cmd().(worktreesMsg))
	if got.failure != "permission denied" || got.chosen.Worktree != "" || len(got.worktrees) != 0 {
		t.Errorf("message = %q, chosen = %q, worktrees = %v", got.failure, got.chosen.Worktree, got.worktrees)
	}
}

func TestWorktreeDeleteWarnsOfADetachedHead(t *testing.T) {
	var removed []string
	next, _ := listed(t, 2, &removed, nil).updateKey(keyMsg("delete"))
	if next.prompt != promptRemoveWorktree || !strings.Contains(next.View(), "detached") {
		t.Errorf("no warning:\n%s", next.View())
	}
}

func TestWorktreeDeleteRefusesWithoutAsking(t *testing.T) {
	var removed []string
	for name, row := range map[string]int{"main": 0, "pending": 3, "current": 4} {
		next, _ := listed(t, row, &removed, nil).updateKey(keyMsg("delete"))
		if next.prompt != promptNone || next.message == "" {
			t.Errorf("%s: prompt = %v, message = %q; want a reason and no question", name, next.prompt, next.message)
		}
	}
	// The create row is not a worktree.
	c := listed(t, 0, &removed, nil)
	c.chooserModel = pressKeys(c.chooserModel, "z")
	if next, _ := c.updateKey(keyMsg("delete")); next.prompt != promptNone {
		t.Error("the create row asked to delete")
	}
}

// An error is red; a note is not. Typing drops either.
func TestWorktreeFailureIsShownInRed(t *testing.T) {
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	red := newChooserStyles().errorStyle.Render("boom")
	c := typed(t, "main", "")
	c.chooserModel, _ = c.applyWorktrees(worktreesMsg{request: WorktreeRequest{Action: WorktreeList}, err: errors.New("boom")})
	if !strings.Contains(c.View(), red) {
		t.Errorf("the error is not red:\n%q", c.View())
	}
	if got := pressKeys(c.chooserModel, "a"); strings.Contains(got.View(), "boom") {
		t.Error("typing keeps the error")
	}
	reopened := newTestChooserWith(func(cfg *ChooserConfig) { cfg.Failure = "boom" })
	if !strings.Contains(reopened.View(), red) {
		t.Errorf("a failed launch is not red:\n%q", reopened.View())
	}
}
