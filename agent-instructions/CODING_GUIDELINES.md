# Coding guidelines

## Technology stack

- Go (version in [go.mod](../go.mod)), module `github.com/maximhq/bifrost/cli`
- Python 3.11+, standard library only, for `scripts/`, run with `uv`

## Development setup

`scripts/build.sh` builds `bin/bifrost`. Run other Go commands with `GOWORK=off`.
Tests of `internal/operations` need `scripts/fetch-openapi.sh` to have run once.

## Project commands

The quality gates.

- `scripts/check.sh [--fix]`: fetch `openapi.json`, format, vet, tests. `--fix` rewrites formatting.
- `scripts/check-full.sh`: `check.sh`, race tests, `build.sh`,
  subprocess integration suite. Run it before a pull request. No CI runs it.

The gates need network access to download `openapi.json`.

---

Version control: see [VERSION_CONTROL.md](VERSION_CONTROL.md).

---

## Coding rules

- Match the surrounding code. Keep it `gofmt` clean.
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
- Process-level behaviour (configure, launch, exit codes) is covered by
  [scripts/testconfigure.py](../scripts/testconfigure.py).

## Definition of Done

- All quality gates in [Project commands](#project-commands) pass.
- Boundaries in [ARCHITECTURE.md](../docs/ARCHITECTURE.md) are met.
- `README.md`, `HARNESS_SOURCES.md`, `docs/` and these guidelines match the change.
- A user-facing change adds a line to [changelog.md](../changelog.md).
- An architectural decision taken or changed is recorded as an ADR.
