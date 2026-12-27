# Support GitHub Copilot CLI

Issue: [#38](https://github.com/agile-lab-dev/bifrost-cli/issues/38). Base: `origin/main` at `c31c57d`.

## Goal

Launch Copilot CLI through the gateway with `bifrost copilot`, and configure it persistently with
`bifrost configure copilot`. Done when a gateway model answers in both cases without a GitHub login, and a
second `configure` changes nothing.

## Current state

Copilot CLI is not in the harness registry. `configure vscode` covers Copilot Chat only.

Checked on Copilot CLI 1.0.129 (macOS) with a local fake gateway and disposable homes:

| Unknown in the issue | Result |
|---|---|
| Provider mechanism | `providers.json` (`providers[]`, `models[]`) or `COPILOT_PROVIDER_*` variables. The file is in `COPILOT_HOME` (default `~/.copilot`); `COPILOT_PROVIDERS_CONFIG` names another one. |
| Precedence | The variables beat the default file. A file named by `COPILOT_PROVIDERS_CONFIG` beats the variables. |
| Own key, no GitHub login | Works. It needs a model: `--model bifrost/<gateway id>` or `model` in `settings.json`. IDs with a slash work. |
| Custom headers | Sent, from `providers[].headers`. |
| Rewrites its own files | `copilot config` rewrites `settings.json` and drops comments. Per its help, `/model` manages `providers.json`. Prompt runs left both unchanged. |
| Refreshing key | `apiKeyCommand` output is sent as `Authorization: Bearer`. The docs say it runs before each request. |
| Malformed `providers.json` | Copilot refuses to start. |

Not checked: a real gateway, a multi-turn tool call, a session with a GitHub login, Windows.

## Approach

**Launch.** Write a temporary owner-only providers file and pass it in `COPILOT_PROVIDERS_CONFIG`, plus
`--model bifrost/<id>`. The file is the user's `providers.json` with the `bifrost` provider added or replaced.
`COPILOT_HOME` is unchanged, so sessions, MCP servers and settings stay available.

- Provider: type `openai`, base URL `<gateway>/openai/v1`, default `completions` wire API, as for Pi.
- Models: every gateway chat model, with `maxPromptTokens` and `maxOutputTokens` when the gateway reports them.
- Vision and tool calls are declared for every model (**decided**), as for `configure vscode`.
- SSO: `apiKeyCommand` runs `bifrost auth print-token` (**decided**). No SSO token is written to the file.
- Without a model, and with no saved `bifrost/` model, the launch fails. Otherwise Copilot could use a GitHub model
  and bypass the gateway.

**Configure.** Write the `bifrost` provider and its models into `providers.json`, and `model` into `settings.json`.
The virtual key is stored in plain text in `providers.json` (0600), as in the other agents' files.

**Unconfigure.** Restore per entry, as [ADR-0001](../../docs/documents/architecture/adr/0001-restore-vscode-configuration-per-entry.md)
does for VS Code. The receipt holds the original `bifrost` provider, its models and the original `model`, not whole files.

Rejected:

- `COPILOT_PROVIDER_*` variables for the launch: one model only, so `/model` cannot switch.
- A temporary `COPILOT_HOME`: hides sessions and settings.
- Whole-file restore: undoes Copilot's and the user's later edits, and the issue asks to remove only Bifrost entries.
- A shell function for `configure`, as for Antigravity: not needed, the files are enough.

## Impact

No breaking change. New public contract: the `copilot` command and agent name, and two native files.

| Component | Impact | Files |
|---|---|---|
| `harness` | Registry entry (`@github/copilot`), providers and settings writer, paths, project headers | new `copilot.go`; `harness.go`, `native_config.go`, `project.go` |
| `runtime` | Token helper for Copilot, project headers on the temporary file | `runtime.go`, `project.go` |
| `command` | Configure and unconfigure per entry, one context at a time, usage strings, help | new `copilot.go`; `agentconfig.go`, `vscode.go`, `infer.go`, `root_help.go` |
| Launcher | Row, install and completion come from the registry | none expected |
| Tests | Unit, golden files, subprocess suite | `*_test.go`, `testdata/`, `scripts/testconfigure.py` |
| Docs | README, sources, architecture, website (some tables generated), changelog, ADR-0006 | `README.md`, `HARNESS_SOURCES.md`, `docs/`, `website/`, `changelog.md` |

## Risks

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| Real gateway behaves differently from the fake one (tool calls, streaming) | Med | High | T7 runs a tool-using prompt through a real gateway before the pull request |
| With a GitHub login, Copilot sends some requests to GitHub models | Med | Med | Check in T7; document what is found |
| `providers.json` format changes | Med | Med | Record the tested version in `HARNESS_SOURCES.md`; opt-in native test |
| Windows runs `apiKeyCommand` in a shell that rejects our quoting | Med | Med | Not testable here; document SSO on Windows as unverified |
| Images fail on text-only models | Med | Low | Document it, as for VS Code |

## Acceptance criteria

### AC-1: One-off launch
**Given** a virtual key, a gateway listing `openai/gpt-5` and `anthropic/claude-x`, and a user `providers.json` with provider `other`
**When** `bifrost copilot --model openai/gpt-5 -- -p ping` runs
**Then** the child gets `--model bifrost/openai/gpt-5 -p ping` and a `COPILOT_PROVIDERS_CONFIG` file, mode 0600, with
`other`, `bifrost` and both gateway models; the user's files are unchanged, and the temporary file is gone after exit.

### AC-2: Inherited variables
**Given** `COPILOT_PROVIDER_API_KEY`, `COPILOT_PROVIDER_BEARER_TOKEN` and `COPILOT_PROVIDER_BASE_URL` set in the shell
**When** Copilot is launched
**Then** none of the inherited values reaches the child.

### AC-3: Launch with SSO
**Given** an SSO session, with or without a virtual key
**When** Copilot is launched
**Then** the `bifrost` provider has `apiKeyCommand` calling `auth print-token` and no `apiKey`, and the file contains neither credential.

### AC-4: No model
**Given** no `--model`, no default model, and no `bifrost/` model in `settings.json`
**When** `bifrost copilot` or a first `bifrost configure copilot` runs
**Then** it fails with an error that names `--model`, and no file changes.

### AC-5: Persistent configure
**Given** a virtual key, and existing `providers.json` and `settings.json` with unrelated entries
**When** `bifrost configure copilot --model openai/gpt-5` runs
**Then** the `bifrost` provider holds the key and URL, `settings.json` has `"model": "bifrost/openai/gpt-5"`, unrelated entries are kept, and both files are 0600.

### AC-6: Rerun
**Given** AC-5 and an unchanged gateway list
**When** the same command runs again
**Then** both files are byte-identical. With `--model` omitted, the saved model is kept.

### AC-7: Virtual key only
**Given** an SSO session and no virtual key
**When** `bifrost configure copilot` runs
**Then** it fails with the existing `a virtual key is required` error and writes nothing.

### AC-8: Unconfigure keeps later edits
**Given** AC-5, then a provider added to `providers.json` and `beep` changed in `settings.json`
**When** `bifrost unconfigure copilot` runs without `--force`
**Then** only the `bifrost` provider and its models are removed, or replaced by their originals; the later edits remain.
`model` returns to its original value or absence, unless it no longer starts with `bifrost/`; then it is kept.
A file that `configure` created and that has no other content is deleted.

### AC-9: Edited Bifrost entry
**Given** AC-5, then a manual change to the `bifrost` provider or its models
**When** `configure` or `unconfigure` runs without `--force`
**Then** it is refused, naming the file and `--force`. With `--force` it succeeds.

### AC-10: Malformed file
**Given** a `providers.json` or `settings.json` that does not parse, or whose `providers` or `models` is not an array
**When** `configure`, `unconfigure` or a launch runs
**Then** it fails naming the file, and no user file changes.

### AC-11: Projects
**Given** `--project-id p1`
**When** used on a launch or on `configure`
**Then** the provider's `headers` has `x-bf-project-id: p1` and no other project header. A later `configure` without a project flag keeps it.

### AC-12: Locations
**Given** `COPILOT_HOME` or `COPILOT_PROVIDERS_CONFIG` is set
**When** `configure copilot` runs
**Then** the files at those locations are written, not those in `~/.copilot`.

### AC-13: Gateway list unavailable
**Given** `/v1/models` fails
**When** `configure copilot --model m` runs
**Then** it warns, sets up `m`, and removes no `bifrost` model already present.

### AC-14: Second context
**Given** context A configured Copilot
**When** context B runs `configure copilot`
**Then** it is refused, naming context A and the `unconfigure` command, as for VS Code.

## Tasks

Each task starts with its failing tests.

- [x] T0 — Branch `feat/copilot-cli` from `origin/main`. The current branch `feat/multi-model` is already merged.
- [x] T1 — `harness/copilot.go`: read, merge and write the `bifrost` entries; paths; registry entry; `PreLaunch` (depends on T0) — AC-1, AC-2, AC-4, AC-10, AC-12, AC-13
- [x] T2 — SSO token helper in `runtime` (depends on T1) — AC-3
- [x] T3 — Project headers on launch and configure (depends on T1) — AC-11
- [x] T4 — `command/copilot.go`: configure, receipt, unconfigure; share the one-context check with VS Code (depends on T1, T3) — AC-4 to AC-14
- [x] T5 — Usage strings, help, golden files, `scripts/testconfigure.py` (depends on T4) — AC-1, AC-5, AC-6, AC-8
- [x] T6 — Docs, changelog and ADR-0006 "Restore Copilot CLI configuration per entry" (depends on T4)
- [x] T7 — `scripts/check-full.sh`, then a one-off and a configured run in a disposable home against a real gateway,
  including a tool call (depends on T5, T6) — Goal. The real-gateway runs were done manually by the author.

## Assumptions

- Only one context at a time configures Copilot, because the files are shared.
- Comments in `settings.json` are lost on `configure`. Copilot drops them too.
- `providers.json` is found where `COPILOT_HOME` and `COPILOT_PROVIDERS_CONFIG` point when the command runs. If they change before
  `unconfigure`, the receipt does not match and the command says so.

## Out of scope

- Copilot Chat in VS Code, Copilot subscription features and GitHub login.
- Attaching the gateway's MCP server, worktrees, and model prices in Copilot.
- The `responses` wire API.
