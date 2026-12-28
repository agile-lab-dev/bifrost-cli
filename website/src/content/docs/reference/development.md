---
title: Development
description: Build, test and release Bifrost CLI.
---

## Build

Needs Go, `curl` and network access.

```bash
scripts/build.sh
./bin/bifrost version
./bin/bifrost help
```

The script downloads the gateway's `openapi.json` from
[maximhq/bifrost](https://github.com/maximhq/bifrost) at a pinned commit,
regenerates the operation catalog and builds `bin/bifrost`. Set `OPENAPI_REF` to
use another commit, tag or branch; this rewrites
`internal/operations/catalog.gen.go` when the spec differs.

The version comes from `git describe`: the `vX.Y.Z` tag, or `dev` without one.

To use your checkout as the installed `bifrost`, replacing the release in `~/.bifrost/bin` (macOS and Linux):

```bash
scripts/install-local.sh
```

Run `scripts/install.sh` to go back to the latest release.

## Test

Fast gates (module tidiness, 500-line limit on non-test Go files, lint with
formatting and vet, tests):

```bash
scripts/check.sh        # --fix rewrites formatting
```

Every gate: also shuffled race tests, build, the subprocess and install script suites
(needs [uv](https://docs.astral.sh/uv/)), a secret scan of the git history, and
lint, dead code, vulnerability and licence checks for Linux, macOS and Windows:

```bash
scripts/check-full.sh
```

CI runs every gate on Linux and the tests on macOS and Windows, for pull
requests, pushes to `main` and weekly.

The subprocess suite (`scripts/testconfigure.py`) builds the binary, runs
configuration/reconfiguration/restoration of every coding agent and its aliases in
isolated homes, checks credentials
and permissions, tests overwrite refusal and rollback, and invokes every
supplemental management operation plus named resource commands against a local
HTTP fixture. It checks real process exit codes and socket traffic without using
live provider accounts.

The paid coding-agent E2E suite lives in the
[upstream monorepo](https://github.com/maximhq/bifrost), not here.

The generic HTTP operation layer covers JSON and arbitrary request bodies. Live
WebSocket/WebRTC interaction, model-deployment transactions, team
self-assignment, and resumable encryption migration require additional gateway
contracts and are not represented as completed capabilities here. Use
`api call` or `request` for existing Bifrost endpoints that do not yet have an
ergonomic wrapper.

## Test matrix

Build first with `scripts/build.sh`.

Exercise offline discovery without a running gateway:

```bash
./bin/bifrost help
./bin/bifrost resources list --output json
./bin/bifrost resources describe virtual-keys
./bin/bifrost api list --search virtual --output json
./bin/bifrost api describe createChatCompletion --output yaml
./bin/bifrost completion bash >/tmp/bifrost-completion.bash
```

For an integration run, start a disposable OSS gateway on port 8080 and use
credentials created only for the test:

```bash
./bin/bifrost context add smoke --base-url http://localhost:8080 --use
printf '%s\n' "$BIFROST_TEST_VIRTUAL_KEY" | ./bin/bifrost auth set-virtual-key --stdin
./bin/bifrost status --output json
./bin/bifrost doctor
./bin/bifrost models list --output json
./bin/bifrost chat completions "$BIFROST_TEST_MODEL" -m 'user:reply with pong' --output json
./bin/bifrost providers create --file /tmp/provider.json --dry-run --output json
./bin/bifrost api call getVersion --auth none --output raw
./bin/bifrost request GET /api/version --auth none --output raw
```

Against a disposable Enterprise instance, additionally smoke-test read paths
before mutations:

```bash
./bin/bifrost auth login
./bin/bifrost auth whoami --output json
./bin/bifrost virtual-keys assigned --output json
./bin/bifrost usage --output table
./bin/bifrost usage budgets --output json
./bin/bifrost usage rate-limits --output json
./bin/bifrost models list --output json

printf '%s\n' "$BIFROST_TEST_MANAGEMENT_KEY" | ./bin/bifrost auth set-management-key --stdin
./bin/bifrost users list --limit 5 --output json
./bin/bifrost projects list --limit 5 --output json
./bin/bifrost access-profiles list --limit 5 --output json
./bin/bifrost roles list --output json
./bin/bifrost audit-logs list --limit 5 --output json
./bin/bifrost cluster health --output json
```

The coding-agent cloud harness does not replace the management API smoke test.
Run the block above with a scoped disposable management key, then exercise one
create/get/update/delete cycle for each high-risk resource family required by
the release.

Never run destructive smoke commands against a production context. Run the
identical invocation of every mutation with `--dry-run` first, use unique test
names, record each returned ID, and clean up only those IDs. Persistent agent
configuration should be tested in a disposable home directory or user account,
followed immediately by `unconfigure` and a byte-for-byte comparison of the
original files. Paid inference/agent tests should use one small model, one short
prompt, and serial execution.

Audit registered management routes against local checkouts of the gateway and Enterprise:

```bash
scripts/fetch-openapi.sh
uv run scripts/auditmanagement.py --oss-root ../bifrost --enterprise-root ../bifrost-enterprise
```

It prints each registered route that neither the public OpenAPI document nor
[`internal/operations/management.json`](https://github.com/agile-lab-dev/bifrost-cli/blob/main/internal/operations/management.json)
covers, and exits non-zero when any are missing. The workflow and debug routes
it deliberately skips are listed, with reasons, in `EXCLUDED` in
[`scripts/auditmanagement.py`](https://github.com/agile-lab-dev/bifrost-cli/blob/main/scripts/auditmanagement.py). After adding
entries to `management.json`, run `scripts/build.sh`.

To additionally run the installed Pi and Antigravity binaries
against a local streaming HTTP fixture (no paid provider calls):

```bash
BIFROST_TEST_NATIVE_AGENTS=1 \
BIFROST_TEST_PI_BINARY=/absolute/path/to/pi \
uv run scripts/testconfigure.py
```

`agy` must be on `PATH`; `pi` can also be resolved from `PATH` when the override is
omitted. The native test asserts the selected model, request route, authentication
header, streamed response, and cleanup. Native binaries are opt-in; stub-based
launch, configure, restoration, and alias checks run in the default suite.

## Documentation

This site lives in `website/`. Preview it with Node 22.23.4 or later:

```bash
cd website
npm ci
npm run dev
```

`scripts/check-docs.sh` builds it and checks every internal link. CI runs it on each pull request.
[Releases](https://github.com/agile-lab-dev/bifrost-cli/blob/main/docs/ARCHITECTURE.md#releases)
says when the site is published.
