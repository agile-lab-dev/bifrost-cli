# Docs guidelines

- Write in English: short, factual, with runnable examples.
- `website/` is the user guide and configuration reference, published at
  <https://agile-lab-dev.github.io/bifrost-cli/> when a release is tagged.
- Every user-facing change updates its page under `website/src/content/docs/`. Run `scripts/check-docs.sh`
  (needs Node 22.12+).
- Never edit between `<!-- generated:… -->` and `<!-- /generated -->`: change the code, then run
  `go test ./internal/command -run Docs -update`. `go test` fails on a stale block.
- A new command needs a `helpCommands` entry in `internal/command/root_help.go`, then the command above and
  `go test ./internal/command -run Golden -update`. Agents and resources come from their registries.
  The description of an Enterprise resource says "Enterprise", or the resource list files it under OSS.
  A new `BIFROST_*` variable goes in `internal/envvar`.
- Examples, caveats, launcher keys and Claude role names are written by hand: update the guide yourself,
  no test catches it.
- `README.md` holds only the introduction, install, quickstart and links to the site.
- `HARNESS_SOURCES.md` records each coding agent's upstream configuration contract and tested version.
- `docs/ARCHITECTURE.md` describes structure and boundaries.
- `docs/documents/` and `docs/facts/` are created when the first document or fact needs them.
- ADRs live in `docs/documents/architecture/adr/`.
