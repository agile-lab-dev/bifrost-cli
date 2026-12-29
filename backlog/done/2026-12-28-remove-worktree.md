# Remove worktree support

Prepares [#62](https://github.com/agile-lab-dev/bifrost-cli/issues/62), which makes worktrees a general capability
instead of a Claude Code one. This change only removes.

## Decision

`--worktree` is removed outright. Breaking change, no hint and no compatibility code.

## Acceptance criteria

- With a gateway configured, `bifrost run claude --worktree x` fails with `flag provided but not defined`.
  `bifrost launch --worktree x` fails the same way.
- `bifrost claude --worktree x` forwards `--worktree x` to Claude Code, like any flag Bifrost does not know.
- The launcher has no Worktree row and no `w` key.
- `git grep -i worktree` finds only history.
