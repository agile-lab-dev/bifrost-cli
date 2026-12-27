# Show help instead of running the command

## Goal

Fix issues #46 and #28. `--help` or `-h` after the commands below must print usage and change nothing.
Today `bifrost auth logout --help` logs out and `bifrost update --help` runs the self-update.

## Current state

`Runner.Run` (`internal/command/root.go`) shows offline help only when `--help` is the first argument after the
command (`isHelpRequest`). After an action, each handler must recognize it. Actions with a flag set do. These do not:

| Command | With `--help` |
|---|---|
| `update` | Runs the self-update; arguments are ignored |
| `auth logout`, `clear-selection`, `clear-virtual-key`, `clear-management-key` | Deletes the stored secret |
| `auth status`, `auth whoami` | Calls the gateway |
| `auth select-virtual-key` | Takes `--help` as a key ID |
| `config set default-model` | Saves `--help` as the default model |
| `config get`, `config unset` | Usage or unknown-key error, exit 1 |
| `completion` | `unsupported shell "--help"`, exit 1 (#28) |

## Approach

Add one table, `actionUsage`, in `root_help.go`. It maps a command (`update`, `completion`) or a command and action
(`auth logout`) to its usage line. `Run` looks it up right after parsing the global flags. If the command is in
the table and `--help` or `-h` is among the later arguments, it prints the usage and returns. This is before the
environment is resolved, so help needs no context, keyring or gateway.

| Command | Usage line |
|---|---|
| `update` | `Usage: bifrost update` |
| `completion` | `Usage: bifrost completion <bash\|zsh\|fish>` |
| `auth status`, `logout`, `whoami`, `clear-selection`, `clear-virtual-key`, `clear-management-key` | `Usage: bifrost auth <action>` |
| `auth select-virtual-key` | `Usage: bifrost auth select-virtual-key <id>` |
| `config get` | `Usage: bifrost config get [base-url\|default-model\|context]` |
| `config set` | `Usage: bifrost config set <base-url\|default-model> <value>` |
| `config unset` | `Usage: bifrost config unset <default-model>` |

Decided with the user: also cover `auth whoami`, `auth select-virtual-key`, `config` and `completion`.

Rejected:

- A check in each handler: it repeats the code, and the environment is resolved first, so help would need a gateway.
- Treating `--help` anywhere in any command as help: it would take the flag from agents (`bifrost claude --help`
  after wrapper flags) and hide the option lists that flag sets print.

## Impact

| Component | Impact | Files |
|---|---|---|
| `command` | Usage table and early check | `internal/command/root_help.go`, `internal/command/root.go` |
| CLI contract | `--help` prints usage and exits 0 for the commands above. Not breaking, except that `--help` can no longer be a `config set` value | same |
| Tests | New cases, golden file | `internal/command/root_test.go`, `golden_test.go`, `testdata/command-help.golden` |
| Docs | Help paragraph, dispatch flow, changelog | `website/src/content/docs/reference/cli.md`, `docs/ARCHITECTURE.md`, `changelog.md` |

## Risks

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| A new action without flags is added and not listed in the table | Med | Med | `docs/ARCHITECTURE.md` names the table under "Built-in command" |
| `Run` exceeds the `gocyclo` limit of 30 | Low | Low | The lookup is a helper, so `Run` gains one branch |
| A failing `update` test replaces a real binary | Low | High | The test uses build version `test`, which self-update refuses before any request |

## Acceptance criteria

AC-1 to AC-4 hold for both `--help` and `-h`.

### AC-1: Auth actions print usage and change nothing
**Given** a context with every kind of secret stored
**When** `bifrost auth <action> --help` runs, for each of the seven actions in the table
**Then** stdout is exactly its usage line, the exit code is 0, no secret is read, changed or deleted, and no request is sent

### AC-2: Update prints usage and does not update
**Given** a build with version `test`
**When** `bifrost update --help` runs
**Then** stdout is exactly `Usage: bifrost update` and the exit code is 0, not the `not a release build` error

### AC-3: Config actions print usage and save nothing
**Given** a context with default model `p/m`
**When** `config get --help`, `config set --help`, `config set default-model --help` and `config unset --help` run
**Then** each prints exactly its usage line with exit code 0, and `state.json` is unchanged

### AC-4: Completion prints usage
**When** `bifrost completion --help` runs
**Then** stdout is exactly `Usage: bifrost completion <bash|zsh|fish>` and the exit code is 0

### AC-5: Help works without a gateway
**Given** no context and no gateway URL
**When** `bifrost auth logout --help` runs
**Then** it prints the usage line with exit code 0

### AC-6: Commands without help still run
**Given** a stored management key
**When** `bifrost auth clear-management-key` runs
**Then** the key is deleted; `bifrost completion` without a shell still exits 1

## Tasks

- [x] T1: Add tests for AC-1 to AC-6. AC-1 to AC-5 fail; AC-6 passes as a regression guard
- [x] T2: Add `actionUsage` and the check in `Run` (depends on T1): AC-1 to AC-6
- [x] T3: Add the commands to `TestGoldenOutput` and update `command-help.golden` (depends on T2)
- [x] T4: Rewrite the help paragraph in `cli.md`: remove the logout and update warning, and say that where a command
  takes an ID or path, `--help` goes after it. Update the dispatch flow and "Built-in command" in
  `ARCHITECTURE.md`. Add a `[fix]` line to `changelog.md`
- [x] T5: Run `scripts/check-full.sh` and `scripts/check-docs.sh` (depends on T2 to T4)

The pull request closes #46 and #28.

## Added during review

Decided with the user:

- `context` actions also treat `--help` after an argument as help, except `add` and `delete`, which have a flag set
  (`contextcmd.go`). `context set-model <role> --help`, `unset-model` and `use` acted before.
- `-help` and `--h` stay unhandled, so `auth logout -help` still logs out.

## Out of scope

- `--help` in place of a required ID or path: `teams get --help` and `request GET --help` send a GET request,
  `credentials list --help` too. `teams delete --help` and `virtual-keys rotate --help` are refused without `--yes`.
- `usage <view> --help`, `api describe --help`, `api call --help` and `resources describe --help`: they fail with an
  error and send nothing.
- `auth login`, `print-token` and `set-*`: they have a flag set that prints help, but still need a gateway URL, and
  `login` and `set-*` a named context.
- `version --help` prints the version.
- Rejecting other unexpected arguments, such as `auth logout extra`.
