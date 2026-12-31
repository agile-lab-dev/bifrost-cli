# Remove Antigravity CLI support

## Goal

Issue #108. Bifrost no longer launches or configures Antigravity CLI. The issue gives no reason.

Done: no command, launcher row, completion word or guide names the agent, and no code remains that only it reached.

## Current state

- `antigravity` is an entry in `internal/harness/harness.go`, with the aliases `agui`, `agy` and `anti-gravity`.
- Its code is in `additionalagents.go` (settings, shell block, launch lock), `native_config.go`, and `unconfigure`,
  which trusts recorded profile paths.
- It is the only agent that has aliases, needs a manual install (`InstallURL`, empty `InstallPkg`), or cannot use an
  SSO session (empty `AgentTokenEnv`).
- `configure antigravity` writes the virtual key into a marked block of `.bashrc` or `.zshrc`.
- Precedent: #72 removed Gemini CLI with no compatibility path.
- The chooser already replaces a saved agent that no longer exists with the first one.

## Approach

Decided with the user:

1. Remove everything, `unconfigure antigravity` included. The changelog says to run it before upgrading.
2. Remove the general mechanisms that no agent reaches any more: aliases, manual install, the SSO refusal.

A registry test replaces the runtime guards: every agent must have `InstallPkg` and `AgentTokenEnv`.

Rejected:

- Keep `unconfigure antigravity`: keeps path validation and receipt handling for a removed agent.
- Deprecate first: the work is done twice.

Assumption: `ValidateProject` keeps refusing unknown agents. It stops a future agent from running without project
attribution, and was not part of decision 2.

## Impact

| Component | Impact | Files |
|---|---|---|
| CLI | **Breaking:** `antigravity`, `agui`, `agy`, `anti-gravity` are unknown to launch, `run`, `configure`, `unconfigure` | `internal/harness/harness.go`, `internal/command/root_help.go` |
| `harness` | Entry, `aliases`, `CanonicalID`, `Aliases`, `InstallURL`, `geminiKeyEnv` and the Antigravity functions go | `harness.go`, `additionalagents.go`, `native_config.go` |
| `command` | Recorded-path fallback and alias completion go | `agentconfig.go`, `agentconfig_receipts.go`, `completion.go`, `infer.go` |
| `runtime`, `app`, `installer` | `CheckLaunchAuthentication`, empty `AgentTokenEnv` checks and manual install branches go | `runtime.go`, `app_launch.go`, `installer.go` |
| Tests | Antigravity cases go; generic ones move to another agent | `internal/**/*_test.go`, `scripts/testconfigure.py` |
| Docs | Guides, generated blocks, site data, goldens | `website/src/`, `docs/ARCHITECTURE.md`, `HARNESS_SOURCES.md`, `changelog.md` |

## Risks

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| A user upgrades without `unconfigure`: the key stays in the shell file, and `agy` still uses the gateway | Med | Med | The changelog gives the command, and the block markers to delete by hand |
| Rollback and restore coverage is lost with the Antigravity tests | Med | Med | T3 moves those cases to OpenCode or Codex |
| A future agent without SSO support starts with a dummy key | Low | Med | The registry test (AC-3) |

## Acceptance criteria

### AC-1: The names are gone
**Given** any of `antigravity`, `agui`, `agy`, `anti-gravity`
**When** it is used as `bifrost <name>`, `bifrost run <name>`, `bifrost configure <name>` or `bifrost unconfigure <name>`
**Then** the command exits non-zero with, in order, `unknown command`, `unknown coding agent`, and
`does not support persistent Bifrost configuration` for the last two, and writes no file.

### AC-2: Help, completion and docs
**Given** the built CLI
**When** help and the bash, zsh and fish completions are printed, and the docs tests run
**Then** none contains the four names, and the generated doc blocks and site data match.

### AC-3: Every agent installs with npm and accepts SSO
**Given** the harness registry
**When** each agent is read
**Then** `InstallPkg` and `AgentTokenEnv` are not empty.

### AC-4: A saved selection does not break the launcher
**Given** a `state.json` whose selected agent is `antigravity`
**When** the launcher opens and the user presses Start
**Then** the first agent in the list starts, without `invalid harness selected`.

### AC-5: Other agents are unchanged
**Given** Claude Code, Codex, Copilot, OpenCode and Pi
**When** the existing launch, install, `configure` and `unconfigure` tests run
**Then** they pass, with only their Antigravity cases changed.

### AC-6: Unknown agents still refuse a project
**Given** an agent name that `ValidateProject` does not list
**When** it is called with a project ID
**Then** it returns `project selection is not supported for <name>; use a supported harness instead`.

## Tasks

- [x] T1: Write the failing tests for AC-1, AC-2 and AC-3, and the tests for AC-4 and AC-6, which may already pass.
- [x] T2: Remove the registry entry, the Antigravity functions, their `unconfigure` fallback and help line (depends on
  T1). Satisfies AC-1, AC-2.
- [x] T3: Remove or move the Antigravity test cases, in Go and in `scripts/testconfigure.py`, its native `agy` run
  included (with T2). Satisfies AC-5.
- [x] T4: Remove aliases, `InstallURL`, the manual install branches, `CheckLaunchAuthentication` and the empty
  `AgentTokenEnv` checks (depends on T2). `NativeConfigPaths` and `Get` then take exact IDs. Satisfies AC-3, AC-5.
- [x] T5: Regenerate goldens (`go test ./internal/command -run Golden -update`) and docs data
  (`go test ./internal/command ./internal/ui/tui ./internal/worktree -run Docs -update`) (depends on T4). Satisfies AC-2.
- [x] T6: Update the hand-written docs: `coding-agents.md`, `enterprise-sso.md`, `models-and-pricing.md`, `launcher.md`,
  `development.md`, `ARCHITECTURE.md`, `HARNESS_SOURCES.md`. Add the breaking changelog line. Satisfies AC-2.
- [x] T7: Run the targeted Go tests of the changed packages and `uv run scripts/testconfigure.py`. CI runs the full gates.

## Out of scope

- Old changelog lines and plans in `backlog/done/` that name Antigravity.
- The gateway's `/genai` operations in the catalog.
- Cleaning up files that an earlier `configure antigravity` wrote.
- Columns of the compatibility table that become "Yes" for every launchable agent.
