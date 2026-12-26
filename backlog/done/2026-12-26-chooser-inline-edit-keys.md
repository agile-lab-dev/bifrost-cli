# Type `q` and `y` while editing on the Ready screen

## Goal

Fix issue #24. While the URL or virtual key is edited in place, `q` must type the letter, not quit.
`y`/`Y` must type too when an update is pending.

## Current state

`updateKey` in `internal/ui/tui/chooser_update.go` computes `textPhase` from the phase alone.
Inline editing stays in `phaseSummary` with `summaryEditing` set, so the global `q` and update
handlers fire first. Reproduced by the `q quits while editing` and `y updates while editing` cases
in `chooser_update_test.go`, which pass today.

## Approach

Add `|| m.summaryEditing` to `textPhase`.

Rejected: a separate edit phase. It changes rendering and navigation for no extra behavior.

## Impact

| Component | Impact | Files |
|---|---|---|
| `ui/tui` | Global `q` and `y`/`Y` shortcuts are off during inline editing | `internal/ui/tui/chooser_update.go` |
| Tests | Replace the two cases that assert the bug | `internal/ui/tui/chooser_update_test.go` |

## Risks

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| Users who quit with `q` mid-edit must press `esc` first | Low | Low | `ctrl+c` still quits; the screen shows `esc: cancel` |

## Acceptance criteria

### AC-1: `q` types while editing
**Given** the URL or virtual key is being edited on the Ready screen
**When** the user presses `q`
**Then** `q` is appended to the field, editing continues, and the chooser does not quit

### AC-2: `y` types while editing with an update pending
**Given** an update is pending and the URL or virtual key is being edited
**When** the user presses `y` or `Y`
**Then** the letter is appended to the field and no update is requested

### AC-3: Shortcuts return after editing
**Given** an edit was ended with `enter` or `esc`
**When** the user presses `q`, or `y` with an update pending
**Then** the chooser quits, or requests the update

`ctrl+c` during an edit still quits.

## Tasks

- [x] T1: Replace the two bug-asserting cases with failing cases for AC-1 and AC-2 (URL and key), and add AC-3
- [x] T2: Add `m.summaryEditing` to `textPhase` (depends on T1), then run the tests

## Out of scope

`ctrl+b` during an edit, and any other chooser key handling.
