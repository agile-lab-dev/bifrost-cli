package tui

import (
	"context"
	"errors"
	"fmt"
	"maps"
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
	phase, logoutReturn chooserPhase

	quit, done, install, update, login, logout            bool
	returnToSummary, confirming, loading, manual, warming bool
	editing                                               bool

	harness, model, role, summary, logoutChoice, fetchSeq, width, height int

	base, vk, worktree, filter, focus                string
	models, filtered, roles                          string
	message, loadErr, roleErr, pickerRole, mainModel string

	urlRejected bool

	action   summaryAction
	original string

	cmd string // "", "quit", "clear screen" or "other"
}

// testChooser is a chooser on the Ready screen with codex selected.
type testChooser struct {
	chooserModel
}

func newTestChooser() *testChooser {
	c := &testChooser{}
	saved := map[string]string{}
	c.chooserModel = newChooserModel(ChooserConfig{
		BaseURL: "https://gw.example", VirtualKey: "vk", Harness: "codex", Model: "gpt", Worktree: "wt",
		Harnesses: []HarnessOption{
			{ID: "claude", Label: "Claude Code", Installed: true, SupportsModelOverride: true, SupportsWorktree: true},
			{ID: "codex", Label: "Codex CLI", Installed: true, SupportsModelOverride: true},
			{ID: "gemini", Label: "Gemini CLI"},
		},
		FetchModels: func(context.Context, string, string) ([]string, error) { return []string{"p/a"}, nil },
		SaveClaudeModel: func(role, model string) (map[string]string, error) {
			saved[role] = model
			if model == "" {
				delete(saved, role)
			}
			return maps.Clone(saved), nil
		},
	})
	return c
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
		phase: m.phase, logoutReturn: m.logoutReturnPhase,
		quit: m.quit, done: m.done, install: m.installHarness, update: m.updateRequested,
		login: m.loginRequested, logout: m.logoutRequested, returnToSummary: m.returnToSummary,
		confirming: m.confirmingLogout, loading: m.loading, manual: m.modelManualSelected, warming: m.warming,
		editing: m.summaryEditing,
		harness: m.harnessIdx, model: m.modelIdx, role: m.roleIdx, summary: m.summaryIdx,
		logoutChoice: m.logoutConfirmIdx, fetchSeq: m.fetchSeq, width: m.width, height: m.height,
		base: m.baseInput.Value(), vk: m.vkInput.Value(), worktree: m.worktreeInput.Value(), filter: m.filterInput.Value(),
		focus:  strings.Join(focused, " "),
		models: strings.Join(m.models, " "), roles: fmt.Sprint(m.cfg.ClaudeModels),
		urlRejected: m.urlRejected,
		message:     m.message, loadErr: m.loadErr, roleErr: m.roleErr, pickerRole: m.pickerRole, mainModel: m.mainModel,
		action: m.summaryEditAction, original: m.summaryEditOriginal,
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

func inBaseURL(c *testChooser) { c.phase = phaseBaseURL; c.baseInput.Focus() }
func inVirtualKey(c *testChooser) {
	c.phase = phaseVirtualKey
	c.vkInput.Focus()
}
func inHarness(c *testChooser) { c.phase = phaseHarness }
func inModel(c *testChooser) {
	c.phase, c.models = phaseModel, []string{"p/a", "p/b", "p/c"}
	c.filterInput.Focus()
}
func inRoles(c *testChooser) { c.phase, c.harnessIdx = phaseClaudeModels, 0 }
func inWorktree(c *testChooser) {
	c.phase, c.returnToSummary = phaseWorktree, true
	c.worktreeInput.Focus()
}
func fromSummary(c *testChooser) { c.returnToSummary = true }
func onClaude(c *testChooser)    { c.harnessIdx = 0 }
func withUpdate(c *testChooser)  { c.cfg.UpdateVersion = "v2.0.0" }
func withSSO(c *testChooser)     { c.cfg.EnterpriseSSOAvailable = true }
func signedInSSO(c *testChooser) { c.cfg.AgentSignedIn = true }
func confirmingOn(index int) chooserSetup {
	return func(c *testChooser) {
		c.confirmingLogout, c.logoutConfirmIdx, c.logoutReturnPhase = true, index, phaseSummary
	}
}

func editing(action summaryAction, original string) chooserSetup {
	return func(c *testChooser) {
		c.summaryEditing, c.summaryEditAction, c.summaryEditOriginal = true, action, original
		if action == summaryActionVirtualKey {
			c.vkInput.Focus()
		} else {
			c.baseInput.Focus()
		}
	}
}

type updateCase struct {
	name  string
	setup []chooserSetup
	keys  []string // each case is run once per key
	want  func(*chooserState)
}

func unchanged(*chooserState) {}

func quits(set func(*chooserState)) func(*chooserState) {
	return func(s *chooserState) { s.cmd = "quit"; set(s) }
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
	t.Setenv("PATH", t.TempDir()) // never open the caller's browser
	warming := func(c *testChooser) { c.warming = true }
	runUpdateCases(t, []updateCase{
		{"warming ignores keys", setups(warming), keys("ctrl+c", "enter", "esc"), unchanged},
		{"interrupt", nil, keys("ctrl+c"), quits(func(s *chooserState) { s.quit = true })},
		{"interrupt while typing", setups(inBaseURL), keys("ctrl+c"), quits(func(s *chooserState) { s.quit = true })},
		{"interrupt while confirming", setups(confirmingOn(1)), keys("ctrl+c"), quits(func(s *chooserState) { s.quit = true })},
		{"update", setups(withUpdate), keys("y", "Y"), quits(func(s *chooserState) { s.update = true })},
		{"update from harness list", setups(withUpdate, inHarness), keys("y"), quits(func(s *chooserState) { s.update = true })},
		{"update from role list", setups(withUpdate, inRoles), keys("y"), quits(func(s *chooserState) { s.update = true })},
		{"no update to install", nil, keys("y", "Y"), unchanged},
		{"y types in the URL", setups(withUpdate, inBaseURL), keys("y"), func(s *chooserState) { s.base, s.cmd = s.base+"y", "other" }},
		{"q types in the key", setups(withUpdate, inVirtualKey), keys("q"), func(s *chooserState) { s.vk, s.cmd = "vkq", "other" }},
		{"q types in the URL", setups(inBaseURL), keys("q"), func(s *chooserState) { s.base, s.cmd = s.base+"q", "other" }},
		{"q types in the worktree", setups(inWorktree), keys("q"), func(s *chooserState) { s.worktree, s.cmd = "wtq", "other" }},
		{"q searches models", setups(inModel), keys("q"), func(s *chooserState) { s.filter, s.filtered, s.cmd = "q", "[]", "other" }},
		{"y types in the worktree", setups(withUpdate, inWorktree), keys("y"), func(s *chooserState) { s.worktree, s.cmd = "wty", "other" }},
		{"y searches models", setups(withUpdate, inModel), keys("y"), func(s *chooserState) { s.filter, s.filtered, s.cmd = "y", "[]", "other" }},
		{"q quits", nil, keys("q"), quits(func(s *chooserState) { s.quit = true })},
		{"q quits the harness list", setups(inHarness), keys("q"), quits(func(s *chooserState) { s.quit = true })},
		{"q quits the role list", setups(inRoles), keys("q"), quits(func(s *chooserState) { s.quit = true })},
	})
}

func TestChooserUpdateSignOutPrompt(t *testing.T) {
	toggled := func(index int) func(*chooserState) {
		return func(s *chooserState) { s.logoutChoice = index }
	}
	signsOut := quits(func(s *chooserState) { s.logout, s.confirming = true, false })
	cancels := func(s *chooserState) { s.confirming = false }
	toVirtualKey := func(c *testChooser) { c.logoutReturnPhase = phaseVirtualKey }
	moves := keys("left", "h", "right", "l", "tab")
	runUpdateCases(t, []updateCase{
		{"move to yes", setups(confirmingOn(1)), moves, toggled(0)},
		{"move to no", setups(confirmingOn(0)), moves, toggled(1)},
		{"yes key", setups(confirmingOn(1)), keys("y", "Y"), signsOut},
		{"enter on yes", setups(confirmingOn(0)), keys("enter"), signsOut},
		{"enter on no", setups(confirmingOn(1)), keys("enter"), cancels},
		{"cancel", setups(confirmingOn(0)), keys("n", "N", "q", "esc"), cancels},
		{"cancel to the key entry", setups(confirmingOn(1), toVirtualKey), keys("esc"), func(s *chooserState) {
			s.confirming, s.phase, s.focus = false, phaseVirtualKey, "vk"
		}},
		{"other keys wait", setups(confirmingOn(1)), keys("x", "up", "u"), unchanged},
	})
}

func TestChooserUpdateTextPhases(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	blank := func(c *testChooser) { c.baseInput.SetValue("  ") }
	toSummary := func(s *chooserState) { s.phase, s.returnToSummary, s.focus = phaseSummary, false, "" }
	runUpdateCases(t, []updateCase{
		{"URL required", setups(inBaseURL, blank), keys("enter"), func(s *chooserState) { s.urlRejected = true }},
		{"URL accepted", setups(inBaseURL), keys("enter"), func(s *chooserState) { s.phase, s.focus = phaseVirtualKey, "vk" }},
		{"URL edited from summary", setups(inBaseURL, fromSummary), keys("enter", "esc"), toSummary},
		{"escape stays on first screen", setups(inBaseURL), keys("esc"), unchanged},
		{"URL typed", setups(inBaseURL), keys("x"), func(s *chooserState) { s.base, s.cmd = s.base+"x", "other" }},
		{"key accepted", setups(inVirtualKey), keys("enter"), func(s *chooserState) { s.phase, s.focus = phaseHarness, "" }},
		{"key back to URL", setups(inVirtualKey), keys("esc"), func(s *chooserState) { s.phase, s.focus = phaseBaseURL, "base" }},
		{"key from summary", setups(inVirtualKey, fromSummary), keys("enter", "esc"), toSummary},
		{"key erased", setups(inVirtualKey), keys("backspace"), func(s *chooserState) { s.vk, s.cmd = "v", "other" }},
		{"f2 signs in", setups(inVirtualKey, withSSO), keys("f2"), quits(func(s *chooserState) { s.login = true })},
		{"f2 asks to sign out", setups(inVirtualKey, signedInSSO), keys("f2"), func(s *chooserState) {
			s.phase, s.logoutReturn, s.confirming, s.logoutChoice, s.focus = phaseSummary, phaseVirtualKey, true, 1, ""
		}},
		{"f2 without SSO", setups(inVirtualKey), keys("f2"), unchanged},
		{"f1 without a URL", setups(inVirtualKey, blank), keys("f1"), unchanged},
		{"worktree accepted", setups(inWorktree), keys("enter", "esc"), toSummary},
		{"worktree typed", setups(inWorktree), keys("x"), func(s *chooserState) { s.worktree, s.cmd = "wtx", "other" }},
	})
}

func TestChooserUpdateHarnessList(t *testing.T) {
	at := func(index int) chooserSetup { return func(c *testChooser) { c.harnessIdx = index } }
	moved := func(index int) func(*chooserState) { return func(s *chooserState) { s.harness = index } }
	stale := func(c *testChooser) {
		c.loadErr, c.models, c.filtered = "old", []string{"old"}, []int{0}
		c.filterInput.SetValue("old")
	}
	runUpdateCases(t, []updateCase{
		{"up", setups(inHarness), keys("up", "k"), moved(0)},
		{"up at the top", setups(inHarness, at(0)), keys("up", "k"), unchanged},
		{"down", setups(inHarness), keys("down", "j"), moved(2)},
		{"down at the bottom", setups(inHarness, at(2)), keys("down", "j"), unchanged},
		{"install", setups(inHarness, at(2)), keys("enter"), quits(func(s *chooserState) { s.install = true })},
		{"install from summary", setups(inHarness, fromSummary, at(2)), keys("enter"), quits(func(s *chooserState) { s.install = true })},
		{"changed from summary", setups(inHarness, fromSummary), keys("enter", "esc"), func(s *chooserState) {
			s.phase, s.returnToSummary = phaseSummary, false
		}},
		{"pick fetches models", setups(inHarness, stale), keys("enter"), func(s *chooserState) {
			s.phase, s.loading, s.loadErr, s.models, s.filtered, s.filter = phaseModel, true, "", "", "", ""
			s.fetchSeq, s.cmd = 1, "other"
		}},
		{"back to the key", setups(inHarness), keys("esc"), func(s *chooserState) { s.phase, s.focus = phaseVirtualKey, "vk" }},
		{"unbound", setups(inHarness), keys("x", "h", "u"), unchanged},
	})
}

func TestChooserUpdateModelPicker(t *testing.T) {
	loading := func(c *testChooser) { c.loading = true }
	main := func(c *testChooser) { c.mainModel = "main" }
	at := func(index int) chooserSetup { return func(c *testChooser) { c.modelIdx = index } }
	typed := func(text string, filtered ...int) chooserSetup {
		return func(c *testChooser) {
			c.filterInput.SetValue(text)
			c.filtered = filtered
		}
	}
	manual := func(c *testChooser) { c.modelManualSelected = true }
	empty := func(c *testChooser) { c.models = nil }
	role := func(c *testChooser) { c.pickerRole, c.mainModel = "opus", "main" }
	moved := func(index int, byHand bool) func(*chooserState) {
		return func(s *chooserState) { s.model, s.manual = index, byHand }
	}
	picked := func(model string) func(*chooserState) {
		return func(s *chooserState) {
			s.phase, s.models, s.model, s.manual = phaseSummary, model, 0, false
			s.filtered, s.filter, s.focus, s.returnToSummary = "", "", "", false
		}
	}
	cleared := func(s *chooserState) {
		s.filter, s.filtered, s.model, s.manual, s.message, s.loadErr = "", "", 0, false, "", ""
	}
	noMatch := []int{}
	runUpdateCases(t, []updateCase{
		{"keys wait while loading", setups(inModel, loading), keys("enter", "up", "x"), unchanged},
		{"leave while loading", setups(inModel, loading), keys("esc"), func(s *chooserState) { s.phase = phaseHarness }},
		{"close while loading", setups(inModel, loading, fromSummary, main), keys("esc"), picked("main")},
		{"clear a search", setups(inModel, typed("p/b", 1), at(0)), keys("esc"), cleared},
		{"clear a selection by hand", setups(inModel, manual, at(2)), keys("esc"), cleared},
		{"clear a message", setups(inModel, func(c *testChooser) { c.message, c.loadErr = "m", "e" }), keys("esc"), cleared},
		{"back to harnesses", setups(inModel), keys("esc"), func(s *chooserState) { s.phase, s.focus = phaseHarness, "" }},
		{"back to summary", setups(inModel, fromSummary, main), keys("esc"), picked("main")},
		{"back with no model", setups(inModel, fromSummary), keys("esc"), picked("")},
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
		{"choose a role model", setups(inModel, fromSummary, role, at(1)), keys("enter"), func(s *chooserState) {
			picked("main")(s)
			s.phase, s.pickerRole, s.roles = phaseClaudeModels, "", "map[opus:p/b]"
		}},
		{"search", setups(inModel, at(2), manual, func(c *testChooser) { c.message = "m" }), keys("b"), func(s *chooserState) {
			s.filter, s.filtered, s.model, s.manual, s.message, s.cmd = "b", "[1]", 0, false, "", "other"
		}},
	})
}

func TestChooserUpdateRoleList(t *testing.T) {
	at := func(index int) chooserSetup { return func(c *testChooser) { c.roleIdx = index } }
	moved := func(index int) func(*chooserState) { return func(s *chooserState) { s.role = index } }
	failed := func(c *testChooser) { c.roleErr = "old" }
	set := func(c *testChooser) { c.setClaudeModel("sonnet", "p/s") }
	last := len(harness.ClaudeRoles()) - 1
	runUpdateCases(t, []updateCase{
		{"up", setups(inRoles, at(2)), keys("up", "k"), moved(1)},
		{"up wraps", setups(inRoles), keys("up", "k"), moved(last)},
		{"down", setups(inRoles), keys("down", "j"), moved(1)},
		{"down wraps", setups(inRoles, at(last)), keys("down", "j"), moved(0)},
		{"open picker", setups(inRoles, at(1), failed), keys("enter"), func(s *chooserState) {
			s.phase, s.roleErr, s.pickerRole, s.mainModel = phaseModel, "", "sonnet", "gpt"
			s.returnToSummary, s.loading, s.models, s.fetchSeq, s.cmd = true, true, "", 1, "other"
		}},
		{"clear a role", setups(inRoles, at(1), set), keys("x", "backspace", "delete"), func(s *chooserState) { s.roles = "map[]" }},
		{"back", setups(inRoles, failed), keys("esc"), func(s *chooserState) { s.phase, s.roleErr = phaseSummary, "" }},
		{"unbound", setups(inRoles), keys("z", "h", "m"), unchanged},
	})
}

func TestChooserUpdateSummaryEditing(t *testing.T) {
	stop := func(s *chooserState) { s.editing, s.action, s.original, s.focus = false, 0, "", "" }
	blank := func(c *testChooser) { c.baseInput.SetValue("") }
	url, key := editing(summaryActionBaseURL, "https://before"), editing(summaryActionVirtualKey, "before")
	ended := func(k string) chooserSetup {
		return func(c *testChooser) {
			m, _ := c.Update(keyMsg(k))
			c.chooserModel = m.(chooserModel)
		}
	}
	runUpdateCases(t, []updateCase{
		{"keep URL", setups(url), keys("enter"), stop},
		{"keep key", setups(key), keys("enter"), stop},
		{"keep an empty key", setups(key, blank), keys("enter"), stop},
		{"URL required", setups(url, blank), keys("enter"), func(s *chooserState) { s.urlRejected = true }},
		{"restore URL", setups(url), keys("esc"), func(s *chooserState) { stop(s); s.base = "https://before" }},
		{"restore key", setups(key), keys("esc"), func(s *chooserState) { stop(s); s.vk = "before" }},
		{"type URL", setups(url), keys("x"), func(s *chooserState) { s.base, s.cmd = s.base+"x", "other" }},
		{"type key", setups(key), keys("u"), func(s *chooserState) { s.vk, s.cmd = "vku", "other" }},
		{"q types in the URL", setups(url), keys("q"), func(s *chooserState) { s.base, s.cmd = s.base+"q", "other" }},
		{"q types in the key", setups(key), keys("q"), func(s *chooserState) { s.vk, s.cmd = "vkq", "other" }},
		{"y types in the URL", setups(url, withUpdate), keys("y"), func(s *chooserState) { s.base, s.cmd = s.base+"y", "other" }},
		{"Y types in the key", setups(key, withUpdate), keys("Y"), func(s *chooserState) { s.vk, s.cmd = "vkY", "other" }},
		{"q quits after saving", setups(url, ended("enter")), keys("q"), quits(func(s *chooserState) { s.quit = true })},
		{"y updates after cancelling", setups(key, withUpdate, ended("esc")), keys("y"), quits(func(s *chooserState) { s.update = true })},
		{"interrupt while editing", setups(url), keys("ctrl+c"), quits(func(s *chooserState) { s.quit = true })},
	})
}

func TestChooserUpdateSummaryShortcuts(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	at := func(index int) chooserSetup { return func(c *testChooser) { c.summaryIdx = index } }
	moved := func(index int) func(*chooserState) { return func(s *chooserState) { s.summary = index } }
	plain := func(c *testChooser) { c.cfg.Harnesses[1].SupportsModelOverride = false }
	blank := func(c *testChooser) { c.baseInput.SetValue("") }
	// Rows for codex: URL, harness, model, key, start, dashboard, docs, issues, repo, quit.
	runUpdateCases(t, []updateCase{
		{"up", setups(at(3)), keys("up", "k"), moved(2)},
		{"up wraps", nil, keys("up", "k"), moved(9)},
		{"down", nil, keys("down", "j"), moved(1)},
		{"down wraps", setups(at(9)), keys("down", "j"), moved(0)},
		{"enter runs the row", setups(at(1)), keys("enter"), func(s *chooserState) { s.phase, s.returnToSummary = phaseHarness, true }},
		{"edit URL", setups(at(3)), keys("u"), func(s *chooserState) {
			s.summary, s.editing, s.action, s.original, s.focus = 0, true, summaryActionBaseURL, "https://gw.example", "base"
		}},
		{"edit key", nil, keys("v"), func(s *chooserState) {
			s.summary, s.editing, s.action, s.original, s.focus = 3, true, summaryActionVirtualKey, "vk", "vk"
		}},
		{"sign in", setups(withSSO), keys("a"), quits(func(s *chooserState) { s.login = true })},
		{"no SSO", nil, keys("a"), unchanged},
		{"worktree", setups(onClaude), keys("w"), func(s *chooserState) {
			s.phase, s.returnToSummary, s.focus = phaseWorktree, true, "worktree"
		}},
		{"no worktree support", nil, keys("w"), unchanged},
		{"harness", nil, keys("h"), func(s *chooserState) { s.phase, s.returnToSummary = phaseHarness, true }},
		{"model", nil, keys("m"), func(s *chooserState) {
			s.phase, s.mainModel, s.returnToSummary, s.loading = phaseModel, "gpt", true, true
			s.models, s.fetchSeq, s.cmd = "", 1, "other"
		}},
		{"own model selection", setups(plain), keys("m"), func(s *chooserState) {
			s.message = "Codex CLI manages its own model selection"
		}},
		{"role models", setups(onClaude), keys("c"), func(s *chooserState) { s.phase, s.summary = phaseClaudeModels, 3 }},
		{"no role models", nil, keys("c"), unchanged},
		{"no dashboard without URL", setups(blank), keys("d"), unchanged},
		{"quit", nil, keys("esc"), quits(func(s *chooserState) { s.quit = true })},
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
			s.model, s.manual, s.filtered, s.filter, s.focus = 0, false, "", "", "filter"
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
	c := newTestChooser()
	var asked []string
	c.cfg.FetchModels = func(_ context.Context, baseURL, virtualKey string) ([]string, error) {
		asked = append(asked, baseURL, virtualKey)
		return []string{"p/a"}, nil
	}
	c.baseInput.SetValue(" https://edited.example ")
	c.vkInput.SetValue(" edited ")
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
	t.Setenv("PATH", t.TempDir())
	blank := func(c *testChooser) { c.baseInput.SetValue("") }
	plain := func(c *testChooser) { c.cfg.Harnesses[1].SupportsModelOverride = false }
	opusplan := func(c *testChooser) { c.harnessIdx, c.models = 0, []string{"opusplan"} }
	starts := quits(func(s *chooserState) { s.done = true })
	for _, test := range []struct {
		name   string
		setup  []chooserSetup
		action summaryAction
		want   func(*chooserState)
	}{
		{"start", nil, summaryActionLaunch, starts},
		{"start claude", setups(onClaude), summaryActionLaunch, starts},
		{"opusplan needs roles", setups(opusplan), summaryActionLaunch, func(s *chooserState) {
			s.phase = phaseClaudeModels
			s.roleErr = `model "opusplan" requires real opus and sonnet models; run 'bifrost context set-model opus <model>'`
		}},
		{"opusplan elsewhere", setups(func(c *testChooser) { c.models = []string{"opusplan"} }), summaryActionLaunch, starts},
		{"URL", nil, summaryActionBaseURL, func(s *chooserState) {
			s.editing, s.action, s.original, s.focus = true, summaryActionBaseURL, "https://gw.example", "base"
		}},
		{"key", nil, summaryActionVirtualKey, func(s *chooserState) {
			s.editing, s.action, s.original, s.focus = true, summaryActionVirtualKey, "vk", "vk"
		}},
		{"sign in", setups(withSSO), summaryActionEnterpriseSSO, quits(func(s *chooserState) { s.login = true })},
		{"sign out", setups(signedInSSO), summaryActionEnterpriseSSO, func(s *chooserState) {
			s.confirming, s.logoutChoice, s.logoutReturn = true, 1, phaseSummary
		}},
		{"no SSO", nil, summaryActionEnterpriseSSO, unchanged},
		{"worktree", setups(onClaude), summaryActionWorktree, func(s *chooserState) {
			s.phase, s.returnToSummary, s.focus = phaseWorktree, true, "worktree"
		}},
		{"no worktree support", nil, summaryActionWorktree, unchanged},
		{"harness", nil, summaryActionHarness, func(s *chooserState) { s.phase, s.returnToSummary = phaseHarness, true }},
		{"model", nil, summaryActionModel, func(s *chooserState) {
			s.phase, s.mainModel, s.returnToSummary, s.loading = phaseModel, "gpt", true, true
			s.models, s.fetchSeq, s.cmd = "", 1, "other"
		}},
		{"own model selection", setups(plain), summaryActionModel, func(s *chooserState) {
			s.message = "Codex CLI manages its own model selection"
		}},
		{"role models", setups(onClaude), summaryActionClaudeModels, func(s *chooserState) { s.phase = phaseClaudeModels }},
		{"no dashboard without URL", setups(blank), summaryActionDashboard, unchanged},
		{"quit", nil, summaryActionQuit, quits(func(s *chooserState) { s.quit = true })},
		{"unknown", nil, summaryAction(99), unchanged},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := newTestChooser()
			for _, apply := range test.setup {
				apply(c)
			}
			want := c.state(nil)
			test.want(&want)
			next, cmd := c.performSummaryAction(test.action)
			c.chooserModel = next.(chooserModel)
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
	url := c.baseInput.Value()
	c.baseInput.SetValue("")
	c.chooserModel = press(c.chooserModel, "enter")
	c.baseInput.SetValue(url)
	c.chooserModel = press(c.chooserModel, "enter")
	if c.message != "" {
		t.Errorf("message after a valid URL = %q", c.message)
	}

	inBaseURL(c)
	c.phase = phaseSummary
	editing(summaryActionBaseURL, url)(c)
	c.baseInput.SetValue("")
	c.chooserModel = press(c.chooserModel, "enter")
	c.baseInput.SetValue(url)
	c.chooserModel = press(c.chooserModel, "enter")
	if c.message != "" {
		t.Errorf("message after a valid edit = %q", c.message)
	}

	c.phase = phaseSummary
	editing(summaryActionBaseURL, url)(c)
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
	for _, action := range []summaryAction{summaryActionVirtualKey, summaryActionBaseURL} {
		for _, leave := range []string{"esc", "enter"} {
			c := newTestChooser()
			c.message = text
			c.startSummaryEdit(action)
			c.chooserModel = press(c.chooserModel, leave)
			if c.message != text {
				t.Errorf("action %v, %s: message = %q", action, leave, c.message)
			}
		}
	}
}

// The missing URL complaint ends with typing and keeps the other message.
func TestChooserTypingDropsURLRequired(t *testing.T) {
	const required, other = "base URL is required", "exit status 3"
	for name, set := range map[string]chooserSetup{
		"step":         inBaseURL,
		"ready screen": func(c *testChooser) { c.startSummaryEdit(summaryActionBaseURL) },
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
		c.phase, c.confirmingLogout = phaseSummary, true
		if view := c.View(); strings.Contains(view, text) {
			t.Errorf("plain %v: notice over the sign-out popup\n%s", plain, view)
		}
	}
}
