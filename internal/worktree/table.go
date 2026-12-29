package worktree

// defaultTable is the approved flow, as written in the plan. The docs
// diagram is generated from it.
func defaultTable() Table {
	return Table{Steps: []Step{
		// Choose
		{
			Name: "ready", Kind: KindScreen, Title: "Ready screen",
			Keys: []Edge{{"w", "list"}, {"start", "there"}},
		},
		{
			Name: "list", Kind: KindScreen, Title: "Worktree list",
			Keys: []Edge{{"none or existing", "ready"}, {"create", "valid"}, {"delete", "confirm"}, {"esc", "ready"}},
		},
		{
			Name: "confirm", Kind: KindScreen, Title: "Delete the worktree?",
			Keys: []Edge{{"yes", "remove"}, {"no", "list"}},
		},
		{
			// Without --force: git refuses to lose uncommitted work.
			Name: "remove", Kind: KindAction, Title: "git worktree remove {path}",
			OK: "list", Fails: "list",
		},
		{
			Name: "name", Kind: KindScreen, Title: "Name",
			Keys: []Edge{{"enter", "valid"}, {"esc", "list"}},
		},
		{
			Name: "valid", Kind: KindQuery, Title: "git check-ref-format --branch {name}",
			Yes: "listed", No: "name",
		},
		{
			Name: "listed", Kind: KindQuery, Title: "Is {path} a worktree?",
			Yes: "ready", No: "known",
		},
		{
			// A branch that exists is checked out as it is: no base is asked.
			Name: "known", Kind: KindQuery, Title: "Is {name} already a local or origin branch?",
			Yes: "ready", No: "base",
		},
		{
			// The base of a new branch, the default preselected. The command
			// line answers it in advance.
			Name: "base", Kind: KindScreen, Title: "Base",
			Keys: []Edge{{"enter", "ready"}, {"esc", "list"}},
		},

		{
			// Start
			Name: "there", Kind: KindQuery, Title: "Is the chosen directory there?",
			Yes: "agent", No: "ignored",
		},
		{
			Name: "ignored", Kind: KindQuery, Title: "git check-ignore -q .worktrees/",
			Yes: "remote", No: "exclude",
		},
		{
			Name: "exclude", Kind: KindAction, Title: "Add .worktrees/ to .git/info/exclude",
			OK: "remote", Fails: "ready",
		},
		{
			// With no base chosen, a branch that exists, here or on origin,
			// checks out; otherwise a new branch is created from the base.
			Name: "reuse", Kind: KindQuery, Title: "No base chosen, and {name} a local or origin branch?",
			Yes: "checkout", No: "create",
		},
		{
			// A worktree of an existing branch: no new branch, no base.
			Name: "checkout", Kind: KindAction, Title: "git worktree add {name} {path}",
			OK: "copy", Fails: "ready",
		},
		{
			Name: "remote", Kind: KindQuery, Title: "git show-ref --verify --quiet refs/remotes/{base}",
			Yes: "fetch", No: "reuse",
		},
		{
			Name: "fetch", Kind: KindAction, Title: "git fetch origin {branch}",
			OK: "create", Fails: "local",
		},
		{
			Name: "local", Kind: KindAction, Title: "Select the local base",
			OK: "base", Fails: "ready",
		},
		{
			Name: "create", Kind: KindAction, Title: "git worktree add --no-track -b {name} {path} {base}",
			OK: "copy", Fails: "ready",
		},
		{
			Name: "copy", Kind: KindAction, Title: "Copy .worktreeinclude files",
			OK: "agent", Fails: "ready",
		},
		{
			Name: "agent", Kind: KindAction, Title: "Run the agent in the chosen directory",
			OK: "ready", Fails: "ready",
		},
	}}
}
