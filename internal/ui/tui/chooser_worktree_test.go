package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/maximhq/bifrost/cli/internal/worktree"
)

var errBadName = fmt.Errorf("x: %w", worktree.ErrInvalidName)

// withWorktree gives the chooser a worktree flow that records what it is asked.
func withWorktree(flow *WorktreeFlow) func(*ChooserConfig) {
	return func(cfg *ChooserConfig) {
		if flow == nil {
			flow = &WorktreeFlow{
				List:        func() ([]WorktreeOption, error) { return nil, nil },
				DefaultBase: func() string { return "origin/main" },
			}
		}
		cfg.Worktree = flow
	}
}

// TestChooserShowsWorktreeRow checks the Ready screen has a Worktree row when
// the chooser is given a worktree flow.
func TestChooserShowsWorktreeRow(t *testing.T) {
	c := newTestChooserWith(withWorktree(nil))
	if !slices.Contains(c.summaryActions(), summaryActionWorktree) {
		t.Fatalf("the Ready screen has no Worktree row: %v", c.summaryActions())
	}
}

// TestChooserHidesWorktreeRowOutsideARepository checks the row is absent when
// there is no worktree flow.
func TestChooserHidesWorktreeRowOutsideARepository(t *testing.T) {
	c := newTestChooser()
	if slices.Contains(c.summaryActions(), summaryActionWorktree) {
		t.Fatalf("the Ready screen has a Worktree row without a flow: %v", c.summaryActions())
	}
}

// TestChooserWOpensWorktreeList checks the w key opens the Worktree list.
func TestChooserWOpensWorktreeList(t *testing.T) {
	c := newTestChooserWith(withWorktree(nil))
	next, _ := c.Update(keyMsg("w"))
	got := next.(chooserModel)
	if got.phase != phaseWorktreeList {
		t.Fatalf("phase = %v, want phaseWorktreeList", got.phase)
	}
}

// TestWorktreeListCmdLoadsTheList checks opening the list sends a command that
// runs the flow's List, so git runs outside Update.
func TestWorktreeListCmdLoadsTheList(t *testing.T) {
	calls := 0
	flow := &WorktreeFlow{List: func() ([]WorktreeOption, error) {
		calls++
		return []WorktreeOption{{Name: "main", Path: "/repo", Current: true}}, nil
	}}
	c := newTestChooserWith(withWorktree(flow))
	next, cmd := c.Update(keyMsg("w"))
	got := next.(chooserModel)
	if cmd == nil {
		t.Fatal("w sent no command")
	}
	if calls != 0 {
		t.Fatalf("Update ran List %d times, want 0", calls)
	}
	msg, ok := cmd().(worktreesMsg)
	if !ok || len(msg.list) != 1 || msg.list[0].Name != "main" {
		t.Fatalf("list message = %+v", msg)
	}
	got, _ = got.applyWorktrees(msg)
	if len(got.worktrees) != 1 {
		t.Fatalf("worktrees = %v, want one", got.worktrees)
	}
}

// TestWorktreeListEscReturnsToReady checks Esc leaves the list for Ready.
func TestWorktreeListEscReturnsToReady(t *testing.T) {
	c := newTestChooserWith(withWorktree(nil))
	next, _ := c.Update(keyMsg("w"))
	got := next.(chooserModel)
	next, _ = got.Update(keyMsg("esc"))
	got = next.(chooserModel)
	if got.phase != phaseSummary {
		t.Fatalf("phase = %v, want phaseSummary", got.phase)
	}
}

// TestWorktreeScreensSendTheirKeysThroughTheTable checks each worktree screen
// has a way out for every key the flow table gives it.
func TestWorktreeScreensSendTheirKeysThroughTheTable(t *testing.T) {
	for _, screen := range []string{"list", "name", "base"} {
		step, ok := worktree.NewFlow().Step(screen)
		if !ok {
			t.Fatalf("the flow table has no %q screen", screen)
		}
		if len(step.Keys) == 0 {
			t.Errorf("screen %q has no keys in the flow table", screen)
		}
	}
	step, _ := worktree.NewFlow().Step("list")
	var keys []string
	for _, edge := range step.Keys {
		keys = append(keys, edge.Key)
	}
	if !slices.Contains(keys, "create") || !slices.Contains(keys, "esc") {
		t.Errorf("list keys = %v, want create and esc", keys)
	}
}

// TestWorktreeListFiltersAsYouType checks typing filters the list, backspace
// deletes, and the k, j and n keys filter like any other key.
func TestWorktreeListFiltersAsYouType(t *testing.T) {
	c := newTestChooserWith(withWorktree(nil))
	c.chooserModel = c.open(phaseWorktreeList)
	c.chooserModel, _ = c.applyWorktrees(worktreesMsg{
		request: WorktreeRequest{Action: WorktreeList},
		list: []WorktreeOption{
			{Name: "main", Path: "/repo", Current: true},
			{Name: "feature/x", Path: "/repo/.worktrees/feature-x"},
			{Name: "feature/y", Path: "/repo/.worktrees/feature-y"},
		},
	})
	c.chooserModel = pressKeys(c.chooserModel, "f", "e", "a")
	if got := len(c.worktreeMatches()); got != 2 {
		t.Fatalf("matches = %d, want the two feature worktrees", got)
	}
	if c.worktreeIdx != 0 {
		t.Errorf("cursor = %d, want 0 after typing", c.worktreeIdx)
	}
	next, _ := c.Update(keyMsg("k"))
	c.chooserModel = next.(chooserModel)
	if got := c.worktreeFilter.Value(); got != "feak" {
		t.Errorf("filter = %q, want feak: k filters too", got)
	}
	next, _ = c.Update(keyMsg("backspace"))
	c.chooserModel = next.(chooserModel)
	if got := c.worktreeFilter.Value(); got != "fea" {
		t.Errorf("filter = %q, want fea after backspace", got)
	}
	next, _ = c.Update(keyMsg("esc"))
	c.chooserModel = next.(chooserModel)
	if got := c.worktreeFilter.Value(); got != "" {
		t.Errorf("filter = %q, want esc to clear it", got)
	}
	if len(c.worktreeMatches()) != 3 {
		t.Errorf("matches = %d, want all three after clearing", len(c.worktreeMatches()))
	}
}

// TestWorktreeListEnterOnEmptyFilterChecks checks enter on a filter that
// matches nothing checks the typed name, and chooses it when the flow knows it.
func TestWorktreeListEnterOnEmptyFilterChecks(t *testing.T) {
	c := typed(t, "main", "new")
	next, cmd := c.updateKey(keyMsg("enter"))
	if cmd == nil {
		t.Fatal("enter sent no command")
	}
	msg, ok := cmd().(worktreesMsg)
	if !ok || msg.request != (WorktreeRequest{Action: WorktreeCheck, Name: "new"}) {
		t.Fatalf("message = %+v, want a check of new", msg)
	}
	if next.phase != phaseWorktreeList {
		t.Errorf("phase = %v, want phaseWorktreeList until the flow answers", next.phase)
	}
	got, _ := next.applyWorktrees(msg)
	if got.chosen.Worktree != "new" || got.phase != phaseSummary {
		t.Errorf("chosen = %q, phase = %v; want new on Ready", got.chosen.Worktree, got.phase)
	}
}

// TestWorktreeListShowsTheEmptyFilterHint checks a filter that matches nothing
// says the name becomes a new worktree.
func TestWorktreeListShowsTheEmptyFilterHint(t *testing.T) {
	c := newTestChooserWith(withWorktree(nil))
	c.chooserModel = c.open(phaseWorktreeList)
	c.chooserModel, _ = c.applyWorktrees(worktreesMsg{
		request: WorktreeRequest{Action: WorktreeList},
		list:    []WorktreeOption{{Name: "main", Path: "/repo", Current: true}},
	})
	c.chooserModel, _ = c.filterWorktreeList(keyMsg("z"))
	view := c.View()
	if !strings.Contains(view, `no worktree matches "z"`) {
		t.Errorf("view does not name the empty filter:\n%s", view)
	}
	if !strings.Contains(view, `+ create a worktree on branch "z"`) {
		t.Errorf("view does not say enter creates:\n%s", view)
	}
}

// TestWorktreeListScrollsLongLists checks a list longer than the cap shows a
// window with more-above and more-below hints.
func TestWorktreeListScrollsLongLists(t *testing.T) {
	var list []WorktreeOption
	for i := 0; i < 25; i++ {
		list = append(list, WorktreeOption{Name: fmt.Sprintf("branch-%02d", i), Path: fmt.Sprintf("/repo/.worktrees/branch-%02d", i)})
	}
	c := newTestChooserWith(withWorktree(nil))
	c.chooserModel = c.open(phaseWorktreeList)
	c.chooserModel, _ = c.applyWorktrees(worktreesMsg{
		request: WorktreeRequest{Action: WorktreeList}, list: list,
	})
	view := c.View()
	if strings.Count(view, "more above") != 0 {
		t.Errorf("the top of the list says more above:\n%s", view)
	}
	if !strings.Contains(view, "more below") {
		t.Error("the bottom of the list says nothing about more below")
	}
	c.chooserModel = pressKeys(c.chooserModel, "down", "down", "down", "down", "down")
	view = c.View()
	if !strings.Contains(view, "more below") {
		t.Errorf("the scrolled window loses the below hint:\n%s", view)
	}
	if !strings.Contains(view, "> branch-05") {
		t.Errorf("the cursor is not shown:\n%s", view)
	}
	if strings.Contains(view, "branch-24") {
		t.Errorf("the window shows the last row too early:\n%s", view)
	}
	for range 25 {
		c.chooserModel = pressKeys(c.chooserModel, "down")
	}
	if view := c.View(); !strings.Contains(view, "branch-24") {
		t.Errorf("the bottom row is unreachable:\n%s", view)
	}
}

// TestChooserReopensTheWorktreeScreen checks the chooser opens on the screen a
// failed flow named, with the name restored, and Init asks the flow for the
// data the screen shows.
func TestChooserReopensTheWorktreeScreen(t *testing.T) {
	for _, test := range []struct {
		name   string
		screen WorktreeScreen
		phase  chooserPhase
		action WorktreeAction
		data   bool // the screen shows data the flow must send
	}{
		{"list", WorktreeScreenList, phaseWorktreeList, WorktreeList, true},
		{"name", WorktreeScreenName, phaseWorktreeName, WorktreeList, false},
		{"base", WorktreeScreenBase, phaseWorktreeBase, WorktreeBases, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := newTestChooserWith(func(cfg *ChooserConfig) {
				withWorktree(nil)(cfg)
				cfg.Saved.Worktree = "feature/x"
				cfg.WorktreeScreen = test.screen
			})
			if c.phase != test.phase {
				t.Fatalf("phase = %v, want %v", c.phase, test.phase)
			}
			if test.screen != WorktreeScreenList && c.worktreeNameInput.Value() != "feature/x" {
				t.Errorf("name input = %q, want feature/x", c.worktreeNameInput.Value())
			}
			cmd := c.Init()
			if !test.data {
				if cmd != nil {
					t.Fatalf("Init sent %+v, want none", cmd)
				}
				return
			}
			msg, ok := cmd().(worktreesMsg)
			if !ok || msg.request.Action != test.action {
				t.Fatalf("Init sent %+v, want a %v request", msg, test.action)
			}
		})
	}
}

// TestWorktreeCheckRejectedKeepsTheName checks a name the flow refuses
// keeps the typed name with the reason.
func TestWorktreeCheckRejectedKeepsTheName(t *testing.T) {
	c := newTestChooserWith(withWorktree(nil))
	c.chooserModel = c.open(phaseWorktreeName)
	c.chooserModel, _ = c.updateWorktreeName(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	next, _ := c.Update(keyMsg("enter"))
	got := next.(chooserModel)
	got, _ = got.applyWorktrees(worktreesMsg{
		request: WorktreeRequest{Action: WorktreeCheck, Name: "x"}, err: errBadName,
	})
	if got.phase != phaseWorktreeName {
		t.Fatalf("phase = %v, want phaseWorktreeName", got.phase)
	}
	if got.message != errBadName.Error() {
		t.Fatalf("message = %q, want %q", got.message, errBadName.Error())
	}
	if got.worktreeNameInput.Value() != "x" {
		t.Errorf("name input = %q, want x kept", got.worktreeNameInput.Value())
	}
}

// TestWorktreeListShowsEveryWorktree checks the list screen lists what the
// flow returned.
func TestWorktreeListShowsEveryWorktree(t *testing.T) {
	c := newTestChooserWith(withWorktree(nil))
	c.chooserModel = c.open(phaseWorktreeList)
	c.chooserModel, _ = c.applyWorktrees(worktreesMsg{
		request: WorktreeRequest{Action: WorktreeList},
		list: []WorktreeOption{
			{Name: "main", Path: "/repo", Current: true},
			{Name: "feature/x", Path: "/repo/.worktrees/feature-x"},
		},
	})
	view := c.View()
	for _, want := range []string{"main", "feature/x", "/repo/.worktrees/feature-x"} {
		if !strings.Contains(view, want) {
			t.Errorf("view does not show %q:\n%s", want, view)
		}
	}
}

// TestWorktreeBaseScreenOffersTheDefaultFirst checks the Base screen lists the
// branches the flow offers, the default first.
func TestWorktreeBaseScreenOffersTheDefaultFirst(t *testing.T) {
	flow := &WorktreeFlow{
		DefaultBase: func() string { return "origin/main" },
		Bases:       func() []string { return []string{"main", "origin/main", "origin/dev"} },
	}
	c := newTestChooserWith(withWorktree(flow))
	c.chooserModel, _ = c.applyWorktrees(worktreesMsg{
		request: WorktreeRequest{Action: WorktreeBases}, bases: flow.bases(),
	})
	c.chooserModel = c.open(phaseWorktreeBase)
	if got := c.worktreeBaseDraft(); got != "origin/main" {
		t.Fatalf("base draft = %q, want origin/main", got)
	}
	view := c.View()
	for _, want := range []string{"origin/main", "origin/dev", "main"} {
		if !strings.Contains(view, want) {
			t.Errorf("view does not show %q:\n%s", want, view)
		}
	}
}

// TestWorktreeBaseFiltersAsYouType checks typing filters the Base screen and
// enter chooses the highlighted base.
func TestWorktreeBaseFiltersAsYouType(t *testing.T) {
	flow := &WorktreeFlow{
		DefaultBase: func() string { return "origin/main" },
		Bases:       func() []string { return []string{"origin/dev", "origin/main"} },
	}
	c := newTestChooserWith(withWorktree(flow))
	c.chooserModel, _ = c.applyWorktrees(worktreesMsg{
		request: WorktreeRequest{Action: WorktreeBases}, bases: flow.bases(),
	})
	c.chooserModel = c.open(phaseWorktreeBase)
	c.returnTo = phaseSummary
	c.worktreeNameInput.SetValue("feature/x")
	c.chooserModel = pressKeys(c.chooserModel, "d", "e", "v")
	if got := len(c.baseMatches()); got != 1 {
		t.Fatalf("matches = %d, want origin/dev only", got)
	}
	got, _ := c.updateKey(keyMsg("enter"))
	if got.phase != phaseSummary || got.chosen.Worktree != "feature/x" || got.chosen.WorktreeBase != "origin/dev" {
		t.Errorf("phase = %v, chosen = %q from %q; want Ready with feature/x from origin/dev", got.phase, got.chosen.Worktree, got.chosen.WorktreeBase)
	}
}

// TestWorktreeFetchFailurePreselectsTheLocalBase checks the Base screen reopened
// after a base that could not be fetched highlights the local counterpart.
func TestWorktreeFetchFailurePreselectsTheLocalBase(t *testing.T) {
	c := newTestChooserWith(func(cfg *ChooserConfig) {
		withWorktree(nil)(cfg)
		cfg.Saved.Worktree, cfg.Saved.WorktreeBase = "feature/x", "origin/main"
		cfg.WorktreeFallback = "main"
		cfg.WorktreeScreen = WorktreeScreenBase
	})
	got, _ := c.applyWorktrees(worktreesMsg{
		request: WorktreeRequest{Action: WorktreeBases}, bases: []string{"origin/main", "main", "dev"},
	})
	if draft := got.worktreeBaseDraft(); draft != "main" || len(got.baseMatches()) != 3 {
		t.Errorf("draft = %q of %v, want main among all three", draft, got.baseMatches())
	}
}

// TestWorktreeCheckSetsTheChoice checks a known name sets the chosen worktree,
// with no base, and returns to Ready.
func TestWorktreeCheckSetsTheChoice(t *testing.T) {
	c := newTestChooserWith(withWorktree(nil))
	c.chooserModel, _ = c.applyWorktrees(worktreesMsg{
		request: WorktreeRequest{Action: WorktreeCheck, Name: "feature/x"},
	})
	if c.chosen.Worktree != "feature/x" || c.chosen.WorktreeBase != "" || c.phase != phaseSummary {
		t.Fatalf("chosen = %q from %q, phase = %v", c.chosen.Worktree, c.chosen.WorktreeBase, c.phase)
	}
	if got := c.edits().Worktree; got == nil || *got != "feature/x" {
		t.Fatalf("edits.Worktree = %v", got)
	}
}

// TestWorktreeIsNotUnsaved checks the worktree never appears in Unsaved: it is
// not saved.
func TestWorktreeIsNotUnsaved(t *testing.T) {
	c := newTestChooserWith(withWorktree(nil))
	c.chooserModel, _ = c.applyWorktrees(worktreesMsg{
		request: WorktreeRequest{Action: WorktreeCheck, Name: "feature/x"},
	})
	for _, name := range c.edits().Unsaved() {
		if name == "worktree" {
			t.Fatalf("Unsaved names the worktree: %v", c.edits().Unsaved())
		}
	}
}

// typed opens the Worktree list on one worktree and types text into it.
func typed(t *testing.T, name, text string) *testChooser {
	t.Helper()
	c := newTestChooserWith(withWorktree(nil))
	c.chooserModel = c.open(phaseWorktreeList)
	c.returnTo = phaseSummary
	c.chooserModel, _ = c.applyWorktrees(worktreesMsg{
		request: WorktreeRequest{Action: WorktreeList},
		list:    []WorktreeOption{{Name: name, Path: "/repo/.worktrees/a-long-enough-path-to-wrap-the-popup/" + name}},
	})
	for _, r := range text {
		c.chooserModel, _ = c.updateKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return c
}

func TestWorktreeListDownOnNoMatchThenEnterCreates(t *testing.T) {
	c := typed(t, "main", "zz")
	c.chooserModel, _ = c.updateKey(keyMsg("down"))
	next, cmd := c.updateKey(keyMsg("enter"))
	if cmd == nil || !next.checking {
		t.Fatal("enter sent no check")
	}
	if _, again := next.updateKey(keyMsg("enter")); again != nil {
		t.Error("a second enter sent the check again")
	}
}

func TestWorktreeFilterTakesYWithAnUpdateAvailable(t *testing.T) {
	c := typed(t, "main", "")
	c.cfg.UpdateVersion = "v9"
	next, _ := c.updateKey(keyMsg("y"))
	if next.worktreeFilter.Value() != "y" || next.exit == ExitUpdate {
		t.Errorf("filter = %q, exit = %v", next.worktreeFilter.Value(), next.exit)
	}
}

func TestWorktreeFilterKeepsPunctuation(t *testing.T) {
	if c := typed(t, "feature/x", "feature-x"); len(c.worktreeMatches()) != 0 {
		t.Error("feature-x matched feature/x")
	}
}

func TestWorktreeCheckFailureReturnsToReady(t *testing.T) {
	check := WorktreeRequest{Action: WorktreeCheck, Name: "new"}
	got, _ := typed(t, "main", "new").applyWorktrees(worktreesMsg{request: check, err: errors.New("boom")})
	if got.phase != phaseSummary || got.message != "boom" {
		t.Errorf("phase = %v, message = %q; want Ready with the error", got.phase, got.message)
	}
}

func TestWorktreeListFitsAShortTerminal(t *testing.T) {
	var list []WorktreeOption
	for i := range 25 {
		list = append(list, WorktreeOption{Name: fmt.Sprintf("branch-%02d", i), Path: "/repo/.worktrees/a-long-enough-path-to-wrap-the-popup-box/x"})
	}
	for _, height := range []int{16, 24} {
		c := typed(t, "main", "")
		c.width, c.height = 80, height
		c.cfg.UpdateVersion = "v9"
		c.chooserModel, _ = c.applyWorktrees(worktreesMsg{request: WorktreeRequest{Action: WorktreeList}, list: list})
		if got := lipgloss.Height(c.View()); got > height {
			t.Errorf("height %d: the view is %d lines:\n%s", height, got, c.View())
		}
	}
}

func TestReopenedWorktreeListTakesTyping(t *testing.T) {
	c := newTestChooserWith(func(cfg *ChooserConfig) {
		withWorktree(nil)(cfg)
		cfg.WorktreeScreen = WorktreeScreenList
	})
	next, _ := c.updateKey(keyMsg("a"))
	if next.worktreeFilter.Value() != "a" {
		t.Errorf("filter = %q, want a", next.worktreeFilter.Value())
	}
}

func TestWorktreeListOffersToCreateASubstringOfABranch(t *testing.T) {
	c := typed(t, "fix-login-2", "fix-login")
	if !strings.Contains(c.View(), `+ create a worktree on branch "fix-login"`) {
		t.Fatalf("no create row:\n%s", c.View())
	}
	c.chooserModel, _ = c.updateKey(keyMsg("down"))
	_, cmd := c.updateKey(keyMsg("enter"))
	if msg, ok := cmd().(worktreesMsg); !ok || msg.request.Name != "fix-login" {
		t.Errorf("enter sent %+v, want a check of fix-login", msg)
	}
	if exact := typed(t, "main", "main"); exact.createName() != "" {
		t.Error("an exact name offers a create row")
	}
}

func TestWorktreeBaseIsAskedForANewBranchOnly(t *testing.T) {
	for _, known := range []bool{true, false} {
		c := newTestChooserWith(withWorktree(&WorktreeFlow{
			Known:       func(string) (bool, error) { return known, nil },
			DefaultBase: func() string { return "origin/main" },
		}))
		c.chooserModel = c.open(phaseWorktreeList)
		c.returnTo = phaseSummary
		c.chooserModel, _ = c.updateKey(keyMsg("x"))
		next, cmd := c.updateKey(keyMsg("enter"))
		got, cmd := next.applyWorktrees(cmd().(worktreesMsg))
		base := ""
		if !known {
			if got.phase != phaseWorktreeBase {
				t.Fatalf("phase = %v, want Base", got.phase)
			}
			got, _ = got.applyWorktrees(cmd().(worktreesMsg))
			got, cmd = got.updateKey(keyMsg("enter"))
			if cmd != nil {
				t.Error("the Base screen sent a request: nothing is created before launch")
			}
			base = "origin/main"
		}
		if got.phase != phaseSummary || got.chosen.Worktree != "x" || got.chosen.WorktreeBase != base {
			t.Errorf("known %v: phase = %v, chosen = %q from %q; want Ready with x from %q", known, got.phase, got.chosen.Worktree, got.chosen.WorktreeBase, base)
		}
	}
}

// TestWorktreeListKeepsThePendingChoice checks a worktree not created yet is
// listed, and choosing it again keeps its base.
func TestWorktreeListKeepsThePendingChoice(t *testing.T) {
	c := newTestChooserWith(withWorktree(nil))
	c.chosen.Worktree, c.chosen.WorktreeBase = "feature/x", "dev"
	c.chooserModel = c.open(phaseWorktreeList)
	c.returnTo = phaseSummary
	c.chooserModel, _ = c.applyWorktrees(worktreesMsg{
		request: WorktreeRequest{Action: WorktreeList},
		list:    []WorktreeOption{{Name: "main", Path: "/repo", Current: true}},
	})
	got, _ := c.updateKey(keyMsg("enter"))
	if got.chosen.Worktree != "feature/x" || got.chosen.WorktreeBase != "dev" {
		t.Errorf("chosen = %q from %q, want feature/x from dev", got.chosen.Worktree, got.chosen.WorktreeBase)
	}
}

// TestWorktreeBaseOfAnotherBranchIsNotPreselected checks a new name starts on
// the default base.
func TestWorktreeBaseOfAnotherBranchIsNotPreselected(t *testing.T) {
	c := newTestChooserWith(withWorktree(nil))
	c.chosen.Worktree, c.chosen.WorktreeBase = "a", "dev"
	bases := worktreesMsg{request: WorktreeRequest{Action: WorktreeBases}, bases: []string{"origin/main", "dev"}}
	for name, want := range map[string]string{"b": "origin/main", "a": "dev"} {
		got, _ := c.openBase(name)
		got, _ = got.applyWorktrees(bases)
		if draft := got.worktreeBaseDraft(); draft != want {
			t.Errorf("%s: draft = %q, want %q", name, draft, want)
		}
	}
}
