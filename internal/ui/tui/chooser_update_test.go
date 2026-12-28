package tui

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/maximhq/bifrost/cli/internal/harness"
)

// chooserState is everything Update can change, plus what it asked for.
type chooserState struct {
	phase  chooserPhase
	exit   Exit
	prompt promptKind

	returnToSummary, loading, manual, warming, urlRejected bool

	harness, modelIdx, role, summary, answer, fetchSeq, width, height int

	url, key, agent, model, tree, roles   string // the confirmed choices
	urlDraft, keyDraft, treeDraft, filter string
	focus, models, filtered               string
	message, loadErr, roleErr, pickerRole string

	editing textField

	cmd string // "", "quit", "clear screen" or "other"
}

// testChooser is a chooser on the Ready screen with codex selected.
type testChooser struct {
	chooserModel
}

func newTestChooser() *testChooser { return newTestChooserWith(func(*ChooserConfig) {}) }

func newTestChooserWith(change func(*ChooserConfig)) *testChooser {
	cfg := ChooserConfig{
		BaseURL: "https://gw.example", VirtualKey: "vk", Harness: "codex", Model: "gpt", Worktree: "wt",
		Harnesses: []HarnessOption{
			{ID: "claude", Label: "Claude Code", Installed: true, SupportsModelOverride: true, SupportsWorktree: true},
			{ID: "codex", Label: "Codex CLI", Installed: true, SupportsModelOverride: true},
			{ID: "gemini", Label: "Gemini CLI"},
		},
		FetchModels: func(context.Context, string, string) ([]string, error) { return []string{"p/a"}, nil },
	}
	change(&cfg)
	return &testChooser{newChooserModel(cfg)}
}

func (c *testChooser) state(cmd tea.Cmd) chooserState {
	m := c.chooserModel
	focused := []string{}
	for name, focus := range map[string]bool{
		"base": m.baseInput.Focused(), "vk": m.vkInput.Focused(),
		"worktree": m.worktreeInput.Focused(), "filter": m.filterInput.Focused(),
	} {
		if focus {
			focused = append(focused, name)
		}
	}
	slices.Sort(focused)
	s := chooserState{
		phase: m.phase, exit: m.exit, prompt: m.prompt,
		returnToSummary: m.returnToSummary, loading: m.loading, manual: m.modelManualSelected, warming: m.warming,
		urlRejected: m.urlRejected,
		harness:     m.harnessIdx, modelIdx: m.modelIdx, role: m.roleIdx, summary: m.summaryIdx,
		answer: m.promptIdx, fetchSeq: m.fetchSeq, width: m.width, height: m.height,
		url: m.chosen.baseURL, key: m.chosen.virtualKey, agent: m.chosen.harness, model: m.chosen.model,
		tree: m.chosen.worktree, roles: fmt.Sprint(m.chosen.claudeModels),
		urlDraft: m.baseInput.Value(), keyDraft: m.vkInput.Value(), treeDraft: m.worktreeInput.Value(), filter: m.filterInput.Value(),
		focus: strings.Join(focused, " "), models: strings.Join(m.models, " "),
		message: m.message, loadErr: m.loadErr, roleErr: m.roleErr, pickerRole: m.pickerRole,
		editing: m.editing,
	}
	if m.filtered != nil {
		s.filtered = fmt.Sprint(m.filtered)
	}
	switch {
	case cmd == nil:
	case reflect.ValueOf(cmd).Pointer() == reflect.ValueOf(tea.Quit).Pointer():
		s.cmd = "quit"
	case reflect.ValueOf(cmd).Pointer() == reflect.ValueOf(tea.ClearScreen).Pointer():
		s.cmd = "clear screen"
	default:
		s.cmd = "other"
	}
	return s
}

func keyMsg(key string) tea.KeyMsg {
	special := map[string]tea.KeyType{
		"enter": tea.KeyEnter, "esc": tea.KeyEsc, "up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft,
		"right": tea.KeyRight, "tab": tea.KeyTab, "delete": tea.KeyDelete, "backspace": tea.KeyBackspace,
		"ctrl+c": tea.KeyCtrlC, "f1": tea.KeyF1, "f2": tea.KeyF2,
	}
	if kind, ok := special[key]; ok {
		return tea.KeyMsg{Type: kind}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
}

// Starting points, applied to the Ready screen.
type chooserSetup = func(*testChooser)

func inPhase(phase chooserPhase) chooserSetup {
	return func(c *testChooser) { c.chooserModel = c.open(phase) }
}
func inBaseURL(c *testChooser)    { inPhase(phaseBaseURL)(c) }
func inVirtualKey(c *testChooser) { inPhase(phaseVirtualKey)(c) }
func inHarness(c *testChooser)    { inPhase(phaseHarness)(c) }
func inModel(c *testChooser) {
	c.phase, c.models = phaseModel, []string{"p/a", "p/b", "p/c"}
	c.filterInput.Focus()
}
func inRoles(c *testChooser)     { c.phase, c.chosen.harness = phaseClaudeModels, "claude" }
func inWorktree(c *testChooser)  { fromSummary(c); inPhase(phaseWorktree)(c) }
func fromSummary(c *testChooser) { c.returnToSummary = true }
func onClaude(c *testChooser)    { c.chosen.harness, c.saved.harness = "claude", "claude" }
func withUpdate(c *testChooser)  { c.cfg.UpdateVersion = "v2.0.0" }
func withSSO(c *testChooser)     { c.cfg.EnterpriseSSOAvailable = true }
func signedInSSO(c *testChooser) { c.cfg.AgentSignedIn = true }
func edited(c *testChooser)      { c.chosen.model = "edited" }
func asking(kind promptKind, index int) chooserSetup {
	return func(c *testChooser) { c.prompt, c.promptIdx = kind, index }
}

func editing(field textField) chooserSetup {
	return func(c *testChooser) { c.chooserModel = c.editInPlace(field) }
}

type updateCase struct {
	name  string
	setup []chooserSetup
	keys  []string // each case is run once per key
	want  func(*chooserState)
}

func unchanged(*chooserState) {}

func leaves(exit Exit) func(*chooserState) {
	return func(s *chooserState) { s.cmd, s.exit = "quit", exit }
}

// runUpdateCases sends one key and compares the whole state with the state
// before it, edited by want.
func runUpdateCases(t *testing.T, cases []updateCase) {
	t.Helper()
	for _, test := range cases {
		for _, key := range test.keys {
			t.Run(test.name+"/"+key, func(t *testing.T) {
				c := newTestChooser()
				for _, apply := range test.setup {
					apply(c)
				}
				want := c.state(nil)
				test.want(&want)
				next, cmd := c.Update(keyMsg(key))
				c.chooserModel = next.(chooserModel)
				if got := c.state(cmd); got != want {
					t.Errorf("got  %+v\nwant %+v", got, want)
				}
			})
		}
	}
}

func setups(s ...chooserSetup) []chooserSetup { return s }
func keys(k ...string) []string               { return k }

func TestChooserUpdateEverywhere(t *testing.T) {
	warming := func(c *testChooser) { c.warming = true }
	asksToQuit := func(s *chooserState) { s.prompt = promptQuit }
	runUpdateCases(t, []updateCase{
		{"warming ignores keys", setups(warming), keys("ctrl+c", "enter", "esc"), unchanged},
		{"interrupt", nil, keys("ctrl+c"), leaves(ExitDiscard)},
		{"interrupt never asks", setups(edited), keys("ctrl+c"), leaves(ExitDiscard)},
		{"interrupt while typing", setups(inBaseURL), keys("ctrl+c"), leaves(ExitDiscard)},
		{"interrupt while asked", setups(asking(promptQuit, 0)), keys("ctrl+c"), leaves(ExitDiscard)},
		{"update", setups(withUpdate), keys("y", "Y"), leaves(ExitUpdate)},
		{"update from harness list", setups(withUpdate, inHarness), keys("y"), leaves(ExitUpdate)},
		{"update from role list", setups(withUpdate, inRoles), keys("y"), leaves(ExitUpdate)},
		{"no update to install", nil, keys("y", "Y"), unchanged},
		{"y types in the URL", setups(withUpdate, inBaseURL), keys("y"), func(s *chooserState) { s.urlDraft, s.cmd = s.urlDraft+"y", "other" }},
		{"q types in the key", setups(withUpdate, inVirtualKey), keys("q"), func(s *chooserState) { s.keyDraft, s.cmd = "vkq", "other" }},
		{"q types in the URL", setups(inBaseURL), keys("q"), func(s *chooserState) { s.urlDraft, s.cmd = s.urlDraft+"q", "other" }},
		{"q types in the worktree", setups(inWorktree), keys("q"), func(s *chooserState) { s.treeDraft, s.cmd = "wtq", "other" }},
		{"q searches models", setups(inModel), keys("q"), func(s *chooserState) { s.filter, s.filtered, s.cmd = "q", "[]", "other" }},
		{"y types in the worktree", setups(withUpdate, inWorktree), keys("y"), func(s *chooserState) { s.treeDraft, s.cmd = "wty", "other" }},
		{"y searches models", setups(withUpdate, inModel), keys("y"), func(s *chooserState) { s.filter, s.filtered, s.cmd = "y", "[]", "other" }},
		{"quit without edits", nil, keys("q", "esc"), leaves(ExitDiscard)},
		{"quit with edits", setups(edited), keys("q", "esc"), asksToQuit},
		{"a worktree is not saved", setups(func(c *testChooser) { c.chosen.worktree = "other" }), keys("q"), leaves(ExitDiscard)},
		{"q quits the harness list", setups(inHarness), keys("q"), leaves(ExitDiscard)},
		{"q asks in the harness list", setups(edited, inHarness), keys("q"), asksToQuit},
		{"q quits the role list", setups(onClaude, inRoles), keys("q"), leaves(ExitDiscard)},
	})
}

func TestChooserUpdatePrompts(t *testing.T) {
	moved := func(index int) func(*chooserState) {
		return func(s *chooserState) { s.answer = index }
	}
	closed := func(s *chooserState) { s.prompt, s.answer = promptNone, 0 }
	left := func(exit Exit) func(*chooserState) {
		return func(s *chooserState) { closed(s); leaves(exit)(s) }
	}
	runUpdateCases(t, []updateCase{
		{"sign out: move to yes", setups(asking(promptSignOut, 1)), keys("left", "h", "right", "l", "tab"), moved(0)},
		{"sign out: move to no", setups(asking(promptSignOut, 0)), keys("left", "h", "right", "l", "tab"), moved(1)},
		{"sign out: yes key", setups(asking(promptSignOut, 1), withUpdate), keys("y", "Y"), left(ExitLogout)},
		{"sign out: enter on yes", setups(asking(promptSignOut, 0)), keys("enter"), left(ExitLogout)},
		{"sign out: enter on no", setups(asking(promptSignOut, 1)), keys("enter"), closed},
		{"sign out: cancel", setups(asking(promptSignOut, 0)), keys("n", "N", "q", "esc"), closed},
		{"sign out: cancel to the key entry", setups(inVirtualKey, asking(promptSignOut, 1)), keys("esc"), closed},
		{"sign out: other keys wait", setups(asking(promptSignOut, 1)), keys("x", "up", "u"), unchanged},
		{"quit: right", setups(asking(promptQuit, 0)), keys("right", "l", "tab"), moved(1)},
		{"quit: left wraps", setups(asking(promptQuit, 0)), keys("left", "h"), moved(2)},
		{"quit: save", setups(asking(promptQuit, 2)), keys("s", "S"), left(ExitSave)},
		{"quit: enter on save", setups(asking(promptQuit, 0)), keys("enter"), left(ExitSave)},
		{"quit: discard", setups(asking(promptQuit, 0)), keys("d", "D"), left(ExitDiscard)},
		{"quit: enter on discard", setups(asking(promptQuit, 1)), keys("enter"), left(ExitDiscard)},
		{"quit: cancel", setups(asking(promptQuit, 0)), keys("c", "C", "q", "esc"), closed},
		{"quit: enter on cancel", setups(asking(promptQuit, 2)), keys("enter"), closed},
	})
}

func TestChooserUpdateTextPhases(t *testing.T) {
	blank := func(c *testChooser) { c.baseInput.SetValue("  ") }
	noURL := func(c *testChooser) { c.chosen.baseURL = "" }
	drafted := func(c *testChooser) {
		c.baseInput.SetValue(" https://new ")
		c.vkInput.SetValue(" new ")
		c.worktreeInput.SetValue(" new ")
	}
	toSummary := func(s *chooserState) { s.phase, s.returnToSummary, s.focus = phaseSummary, false, "" }
	runUpdateCases(t, []updateCase{
		{"URL required", setups(inBaseURL, blank), keys("enter"), func(s *chooserState) { s.urlRejected = true }},
		{"URL accepted", setups(inBaseURL, drafted), keys("enter"), func(s *chooserState) {
			s.url, s.phase, s.focus, s.keyDraft = "https://new", phaseVirtualKey, "vk", "vk"
		}},
		{"escape stays on first screen", setups(inBaseURL), keys("esc"), unchanged},
		{"URL typed", setups(inBaseURL), keys("x"), func(s *chooserState) { s.urlDraft, s.cmd = s.urlDraft+"x", "other" }},
		{"key accepted", setups(inVirtualKey, drafted), keys("enter"), func(s *chooserState) {
			s.key, s.phase, s.focus, s.harness = "new", phaseHarness, "", 1
		}},
		{"key back to URL", setups(inVirtualKey, drafted), keys("esc"), func(s *chooserState) {
			s.phase, s.focus, s.urlDraft = phaseBaseURL, "base", "https://gw.example"
		}},
		{"key erased", setups(inVirtualKey), keys("backspace"), func(s *chooserState) { s.keyDraft, s.cmd = "v", "other" }},
		{"f2 signs in", setups(inVirtualKey, withSSO), keys("f2"), leaves(ExitLogin)},
		{"f2 asks to sign out", setups(inVirtualKey, signedInSSO), keys("f2"), func(s *chooserState) {
			s.prompt, s.answer = promptSignOut, 1
		}},
		{"f1 without a URL", setups(inVirtualKey, noURL), keys("f1"), unchanged},
		{"f1 opens the dashboard", setups(inVirtualKey), keys("f1"), func(s *chooserState) { s.cmd = "other" }},
		{"worktree accepted", setups(inWorktree, drafted), keys("enter"), func(s *chooserState) { toSummary(s); s.tree = "new" }},
		{"worktree cancelled", setups(inWorktree, drafted), keys("esc"), toSummary},
		{"worktree typed", setups(inWorktree), keys("x"), func(s *chooserState) { s.treeDraft, s.cmd = "wtx", "other" }},
	})
}

func TestChooserUpdateHarnessList(t *testing.T) {
	at := func(index int) chooserSetup { return func(c *testChooser) { c.harnessIdx = index } }
	moved := func(index int) func(*chooserState) { return func(s *chooserState) { s.harness = index } }
	stale := func(c *testChooser) {
		c.loadErr, c.models, c.filtered = "old", []string{"old"}, []int{0}
		c.filterInput.SetValue("old")
	}
	installs := func(s *chooserState) { leaves(ExitInstall)(s); s.agent = "gemini" }
	back := func(s *chooserState) { s.phase, s.returnToSummary = phaseSummary, false }
	runUpdateCases(t, []updateCase{
		{"up", setups(inHarness), keys("up", "k"), moved(0)},
		{"up at the top", setups(inHarness, at(0)), keys("up", "k"), unchanged},
		{"down", setups(inHarness), keys("down", "j"), moved(2)},
		{"down at the bottom", setups(inHarness, at(2)), keys("down", "j"), unchanged},
		{"install", setups(inHarness, at(2)), keys("enter"), installs},
		{"install from summary", setups(inHarness, fromSummary, at(2)), keys("enter"), installs},
		{"changed from summary", setups(inHarness, fromSummary, at(0)), keys("enter"), func(s *chooserState) { back(s); s.agent = "claude" }},
		{"cancelled from summary", setups(inHarness, fromSummary, at(0)), keys("esc"), back},
		{"pick fetches models", setups(inHarness, stale), keys("enter"), func(s *chooserState) {
			s.phase, s.loading, s.loadErr, s.models, s.filtered, s.filter = phaseModel, true, "", "", "", ""
			s.fetchSeq, s.cmd = 1, "other"
		}},
		{"back to the key", setups(inHarness, at(0)), keys("esc"), func(s *chooserState) {
			s.phase, s.focus, s.keyDraft = phaseVirtualKey, "vk", "vk"
		}},
		{"unbound", setups(inHarness), keys("x", "h", "u"), unchanged},
	})
}

func TestChooserUpdateModelPicker(t *testing.T) {
	loading := func(c *testChooser) { c.loading = true }
	at := func(index int) chooserSetup { return func(c *testChooser) { c.modelIdx = index } }
	typed := func(text string, filtered ...int) chooserSetup {
		return func(c *testChooser) {
			c.filterInput.SetValue(text)
			c.filtered = filtered
		}
	}
	manual := func(c *testChooser) { c.modelManualSelected = true }
	empty := func(c *testChooser) { c.models = nil }
	role := func(c *testChooser) { c.pickerRole = "opus" }
	moved := func(index int, byHand bool) func(*chooserState) {
		return func(s *chooserState) { s.modelIdx, s.manual = index, byHand }
	}
	closed := func(phase chooserPhase) func(*chooserState) {
		return func(s *chooserState) {
			s.phase, s.models, s.modelIdx, s.manual, s.loading = phase, "", 0, false, false
			s.filtered, s.filter, s.focus, s.returnToSummary, s.pickerRole = "", "", "", false, ""
		}
	}
	picked := func(model string) func(*chooserState) {
		return func(s *chooserState) { closed(phaseSummary)(s); s.model = model }
	}
	toHarnesses := func(s *chooserState) { closed(phaseHarness)(s); s.harness = 1 }
	cleared := func(s *chooserState) {
		s.filter, s.filtered, s.modelIdx, s.manual, s.message, s.loadErr = "", "", 0, false, "", ""
	}
	noMatch := []int{}
	runUpdateCases(t, []updateCase{
		{"keys wait while loading", setups(inModel, loading), keys("enter", "up", "x"), unchanged},
		{"leave while loading", setups(inModel, loading), keys("esc"), toHarnesses},
		{"close while loading", setups(inModel, loading, fromSummary), keys("esc"), closed(phaseSummary)},
		{"clear a search", setups(inModel, typed("p/b", 1), at(0)), keys("esc"), cleared},
		{"clear a selection by hand", setups(inModel, manual, at(2)), keys("esc"), cleared},
		{"clear a message", setups(inModel, func(c *testChooser) { c.message, c.loadErr = "m", "e" }), keys("esc"), cleared},
		{"back to harnesses", setups(inModel, at(1)), keys("esc"), toHarnesses},
		{"back to summary", setups(inModel, fromSummary, at(1)), keys("esc"), closed(phaseSummary)},
		{"back to roles", setups(inModel, role, at(1)), keys("esc"), closed(phaseClaudeModels)},
		{"up", setups(inModel, at(2)), keys("up"), moved(1, false)},
		{"up wraps", setups(inModel), keys("up"), moved(2, false)},
		{"up to the typed name", setups(inModel, typed("p")), keys("up"), moved(0, true)},
		{"up to the typed name of nothing", setups(inModel, typed("z", noMatch...)), keys("up", "down"), moved(0, true)},
		{"up from the typed name", setups(inModel, manual), keys("up"), moved(2, false)},
		{"up from the only typed name", setups(inModel, manual, empty, at(1)), keys("up"), moved(1, false)},
		{"up in an empty list", setups(inModel, empty), keys("up"), unchanged},
		{"down", setups(inModel), keys("down"), moved(1, false)},
		{"down wraps", setups(inModel, at(2)), keys("down"), moved(0, false)},
		{"down to the typed name", setups(inModel, at(2), typed("p")), keys("down"), moved(2, true)},
		{"down from the typed name", setups(inModel, manual, at(2)), keys("down"), moved(0, false)},
		{"choose", setups(inModel, at(1)), keys("enter"), picked("p/b")},
		{"choose among matches", setups(inModel, typed("c", 2)), keys("enter"), picked("p/c")},
		{"choose the typed name", setups(inModel, typed(" mine "), manual), keys("enter"), picked("mine")},
		{"typed name without matches", setups(inModel, typed("mine", noMatch...)), keys("enter"), picked("mine")},
		{"nothing to choose", setups(inModel, empty), keys("enter"), func(s *chooserState) { s.message = "select a model" }},
		{"choose a role model", setups(inModel, role, at(1)), keys("enter"), func(s *chooserState) {
			closed(phaseClaudeModels)(s)
			s.roles = "map[opus:p/b]"
		}},
		{"search", setups(inModel, at(2), manual, func(c *testChooser) { c.message = "m" }), keys("b"), func(s *chooserState) {
			s.filter, s.filtered, s.modelIdx, s.manual, s.message, s.cmd = "b", "[1]", 0, false, "", "other"
		}},
	})
}

func TestChooserUpdateRoleList(t *testing.T) {
	at := func(index int) chooserSetup { return func(c *testChooser) { c.roleIdx = index } }
	moved := func(index int) func(*chooserState) { return func(s *chooserState) { s.role = index } }
	failed := func(c *testChooser) { c.roleErr = "old" }
	set := func(c *testChooser) { c.chosen = c.chosen.withClaudeModel("sonnet", "p/s") }
	last := len(harness.ClaudeRoles()) - 1
	runUpdateCases(t, []updateCase{
		{"up", setups(inRoles, at(2)), keys("up", "k"), moved(1)},
		{"up wraps", setups(inRoles), keys("up", "k"), moved(last)},
		{"down", setups(inRoles), keys("down", "j"), moved(1)},
		{"down wraps", setups(inRoles, at(last)), keys("down", "j"), moved(0)},
		{"open picker", setups(inRoles, at(1), failed), keys("enter"), func(s *chooserState) {
			s.phase, s.roleErr, s.pickerRole = phaseModel, "", "sonnet"
			s.loading, s.fetchSeq, s.cmd = true, 1, "other"
		}},
		{"clear a role", setups(inRoles, at(1), set), keys("x", "backspace", "delete"), func(s *chooserState) { s.roles = "map[]" }},
		{"back", setups(inRoles, failed), keys("esc"), func(s *chooserState) { s.phase, s.roleErr = phaseSummary, "" }},
		{"unbound", setups(inRoles), keys("z", "h", "m"), unchanged},
	})
}

func TestChooserUpdateSummaryEditing(t *testing.T) {
	stop := func(s *chooserState) { s.editing, s.focus = fieldNone, "" }
	blank := func(c *testChooser) { c.baseInput.SetValue(""); c.vkInput.SetValue("") }
	drafted := func(c *testChooser) { c.baseInput.SetValue(" https://new "); c.vkInput.SetValue(" new ") }
	url, key := editing(fieldBaseURL), editing(fieldVirtualKey)
	runUpdateCases(t, []updateCase{
		{"keep URL", setups(url, drafted), keys("enter"), func(s *chooserState) { stop(s); s.url = "https://new" }},
		{"keep key", setups(key, drafted), keys("enter"), func(s *chooserState) { stop(s); s.key = "new" }},
		{"keep an empty key", setups(key, blank), keys("enter"), func(s *chooserState) { stop(s); s.key = "" }},
		{"URL required", setups(url, blank), keys("enter"), func(s *chooserState) { s.urlRejected = true }},
		{"drop URL", setups(url, drafted), keys("esc"), stop},
		{"drop key", setups(key, drafted), keys("esc"), stop},
		{"type URL", setups(url), keys("x"), func(s *chooserState) { s.urlDraft, s.cmd = s.urlDraft+"x", "other" }},
		{"type key", setups(key), keys("u"), func(s *chooserState) { s.keyDraft, s.cmd = "vku", "other" }},
		{"q types in the key", setups(key), keys("q"), func(s *chooserState) { s.keyDraft, s.cmd = "vkq", "other" }},
		{"y types in the key", setups(key, withUpdate), keys("y"), func(s *chooserState) { s.keyDraft, s.cmd = "vky", "other" }},
		{"q types in the URL", setups(url), keys("q"), func(s *chooserState) { s.urlDraft, s.cmd = s.urlDraft+"q", "other" }},
		{"interrupt while editing", setups(url), keys("ctrl+c"), leaves(ExitDiscard)},
	})
}

func TestChooserUpdateSummaryShortcuts(t *testing.T) {
	at := func(index int) chooserSetup { return func(c *testChooser) { c.summaryIdx = index } }
	moved := func(index int) func(*chooserState) { return func(s *chooserState) { s.summary = index } }
	// Rows for codex: URL, harness, model, key, start, dashboard, docs, issues, repo, quit.
	runUpdateCases(t, []updateCase{
		{"up", setups(at(3)), keys("up", "k"), moved(2)},
		{"up wraps", nil, keys("up", "k"), moved(9)},
		{"down", nil, keys("down", "j"), moved(1)},
		{"down wraps", setups(at(9)), keys("down", "j"), moved(0)},
		{"enter runs the row", setups(at(1)), keys("enter"), func(s *chooserState) {
			s.phase, s.returnToSummary, s.harness = phaseHarness, true, 1
		}},
		{"edit URL", setups(at(3)), keys("u"), func(s *chooserState) {
			s.summary, s.editing, s.urlDraft, s.focus = 0, fieldBaseURL, "https://gw.example", "base"
		}},
		{"edit key", nil, keys("v"), func(s *chooserState) {
			s.summary, s.editing, s.keyDraft, s.focus = 3, fieldVirtualKey, "vk", "vk"
		}},
		{"sign in", setups(withSSO), keys("a"), leaves(ExitLogin)},
		{"no SSO", nil, keys("a"), unchanged},
		{"role models", setups(onClaude), keys("c"), func(s *chooserState) { s.phase, s.summary = phaseClaudeModels, 3 }},
		{"no role models", nil, keys("c"), unchanged},
		{"open a page", nil, keys("d", "r", "i", "s"), func(s *chooserState) { s.cmd = "other" }},
		{"unbound", nil, keys("z", "tab", "left"), unchanged},
	})
}

func TestChooserUpdateMessages(t *testing.T) {
	loading := func(c *testChooser) {
		inModel(c)
		c.loading, c.fetchSeq, c.modelIdx, c.modelManualSelected, c.filtered = true, 2, 1, true, []int{1}
		c.filterInput.Blur()
		c.filterInput.SetValue("old")
	}
	arrived := func(models, loadErr string) func(*chooserState) {
		return func(s *chooserState) {
			s.loading, s.models, s.loadErr = false, models, loadErr
			s.modelIdx, s.manual, s.filtered, s.filter, s.focus = 0, false, "", "", "filter"
		}
	}
	const none = "no models found — type a model name manually"
	for _, test := range []struct {
		name  string
		setup []chooserSetup
		msg   tea.Msg
		want  func(*chooserState)
	}{
		{"models", setups(loading), modelsMsg{seq: 2, models: []string{"x", "y"}}, arrived("x y", "")},
		{"fetch error", setups(loading), modelsMsg{seq: 2, models: []string{"x"}, err: errors.New("down")}, arrived("", "down")},
		{"no models", setups(loading), modelsMsg{seq: 2}, arrived("", none)},
		{"late answer", setups(loading), modelsMsg{seq: 1, models: []string{"x"}}, unchanged},
		{"page opened", nil, openedMsg{"opened docs"}, func(s *chooserState) { s.message = "opened docs" }},
		{"picker closed", setups(loading, inHarness), modelsMsg{seq: 2, models: []string{"x"}}, unchanged},
		{"warm up done", setups(func(c *testChooser) { c.warming = true }), warmupDoneMsg{}, func(s *chooserState) { s.warming = false }},
		{"resize", nil, tea.WindowSizeMsg{Width: 90, Height: 30}, func(s *chooserState) {
			s.width, s.height, s.cmd = 90, 30, "clear screen"
		}},
		{"resize keeps a minimum height", nil, tea.WindowSizeMsg{Width: 5, Height: 3}, func(s *chooserState) {
			s.width, s.height, s.cmd = 5, 10, "clear screen"
		}},
		{"other message", nil, tea.MouseMsg{}, unchanged},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := newTestChooser()
			for _, apply := range test.setup {
				apply(c)
			}
			want := c.state(nil)
			test.want(&want)
			next, cmd := c.Update(test.msg)
			c.chooserModel = next.(chooserModel)
			if got := c.state(cmd); got != want {
				t.Errorf("got  %+v\nwant %+v", got, want)
			}
		})
	}
}

// The picker fetches with the URL and key as they are now, not as configured.
func TestChooserPickerFetchUsesCurrentCredentials(t *testing.T) {
	var asked []string
	c := newTestChooserWith(func(cfg *ChooserConfig) {
		cfg.FetchModels = func(_ context.Context, baseURL, virtualKey string) ([]string, error) {
			asked = append(asked, baseURL, virtualKey)
			return []string{"p/a"}, nil
		}
	})
	c.chosen.baseURL, c.chosen.virtualKey = "https://edited.example", "edited"
	_, cmd := c.Update(keyMsg("m"))
	msg, ok := cmd().(modelsMsg)
	if !ok || msg.seq != 1 || !slices.Equal(msg.models, []string{"p/a"}) || msg.err != nil {
		t.Errorf("message = %+v", msg)
	}
	if !slices.Equal(asked, []string{"https://edited.example", "edited"}) {
		t.Errorf("asked = %q", asked)
	}
}

func TestChooserPerformSummaryAction(t *testing.T) {
	noURL := func(c *testChooser) { c.chosen.baseURL = "" }
	plain := func(c *testChooser) { c.cfg.Harnesses[1].SupportsModelOverride = false }
	opusplan := func(c *testChooser) { c.chosen.model = "opusplan" }
	opens := func(s *chooserState) { s.cmd = "other" }
	for _, test := range []struct {
		name   string
		setup  []chooserSetup
		action summaryAction
		want   func(*chooserState)
	}{
		{"start", nil, summaryActionLaunch, leaves(ExitLaunch)},
		{"start with edits", setups(edited), summaryActionLaunch, leaves(ExitLaunch)},
		{"start claude", setups(onClaude), summaryActionLaunch, leaves(ExitLaunch)},
		{"opusplan needs roles", setups(onClaude, opusplan), summaryActionLaunch, func(s *chooserState) {
			s.phase = phaseClaudeModels
			s.roleErr = `model "opusplan" requires real opus and sonnet models; run 'bifrost context set-model opus <model>'`
		}},
		{"opusplan elsewhere", setups(opusplan), summaryActionLaunch, leaves(ExitLaunch)},
		{"sign out", setups(signedInSSO), summaryActionEnterpriseSSO, func(s *chooserState) {
			s.prompt, s.answer = promptSignOut, 1
		}},
		{"no SSO", nil, summaryActionEnterpriseSSO, unchanged},
		{"worktree", setups(onClaude), summaryActionWorktree, func(s *chooserState) {
			s.phase, s.returnToSummary, s.focus, s.treeDraft = phaseWorktree, true, "worktree", "wt"
		}},
		{"no worktree support", nil, summaryActionWorktree, unchanged},
		{"model", nil, summaryActionModel, func(s *chooserState) {
			s.phase, s.returnToSummary, s.loading, s.fetchSeq, s.cmd = phaseModel, true, true, 1, "other"
		}},
		{"own model selection", setups(plain), summaryActionModel, func(s *chooserState) {
			s.message = "Codex CLI manages its own model selection"
		}},
		{"dashboard", nil, summaryActionDashboard, opens},
		{"no dashboard without URL", setups(noURL), summaryActionDashboard, unchanged},
		{"docs", nil, summaryActionDocs, opens},
		{"quit", nil, summaryActionQuit, leaves(ExitDiscard)},
		{"quit with edits", setups(edited), summaryActionQuit, func(s *chooserState) { s.prompt = promptQuit }},
		{"unknown", nil, summaryAction(99), unchanged},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := newTestChooser()
			for _, apply := range test.setup {
				apply(c)
			}
			want := c.state(nil)
			test.want(&want)
			var cmd tea.Cmd
			c.chooserModel, cmd = c.performSummaryAction(test.action)
			if got := c.state(cmd); got != want {
				t.Errorf("got  %+v\nwant %+v", got, want)
			}
		})
	}
}

// A message or load error is on the screen once.
func TestChooserShowsNoticesOnce(t *testing.T) {
	const text = "exit status 3"
	for name, set := range map[string]chooserSetup{
		"message":    func(c *testChooser) { c.message = text },
		"load error": func(c *testChooser) { inModel(c); c.applyFetchError(text) },
	} {
		t.Run(name, func(t *testing.T) {
			c := newTestChooser()
			set(c)
			if got := strings.Count(c.View(), text); got != 1 {
				t.Errorf("shown %d times", got)
			}
		})
	}
}

// What one screen said is not carried to the next, so esc closes the picker.
func TestChooserNoticeEndsWithItsScreen(t *testing.T) {
	c := newTestChooser()
	c.message = "Signed in with Enterprise SSO"
	c.chooserModel = press(c.chooserModel, "m")
	c.chooserModel = press(c.chooserModel, "esc")
	if c.phase != phaseSummary || c.message != "" {
		t.Errorf("phase = %v, message = %q", c.phase, c.message)
	}

	inHarness(c)
	c.chooserModel = press(c.chooserModel, "enter")
	c.applyFetchError("down")
	c.chooserModel = press(c.chooserModel, "esc")
	if c.phase != phaseHarness || c.loadErr != "" {
		t.Errorf("phase = %v, load error = %q", c.phase, c.loadErr)
	}

	inBaseURL(c)
	const url = "https://gw.example"
	c.baseInput.SetValue("")
	c.chooserModel = press(c.chooserModel, "enter")
	c.baseInput.SetValue(url)
	c.chooserModel = press(c.chooserModel, "enter")
	if c.message != "" {
		t.Errorf("message after a valid URL = %q", c.message)
	}

	c.phase = phaseSummary
	editing(fieldBaseURL)(c)
	c.baseInput.SetValue("")
	c.chooserModel = press(c.chooserModel, "enter")
	c.baseInput.SetValue(url)
	c.chooserModel = press(c.chooserModel, "enter")
	if c.message != "" {
		t.Errorf("message after a valid edit = %q", c.message)
	}

	c.phase = phaseSummary
	editing(fieldBaseURL)(c)
	c.baseInput.SetValue("")
	c.chooserModel = press(c.chooserModel, "enter")
	c.chooserModel = press(c.chooserModel, "esc")
	if c.message != "" {
		t.Errorf("message after a cancelled edit = %q", c.message)
	}
}

// applyFetchError answers the latest model fetch with an error.
func (c *testChooser) applyFetchError(text string) {
	next, _ := c.Update(modelsMsg{seq: c.fetchSeq, err: errors.New(text)})
	c.chooserModel = next.(chooserModel)
}

func TestChooserWrapsLongNotices(t *testing.T) {
	long := strings.Repeat("dial error ", 20) + "refused"
	for name, set := range map[string]func(*testChooser){
		"message":    func(c *testChooser) { c.message = long },
		"load error": func(c *testChooser) { c.loadErr = long },
	} {
		c := newTestChooser()
		c.width = 60
		set(c)
		var body strings.Builder
		c.writeViewNotices(&body, newChooserStyles(), c.width)
		if got := body.String(); lipgloss.Width(got) > c.width || !strings.Contains(got, "refused") {
			t.Errorf("%s: width %d, %q", name, lipgloss.Width(got), got)
		}
	}
}

// A long notice does not move the content under it.
func TestChooserLongNoticeKeepsAlignment(t *testing.T) {
	column := func(view, text string) int {
		for _, line := range strings.Split(view, "\n") {
			if before, _, found := strings.Cut(line, text); found {
				return lipgloss.Width(before)
			}
		}
		return -1
	}
	for name, long := range map[string]string{
		"words":    strings.Repeat("dial error ", 20) + "refused",
		"unbroken": "https://gw.example/" + strings.Repeat("a", 200),
	} {
		for _, screen := range []struct {
			name, row string
			set       chooserSetup
		}{
			{"ready", "Codex CLI", func(*testChooser) {}},
			{"agents", "Gemini CLI", inHarness},
		} {
			t.Run(screen.name+"/"+name, func(t *testing.T) {
				c := newTestChooser()
				c.width, c.plainLayout = 80, false
				screen.set(c)
				want := column(c.View(), screen.row)
				c.message = long
				if got := column(c.View(), screen.row); want <= 0 || got != want {
					t.Errorf("column of %q = %d, want %d\n%s", screen.row, got, want, c.View())
				}
			})
		}
	}
}

// Editing a value on the Ready screen keeps a message about something else.
func TestChooserEditKeepsOtherMessage(t *testing.T) {
	const text = "exit status 3"
	for _, field := range []textField{fieldVirtualKey, fieldBaseURL} {
		for _, leave := range []string{"esc", "enter"} {
			c := newTestChooser()
			c.message = text
			editing(field)(c)
			c.chooserModel = press(c.chooserModel, leave)
			if c.message != text {
				t.Errorf("field %v, %s: message = %q", field, leave, c.message)
			}
		}
	}
}

// The missing URL complaint ends with typing and keeps the other message.
func TestChooserTypingDropsURLRequired(t *testing.T) {
	const required, other = "base URL is required", "exit status 3"
	for name, set := range map[string]chooserSetup{
		"step":         inBaseURL,
		"ready screen": editing(fieldBaseURL),
	} {
		t.Run(name, func(t *testing.T) {
			c := newTestChooser()
			set(c)
			c.message = other
			c.baseInput.SetValue("")
			for _, step := range []struct {
				key      string
				required bool
			}{{"enter", true}, {" ", true}, {"h", false}} {
				c.chooserModel = press(c.chooserModel, step.key)
				view := c.View()
				if strings.Contains(view, required) != step.required || !strings.Contains(view, other) {
					t.Errorf("after %q: %s", step.key, view)
				}
			}
		})
	}
}

// A popup holds the notice, and the sign-out confirmation hides it.
func TestChooserNoticeAndPopups(t *testing.T) {
	const text = "exit status 3"
	for _, plain := range []bool{false, true} {
		c := newTestChooser()
		c.width, c.plainLayout, c.message = 80, plain, text
		if !strings.Contains(c.View(), text) {
			t.Errorf("plain %v: notice missing", plain)
		}
		inHarness(c)
		fromSummary(c)
		if view := c.View(); strings.Index(view, text) < strings.Index(view, "╭") {
			t.Errorf("plain %v: notice outside the popup\n%s", plain, view)
		}
		c.phase, c.prompt = phaseSummary, promptSignOut
		if view := c.View(); strings.Contains(view, text) {
			t.Errorf("plain %v: notice over the sign-out popup\n%s", plain, view)
		}
	}
}
