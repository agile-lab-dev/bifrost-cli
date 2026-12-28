---
title: Launcher
description: The interactive screen that configures and starts coding agents.
---

Run `bifrost` without a command. The launcher asks for the gateway URL, a credential, a coding agent and a model, then shows the Ready screen.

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
| `w` | Set a worktree, when the agent supports it |
| `d` | Open the gateway dashboard |
| `r` | Open these docs |
| `i` | Report an issue |
| `s` | Star the repository |
| `y` | Install an available update |
| `q`, `Esc` | Quit; asks first when there are unsaved changes |
<!-- /generated -->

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
| Quit, then Save | Saved first |
| Quit, then Discard, or `Ctrl+C` at any time | Dropped |
<!-- /generated -->

Quitting asks to save, discard or cancel only when there are unsaved changes. The worktree applies to the next launches
and is never saved.

When a change cannot be saved, for example because the keyring is locked, nothing is started. The launcher opens again with
your changes and the error.

## Flags

<!-- generated:launcher-flags -->
| Flag | Effect |
|---|---|
| `--config PATH` | Path to config.json |
| `--no-resume` | Skip resume flow and open setup |
| `--worktree NAME` | Create a git worktree for the session |
<!-- /generated -->
