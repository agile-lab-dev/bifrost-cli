// Package tui holds the Bubble Tea chooser and confirm dialogs.
package tui

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	textInput "github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/maximhq/bifrost/cli/internal/config"
)

const (
	issuesURL = "https://github.com/agile-lab-dev/bifrost-cli/issues/new"
	repoURL   = "https://github.com/agile-lab-dev/bifrost-cli"
	docsURL   = "https://agile-lab-dev.github.io/bifrost-cli/"
)

// HarnessOption represents a selectable coding harness (e.g. Claude Code, Codex)
// with its installation status.
type HarnessOption struct {
	ID                    string
	Label                 string
	Version               string
	Installed             bool
	SupportsModelOverride bool // true when the harness accepts an external model setting
}

// ChooserConfig holds the initial values and callbacks for the interactive chooser TUI.
type ChooserConfig struct {
	Version   string
	Commit    string
	ConfigSrc string
	Message   string
	// Failure is an error to show in red.
	Failure string
	// UpdateVersion is a newer Bifrost version, when it is already known.
	UpdateVersion string
	// Saved holds the stored choices.
	Saved Selection
	// Sources names the flag or variable behind a value of Saved.
	Sources Sources
	// EnterpriseSSOAvailable is true when the saved gateway has confirmed that
	// its browser-based agent authentication flow is enabled. CheckGateway
	// brings the current answer.
	EnterpriseSSOAvailable bool
	AgentSignedIn          bool
	AgentIdentity          string
	Harnesses              []HarnessOption // Version is the last known one, or empty
	AfterSession           bool            // true when returning from a harness session; blocks input until ready
	FetchModels            func(ctx context.Context, baseURL, virtualKey string, project config.Project) ([]string, error)
	OpenBrowser            func(url string) error
	// CheckGateway asks whether the gateway accepts the credentials; nil skips it.
	CheckGateway func(ctx context.Context, baseURL, virtualKey string, project config.Project) Gateway
	// DetectVersions returns the agent versions by harness ID; nil skips it.
	DetectVersions func() map[string]string
	// AwaitUpdate waits for the update check and returns the newer version, or
	// "" when there is none; nil skips it.
	AwaitUpdate func() string
	// ProjectConfigured is true when a flag or the project file sets a project:
	// the Project row is then shown without Enterprise SSO.
	ProjectConfigured bool
	// Edits were made in an earlier chooser and could not be saved. Saved does
	// not hold them.
	Edits Edits
	// Worktree is the worktree flow; nil outside a git repository, which hides
	// the Worktree row and the w key.
	Worktree *WorktreeFlow
	// WorktreeScreen is the screen to reopen on, after a failed flow. The
	// message says why.
	WorktreeScreen WorktreeScreen
	// WorktreeFallback is the base the reopened Base screen highlights instead
	// of the chosen one, which could not be fetched.
	WorktreeFallback string
}

// ChooserResult is how the user left the chooser, and what to save.
type ChooserResult struct {
	Exit  Exit
	Edits Edits // empty when Exit discards them
}

type chooserPhase int

const (
	phaseNone chooserPhase = iota
	phaseBaseURL
	phaseVirtualKey
	phaseHarness
	phaseModel
	phaseSummary
	phaseClaudeModels
	phaseWorktreeList
	phaseWorktreeName
	phaseWorktreeBase
	phaseProject
)

type chooserModel struct {
	cfg      ChooserConfig
	commands commands

	saved  Selection // what is stored; the edits are the difference to chosen
	chosen Selection // what the user confirmed; inputs and cursors are drafts

	phase     chooserPhase
	exit      Exit
	prompt    promptKind
	promptIdx int
	returnTo  chooserPhase // where a popup goes back to; phaseNone in the first run

	gateway  Gateway // answer about the chosen URL and virtual key
	checkSeq int

	startQueued     bool // enter was pressed on Start before the gateway answered
	versionsPending bool
	spinner         spinner.Model
	spinning        bool // a tick is on its way

	width  int
	height int

	baseInput textInput.Model
	vkInput   textInput.Model

	harnessIdx          int
	modelIdx            int
	models              []string
	modelManualSelected bool

	worktreeNameInput  textInput.Model
	worktrees          []WorktreeOption
	worktreeIdx        int
	worktreeFilter     textInput.Model // filters the Worktree list
	worktreeBases      []string
	baseWanted         string // base to highlight when the list arrives
	worktreeBaseIdx    int
	worktreeBaseFilter textInput.Model // filters the Base screen
	checking           bool            // git is checking a name or removing: keys wait for the answer
	removing           WorktreeOption  // the worktree the delete prompt asks about

	projectInput textInput.Model
	projectIdx   int // the highlighted projectOption; loading is set while it is checked

	filterInput textInput.Model
	filtered    []int // indices into models
	loading     bool
	loadErr     string
	fetchSeq    int

	pickerRole string // Claude role the model picker is for; "" means the main model
	roleIdx    int
	roleErr    string

	summaryIdx int
	editing    textField // field edited in place on the Ready screen

	message     string
	failure     string // a failed worktree flow, shown in red
	urlRejected bool   // enter was pressed on an empty base URL
	warming     bool   // true while ignoring input after session ended

	plainLayout bool // conservative layout for terminals with flaky full-screen rendering
}

// RunChooser launches the interactive multi-phase chooser TUI. It walks the user
// through selecting a base URL, virtual key, harness, and model. It stores
// nothing: the result says what the user changed and what to do next.
func RunChooser(cfg ChooserConfig) (ChooserResult, error) {
	m := newChooserModel(cfg)
	p := tea.NewProgram(
		m,
		tea.WithInput(os.Stdin),
		tea.WithOutput(os.Stdout),
	)
	final, err := p.Run()
	if err != nil {
		return ChooserResult{}, err
	}
	fm, ok := final.(chooserModel)
	if !ok {
		return ChooserResult{}, fmt.Errorf("unexpected model type from TUI")
	}
	return fm.result(), nil
}

// result is what the chooser returns once it has ended.
func (m chooserModel) result() ChooserResult {
	if !m.exit.saves() {
		return ChooserResult{Exit: m.exit}
	}
	return ChooserResult{Exit: m.exit, Edits: m.edits()}
}

// edits is what the user confirmed and nobody has saved yet.
func (m chooserModel) edits() Edits { return m.saved.editsTo(m.chosen) }

// newChooserModel initializes the chooser BubbleTea model with text inputs
// and pre-populates fields from the config. Skips completed phases when
// values are already provided.
func newChooserModel(cfg ChooserConfig) chooserModel {
	base := textInput.New()
	base.Placeholder = "http://localhost:8080"
	base.Prompt = ""
	base.CharLimit = 512

	vk := textInput.New()
	vk.Placeholder = "optional (x-bf-vk)"
	vk.Prompt = ""
	vk.CharLimit = 512

	wtName := textInput.New()
	wtName.Placeholder = "new branch name"
	wtName.Prompt = ""
	wtName.CharLimit = 256

	wtFilter := textInput.New()
	wtFilter.Placeholder = "type to filter worktrees..."
	wtFilter.Prompt = ""
	wtFilter.CharLimit = 128

	wtBaseFilter := textInput.New()
	wtBaseFilter.Placeholder = "type to filter branches..."
	wtBaseFilter.Prompt = ""
	wtBaseFilter.CharLimit = 128

	// Never blurred: each is the only input of its screen.
	wtFilter.Focus()
	wtBaseFilter.Focus()

	project := textInput.New()
	project.Prompt = "filter: "
	project.CharLimit = 256
	project.Focus() // the only input of its screen

	filter := textInput.New()
	filter.Placeholder = "type to search models..."
	filter.Prompt = "> "
	filter.CharLimit = 128

	saved := cfg.Saved
	for _, c := range choices() {
		value := c.value(&saved)
		*value = strings.TrimSpace(*value)
	}
	m := chooserModel{
		cfg:                cfg,
		commands:           newCommands(cfg),
		saved:              saved,
		chosen:             saved.with(cfg.Edits),
		baseInput:          base,
		vkInput:            vk,
		worktreeNameInput:  wtName,
		worktreeFilter:     wtFilter,
		worktreeBaseFilter: wtBaseFilter,
		worktreeBaseIdx:    -1,
		filterInput:        filter,
		projectInput:       project,
		message:            strings.TrimSpace(cfg.Message),
		failure:            strings.TrimSpace(cfg.Failure),
		plainLayout:        prefersPlainChooserLayout(),
		spinner:            spinner.New(spinner.WithSpinner(spinner.MiniDot)),
		versionsPending:    cfg.DetectVersions != nil,
	}
	// Reached through commands only.
	m.cfg.FetchModels, m.cfg.OpenBrowser, m.cfg.CheckGateway = nil, nil, nil
	m.cfg.DetectVersions, m.cfg.AwaitUpdate = nil, nil
	m.cfg.ConfigSrc = homeAsTilde(m.cfg.ConfigSrc)
	if m.chosen.Harness != "" {
		m.chosen.Harness = m.currentHarness().ID // a saved agent may no longer exist
	}

	switch {
	case m.chosen.BaseURL == "":
		m = m.open(phaseBaseURL)
	case m.incomplete():
		m = m.open(phaseHarness)
	default:
		m.phase = phaseSummary
	}
	if cfg.WorktreeScreen != WorktreeScreenNone && cfg.Worktree != nil && m.phase == phaseSummary {
		m = m.reopenWorktreeScreen(cfg.WorktreeScreen)
	}

	if cfg.AfterSession {
		m.warming = true
	}
	m, _ = m.startCheck() // Init sends it
	m, _ = m.spin()       // Init sends it
	m.summaryIdx = m.summaryIndexForAction(summaryActionLaunch)

	return m
}

// Init implements tea.Model.
func (m chooserModel) Init() tea.Cmd {
	var cmds []tea.Cmd
	if worktree := m.initialWorktreesCmd(); worktree != nil {
		cmds = append(cmds, worktree)
	}
	if check := m.checkCmd(); check != nil {
		cmds = append(cmds, check)
	}
	if m.commands.detectVersions != nil {
		cmds = append(cmds, m.commands.detectVersions)
	}
	if m.commands.awaitUpdate != nil {
		cmds = append(cmds, m.commands.awaitUpdate)
	}
	if m.spinning {
		cmds = append(cmds, m.spinner.Tick)
	}
	if m.warming {
		cmds = append(cmds, tea.Tick(10*time.Millisecond, func(time.Time) tea.Msg {
			return warmupDoneMsg{}
		}))
	}
	switch len(cmds) {
	case 0:
		return nil
	case 1:
		return cmds[0]
	default:
		return tea.Batch(cmds...)
	}
}

// currentHarness returns the chosen harness, or the first one when there is none.
func (m chooserModel) currentHarness() HarnessOption {
	return m.harnessAt(m.chosenHarnessIdx())
}

// chosenHarnessIdx is the row of the chosen harness, or the first row.
func (m chooserModel) chosenHarnessIdx() int {
	return max(0, slices.IndexFunc(m.cfg.Harnesses, func(h HarnessOption) bool { return h.ID == m.chosen.Harness }))
}

// harnessAt returns the harness in row index, or none when there is no such row.
func (m chooserModel) harnessAt(index int) HarnessOption {
	if index >= len(m.cfg.Harnesses) {
		return HarnessOption{}
	}
	return m.cfg.Harnesses[index]
}
