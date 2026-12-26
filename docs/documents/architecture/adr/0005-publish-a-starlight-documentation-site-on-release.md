# ADR-0005: Publish a Starlight documentation site on release

**Date**: 2026-12-26
**Status**: accepted
**Deciders**: CLI maintainers

## Context

The README was the whole user guide, and the launcher's links pointed at the upstream project.
The fork needs its own documentation site, kept in this repository and updated with every change.

## Decision

An Astro Starlight site in `website/` is the user guide. The release workflow deploys it to GitHub Pages
for the highest stable tag only. CI builds it and checks internal links on every pull request.

## Alternatives Considered

### Alternative 1: Docusaurus
- **Pros**: mature, built-in versioned docs.
- **Cons**: search needs a hosted service or a community plugin.
- **Why not**: a site of the latest release needs no versions.

### Alternative 2: Zensical
- **Pros**: runs with `uv`, no Node.
- **Cons**: version 0.1.x.
- **Why not**: too young.

### Alternative 3: Publish on every push to `main`
- **Pros**: documentation fixes go live at once.
- **Cons**: describes unreleased features.
- **Why not**: the site must match the installed binary.

## Consequences

### Positive
- The site matches the latest release.

### Negative
- Node is needed to build the site.
- A documentation fix waits for the next release.

### Risks
- Starlight is pre-1.0, so versions are pinned in `website/package-lock.json`.
