package tui

import (
	"cmp"
	"errors"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/maximhq/bifrost/cli/internal/worktree"
)

// WorktreeOption is one worktree the chooser can start an agent in.
type WorktreeOption struct {
	Name    string // the branch name
	Path    string
	Main    bool // this is the main checkout
	Current bool // Bifrost runs in this checkout
	Pending bool // chosen, and created when the agent starts
}

// WorktreeAction is what the chooser asks the worktree flow to do. The
// worktree package decides the answer: the chooser only sends keys.
type WorktreeAction int

const (
	// WorktreeCheck asks whether name can be chosen: an existing branch or
	// worktree is, and a new branch opens the Base screen. Nothing is created
	// before the launch.
	WorktreeCheck WorktreeAction = iota
	// WorktreeList refreshes the worktrees the list screen shows.
	WorktreeList
	// WorktreeBases lists the branches a new worktree can branch from,
	// with the default first.
	WorktreeBases
	// WorktreeRemove deletes the worktree at Path, and keeps its branch.
	WorktreeRemove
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
	Path   string // the worktree to remove
}

// WorktreeFlow is the worktree package, reached through callbacks so the
// chooser never runs git itself (ADR-0009).
type WorktreeFlow struct {
	// List returns the worktrees git knows.
	List func() ([]WorktreeOption, error)
	// Known reports whether a worktree of name needs no base: the branch or
	// the worktree exists. Nil accepts every name.
	Known func(name string) (bool, error)
	// DefaultBase returns the branch to preselect on the Base screen.
	DefaultBase func() string
	// Bases returns the branches to offer on the Base screen, the default
	// first. Nil offers the default alone.
	Bases func() []string
	// Remove deletes the worktree at path, and fails rather than lose work.
	Remove func(path string) error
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
		m = m.open(phaseWorktreeList)
	case WorktreeScreenName:
		m.phase = phaseWorktreeName
		m.worktreeNameInput.SetValue(m.chosen.Worktree)
		m.worktreeNameInput.Focus()
	case WorktreeScreenBase:
		m = m.showBase(m.chosen.Worktree, cmp.Or(m.cfg.WorktreeFallback, m.chosen.WorktreeBase))
	}
	return m
}

// openWorktreeList opens the Worktree list.
func (m chooserModel) openWorktreeList() (chooserModel, tea.Cmd) {
	if !m.showsWorktreeRow() {
		return m, nil
	}
	m.returnTo = phaseSummary
	m = m.open(phaseWorktreeList).clearWorktreeBaseFilter()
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
	err     error
	listErr error // of the list read after a removal
	// needsBase says the name is a new branch: the Base screen asks what it
	// forks from.
	needsBase bool
}

// applyWorktrees shows the answer of a worktree flow action.
func (m chooserModel) applyWorktrees(msg worktreesMsg) (chooserModel, tea.Cmd) {
	switch msg.request.Action {
	case WorktreeList:
		if msg.err != nil {
			m.failure = msg.err.Error()
			return m, nil
		}
		return m.showWorktrees(msg.list), nil
	case WorktreeCheck:
		m.checking = false
		switch {
		case errors.Is(msg.err, worktree.ErrInvalidName):
			m.failure = msg.err.Error()
			m.phase = phaseWorktreeName
			m.worktreeNameInput.SetValue(msg.request.Name)
			m.worktreeNameInput.Focus()
		case msg.err != nil:
			m.failure = msg.err.Error()
			m.phase, m.returnTo = phaseSummary, phaseNone
		case msg.needsBase:
			return m.openBase(msg.request.Name)
		default:
			m.chosen.Worktree, m.chosen.WorktreeBase = msg.request.Name, ""
			m.phase, m.returnTo = phaseSummary, phaseNone
		}
		return m, nil
	case WorktreeBases:
		m.worktreeBases = msg.bases
		m.worktreeBaseIdx = m.baseIndex(m.baseWanted)
	case WorktreeRemove:
		return m.applyRemoval(msg)
	}
	return m, nil
}

// showWorktrees lists list, and the chosen worktree when it is still to be
// created.
func (m chooserModel) showWorktrees(list []WorktreeOption) chooserModel {
	m.worktrees = list
	if name := m.chosen.Worktree; name != "" && !slices.ContainsFunc(m.worktrees, func(o WorktreeOption) bool { return o.Name == name }) {
		m.worktrees = append(m.worktrees, WorktreeOption{Name: name, Pending: true})
	}
	m.worktreeIdx = m.worktreeIdxOf(m.chosen.Worktree)
	return m
}

// openBase opens the Base screen for the new branch name, on the default base,
// or on the one already chosen for that name.
func (m chooserModel) openBase(name string) (chooserModel, tea.Cmd) {
	wanted := ""
	if name == m.chosen.Worktree {
		wanted = m.chosen.WorktreeBase
	}
	return m.showBase(name, wanted), m.commands.worktrees(WorktreeRequest{Action: WorktreeBases})
}

// showBase shows the Base screen while its list is still to arrive, with base
// highlighted when there is one.
func (m chooserModel) showBase(name, base string) chooserModel {
	m.phase = phaseWorktreeBase
	m.worktreeNameInput.SetValue(name)
	m = m.clearWorktreeBaseFilter()
	m.baseWanted, m.worktreeBases = base, nil
	if base != "" {
		m.worktreeBases = []string{base}
	}
	return m
}

// checkWorktree asks whether name can be chosen. Keys wait for the answer, so
// it is asked once.
func (m chooserModel) checkWorktree(name string) (chooserModel, tea.Cmd) {
	m.checking, m.message, m.failure = true, "", ""
	return m, m.commands.worktrees(WorktreeRequest{Action: WorktreeCheck, Name: name})
}

// baseIndex returns the row of base in the shown bases, or the first row: the
// flow lists the default base first.
func (m chooserModel) baseIndex(base string) int {
	return max(0, slices.Index(m.baseMatches(), base))
}

// worktreeIdxOf returns the row of name in the shown worktrees, or the first
// row. No name is no row: a detached worktree has none either.
func (m chooserModel) worktreeIdxOf(name string) int {
	if name == "" {
		return 0
	}
	return max(0, slices.IndexFunc(m.worktreeMatches(), func(o WorktreeOption) bool { return o.Name == name }))
}

// worktreeBaseDraft is the base the user highlighted, or "" while the list
// has none.
func (m chooserModel) worktreeBaseDraft() string {
	bases := m.baseMatches()
	if m.worktreeBaseIdx >= 0 && m.worktreeBaseIdx < len(bases) {
		return bases[m.worktreeBaseIdx]
	}
	return ""
}

// updateWorktreeList handles a key in the Worktree list. Every other key
// filters the list; backspace deletes the last rune.
func (m chooserModel) updateWorktreeList(msg tea.KeyMsg) (chooserModel, tea.Cmd) {
	switch s := msg.String(); s {
	case "up":
		m.worktreeIdx = max(0, m.worktreeIdx-1)
		return m, nil
	case "down":
		m.worktreeIdx = max(0, min(m.worktreeRows()-1, m.worktreeIdx+1))
		return m, nil
	case "enter":
		list := m.worktreeMatches()
		if m.worktreeIdx < len(list) {
			if name := list[m.worktreeIdx].Name; name != m.chosen.Worktree {
				m.chosen.Worktree, m.chosen.WorktreeBase = name, ""
			}
			return m.worktreeStep("list", "none or existing"), nil
		}
		if name := m.createName(); name != "" {
			return m.checkWorktree(name)
		}
		return m, nil
	case "esc":
		if m.worktreeFilter.Value() != "" {
			return m.clearWorktreeFilter(), nil
		}
		return m.worktreeStep("list", "esc"), nil
	case "delete":
		return m.askRemoveWorktree(), nil
	}
	return m.filterWorktreeList(msg)
}

// createName is the branch the create row offers: the filter, unless a listed
// worktree has exactly that branch, or "" for no row.
func (m chooserModel) createName() string {
	name := strings.TrimSpace(m.worktreeFilter.Value())
	for _, item := range m.worktrees {
		if item.Name == name {
			return ""
		}
	}
	return name
}

// worktreeRows counts the rows of the list: the matches and the create row.
func (m chooserModel) worktreeRows() int {
	rows := len(m.worktreeMatches())
	if m.createName() != "" {
		rows++
	}
	return rows
}

// worktreeMatches returns the worktrees whose branch contains the filter.
func (m chooserModel) worktreeMatches() []WorktreeOption {
	out := make([]WorktreeOption, 0, len(m.worktrees))
	for _, item := range m.worktrees {
		if containsFold(item.Name, m.worktreeFilter.Value()) {
			out = append(out, item)
		}
	}
	return out
}

// containsFold reports whether name contains query, ignoring case and the
// spaces around query. Unlike the model filter it keeps punctuation, which
// tells branches apart.
func containsFold(name, query string) bool {
	return strings.Contains(strings.ToLower(name), strings.ToLower(strings.TrimSpace(query)))
}

// filterWorktreeList lets the filter input take the key, then recomputes the
// matches and the cursor.
func (m chooserModel) filterWorktreeList(msg tea.KeyMsg) (chooserModel, tea.Cmd) {
	var cmd tea.Cmd
	m.worktreeFilter, cmd = m.worktreeFilter.Update(msg)
	m.worktreeIdx = 0
	m.message, m.failure = "", ""
	return m, cmd
}

// clearWorktreeFilter drops the worktree filter and the cursor.
func (m chooserModel) clearWorktreeFilter() chooserModel {
	m.worktreeFilter.SetValue("")
	m.worktreeIdx = 0
	return m
}

// updateWorktreeName handles a key on the Name screen, where an invalid name
// is fixed. Enter continues as the create row does.
func (m chooserModel) updateWorktreeName(msg tea.KeyMsg) (chooserModel, tea.Cmd) {
	switch msg.String() {
	case "enter":
		name := strings.TrimSpace(m.worktreeNameInput.Value())
		if name == "" {
			return m, nil
		}
		return m.checkWorktree(name)
	case "esc":
		return m.openWorktreeList()
	}
	var cmd tea.Cmd
	m.worktreeNameInput, cmd = m.worktreeNameInput.Update(msg)
	return m, cmd
}

// updateWorktreeBase handles a key on the Base screen. Every other key
// filters the list; backspace deletes the last rune.
func (m chooserModel) updateWorktreeBase(msg tea.KeyMsg) (chooserModel, tea.Cmd) {
	switch s := msg.String(); s {
	case "up":
		m.worktreeBaseIdx = max(0, m.worktreeBaseIdx-1)
		return m, nil
	case "down":
		if len(m.baseMatches()) > 0 {
			m.worktreeBaseIdx = min(len(m.baseMatches())-1, m.worktreeBaseIdx+1)
		}
		return m, nil
	case "enter":
		base := m.worktreeBaseDraft()
		if base == "" {
			return m, nil
		}
		m.chosen.Worktree = strings.TrimSpace(m.worktreeNameInput.Value())
		m.chosen.WorktreeBase, m.message = base, ""
		return m.worktreeStep("base", "enter"), nil
	case "esc":
		if m.worktreeBaseFilter.Value() != "" {
			return m.clearWorktreeBaseFilter(), nil
		}
		return m.openWorktreeList() // the table: esc goes to the list
	}
	var cmd tea.Cmd
	m.worktreeBaseFilter, cmd = m.worktreeBaseFilter.Update(msg)
	m.worktreeBaseIdx = 0
	m.message, m.failure = "", ""
	return m, cmd
}

// baseMatches returns the bases that contain the filter.
func (m chooserModel) baseMatches() []string {
	out := make([]string, 0, len(m.worktreeBases))
	for _, base := range m.worktreeBases {
		if containsFold(base, m.worktreeBaseFilter.Value()) {
			out = append(out, base)
		}
	}
	return out
}

// clearWorktreeBaseFilter drops the base filter and the cursor.
func (m chooserModel) clearWorktreeBaseFilter() chooserModel {
	m.worktreeBaseFilter.SetValue("")
	m.worktreeBaseIdx = 0
	return m
}
