package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
)

// repositoryFixture is a launcher in a git repository whose .bifrost.yaml holds
// body. git is looked up before the fixture clears PATH, and stays on it.
func repositoryFixture(t *testing.T, body string, opts Options) *runFixture {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not on PATH")
	}
	root := t.TempDir()
	if out, err := exec.Command(git, "init", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	if err := os.WriteFile(filepath.Join(root, config.ProjectFileName), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	f := newRunFixture(t, opts)
	t.Setenv("PATH", f.bin+string(os.PathListSeparator)+filepath.Dir(git))
	f.writeConfig(`{"base_url":"https://home.example"}`)
	return f
}

func projectFixture(t *testing.T, opts Options) *runFixture {
	t.Helper()
	return repositoryFixture(t, "project-id: from-file\n", opts)
}

// chooseProject starts the agent after picking project in the chooser.
func chooseProject(project config.Project) chooserStep {
	return func(tui.ChooserConfig) (tui.ChooserResult, error) {
		harness, model := "codex", "p/m"
		return tui.ChooserResult{Exit: tui.ExitLaunch, Edits: tui.Edits{Harness: &harness, Model: &model, Project: &project}}, nil
	}
}

func TestLauncherPrefillsTheProjectOfTheFile(t *testing.T) {
	f := projectFixture(t, Options{})
	f.choosers = []chooserStep{pick(choice{harness: "codex", model: "p/m"})}

	f.run()

	cfg := f.configs[0]
	if cfg.Saved.Project != (config.Project{ID: "from-file"}) || cfg.Sources.Project != config.ProjectFileName || !cfg.ProjectConfigured {
		t.Errorf("project = %+v from %q", cfg.Saved.Project, cfg.Sources.Project)
	}
	if len(f.specs) != 1 || f.specs[0].Project.ID != "from-file" {
		t.Errorf("specs = %+v", f.specs)
	}
	if slices.ContainsFunc(f.projects, func(got string) bool { return got != "home.example from-file" }) {
		t.Errorf("projects = %q", f.projects)
	}
}

// A choice replaces the flag or the file until the launcher closes.
func TestAChosenProjectLastsUntilTheLauncherCloses(t *testing.T) {
	for name, chosen := range map[string]config.Project{"another": {ID: "picked"}, "none": {}} {
		t.Run(name, func(t *testing.T) {
			f := projectFixture(t, Options{Project: config.Project{ID: "flag"}})
			f.choosers = []chooserStep{chooseProject(chosen), pick(choice{})}

			f.run()

			if len(f.specs) != 2 || f.specs[0].Project != chosen || f.specs[1].Project != chosen {
				t.Errorf("specs = %+v", f.specs)
			}
			next := f.configs[1]
			if next.Saved.Project != chosen || next.Sources.Project != "" || !next.ProjectConfigured {
				t.Errorf("next chooser: %+v from %q", next.Saved.Project, next.Sources.Project)
			}
			for _, path := range []string{f.statePath(), f.configPath()} {
				if body, _ := os.ReadFile(path); strings.Contains(string(body), "picked") {
					t.Errorf("%s holds the chosen project: %s", path, body)
				}
			}
		})
	}
}

func TestTheChooserChecksTheProjectItIsGiven(t *testing.T) {
	f := projectFixture(t, Options{})
	f.choosers = []chooserStep{func(cfg tui.ChooserConfig) (tui.ChooserResult, error) {
		f.projects = nil
		if _, err := cfg.FetchModels(context.Background(), cfg.Saved.BaseURL, "", config.Project{ID: "typed"}); err != nil {
			t.Error(err)
		}
		cfg.CheckGateway(context.Background(), cfg.Saved.BaseURL, "", config.Project{})
		return tui.ChooserResult{Exit: tui.ExitDiscard}, nil
	}}

	f.run()

	if !slices.Equal(f.projects, []string{"home.example typed", "home.example "}) {
		t.Errorf("projects = %q", f.projects)
	}
}

func TestLauncherRefusesABrokenProjectFile(t *testing.T) {
	f := repositoryFixture(t, "project-id:\n", Options{})

	err := f.app.Run(context.Background())

	if err == nil || !strings.Contains(err.Error(), config.ProjectFileName) || len(f.configs) != 0 {
		t.Errorf("Run() = %v, choosers %d", err, len(f.configs))
	}
}
