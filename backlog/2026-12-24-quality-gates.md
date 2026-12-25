# Quality gates

## Goal

Port the faro toolkit's quality gates to this Go CLI and run them in GitHub Actions.
Add gates for architecture and CLI contracts. Start from a clean baseline: fix every finding.

## Current state

- `scripts/check.sh`: gofmt, vet, test. `check-full.sh`: race, build, `testconfigure.py`. No CI, `main` unprotected. No `docs/facts` or `docs/documents` notes.
- Lint with the [config below](#lint-configuration): 229 findings across linux, darwin, windows (218 darwin, 157 windows): errcheck 72, revive 43, gosec 34, funlen 15, forbidigo 15, gocyclo 10, staticcheck 10, noctx 9, gofumpt 8, unused 8, errorlint 2, nolintlint 2, ineffassign 1.
- 11 non-test files over 500 lines. 10 functions dead on every OS they compile on.
- govulncheck: 4 reachable stdlib vulnerabilities on Go 1.27.4, none on 1.27.5.
- gitleaks: 1 finding (`.mcp.json` client ID). go-licenses: fails on windows (`go-localereader` has no licence file).
- `go test` reads the caller's env: with `CODEX_HOME` set it rewrites the real Codex config; inside a Bifrost session 48 `command` tests fail.
- Windows: 19 tests would write into the real profile; a CRLF checkout breaks gofmt and the catalog test.
- Never run on Linux (Docker down) or Windows. The first CI run is the verification.

## Approach

Seven PRs in order, each leaving the gates green. Tools run as `go run module@version`
(per OS: `go run -exec "env GOOS=$os"`), so `go.mod` gets no tool dependencies.

If a Linux or Windows failure, or a fuzz finding, needs a production behaviour change that
this plan does not list, stop and ask. Do not weaken the test to get green.

Rejected:
- Ratchet on new code only: you chose to fix everything.
- `depguard`: the test against `ARCHITECTURE.md` covers layering and keeps the doc honest.
- Coverage threshold: package coverage ranges 0-85%.
- `go list` in the architecture test: its result is cached, so a violation can pass.
- funlen default 60/40: 37 rewrites against 15 at 100/60.

## Confirm at approval

Choices made beyond your answers. Say so to change any of them.

1. Complexity limit is 30 (10 functions to refactor), not faro's 10 (90 functions). faro's argument, return and branch limits are not ported.
2. Redaction also covers secrets the CLI puts in request bodies, and user:password in the base URL (T6).
3. Not fixed: in-app update from `--tabs` mode restarts without running tab cleanups (temp harness configs, Antigravity lock).
4. Not fixed: `ESC[4:0m` (underline off) turns underline on in `--tabs` mode.

## Impact

| Component | Impact | Files |
|---|---|---|
| `client`, `browserauth` | Redact secrets in errors; **breaking:** redirects may not change effective port, including loopback https to http and http to https; **breaking:** `.` and `..` path segments rejected | `internal/client/client.go`, `internal/browserauth/browserauth.go` |
| `runtime` | Underline-colour fix; splits and refactors | `internal/runtime/{vtstream,sgr,tabmgr,runtime}.go` |
| `command`, `harness`, `app`, `ui/tui`, `update` | Lint fixes, injected seams, splits, refactors | files in T15-T23 |
| `config`, `harness` | Directories Bifrost creates under `~/.bifrost` are 0700, were 0755 | `internal/config/config.go`, `internal/harness/native_config.go` |
| `operations/gen` | Accept path-level `parameters` | `internal/operations/gen/main.go` |
| Dependencies | Go 1.27.5; `go-localereader` v0.0.2-0.20220822084749-2491eb6c1c75 | `go.mod`, `go.sum` |
| Gates and CI | New checks and workflows | `scripts/check*.sh`, `.github/workflows/`, `.golangci.yml`, `.gitattributes`, `.gitleaksignore` |
| Docs | Guidelines, user guide, invariants, ADR, changelog | `agent-instructions/CODING_GUIDELINES.md`, `README.md`, `docs/`, `changelog.md` |

## Risks

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| Refactoring TUI and tab code with 0% coverage breaks it | Med | High | Tests first; manual chooser and `--tabs` run |
| First Linux or Windows run finds more failures | High | Med | Fix inside PR1 |
| Large diffs make porting upstream harder | High | Med | Accepted; move-only commits stay separate |
| Stricter redirects or paths break a gateway setup or script | Low | Med | Changelog and "Breaking changes" in the PR |
| A new advisory blocks unrelated PRs | Med | Low | Go patch bump |

## Lint configuration

`.golangci.yml` for golangci-lint v2.16.0, as measured. `funlen` and `gocyclo` join `enable` only in T23.

```yaml
version: "2"
linters:
  default: none
  enable: [bodyclose, errcheck, errorlint, forbidigo, funlen, gocyclo, godox, gosec, govet, ineffassign, noctx, nolintlint, revive, staticcheck, unused]
  settings:
    errcheck:
      exclude-functions: [fmt.Fprint, fmt.Fprintf, fmt.Fprintln]
    funlen: {lines: 100, statements: 60}
    gocyclo: {min-complexity: 30}
    gosec:
      excludes: [G104, G204, G304, G703] # G104 repeats errcheck; the rest are what a launcher does
    nolintlint: {require-explanation: true, require-specific: true}
  exclusions:
    generated: strict
    rules:
      - path: _test\.go
        linters: [funlen, gocyclo, gosec, noctx]
formatters:
  enable: [gofumpt]
issues:
  max-issues-per-linter: 0
  max-same-issues: 0
  uniq-by-line: false
```

## Acceptance criteria

### PR1: CI and supply chain
- **AC-1** **Given** a PR, **when** `ci.yml` runs, **then** `check-full.sh` passes on Linux and `fetch-openapi.sh && go test ./...` passes on macOS and Windows.
- **AC-2** **Given** the workflows, **then** each declares `permissions: contents: read` and pins every `uses:` to a 40-character SHA.
- **AC-3** **Given** `BIFROST_SESSION=1`, `BIFROST_BASE_URL`, `BIFROST_CONTEXT`, `BIFROST_MANAGEMENT_KEY` and `CODEX_HOME=$tmp` exported, **when** `go test -count=1 ./...` runs, **then** it passes and `$tmp` stays empty.
- **AC-4** **Given** the Windows runner, **when** tests run, **then** no `.claude`, `.codex`, `.gemini` or `.bashrc` appears or changes under the original `%USERPROFILE%`.
- **AC-5** **Given** `git clone -c core.autocrlf=true`, **then** `gofmt -l` prints nothing and `TestGeneratedCatalogIsCurrent` passes.
- **AC-6** **Given** Go 1.27.5, **when** govulncheck runs for the three OSes, **then** each reports no vulnerabilities.
- **AC-7** **Given** global git `format.pretty=oneline`, **then** gitleaks scans more than 0 commits and finds no leaks; a committed fake key fails it.
- **AC-8** **Given** the three OSes, **then** `go-licenses check` passes; without `Apache-2.0` in the allow-list it fails naming `bytedance/sonic`.
- **AC-9** **Given** an untidy `go.mod`, **then** `check.sh` fails.

### PR2: behaviour fixes
- **AC-10** **Given** an endpoint that returns 500 echoing request headers and body, **then** the error shows `[redacted]` and none of: sent keys and tokens, a password containing `&<"`, a refresh token, base-URL credentials.
- **AC-11** **Given** a 307 to another port on the same host, **then** the request fails with "different host or port", the second server gets nothing, and the target's user info and query are not printed. `https://gw` to `https://gw:443` is followed.
- **AC-12** **Given** a raw path with a `.` or `..` segment, plain or percent-encoded (`%2e%2e`, `..%2f`), or a path parameter containing one (`..`, `a/../b`), **then** the command exits 1, names the rule and sends nothing. Parameters `openai/gpt-4` and literal `%2e%2e` are accepted.
- **AC-13** **Given** bold red text, **when** `ESC[58:2::255:0:0m`, `ESC[58:5:1m`, `ESC[58;2;255;0;0m` or `ESC[58;5;1m` arrives in tab mode, **then** later cells stay bold red and not blinking. `ESC[38;5;58m` still sets colour 58.

### PR3: contract tests
- **AC-14** **Given** today's tree, **then** `TestArchitectureDependencies` passes. A forbidden import in a `//go:build windows` file fails it without `-count=1`; so does a documented edge nobody imports.
- **AC-15** **Given** a changed `printHelp` line, **then** the golden test fails; `-update` changes only that line. It passes with `BIFROST_OUTPUT=json` exported.
- **AC-16** **Given** `nil` and `context.DeadlineExceeded`, **then** `ExitCode` returns 0 and 6.
- **AC-17** **Given** a new harness `zzz` in `all` only, **then** the completeness test names help, the three usage strings, `AGENTS`, `config_paths()` and `HARNESS_SOURCES.md`.
- **AC-18** **Given** canary credentials, **when** every non-interactive command runs, with and without `--debug`, **then** canaries appear only in files written by `configure` and in `auth print-token` stdout, within 30 s. Printing the virtual key in `runChat` fails the test.
- **AC-19** **Given** a new `commandSpecs` key without a canary row, **then** the test fails naming it.
- **AC-20** **Given** a `_test.go` that assigns a package-level variable, **then** the isolation test fails naming it.

### PR4: lint and dead code
- **AC-21** **Given** the three OSes, **then** golangci-lint prints `0 issues.` and `deadcode -test` prints nothing.
- **AC-22** **Given** an unused function in a windows-only file, **when** `check-full.sh` runs on Linux, **then** it fails naming the function.
- **AC-23** **Given** any `//nolint`, **then** it names the linter and a reason.

### PR5: file size
- **AC-24** **Given** a non-test, non-generated `.go` file of 501 lines, **then** `check.sh` fails naming it; test and generated files pass.
- **AC-25** **Given** each move-only commit, **then** sorted top-level declarations are identical before and after, and vet passes on three OSes.
- **AC-26** **Given** the split registry, **then** it holds the same 73 entries, and merging two maps that share a name panics.

### PR6: long and complex functions
- **AC-27** **Given** funlen 100/60 and gocyclo 30 enabled, **then** lint prints `0 issues.`
- **AC-28** **Given** an over-limit function under 60% coverage, **then** tests reaching at least 60% of it (unix) are committed before its refactor; only a seam-only commit may come earlier.

### PR7: fuzzing and drift
- **AC-29** **Given** `go test ./...`, **then** all seeds of the seven fuzz targets pass; the weekly workflow runs each target for 60 s and uploads new inputs on failure.
- **AC-30** **Given** a spec with path-level `parameters`, **then** generation succeeds.
- **AC-31** **Given** the drift workflow with `ref=0fe19553a5`, **then** it fails showing the catalog diff and the test failure; with the pinned commit it passes. A scheduled run checks `dev`.

Every PR: `check-full.sh` passes.

## Tasks

PR1 blocks all others. PR2 blocks T14. PR5 blocks PR6.

### PR1: CI and supply chain
- [ ] T1: `TestMain` in `command`, `harness`, `runtime` clears `BIFROST_*`, `CODEX_HOME`, `XDG_CONFIG_HOME`, `CLAUDE_CONFIG_DIR`, `PI_CODING_AGENT_DIR`, `ZDOTDIR`, `OPENCODE_CONFIG*` and sets a temp home. A helper sets both `HOME` and `USERPROFILE`. AC-3, AC-4
- [ ] T2: `.gitattributes` with `* text=auto eol=lf`; bump Go and `go-localereader`; `.gitleaksignore` with `873257ad95617525c2959df82cdab3dc9ae4f7e2:.mcp.json:generic-api-key:10`. AC-5, AC-6
- [ ] T3: `check.sh` adds `go mod tidy -diff`. `check-full.sh` adds `-shuffle=on` to the race run, govulncheck v1.11.0, `github.com/zricethezav/gitleaks/v8@v8.30.1` (with `GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1`), go-licenses v2.0.1 per OS allowing `MIT,MIT-0,BSD-2-Clause,BSD-3-Clause,Apache-2.0,ISC,PSF-2.0,Unlicense,MPL-2.0`. AC-6 to AC-9
- [ ] T4: `.github/workflows/ci.yml` on PR, push to `main` and weekly. Linux needs `fetch-depth: 0` and uv, and reruns the tests with the AC-3 variables. Windows compares the AC-4 paths before and after. AC-1 to AC-4
- [ ] T5: fix what fails on the first Linux and Windows runs (expected: `Perm() == 0o640`, the `bash` fixture in `additionalagents_test.go`). AC-1

### PR2: behaviour fixes (failing test first)
- [ ] T6: redact where `APIError` is built (`client.go`, `browserauth.go`). Secrets: `Authorization` token, `Proxy-Authorization`, `x-bf-vk`, `x-api-key`, `x-goog-api-key`, `api-key` and `Cookie` values taken from the outgoing request; login password, provider key from `credentials create`, refresh token, code, verifier and logout token from bodies; raw and JSON-escaped forms. Strip user info from printed URLs. A user's own `--body` is not inspected. AC-10
- [ ] T7: compare effective port in `rejectInsecureRedirect`; print only scheme, host and path of a refused target, without the wrapping `*url.Error`; update the comment and the `ARCHITECTURE.md` invariant. AC-11
- [ ] T8: in `client.BuildEndpoint`, reject `.` and `..` segments of the decoded path. This also covers `api` path parameters. AC-12
- [ ] T9: remove underline colour (58 and its arguments, colon or semicolon form) from SGR sequences, skipping over 38/48 arguments; drop a sequence left empty. Delete the test-only `sanitizeSGR` and move its cases to `Normalize`. AC-13

### PR3: contract tests
- [ ] T10: `architecture_test.go` using `go/build` for three OSes; add `operations/gen` to the doc's no-internal-import list. AC-14
- [ ] T11: golden files for help, completion and usage errors. AC-15
- [ ] T12: add the two cases to `TestExitCodeMapsGatewayFailures`. AC-16
- [ ] T13: harness completeness test using `harness.IDs()`; make `TestConfigureAllHarnessesRoundTrip` use it too. AC-17
- [ ] T14: secret canary with fake `SecretStore`, temp home, `httptest` gateway and `PATH` holding only stub agents, so none starts for real. Echo on error statuses only, plus a 401 refresh mode. Rows: every `commandSpecs` key, `context set-model`, one harness alias, one resource command per auth mode. AC-18, AC-19
- [ ] T15: replace reassigned variables (`lookupConfigHarness`, `keyring*`, `opencodeMajorVersion`) with a `Runner` field, `keyring.MockInit` and a pure function; add an AST test. AC-20

### PR4: lint and dead code
- [ ] T16: commit `.golangci.yml`. `check.sh` runs it on the host instead of the gofmt and vet lines, `--fix` uses `golangci-lint fmt`, `check-full.sh` runs it on three OSes; pass `--allow-parallel-runners`. AC-21, AC-23
- [ ] T17: delete dead code, including `closeAllTabs`; move the three unix-only symbols behind `!windows`. AC-21, AC-22
- [ ] T18: give `RunSelfUpdate` a writer and an HTTP seam and commit its tests, before its lint findings are fixed. AC-28
- [ ] T19: fix the findings. `check-full.sh` runs `golang.org/x/tools/cmd/deadcode@v0.54.0 -test ./...` per OS and fails on any output. AC-21, AC-22

### PR5: file size
- [ ] T20: move-only splits of `tabmgr`, `chooser`, `app`, `root`, `native_config`, `browserauth`, `auth`, `harness`, `agentconfig`, `client`. AC-25
- [ ] T21: split `resourceRegistry` (one 508-line literal) into two maps with a duplicate check; add the size check to `check.sh`. AC-24, AC-26

### PR6: long and complex functions
- [ ] T22: tests for `App.Run`, `inputLoop`, `renderFrame`, `renderCommandPopup`, `handleCommandKey`, chooser `Update`, `performSummaryAction` and, if T18 left it short, `RunSelfUpdate`. `App.Run` first needs a seam-only commit (chooser, confirm dialogs, run, MCP attach, installer, update, re-exec) and a `TestMain` with temp home and mock keyring. AC-28
- [ ] T23: refactor those and `Runner.Run`, `SignIn`, `configureHarness`, `callOperation`, `runChat`, `runResource`, `PrepareCommand`, `View`; enable `funlen` and `gocyclo`. AC-27

### PR7: fuzzing and drift
- [ ] T24: fuzz `Normalize` (chunk-split invariance, no invented reset), `rewriteSGRParams`, cursor scanners, the vt10x pipeline, `composeScrollbackView`, `BuildEndpoint`, `rejectInsecureRedirect`; weekly workflow. AC-29
- [ ] T25: `operations/gen` ignores non-method path keys. AC-30
- [ ] T26: weekly `upstream-drift.yml` with a manual `ref` input, setting `OPENAPI_REF: ${{ inputs.ref || 'dev' }}` (a scheduled run has no inputs, and an empty value means the pinned commit). Never interpolate the input into `run:`. AC-31

### Docs (in the PR that changes them)
- [ ] T27: `CODING_GUIDELINES.md`, `README.md` (Test section), `ARCHITECTURE.md` (also: `status` and `auth status` exit 0 when a check fails, `doctor` exits 1), `changelog.md` (Go security bump, T6-T9, 0700 directories).
- [ ] T28: ADR in `docs/documents/architecture/adr/` for the gate policy. Approving this plan approves it.

## Assumptions

- Lint fixes keep behaviour, except the `~/.bifrost` directory mode. Where surfacing an ignored error would change behaviour, discard it explicitly and list it in the PR.
- `status`, `auth status` and `doctor` keep their exit codes.
- Claude's config directory stays 0755, with a justified `nolint`.
- govulncheck blocks PRs.
- The canary skips the launcher, `update` and browser login.
- `HARNESS_SOURCES.md` needs only a whole-word mention per harness.
- You set required checks on `main` after the first green run. No task changes repository settings.

## Out of scope

Coverage threshold; `completion --help` exiting 1; unbounded `pendingCSI` in `vtstream.go`; the launcher ignoring `BIFROST_STATE_PATH`; the two items under "Not fixed" above.
