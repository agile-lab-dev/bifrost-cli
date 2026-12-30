package command

import (
	"flag"
	"fmt"
	"io"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/worktree"
)

// runFlags are the Bifrost flags of `bifrost run` before the agent arguments.
type runFlags struct {
	model      string
	skipVerify bool
	worktree   string
	base       string
}

// harnessUsage lists the Bifrost flags of a harness invocation, for usage lines.
const harnessUsage = "[--model MODEL] [--project-id ID|--project-name NAME] [--worktree NAME [--worktree-base BRANCH]] [--skip-verify] [-- agent arguments]"

// bindHarnessFlags adds every Bifrost flag of a harness invocation to fs.
func bindHarnessFlags(fs *flag.FlagSet, flags *runFlags, project *config.Project) {
	fs.StringVar(&flags.model, "model", flags.model, "model identifier")
	fs.BoolVar(&flags.skipVerify, "skip-verify", false, "skip binary and gateway preflight")
	fs.StringVar(&flags.worktree, "worktree", "", "start the agent in a new worktree named NAME, or reuse an existing one")
	fs.StringVar(&flags.base, "worktree-base", "", "branch the new worktree branches from")
	project.BindFlags(fs)
}

// checkWorktreeFlagsEarly parses the worktree flags of a harness invocation
// before the environment is resolved, so a bad flag fails before anything
// else does. args starts with the harness name.
func (r *Runner) checkWorktreeFlagsEarly(args []string) error {
	if len(args) < 2 {
		return nil
	}
	flags, err := harnessFlags(args[1:])
	if err != nil {
		return nil // the command reports its own parse errors
	}
	// Before the environment is resolved only the flags that need no git can
	// be checked: the name and the base need the repository.
	if flags.base != "" && flags.worktree == "" {
		return fmt.Errorf("--worktree-base requires --worktree")
	}
	return nil
}

// harnessFlags parses the Bifrost flags of a harness invocation, ignoring what
// comes after the separator. It prints nothing: the command reports errors.
func harnessFlags(args []string) (runFlags, error) {
	fs := flag.NewFlagSet("bifrost run", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var flags runFlags
	var project config.Project
	bindHarnessFlags(fs, &flags, &project)
	err := fs.Parse(args)
	return flags, err
}

// validateWorktreeFlags checks the two worktree flags before anything starts.
// exists reports whether the worktree already exists: --worktree-base belongs
// to a new worktree only.
func validateWorktreeFlags(name, base string, exists bool) error {
	if base != "" && name == "" {
		return fmt.Errorf("--worktree-base requires --worktree")
	}
	if name == "" {
		return nil
	}
	if base != "" && exists {
		return fmt.Errorf("--worktree-base applies to a new worktree only: %q already exists", name)
	}
	if !exists && !worktree.IsValidRefName(name) {
		return fmt.Errorf("invalid worktree name %q: worktree names are git branch names", name)
	}
	return nil
}
