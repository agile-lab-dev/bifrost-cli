package worktree

import (
	"errors"
	"fmt"
)

// ErrInvalidName is a name git does not accept as a branch.
var ErrInvalidName = errors.New("not a valid branch name")

// UnfetchedBase is a base the flow could not fetch from origin. Local is the
// branch to create from instead.
type UnfetchedBase struct {
	Base  string
	Local string
	Err   error
}

// Error says which base failed to fetch, and why.
func (e *UnfetchedBase) Error() string {
	return fmt.Sprintf("could not fetch %s: %v", e.Base, e.Err)
}

// Unwrap gives the fetch error.
func (e *UnfetchedBase) Unwrap() error { return e.Err }

// Create walks the flow table's start half for a new worktree of name from
// base: exclude .worktrees/, fetch a remote base, run git worktree add and
// copy the .worktreeinclude files. It returns the directory the agent runs
// in. When the fetch of base fails it returns an UnfetchedBase naming the
// local branch to use instead, and creates nothing. An empty base means the
// flow decides: a branch that exists, here or on origin, checks out, and a new
// branch forks from the default base.
func (f *Flow) Create(name, base string) (string, error) {
	if err := checkName(name); err != nil {
		return "", err
	}
	path, err := Path(name)
	if err != nil {
		return "", err
	}
	known := base == "" && hasBranch(name)
	if base == "" && !known {
		base = DefaultBase()
		if base == "" {
			return "", fmt.Errorf("no base branch for a new worktree of %q", name)
		}
	}
	local := ""
	var stepErr, fetchErr error
	route, err := f.Walk("ignored", func(step Step) (string, bool) {
		switch step.Name {
		case "ignored":
			if Ignored(".worktrees/") {
				return "yes", true
			}
			return "no", true
		case "exclude":
			if err := Exclude(); err != nil {
				stepErr = err
				return "fails", true
			}
			return "ok", true
		case "remote":
			if RemoteRefExists(base) {
				return "yes", true
			}
			return "no", true
		case "fetch":
			if fetchErr = Fetch(base); fetchErr != nil {
				local = LocalBase(base)
				return "fails", true
			}
			return "ok", true
		case "local":
			return "ok", true // the local base is selected
		case "base":
			return "", false // the user chooses again on the Base screen
		case "reuse":
			if known {
				return "yes", true
			}
			return "no", true
		case "checkout":
			if err := ReuseWorktree(name, path); err != nil {
				stepErr = err
				return "fails", true
			}
			return "ok", true
		case "create":
			if err := CreateWorktree(name, path, base); err != nil {
				stepErr = err
				return "fails", true
			}
			return "ok", true
		case "copy":
			if err := CopyIncluded(path); err != nil {
				stepErr = err
				return "fails", true
			}
			return "ok", true
		case "agent":
			return "", false // the agent runs after the flow: the caller takes over
		}
		return "", false
	})
	if err != nil {
		return "", err
	}
	if route.End == "base" {
		return "", &UnfetchedBase{Base: base, Local: local, Err: fetchErr}
	}
	if stepErr != nil {
		return "", stepErr
	}
	if route.End != "agent" {
		return "", errors.New("the flow did not reach the agent step")
	}
	return path, nil
}
