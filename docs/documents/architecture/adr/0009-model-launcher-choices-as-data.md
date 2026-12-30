# ADR-0009: Model launcher choices as data

**Date**: 2026-12-28
**Status**: accepted
**Deciders**: Antonio Murgia

## Context

Review of the launcher found defects of the same few kinds:

- Esc said cancel but kept the highlighted agent or the typed worktree, because each popup changed the live value and had to restore it.
- Start deleted a virtual key that another command had stored, because an empty value meant both "unknown" and "clear it".
- `Update` opened the browser and wrote `state.json` inside the event loop.
- The chooser returned five booleans, of which at most one could be true.
- Quit dropped choices without saying so, except role models, which were already saved.

## Decision

The chooser turns the saved choices into an `Exit` and `Edits`, and stores nothing.

- **Drafts.** Inputs and cursors are drafts. Enter copies a draft to `chosen`. Esc closes the screen.
- **Edits.** `Edits` is the difference between `saved` and `chosen`. An unchanged field is nil, so only an edit can clear a stored value.
- **Exits.** Every exit saves the edits first, except discard. `exitRules` is the table, and the documentation is generated from it.
  Quitting is two Ready-screen rows, Quit & Save and Quit & Discard, with no prompt. `x` saves; `q` and Esc highlight discard, and discard when it is highlighted. Ctrl+C discards.
- **Failures.** When an edit cannot be stored in the keyring or `state.json`, the exit does not happen.
  The chooser opens again with the edits and the error. `config.json` only mirrors `state.json`, so failing to write it is a warning.
- **Effects.** The model holds `commands`, whose functions return a `tea.Cmd`. It keeps no plain callback.
- **Tables.** Choices, exits, prompts, text fields, Ready rows and Ready keys are data. One piece of code handles each table.

`depguard` keeps the Charm packages inside `internal/ui`, and `os/exec` and `net/http` out of it.

## Alternatives Considered

### Alternative 1: Check the source for effects and pointer receivers
- **Pros**: no change to the launcher.
- **Cons**: needs a call-graph analysis in a test and a list of known violations. It missed the `state.json` write, which went through a function field, and it does not see the cancel and key defects.
- **Why not**: it detects some mistakes instead of making them impossible.

### Alternative 2: Return effects as values and interpret them
- **Pros**: `Update` is pure, and effects can be compared in tests.
- **Cons**: another set of types and an interpreter for two effects.
- **Why not**: a `tea.Cmd` already does nothing until Bubble Tea runs it.

### Alternative 3: Save each choice when it is confirmed
- **Pros**: a killed terminal loses nothing.
- **Cons**: quit cannot discard, a changed URL signs out at once, and the writes return to the event loop.
- **Why not**: saving on exit gives one rule for every choice.

## Consequences

### Positive
- Cancel, unseen keys and contradictory results cannot go wrong per screen.
- The launcher opens links with the opener that sign-in uses, and reports a failure.

### Negative
- Role models are saved on exit, so a killed terminal loses them.
- Without a working keyring, the launcher does not start an agent after the virtual key is edited. It used to warn and use the key once.
- Leaving a first-run screen with Esc drops what was typed there.

### Risks
- Go cannot stop a new plain callback in a model. Review has to.
