package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/maximhq/bifrost/cli/internal/worktree"
)

// WorktreeOption is one worktree the chooser can start an agent in.
type WorktreeOption struct {
	Name    string // the branch name
	Path    string
	Current bool // this is the main checkout
}

// WorktreeAction is what the chooser asks the worktree flow to do. The
// worktree package decides the answer: the chooser only sends keys.
type WorktreeAction int

const (
	// WorktreeValidate asks whether name can be a new branch.
	WorktreeValidate WorktreeAction = iota
	// WorktreeCreate asks for the new worktree of name from base.
	WorktreeCreate
	// WorktreeList refreshes the worktrees the list screen shows.
	WorktreeList
	// WorktreeBases lists the branches a new worktree can branch from,
	// with the default first.
	WorktreeBases
)

// WorktreeScreen is the screen the chooser reopens on, after the flow fails
// from it.
type WorktreeScreen int

const (
	// WorktreeScreenNone reopens the Ready screen.
	WorktreeScreenNone WorktreeScreen = iota
	// WorktreeScreenList reopens the Worktree list.
	WorktreeScreenList
	// WorktreeScreenName reopens the Name screen.
	WorktreeScreenName
	// WorktreeScreenBase reopens the Base screen.
	WorktreeScreenBase
)

// WorktreeRequest is one action of the worktree flow.
type WorktreeRequest struct {
	Action WorktreeAction
	Name   string
	Base   string
}

// WorktreeFlow is the worktree package, reached through callbacks so the
// chooser never runs git itself (ADR-0009).
type WorktreeFlow struct {
	// Validate reports whether name is a valid branch name, or why not.
	Validate func(name string) error
	// List returns the worktrees git knows.
	List func() ([]WorktreeOption, error)
	// Create adds a worktree of name from base and returns its path.
	Create func(name, base string) (string, error)
	// DefaultBase returns the branch to preselect on the Base screen.
	DefaultBase func() string
	// Bases returns the branches to offer on the Base screen, the default
	// first. Nil offers the default alone.
	Bases func() []string
	// LocalBase returns the base to preselect when the base the user chose
	// cannot be fetched: the local counterpart of the remote branch. Nil
	// keeps the highlight where it was.
	LocalBase func(base string) string
}

// worktreeEdge returns the flow step the screen's table key leads to. The
// flow table decides where a worktree screen goes; the chooser only sends
// keys (ADR-0011).
func worktreeEdge(screen, key string) (string, bool) {
	step, ok := worktree.NewFlow().Step(screen)
	if !ok {
		return "", false
	}
	for _, edge := range step.Keys {
		if edge.Key == key {
			return edge.To, true
		}
	}
	return "", false
}

// worktreeStep follows the flow table from screen via key: it opens the phase
// that shows the step, and changes nothing when the table gives the screen no
// such way out. The Ready screen is left the way a popup leaves it; a
// worktree screen keeps the flow's return phase.
func (m chooserModel) worktreeStep(screen, key string) chooserModel {
	to, ok := worktreeEdge(screen, key)
	if !ok {
		return m
	}
	phase, ok := worktreePhase(to)
	if !ok {
		return m
	}
	if phase == phaseSummary {
		return m.step(phase)
	}
	m.phase = phase
	return m
}

// worktreePhase maps the flow step the chooser shows to the phase that shows
// it. The steps the flow answers through requests, like valid or known, have
// no phase.
func worktreePhase(step string) (chooserPhase, bool) {
	switch step {
	case "ready":
		return phaseSummary, true
	case "list":
		return phaseWorktreeList, true
	case "name":
		return phaseWorktreeName, true
	case "base":
		return phaseWorktreeBase, true
	}
	return phaseNone, false
}

// showsWorktreeRow reports whether the Ready screen has a Worktree row.
func (m chooserModel) showsWorktreeRow() bool { return m.cfg.Worktree != nil }

// worktreeSummary is the Worktree row's value: the chosen worktree, or none.
func (m chooserModel) worktreeSummary(chooserStyles) string {
	if name := strings.TrimSpace(m.chosen.Worktree); name != "" {
		return name
	}
	return "none"
}

// reopenWorktreeScreen opens the screen a failed worktree flow wants to reopen,
// with the choices made before the failure. The list and the bases arrive
// through the request Init sends.
func (m chooserModel) reopenWorktreeScreen(screen WorktreeScreen) chooserModel {
	m.returnTo = phaseSummary
	switch screen {
	case WorktreeScreenList:
		m.phase = phaseWorktreeList
		m.worktreeIdx = 0
	case WorktreeScreenName:
		m.phase = phaseWorktreeName
		m.worktreeNameInput.SetValue(m.chosen.Worktree)
		m.worktreeNameInput.Focus()
	case WorktreeScreenBase:
		m.phase = phaseWorktreeBase
		m.worktreeNameInput.SetValue(m.chosen.Worktree)
		if base := m.chosen.WorktreeBase; base != "" {
			m.worktreeBases = []string{base}
			m.worktreeBaseIdx = 0
		}
	}
	return m
}

// openWorktreeList opens the Worktree list.
func (m chooserModel) openWorktreeList() (chooserModel, tea.Cmd) {
	if !m.showsWorktreeRow() {
		return m, nil
	}
	m.returnTo = phaseSummary
	m.phase = phaseWorktreeList
	m.worktreeIdx = 0
	return m, m.commands.worktrees(WorktreeRequest{Action: WorktreeList})
}

// initialWorktreesCmd loads the data of the worktree screen the chooser opens
// on, when it reopens after a failed flow.
func (m chooserModel) initialWorktreesCmd() tea.Cmd {
	switch m.phase {
	case phaseWorktreeList:
		return m.commands.worktrees(WorktreeRequest{Action: WorktreeList})
	case phaseWorktreeBase:
		return m.commands.worktrees(WorktreeRequest{Action: WorktreeBases})
	}
	return nil
}

// bases returns the branches the Base screen offers, the default first.
func (f *WorktreeFlow) bases() []string {
	def := ""
	if f.DefaultBase != nil {
		def = f.DefaultBase()
	}
	if f.Bases == nil {
		if def == "" {
			return nil
		}
		return []string{def}
	}
	list := f.Bases()
	if def == "" {
		return list
	}
	out := []string{def}
	for _, base := range list {
		if base != "" && base != def {
			out = append(out, base)
		}
	}
	return out
}

// worktreesMsg is the answer of a worktree flow action.
type worktreesMsg struct {
	request WorktreeRequest
	list    []WorktreeOption
	bases   []string
	path    string
	err     error
}

// applyWorktrees shows the answer of a worktree flow action.
func (m chooserModel) applyWorktrees(msg worktreesMsg) (chooserModel, tea.Cmd) {
	switch msg.request.Action {
	case WorktreeList:
		if msg.err != nil {
			m.message = msg.err.Error()
			return m, nil
		}
		m.worktrees = msg.list
	case WorktreeCreate:
		if msg.err != nil {
			m.message = msg.err.Error()
			m.phase = phaseWorktreeBase
			// A base the flow could not fetch preselects its local
			// counterpart, so retrying needs no fetch.
			if flow := m.cfg.Worktree; flow != nil && flow.LocalBase != nil {
				m.worktreeBaseIdx = m.baseIndex(flow.LocalBase(msg.request.Base))
			}
			return m, nil
		}
		m.chosen.Worktree = msg.request.Name
		m.chosen.WorktreeBase = msg.request.Base
		m.phase = phaseSummary
		m.returnTo = phaseNone
		return m, nil
	case WorktreeValidate:
		if msg.err != nil {
			m.message = msg.err.Error()
			m.phase = phaseWorktreeName
			return m, nil
		}
		m.phase = phaseWorktreeBase
		return m, m.commands.worktrees(WorktreeRequest{Action: WorktreeBases})
	case WorktreeBases:
		m.worktreeBases = msg.bases
		m.worktreeBaseIdx = m.baseIndex(m.chosen.WorktreeBase)
	}
	return m, nil
}

// baseIndex returns the row of base in the offered bases, or the first row:
// the flow lists the default base first.
func (m chooserModel) baseIndex(base string) int {
	for i, offered := range m.worktreeBases {
		if offered == base {
			return i
		}
	}
	return 0
}

// worktreeBaseDraft is the base the user highlighted, or "" while the list
// has none.
func (m chooserModel) worktreeBaseDraft() string {
	if m.worktreeBaseIdx >= 0 && m.worktreeBaseIdx < len(m.worktreeBases) {
		return m.worktreeBases[m.worktreeBaseIdx]
	}
	return ""
}

// updateWorktreeList handles a key in the Worktree list.
func (m chooserModel) updateWorktreeList(s string) (chooserModel, tea.Cmd) {
	switch s {
	case "up", "k":
		m.worktreeIdx = max(0, m.worktreeIdx-1)
	case "down", "j":
		m.worktreeIdx = min(len(m.worktrees)-1, m.worktreeIdx+1)
	case "enter":
		if m.worktreeIdx < len(m.worktrees) {
			m.chosen.Worktree = m.worktrees[m.worktreeIdx].Name
		}
		return m.worktreeStep("list", "none or existing"), nil
	case "esc":
		return m.worktreeStep("list", "esc"), nil
	case "n":
		return m.openWorktreeName()
	}
	return m, nil
}

// openWorktreeName opens the Name screen with an empty draft.
func (m chooserModel) openWorktreeName() (chooserModel, tea.Cmd) {
	m.phase = phaseWorktreeName
	m.returnTo = phaseSummary
	m.worktreeNameInput.SetValue("")
	m.worktreeNameInput.Focus()
	return m, nil
}

// updateWorktreeName handles a key on the Name screen.
func (m chooserModel) updateWorktreeName(msg tea.KeyMsg) (chooserModel, tea.Cmd) {
	switch msg.String() {
	case "enter":
		name := strings.TrimSpace(m.worktreeNameInput.Value())
		if name == "" {
			return m, nil
		}
		return m, m.commands.worktrees(WorktreeRequest{Action: WorktreeValidate, Name: name})
	case "esc":
		return m.openWorktreeList()
	}
	var cmd tea.Cmd
	m.worktreeNameInput, cmd = m.worktreeNameInput.Update(msg)
	return m, cmd
}

// updateWorktreeBase handles a key on the Base screen.
func (m chooserModel) updateWorktreeBase(s string) (chooserModel, tea.Cmd) {
	switch s {
	case "up", "k":
		m.worktreeBaseIdx = max(0, m.worktreeBaseIdx-1)
	case "down", "j":
		if len(m.worktreeBases) > 0 {
			m.worktreeBaseIdx = min(len(m.worktreeBases)-1, m.worktreeBaseIdx+1)
		}
	case "enter":
		base := m.worktreeBaseDraft()
		if base == "" {
			return m, nil
		}
		name := strings.TrimSpace(m.worktreeNameInput.Value())
		return m, m.commands.worktrees(WorktreeRequest{Action: WorktreeCreate, Name: name, Base: base})
	case "esc":
		return m.worktreeStep("base", "esc"), nil
	}
	return m, nil
}
