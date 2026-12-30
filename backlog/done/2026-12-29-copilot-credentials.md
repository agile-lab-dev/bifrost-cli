# GitHub Copilot CLI: keep credentials out of agent files

Issue [#71](https://github.com/agile-lab-dev/bifrost-cli/issues/71). Part of #40. Approved on 2026-12-29.

## Goal

`configure copilot` and `bifrost copilot` write no credential into a Copilot file. Copilot gets it at run time from
`bifrost`: the SSO token when there is a session, otherwise the virtual key.

**Done when:** no file Bifrost writes for Copilot, temporary or not, holds a credential, and `configure copilot` works
with an SSO session alone.

## Decisions taken with the user

- Virtual-key launches are covered too, not only `configure`.
- The run-time dependency on `bifrost` and the keyring is accepted, as for Pi. No plain-text opt-out.

## Current state

- `configure copilot` needs a virtual key and writes it to `providers.json` as `apiKey`.
- A launch with a virtual key writes `apiKey` to the temporary `providers.json`. With SSO it writes `apiKeyCommand`.
- Reusable: `auth print-token --allow-virtual-key`, `runtime.AuthCommand`, `runtime.BuildCommandString`, and
  `configureCommand` in `internal/command/configurehelper.go`, all in use for Pi or Claude.

Checked on Copilot CLI 1.0.129 (macOS, `-p` runs) with a fake gateway and a disposable home:

| Finding | Consequence |
|---|---|
| `apiKeyCommand` runs before every model request, and its output is sent as `Authorization: Bearer` | A rotated token is used in the same session |
| After a 401, Copilot runs the command again and retries | A rejected request can recover |
| `apiKey` is also sent as `Authorization: Bearer` | The gateway sees no difference for a virtual key |
| The command inherits Copilot's environment | `BIFROST_VIRTUAL_KEY` works without a keyring |
| An 8 s command works; a 35 s one never reached the gateway | A long keyring prompt can fail the request |
| On failure Copilot prints only `COPILOT_PROVIDER_API_KEY_COMMAND exited with status 1` | The user does not see `run 'bifrost auth login'`; document it |

## Approach

Always write `apiKeyCommand`, never `apiKey`. The command is
`bifrost --context=<id> --base-url=<url> auth print-token --allow-virtual-key`, rendered for the system shell.

- **Configure:** use the command from `configureCommand`, as Pi does. It is bound to the context, and `--base-url` other
  than the context's URL is refused.
- **Launch:** use the command for both credential types. Without any credential, write neither field, as today.
- **Registry:** a new `CredentialCommand` field marks Copilot, replacing its `TokenHelper`. Launch, credential loading and
  the generated docs read it. Pi's fields do not change.
- **Migration:** none needed. `configure` rebuilds the provider, so a rerun drops `apiKey`. The receipt format and
  per-entry restore (ADR-0006) stay.

Rejected:

- Keeping `auth print-token` without flags for SSO launches: two commands, and it depends on inherited variables.
- `COPILOT_PROVIDER_*` variables: one model only, and `configure` cannot set them.

## Impact

| Component | Impact | Files |
|---|---|---|
| `harness` | Entry takes a command instead of a key; new registry field; `SetCopilotTokenHelper` stays or goes with it | `internal/harness/copilot.go`, `harness.go` |
| `runtime` | One command for both credential types | `internal/runtime/runtime.go` |
| `command` | `configure` accepts SSO and loads its credential. **Breaking:** the configured file needs `bifrost` at run time; `--base-url` other than the context's is refused | `internal/command/copilot.go`, `configurehelper.go`, `root_commands.go` |
| Tests | Unit and subprocess suites | `internal/*/copilot_test.go`, `docs_test.go`, `scripts/testconfigure.py` |
| Docs | Generated tables, Copilot section, SSO guide, sources, architecture, changelog, new ADR-0013 | `website/`, `docs/`, `HARNESS_SOURCES.md`, `changelog.md` |

### Compatibility, accepted on 2026-12-29

1. A configured Copilot needs the `bifrost` binary at its saved path, and an unlocked keyring or `BIFROST_VIRTUAL_KEY`.
2. An existing setup keeps its plain-text key until the user reruns `configure copilot` or `unconfigure copilot`.
3. With both an SSO session and a virtual key, `configure copilot` now uses the session.

## Risks

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| The credential fails and Copilot hides the reason | Med | Med | The guide maps the message to `bifrost auth status` |
| The binary moves and the saved command breaks | Low | Med | Same limit as Claude and Pi; documented |
| The command string fails in a Windows shell | Med | Med | Existing quoting and its test; the docs keep saying unverified |
| Another Copilot version treats `apiKeyCommand` differently | Low | High | Record the tested version in `HARNESS_SOURCES.md` |

## Acceptance criteria

### AC-1: Configure with a virtual key
**Given** a virtual key and no SSO session
**When** `configure copilot --model openai/gpt-5` runs
**Then** the `bifrost` provider has `apiKeyCommand` with `--context=<id>` and `auth print-token --allow-virtual-key`, and
no `apiKey`. Neither native file nor the receipt contains the key.

### AC-2: Configure with SSO only
**Given** a stored SSO session for the context's URL and no virtual key
**When** the same command runs
**Then** it succeeds with the same entry, and no written file contains the token.

### AC-3: No credential
**Given** neither credential
**When** `configure copilot` runs
**Then** it fails naming `bifrost auth login` and `bifrost auth set-virtual-key`, and no file changes.

### AC-4: Another gateway
**Given** context `test` with a saved URL
**When** `configure copilot --base-url <other URL>` runs in it
**Then** it is refused, and no file changes.

### AC-5: Migration
**Given** a setup by the previous version, with `apiKey` in `providers.json` and its receipt
**When** `configure copilot` runs without `--force`
**Then** `apiKey` is gone, `apiKeyCommand` is present, and other providers and project headers are kept. A second run leaves
both files byte-identical.

### AC-6: Unconfigure
**Given** AC-5, or an old setup that was not reconfigured
**When** `unconfigure copilot` runs without `--force`
**Then** the original `bifrost` entry and `model` return, or are removed if there were none.

### AC-7: Launch
**Given** a virtual key, an SSO session, or both
**When** `bifrost copilot` runs
**Then** the temporary `providers.json` has `apiKeyCommand` with the launch's context and base URL, no `apiKey`, and
neither credential.

### AC-8: Launch without a credential
**Given** a gateway that needs no credential, and none set
**When** `bifrost copilot` runs
**Then** the `bifrost` provider has neither `apiKey` nor `apiKeyCommand`.

### AC-9: Launch on an ad hoc gateway
**Given** `--base-url` without a context, `BIFROST_VIRTUAL_KEY`, and another key stored in the default context
**When** `bifrost copilot` runs and the test executes the saved command
**Then** it prints the variable's key, not the stored one.

### AC-10: The configured command works
**Given** AC-1 with the key in `BIFROST_VIRTUAL_KEY`
**When** the test executes the saved `apiKeyCommand` through the system shell
**Then** it prints exactly the key.

## Tasks

Test first in each.

- [x] T1: branch from `main`; the entry and the launch use the command; registry field (AC-7, 8, 9)
- [x] T2: `configure copilot` with SSO or a key, credential loading, migration (depends on T1; AC-1 to AC-6)
- [x] T3: extend `scripts/testconfigure.py` (depends on T2; AC-5, 9, 10)
- [x] T4: docs, generated blocks, changelog, ADR-0013 (depends on T2; the ADR needs explicit approval)
- [ ] T5: by hand on a real gateway: a configured and a launched Copilot, with SSO and with a virtual key, including a
  tool call (depends on T2)

Only targeted tests run locally; CI runs the full gates.

## Out of scope

- Other agents (#66, #67, #69, #70).
- Secrets the user already had in their own `bifrost` provider, which the receipt keeps in order to restore them.
- Improving the error text that Copilot shows.
