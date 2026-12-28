package tui

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func ptr(value string) *string { return &value }

// Esc says cancel, so what was typed or highlighted is not applied.
func TestChooserCancelKeepsEveryChoice(t *testing.T) {
	for name, sent := range map[string][]string{
		"gateway URL":  {"u", "x", "esc"},
		"virtual key":  {"v", "x", "esc"},
		"agent":        {"h", "down", "esc"},
		"model":        {"m", "down", "esc"},
		"worktree":     {"w", "x", "esc"},
		"role model":   {"c", "enter", "down", "esc", "esc"},
		"quit":         {"m", "enter", "q", "esc", "m", "down", "esc"},
		"other drafts": {"u", "x", "esc", "w", "x", "esc", "h", "up", "esc"},
	} {
		t.Run(name, func(t *testing.T) {
			c := newTestChooserWith(func(cfg *ChooserConfig) { cfg.Harness, cfg.Model = "claude", "p/a" })
			if got := press(c.chooserModel, sent...); !reflect.DeepEqual(got.edits(), Edits{}) || got.phase != phaseSummary {
				t.Errorf("phase = %v, edits = %+v", got.phase, got.edits())
			}
		})
	}
}

// Enter confirms a choice, and only confirmed choices are edits.
func TestChooserEditsHoldWhatChanged(t *testing.T) {
	for name, test := range map[string]struct {
		sent []string
		want Edits
	}{
		"nothing":       {want: Edits{}},
		"same value":    {sent: []string{"u", "enter", "v", "enter"}, want: Edits{}},
		"gateway URL":   {sent: []string{"u", "x", "enter"}, want: Edits{BaseURL: ptr("https://gw.examplex")}},
		"cleared key":   {sent: []string{"v", "backspace", "backspace", "enter"}, want: Edits{VirtualKey: ptr("")}},
		"agent":         {sent: []string{"h", "down", "enter"}, want: Edits{Harness: ptr("codex")}},
		"model":         {sent: []string{"m", "enter"}, want: Edits{Model: ptr("p/a")}},
		"worktree":      {sent: []string{"w", "x", "enter"}, want: Edits{Worktree: ptr("wtx")}},
		"role set":      {sent: []string{"c", "enter", "enter"}, want: Edits{ClaudeModels: map[string]string{"opus": "p/a"}}},
		"role cleared":  {sent: []string{"c", "down", "x"}, want: Edits{ClaudeModels: map[string]string{"sonnet": ""}}},
		"change undone": {sent: []string{"u", "x", "enter", "u", "backspace", "enter"}, want: Edits{}},
	} {
		t.Run(name, func(t *testing.T) {
			c := newTestChooserWith(func(cfg *ChooserConfig) {
				cfg.Harness, cfg.ClaudeModels = "claude", map[string]string{"sonnet": "p/s"}
			})
			if got := press(c.chooserModel, test.sent...).edits(); !reflect.DeepEqual(got, test.want) {
				t.Errorf("edits = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestChooserResultFollowsExitRules(t *testing.T) {
	seen := map[Exit]bool{}
	for _, rule := range exitRules() {
		seen[rule.exit] = true
		c := newTestChooser()
		edited(c)
		next, _ := c.leave(rule.exit)
		want := ChooserResult{Exit: rule.exit}
		if rule.saves {
			want.Edits = Edits{Model: ptr("edited")}
		}
		if got := next.result(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: result = %+v, want %+v", rule.how, got, want)
		}
	}
	for exit := ExitDiscard; exit <= ExitUpdate; exit++ {
		if !seen[exit] {
			t.Errorf("exit %d has no rule", exit)
		}
	}
}

// Edits that could not be saved come back as edits, not as saved values.
func TestChooserReopensWithUnsavedEdits(t *testing.T) {
	edits := Edits{BaseURL: ptr("https://new"), Model: ptr("p/new"), ClaudeModels: map[string]string{"opus": "p/o"}}
	c := newTestChooserWith(func(cfg *ChooserConfig) { cfg.Edits = edits })
	if got := c.edits(); !reflect.DeepEqual(got, edits) || c.phase != phaseSummary {
		t.Errorf("phase = %v, edits = %+v, want %+v", c.phase, got, edits)
	}
	if got := press(c.chooserModel, "q"); got.prompt != promptQuit {
		t.Error("quit did not ask about the edits")
	}
}

func TestChooserQuitPromptNamesChanges(t *testing.T) {
	const signsOut = "signs you out"
	c := newTestChooserWith(func(cfg *ChooserConfig) { cfg.AgentSignedIn = true })
	view := press(c.chooserModel, "m", "enter", "q").View()
	for _, want := range []string{"Save changes to model?", "[ Save ]", "[ Discard ]", "[ Cancel ]"} {
		if !strings.Contains(view, want) {
			t.Errorf("view misses %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, signsOut) {
		t.Errorf("sign-out warning without a new URL:\n%s", view)
	}
	view = press(c.chooserModel, "u", "x", "enter", "q").View()
	if !strings.Contains(view, "gateway URL") || !strings.Contains(view, signsOut) {
		t.Errorf("view = %s", view)
	}
}

// Update asks for the browser; only running the command opens it.
func TestChooserOpensBrowser(t *testing.T) {
	for _, test := range []struct {
		name  string
		setup chooserSetup
		key   string
		url   string
		page  string
	}{
		{"dashboard", unset, "d", "https://gw.example", "bifrost dashboard"},
		{"docs", unset, "r", docsURL, "docs"},
		{"issues", unset, "i", issuesURL, "GitHub issues"},
		{"repo", unset, "s", repoURL, "GitHub repo"},
		{"f1 on the key entry", inVirtualKey, "f1", "https://gw.example", "bifrost dashboard"},
	} {
		for _, failure := range []error{nil, errors.New("no display")} {
			t.Run(test.name, func(t *testing.T) {
				var opened []string
				c := newTestChooserWith(func(cfg *ChooserConfig) {
					cfg.OpenBrowser = func(url string) error { opened = append(opened, url); return failure }
				})
				test.setup(c)
				next, cmd := c.Update(keyMsg(test.key))
				if len(opened) != 0 || cmd == nil {
					t.Fatalf("Update opened %q, command = %t", opened, cmd != nil)
				}
				var model tea.Model
				model, _ = next.Update(cmd())
				want := "opened " + test.page
				if failure != nil {
					want = "could not open " + test.page + ": no display"
				}
				if got := model.(chooserModel).message; got != want || !slices.Equal(opened, []string{test.url}) {
					t.Errorf("message = %q, opened = %q", got, opened)
				}
			})
		}
	}
}

func unset(*testChooser) {}
