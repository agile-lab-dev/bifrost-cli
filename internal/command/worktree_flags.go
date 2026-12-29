package command

import (
	"flag"
	"fmt"

	"github.com/maximhq/bifrost/cli/internal/worktree"
)

// runFlags are the Bifrost flags of `bifrost run` before the agent arguments.
type runFlags struct {
	model      string
	skipVerify bool
	worktree   string
	base       string
}

// parseRunFlags parses the run flags of an agent, without the agent name.
func parseRunFlags(r *Runner, args []string) error {
	fs := flag.NewFlagSet("bifrost run", flag.ContinueOnError)
	fs.SetOutput(r.ErrOut)
	var flags runFlags
	bindRunFlags(fs, &flags)
	return fs.Parse(args)
}

// bindRunFlags adds the run flags to fs.
func bindRunFlags(fs *flag.FlagSet, flags *runFlags) {
	fs.StringVar(&flags.model, "model", "", "model identifier")
	fs.BoolVar(&flags.skipVerify, "skip-verify", false, "skip binary and gateway preflight")
	fs.StringVar(&flags.worktree, "worktree", "", "start the agent in a new worktree named NAME, or reuse an existing one")
	fs.StringVar(&flags.base, "worktree-base", "", "branch the new worktree branches from")
}

// checkWorktreeFlagsEarly parses the worktree flags of a harness invocation
// before the environment is resolved, so a bad flag fails before anything
// else does. args starts with the harness name.
func (r *Runner) checkWorktreeFlagsEarly(args []string) error {
	if len(args) < 2 {
		return nil
	}
	fs, flags, err := r.harnessFlagSet(args[0], args[1:])
	if err != nil {
		return nil // the command reports its own parse errors
	}
	_ = fs
	// Before the environment is resolved only the flags that need no git can
	// be checked: the name and the base need the repository.
	if flags.base != "" && flags.worktree == "" {
		return fmt.Errorf("--worktree-base requires --worktree")
	}
	return nil
}

// harnessFlagSet parses the Bifrost flags of a harness invocation, ignoring
// what comes after the separator.
func (r *Runner) harnessFlagSet(agentID string, args []string) (*flag.FlagSet, runFlags, error) {
	fs := flag.NewFlagSet("bifrost run "+agentID, flag.ContinueOnError)
	fs.SetOutput(r.ErrOut)
	var flags runFlags
	bindRunFlags(fs, &flags)
	err := fs.Parse(args)
	return fs, flags, err
}

// validateWorktreeFlags checks the two worktree flags before anything starts.
// exists reports whether the worktree already exists: --worktree-base belongs
// to a new worktree only, and a new worktree always gets a new branch.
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
