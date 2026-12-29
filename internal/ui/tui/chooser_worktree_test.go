package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/maximhq/bifrost/cli/internal/worktree"
)

var errBadName = errors.New("not a valid branch name")

// withWorktree gives the chooser a worktree flow that records what it is asked.
func withWorktree(flow *WorktreeFlow) func(*ChooserConfig) {
	return func(cfg *ChooserConfig) {
		if flow == nil {
			flow = &WorktreeFlow{
				Validate:    func(string) error { return nil },
				List:        func() ([]WorktreeOption, error) { return nil, nil },
				Create:      func(name, _ string) (string, error) { return "/repo/.worktrees/" + name, nil },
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
	if !slices.Contains(keys, "new") || !slices.Contains(keys, "esc") {
		t.Errorf("list keys = %v, want new and esc", keys)
	}
}

// TestNewWorktreeNameScreen checks the Name screen takes the name, then the
// flow validates it.
func TestNewWorktreeNameScreen(t *testing.T) {
	var validated []string
	flow := &WorktreeFlow{
		Validate:    func(name string) error { validated = append(validated, name); return nil },
		DefaultBase: func() string { return "origin/main" },
	}
	c := newTestChooserWith(withWorktree(flow))
	c.chooserModel = c.open(phaseWorktreeName)
	for _, r := range "feature/x" {
		next, _ := c.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		c.chooserModel = next.(chooserModel)
	}
	next, _ := c.Update(keyMsg("enter"))
	got := next.(chooserModel)
	// The command is sent, not run: the message answers it.
	if len(validated) != 0 {
		t.Fatalf("the chooser ran git: %v", validated)
	}
	if got.phase != phaseWorktreeName {
		t.Fatalf("phase = %v, want phaseWorktreeName until the flow answers", got.phase)
	}
}

// TestWorktreeValidateCmdValidates checks enter asks the flow to validate when
// the command runs, and the answer opens the Base screen and asks for bases.
func TestWorktreeValidateCmdValidates(t *testing.T) {
	var validated []string
	flow := &WorktreeFlow{
		Validate:    func(name string) error { validated = append(validated, name); return nil },
		DefaultBase: func() string { return "origin/main" },
	}
	c := newTestChooserWith(withWorktree(flow))
	c.chooserModel = c.open(phaseWorktreeName)
	c.worktreeNameInput.SetValue("feature/x")
	next, cmd := c.Update(keyMsg("enter"))
	got := next.(chooserModel)
	if len(validated) != 0 {
		t.Fatalf("Update ran Validate: %v", validated)
	}
	msg, ok := cmd().(worktreesMsg)
	if !ok || msg.request.Name != "feature/x" {
		t.Fatalf("validate message = %+v", msg)
	}
	if len(validated) != 1 {
		t.Fatalf("Validate ran %d times, want once", len(validated))
	}
	got, bases := got.applyWorktrees(msg)
	if got.phase != phaseWorktreeBase {
		t.Fatalf("phase = %v, want phaseWorktreeBase", got.phase)
	}
	answer, ok := bases().(worktreesMsg)
	if !ok || answer.request.Action != WorktreeBases {
		t.Fatalf("bases message = %+v", answer)
	}
	got, _ = got.applyWorktrees(answer)
	if got.worktreeBaseDraft() != "origin/main" {
		t.Fatalf("base draft = %q, want origin/main", got.worktreeBaseDraft())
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
		{"name", WorktreeScreenName, phaseWorktreeName, WorktreeValidate, false},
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

// TestWorktreeNameRejectedStaysOnName checks an invalid name keeps the Name
// screen open with the reason.
func TestWorktreeNameRejectedStaysOnName(t *testing.T) {
	c := newTestChooserWith(withWorktree(nil))
	c.chooserModel = c.open(phaseWorktreeName)
	c.chooserModel, _ = c.updateWorktreeName(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	next, _ := c.Update(keyMsg("enter"))
	got := next.(chooserModel)
	got, _ = got.applyWorktrees(worktreesMsg{
		request: WorktreeRequest{Action: WorktreeValidate, Name: "x"}, err: errBadName,
	})
	if got.phase != phaseWorktreeName {
		t.Fatalf("phase = %v, want phaseWorktreeName", got.phase)
	}
	if got.message != errBadName.Error() {
		t.Fatalf("message = %q, want %q", got.message, errBadName.Error())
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

// TestWorktreeBaseMovesAndCreatesFromTheChosenBase checks up/down moves the
// highlight and enter asks the flow to create from the highlighted base.
func TestWorktreeBaseMovesAndCreatesFromTheChosenBase(t *testing.T) {
	var created []string
	flow := &WorktreeFlow{
		DefaultBase: func() string { return "origin/main" },
		Bases:       func() []string { return []string{"main", "origin/main", "origin/dev"} },
		Create: func(name, base string) (string, error) {
			created = append(created, name+" from "+base)
			return "/repo/.worktrees/" + name, nil
		},
	}
	c := newTestChooserWith(withWorktree(flow))
	c.chooserModel, _ = c.applyWorktrees(worktreesMsg{
		request: WorktreeRequest{Action: WorktreeBases}, bases: flow.bases(),
	})
	c.chooserModel = c.open(phaseWorktreeBase)
	c.worktreeNameInput.SetValue("feature/x")
	next, _ := c.Update(keyMsg("down"))
	got := next.(chooserModel)
	if got.worktreeBaseDraft() != "main" {
		t.Fatalf("base draft = %q, want main after down", got.worktreeBaseDraft())
	}
	_, cmd := got.Update(keyMsg("enter"))
	if cmd == nil {
		t.Fatal("enter sent no command")
	}
	if len(created) != 0 {
		t.Fatalf("Update ran git: %v", created)
	}
	msg, ok := cmd().(worktreesMsg)
	if !ok || msg.request.Base != "main" || msg.request.Name != "feature/x" {
		t.Fatalf("enter sent %+v, want a create of feature/x from main", msg)
	}
	if len(created) != 1 {
		t.Fatalf("create called %v, want the flow called once", created)
	}
}

// TestWorktreeFetchFailurePreselectsTheLocalBase checks a base the flow could
// not fetch reopens the Base screen with the local counterpart highlighted.
func TestWorktreeFetchFailurePreselectsTheLocalBase(t *testing.T) {
	flow := &WorktreeFlow{
		Validate:    func(string) error { return nil },
		DefaultBase: func() string { return "origin/main" },
		Bases:       func() []string { return []string{"origin/main", "main"} },
		LocalBase:   func(string) string { return "main" },
	}
	c := newTestChooserWith(withWorktree(flow))
	c.chooserModel = c.open(phaseWorktreeBase)
	c.worktreeNameInput.SetValue("feature/x")
	c.worktreeBases = []string{"origin/main", "main"}
	got, _ := c.applyWorktrees(worktreesMsg{
		request: WorktreeRequest{Action: WorktreeCreate, Name: "feature/x", Base: "origin/main"},
		err:     errors.New("could not fetch origin/main: no route to host"),
	})
	if got.phase != phaseWorktreeBase {
		t.Fatalf("phase = %v, want phaseWorktreeBase", got.phase)
	}
	if got.message == "" {
		t.Error("the failure says nothing")
	}
	if draft := got.worktreeBaseDraft(); draft != "main" {
		t.Errorf("base draft = %q, want the local base main", draft)
	}
}

// TestWorktreeCreateSetsTheChoice checks a successful create sets the chosen
// worktree and returns to Ready.
func TestWorktreeCreateSetsTheChoice(t *testing.T) {
	c := newTestChooserWith(withWorktree(nil))
	c.chooserModel, _ = c.applyWorktrees(worktreesMsg{
		request: WorktreeRequest{Action: WorktreeCreate, Name: "feature/x", Base: "origin/main"},
		path:    "/repo/.worktrees/feature-x",
	})
	if c.chosen.Worktree != "feature/x" || c.phase != phaseSummary {
		t.Fatalf("chosen = %q, phase = %v", c.chosen.Worktree, c.phase)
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
		request: WorktreeRequest{Action: WorktreeCreate, Name: "feature/x"},
	})
	for _, name := range c.edits().Unsaved() {
		if name == "worktree" {
			t.Fatalf("Unsaved names the worktree: %v", c.edits().Unsaved())
		}
	}
}
