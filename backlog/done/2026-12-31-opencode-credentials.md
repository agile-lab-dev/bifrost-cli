# OpenCode: keep credentials out of agent config files

Issue [#69](https://github.com/agile-lab-dev/bifrost-cli/issues/69). Part of #40. Second pull request of a stack, on top
of [#67](2026-12-31-codex-credentials.md) (PR #121, branch `feat/67-codex-credentials`).

Status: **approved** (December 31, 2026) with the answers in [Questions](#questions). N1 to N3 are **open**; the text
assumes their recommendations.

## Goal

`configure opencode` and `bifrost opencode` write no credential. OpenCode runs `bifrost auth print-token` to get the
current one. Bifrost supports only OpenCode 2.6.0 or later, and installs OpenCode 2.

**Done when:** no file that Bifrost writes for OpenCode holds a virtual key or an SSO token, OpenCode authenticates with
the current credential, an older OpenCode is refused, and `unconfigure opencode` works with any installed version.

## Current state

- `configure opencode` writes the virtual key as `provider.bifrost.options.apiKey` (`opencodeWriteNativeConfig`,
  `internal/harness/native_config.go`). SSO cannot configure OpenCode.
- A launch with a model writes the key or SSO token into a temporary `OPENCODE_CONFIG` file (`opencodePreLaunch`).
  A launch without a model writes none and relies on the saved config.
- Both also get `OPENAI_API_KEY` in the environment.
- Bifrost's installer uses npm `opencode-ai`, which installs 1.x (`latest` 1.19.6 on December 31, 2026). It runs only
  when no `opencode` is on `PATH` (`internal/installer`, `app.installHarness`). Bifrost has no agent update.
- `opencodeArgs` has a 1.x branch (`--model`); only the major version is read (`opencodeMajorVersion`).
- `opencodeTUIPreLaunch` sets `OPENCODE_TUI_CONFIG` for a `system` theme. 2.7.0 never reads it (source search).
- Reusable from #67: `configureCommand`, `runtime.AuthCommand`, `encodedAuthCommand`, `preLaunchCredential`,
  `UsesCredentialCommand()`, the `WriteCommandConfig` field.

## OpenCode 2 contract (verified)

Source `anomalyco/opencode` at `v2.7.0` (`core/src/identity.ts`, `config/normalize.ts`, `model-resolver.ts`), and the
installed `opencode` 2.7.0 against a local fake gateway with an isolated `HOME` and fake tokens.

```json
{
  "identities": {"bifrost": {"type": "command", "name": "Bifrost",
    "command": ["/abs/bifrost", "--context=default", "--base-url=", "auth", "print-token",
                "--allow-virtual-key", "--format=json"]}},
  "provider": {"bifrost": {"npm": "@ai-sdk/openai-compatible",
    "options": {"baseURL": "https://gw/openai/v1", "headers": {"Authorization": "Bearer {identity:bifrost}"}}}}
}
```

| Finding | Consequence |
|---|---|
| The command is argv, inherits the server's environment, has a 60 s limit | `runtime.AuthCommand` fits |
| Stdout is a bare token, or JSON `{"token", "expires_at"}` | Q3 |
| Cached 5 min, or until 30 s before `expires_at`. **Not rerun on 401** | A bare token can stay expired for up to 3 min: `print-token` refreshes only in the last 2 min |
| The existing 1.x-style `provider` block works with the `{identity:}` header | Keep the current writer |
| The header wins over a leftover `apiKey` | A launch overlay overrides a saved key |
| A native `providers.bifrost` entry **replaces** the whole `provider.bifrost` entry | Bifrost removes it |
| `providers.bifrost.identity` with the 1.x-style block does not work | Use the header placeholder |
| A failed command stops the request. The error shows the exit status, not stderr | Document `bifrost auth status` |
| `OPENCODE_CONFIG` is merged over the global file, for `--standalone` too | The launch overlay wins |
| Project header and Authorization header coexist; the global file is not rewritten | No change to project support or receipts |
| `identities` commands first appear in 2.6.0 (source check only, 2.5.0 has none) | Minimum version |

Rejected: `{env:}` (no credential for a directly started OpenCode, fixed per process), `{file:}` (a plain text token
file), the `command` sign-in method of a plugin (stores the output once in OpenCode's database, never reruns).

## Installing OpenCode 2 (verified)

Sources: `anomalyco/opencode` `v2.7.0` (`README.md`, `install`, `packages/cli/script/postinstall.mjs`), the npm registry,
and `https://opencode.ai/update/api/latest/cli/npm`. Installs ran into a temporary npm prefix.

- The package is **`@opencode/cli`** (`latest` 2.7.0; `npm i -g @opencode/cli@latest` in the official README). Not
  `opencode-ai` (1.x) nor `@opencode-ai/cli` (old betas). Binaries: `opencode`, `opencode2`.
- Platforms: macOS, Linux (glibc and musl) and Windows, x64 and arm64: every Bifrost release target.
- The binary is set up by a `postinstall` script. **npm 12 blocks it by default**: the install "succeeds" and
  `opencode` fails with `postinstall script was not run`. `--allow-scripts=@opencode/cli` fixes it; npm 11 accepts the
  flag with an `Unknown cli config` warning (N3).
- With `opencode-ai` installed globally, installing `@opencode/cli` fails with `EEXIST`: the old one must be removed
  first (N1).
- No version pin: `latest`, as for the other agents.

## Approach

- `opencode` has `WriteCommandConfig` instead of `WriteNativeConfig`, and `InstallPkg` `@opencode/cli`. The #67 paths
  in `configure` and launch apply unchanged.
- The writer is the current one, except: it removes `options.apiKey` and `providers.bifrost`, sets the `Authorization`
  header and `identities.bifrost`, and appends `--format=json` to the command.
- A launch writes the same into its temporary file. With no credential it writes `dummy-key` as `apiKey` and as the
  header, so that a saved command never sends its token to this launch's gateway.
- `print-token --format json` prints `{"token":…}`, plus `expires_at` (RFC 3339) when the expiry of that SSO token is
  recorded. `sessionauth` exports the recorded expiry.
- A version check (major.minor.patch) refuses OpenCode older than 2.6.0 in `configure`, in a direct launch, and at
  **Start** in the launcher, before a worktree is created. The message names the installed version and the commands to
  replace it (N1). Not installed: `configure` proceeds. Unreadable version: proceeds (N2). `unconfigure` never checks.
- Remove what only served 1.x: the `--model` branch of `opencodeArgs` and `opencodeTUIPreLaunch`.
- The installer adds `--allow-scripts=@opencode/cli` for OpenCode only (N3).
- `ValidateProject` also refuses `{identity:` in an OpenCode project selector: it would be replaced by the token.

## Impact

| Component | Impact | Files |
|---|---|---|
| Harness | **Breaking:** command instead of key; OpenCode 2.6.0 or later | `internal/harness/{harness,opencode,native_config,project}.go` |
| Version refusal | **Breaking:** 1.x and 2.0 to 2.5 refused | `internal/harness`, `internal/runtime/runtime.go`, `internal/command/agentconfig.go`, `internal/app/app_launch.go` |
| Installer | **Breaking:** installs `@opencode/cli` | `internal/installer/installer.go`, `internal/harness/harness.go` |
| Launch | No `OPENAI_API_KEY` | follows from #67 |
| `print-token` | New `--format json` | `internal/command/auth.go`, `internal/sessionauth/expiry.go`, golden files |
| `configure opencode` | Works with SSO; refuses another `--base-url`; needs `bifrost` at run time | follows from #67 |
| Tests | New and changed; 1.x cases removed; install command in `chooser_test.go` | `internal/{harness,runtime,command,app,installer,ui/tui}/*_test.go`, `scripts/testconfigure.py` |
| Docs | Minimum version, install, refresh list, `website/.../start/launcher.md`, `guides/{coding-agents,enterprise-sso}.md`, generated blocks, `HARNESS_SOURCES.md` (replace the 1.x entries), architecture, ADR-0020 | `website/`, `docs/` |
| Changelog | One breaking entry: 2.6.0 minimum; new package and how to remove 1.x; no stored credential; SSO; `--base-url` refusal; `OPENAI_API_KEY` removed; `providers.bifrost` removed; rerun `configure opencode` | `changelog.md` |

## Risks

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| Users on 1.x can no longer launch until they upgrade | High | High | Accepted (Q1); the message and changelog give the commands |
| `npm install` fails or leaves a broken `opencode` (old global package, blocked script) | Med | Med | N1, N3; docs |
| A revoked token stays cached until `expires_at` | Low | Med | OpenCode behaviour; `opencode service stop` clears it |
| The background service does not see a `BIFROST_VIRTUAL_KEY` exported later | Med | Med | Document; use the keyring |
| A project's own `opencode.json` overrides `provider.bifrost` | Low | Med | Existing behaviour |
| Not tested: Windows, real SSO gateway, a 2.6.0 binary | Med | Med | Manual check T7 |

## Dependencies

- **Blocking:** #67 (branch `feat/67-codex-credentials`).
- **External:** OpenCode `identities`; keyring at run time.

## Acceptance criteria

OpenCode is 2.6.0 or later unless stated.

- **AC-1 Configure.** Given a context with a virtual key, when `configure opencode --model p/m` runs, then
  `identities.bifrost.command` is the absolute `bifrost` path with `--context=<id>`, `--base-url=`, `auth`,
  `print-token`, `--allow-virtual-key`, `--format=json`; the header is `Bearer {identity:bifrost}`; there is no
  `apiKey`; the file does not contain the key; models, prices and limits are written as today.
- **AC-2 SSO.** Given an SSO session and no virtual key, then it succeeds as AC-1 and the token is in no file.
- **AC-3 Errors.** Given no credential, or a `--base-url` other than the context's, then it fails and changes nothing.
- **AC-4 Migration.** Given a saved `apiKey`, an `Authorization` header or a `providers.bifrost` entry, when
  `configure opencode` reruns, then they are gone and other providers, identities and keys stay.
- **AC-5 Unconfigure.** With OpenCode 1.x, 2.x or none installed, `unconfigure opencode` returns the file to its
  earlier bytes, or removes it if it did not exist. This includes a receipt written by an earlier Bifrost.
- **AC-6 Launch.** Given a session or a virtual key and an exported `OPENAI_API_KEY`, when `bifrost opencode --model p/m`
  starts, then the temporary file has the command and header, no file written by the launch holds a credential, the
  child has no `OPENAI_API_KEY`, and the arguments are `--standalone`.
- **AC-7 No credential.** A launch writes `dummy-key` and no identity, over a saved command too.
- **AC-8 Project.** `--project-id p1` gives both headers. A selector with `{identity:` is refused.
- **AC-9 JSON format.** With a recorded expiry, `print-token --allow-virtual-key --format json` prints `token` and
  `expires_at`. With a virtual key or no recorded expiry, only `token`. Errors match the `text` format.
- **AC-10 Older OpenCode.** With 1.19.6 or 2.5.0, `configure opencode`, `bifrost opencode` and launcher **Start** fail
  with a message naming the installed version, 2.6.0 and the replacement commands; no file changes, no worktree is
  created and OpenCode does not start. 2.6.0 and 2.7.0 pass.
- **AC-11 Version unknown or absent.** `configure` with no `opencode`, and a launch whose version cannot be read,
  proceed and write no credential.
- **AC-12 Install.** For a missing OpenCode the launcher offers and runs
  `npm install -g --allow-scripts=@opencode/cli @opencode/cli`. Other agents' commands do not change.
- **AC-13 Real OpenCode (manual).** `opencode run` with 2.7.0, an isolated `HOME` and a fake gateway: the gateway gets
  the command's token and the project header; a token expiring within 30 s is fetched again.

## Tasks

Test first in each. Version tests use a fake `opencode` on `PATH`.

- [x] T1: `print-token --format json` and the exported expiry. AC-9
- [x] T2: version check, its three callers, removal of the 1.x branches. AC-5, 10, 11
- [x] T3: OpenCode command writer, `configure`, `scripts/testconfigure.py`. AC-1 to 5 (depends on T1)
- [x] T4: launch overlay and project check. AC-6 to 8 (depends on T2, T3)
- [x] T5: installer package and flag. AC-12
- [x] T6: docs, generated blocks, `HARNESS_SOURCES.md`, changelog, architecture, ADR-0020 (depends on T2 to T5)
- [x] T7: manual check with the installed 2.7.0. AC-13 (depends on T4)

Checks: `GOWORK=off go test ./internal/{harness,runtime,command,sessionauth,app,installer,ui/tui}` and
`uv run scripts/testconfigure.py`. No `scripts/check*.sh`.

## Questions

Answered:

| | Answer |
|---|---|
| Q1 | No support below 2.6.0, no plain text fallback; the installer installs OpenCode 2 |
| Q2 | Stop setting `OPENAI_API_KEY` |
| Q3 | Add `print-token --format json` with `expires_at` |
| Q4 | Accept the breaking changes; saved keys go when the user reruns `configure opencode` |
| Q5 | Record ADR-0020 |

Open:

| | Question | Options and tradeoffs | Recommendation |
|---|---|---|---|
| N1 | What does the launcher do when an older OpenCode is installed? | (a) refuse and print the commands (`npm uninstall -g opencode-ai`, then the install): Bifrost removes nothing; the user acts. (b) offer to replace it: one keypress, but Bifrost uninstalls software, and only covers npm installs, not curl or Homebrew. Changes T2, T5, AC-10 | (a) |
| N2 | What if the version cannot be read (slow or odd `opencode --version`)? | (a) proceed: no false refusal; an old OpenCode then fails by itself, with no leak. (b) refuse: strict, but blocks a working OpenCode on a slow machine. Changes AC-11 | (a) |
| N3 | May the installer let `@opencode/cli` run its install script? | (a) yes, pass `--allow-scripts=@opencode/cli`: install works on npm 12; npm 11 prints a warning. (b) no: npm 12 users get a broken install and must fix it by hand. Changes T5, AC-12 | (a) |

## Out of scope

- Other agents, and keys already in receipts or backups.
- OpenCode's built-in Bifrost provider (behind its `bifrost` flag) and its `/connect` sign-in.
- Retrying on 401 (OpenCode's behaviour).
