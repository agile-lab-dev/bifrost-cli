package tui

import (
	"context"
	"errors"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/maximhq/bifrost/cli/internal/config"
)

// commands are the only effects of the chooser. Each returns a tea.Cmd, so
// Update cannot run one: a command does nothing until Bubble Tea gets it.
// Every func() tea.Msg in the package lives in this file, where each wrapper
// visibly calls what it asks; a test fails on one built anywhere else.
type commands struct {
	// fetchModels answers with a modelsMsg that carries seq.
	fetchModels func(seq int, baseURL, virtualKey string, project config.Project) tea.Cmd
	// openURL answers with an openedMsg; name is what the user reads.
	openURL func(url, name string) tea.Cmd
	// checkGateway answers with a gatewayMsg that carries seq; nil when there is no check.
	checkGateway func(seq int, baseURL, virtualKey string, project config.Project) tea.Cmd
	// worktrees asks the worktree flow to do request and answers with a
	// worktreesMsg. It returns a nil command without a flow.
	worktrees func(request WorktreeRequest) tea.Cmd
	// detectVersions answers with a versionsMsg; nil when there is nothing to ask.
	detectVersions tea.Cmd
	// awaitUpdate answers with an updateMsg; nil when there is nothing to ask.
	awaitUpdate tea.Cmd
}

type modelsMsg struct {
	seq     int            // fetch this answers; only the latest one counts
	project config.Project // the models were listed for it
	models  []string
	err     error
}

type openedMsg struct{ notice string }

type warmupDoneMsg struct{}

// newCommands wraps the callbacks of cfg.
func newCommands(cfg ChooserConfig) commands {
	fetch, open := cfg.FetchModels, cfg.OpenBrowser // not the whole config
	flow := cfg.Worktree
	var check func(int, string, string, config.Project) tea.Cmd
	if ask := cfg.CheckGateway; ask != nil {
		check = func(seq int, baseURL, virtualKey string, project config.Project) tea.Cmd {
			return func() tea.Msg {
				return gatewayMsg{seq: seq, gateway: ask(context.Background(), baseURL, virtualKey, project)}
			}
		}
	}
	var versions, update tea.Cmd
	if detect := cfg.DetectVersions; detect != nil {
		versions = func() tea.Msg { return versionsMsg{detect()} }
	}
	if await := cfg.AwaitUpdate; await != nil {
		update = func() tea.Msg { return updateMsg{await()} }
	}
	return commands{
		checkGateway:   check,
		detectVersions: versions,
		awaitUpdate:    update,
		worktrees: func(request WorktreeRequest) tea.Cmd {
			if flow == nil {
				return nil
			}
			return func() tea.Msg {
				msg := worktreesMsg{request: request}
				switch request.Action {
				case WorktreeList:
					if flow.List != nil {
						msg.list, msg.err = flow.List()
					}
				case WorktreeCheck:
					if flow.Known != nil {
						var known bool
						known, msg.err = flow.Known(request.Name)
						msg.needsBase = msg.err == nil && !known
					}
				case WorktreeBases:
					msg.bases = flow.bases()
				case WorktreeRemove:
					msg.err = errors.New("worktrees cannot be deleted here")
					if flow.Remove != nil {
						msg.err = flow.Remove(request.Path)
					}
					// Read again even after a failure: git can drop a worktree
					// and then fail to delete its directory.
					if flow.List != nil {
						msg.list, msg.listErr = flow.List()
					}
				}
				return msg
			}
		},
		fetchModels: func(seq int, baseURL, virtualKey string, project config.Project) tea.Cmd {
			return func() tea.Msg {
				if fetch == nil {
					return modelsMsg{seq: seq, err: errors.New("model fetcher is not configured")}
				}
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				models, err := fetch(ctx, baseURL, virtualKey, project)
				return modelsMsg{seq: seq, project: project, models: models, err: err}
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
