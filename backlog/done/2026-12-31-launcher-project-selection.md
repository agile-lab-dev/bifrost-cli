# Project selection in the launcher and `.bifrost.yaml`

Issue [#106](https://github.com/agile-lab-dev/bifrost-cli/issues/106).

Status: **approved** (December 31, 2026). Implemented.

## Goal

Choose a project in the launcher, and read a repository's project from a committed file for every agent launch.

**Done when:** the launcher, `bifrost <agent>` and `bifrost run <agent>` give each agent the same project from
`.bifrost.yaml`, and the launcher can replace or clear it until it closes.

## Current state

- The launcher takes `--project-id` and `--project-name` and has no project row (#105).
- `configure` writes user-wide files (`NativeConfigPaths`), such as `~/.claude/settings.json`.
- `go.yaml.in/yaml/v3` is already a dependency. `~/.bifrost/` is a directory, hence the name `.bifrost.yaml`.

Tested on December 31, 2026 against an Enterprise gateway, with an SSO session and no management key:

| Request | Result | Consequence |
|---|---|---|
| `GET /api/governance/projects` | 401 | The launcher cannot list projects |
| `GET /api/agent/projects` | 404 | No user-scoped route exists |
| `GET /v1/models` with an invented project name | 403, type `access_blocked` | The gateway check can validate a project |

A real project and a virtual key were not tested.

## Behaviour

### File

```yaml
project-id: 7f3c2a10-customer
# or
project-name: customer-alpha
```

- It is read from the root of the checkout where Bifrost starts, even when another worktree is chosen. Outside a
  repository there is no file.
- Both keys set, invalid YAML or an empty value is an error. An unknown key is a warning.
- The value passes `harness.ValidateProject`, as the flags do.
- The file must never hold a gateway URL, a credential or a command: a cloned repository could then redirect a token.

### Precedence

1. Choice in the launcher's picker, including `none`
2. `--project-id` or `--project-name`
3. `.bifrost.yaml`
4. No project

### Commands

- The file pre-fills the launcher and applies at once: Start uses it without opening the picker.
- Direct launches apply it and print `Project X from .bifrost.yaml` on stderr.
- `configure` ignores it and prints a note that names the flag to pass. With a project flag there is no note.
- `chat`, `infer` and `request` ignore it.

### Launcher

```
  AGENT ──────────────────────────────────────────────────────
  w  Worktree        none
  p  Project         customer-alpha  from .bifrost.yaml
  h  Harness         Claude Code 2.1.0
  m  Model           claude-opus-5-6
  c  Claude models   2 set
```

```
╭─ Project ────────────────────────────────────────────────╮
│ filter: customer-alpha█                                  │
│ from .bifrost.yaml                                       │
│                                                          │
│   none                                                   │
│   Use ID "customer-alpha"                                │
│ ● Use name "customer-alpha"                              │
╰──────────────────────────────────────────────────────────╯
```

- The row appears when the gateway offers SSO, or a flag or the file sets a project.
- The picker is pre-filled with the current project. It says that projects cannot be listed yet, and sends no list
  request.
- `Enter` checks the value with `/v1/models`. A refusal keeps the picker open with the gateway's message; success
  reloads the models.
- A project refused on the Ready screen blocks Start, but `p` still works. It looks like a rejected credential: see
  [Known limitations](#known-limitations).
- A choice lasts until the launcher closes. It is never saved and never listed as unsaved.

## Impact

| Component | Impact |
|---|---|
| `config` | Parse and validate `.bifrost.yaml` |
| `resolve` | One function applies the flag, the file, or none; callers pass the git root |
| `command` | Direct launches use it; `configure` prints the note |
| `app` | The chosen project reaches the gateway check, the model list and the launch |
| `ui/tui` | Row order, `p` key, picker, messages |
| Docs | `start/launcher.md`, `guides/{projects,contexts,coding-agents}.md`, `docs/ARCHITECTURE.md`, `changelog.md`, a new ADR |

## Risks

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| The extra row does not fit 24 lines | Med | Low | `TestReadyScreenFits` (AC-6) |
| A header saved by `configure --project-name` applies when the picker says `none` | Low | Med | Documented; not changed here |

## Known limitations

- The launcher does not tell a refused project from a rejected credential: both can return 403, and the response to a
  revoked credential is not known. On the Ready screen, a project refused from a flag or the file therefore shows the
  gateway as `rejected` and asks for a key or a sign-in. `p` still changes the project.

## Acceptance criteria

### AC-1: the file is parsed strictly
**Given** a file with an ID, a name, both, an empty value, invalid YAML, an unknown key or a control character
**When** it is read
**Then** an ID or a name gives a project, an unknown key warns, and the others fail with an error that names the file.

### AC-2: precedence
**Given** a file and a project flag
**When** an agent starts from any of the three forms
**Then** the flag's project is used. Without the flag, the file's is used.

### AC-3: the three forms are equal
**Given** a file at the git root and a start in a subdirectory
**When** each agent starts from the launcher, `bifrost <agent>` and `bifrost run <agent>`
**Then** each gets the same project header, and direct launches name the project and the file on stderr.

### AC-4: `configure` ignores the file
**When** `bifrost configure <agent>` runs in that repository
**Then** the native files hold no project from the file, and a note names the flag to pass. With a project flag, the
flag is written and there is no note.

### AC-5: other commands ignore the file
**When** `chat`, `infer` or `request` runs in that repository
**Then** no project header is sent.

### AC-6: the Ready screen
**Given** a repository and a gateway that offers SSO
**Then** Worktree and Project are the first AGENT rows, the project shows its source, and the screen fits 24 lines.
Without SSO, a flag or a file, the Project row and its key are absent.

### AC-7: choosing a project
**Given** the picker
**When** the user enters an ID or a name that the gateway accepts
**Then** the row shows it, the models are reloaded, and Start uses it instead of the flag or the file.
`none` starts without a project. After the launcher closes, nothing is saved.

### AC-8: a refused project
**Given** a project that the gateway refuses
**When** it is chosen in the picker
**Then** the picker stays open with the gateway's message.
**When** it comes from a flag or the file
**Then** Start is blocked and `p` works.

## Tasks

Each starts with a failing test.

- [x] T1: parse the file in `config`. AC-1
- [x] T2: precedence in `resolve` (depends on T1). AC-2
- [x] T3: direct launches and the `configure` note (depends on T2). AC-2 to AC-5
- [x] T4: `app` passes the chosen project to the gateway check, the model list and the launch (depends on T2). AC-7, AC-8
- [x] T5: rows, key, picker and messages in `ui/tui` (depends on T4). AC-6 to AC-8
- [x] T6: parity test for the file (depends on T3, T4). AC-3
- [x] T7: docs, changelog and an ADR for the file and why `configure` ignores it (depends on T3, T5)

## Out of scope

- Listing projects in the picker. It needs a user-scoped gateway route; ask upstream, then fill the picker.
- A `--no-project` flag.
- Telling a refused project from a rejected credential (see Known limitations).
- Other keys in `.bifrost.yaml`.

## Decisions

Approved by the user:

1. The picker stays, although it cannot list projects yet.
2. A choice in the launcher lasts until it closes.
3. The row is shown only when the gateway offers SSO, or a flag or the file sets a project.
4. Worktree, then Project, are the first rows.
5. The file pre-fills and applies, in the launcher and in direct launches. Flags have priority.
6. `configure` ignores the file and prints a note.
7. Telling the two refusals apart is left as a known limitation.
