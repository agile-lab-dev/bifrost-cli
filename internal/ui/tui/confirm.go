package tui

import (
	"fmt"
	"io"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// confirmModel is a prompt shown outside the chooser.
type confirmModel struct {
	kind     promptKind
	question string
	command  string
	idx      int
	yes      bool
	width    int
	height   int
}

// newConfirm returns the dialog of kind with its first answer highlighted.
func newConfirm(kind promptKind, question string) confirmModel {
	return confirmModel{kind: kind, question: question, idx: prompts()[kind].start}
}

// runConfirm runs a confirm dialog with the given model and returns the user's
// choice.
func runConfirm(m confirmModel, in io.Reader, out io.Writer) (bool, error) {
	opts := []tea.ProgramOption{
		tea.WithInput(in),
		tea.WithOutput(out),
	}
	// Only grab the controlling TTY when reading real stdin; injected streams
	// (tests, or the App's redirected streams) must not open /dev/tty.
	if in == os.Stdin {
		opts = append(opts, tea.WithInputTTY())
	}
	p := tea.NewProgram(m, opts...)
	final, err := p.Run()
	if err != nil {
		return false, err
	}
	fm, ok := final.(confirmModel)
	if !ok {
		return false, fmt.Errorf("unexpected model type from tui")
	}
	return fm.yes, nil
}

// RunConfirmInstall displays a yes/no confirmation dialog asking the user
// whether to install a missing harness. Returns true if the user confirms.
func RunConfirmInstall(harnessLabel, command string) (bool, error) {
	m := newConfirm(promptInstall, fmt.Sprintf("%s is not installed. Install now?", harnessLabel))
	m.command = command
	return runConfirm(m, os.Stdin, os.Stdout)
}

// RunConfirmUpdateIO displays the mandatory update prompt shown before the main
// chooser when a newer Bifrost CLI version is available. It renders using the
// provided streams instead of the global os.Stdin/os.Stdout, so the App can pass
// its injected streams and tests can drive the prompt without a real terminal.
func RunConfirmUpdateIO(version string, in io.Reader, out io.Writer) (bool, error) {
	question := fmt.Sprintf("Bifrost %s is available. Update now?", strings.TrimSpace(version))
	return runConfirm(newConfirm(promptUpdate, question), in, out)
}

// Init implements tea.Model.
func (m confirmModel) Init() tea.Cmd { return tea.ClearScreen }

// Update implements tea.Model. The keys are those of its prompt.
func (m confirmModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		s := msg.String()
		if s == "ctrl+c" {
			m.yes = false
			return m, tea.Quit
		}
		p := prompts()[m.kind]
		highlighted, picked := p.press(m.idx, s)
		if picked < 0 {
			m.idx = highlighted
			return m, nil
		}
		m.yes = p.answers[picked].accepts
		return m, tea.Quit
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	}
	return m, nil
}

// View implements tea.Model. It renders the dialog as the chooser renders its
// prompts: a centered popup, with the keys at the bottom of the screen.
func (m confirmModel) View() string {
	st := newChooserStyles()
	p := prompts()[m.kind]
	w := m.width
	if w == 0 {
		w = 80
	}
	h := m.height
	if h == 0 {
		h = 24
	}

	text := m.question
	if m.command != "" {
		text += "\ncommand: " + m.command
	}
	popup := renderChooserPopup(p.title, text+"\n\n"+p.buttons(m.idx, st.accent, st.label), w)
	block := centerLine(st.accent.Render("Bifrost CLI"), w) + "\n\n" + centerBlockLeft(popup, w)
	footer := st.hint.Render(p.hint)
	if lipgloss.Width(footer) > w {
		footer = wrapFooter(footer, w)
	} else {
		footer = centerLine(footer, w)
	}

	free := h - lipgloss.Height(block) - lipgloss.Height(footer)
	topPad := max(free/2, 0)
	return strings.Repeat("\n", topPad) + block + strings.Repeat("\n", max(free-topPad, 1)+1) + footer
}
