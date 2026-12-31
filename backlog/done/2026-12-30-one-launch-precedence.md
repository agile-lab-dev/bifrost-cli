# Plan: one precedence for the launcher and direct launches (#105)

## Goal

The launcher, `bifrost <agent>` and `bifrost run <agent>` resolve the model, gateway, credentials and project the same
way, for every agent.

**Done when:** with the same flags, environment and state, the three paths build the same `LaunchSpec` model, gateway
URL, credentials and project.

## Decisions (Antonio, 2026-12-30)

1. Each context stores one model. This replaces the four-step order in #105.
2. Saved selections are not migrated.
3. A model picked with `m` beats `BIFROST_MODEL` until the launcher closes, and is saved.
4. `--context X --base-url Y` may send X's SSO token to Y, in the launcher too.
5. An exported `BIFROST_VIRTUAL_KEY` beats a stored SSO session, in this change.
6. `u`, `v` and `a` follow the rule of `m`: a choice in the launcher beats the environment until it closes. After `v`, a
   stored SSO session still beats the stored key.
7. `--base-url` or `BIFROST_BASE_URL` without a context opens a launcher that saves nothing. **Quit & Save**, `v` and `a`
   are hidden, so a key comes from the environment.
8. `--context work` in the launcher does not make `work` the current context.
9. With both `BIFROST_AGENT_TOKEN` and `BIFROST_VIRTUAL_KEY` exported, SSO wins.
10. The launcher accepts `--project-name` as well as `--project-id`.
11. ADR-0018 records the precedence rule.

**Status:** implemented on 2026-12-30.

## Current state

- **Direct launches** resolve in `command/root_environment.go` and `defaultModel` (`command/infer.go`).
- **The launcher** resolves on its own in `app/app_profile.go`, `app/app.go` and `app/app_launch.go`. It ignores global
  flags and `BIFROST_*`, except `BIFROST_CALLBACK_PORT` and `BIFROST_NO_UPDATE_CHECK`.
- **The model is stored three times:** `Profile.DefaultModel`, `Selection.Model` and `default_model` in `config.json`.
  The last is global, so one context's model can reach another gateway.
- **Saving writes everything:** `persistChooserPreferences` stores the whole selection and makes the context current. An
  override would become permanent.
- **SSO always wins:** `client.buildRequest`, `runtime`, `auth print-token` and `auth status` each put the SSO token
  before the virtual key, wherever either comes from.

## Approach

### The rule

A choice made in the launcher, then a flag, then the environment, then the context, then unset. Overrides are never saved.

| Value | Order |
|---|---|
| Context | `--context`, `BIFROST_CONTEXT`, current context |
| Gateway | `u`, `--base-url`, `BIFROST_BASE_URL`, context URL, `base_url` in `config.json` |
| Model | `m` or `--model`, `BIFROST_MODEL`, context default |
| Credential | `v` or `a`, environment, keyring. Within one source, SSO beats the virtual key if the agent accepts it |
| Project | `--project-id` or `--project-name` |

### Design

1. **New package `internal/resolve`**, used by `command` and `app`: context, gateway URL, model and credentials. The code
   moves out of `root_environment.go`. `app` cannot import `command`.
2. **One stored model.** Remove `Selection.Model` and `FileConfig.DefaultModel`. `m` writes `Profile.DefaultModel`, the
   value that `config set default-model` writes.
3. **Credential choice in one place.** `client.Credentials` gets a named type that says which inference credential comes
   first, and one method that returns the credential to use. Requests, SSO refresh, launches and `auth status` call it.
   A request sent with the virtual key never refreshes the SSO session.
4. **`auth print-token --allow-virtual-key`** prints an exported virtual key before a stored session. Without that flag
   it still prints only the SSO token. With `claude-desktop`, it stops adding `x-bf-agent-vk-id` to a virtual key.
5. **Launcher edits.** The chooser starts from the resolved values, so only real edits are saved. An edit drops the
   override of the same value until the launcher closes. After `v` or `a`, the exported credentials are ignored and the
   keyring order applies: a stored SSO session still beats a stored key.
6. **Saving with an overridden context** changes that context only. The current context and `config.json` stay as they were.
7. **`--base-url` without a context** opens a launcher that saves nothing, as direct launches do. **Quit & Save**, `v` and
   `a` are not offered, and a note says to add a context.
8. **Ready screen:** an overridden value shows its source, for example `from BIFROST_MODEL`.
9. **Project flags** become launcher flags. Before an agent name they go to the agent, as `--worktree` does. The gateway
   check and model list send the project. Start refuses a project for Antigravity with the existing message.
10. **Child environment:** `dropUnselectedCredentials` applies to every agent, so a nested `bifrost` uses the credential
    chosen for the launch.

### Rejected

- **The order in #105:** a context default would silently override the `m` pick at the next launch.
- **Passing resolved values from `command` to `app` once:** the launcher resolves again after each edit, so the rules
  would exist twice.
- **Dropping the SSO token when the environment has a key:** `auth status` and `doctor` need both.

## Impact

| Component | Impact | Files |
|---|---|---|
| `resolve` | new package | `internal/resolve/` |
| `command` | uses `resolve`; launcher takes global and project flags | `root.go`, `root_environment.go`, `infer.go`, `auth.go` |
| `app` | uses `resolve`; saves edits only | `app.go`, `app_profile.go`, `app_launch.go`, `app_session.go` |
| `client` | **credential order (breaking)** | `client.go`, `refresh.go`, `stream.go` |
| `config` | **`selections.*.model` and `default_model` removed (breaking)** | `config.go` |
| `ui/tui` | value sources, launcher without a context | `chooser_summary.go`, `chooser_view_summary.go` |
| `runtime` | drops unselected credentials for all agents | `runtime.go` |

### Breaking changes

- The model last picked in the launcher is forgotten once. Pick it again, or run `bifrost config set default-model`.
- `default_model` in `config.json` is ignored and disappears at the next save.
- The launcher honours exported `BIFROST_*` variables and global flags.
- An exported `BIFROST_VIRTUAL_KEY` replaces a stored SSO session for `chat`, `infer`, `request`, model lists, launches,
  and the credential command of a configured Claude Code, Copilot or Pi.

## Risks

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| A forgotten `BIFROST_VIRTUAL_KEY` moves usage from the user to the key | Med | Med | Ready screen and `auth status` show the source; changelog |
| An override is saved by mistake | Med | High | AC-4 and AC-5 compare the files before and after |
| A nested `bifrost` inherits the outer launch's context, URL and model | High | Low | Intended; the Ready screen shows the source |
| An exported key of another gateway goes to the selected one | Low | Med | Same as direct launches today; documented |

## Acceptance criteria

### AC-1: parity
**Given** any combination of context, URL, model, credential and project overrides, and each agent
**When** it starts from the launcher, `bifrost <agent>` and `bifrost run <agent>`
**Then** the model, URL, virtual key, SSO token, context and project are equal.

### AC-2: model order
**Given** `BIFROST_MODEL=p/env` and context default `p/ctx`
**Then** the launcher starts with `p/env`; without the variable, with `p/ctx`; with neither, it asks for a model.

### AC-3: a pick wins and is saved
**Given** `BIFROST_MODEL=p/env`
**When** the user picks `p/new` and starts an agent
**Then** this launch and the next one in the same launcher use `p/new`, and the context default is `p/new`.

### AC-4: overrides are not saved
**Given** overrides for URL, model and virtual key, and no edit
**When** the user starts an agent or quits with **Quit & Save**
**Then** the context's URL and model, the keyring and `config.json` are unchanged.

### AC-5: an overridden context does not become current
**Given** current context `home` and `--context work`
**When** the user picks a model and starts
**Then** only `work` gets the model, and `home` stays current.

### AC-6: unknown context
**Given** `--context missing`
**Then** the launcher fails with the error of a direct launch, before it opens.

### AC-7: gateway without a context
**Given** `--base-url` and no context
**Then** no keyring entry is read, no context, model, key or `config.json` is written, and **Quit & Save**, `v` and `a`
are absent.

### AC-8: SSO token and an explicit URL
**Given** `--context X --base-url Y` and a session in X
**Then** the launcher's gateway check sends X's token to Y. A URL typed with `u` and not yet saved never gets it.

### AC-9: exported virtual key
**Given** a stored SSO session and `BIFROST_VIRTUAL_KEY`
**Then** `chat`, `infer`, `request` and launches send only `x-bf-vk` or the key, `print-token --allow-virtual-key` prints
the key, and `auth status` reports `virtual-key` with `has_enterprise_sso_session: true`. A 401 refreshes nothing.

### AC-10: SSO still wins otherwise
**Given** a stored session and a stored key, or both `BIFROST_AGENT_TOKEN` and `BIFROST_VIRTUAL_KEY`
**Then** SSO is used. `print-token` without `--allow-virtual-key` and `usage` use SSO even with an exported key.

### AC-11: signing in replaces the exported key
**Given** `BIFROST_VIRTUAL_KEY`
**When** the user signs in with `a` and starts Claude Code
**Then** the launch uses SSO, and the child environment has no `BIFROST_VIRTUAL_KEY`.

### AC-12: project
**Given** `--project-id p1` on the launcher
**Then** the gateway check, model list and agent carry `x-bf-project-id: p1`. Antigravity is refused and nothing starts.
`bifrost --project-id p1 claude` equals `bifrost claude --project-id p1`.

### AC-13: old files
**Given** a `state.json` and `config.json` that hold the removed fields
**Then** both load without an error, and the old models are not used.

## Tasks

- [x] T1: `internal/resolve` with table tests; `command` uses it, behaviour unchanged.
- [x] T2: one stored model; remove the other two fields (T1). AC-2, AC-13
- [x] T3: credential order in `client`, `print-token`, `auth status`, `runtime` (T1). AC-9, AC-10
- [x] T4: the launcher resolves through `resolve`, takes global flags, saves edits only (T1 to T3). AC-3 to AC-6, AC-8, AC-11
- [x] T5: launcher without a context, and value sources on the Ready screen (T4). AC-7
- [x] T6: project flags on the launcher (T4). AC-12
- [x] T7: parity test over the three paths and all agents (T4 to T6). AC-1
- [x] T8: docs: `contexts.md`, `launcher.md`, `enterprise-sso.md`, `coding-agents.md`, `ARCHITECTURE.md` (package map,
  graph, SSO invariant, limitations), generated blocks, golden files, `changelog.md`, ADR-0018.

Each task starts with failing tests. Only targeted tests run locally; CI runs the gates.

## Out of scope

- The fixed SSO token of Codex and OpenCode going stale in an open launcher (#100, #102).
- MCP servers for other agents (#99).
- `--model` on the launcher, `--config` on direct launches, and a project menu.
- `--debug`, `--timeout`, `--output` and `--quiet` in the launcher: still accepted and ignored.
