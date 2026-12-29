---
title: Worktrees
description: Start a coding agent in a git worktree, from the launcher or the command line.
---

Bifrost starts every coding agent in a git worktree when you ask for one. It
never uses the agent's own worktree option, so every agent works the same way.

## Files every worktree needs

A new worktree starts with the tracked files only. Commit a `.worktreeinclude`
file at the repository root to list what else every worktree needs:

```text
# .worktreeinclude
.env
local/
```

Bifrost copies these files into every worktree it creates. Only files git
ignores are copied: a tracked file is already in the worktree. If a copy fails,
the worktree stays, and the next start reuses it as it is.

## In the launcher

The Ready screen has a **Worktree** row and a `w` key, inside a git repository.
The list shows every worktree git knows, wherever it is. Choose an existing one
to start there, or `n` to name a new one.

A new worktree always gets a new branch. An invalid name, or the name of an
existing branch, keeps the Name screen open with the reason.

The Base screen lists the branches the new worktree can branch from: the
default first, then the other local and `origin` branches. Move with up/down.

The chosen worktree lasts until the launcher closes. It is never saved.
Outside a git repository there is no Worktree row and no `w`.

## On the command line

```bash
bifrost run codex --worktree feature/x
bifrost run codex --worktree feature/x --worktree-base main
bifrost --worktree feature/x codex
```

`--worktree NAME` answers the Worktree screen in advance: an existing worktree
of that name is reused, and a new one is created when there is none.
`--worktree-base BRANCH` chooses the base of a new worktree; it is an error
without `--worktree`, or for a worktree that already exists.

After an agent alias, `--worktree` still belongs to the agent:
`bifrost --worktree x codex` starts codex in the worktree, while
`bifrost codex --worktree x` passes `--worktree x` to codex itself.

## The flow

<!-- generated:worktree-diagram -->
```mermaid
flowchart TD
    ready -->|w| list
    ready -->|start| there
    list -->|none or existing| ready
    list -->|new| name
    list -->|esc| ready
    name -->|enter| valid
    name -->|esc| list
    valid -->|yes| listed
    valid -->|no| name
    listed -->|yes| ready
    listed -->|no| known
    known -->|yes| name
    known -->|no| base
    base -->|enter| ready
    base -->|esc| name
    there -->|yes| agent
    there -->|no| ignored
    ignored -->|yes| remote
    ignored -->|no| exclude
    exclude -->|ok| remote
    remote -->|yes| fetch
    remote -->|no| create
    fetch -->|ok| create
    local -->|ok| base
    create -->|ok| copy
    copy -->|ok| agent
    agent -->|ok| ready
```
<!-- /generated -->

Any other failure returns to Ready with the error.

## Rules

- On the command line, the gateway check runs before the flow, so a rejected
  credential creates nothing.
- The default base is the first that exists of `origin/main`, `origin/master`,
  `origin/develop` and `origin/dev`, then the alphabetically first `origin`
  branch. With no `origin` branches, it is the current branch. The chosen base
  is never remembered.
- When `origin/X` cannot be fetched, the pre-selected local base is `X`, or the
  current branch when there is no local `X`.
- Bifrost never removes a worktree or a branch.
