# Architecture

Bifrost CLI (`github.com/maximhq/bifrost/cli`, binary `bifrost`): an interactive launcher for coding agents
("harnesses") plus a non-interactive management and inference client for a Bifrost gateway.

## Package map (`internal/` unless noted)

| Package | Responsibility |
| --- | --- |
| `main.go` | Build `command.Runner`, run it, map the error to an exit code |
| `command` | Command tree, global flags, context and credential resolution, resources, `api`, `auth`, `configure` and receipts |
| `app` | Interactive launcher loop around chooser, install, MCP attach and launch |
| `runtime` | Child env and argv, PTY passthrough, tab multiplexer (`--tabs`) |
| `harness` | Harness registry, temporary and persistent native config, Claude role models, project headers |
| `client` | Gateway HTTP transport: auth modes, refresh-and-retry, streaming, URL safety |
| `browserauth` | Browser PKCE sign-in, token refresh and logout calls |
| `sessionauth` | SSO token persistence, cross-process refresh lock |
| `agentapi` | Typed `/api/agent/*` calls (usage summary, assigned virtual keys) |
| `secrets` | OS keyring access |
| `config` | `config.json`, `state.json`, `WriteAtomic`, project selector |
| `operations` (+ `gen`) | Generated operation catalog and its generator |
| `output` | table / json / yaml / raw rendering |
| `apis` | Base URL joining, `/v1/models` parsing |
| `ui/tui`, `ui/logo` | Bubble Tea chooser and confirm dialogs; boot header |
| `installer` | npm install of harnesses |
| `mcp` | Best-effort registration of the gateway MCP server |
| `update` | Version check and checksum-verified self-update from GitHub Releases |
| `envvar` | Names and descriptions of the `BIFROST_` environment variables |
| `testenv` | Test-only: temporary home, caller variables cleared |

## Dependencies (internal imports only, "A -> B" = A imports B)

```
main        -> command
command     -> app, runtime, harness, client, browserauth, sessionauth, secrets, config,
               agentapi, apis, operations, output, update, envvar
app         -> runtime, harness, client, browserauth, sessionauth, secrets, config,
               apis, ui/tui, ui/logo, installer, mcp, update, envvar
runtime     -> harness, config, apis, envvar
ui/tui      -> harness, ui/logo
mcp         -> harness, apis
installer   -> harness
harness     -> config
agentapi    -> client
client      -> secrets
browserauth -> client
sessionauth -> browserauth, config, secrets
update      -> config, envvar
```

`apis`, `config`, `secrets`, `operations`, `operations/gen`, `output`, `ui/logo`, `testenv`, `envvar` import no internal package.
`architecture_test.go` fails when an import on any OS and this graph differ.

## Main flows

**Dispatch** (`command/root.go`, `Runner.Run`)
1. No args, or a first arg that is `--config|--no-resume|--tabs|--worktree` -> launcher.
2. Global flags are extracted up to `--` or a harness name; after a harness name everything belongs to it.
3. `help`, `version`, `update`, `launch`, `context`, `completion`, offline `api`/`resources`/help need no gateway.
4. Otherwise: `commandSpecs`, then harness alias (-> `runHarness`), then `resourceRegistry`.
5. `resolveEnvironment` loads only the credential kinds the command declares. URL: `--base-url`/`BIFROST_BASE_URL`, context, default `config.json`.

**Interactive launcher** (`app.App.Run`)
1. Load `state.json` and `config.json`; move a `virtual_key` found in config into the keyring.
2. Background update check; offer self-update.
3. Loop: `tui.RunChooser` -> URL change, SSO login/logout or install -> persist state and config -> `mcp.AttachBestEffort` -> `runtime.LaunchSpec`.
4. `runtime.RunInteractive` (default) or `RunTabbed`; on exit, back to the chooser.

**Harness launch** (`bifrost run X` / `bifrost X`, and the launcher)
1. Direct only: unless `--skip-verify`, check the binary and `GET /v1/models`.
2. `PrepareLaunchAuthentication`: for Claude and Copilot with an SSO token, a `print-token` helper command.
3. `PrepareCommand`: `BuildEnv` -> `Harness.PreLaunch` -> Claude role env -> project headers -> temporary Claude `--settings`.
   Pi, OpenCode and Copilot writers ask `LaunchSpec.Models` for the gateway's chat models, which fetches `/v1/models` on first
   use (`app.ModelLookup`).
4. Run in a PTY (Windows: piped stdio, no tabs); run cleanups.

**Persistent configure** (`command/agentconfig.go`; virtual key required)
1. Snapshot native files (`NativeConfigPaths`) into `receipts/<context>-<agent>.json`, `pending: true`.
2. Release other contexts' Claude role models, then `WriteNativeConfig` (Pi and OpenCode fetch the model list),
   project headers, this context's role models.
3. Failure: roll back to the pre-attempt state. Success: record SHA-256 hashes, clear `pending`.
4. `unconfigure` restores originals; changed files or a pending receipt need `--force`.

**VS Code configure** (`command/vscode.go`, writer `harness/vscode.go`; SSO session or virtual key)
1. `vscode` is not in the harness registry, so it has no launcher row.
2. List `/v1/models` and rewrite the `Bifrost` provider in `chatLanguageModels.json`; other providers stay raw JSON.
3. The receipt holds only the original `Bifrost` entry. `unconfigure` restores that entry and keeps its current
   `apiKey` and `settings` ([ADR-0001](documents/architecture/adr/0001-restore-vscode-configuration-per-entry.md)).
4. No credential is written: the user sets the key in VS Code.

**Copilot configure** (`command/copilot.go`, writer `harness/copilot.go`; virtual key required)
1. Copilot is in the harness registry, but has no `WriteNativeConfig`.
2. Rewrite the `bifrost` provider and its models in `providers.json`, and `model` in `settings.json`.
3. The receipt holds only the original entry and model. `unconfigure` restores them
   ([ADR-0006](documents/architecture/adr/0006-restore-copilot-cli-configuration-per-entry.md)).

## Extension points

**Harness**
- Add an entry to `all` in `harness/harness.go` (and aliases in `CanonicalID`).
- `PreLaunch` returns extra env plus cleanup; `WriteNativeConfig` needs a matching case in `NativeConfigPaths`.
- Project support: `ValidateProject`, `WriteProjectConfig`, `runtime/project.go`.
- Empty `AgentTokenEnv` means a virtual key is required.
- Also update the hard-coded usage strings (`infer.go`, `agentconfig.go`, `printHelp`), `AGENTS` and `config_paths()` in `scripts/testconfigure.py`, and `HARNESS_SOURCES.md`.

**Management resource**
- Add to `coreResources` (`command/resource_core.go`) or `platformResources` (`command/resource_platform.go`),
  using `crudActions`, `withActions`, etc. Set `Auth` and `Destructive`. `resourceRegistry` merges both.
- Each route must be in `operations.Catalog` (see Operation) or in `knownPublicCatalogGap` (`command/root_test.go`).
- Dispatch, help, `resources` and completion read the registry; `printHelp` is hand-written.

**Operation**
- Public routes come from `operations/openapi.json` (downloaded by `scripts/fetch-openapi.sh`); others go in `operations/management.json`
  (unique `operationId`, `x-cli-auth`, `x-cli-destructive`; a route in both fails generation).
- Public non-DELETE destructive IDs go in `destructiveOperationIDs` (`operations/gen/main.go`).
- `scripts/build.sh` fetches and regenerates; never edit `catalog.gen.go`.

**Built-in command**: `commandSpecs` (or the switch in `Run`), `builtInCompletionCommands`, `printHelp`.

## Public contracts

- **CLI**: `bifrost help` lists commands; also the aliases `anti-gravity|agy|agui`. Global flags: `--context --base-url --output --timeout --debug --quiet`.
- **Exit codes**: 0 ok; 1 general/usage; 3 HTTP 401/403; 4 404; 5 409; 6 5xx, timeout, DNS/connection.
  `status` and `auth status` exit 0 when a check fails; `doctor` exits 1.
- **Files** in `~/.bifrost/`: `config.json` (`base_url`, `default_harness`, `default_model`; legacy `virtual_key`),
  `state.json` (contexts, selections, Claude role models, update check), `receipts/`, `locks/`.
  `receipts/` and `locks/` sit beside the state file, so `BIFROST_STATE_PATH` moves them.
  Directories Bifrost creates for these files are 0700.
- **Native files written by `configure`**: see `NativeConfigPaths`; Antigravity also gets a marked block in `.bashrc`/`.zshrc`.
- **Keyring**: service `bifrost-cli`, account `profile:<context-id>:<kind>`; kinds `virtual-key`, `management-key`,
  `session-token`, `agent-token`, `agent-refresh-token`, `agent-user`, `agent-virtual-key-id`.
- **Env read**: `BIFROST_` + `BASE_URL`, `CONTEXT`, `OUTPUT`, `STATE_PATH`, `MODEL`, `CALLBACK_PORT`, `NO_UPDATE_CHECK`,
  `VIRTUAL_KEY`, `MANAGEMENT_KEY`, `SESSION_TOKEN`, `AGENT_TOKEN`, `AGENT_VIRTUAL_KEY_ID`,
  `AGENT_REFRESH_TOKEN` (`auth status` only), `CLAUDE_CURSOR_TRACE` (tab tracing).
- **Env set for harnesses**: `BIFROST_SESSION`, `BIFROST_BASE_URL`, `BIFROST_CONTEXT`, `BIFROST_STATE_PATH`,
  `BIFROST_MODEL`, `BIFROST_CLAUDE_ROLE_ENV`, plus per-harness URL, key and model variables.
- **Gateway**: `x-bf-vk`, `Authorization: Bearer`, `x-bf-agent-vk-id`, `x-bf-project-id|name`,
  `X-Bifrost-Agent` and `X-Bf-App` (SSO inference); response `x-bf-agent-auth` marks a rejected session and triggers refresh.

## Invariants

- Secrets live in the keyring, not in `state.json`; `SaveConfig` blanks `virtual_key`. Exceptions below.
  - `configure` writes the virtual key into native files (not for `vscode`); receipts (0600) hold original contents.
  - Temporary harness config and env can carry the credential; Claude SSO uses a token helper instead.
  - `auth print-token` writes a token to stdout by design.
  - Claude MCP attach passes the virtual key to `claude mcp add-json` as an argument.
- `configure` never persists SSO tokens.
- With `--base-url` and no `--context`, no stored credentials are loaded (env only).
- `client` and `browserauth` URLs require HTTPS except loopback; `client` redirects may not change host or effective port.
- Request paths must be gateway-relative, with no `.` or `..` segment once percent-decoded.
- Gateway errors redact the credential headers and base-URL credentials sent, and the secrets the CLI put in the body;
  a user's `--body`/`--file` is not inspected. URLs in request and invalid-URL errors, `--debug` and `--dry-run` carry no user info.
- The launcher sends the SSO token only to the context's saved URL; changing the URL logs out of the old one first.
- Inference auth: SSO token, else virtual key. Management: management key, else session token.
- Refresh retries once; the rotated refresh token is stored first, under a per-context file lock.
- Destructive resource and `api call` actions need `--yes` or `--dry-run`; raw `request` does not.
- Self-update refuses a binary without a matching SHA-256. Only a release build (a `vX.Y.Z[-pre]` tag) updates.

## Releases

A `v*` tag runs `.github/workflows/release.yml`: every CI gate, then GoReleaser (`.goreleaser.yaml`), then an
install of the published release on Linux, macOS and Windows. The tag is the only version source.
Assets: `bifrost_<os>_<arch>[.exe]`, `checksums.txt`, `install.sh`, `install.ps1`, `LICENSE`.
`internal/update` and the install scripts request these names; the latest tag is read from the
`releases/latest` redirect, which skips pre-releases. Only the highest version is marked latest.
For that version only, after the install check, the workflow deploys `website/` (Astro Starlight) to GitHub Pages
([ADR-0005](documents/architecture/adr/0005-publish-a-starlight-documentation-site-on-release.md)).

## Limitations observed

- `apis.BuildEndpoint` (harness launch, `configure`, MCP URL) does not enforce HTTPS.
- The launcher ignores global flags, `BIFROST_STATE_PATH` and `BIFROST_*` credential variables; it has no project selector.
- `auto_install_harness` and `auto_attach_mcp` are unused; MCP attach always runs in the launcher, never on direct launch.
- The launch banner says "Enterprise SSO" whenever a token exists, even if the harness uses the virtual key.
- Catalog tests and generation need the downloaded spec, pinned to an upstream commit in `scripts/fetch-openapi.sh`.
- Tab mode does not survive some malformed escape sequences from a harness, and loses a character split across two reads.
  Four of the seven fuzz targets find such inputs, so the weekly fuzz run fails until they are fixed.

## Checks

`scripts/check.sh` (module tidiness, 500-line file limit, `.golangci.yml` lint with formatting and vet, tests);
`scripts/check-full.sh` (adds race tests, build, `scripts/testconfigure.py`, `scripts/testinstall.py`, secret check, and lint, dead code,
vulnerability and licence checks for three OSes). CI (`.github/workflows/ci.yml`) runs them
([ADR-0002](documents/architecture/adr/0002-enforce-quality-gates-in-ci.md)).
Weekly, `fuzz.yml` fuzzes the terminal stream, endpoint and redirect code, and `upstream-drift.yml`
compares the operation catalog with upstream `dev`.
`scripts/auditmanagement.py` compares server routes with the catalog; it needs gateway and Enterprise source checkouts.
