# Version control

Hosted on GitHub: `agile-lab-dev/bifrost-cli` (`origin`). `upstream` is `maximhq/bifrost`,
the monorepo this CLI comes from; never push or open pull requests there unless asked.

- Branch from `main` as `feat/<topic>`, `fix/<topic>`, `chore/<topic>` or `docs/<topic>`.
- Commits and pull request titles follow [Conventional Commits](https://www.conventionalcommits.org/),
  usually with scope `cli`: `feat(cli): ...`.
- Changelog lines in [changelog.md](../changelog.md) read `[feat]: ...` or `[fix]: ...`.
- Pull requests target `origin/main` and follow
  [the template](../.github/pull_request_template.md). Use the `gh` CLI, with
  `-R agile-lab-dev/bifrost-cli`.
- An uncommitted plan in `backlog/` is moved to `backlog/done/` with `mv`, not `git mv`.

## Releases

The tag is the only version source. Bump from the commits since the last tag:
`fix` is patch, `feat` is minor, a breaking change is major.

```bash
git switch main && git pull
git tag v1.0.0        # v1.0.0-rc.1 publishes a pre-release
git push origin v1.0.0
```

[release.yml](../.github/workflows/release.yml) runs the gates, publishes the GitHub Release with
generated notes and installs it on Linux, macOS and Windows.
For the highest stable tag it then publishes the documentation site. A patch for an older line does not become latest. If an install job fails, delete the release.
