package command

import (
	"context"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/app"
	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/harness"
	bifrostruntime "github.com/maximhq/bifrost/cli/internal/runtime"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
	"github.com/zalando/go-keyring"
)

// The launcher and both direct forms give every agent the file's project.
func TestEveryFormGivesAnAgentTheFilesProject(t *testing.T) {
	want := config.Project{Name: "from-file"}
	for _, id := range harness.IDs() {
		for _, form := range [][]string{nil, {id}, {"run", id}} {
			t.Run(id+" "+strings.Join(form, " "), func(t *testing.T) {
				keyring.MockInit()
				f := newProjectRepository(t, "project-name: from-file\n")
				f.stub(t, id)
				if form == nil {
					f.runner.chooser = launchOnce(id)
				} else {
					form = append(form, "--model", "p/m")
				}

				runOK(t, f.runner, form...)

				if f.launched != want {
					t.Errorf("launched %+v, want %+v", f.launched, want)
				}
			})
		}
	}
}

// launchOnce is a chooser user that starts agent once, then quits.
func launchOnce(agent string) app.Chooser {
	launched := false
	return func(tui.ChooserConfig) (tui.ChooserResult, error) {
		if launched {
			return tui.ChooserResult{Exit: tui.ExitDiscard}, nil
		}
		launched = true
		model := "p/m"
		return tui.ChooserResult{Exit: tui.ExitLaunch, Edits: tui.Edits{Harness: &agent, Model: &model}}, nil
	}
}

// stub puts an agent that does nothing first on PATH.
func (f *projectRepository) stub(t *testing.T, id string) {
	t.Helper()
	agent, _ := harness.Get(id)
	name, script := agent.Binary, "#!/bin/sh\n"
	if runtime.GOOS == "windows" {
		name, script = name+".bat", "@echo off\r\n"
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// projectRepository is a launch fixture that starts in a subdirectory of a git
// repository whose .bifrost.yaml holds body. It records what reaches the agent
// and the gateway.
type projectRepository struct {
	*launchFixture
	launched config.Project
	sent     []string // project headers of the gateway requests, "" without one
}

func newProjectRepository(t *testing.T, body string) *projectRepository {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not on PATH")
	}
	repository := &projectRepository{launchFixture: newLaunchFixture(t)}
	root := t.TempDir()
	if out, err := exec.Command("git", "init", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	if err := os.WriteFile(filepath.Join(root, config.ProjectFileName), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	below := filepath.Join(root, "below")
	if err := os.Mkdir(below, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(below)
	repository.runner.HTTPClient = &http.Client{Transport: testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		repository.sent = append(repository.sent, request.Header.Get(config.ProjectIDHeader)+request.Header.Get(config.ProjectNameHeader))
		return jsonResponse(request, `{"data":[{"id":"p/m"}]}`), nil
	})}
	repository.runner.runSession = func(_ context.Context, _, _ io.Writer, spec bifrostruntime.LaunchSpec) error {
		repository.launched = spec.Project
		return nil
	}
	return repository
}

var directForms = [][]string{{"codex"}, {"run", "codex"}}

func TestDirectLaunchesUseTheProjectFile(t *testing.T) {
	for _, form := range directForms {
		t.Run(strings.Join(form, " "), func(t *testing.T) {
			f := newProjectRepository(t, "project-name: from-file\n")

			runOK(t, f.runner, form...)

			if f.launched != (config.Project{Name: "from-file"}) || len(f.sent) == 0 || f.sent[0] != "from-file" {
				t.Errorf("launched %+v, preflight sent %q", f.launched, f.sent)
			}
			if !strings.Contains(f.stderr.String(), "Project from-file from .bifrost.yaml\n") {
				t.Errorf("stderr = %q", f.stderr)
			}
		})
	}
}

func TestAProjectFlagBeatsTheProjectFile(t *testing.T) {
	for _, form := range append(directForms, []string{"--project-id", "flag", "codex"}) {
		t.Run(strings.Join(form, " "), func(t *testing.T) {
			f := newProjectRepository(t, "project-name: from-file\n")
			if form[0] != "--project-id" {
				form = append(form, "--project-id", "flag")
			}

			runOK(t, f.runner, form...)

			if f.launched != (config.Project{ID: "flag"}) || strings.Contains(f.stderr.String(), config.ProjectFileName) {
				t.Errorf("launched %+v, stderr %q", f.launched, f.stderr)
			}
		})
	}
}

func TestABrokenProjectFileStopsADirectLaunch(t *testing.T) {
	f := newProjectRepository(t, "project-name:\n")

	err := f.runner.Run(context.Background(), []string{"codex"})

	if err == nil || !strings.Contains(err.Error(), config.ProjectFileName) || len(f.sent) != 0 {
		t.Errorf("err = %v, sent %q", err, f.sent)
	}
}

func TestConfigureIgnoresTheProjectFile(t *testing.T) {
	const note = `pass --project-name 'from-file'`
	for _, test := range []struct {
		name  string
		args  []string
		noted bool
	}{
		{"codex without a flag", []string{"configure", "codex", "--model", "p/m"}, true},
		{"copilot without a flag", []string{"configure", "copilot", "--model", "p/m"}, true},
		{"codex with a flag", []string{"configure", "codex", "--model", "p/m", "--project-name", "flag"}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newProjectRepository(t, "project-name: from-file\n")

			// Copilot's configure needs its binary for the version check only.
			err := f.runner.Run(context.Background(), test.args)
			if test.args[1] == "codex" && err != nil {
				t.Fatal(err)
			}

			if noted := strings.Contains(f.stderr.String(), note); noted != test.noted {
				t.Errorf("noted = %v, stderr %q", noted, f.stderr)
			}
			home, homeErr := os.UserHomeDir()
			if homeErr != nil {
				t.Fatal(homeErr)
			}
			for _, file := range []string{".codex/config.toml", ".copilot/providers.json"} {
				body, _ := os.ReadFile(filepath.Join(home, file))
				if strings.Contains(string(body), "from-file") {
					t.Errorf("%s holds the file's project: %s", file, body)
				}
			}
		})
	}
}

func TestOtherCommandsIgnoreTheProjectFile(t *testing.T) {
	for _, args := range [][]string{
		{"chat", "p/m", "--message", "user:hi"},
		{"infer", "chat", "--body", `{"model":"p/m"}`},
		{"request", "GET", "/v1/models"},
	} {
		t.Run(args[0], func(t *testing.T) {
			f := newProjectRepository(t, "project-name: from-file\n")

			runOK(t, f.runner, args...)

			if len(f.sent) != 1 || f.sent[0] != "" {
				t.Errorf("project headers sent = %q", f.sent)
			}
		})
	}
}

// The value comes from a cloned repository, and the note is there to be pasted.
func TestTheConfigureNoteQuotesTheProjectForAShell(t *testing.T) {
	f := newProjectRepository(t, "project-name: \"$(id)'s\"\n")

	runOK(t, f.runner, "configure", "codex", "--model", "p/m")

	if want := `--project-name '$(id)'\''s'`; !strings.Contains(f.stderr.String(), want) {
		t.Errorf("stderr = %q, want %s", f.stderr, want)
	}
}
