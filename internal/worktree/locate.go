package worktree

import "fmt"

// Locate resolves a worktree name for the command line: it reports whether
// the worktree exists, and where it is, and creates a new one from base when
// it does not exist. It is the command-line counterpart of the flow's Choose
// half; Create walks the flow's Start half.
type Locate struct {
	// Existing reports whether a worktree named name exists, and where it is.
	Existing func(name string) (path string, exists bool, err error)
	// Create adds a new worktree named name from base and returns its path. It
	// walks the flow table's start half: exclude, fetch, create, copy.
	Create func(name, base string) (string, error)
	// Known reports whether name is already a branch, which needs no base.
	Known func(name string) (bool, error)
	// DefaultBase returns the branch a new worktree branches from, when the
	// user does not choose one.
	DefaultBase func() string
	// Bases returns the branches the user can choose from, the default first.
	Bases func() []string
}

// DefaultLocate is the real Locate: git worktree list and git worktree add.
func DefaultLocate() Locate {
	return Locate{
		Existing: func(name string) (string, bool, error) {
			list, err := List()
			if err != nil {
				return "", false, err
			}
			for _, item := range list {
				if item.Branch == name {
					return item.Path, true, nil
				}
			}
			if !IsValidRefName(name) {
				return "", false, nil // ".." would be the main checkout; Create rejects it
			}
			path, err := Path(name)
			if err != nil {
				return "", false, err
			}
			item, ok, err := worktreeAt(list, path)
			if err == nil && ok && item.Branch != "" { // detached: mid-rebase, say
				// Slashes become dashes, so two branches can share a folder.
				return "", false, fmt.Errorf("%s already holds the worktree of branch %q", path, item.Branch)
			}
			return path, ok, err
		},
		Known:       Known,
		DefaultBase: DefaultBase,
		Bases:       Bases,
		Create: func(name, base string) (string, error) {
			return NewFlow().Create(name, base)
		},
	}
}

// ResolveWorktree returns the path of the worktree named name, creating it
// from base when it does not exist.
func (l Locate) ResolveWorktree(name, base string) (path string, exists bool, err error) {
	path, exists, err = l.Existing(name)
	if err != nil || exists {
		return path, exists, err
	}
	path, err = l.Create(name, base)
	return path, false, err
}
