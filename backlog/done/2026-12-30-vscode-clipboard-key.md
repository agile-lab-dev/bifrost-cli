# Put the virtual key on the clipboard for `configure vscode`

## Goal

Issue #78. `configure vscode` already writes no credential, but the user must find and paste a virtual key by hand.
When a key is needed, copy it to the clipboard and bring VS Code to the front.

Done: in an interactive terminal with a virtual key, the user only runs the VS Code steps and pastes.

## Current state

- `reportVSCode` (`internal/command/vscode.go`) prints the key steps when the secret reference is new or the gateway
  changed. With no virtual key it prints the keys page, and opens it on a new reference.
- VS Code 1.151.1 has no credential command for custom endpoints. No `code` flag or `vscode://` link that opens the
  key prompt was found in the installed bundle.
- `github.com/atotto/clipboard` is already an indirect dependency.
- `browserauth.Client.Open` hands any URL to the platform opener.

## Approach

When the key steps are printed, stdin is a terminal and a virtual key is available:

1. Copy the key to the clipboard, unless `--no-clipboard`.
2. Open `vscode://`, unless `--no-browser`.
3. Say "The virtual key is on your clipboard." only if the copy succeeded.

Both actions are best effort. A failure changes neither the exit code nor the printed steps.
Without a virtual key, behaviour is unchanged.

Rejected:

- VS Code extension or local proxy: large.
- Helper extension calling `lm.migrateLanguageModelsProviderGroup`: undocumented internal command.

## Impact

| Component | Impact | Files |
|---|---|---|
| `command` | Copy, open, new `--no-clipboard` flag, wider meaning of `--no-browser` | `internal/command/vscode.go`, `root.go` |
| Dependencies | `atotto/clipboard` becomes direct | `go.mod` |
| Tests | New cases | `internal/command/vscode_test.go` |
| Docs | VS Code guide, secret exceptions, changelog | `website/src/content/docs/guides/vscode.md`, `docs/ARCHITECTURE.md`, `changelog.md` |

## Risks

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| Clipboard managers or Universal Clipboard keep or sync the key | Med | Med | Interactive only, `--no-clipboard`, document it |
| The user's clipboard content is overwritten | High | Low | Only when a key is needed, and the CLI says so |
| `vscode://` does not focus VS Code | Low | Low | Check by hand on macOS; Linux and Windows stay unverified |
| No clipboard tool on Linux | Med | Low | Print the steps as today |

## Acceptance criteria

### AC-1: Copy and focus
**Given** a terminal, a virtual key and no Bifrost entry
**When** `bifrost configure vscode` runs
**Then** the clipboard holds the key, `vscode://` is opened once, and the output says the key is on the clipboard
without containing the key.

### AC-2: Gateway changed
**Given** a Bifrost entry with a key reference that points at another gateway
**When** `configure vscode` runs in a terminal with a virtual key
**Then** AC-1 applies.

### AC-3: Nothing to paste
**Given** a Bifrost entry with a key reference for the same gateway
**When** `configure vscode` runs again
**Then** the clipboard is not written and nothing is opened.

### AC-4: Not interactive
**Given** stdin is not a terminal
**When** `configure vscode` needs a key
**Then** the clipboard is not written and `vscode://` is not opened.

### AC-5: SSO only
**Given** a terminal, an SSO session and no virtual key
**When** `configure vscode` runs
**Then** the clipboard is not written, and only the virtual keys page is opened, as today.

### AC-6: Opt out
**Given** a terminal and a virtual key
**When** `--no-clipboard` or `--no-browser` is passed
**Then** that action alone is skipped.

### AC-7: Failures
**Given** the copy or the open fails
**When** `configure vscode` runs
**Then** it exits 0 with the key steps, and does not claim a failed copy.

## Tasks

- [x] T1: check that `open vscode://` focuses VS Code. Checked on macOS: VS Code comes to the front. A new tab or prompt was not looked for.
- [x] T2: failing tests, then copy, open and the flag, with test seams for clipboard and terminal. AC-1 to AC-7.
- [x] T3: update the guide, `ARCHITECTURE.md` and changelog.

## Out of scope

- `unconfigure vscode` warnings.
- Clearing the clipboard afterwards.
- SSO without a virtual key.
