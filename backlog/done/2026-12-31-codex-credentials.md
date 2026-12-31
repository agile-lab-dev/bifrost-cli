# Codex CLI: keep credentials out of agent files

Issue [#67](https://github.com/agile-lab-dev/bifrost-cli/issues/67). Part of #40. Bottom of a pull request stack; #69
(OpenCode) goes on top.

Status: **approved** (December 31, 2026). Q1 to Q6 are answered with the recommendations.

## Goal

`configure codex` writes no credential into `config.toml`. Codex gets it at run time from
`bifrost auth print-token --allow-virtual-key`.

**Done when:** no file that Bifrost writes for Codex holds a virtual key or an SSO token, and Codex authenticates with
the current credential.

## Current state

- `configure codex` writes the virtual key as `experimental_bearer_token` (`codexEditConfig`,
  `internal/harness/native_config.go`). It needs a virtual key; SSO cannot configure Codex.
- A launch writes **no** credential into its temporary `config.toml`. It writes `env_key = "OPENAI_API_KEY"` and passes
  the key or SSO token in that variable. The SSO token is fixed for the process.
- Reusable: `configureCommand` (`command/configurehelper.go`), `runtime.AuthCommand` (argv),
  `Harness.WriteCommandConfig` (used by Pi), `print-token` expiry caching (#39).
- `codexEditConfig` already removes a `model_providers.bifrost.auth` table.

## Codex contract (verified)

Sources: [config reference](https://learn.chatgpt.com/docs/config-file/config-reference), `openai/codex` at
`rust-v0.169.0` (`login/src/auth/external_bearer.rs`, `model-provider-info/src/lib.rs`), and `codex-cli 0.169.0`
run against a local fake gateway.

```toml
[model_providers.bifrost.auth]
command = "/abs/path/bifrost"   # argv, no shell
args = ["--context=default", "--base-url=", "auth", "print-token", "--allow-virtual-key"]
timeout_ms = 30000              # default 5000
```

| Finding | Consequence |
|---|---|
| Stdout, trimmed, is the bearer token. The command inherits the environment | `print-token` fits as is |
| `auth` cannot be combined with `env_key`, `experimental_bearer_token` or `requires_openai_auth = true`; Codex refuses to start | Write only the `auth` table; `requires_openai_auth = false` is accepted |
| The token is cached for `refresh_interval_ms` (default 300000) and the command reruns on a 401 | Keep the default; a rejected token is replaced in the same session |
| A failed command: Codex sends the request **without** `Authorization`. On 401 it retries, then shows the command's stderr | The user sees `run 'bifrost auth login'`. An anonymous gateway would accept the request |
| With `auth`, Codex also calls `GET <base_url>/models?client_version=…`. It cannot decode the OpenAI list format and logs `ERROR … failed to refresh available models` | New noise in `codex exec` and three extra requests; the turn still works (Q5) |
| The first release with `auth` is 0.118.0 (absent in 0.117.0) | Older Codex gets no credential (inferred, not run) |

## Approach

- `codex` gets `WriteCommandConfig` instead of `WriteNativeConfig`. It writes the provider without a key, then the
  `auth` table. With an empty command it writes neither `auth` nor `env_key`.
- A launch writes the same table into its temporary `config.toml` and sets no `OPENAI_API_KEY` (Q1).
- `BuildEnv` injects a credential only when `!Harness.UsesCredentialCommand()` and there is no `AuthCommandEnv`.
- `applyPreLaunch` hands a harness that has `WriteCommandConfig` and no `AuthCommandEnv` the command as a JSON array
  (today's `apiKey` parameter). A shell string cannot fill `command` and `args`.

Rejected:

- `env_key`: only an environment variable, so `codex` started directly has no credential.
- A shell script wrapper as `command`: an extra file, and Codex takes argv.
- Plain text kept, or launch through `bifrost` required: Codex has a suitable mechanism.

### Shared with #69

- The `BuildEnv` rule above, `configureCommand` and `runtime.AuthCommand`.
- The `TestDocsSessionRefresh` rule and the `check_configured` "no key in any file" assertion.
- Not shared: the TOML writer and Codex's `auth` table. #67 adds no other abstraction.

## Impact

| Component | Impact | Files |
|---|---|---|
| Codex harness | **Breaking:** `auth` command instead of a key; Codex 0.118.0 or later | `internal/harness/harness.go`, `native_config.go` |
| Launch | No `OPENAI_API_KEY` for Codex (Q1) | `internal/runtime/runtime.go` |
| `configure codex` | **Breaking:** works with SSO; needs `bifrost` at run time; refuses a `--base-url` other than the context's | no change expected in `internal/command` (follows from `WriteCommandConfig`) |
| Tests | Codex assertions change | `internal/harness/{harness,toml}_test.go`, `internal/runtime/runtime_test.go`, `internal/command/{agentconfig,docs}_test.go`, `scripts/testconfigure.py` |
| Docs | Generated compatibility and refresh blocks, prose, sources, invariants, changelog, ADR-0019 (Q6) | `website/src/content/docs/guides/{coding-agents,enterprise-sso}.md`, `HARNESS_SOURCES.md`, `docs/ARCHITECTURE.md`, `docs/documents/architecture/adr/`, `changelog.md` |

## Risks

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| Codex older than 0.118.0 loses authentication | Med | High | Document the minimum; breaking changelog entry |
| Failed command sends an anonymous request; an open gateway accepts it, without attribution | Low | Med | Codex behaviour; document |
| `/models` error line and requests (also a slower first turn) | High | Low | Q5 |
| Codex rewrites `config.toml`, so the migrating `configure` needs `--force` | Med | Med | Existing rule; `--force` keeps current content. Document |
| GUI-launched Codex (app, IDE) sees no shell `BIFROST_VIRTUAL_KEY` and may hit a keyring prompt | Med | Med | Not tested; document |
| Custom `BIFROST_STATE_PATH` breaks the saved command | Low | Med | Same limit as Claude; document |
| Not tested on Windows or a real SSO gateway | Med | Med | argv needs no shell quoting; manual check T5 |

## Dependencies

- **Blocking:** none.
- **External:** Codex's `auth` table; keyring at run time.
- **Internal:** #69 rebases on this branch.

## Acceptance criteria

### AC-1: Configure writes a command, no credential
**Given** a context with a virtual key
**When** `configure codex --model p/m` runs
**Then** `model_providers.bifrost.auth` has `command` = the absolute `bifrost` path and `args` =
`--context=<id>`, `--base-url=`, `auth`, `print-token`, `--allow-virtual-key`; the provider has no `env_key` and no
`experimental_bearer_token`; the file does not contain the key; `auth.json` is byte-identical.

### AC-2: Configure with SSO
**Given** a stored SSO session and no virtual key
**When** `configure codex` runs
**Then** it succeeds as AC-1, and the token is in no written file.

### AC-3: No credential
**Given** no session and no virtual key
**When** `configure codex` runs
**Then** it fails with `errNoInferenceCredential` and changes nothing.

### AC-4: Other gateway refused
**Given** a context and a `--base-url` other than its URL
**When** `configure codex` runs
**Then** it fails and changes nothing.

### AC-5: Migration
**Given** a `config.toml` with `experimental_bearer_token` from an earlier `configure`
**When** `configure codex` reruns (`--force` if Codex edited the file)
**Then** the key is gone from `config.toml`, user tables and headers stay, and the result is valid TOML.

### AC-6: Unconfigure
**Given** a configured Codex
**When** `unconfigure codex` runs
**Then** `config.toml` returns to its pre-Bifrost bytes, or is removed if it did not exist.

### AC-7: Launch leaves no credential
**Given** an SSO session or a virtual key, and an exported `OPENAI_API_KEY`
**When** `bifrost codex` starts
**Then** the temporary `config.toml` has the `auth` table and no key or token, and the child has no `OPENAI_API_KEY`.

### AC-8: Gateway that needs no credential
**Given** no credential
**When** `bifrost codex` starts
**Then** the provider has no `auth`, `env_key` or `experimental_bearer_token`.

### AC-9: Project headers and user auth tables
**Given** `--project-id p1` and an old `model_providers.bifrost.auth` table with a child table
**When** `configure` or a launch writes the file
**Then** there is one Bifrost `auth` table, the old child table is gone, and `http_headers` holds `x-bf-project-id = "p1"`.

### AC-10: Real Codex
**Given** an installed Codex 0.118.0 or later, a configured temporary home and a fake gateway
**When** `codex exec` runs and the first model request returns 401
**Then** the retry carries a new token from the command (manual check).

## Tasks

Test first in each.

- [x] T1 — Codex writer: `codexEditConfig` takes the command; `codexWriteCommandConfig` replaces
  `codexWriteNativeConfig` — AC-1, 5, 9 (blocks T2, T3)
- [x] T2 — Launch: `BuildEnv` rule, JSON command to `codexPreLaunch` (depends on T1) — AC-7, 8, 9
- [x] T3 — Command tests: SSO, no credential, base URL, unconfigure (depends on T1) — AC-2, 3, 4, 6
- [x] T4 — `scripts/testconfigure.py` Codex assertions (depends on T1) — AC-1, 5, 6
- [ ] T5 — Manual check with the installed Codex and a fake gateway; a real SSO gateway if available — AC-10
- [x] T6 — `TestDocsSessionRefresh` uses `UsesCredentialCommand()`; docs, generated blocks, `HARNESS_SOURCES.md`,
  changelog, architecture invariants, ADR-0019 (depends on T2)

Checks: targeted `GOWORK=off go test ./internal/{harness,runtime,command,app}` and
`uv run scripts/testconfigure.py`. No `scripts/check*.sh`; CI runs the gates.

## Questions (answered: each recommendation)

| | Question | Options | Recommendation |
|---|---|---|---|
| Q1 | Do launches use the command too? Their file holds no key today | (a) yes: SSO token refreshes, one path; needs Codex 0.118.0 for launches and adds `/models` noise. (b) `configure` only: T2 drops, AC-7 to 9 drop, Codex launches stay SSO-fixed | (a), as Claude, Copilot, Pi |
| Q2 | Accept the breaking changes: Codex 0.118.0 or later, `bifrost` and keyring (or variable) at run time, `--base-url` refusal, no plain-text opt-out? | (a) accept. (b) add a plain-text opt-out flag: more code, keeps the leak. (c) detect the Codex version and fall back: silent plain text | (a) |
| Q3 | Migrate saved keys how? | (a) user reruns `configure codex`, docs only. (b) also warn at launch. (c) rewrite automatically: edits user files unasked | (a), as other agents |
| Q4 | Allow `configure codex` with SSO only? | (a) yes, follows from the command. (b) keep virtual key only: extra code | (a) |
| Q5 | Accept the `/models` error line and requests? | (a) accept and document. (b) set `model_catalog_json`: hides it but overrides Codex's catalog, not tested. (c) answer Q1 with (b): launches stay quiet, configured Codex still logs it | (a) |
| Q6 | Record ADR-0019 "Supply Codex's credential from a command"? | (a) yes. (b) no | (a), one ADR per agent so far |

## Out of scope

- OpenCode (#69), other agents.
- Keys already in receipts, user backups or `auth.json`.
- The `x-bf-agent-vk-id` header for SSO Codex: not sent today, unchanged.
- Making the gateway serve Codex's model catalog format.
