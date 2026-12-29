# ADR-0011: Start coding agents in git worktrees

**Date**: 2026-12-29
**Status**: accepted
**Deciders**: Antonio Murgia

## Context

Each coding agent has its own worktree option, with its own flags and its own
idea of where a worktree lives. Bifrost used to pass the flag through, and the
agent did the rest. That tied Bifrost to the once-removed flag of each agent
and could not reuse a worktree, copy ignored files, or name the base branch.

## Decision

One worktree flow serves every agent. It is a table of steps in
`internal/worktree`: screens, yes/no queries and actions, each with its named
ways out. The launcher sends its keys through the table, `bifrost run` answers
it in advance, and the docs diagram is generated from it. The flow runs git
itself; Bifrost never uses any agent's own worktree option.

The launcher's screens only record the name and the base. The worktree is
created when the agent starts, after the gateway check, so leaving or changing
the choice creates nothing. A base that cannot be fetched is reported then, and
the Base screen reopens.

The chosen worktree lasts until the launcher closes and is never saved.

New worktrees go under `.worktrees/` in the main checkout, also when Bifrost
runs in a linked worktree, so that one is never nested in another.

The Worktree list can delete a worktree, after a confirmation, with
`git worktree remove` and never `--force`: git keeps one with modified or
untracked files. It happens at once, not at launch. Bifrost never removes a
branch.

In the launcher the flow is driven by typing: the Worktree list filters as the
user types, and a name that no listed branch has exactly can create a worktree on a branch of
that name. A branch that exists, locally or on `origin`, is checked out in the
new worktree; only a new branch asks for its base.

## Alternatives Considered

### Alternative 1: Pass each agent's own worktree option
- **Pros**: no git worktree code in Bifrost.
- **Cons**: one implementation per agent, and an agent's flag changes break it.
- **Why not**: removed with worktree support (issue 73), and it cannot share
  one flow between the launcher and the command line.

### Alternative 2: Shell out to a `git worktree` script and remember the base
- **Pros**: less code.
- **Cons**: a remembered base is state the plan says not to keep; a script is
  hard to test.
- **Why not**: the table is testable, and the base is chosen per launch.

## Consequences

### Positive
- Every coding agent starts in a new or existing worktree, from the launcher
  and the command line, the same way.
- Ignored files listed in `.worktreeinclude` are copied in; tracked files are
  already there.
- The flow table is the spec: a test fails when the docs diagram is stale.

### Negative
- Bifrost has its own git code to keep.
- Six steps are Go functions with a handwritten label, so those labels can
  still drift from the code.

### Risks
- `bifrost claude --worktree x` and `bifrost run claude --worktree x` do
  different things: after an agent alias, `--worktree` belongs to the agent.
  The docs say so.
- An agent can still edit the main checkout by absolute path.
