# Docs guidelines

- Write in English: short, factual, with runnable examples.
- `website/` is the user guide and configuration reference, published at
  <https://agile-lab-dev.github.io/bifrost-cli/> on release.
- Every user-facing change updates its page under `website/src/content/docs/`. Run `scripts/check-docs.sh`.
- Never edit between `<!-- generated:… -->` and `<!-- /generated -->`: change the code, then run
  `go test ./internal/command ./internal/ui/tui -run Docs -update`. `go test` fails on a stale block.
  `docs/ARCHITECTURE.md` has generated blocks too.
- A table or list that repeats something Go code knows is generated, not written by hand.
- A new command needs a `helpCommands` entry in `internal/command/root_help.go`, then the command above and
  `go test ./internal/command -run Golden -update`. Agents and resources come from their registries.
  The description of an Enterprise resource says "Enterprise", or the resource list files it under OSS.
  A new `BIFROST_*` variable goes in `internal/envvar`.
- Examples and caveats are written by hand: update the guide yourself,
  no test catches it.
- State each fact once and link to it: install in `start/getting-started.md`, credentials and precedence in
  `guides/contexts.md`, SSO flow and token refresh in `guides/enterprise-sso.md`, per-agent behaviour in
  `guides/coding-agents.md`, structure and invariants in `docs/ARCHITECTURE.md`.
- A hand-written value that comes from a Go constant is asserted in `TestDocsFacts`.
- `README.md` holds only the introduction and links to the site.
- `HARNESS_SOURCES.md` records each coding agent's upstream configuration contract and tested version.
- `docs/ARCHITECTURE.md` describes structure and boundaries.
- `docs/documents/` and `docs/facts/` are created when the first document or fact needs them.
- ADRs live in `docs/documents/architecture/adr/`.
