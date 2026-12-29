# Coding guidelines

## Technology stack

- Go (version in [go.mod](../go.mod)), module `github.com/maximhq/bifrost/cli`
- Python 3.11+, standard library only, for `scripts/`, run with `uv`

## Development setup

`scripts/build.sh` builds `bin/bifrost`. Run other Go commands with `GOWORK=off`.
Tests of `internal/operations` need `scripts/fetch-openapi.sh` to have run once.

## Project commands

The quality gates.

- `scripts/check.sh [--fix]`: `go mod tidy -diff`, file size, fetch `openapi.json`, `golangci-lint` on the host
  (formatting and vet included), tests. `--fix` rewrites formatting.
- `scripts/check-full.sh`: `check.sh`, shuffled race tests, `build.sh`, subprocess integration suite, install script tests,
  `gitleaks` on the git history, and `golangci-lint`, `deadcode`, `govulncheck` and `go-licenses` for linux, darwin and windows.
  Run it before a pull request.

CI ([ci.yml](../.github/workflows/ci.yml)) runs `check-full.sh` on Linux, and the tests and install script tests on macOS and Windows,
for pull requests, pushes to `main` and weekly.
A separate CI job runs `scripts/check-docs.sh`, which builds the documentation site and fails on a broken internal link.
It is not part of `check-full.sh`, so Go changes need no Node.
The policy is in [ADR-0002](../docs/documents/architecture/adr/0002-enforce-quality-gates-in-ci.md).

Two more workflows run weekly and on manual dispatch:
[fuzz.yml](../.github/workflows/fuzz.yml) fuzzes each target for 60 s and uploads a failing input;
[upstream-drift.yml](../.github/workflows/upstream-drift.yml) regenerates the catalog from upstream `dev`,
or from its `ref` input, and fails when `catalog.gen.go` or a test differs.

The gates need network access for `openapi.json`, the tools and the vulnerability database.

---

Version control: see [VERSION_CONTROL.md](VERSION_CONTROL.md).

---

## Coding rules

- Match the surrounding code. Keep it `gofumpt` clean.
- Keep a Go file within 500 lines, and a function within 100 lines, 60 statements and cyclomatic complexity 30
  (`funlen`, `gocyclo`). Test files and generated files are exempt.
- Fix lint findings. A `//nolint` names the linter and a reason ([.golangci.yml](../.golangci.yml)).
- Exported and non-trivial functions carry a short Go doc comment.
- Wrap errors with context: `fmt.Errorf("...: %w", err)`.
- Do not print, log or persist credentials, except as listed in
  [ARCHITECTURE.md § Invariants](../docs/ARCHITECTURE.md#invariants). Stored secrets go in the OS keyring (`internal/secrets`).
- Do not edit `internal/operations/catalog.gen.go` by hand. Edit
  `internal/operations/management.json` and run `scripts/build.sh`.

## Design rules

Each rule comes from a defect found in review.

- **Behaviour matches the words.** A key, flag or label that says `cancel`, `quit` or `save` does what it says. Cancel
  restores what it changed. Quit, cancel and error paths either save or discard unsaved input, and show which.
- **A failed read is never a delete.** Write a secret only when the user changed it. A failed write is shown to the user,
  not only logged.
- **Removing a feature removes everything in one change:** code, tests, config, env vars, docs and generated files.
  A search for its name finds nothing outside history.
- **Every loop returns.** A loop that waits on a channel returns when the channel closes. It never spins on a closed one.
- **Input is bounded.** Terminal, network and file input has a size cap before it is buffered.
- **Keep the safety limits of a library you replace.** A custom redirect policy keeps the standard hop limit.
- **Every exit path cleans up.** Temporary files, locks and child processes are released on normal exit, errors and signals.
- **A documented key or flag is wired and tested.** The docs are generated from the code where possible.
- **Enums over booleans.** A state or a condition is a named type, so flags cannot contradict each other and a new case
  needs no new field. Name what is required, not one boolean per cause: `requires []prerequisite`, not `gated bool`.
  A `bool` is only for an independent yes/no fact.
- **The test is the linter.** A defect that escapes every stock gate — `staticcheck`, `depguard`, `deadcode`, review —
  because no linter can see its shape, becomes a named invariant with a test that reads the sources (`go/ast`, or a
  regexp where that is enough), next to [architecture_test.go](../architecture_test.go). Keep the rule in a test, not in
  a custom lint plugin or a new CI tool: it runs in `go test ./...`, needs no pinned build, and fails in the package that
  owns the invariant. `TestMsgClosuresAreCentralizedAndDoWork` is the example: a command closure that packages its inputs
  and never calls the capability it captured is invisible to every gate, because tests assert a command was sent and
  never run it.

### Terminal UI (Bubble Tea)

[ADR-0009](../docs/documents/architecture/adr/0009-model-launcher-choices-as-data.md) has the reasons.

- Inputs and cursors are drafts. Enter copies a draft to `chosen`, and nothing else does, so Esc has nothing to restore.
- The chooser stores nothing. It returns an `Exit` and the `Edits`, and `app` saves the edits before it acts on the exit.
- A new choice, exit, prompt, text field or Ready row is a row in `choices`, `exitRules`, `prompts`, `fieldSpecs` or
  `summaryRows`.
- A model reaches the outside only through `commands`, whose functions return a `tea.Cmd`. Never keep a plain callback in a model.
- Every `func() tea.Msg` lives in `chooser_commands.go` and its body calls something. A test reads the sources and fails
  on a closure built elsewhere or on a wrapper that runs nothing (`TestMsgClosuresAreCentralizedAndDoWork`).
- `depguard` keeps the Charm packages inside `internal/ui`, and `os/exec` and `net/http` out of it.

## Tests

- Each new feature or bugfix has tests, using the standard `testing` package.
- Tests sit next to the code as `*_test.go`.
- Tests must not touch the user's real home, keyring or a live gateway.
- `app`, `command`, `harness` and `runtime` call `testenv.Main` from `TestMain`: it clears the caller's variables and sets
  a temporary home. Change the home with `testenv.SetHome`, which also covers Windows.
- Tests do not assign package-level variables; inject the dependency instead (`isolation_test.go`).
- Golden files in `internal/command/testdata` hold help, completion and usage errors. After an intended change,
  run `go test ./internal/command -run Golden -update`.
- Fuzz targets check properties of the code that reads URLs and paths. Their seeds run with
  `go test`. Run one with `go test -run '^$' -fuzz '^FuzzBuildEndpoint$' -fuzztime 60s ./internal/client`.
  List a new target in `fuzz.yml`, and commit a failing input from `testdata/fuzz` together with its fix.
- Process-level behaviour (configure, launch, exit codes) is covered by
  [scripts/testconfigure.py](../scripts/testconfigure.py).

## Definition of Done

- All quality gates in [Project commands](#project-commands) pass.
- Boundaries in [ARCHITECTURE.md](../docs/ARCHITECTURE.md) are met.
- `website/`, `README.md`, `HARNESS_SOURCES.md`, `docs/` and these guidelines match the change.
- A user-facing change adds a line to [changelog.md](../changelog.md).
- An architectural decision taken or changed is recorded as an ADR.
