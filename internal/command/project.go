package command

import (
	"fmt"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/resolve"
	"github.com/maximhq/bifrost/cli/internal/worktree"
)

// projectChoice resolves the project of the flags or of the project file of
// the checkout bifrost starts in.
func projectChoice(flags config.Project) (resolve.ProjectChoice, error) {
	return resolve.Project(flags, worktree.CheckoutRoot())
}

// launchProject is the project of a direct agent launch. It reports on stderr
// a project that the file selects.
func (r *Runner) launchProject(env *environment, flags config.Project) (config.Project, error) {
	choice, err := projectChoice(flags)
	if err != nil {
		return config.Project{}, err
	}
	for _, warning := range choice.Warnings {
		fmt.Fprintln(r.ErrOut, "warning: "+warning)
	}
	if choice.Source == config.ProjectFileName && !env.Quiet {
		_, value := choice.Project.Header()
		fmt.Fprintf(r.ErrOut, "Project %s from %s\n", value, choice.Source)
	}
	return choice.Project, nil
}

// noteIgnoredProjectFile says which flag saves the project of the project
// file, which configure does not read: it writes user-wide files.
func (r *Runner) noteIgnoredProjectFile() {
	choice, err := projectChoice(config.Project{})
	if err != nil {
		fmt.Fprintf(r.ErrOut, "note: configure ignores %s: %v\n", config.ProjectFileName, err)
		return
	}
	if choice.Source == "" {
		return
	}
	flagged, _ := resolve.Project(choice.Project, "") // Source is the flag to pass
	_, value := choice.Project.Header()
	// The value comes from a cloned repository: single quotes keep a shell from
	// expanding it when the flag is pasted.
	quoted := "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
	fmt.Fprintf(r.ErrOut, "note: configure ignores %s; to save its project, pass %s %s\n", config.ProjectFileName, flagged.Source, quoted)
}
