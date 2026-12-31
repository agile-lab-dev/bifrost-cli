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

## Stacked pull requests

For dependent changes, use GitHub stacks (`gh extension install github/gh-stack`).
The bottom pull request targets `main`, each other one the branch below.

- Create: `gh stack init <branch>`, commit, `gh stack add <branch>`, commit, `gh stack submit --auto --open`.
- Fix a lower layer: `gh stack sync`, `gh stack down`, commit, `gh stack rebase`, `gh stack push`.
- Never merge `main` or another layer into a branch. Use `gh stack sync` or `gh stack rebase`.
- Set each title and body per the rules above: squash turns them into the commit message.
- Merge bottom up. Merging a pull request also merges every one below it. GitHub then
  rebases the rest; run `gh stack sync` before further work.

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
