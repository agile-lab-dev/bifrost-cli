package tui

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/spinner"
	textInput "github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/muesli/termenv"

	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/testenv"
)

// The documentation site replays the launcher: every screen it shows is drawn
// here by View, and every key press is one Update.

const (
	siteWide    = 80
	siteNarrow  = 60
	siteMaxSize = 700 // screens; more means the sample choices multiply
)

// siteScreen is one screen of the replay. Wide and Narrow index into the lines.
type siteScreen struct {
	Wide   []int `json:"w"`
	Narrow []int `json:"n"`
	// Keys maps a key to the screen it leads to. A negative value is a notice:
	// Notices[-value-1].
	Keys map[string]int `json:"k,omitempty"`
}

type siteReplay struct {
	Lines   []string     `json:"lines"`
	Notices []string     `json:"notices"` // what a key does outside the chooser
	Keys    []siteKey    `json:"keys"`    // the Ready screen's keys
	Screens []siteScreen `json:"screens"`
	Loading []int        `json:"loading"` // screens while the launcher checks, in order
	Start   int          `json:"start"`
	Blocked int          `json:"blocked"` // the gateway rejects the caller
}

type siteKey struct {
	Key    string `json:"key"`
	Action string `json:"action"`
}

type siteRecorder struct {
	replay  siteReplay
	lineIDs map[string]int
	seen    map[string]int
	queue   []siteQueued
}

// siteQueued is a screen whose keys are still to be played.
type siteQueued struct {
	m  chooserModel
	id int
}

// siteExits are the notices of the ways out, by Exit, then the one of a link.
var siteExits = []string{
	ExitDiscard: "Bifrost quits and drops your unsaved changes.",
	ExitSave:    "Bifrost saves your choices and quits.",
	ExitLaunch:  "Bifrost saves your choices and starts the agent in this terminal.",
	ExitInstall: "Bifrost installs the agent first.",
	ExitLogin:   "Your browser opens for Enterprise SSO.",
	ExitLogout:  "Bifrost signs you out of Enterprise SSO.",
	ExitUpdate:  "Bifrost updates itself.",
}

// notice returns the key value that shows text.
func (r *siteRecorder) notice(text string) int {
	i := slices.Index(r.replay.Notices, text)
	if i < 0 {
		i = len(r.replay.Notices)
		r.replay.Notices = append(r.replay.Notices, text)
	}
	return -i - 1
}

func (r *siteRecorder) lines(m chooserModel, width int) []int {
	m.width, m.height = width, 0
	var ids []int
	blank := true // drops the leading blank lines
	for line := range strings.SplitSeq(m.View(), "\n") {
		line = strings.TrimRight(line, " ")
		if line == "" && blank {
			continue
		}
		blank = line == ""
		id, ok := r.lineIDs[line]
		if !ok {
			id = len(r.replay.Lines)
			r.lineIDs[line] = id
			r.replay.Lines = append(r.replay.Lines, line)
		}
		ids = append(ids, id)
	}
	return ids
}

// screen returns the index of what m shows, adding it when it is new.
func (r *siteRecorder) screen(t *testing.T, m chooserModel) int {
	t.Helper()
	screen := siteScreen{Wide: r.lines(m, siteWide), Narrow: r.lines(m, siteNarrow)}
	key, err := json.Marshal(screen)
	if err != nil {
		t.Fatal(err)
	}
	if id, ok := r.seen[string(key)]; ok {
		return id
	}
	id := len(r.replay.Screens)
	if id >= siteMaxSize {
		t.Fatalf("the replay has more than %d screens", siteMaxSize)
	}
	r.seen[string(key)] = id
	r.replay.Screens = append(r.replay.Screens, screen)
	r.queue = append(r.queue, siteQueued{m, id})
	return id
}

// siteSettle delivers what cmd answers. Spinner ticks are dropped, so that the
// screens do not depend on how fast the machine is.
func siteSettle(m chooserModel, cmd tea.Cmd) chooserModel {
	if cmd == nil {
		return m
	}
	switch msg := cmd().(type) {
	case spinner.TickMsg:
		return m
	case tea.BatchMsg:
		for _, c := range msg {
			m = siteSettle(m, c)
		}
		return m
	default:
		next, more := m.Update(msg)
		return siteSettle(next.(chooserModel), more)
	}
}

// siteModel is a new chooser whose cursors do not blink: a blink waits.
func siteModel(cfg ChooserConfig) chooserModel {
	m := newChooserModel(cfg)
	for _, input := range []*textInput.Model{
		&m.baseInput, &m.vkInput, &m.filterInput, &m.worktreeNameInput, &m.worktreeFilter, &m.worktreeBaseFilter,
	} {
		input.Cursor.SetMode(cursor.CursorStatic)
	}
	return m
}

// siteUnplayed are the keys the replay names but does not follow: choosing a
// role or a worktree would multiply the screens.
func siteUnplayed(m chooserModel) []string {
	switch m.phase {
	case phaseClaudeModels:
		return []string{"enter", "x"}
	case phaseWorktreeList:
		return []string{"enter", "delete"}
	default:
		return nil
	}
}

// siteQuits reports the command that ends the program.
func siteQuits(cmd tea.Cmd) bool {
	return reflect.ValueOf(cmd).Pointer() == reflect.ValueOf(tea.Quit).Pointer()
}

// siteKeys are the keys the replay accepts on m. Letters are left out where
// they are text.
func siteKeys(t *testing.T, m chooserModel) []string {
	t.Helper()
	switch {
	case m.prompt != promptNone:
		return []string{"left", "right", "enter", "esc"}
	case m.editing != fieldNone:
		return []string{"enter", "esc"}
	case m.phase == phaseSummary:
		keys := []string{"up", "down"}
		for _, key := range readyKeys() {
			if key.keys[0] != "y" { // the demo has no update to install
				keys = append(keys, key.keys...)
			}
		}
		return keys
	case m.phase == phaseClaudeModels, m.phase == phaseWorktreeList:
		return []string{"up", "down", "esc"}
	case m.phase == phaseBaseURL, m.phase == phaseVirtualKey, m.phase == phaseHarness, m.phase == phaseModel,
		m.phase == phaseWorktreeName, m.phase == phaseWorktreeBase, m.phase == phaseProject:
		return []string{"up", "down", "enter", "esc"}
	default:
		t.Fatalf("say which keys the replay plays in phase %d", m.phase)
		return nil
	}
}

func siteConfig(status GatewayStatus) ChooserConfig {
	var options []HarnessOption
	for _, id := range harness.IDs() {
		agent, _ := harness.Get(id)
		options = append(options, HarnessOption{
			ID: id, Label: agent.Label, Installed: true, SupportsModelOverride: agent.SupportsModelOverride(),
		})
	}
	return ChooserConfig{
		Version: "v1.0.0", Commit: "sample", ConfigSrc: "~/.bifrost/config.json",
		Saved: Selection{
			BaseURL: "https://bifrost.example.com", VirtualKey: "demo-key", Harness: "claude",
			Model: "anthropic/claude-sonnet-4-5",
		},
		Harnesses: options,
		FetchModels: func(context.Context, string, string, config.Project) ([]string, error) {
			return []string{"anthropic/claude-sonnet-4-5", "openai/gpt-5"}, nil
		},
		OpenBrowser: func(string) error { return nil },
		CheckGateway: func(context.Context, string, string, config.Project) Gateway {
			return Gateway{Status: status, SSO: true}
		},
		DetectVersions: func() map[string]string {
			versions := map[string]string{}
			for _, id := range harness.IDs() {
				versions[id] = "1.0.0"
			}
			return versions
		},
		Worktree: &WorktreeFlow{
			List: func() ([]WorktreeOption, error) {
				return []WorktreeOption{
					{Name: "main", Path: "~/code/shop", Main: true, Current: true},
					{Name: "feat/checkout", Path: "~/code/shop/.worktrees/feat-checkout"},
				}, nil
			},
			DefaultBase: func() string { return "origin/main" },
		},
	}
}

// siteOmitted are the settings of a real launch that the sample leaves unset.
var siteOmitted = []string{
	"Message", "ProjectConfigured", "Failure", "UpdateVersion", "AwaitUpdate", "EnterpriseSSOAvailable", "AgentSignedIn", "AgentIdentity",
	"AfterSession", "Edits", "WorktreeScreen", "WorktreeFallback", "Known", "Bases", "Remove",
	"Sources",
}

// TestDocsSiteSample makes a new launcher setting choose: sample it or omit it.
func TestDocsSiteSample(t *testing.T) {
	cfg := siteConfig(GatewayAccepted)
	var unset []string
	for _, value := range []reflect.Value{reflect.ValueOf(cfg), reflect.ValueOf(*cfg.Worktree)} {
		for i := range value.NumField() {
			if value.Field(i).IsZero() {
				unset = append(unset, value.Type().Field(i).Name)
			}
		}
	}
	omitted := slices.Clone(siteOmitted)
	slices.Sort(omitted)
	slices.Sort(unset)
	if !slices.Equal(unset, omitted) {
		t.Errorf("siteConfig leaves %q unset, siteOmitted lists %q", unset, omitted)
	}
}

func TestDocsSiteLauncher(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the replay is drawn as on a Unix terminal")
	}
	if os.Getenv("RUNEWIDTH_EASTASIAN") == "1" {
		t.Skip("wide ambiguous characters pad the screens differently")
	}
	t.Setenv("TERM_PROGRAM", "")
	renderer := lipgloss.DefaultRenderer()
	profile, dark := renderer.ColorProfile(), renderer.HasDarkBackground()
	t.Cleanup(func() {
		renderer.SetColorProfile(profile)
		renderer.SetHasDarkBackground(dark)
	})
	renderer.SetColorProfile(termenv.TrueColor)
	renderer.SetHasDarkBackground(true)

	r := &siteRecorder{lineIDs: map[string]int{}, seen: map[string]int{}}
	r.replay.Notices = slices.Clone(siteExits)
	unplayed := r.notice("This demo stops here: the real launcher carries on.")
	for _, rule := range exitRules() {
		if int(rule.exit) >= len(siteExits) || siteExits[rule.exit] == "" {
			t.Fatalf("siteExits has no notice for %q", rule.how)
		}
	}
	loading := func(m chooserModel) {
		r.replay.Loading = append(r.replay.Loading, r.screen(t, m))
		r.queue = r.queue[:0] // shown, not played
	}

	cfg := siteConfig(GatewayAccepted)
	m := siteModel(cfg)
	loading(m)
	m = siteSettle(m, m.commands.detectVersions)
	loading(m)
	m = siteSettle(m, m.checkCmd())

	blocked := siteModel(siteConfig(GatewayRejected))
	blocked = siteSettle(blocked, blocked.checkCmd())
	blocked = siteSettle(blocked, blocked.commands.detectVersions)

	clear(r.seen) // a loading screen may look like a played one
	r.replay.Start = r.screen(t, m)
	r.replay.Blocked = r.screen(t, blocked)
	for i := 0; i < len(r.queue); i++ {
		from, id := r.queue[i].m, r.queue[i].id
		keys := map[string]int{}
		for _, key := range siteKeys(t, from) {
			next, cmd := from.Update(keyMsg(key))
			to := siteSettle(next.(chooserModel), cmd)
			switch {
			// Discard is the zero Exit, so quitting is read from the command.
			case to.exit != from.exit || from.phase == phaseSummary && siteQuits(cmd):
				keys[key] = -int(to.exit) - 1
			case strings.HasPrefix(to.message, "opened "): // the demo opens nothing
				keys[key] = r.notice("The launcher opens that link in your browser.")
			case to.message != "":
				keys[key] = r.notice(to.message)
			default:
				// As if saved: unsaved names would multiply the screens.
				to.saved = to.chosen
				if target := r.screen(t, to); target != id {
					keys[key] = target
				}
			}
		}
		for _, key := range siteUnplayed(from) {
			keys[key] = unplayed
		}
		r.replay.Screens[id].Keys = keys
	}
	for _, key := range readyKeys() {
		r.replay.Keys = append(r.replay.Keys, siteKey{key.keys[0], key.action})
	}

	body, err := json.Marshal(r.replay)
	if err != nil {
		t.Fatal(err)
	}
	testenv.CheckGeneratedFile(t, "../../../website/src/data/launcher.json", append(body, '\n'), *updateDocs)
}
