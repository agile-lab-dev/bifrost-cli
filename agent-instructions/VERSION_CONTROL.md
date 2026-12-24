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
