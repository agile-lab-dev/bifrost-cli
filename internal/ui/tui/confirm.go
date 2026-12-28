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
	header   string
	question string
	command  string
	idx      int
	yes      bool
	width    int
	height   int
}

// newConfirm returns the dialog of kind with its first answer highlighted.
func newConfirm(kind promptKind, header, question string) confirmModel {
	return confirmModel{kind: kind, header: header, question: question, idx: prompts()[kind].start}
}

// popup reports whether the dialog clears the screen and centers a box.
func (m confirmModel) popup() bool { return m.kind == promptUpdate }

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
func RunConfirmInstall(header, harnessLabel, command string) (bool, error) {
	m := newConfirm(promptInstall, header, fmt.Sprintf("%s is not installed. Install now?", harnessLabel))
	m.command = command
	return runConfirm(m, os.Stdin, os.Stdout)
}

// RunConfirmUpdateIO displays the mandatory update prompt shown before the main
// chooser when a newer Bifrost CLI version is available. It renders using the
// provided streams instead of the global os.Stdin/os.Stdout, so the App can pass
// its injected streams and tests can drive the prompt without a real terminal.
func RunConfirmUpdateIO(header, version string, in io.Reader, out io.Writer) (bool, error) {
	question := fmt.Sprintf("Bifrost %s is available. Update now?", strings.TrimSpace(version))
	return runConfirm(newConfirm(promptUpdate, header, question), in, out)
}

// Init implements tea.Model.
func (m confirmModel) Init() tea.Cmd {
	if m.popup() {
		return tea.ClearScreen
	}
	return nil
}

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

// View implements tea.Model. Renders the confirmation prompt with Yes/No buttons.
func (m confirmModel) View() string {
	selected := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("42"))
	normal := lipgloss.NewStyle().Foreground(lipgloss.Color("245"))

	p := prompts()[m.kind]
	buttons := p.buttons(m.idx, selected, normal)

	if m.popup() {
		return m.homeStyleView(p, buttons)
	}

	var b strings.Builder
	if m.header != "" {
		b.WriteString(m.header)
		b.WriteString("\n")
	}
	b.WriteString(m.question)
	b.WriteString("\n")
	if m.command != "" {
		b.WriteString("command: ")
		b.WriteString(m.command)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(buttons)
	b.WriteString("\n")
	b.WriteString(p.hint)
	return b.String()
}

// homeStyleView renders confirmation as a centered Home-screen popup.
func (m confirmModel) homeStyleView(p prompt, buttons string) string {
	w := m.width
	if w == 0 {
		w = 80
	}
	h := m.height
	if h == 0 {
		h = 24
	}

	accent := headingStyle()
	hint := lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	boxWidth := 64
	if w > 0 && w < boxWidth+8 {
		boxWidth = w - 8
	}
	// Only enforce the 36-column minimum when the terminal can actually fit it;
	// in narrow tmux panes clamp to the available width instead of overflowing.
	if w >= 44 && boxWidth < 36 {
		boxWidth = 36
	}
	if boxWidth < 1 {
		boxWidth = 1
	}
	box := lipgloss.NewStyle().
		Width(boxWidth).
		Padding(1, 2).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("240"))

	var content strings.Builder
	content.WriteString(accent.Render(p.title))
	content.WriteString("\n\n")
	content.WriteString(m.question)
	content.WriteString("\n\n")
	content.WriteString(buttons)
	content.WriteString("\n")
	content.WriteString(hint.Render(p.hint))

	popup := box.Render(content.String())
	block := centerBlock(accent.Render("Bifrost CLI")+"\n"+hint.Render("Home")+"\n\n"+popup, w)
	lines := strings.Count(block, "\n") + 1
	topPad := (h - lines) / 2
	if topPad < 0 {
		topPad = 0
	}

	var out strings.Builder
	out.WriteString(strings.Repeat("\n", topPad))
	out.WriteString(block)
	return out.String()
}
