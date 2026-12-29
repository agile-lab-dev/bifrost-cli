# Issue 62: start any agent in a git worktree

**Done when:** every coding agent can start in a new or existing worktree, from the launcher and the command line,
without Bifrost using any agent's own worktree option.

## The flow is the spec

This Go table is what runs. The diagram in the docs is generated from it, and a test fails when the diagram is stale.
The diagram leaves out the `fails("ready")` arrows; its caption says "any other failure returns to Ready with the error".

```go
// Choose
screen("ready", "Ready screen", on("w", "list"), on("start", "there")),
screen("list", "Worktree list", on("none or existing", "ready"), on("new", "name"), on("esc", "ready")),
screen("name", "Name", on("enter", "valid"), on("esc", "list")),
query("valid", git("check-ref-format refs/heads/{name}"), yes("listed"), no("name")),
query("listed", call("Is {path} a worktree?", isWorktree), yes("ready"), no("known")),
query("known", git("show-ref --verify --quiet refs/heads/{name}"), yes("name"), no("base")),
screen("base", "Base", on("enter", "ready"), on("esc", "name")),

// Start
query("there", call("Is the chosen directory there?", isThere), yes("agent"), no("ignored")),
query("ignored", git("check-ignore -q .worktrees/"), yes("remote"), no("exclude")),
action("exclude", call("Add .worktrees/ to .git/info/exclude", exclude), ok("remote"), fails("ready")),
query("remote", git("show-ref --verify --quiet refs/remotes/{base}"), yes("fetch"), no("create")),
action("fetch", git("fetch origin {baseBranch}"), ok("create"), fails("local")),
action("local", call("Select the local base", selectLocalBase), ok("base"), fails("ready")),
action("create", git("worktree add --no-track -b {name} {path} {base}"), ok("copy"), fails("ready")),
action("copy", call("Copy .worktreeinclude files", copyIncluded), ok("agent"), fails("ready")),
action("agent", call("Run the agent in the chosen directory", runAgent), ok("ready"), fails("ready")),
```

## Rules the flow cannot show

- `bifrost run codex --worktree NAME [--worktree-base BRANCH]` answers the screens in advance. Reaching a screen with no answer left is an error.
- `bifrost --worktree NAME codex` does the same. After an agent alias, `--worktree` still belongs to the agent.
- `--worktree-base` without `--worktree`, or for a worktree that already exists, is an error before anything starts.
- A new worktree always gets a new branch. An invalid name, or the name of an existing branch, is refused with the reason: the Name screen stays open, and the command line fails.
- On the command line, the gateway check runs before the flow, so a rejected credential creates nothing.
- The default base is the first that exists of `origin/main`, `origin/master`, `origin/develop` and `origin/dev`, then the alphabetically first `origin` branch. With no `origin` branches, it is the current branch. The chosen base is never remembered.
- When `origin/X` cannot be fetched, the pre-selected local base is `X`, or the current branch when there is no local `X`.
- The list shows every worktree git knows, wherever it is. Outside a git repository there is no Worktree row and no `w`.
- The selected worktree lasts until the launcher closes and is never saved.
- `.worktreeinclude` copies only files that git ignores. If a copy fails, the worktree stays and the next start reuses it as it is.
- Bifrost never removes a worktree or a branch.

## Tasks, in order (test first)

1. `internal/worktree`: the table, engine, mermaid renderer and git functions. Tests run the flow in temporary git repositories and check that every route leads somewhere.
2. `runtime.LaunchSpec.Dir`: start the agent there, and read the project's Claude settings from there instead of the current directory.
3. `internal/command`: the two flags on `run`, and before an agent alias.
4. `internal/ui/tui`: the Worktree row, the `w` key and three screens that send their keys through the table. Git runs only in a `tea.Cmd` (ADR-0009).
5. `internal/app`: run the Start half, reopen the right screen on failure, and attach MCP in the worktree.
6. Docs: the generated diagram, launcher, coding agents, CLI reference, `ARCHITECTURE.md`, changelog and an ADR.

## Risks and limits

- Six steps are Go functions with a handwritten label, so those labels can still drift from the code.
- `bifrost claude --worktree x` and `bifrost run claude --worktree x` do different things. The docs must say so.
- An agent can still edit the main checkout by absolute path.
- Out of scope: removal, pull request checkouts, project setup commands, editor settings, bare repositories and remotes other than `origin`.
