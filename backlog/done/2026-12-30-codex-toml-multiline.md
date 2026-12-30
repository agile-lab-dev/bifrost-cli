# Codex config editor: multi-line TOML values (issue #53)

## Cause

`internal/harness/toml.go` and `setProjectTOMLHeaders` (`project.go`) treat every physical line as a TOML statement.
A line inside a `"""` or `'''` string, or inside a multi-line array, is read as a table header or an assignment.
Confirmed by a temporary test on `codexWriteConfigTOML` and `WriteProjectConfig`:

| Input | Result today |
| --- | --- |
| `[Style]` inside a string | `model`, `model_provider` written inside the string |
| `model = ...` inside a string | line replaced, `env_key = ...` line deleted |
| `[model_providers.bifrost]` inside a string | rest of the string, closing quotes included, deleted |
| `[1, 2]` as an array element line | keys written inside the array |
| multi-line value of `model` | first line replaced, the rest left behind: invalid TOML |
| `[model_providers.bifrost.http_headers]` inside a string | project header written after the string, invalid TOML |

Affected: `configure codex` (user's file), `bifrost codex` (temporary copy), project selection.
`unconfigure` restores receipt bytes and does not parse TOML: not affected.

## Change

Edit logical statements instead of physical lines. A new `splitTOMLStatements` returns one element per line,
but joins a line with the next ones while a multi-line string or a bracket is open.
It skips comments, quoted strings and basic-string escapes.
The functions keep their logic: a joined statement is never a header, and dropping or replacing a key takes its whole value.

`go-toml/v2` is used for validation only: no decode/encode round trip keeps comments and order.

## Acceptance criteria

1. Given a top-level string (`"""` or `'''`) with a `[Style]` line, when configured, then the string is byte-identical and
   `model_provider` and `model` are above it or after it, before the first real table.
2. Given `model = x` and `env_key = x` lines inside a string, when configured, then both lines are unchanged.
3. Given `[model_providers.bifrost]` inside a string, when configured, then the string is unchanged and one real table is appended.
4. Given a multi-line array with a `[1, 2]` element line, when configured, then the array is unchanged.
5. Given a multi-line value for `model`, when configured, then the whole value is replaced by one line.
6. Given a `http_headers` header line inside a string, when a project is written, then the string is unchanged.
7. Given `#`, `\"` or `[` inside quotes or comments, and `""""` closing a string, then later headers are still detected.
8. Existing harness tests pass.

## Tasks

1. Failing table test in new `internal/harness/toml_test.go` (AC 1-7).
2. `toml.go`: add `splitTOMLStatements`; use it in `removeTopLevelTOMLKeys`, `replaceTOMLTable`, `removeTOMLTableTree`,
   `setTopLevelTOMLKeys` (AC 1-5, 7).
3. `project.go`: use it in `setProjectTOMLHeaders` (AC 6).
4. `changelog.md`: one `[fix]` line. Move this plan to `backlog/done/`.

Verify: `GOWORK=off go test ./internal/harness`. CI runs the gates.

## Risks

- A scanner error would hide later headers. AC 7 covers the known traps.
- A file with an unterminated string or bracket is invalid TOML, and joining lines lets an edit delete the rest of it.
  Review follow-up: `go-toml/v2` validates the input and the result, and the editor still does the rewriting.
