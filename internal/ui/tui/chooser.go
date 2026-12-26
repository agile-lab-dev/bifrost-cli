// Package tui holds the Bubble Tea chooser and confirm dialogs.
package tui

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	textInput "github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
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
	SupportsWorktree      bool
	SupportsModelOverride bool // true when the harness accepts an external model setting
}

// ChooserConfig holds the initial values and callbacks for the interactive chooser TUI.
type ChooserConfig struct {
	Version       string
	Commit        string
	ConfigSrc     string
	Message       string
	UpdateVersion string
	BaseURL       string
	VirtualKey    string
	// EnterpriseSSOAvailable is true only when the selected gateway confirms
	// that its browser-based agent authentication flow is enabled.
	EnterpriseSSOAvailable bool
	AgentSignedIn          bool
	AgentIdentity          string
	Harness                string
	Model                  string
	Worktree               string
	Harnesses              []HarnessOption
	AfterSession           bool          // true when returning from a harness session; blocks input until ready
	ReservedRows           int           // rows reserved by the tab bar; subtracted from the available height
	TabBarLine             func() string // returns the current tab bar content; rendered as the last line
	FetchModels            func(ctx context.Context, baseURL, virtualKey string) ([]string, error)
	Notify                 func(message string, isError bool)
	Input                  io.Reader // optional stdin override; when nil, os.Stdin is used
	// ClaudeModels holds the per-role Claude Code models.
	ClaudeModels map[string]string
	// SaveClaudeModel persists a role model ("" clears it) and returns all roles.
	SaveClaudeModel func(role, model string) (map[string]string, error)
}

// ChooserResult holds the user's selections after the chooser TUI completes.
type ChooserResult struct {
	Quit            bool
	BackToTabs      bool // true when the user pressed Ctrl+B to return to tab command mode
	UpdateRequested bool
	InstallHarness  bool // true when user selected a harness that needs installation
	LoginRequested  bool // true when the user selected Enterprise SSO sign in
	LogoutRequested bool // true when the user selected Enterprise SSO sign out
	BaseURL         string
	VirtualKey      string
	Harness         string
	Model           string
	Worktree        string
}

type chooserPhase int

const (
	phaseBaseURL chooserPhase = iota
	phaseVirtualKey
	phaseHarness
	phaseModel
	phaseWorktree
	phaseSummary
	phaseClaudeModels
)

type modelsMsg struct {
	seq    int // fetch this answers; only the latest one counts
	models []string
	err    error
}

type warmupDoneMsg struct{}

type chooserModel struct {
	cfg ChooserConfig

	phase           chooserPhase
	quit            bool
	backToTabs      bool
	done            bool
	installHarness  bool
	updateRequested bool
	loginRequested  bool
	logoutRequested bool
	returnToSummary bool

	width  int
	height int

	baseInput     textInput.Model
	vkInput       textInput.Model
	worktreeInput textInput.Model

	harnessIdx          int
	modelIdx            int
	models              []string
	modelManualSelected bool

	filterInput textInput.Model
	filtered    []int // indices into models
	loading     bool
	loadErr     string
	fetchSeq    int

	pickerRole string // Claude role the model picker is for; "" means the main model
	mainModel  string // main model to restore when the picker closes
	roleIdx    int
	roleErr    string

	summaryIdx          int
	summaryEditing      bool
	summaryEditAction   summaryAction
	summaryEditOriginal string
	confirmingLogout    bool
	logoutConfirmIdx    int
	logoutReturnPhase   chooserPhase

	message string
	warming bool // true while ignoring input after session ended

	plainLayout bool // conservative layout for terminals with flaky full-screen rendering
}

// RunChooser launches the interactive multi-phase chooser TUI. It walks the user
// through selecting a base URL, virtual key, harness, and model, then returns
// the collected selections. Returns ChooserResult with Quit=true if the user aborts.
func RunChooser(cfg ChooserConfig) (ChooserResult, error) {
	m := newChooserModel(cfg)
	input := cfg.Input
	if input == nil {
		input = os.Stdin
	}
	p := tea.NewProgram(
		m,
		tea.WithInput(input),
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
	if fm.backToTabs {
		return ChooserResult{BackToTabs: true}, nil
	}
	if fm.updateRequested {
		return ChooserResult{UpdateRequested: true}, nil
	}
	if fm.quit {
		return ChooserResult{Quit: true}, nil
	}
	return ChooserResult{
		InstallHarness:  fm.installHarness,
		LoginRequested:  fm.loginRequested,
		LogoutRequested: fm.logoutRequested,
		BaseURL:         strings.TrimSpace(fm.baseInput.Value()),
		VirtualKey:      strings.TrimSpace(fm.vkInput.Value()),
		Harness:         fm.currentHarness().ID,
		Model:           strings.TrimSpace(fm.currentModel()),
		Worktree:        strings.TrimSpace(fm.worktreeInput.Value()),
	}, nil
}

// newChooserModel initializes the chooser BubbleTea model with text inputs
// and pre-populates fields from the config. Skips completed phases when
// values are already provided.
func newChooserModel(cfg ChooserConfig) chooserModel {
	base := textInput.New()
	base.Placeholder = "http://localhost:8080"
	base.Prompt = ""
	base.SetValue(strings.TrimSpace(cfg.BaseURL))
	base.Focus()
	base.CharLimit = 512

	vk := textInput.New()
	vk.Placeholder = "optional (x-bf-vk)"
	vk.Prompt = ""
	vk.SetValue(strings.TrimSpace(cfg.VirtualKey))
	vk.Blur()
	vk.CharLimit = 512

	wt := textInput.New()
	wt.Placeholder = "optional worktree name"
	wt.Prompt = ""
	wt.SetValue(strings.TrimSpace(cfg.Worktree))
	wt.Blur()
	wt.CharLimit = 256

	filter := textInput.New()
	filter.Placeholder = "type to search models..."
	filter.Prompt = "> "
	filter.Blur()
	filter.CharLimit = 128

	hIdx := 0
	for i, h := range cfg.Harnesses {
		if h.ID == strings.TrimSpace(cfg.Harness) {
			hIdx = i
			break
		}
	}

	m := chooserModel{
		cfg:           cfg,
		phase:         phaseBaseURL,
		baseInput:     base,
		vkInput:       vk,
		worktreeInput: wt,
		harnessIdx:    hIdx,
		filterInput:   filter,
		message:       strings.TrimSpace(cfg.Message),
		plainLayout:   prefersPlainChooserLayout(),
	}

	if strings.TrimSpace(cfg.BaseURL) != "" {
		m.phase = phaseHarness
		m.baseInput.Blur()
	}
	if strings.TrimSpace(cfg.Harness) != "" && strings.TrimSpace(cfg.Model) != "" && strings.TrimSpace(cfg.BaseURL) != "" {
		m.phase = phaseSummary
		m.models = []string{strings.TrimSpace(cfg.Model)}
		m.modelIdx = 0
	}

	if cfg.AfterSession {
		m.warming = true
	}

	return m
}

// Init implements tea.Model.
func (m chooserModel) Init() tea.Cmd {
	var cmds []tea.Cmd
	if msg := strings.TrimSpace(m.message); msg != "" && m.cfg.Notify != nil {
		cmds = append(cmds, func() tea.Msg {
			m.cfg.Notify(msg, false)
			return nil
		})
	}
	if m.warming {
		cmds = append(cmds, tea.Tick(10*time.Millisecond, func(time.Time) tea.Msg {
			return warmupDoneMsg{}
		}))
	}
	return tea.Batch(cmds...)
}

func (m *chooserModel) notify(message string, isError bool) {
	message = strings.TrimSpace(message)
	if message == "" {
		return
	}
	if m.cfg.Notify != nil {
		m.cfg.Notify(message, isError)
		return
	}
	m.message = message
}

// currentHarness returns the currently selected harness option.
func (m chooserModel) currentHarness() HarnessOption {
	if len(m.cfg.Harnesses) == 0 {
		return HarnessOption{}
	}
	if m.harnessIdx < 0 {
		return m.cfg.Harnesses[0]
	}
	if m.harnessIdx >= len(m.cfg.Harnesses) {
		return m.cfg.Harnesses[len(m.cfg.Harnesses)-1]
	}
	return m.cfg.Harnesses[m.harnessIdx]
}

// currentModel returns the currently selected model name from the visible
// (possibly filtered) model list. Returns empty string if no model is selected.
func (m chooserModel) currentModel() string {
	visible := m.visibleModels()
	if len(visible) == 0 {
		return ""
	}
	if m.modelIdx < 0 || m.modelIdx >= len(visible) {
		return ""
	}
	return strings.TrimSpace(visible[m.modelIdx])
}

// openBrowser opens the given URL in the user's default browser.
func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.CommandContext(context.Background(), "open", url)
	case "windows":
		cmd = exec.CommandContext(context.Background(), "rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.CommandContext(context.Background(), "xdg-open", url)
	}
	_ = cmd.Start()
}

// fetchModelsCmd returns a tea.Cmd that asynchronously fetches available models
// from the Bifrost API and sends the result as a modelsMsg.
func (m *chooserModel) fetchModelsCmd() tea.Cmd {
	m.fetchSeq++
	seq := m.fetchSeq
	baseURL := strings.TrimSpace(m.baseInput.Value())
	vk := strings.TrimSpace(m.vkInput.Value())
	fetch := m.cfg.FetchModels
	return func() tea.Msg {
		if fetch == nil {
			return modelsMsg{seq: seq, err: fmt.Errorf("model fetcher is not configured")}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		models, err := fetch(ctx, baseURL, vk)
		return modelsMsg{seq: seq, models: models, err: err}
	}
}
