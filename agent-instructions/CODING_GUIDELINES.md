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

## Tests

- Each new feature or bugfix has tests, using the standard `testing` package.
- Tests sit next to the code as `*_test.go`.
- Tests must not touch the user's real home, keyring or a live gateway.
- `app`, `command`, `harness` and `runtime` call `testenv.Main` from `TestMain`: it clears the caller's variables and sets
  a temporary home. Change the home with `testenv.SetHome`, which also covers Windows.
- Tests do not assign package-level variables; inject the dependency instead (`isolation_test.go`).
- Golden files in `internal/command/testdata` hold help, completion and usage errors. After an intended change,
  run `go test ./internal/command -run Golden -update`.
  `internal/runtime/testdata` holds tab frames and popups: `go test ./internal/runtime -run Render -update`.
- Fuzz targets check properties of the code that reads terminal output, URLs and paths. Their seeds run with
  `go test`. Run one with `go test -run '^$' -fuzz '^FuzzNormalize$' -fuzztime 60s ./internal/runtime`.
  List a new target in `fuzz.yml`, and commit a failing input from `testdata/fuzz` together with its fix.
- Process-level behaviour (configure, launch, exit codes) is covered by
  [scripts/testconfigure.py](../scripts/testconfigure.py).

## Definition of Done

- All quality gates in [Project commands](#project-commands) pass.
- Boundaries in [ARCHITECTURE.md](../docs/ARCHITECTURE.md) are met.
- `website/`, `README.md`, `HARNESS_SOURCES.md`, `docs/` and these guidelines match the change.
- A user-facing change adds a line to [changelog.md](../changelog.md).
- An architectural decision taken or changed is recorded as an ADR.
