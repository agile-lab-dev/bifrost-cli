# Same agent launch from the launcher, `bifrost <agent>` and `bifrost run <agent>` (#100, #101, #102, #103)

One pull request that closes the four issues. Decisions approved by the user are in [Decisions](#decisions).

## Goal

Codex CLI, OpenCode, GitHub Copilot CLI and Pi launch the same way from the three forms. Done when direct launches use
a legacy `virtual_key` as the launcher does, tests prove the forms equal for the four agents, and the docs say
`--config` is launcher-only.

## Current state

- **Legacy `virtual_key`, in no issue.** Only the launcher reads it from `config.json` and moves it to the keyring
  (`app/app.go:126-152`). Direct launches read only `base_url` (`command/root_environment.go:119-130`).
  A probe with a mocked keyring showed, for all four agents, `<agent>` and `run <agent>` starting without a key.
- **No state yet.** With no context in `state.json`, a direct launch selects none (`resolve/resolve.go:42-48`), so it
  reads no keyring and its credential command gets an empty `--context` (`command/infer.go:381-388`). The launcher
  creates `default` (`app/app_profile.go:145-168`).
- **Same, after Quit & Discard.** The launcher moves the key while it draws the chooser (`app/app_launch.go:209-212`),
  but saves no context. Direct launches then find the key neither in `config.json` nor through a context.
- `bifrost <agent>` and `bifrost run <agent>` both go through `dispatchHarness` (`command/root.go:204-270`).
- **Stale SSO token: already solved** by #121 (Codex) and #122 (OpenCode). The launch gives the agent the
  `auth print-token` command, not the token (`runtime/runtime.go:55,99-136`, `harness/native_config.go:188-210`,
  `harness/opencode.go:19-23,95-120`). An OpenCode launch with no model gets no credential from any form.
- **`--config`:** refused before an agent name (`command/root.go:255-261`), and passed to the agent after it.
- No test compares the launcher with a direct launch (`command/launchparity_test.go`).

## Approach

- Move the key-moving step of `app.loadVirtualKey` to `internal/resolve`, used by the launcher and by direct launches.
- A direct launch runs it in `dispatchHarness`, before credentials are resolved, under the launcher's rules:
  - current context only, not one named by `--context` or `BIFROST_CONTEXT`;
  - never over a stored key;
  - a keyring failure warns, and leaves `config.json` unchanged.
  - without a context, an unreadable keyring saves none (decision 6).
- It does nothing with `--base-url` or `BIFROST_BASE_URL` and no context: stored credentials must not reach that host.
- With no context in `state.json` and a `config.json`, a direct launch first saves the `default` context, as the
  launcher does on Start. Without it, neither the launch nor the agent's credential command can read the key.
- `--config` stays refused. It is documented as launcher-only.

No ADR: ADR-0018 precedence does not change. No backward compatibility is kept.

## Impact

| Component | Impact | Files |
|---|---|---|
| `resolve` | shared move of the legacy key | `internal/resolve` |
| `app` | uses the shared step, same behaviour | `internal/app/app.go` |
| `command` | direct launches move the key and save `default` | `internal/command/root.go` or a new file beside it |
| Files | **a direct launch can now write `config.json`, `state.json` and the keyring** | |
| Tests | legacy key cases; parity for four agents | `internal/command/launchparity_test.go` |
| Docs | `--config`, legacy key, package map, main flows | `website/src/content/docs/guides/{coding-agents,contexts}.md`, `start/launcher.md`, `docs/ARCHITECTURE.md`, `changelog.md` |

## Risks

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| The key leaves `config.json` and is not stored | Low | High | Blank it only after the keyring write succeeds (AC-4) |
| A direct launch sends the key to a host named only by URL | Low | High | No move and no stored key in that case (AC-3) |

## Acceptance criteria

In every criterion, `config.json` holds `base_url` and `virtual_key`, and the keyring is mocked.

### AC-1: a direct launch moves the key
**Given** a current context with no stored key
**When** `bifrost <agent>` or `bifrost run <agent>` runs, for `codex`, `opencode`, `copilot` and `pi`
**Then** the launch has the key, the keyring holds it for that context, and `config.json` does not.

### AC-2: no context yet
**Given** no context in `state.json`, with the key in `config.json` or already under `default` in the keyring
**When** a direct launch runs
**Then** `default` is saved as the current context with `base_url`, and the launch and its credential command use
`--context=default` and the key.

### AC-3: cases that move nothing
**Given** `--context X`, `BIFROST_CONTEXT=X`, or `--base-url`/`BIFROST_BASE_URL` with no context
**When** a direct launch runs
**Then** `config.json` keeps the key and no key is written to the keyring. With only a URL, no context is saved.

### AC-4: failures and stored keys
**Given** a keyring that fails
**Then** the launch warns and `config.json` keeps the key.
**Given** an unreadable keyring and no context
**Then** the launch warns, saves no context and starts as before.
**Given** a stored key for the context
**Then** it is used and is not replaced.

### AC-5: the forms are equal
**Given** one context with a stored SSO session or virtual key
**When** each of the four agents starts from the launcher, `bifrost <agent>` and `bifrost run <agent>`
**Then** gateway, context, model, project, credential and directory are equal, and no credential is in the agent's
environment or temporary config. OpenCode is covered with and without a model.

### AC-6: `--config` stays launcher-only
**When** `bifrost --config P <agent>` or `bifrost --config P run <agent>` runs
**Then** it fails with `--config applies to the launcher only; remove it or the agent name`.

## Tasks

- [x] T1 — failing tests for the legacy key — AC-1 to AC-4
- [x] T2 — shared move in `resolve`; the launcher uses it, and its tests stay green (depends on T1) — AC-4
- [x] T3 — direct launches save `default` and move the key; skip both when `checkOnly` (depends on T2) — AC-1 to AC-3
- [x] T4 — parity test with a row per agent; the OpenCode stub reports 2.6.0 — AC-5
- [x] T5 — `--config` covered for `run` too — AC-6
- [x] T6 — docs and `[fix]` changelog line (depends on T3)
- [x] T7 — PR description: `Closes #100`, `#101`, `#102`, `#103`; the stale token was solved by #121 and #122; no Start
  check added; `--config` is intentionally launcher-only

## Deviations

- `TestEveryPathResolvesTheSame` (`command/parity_test.go`) already compared the launcher with direct launches, so it
  was extended for AC-5; "no test compares" in Current state was wrong. Rows without a model skip Pi and Copilot, which
  start with a model only.
- Quality gates and check scripts were not run locally; CI runs them.

## Out of scope

- A gateway check on Start.
- `--config` on direct launches.
- The legacy key in `chat`, `infer`, `configure` and other commands that launch no agent.
- An unreadable default `config.json` on a direct launch stays ignored.

## Decisions

Approved by the user:

1. `--config` stays refused on direct launches and is documented as launcher-only.
2. Backward compatibility is not required.
3. Direct launches move the legacy `virtual_key` into the keyring.
4. No gateway check on Start.
5. One pull request for the four issues, no stack.
6. With no saved context and an unreadable keyring, a direct launch saves and selects no `default` context, so it
   starts as before. Saving it made this launch and the next ones fail on the keyring read.
