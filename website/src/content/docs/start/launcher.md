---
title: Launcher
description: The interactive screen that configures and starts coding agents.
---

Run `bifrost` without a command. The launcher asks for the gateway URL, a credential, a coding agent and a model, then shows the Ready screen.

## Ready screen

**Start** is on top and highlighted. Below it are the coding agent's choices, the gateway's, and links and ways to quit.
Each row shows the key that runs it. The dot beside the gateway URL is green when the gateway accepts you, red when it
rejects you and orange when it cannot be reached.

## Flags, variables and contexts

The launcher starts from the same values as `bifrost <agent>`, except the gateway URL: see
[Precedence](/bifrost-cli/guides/contexts/#precedence). The Ready screen says when a value comes from a flag or a variable.
Editing it replaces the flag or variable until the launcher closes, and only the edit is saved. After `v` or `a`, exported
credentials are ignored: a stored SSO session still beats a stored key.

With `--context` or `BIFROST_CONTEXT`, changes go to that context, and the current context stays as it was.

The launcher refuses `--base-url` and ignores `BIFROST_BASE_URL`. Press `u` to change the URL; the change is saved.

## Ready screen keys

<!-- generated:launcher-keys -->
| Key | Action |
|---|---|
| `Enter` | Run the selected row |
| `u` | Edit the gateway URL |
| `v` | Edit the virtual key |
| `a` | Enterprise SSO sign-in or sign-out, when the gateway offers it |
| `h` | Change the coding agent |
| `m` | Change the model |
| `c` | Claude Code models per role |
| `w` | Choose a worktree |
| `p` | Choose a project |
| `d` | Open the gateway dashboard |
| `r` | Open these docs |
| `i` | Report an issue |
| `s` | Star the repository |
| `y` | Install an available update |
| `x` | Quit & Save |
| `q`, `Esc` | Highlight Quit & Discard; press again to quit without saving |
<!-- /generated -->

## Worktrees

Inside a git repository the Ready screen has a **Worktree** row and a `w` key.
The list shows every worktree git knows, wherever it is, and typing filters it.
Choose an existing worktree, or type a branch name and pick the row that creates
its worktree; a new branch also asks for its base. `Del` deletes a worktree
after you confirm. The worktree is created when
you start the agent, which starts there.
Outside a repository the row and the key are absent. See
[Worktrees](/bifrost-cli/guides/worktrees/) for the flow.

## Projects

The Ready screen has a **Project** row and a `p` key when the gateway offers Enterprise SSO, or when a flag or
[`.bifrost.yaml`](/bifrost-cli/guides/projects/#project-file) sets a project. The row says where the project comes from.

Type an ID or a name, then pick `Use ID` or `Use name`, or pick `none`. Projects cannot be listed yet. The gateway checks
the project first: when it refuses, the picker stays open with its message. A choice lasts until the launcher closes and
is never saved.

When the gateway refuses a project from a flag or the file, the launcher cannot tell that from a rejected credential: it
shows `rejected`. Press `p` to change the project.

## Gateway check

The launcher lists the gateway's models with your credential, or without one, when it opens and when you change the URL or
virtual key. When the gateway rejects that (HTTP 401 or 403, or a refused SSO refresh), you cannot choose an agent or model
or start one until you add a virtual key (`v`) or sign in (`a`). A gateway that needs no credential works without one.
When the check fails for another reason, the launcher warns and stays usable.

The launcher does not wait for this check, the agent versions or the update check. A spinner marks the gateway and version
values until they arrive; an update notice appears if there is one.
Press `Enter` on **Start** during the gateway check and the agent starts once the gateway answers, unless it rejects you.
Any other key cancels that start.

When a newer Bifrost version exists, the launcher says so and `y` installs it.

## Starting an agent

- **Start** refuses an
  [OpenCode older than 2.6.0](/bifrost-cli/guides/coding-agents/#opencode).
- Bifrost offers to install a missing agent with npm, also when you press Start for
  one that is no longer installed.
- The launcher also connects the agent to the gateway's MCP server: see
  [Coding agents](/bifrost-cli/guides/coding-agents/#launch-and-configure).
- When the agent exits, the launcher opens again.

## Saving changes

`Enter` confirms a choice and `Esc` cancels it. Confirmed choices are saved when you leave the launcher:

<!-- generated:launcher-exits -->
| Way out | Changes |
|---|---|
| Start a coding agent | Saved first |
| Choose a coding agent that is not installed | Saved first |
| Sign in with Enterprise SSO | Saved first |
| Sign out of Enterprise SSO | Saved first |
| Install an available update | Saved first |
| Quit & Save | Saved first |
| Quit & Discard, or `Ctrl+C` at any time | Dropped |
<!-- /generated -->

The Ready screen names the unsaved changes.

When a change cannot be saved, for example because the keyring is locked, nothing is started. The launcher opens again with
your changes and the error.

## Flags

<!-- generated:launcher-flags -->
| Flag | Effect |
|---|---|
| `--config PATH` | Path to config.json |
| `--no-resume` | Skip resume flow and open setup |
| `--project-id` | Bifrost Enterprise project ID (exclusive with --project-name) |
| `--project-name` | Bifrost Enterprise project name (exclusive with --project-id) |
| `--worktree NAME` | Start the agent in a worktree named NAME |
<!-- /generated -->

`--config` and `--no-resume` apply to the launcher only.
[`bifrost <agent>`](/bifrost-cli/guides/coding-agents/) refuses them before the
agent name and passes them to the agent after it.
