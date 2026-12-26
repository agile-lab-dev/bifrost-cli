# Docs guidelines

- Write in English: short, factual, with runnable examples.
- `website/` is the user guide and configuration reference, published at
  <https://agile-lab-dev.github.io/bifrost-cli/> when a release is tagged.
- Every user-facing change updates its page under `website/src/content/docs/`. Run `scripts/check-docs.sh`
  (needs Node 22.12+).
- A new command is added to `reference/cli.md`; a test fails otherwise.
- `README.md` holds only the introduction, install, quickstart and links to the site.
- `HARNESS_SOURCES.md` records each coding agent's upstream configuration contract and tested version.
- `docs/ARCHITECTURE.md` describes structure and boundaries.
- `docs/documents/` and `docs/facts/` are created when the first document or fact needs them.
- ADRs live in `docs/documents/architecture/adr/`.
