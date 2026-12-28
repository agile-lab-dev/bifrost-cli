package tui

import (
	"context"
	"errors"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// commands are the only effects of the chooser. Each returns a tea.Cmd, so
// Update cannot run one: a command does nothing until Bubble Tea gets it.
type commands struct {
	// fetchModels answers with a modelsMsg that carries seq.
	fetchModels func(seq int, baseURL, virtualKey string) tea.Cmd
	// openURL answers with an openedMsg; name is what the user reads.
	openURL func(url, name string) tea.Cmd
	// checkGateway answers with a gatewayMsg that carries seq; nil when there is no check.
	checkGateway func(seq int, baseURL, virtualKey string) tea.Cmd
}

type modelsMsg struct {
	seq    int // fetch this answers; only the latest one counts
	models []string
	err    error
}

type openedMsg struct{ notice string }

type warmupDoneMsg struct{}

// newCommands wraps the callbacks of cfg.
func newCommands(cfg ChooserConfig) commands {
	fetch, open := cfg.FetchModels, cfg.OpenBrowser // not the whole config
	var check func(int, string, string) tea.Cmd
	if ask := cfg.CheckGateway; ask != nil {
		check = func(seq int, baseURL, virtualKey string) tea.Cmd {
			return func() tea.Msg {
				return gatewayMsg{seq: seq, gateway: ask(context.Background(), baseURL, virtualKey)}
			}
		}
	}
	return commands{
		checkGateway: check,
		fetchModels: func(seq int, baseURL, virtualKey string) tea.Cmd {
			return func() tea.Msg {
				if fetch == nil {
					return modelsMsg{seq: seq, err: errors.New("model fetcher is not configured")}
				}
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				models, err := fetch(ctx, baseURL, virtualKey)
				return modelsMsg{seq: seq, models: models, err: err}
			}
		},
		openURL: func(url, name string) tea.Cmd {
			return func() tea.Msg {
				err := errors.New("browser is not configured")
				if open != nil {
					err = open(url)
				}
				if err != nil {
					return openedMsg{"could not open " + name + ": " + err.Error()}
				}
				return openedMsg{"opened " + name}
			}
		},
	}
}
