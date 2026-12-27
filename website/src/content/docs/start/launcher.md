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
| `q`, `Esc` | Quit |
<!-- /generated -->

## Flags

<!-- generated:launcher-flags -->
| Flag | Effect |
|---|---|
| `--config PATH` | Path to config.json |
| `--no-resume` | Skip resume flow and open setup |
| `--tabs` | Run harnesses in the Bifrost terminal multiplexer |
| `--worktree NAME` | Create a git worktree for the session |
<!-- /generated -->

## Tabs

`bifrost launch` uses native terminal passthrough by default. With `--tabs`, the multiplexer's virtual terminal can render some agent UI features differently. `Ctrl+B`, or `Ctrl+G` inside tmux, opens tab commands.
