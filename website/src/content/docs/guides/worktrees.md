---
title: Worktrees
description: Start a coding agent in a git worktree, from the launcher or the command line.
---

Bifrost starts every coding agent in a git worktree when you ask for one. It
never uses the agent's own worktree option, so every agent works the same way.
New worktrees go under `.worktrees/` in the main checkout, also when you run
Bifrost from another worktree.

## Files every worktree needs

A new worktree starts with the tracked files only. Commit a `.worktreeinclude`
file at the repository root to list what else every worktree needs:

```text
# .worktreeinclude
.env
local/
```

Each line is one file or directory path from the repository root. Wildcards are
not supported, and a path that does not exist is skipped silently.

Bifrost copies these files into every worktree it creates. Only files git
ignores are copied: a tracked file is already in the worktree. If a copy fails,
the worktree stays, and the next start reuses it as it is.

## In the launcher

The Ready screen has a **Worktree** row and a `w` key, inside a git repository.
The list shows every worktree git knows, wherever it is. Typing filters the
list; `Esc` clears the filter, or leaves the list when it is empty. Choose an
existing worktree to start there.

Typing a name no listed branch has adds a row that creates a worktree of that
branch. A branch that exists, locally or on `origin`, is checked out. For a new
branch the Base screen asks what it forks from: the default first, then the
other local and `origin` branches, filtered as you type. An invalid name opens
the Name screen with the reason. A name whose folder under `.worktrees/` holds
another branch (`feature-x` and `feature/x`) is an error.

The screens only record your choice. Bifrost creates the worktree when you start
the agent, so quitting or changing your mind first creates nothing. Until then
the list shows it as "created at start". When the
chosen base cannot be fetched at that point, the Base screen reopens with the
local branch preselected; choose it and start the agent again.

`Del` (`fn`+`Delete` on a Mac) on a worktree in the list asks before deleting
it, with **No** highlighted. It runs `git worktree remove` without `--force`, so
git keeps a worktree with modified or untracked files, or a locked one, and the
list shows why. A worktree that holds another worktree is kept too. Ignored files, such as those `.worktreeinclude` copies, are
deleted with the worktree. The branch is kept; commits on no branch, in a
detached worktree, may be lost. Neither the main checkout nor the one Bifrost
runs in can be deleted.

The chosen worktree lasts until the launcher closes. It is never saved.
Outside a git repository there is no Worktree row and no `w`.

## On the command line

```bash
bifrost run codex --worktree feature/x
bifrost run codex --worktree feature/x --worktree-base main
bifrost codex --worktree feature/x
```

`--worktree NAME` answers the Worktree screen in advance: an existing worktree
of that name is reused, and a new one is created when there is none. Without
`--worktree-base`, a new worktree forks from the default base, and the name of
an existing local or `origin` branch checks that branch out.
`--worktree-base BRANCH` chooses the base of a new worktree; it is an error
without `--worktree`, or for a worktree that already exists.

`bifrost codex --worktree x` is the same as `bifrost run codex --worktree x`.
To pass the flag to the agent itself, put it after `--`: `bifrost codex -- --worktree x`.

## The flow

<!-- generated:worktree-diagram -->
```mermaid
flowchart TD
    ready -->|w| list
    ready -->|start| there
    list -->|none or existing| ready
    list -->|create| valid
    list -->|delete| confirm
    list -->|esc| ready
    confirm -->|yes| remove
    confirm -->|no| list
    remove -->|ok| list
    name -->|enter| valid
    name -->|esc| list
    valid -->|yes| listed
    valid -->|no| name
    listed -->|yes| ready
    listed -->|no| known
    known -->|yes| ready
    known -->|no| base
    base -->|enter| ready
    base -->|esc| list
    there -->|yes| agent
    there -->|no| ignored
    ignored -->|yes| remote
    ignored -->|no| exclude
    exclude -->|ok| remote
    reuse -->|yes| checkout
    reuse -->|no| create
    checkout -->|ok| copy
    remote -->|yes| fetch
    remote -->|no| reuse
    fetch -->|ok| create
    local -->|ok| base
    create -->|ok| copy
    copy -->|ok| agent
    agent -->|ok| ready
```
<!-- /generated -->

A failed removal stays on the list with the error. Any other failure returns to
Ready with the error.

## Rules

- On the command line, the gateway check runs before the flow, so a rejected
  credential creates nothing. With `--skip-verify` the gateway is not checked.
- A new worktree gets a new branch, forked from the base. The name of a branch
  that exists checks that branch out instead, in the launcher and on the
  command line. With `--worktree-base`, Bifrost always creates a new branch: a
  local branch of that name is an error, and a branch that only exists on
  `origin` is ignored.
- The default base is the first that exists of `origin/main`, `origin/master`,
  `origin/develop` and `origin/dev`, then the remote's default branch
  (`origin/HEAD`), else the alphabetically first `origin` branch. With no `origin` branches, it is the current branch. The chosen base
  is never remembered.
- When `origin/X` cannot be fetched, the pre-selected local base is `X`, or the
  current branch when there is no local `X`.
- Bifrost removes a worktree only when you confirm it, and never a branch.
