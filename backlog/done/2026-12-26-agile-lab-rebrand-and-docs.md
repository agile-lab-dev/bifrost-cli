# Agile Lab rebrand and documentation site

## Goal

Make this fork look and point like an Agile Lab project.
Publish a polished documentation site on GitHub Pages, kept in this repo and updated with every change.
Done: no TUI link points upstream, the site is live at the latest release, and CI fails on a broken site.

## Current state

- `internal/ui/tui/chooser.go:18-22`: `issuesURL`, `repoURL`, `docsURL` point to `maximhq/bifrost` and `docs.getbifrost.ai`.
- `internal/ui/logo/logo.go`: banner shows the upstream URL.
- TUI headings use ANSI cyan; the logo is grey 245.
- `README.md` (about 700 lines) is the whole user guide. It links to upstream CLI docs for project selection.
- No documentation site. GitHub Pages is not enabled. The repo is public.
- Agile Lab website: teal `#02a4bd`, navy `#0e1f53`, fonts Poppins and Manrope, logo `logo-agilelab.png`.

## Approach

- **Rebrand:** links, banner and colours only. Binary name, config paths, keyring and Go module path stay.
- **Site:** Astro Starlight in `website/`, versions pinned with a lockfile. `docs/` stays the knowledge base and is not published.
- **README:** intro, install, quickstart, link to the site. Everything else moves to the site.
- **Publishing:** from `release.yml`, after the install smoke test, only for the highest non-pre-release tag.
- **Upkeep:** docs guidelines, Definition of Done, PR template, CI build with link check, command coverage test.

Rejected: Docusaurus (more setup for search; its versioning is not needed with release publishing).
Rejected: Zensical (version 0.1.x). Rejected: renaming the module or the product.

## Impact

| Component | Impact | Files |
|---|---|---|
| `ui/tui` | New URLs, teal replaces cyan | `internal/ui/tui/chooser*.go`, `confirm.go` |
| `ui/logo` | "by Agile Lab", fork URL, teal | `internal/ui/logo/logo.go` |
| Docs site | New | `website/` |
| Docs | README slimmed; guidelines updated | `README.md`, `CONTRIBUTING.md`, `agent-instructions/`, `.github/pull_request_template.md`, `docs/ARCHITECTURE.md`, ADR-0005, `changelog.md` |
| CI and release | Docs build job, Pages deploy job | `.github/workflows/ci.yml`, `release.yml`, `scripts/check-docs.sh` |
| Tests | Logo, links, command coverage | `internal/ui/`, `internal/command/` |
| Repo settings | Enable Pages; allow `v*` tags to deploy | GitHub |

No breaking change to CLI commands, config or storage.

## Risks

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| Deploy from a tag is rejected: the `github-pages` environment allows only the default branch | High | Med | Add a `v*` tag rule to the environment |
| Site is not live until the next release | High | Low | Release after merge |
| Go tooling picks up Go files inside `website/node_modules` | Med | Med | `architecture_test.go` skips `node_modules`; no `go.mod` is needed while it holds no Go files |
| Pre-1.0 Starlight breaks on upgrade | Med | Low | Pin versions |
| Content is lost while moving it out of the README | Med | Med | Map every README heading to a page in the PR |

## Acceptance criteria

### AC-1: TUI links
**Given** the Ready screen
**When** the user opens Docs, Report issue or Star
**Then** the browser gets `https://agile-lab-dev.github.io/bifrost-cli/`, `https://github.com/agile-lab-dev/bifrost-cli/issues/new` or `https://github.com/agile-lab-dev/bifrost-cli`

### AC-2: Banner
**Given** a terminal at least 61 columns wide
**When** the logo renders
**Then** it shows "by Agile Lab" and the fork URL, without `maximhq`, and every line has the same display width. Narrower terminals still show `BIFROST CLI`.

### AC-3: Colours
**Given** the chooser and dialogs
**When** they render
**Then** the logo and former cyan text use `#02a4bd`. Error red and selection green are unchanged.

### AC-4: Site content
**Given** a clean checkout
**When** `scripts/check-docs.sh` runs
**Then** the site builds with pages for: getting started, launcher, coding agents, contexts and credentials, models and pricing, VS Code, Enterprise SSO, projects, management and API, CLI reference, development. It has search, dark mode, Agile Lab logo and colours, and upstream attribution.

### AC-5: Broken links
**Given** a page links to a missing page or anchor
**When** CI runs on the pull request
**Then** the docs job fails

### AC-6: Command coverage
**Given** a command listed in `help.golden`
**When** the CLI reference page does not mention it
**Then** `go test ./...` fails

### AC-7: Publishing
**Given** a pushed tag
**When** it is the highest `vX.Y.Z` and the smoke test passes
**Then** the site is deployed to Pages. A pre-release tag, an older patch line or a push to `main` deploys nothing.

### AC-8: README
**Given** the new README
**When** read
**Then** it has intro, install, quickstart and site links, and no link to upstream CLI docs

### AC-9: Generated documentation
**Given** a command, global flag, exit code, agent, resource or `BIFROST_*` variable changes
**When** `go test ./...` runs before the marked blocks of the site are regenerated
**Then** it fails. `go test ./internal/command -run Docs -update` rewrites the blocks. Replaces AC-6.

## Tasks

- [x] T1: New URLs, banner and colours, tests first. AC-1, AC-2, AC-3
- [x] T2: Starlight scaffold, theme, landing page, `check-docs.sh`, link validator. AC-4, AC-5
- [x] T3 (after T2): Move README content into pages, checked against the code; slim README. AC-4, AC-8
- [x] T4 (after T3): Command coverage test. AC-6
- [x] T5 (after T2): CI docs job and release deploy job. AC-5, AC-7
- [x] T6: Docs guidelines, Definition of Done, PR template, architecture note, ADR-0005 (Starlight and release publishing), changelog.
- [x] T7 (before the first release): Enable Pages with source "GitHub Actions" and add the `v*` tag rule. AC-7
- [x] T8: Generate the CLI reference tables from the `help` data. AC-9
- [x] T9: Generate the agent, project support and resource tables. AC-9
- [ ] T10: `internal/envvar` registry and generated variable table. AC-9
- [ ] T11: Docs guidelines: how to keep the docs current. AC-9

## Assumptions

- You may use the Agile Lab name and logo here.
- The docs are in English.
- The docs build stays out of `check-full.sh`, so Go contributors do not need Node.
- Upstream links that describe the source (`maximhq/bifrost` OpenAPI spec, gateway guides) stay.

## Out of scope

Module or product rename, custom domain, versioned docs, translations, publishing `docs/`.
