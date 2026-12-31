# Architecture

Bifrost CLI (`github.com/maximhq/bifrost/cli`, binary `bifrost`): an interactive launcher for coding agents
("harnesses") plus a non-interactive management and inference client for a Bifrost gateway.

## Package map (`internal/` unless noted)

| Package | Responsibility |
| --- | --- |
| `main.go` | Build `command.Runner`, run it, map the error to an exit code |
| `command` | Command tree, global flags, context and credential resolution, resources, `api`, `auth`, `configure` and receipts |
| `app` | Interactive launcher loop around chooser, install, MCP attach and launch |
| `runtime` | Child env and argv, PTY passthrough |
| `harness` | Harness registry, temporary and persistent native config, Claude role models, project headers |
| `client` | Gateway HTTP transport: auth modes, refresh-and-retry, streaming, URL safety |
| `browserauth` | Browser PKCE sign-in, token refresh and logout calls |
| `sessionauth` | SSO token persistence, cross-process refresh lock |
| `agentapi` | Typed `/api/agent/*` calls (usage summary, assigned virtual keys) |
| `secrets` | OS keyring access |
| `resolve` | Which context, gateway URL, model, credentials and project apply, and the move of the legacy virtual key, for `command` and `app` |
| `config` | `config.json`, `state.json`, `WriteAtomic`, project selector and `.bifrost.yaml` |
| `operations` (+ `gen`) | Generated operation catalog and its generator |
| `output` | table / json / yaml / raw rendering |
| `apis` | Base URL joining and printing, `/v1/models` parsing |
| `ui/tui`, `ui/logo` | Bubble Tea chooser and confirm dialogs; logo |
| `installer` | npm install of harnesses |
| `mcp` | The gateway MCP server in Claude Code: per-launch config, the user-scope entry and removal of saved keys |
| `update` | Version check and checksum-verified self-update from GitHub Releases |
| `worktree` | The worktree flow table, its engine and the git commands |
| `envvar` | Names and descriptions of the `BIFROST_` environment variables |
| `testenv` | Test-only: temporary home, caller variables cleared, generated doc blocks |

## Dependencies (internal imports only, "A -> B" = A imports B)

```
main        -> command
command     -> app, runtime, harness, client, browserauth, sessionauth, secrets, config, mcp,
               agentapi, apis, operations, output, update, envvar, worktree, resolve
app         -> runtime, harness, client, browserauth, sessionauth, secrets, config,
               apis, ui/tui, installer, mcp, update, envvar, worktree, resolve
runtime     -> harness, config, apis, envvar, mcp
ui/tui      -> config, harness, apis, ui/logo, worktree
mcp         -> harness, apis
resolve     -> client, config, secrets, envvar
installer   -> harness
harness     -> config, envvar
agentapi    -> client
client      -> secrets, apis
browserauth -> client
sessionauth -> browserauth, config, secrets
update      -> config, envvar
```

`apis`, `config`, `secrets`, `operations`, `operations/gen`, `output`, `ui/logo`, `testenv`, `envvar`, `worktree` import no internal package.
`architecture_test.go` fails when an import on any OS and this graph differ.

## Main flows

**Dispatch** (`command/root.go`, `Runner.Run`)
1. No args, or a first arg that is a [launcher flag](../website/src/content/docs/start/launcher.md#flags) -> launcher.
2. Global flags are extracted up to `--` or a harness name, also after `run`; after a harness name everything belongs to
   it. `run <agent>` is then the alias `<agent>`, and both go to `runHarness`; launcher flags before an agent name
   become its flags or are refused.
3. `--help`/`-h` after a command or action in `actionUsage` prints its usage and returns.
4. `help`, `version`, `update`, `launch`, `context`, `completion`, offline `api`/`resources`/help need no gateway.
5. Otherwise: `commandSpecs`, then `resourceRegistry`.
6. `resolveEnvironment` loads only the credential kinds the command declares. `resolve` picks the context and the URL.

**Interactive launcher** (`app.App.Run`)
1. Load `state.json` and `config.json`; pick the context, gateway URL, model and credentials with `resolve`, as a
   direct launch does ([ADR-0018](documents/architecture/adr/0018-resolve-launches-by-one-precedence.md)). For the
   current context, move a `virtual_key` found in config into the keyring.
2. Open the chooser before anything slow answers. The update check, agent versions and gateway check run while it is open, as
   commands whose answers fill in the rows ([ADR-0015](documents/architecture/adr/0015-load-launcher-checks-in-place.md)).
   A newer version is a notice; `y` leaves the chooser to install it.
   The chooser asks `checkGateway` (`/v1/models`, SSO discovery) about the chosen URL and key; a rejection blocks choosing and
   starting agents ([ADR-0010](documents/architecture/adr/0010-block-the-launcher-until-the-gateway-accepts-the-caller.md)).
3. Loop: `tui.RunChooser` returns an `Exit` and the `Edits` -> save the edits (URL change, keyring, state, config), never an override -> act on the exit:
   quit, update, SSO login/logout, install, or `mcp.AttachBestEffort` -> `runtime.LaunchSpec`. A Claude launch passes the
   MCP server in a temporary `--mcp-config` file
   ([ADR-0017](documents/architecture/adr/0017-supply-claude-codes-mcp-server-per-launch.md)). The chooser stores nothing, and edits that
   cannot be saved reopen it ([ADR-0009](documents/architecture/adr/0009-model-launcher-choices-as-data.md)).
   The chooser only records the chosen worktree. The Start half of the `worktree` flow creates it before the
   launch; the agent runs in that directory, and MCP is prepared there.
4. `runtime.RunInteractive`; on exit, back to the chooser.

**Worktree flow** (`worktree/flow.go`, [ADR-0011](documents/architecture/adr/0011-start-coding-agents-in-git-worktrees.md))
- A table of screens, queries and actions. The launcher sends its keys through it, `bifrost run <agent> --worktree`
  answers it in advance, and the [docs diagram](../website/src/content/docs/guides/worktrees.md) is generated from it.
- The chosen worktree lasts until the launcher closes and is never saved. On the command line, the gateway
  check runs before the flow.
- Deleting from the list is the one git change made before launch, through the `WorktreeFlow.Remove` callback.

**Harness launch** (`bifrost run X` / `bifrost X`, and the launcher)

The project is that of the flags, else of `.bifrost.yaml` at the root of the checkout; the launcher's choice replaces it
([ADR-0021](documents/architecture/adr/0021-read-a-repositorys-project-from-a-committed-file.md)).
1. Direct only: without `--context`, `BIFROST_CONTEXT` or a URL override, save the `default` context when there is
   none, `config.json` has a `base_url` and the keyring can be read, and move a `virtual_key` found in the default `config.json` into the keyring (`command/legacykey.go`).
   Then, unless `--skip-verify`, check the binary and `GET /v1/models`. The launcher checks the binary on Start.
   Both refuse an agent older than its `MinVersion`, before a worktree is created; so does `configure`.
   Both then call `mcp.AttachBestEffort`, with its messages on stderr for a direct launch.
2. Claude gets `AuthCommand` as `apiKeyHelper` in its temporary `--settings` file, for an
   SSO token or a virtual key
   ([ADR-0014](documents/architecture/adr/0014-supply-claude-code-credentials-from-a-helper.md)).
   Copilot gets `AuthCommand` as `apiKeyCommand` in its temporary `providers.json`, for an SSO token or a virtual key
   ([ADR-0013](documents/architecture/adr/0013-supply-copilot-credentials-from-a-command.md)).
   Pi gets the command's arguments in `BIFROST_PI_AUTH_COMMAND`, for an SSO token or a virtual key; `BIFROST_PI_AUTH_DIR`
   limits them to the launch's agent directory
   ([ADR-0012](documents/architecture/adr/0012-supply-pi-credentials-from-an-extension.md)).
   Codex gets `AuthCommand` as `model_providers.bifrost.auth` in its temporary `config.toml`, for an SSO token or a
   virtual key ([ADR-0019](documents/architecture/adr/0019-supply-codex-credentials-from-a-command.md)).
   OpenCode gets `AuthCommand` with `--format=json` as `identities.bifrost` in its temporary config, which a launch
   writes only with a model
   ([ADR-0020](documents/architecture/adr/0020-supply-opencode-credentials-from-a-command.md)).
3. `PrepareCommand`: `BuildEnv` -> `Harness.PreLaunch` -> Claude role env -> project headers -> temporary Claude `--settings`.
   Pi, OpenCode and Copilot writers ask `LaunchSpec.Models` for the gateway's chat models, which fetches `/v1/models` on first
   use (`app.ModelLookup`).
4. Run in a PTY (Windows: piped stdio); run cleanups.

**Persistent configure** (`command/agentconfig.go`; an SSO session or virtual key)
1. Snapshot native files (`NativeConfigPaths`) into `receipts/<context>-<agent>.json`, `pending: true`.
2. Release other contexts' Claude role models, then `WriteCommandConfig` or `WriteHelperConfig`
   (Pi and OpenCode fetch the model list),
   project headers, this context's role models. For Claude, then save the user-scope MCP server with
   `claude mcp`; the receipt records it, and `unconfigure` removes it while unchanged.
3. Failure: roll back to the pre-attempt state. Success: record SHA-256 hashes, clear `pending`.
4. `unconfigure` restores originals; changed files or a pending receipt need `--force`.

**VS Code configure** (`command/vscode.go`, writer `harness/vscode.go`; SSO session or virtual key)
1. `vscode` is not in the harness registry, so it has no launcher row.
2. List `/v1/models` and rewrite the `Bifrost` provider in `chatLanguageModels.json`; other providers stay raw JSON.
3. The receipt holds only the original `Bifrost` entry. `unconfigure` restores that entry and keeps its current
   `apiKey` and `settings` ([ADR-0001](documents/architecture/adr/0001-restore-vscode-configuration-per-entry.md)).
4. No credential is written: the user sets the key in VS Code.

**Copilot configure** (`command/copilot.go`, writer `harness/copilot.go`; SSO session or virtual key)
1. Copilot is in the harness registry, but has its own writer.
2. Rewrite the `bifrost` provider and its models in `providers.json`, and `model` in `settings.json`. The provider
   holds `apiKeyCommand`, never a credential.
3. The receipt holds only the original entry and model. `unconfigure` restores them
   ([ADR-0006](documents/architecture/adr/0006-restore-copilot-cli-configuration-per-entry.md)).

## Extension points

**Harness**
- Add an entry to `all` in `harness/harness.go`.
- `AuthCommand` and `WriteCommandConfig` give the agent a command instead of a credential.
- `PreLaunch` returns extra env plus cleanup; `configure` needs a matching case in `NativeConfigPaths`.
- `MinVersion` refuses an older installed agent; `InstallArgs` adds npm flags.
- Project support: `ValidateProject`, `WriteProjectConfig`, `runtime/project.go`.
- Every agent needs an npm `InstallPkg`, and `WriteCommandConfig` or `CredentialCommand`: a launch puts no credential
  in its environment, and removes the inherited `APIKeyEnv` and `AgentTokenEnv`.
- `CredentialCommand` stores a credential command in the agent's settings, at `configure` and launch, through
  `WriteHelperConfig` or a per-entry writer; `PerEntryConfigure` marks a `configure` with its own writer.
- Also update `helpCommands`, `AGENTS` and `config_paths()` in `scripts/testconfigure.py`, and `HARNESS_SOURCES.md`.

**Management resource**
- Add to `coreResources` (`command/resource_core.go`) or `platformResources` (`command/resource_platform.go`),
  using `crudActions`, `withActions`, etc. Set `Auth` and `Destructive`. `resourceRegistry` merges both.
- Each route must be in `operations.Catalog` (see Operation) or in `knownPublicCatalogGap` (`command/root_test.go`).
- Dispatch, help, `resources` and completion read the registry; help renders the hand-written `helpCommands`.

**Operation**
- Public routes come from `operations/openapi.json` (downloaded by `scripts/fetch-openapi.sh`); others go in `operations/management.json`
  (unique `operationId`, `x-cli-auth`, `x-cli-destructive`; a route in both fails generation).
- An operation is destructive when it is a DELETE, carries `x-bifrost-destructive` or `x-cli-destructive`, or is in
  `destructiveOperationIDs` (`operations/gen/main.go`). Its resource action sets `Destructive` to match.
- `scripts/build.sh` fetches and regenerates; never edit `catalog.gen.go`.

**Built-in command**: `commandSpecs` (or the switch in `Run`), `builtInCompletionCommands`, `helpCommands`. List a command or action without a flag set in `actionUsage`.

## Public contracts

- **CLI**: `bifrost help` lists commands. The [CLI reference](../website/src/content/docs/reference/cli.md) lists
  global flags and exit codes, [Coding agents](../website/src/content/docs/guides/coding-agents.md) the agent names.
- **Files** in `~/.bifrost/`: `config.json` (`base_url`, `default_harness`; legacy `virtual_key`),
  `state.json` (contexts, selections, Claude role models, update check), `receipts/`, `locks/`.
  `receipts/` and `locks/` sit beside the state file, so `BIFROST_STATE_PATH` moves them.
  Directories Bifrost creates for these files are 0700.
- **Project file** `.bifrost.yaml`, at a repository root: `project-id` or `project-name`, never a URL, credential or command.
- **Native files written by `configure`**: see `NativeConfigPaths`.
<!-- generated:keyring -->
- **Keyring**: service `bifrost-cli`, account `profile:<context-id>:<kind>`; kinds `virtual-key`, `management-key`, `session-token`, `agent-token`, `agent-refresh-token`, `agent-token-expiry`, `agent-user`, `agent-virtual-key-id`.
<!-- /generated -->
- **Env read**: the [environment table](../website/src/content/docs/guides/contexts.md), plus the internal ones below.
<!-- generated:internal-env -->
- **Internal env**: `BIFROST_SESSION`, `BIFROST_STATE_PATH`, `BIFROST_CLAUDE_ROLE_ENV`, `BIFROST_PI_AUTH_COMMAND`, `BIFROST_PI_AUTH_DIR`.
<!-- /generated -->
- **Env set for harnesses**: `BIFROST_SESSION`, `BIFROST_BASE_URL`, `BIFROST_CONTEXT`, `BIFROST_STATE_PATH`,
  `BIFROST_MODEL`, `BIFROST_CLAUDE_ROLE_ENV`, plus per-harness URL, key and model variables.
- **Gateway**: `x-bf-vk`, `Authorization: Bearer`, `x-bf-agent-vk-id`, `x-bf-project-id|name`,
  `X-Bifrost-Agent` and `X-Bf-App` (SSO inference); response `x-bf-agent-auth` marks a rejected session and triggers refresh.

## Invariants

- Secrets live in the keyring, not in `state.json`; `SaveConfig` blanks `virtual_key`. Exceptions below.
  - `configure` writes no credential into native files; receipts (0600) hold original contents.
  - Temporary harness config carries no credential: every agent uses a credential command.
    Every launch drops an exported `BIFROST_VIRTUAL_KEY` or `BIFROST_AGENT_TOKEN` that is not the selected one.
  - `auth print-token` writes a token to stdout by design.
  - `configure vscode` copies the virtual key to the clipboard in an interactive terminal, unless `--no-clipboard`.
  - Claude's MCP server, per launch or saved by `configure`, gets its headers from `auth print-token --format headers`.
- The line editor writes Codex's `config.toml`. `go-toml` only validates it, before and after the edit: an invalid
  input or result is not written.
- `configure` never persists SSO tokens. For Claude it stores a `print-token` helper, never a credential
  ([ADR-0014](documents/architecture/adr/0014-supply-claude-code-credentials-from-a-helper.md)).
- A Claude launch passes a temporary `--settings` file that overrides the saved gateway, credential and models, and
  carries over the user's other settings, except the keys that the project's settings set.
- `client` and `browserauth` enforce the [HTTPS rule](../website/src/content/docs/guides/contexts.md); `client`
  redirects may not change host or effective port, and stop after 10 requests.
- Gateway errors redact the credential headers and base-URL credentials sent, and the secrets the CLI put in the body;
  a user's `--body`/`--file` is not inspected. URLs in request and invalid-URL errors, `--debug` and `--dry-run` carry no user info.
  Neither does any gateway URL that a command, the launcher or an agent launch prints; only the launcher's URL edit field
  shows it. The browser, the agents and the saved files get the URL as configured.
- The launcher sends the SSO token only to the URL in effect: the saved one; never to a typed
  one that is not saved. It takes no `--base-url` or `BIFROST_BASE_URL`.
- `client.Credentials.Inference` alone picks the inference credential. A request sent with the virtual key never
  refreshes the SSO session.
- The rotated refresh token is stored first, under a per-context file lock.
- Credential and URL order: [Precedence](../website/src/content/docs/guides/contexts.md#precedence). Request paths and
  `--yes`/`--dry-run`: [Management](../website/src/content/docs/guides/management.md).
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
- The launcher ignores `--debug`, `--timeout`, `--output` and `--quiet`.
- `auto_install_harness` and `auto_attach_mcp` are unused.
- Catalog tests and generation need the downloaded spec, pinned to an upstream commit in `scripts/fetch-openapi.sh`.

## Checks

[Development](../website/src/content/docs/reference/development.md) describes the check scripts and CI
([ADR-0002](documents/architecture/adr/0002-enforce-quality-gates-in-ci.md)).
Weekly, `fuzz.yml` fuzzes the endpoint and redirect code, and `upstream-drift.yml`
compares the operation catalog with upstream `dev`.
