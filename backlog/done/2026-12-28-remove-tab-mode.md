# Remove tab mode

## Goal

Remove the `--tabs` multiplexer from code, tests and docs. Native passthrough becomes the only mode.

## Current state

`--tabs` runs `runtime.RunTabbed`: the `tabmgr_*`, `vtstream*`, `scrollback`, `sgr`, `tabkeys` and `notice` files in
`internal/runtime`, plus notice, input and tab-bar plumbing in `app` and `ui/tui`. It is the only user of
`github.com/maximhq/vt10x` and has known escape-sequence bugs that fail the weekly fuzz run.

## Approach

Delete it all and collapse the plumbing that only served it. Move what native launch still needs:

- `hostCursorResetSequence` to `runtime/pty.go`.
- `ErrUpdateRequested` to `app`, unexported. `ErrQuit` and `NewTabFunc` are removed; the loop calls the chooser directly.
- Tests of `relayTerminalInput` and the cursor reset to `runtime/pty_test.go`.
- `chooserValues` test helper to `app/run_test.go`.

Rejected: keeping the normalizer or scrollback for later use. Nothing native calls them.

## Impact

| Component | Impact | Files |
|---|---|---|
| CLI | **`--tabs` removed ** | `command/root.go`, help golden |
| Env | **`BIFROST_CLAUDE_CURSOR_TRACE` removed** | `envvar/envvar.go` |
| runtime | Tab files, tests, 27 testdata files deleted | `internal/runtime` |
| app, ui/tui | Tab plumbing removed (`Notify`, `Input`, `TabBarLine`, `ReservedRows`, `BackToTabs`, seed) | `internal/app`, `internal/ui/tui` |
| Dependencies, CI | `vt10x` dropped, five fuzz targets dropped | `go.mod`, `go.sum`, `fuzz.yml` |
| Docs | Tab section, limitation, fuzz and golden notes | `website/.../start/launcher.md`, `docs/ARCHITECTURE.md`, `CODING_GUIDELINES.md`, `changelog.md` |

## Risks

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| Removing `Notify` changes native messages  | High | Med | Show messages, with a test |
| A shared helper is deleted with a tab file | Low | Med | `check-full.sh` builds and runs `deadcode` on three OSes |

## Acceptance criteria

### AC-1: Flag
**Given** the new binary **When** `bifrost --tabs` or `bifrost launch --tabs` runs **Then** the result is an unknown-flag error, and `launch --help` does not list `-tabs`.

### AC-2: Native launcher unchanged
**Given** the launcher **When** an agent session ends **Then** the chooser returns; quit, update, SSO and install still pass their tests.

### AC-3: Messages
**Given** a session error **When** the chooser returns **Then** the message is shown.

### AC-4: No residue
**Given** the tree **When** searching outside `backlog/` and `changelog.md` **Then** no tab-mode reference or `vt10x` remains.

### AC-5: Gates
**Given** the change **When** `scripts/check-full.sh` and `scripts/check-docs.sh` run **Then** both pass.

## Tasks

- [x] T1: Update tests to the new behaviour (flag, messages, moved tests). AC-1, AC-3
- [x] T2: Remove the flag and the `app` and `ui/tui` plumbing. AC-1, AC-2, AC-3
- [x] T3: Delete the runtime tab code, testdata, `vt10x`, cursor trace and fuzz targets (after T2). AC-4
- [x] T4: Update docs, generated blocks, golden, changelog and ADR-0008. AC-4, AC-5
- [x] T5: Run the gates, then review the diff. AC-5

## Decisions (2026-12-28)

1. `--tabs` is removed and fails as an unknown flag. No backward compatibility.
2. Chooser messages are shown in native mode (`[fix]` changelog line and test).
3. Record ADR-0008.

## Out of scope

History in `backlog/done/` and old changelog lines.
