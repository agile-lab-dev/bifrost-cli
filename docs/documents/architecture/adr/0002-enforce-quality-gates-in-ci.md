# ADR-0002: Enforce quality gates in CI

**Date**: 2026-12-25
**Status**: accepted
**Deciders**: CLI maintainers

## Context

The gates were gofmt, vet, tests, race tests, build and the subprocess suite.
No CI ran them. Lint reported 229 findings, and tests could rewrite the caller's real Codex config.

## Decision

Gates live in `scripts/check.sh` and `scripts/check-full.sh`, and CI runs those scripts.
Linux runs every gate; macOS and Windows run the tests. CI runs on pull requests, pushes to `main` and weekly,
with read-only permissions and actions pinned to commit SHAs.
Tools run as `go run module@version`, so `go.mod` gets no tool dependencies.

The policy arrives in seven pull requests; the scripts and workflows show what runs today.

- **Supply chain**: `go mod tidy -diff`, gitleaks, govulncheck (blocking), go-licenses with an allow-list.
- **Tests**: isolated from the caller's environment; race tests run shuffled.
- **Contracts**: tests for package dependencies against `ARCHITECTURE.md`, help, completion and usage errors,
  exit codes, harness completeness, credential leaks and package-variable assignment in tests.
- **Lint**: golangci-lint (gofumpt, errcheck, gosec, revive, staticcheck and others) and `deadcode`,
  for linux, darwin and windows. `//nolint` names the linter and a reason.
- **Size**: non-test, non-generated files up to 500 lines; `funlen` 100 lines and 60 statements; `gocyclo` 30.
- **Fuzzing and drift**: fuzz seeds run with the tests; weekly jobs fuzz and check the upstream `dev` spec.

Every existing finding is fixed; there is no baseline of accepted old findings.
A gate is not weakened to get a green run.

## Alternatives Considered

### Alternative 1: Ratchet on new code only
- **Pros**: small diffs, easier porting from upstream.
- **Cons**: old findings stay.
- **Why not**: the maintainers chose to fix everything.

### Alternative 2: Stricter or default size limits
- **Pros**: smaller, simpler functions.
- **Cons**: `funlen` 60/40 means 37 rewrites instead of 15; complexity 10 means 90 functions instead of 10.
- **Why not**: too much rewriting for the gain.

### Alternative 3: `depguard` for layering
- **Pros**: no test code to maintain.
- **Cons**: does not check `ARCHITECTURE.md`.
- **Why not**: a test against the document covers layering and keeps the document honest.

### Alternative 4: Coverage threshold
- **Pros**: forces tests for new code.
- **Cons**: package coverage ranges from 0% to 85%.
- **Why not**: one threshold fits none of them.

## Consequences

### Positive
- Local and CI gates are the same scripts.

### Negative
- Large cleanup diffs make porting upstream changes harder.
- The gates need network access.

### Risks
- A new advisory blocks unrelated pull requests until Go or the module is bumped.
- gitleaks scans every ref, so a finding on any branch fails every run until the branch is deleted
  or `.gitleaksignore` lists the finding.
- A failing run does not block a merge until the maintainers make the checks required on `main`.
