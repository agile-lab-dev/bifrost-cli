---
name: lab-complete-a-task
description: "Use when a change is implemented and needs to be handed over — committed on a branch, pushed, opened as a merge request, any associated plan updated, and reported ready for review. Runs standalone when code already exists, or as the final phase of lab-implement-change."
---

# Complete a task

**"I wrote the code and it works" is not done.** Done is: the gates are green, the change is on a
branch, the MR is open, any associated plan reflects reality, the docs are updated and the reviewer has been told.

Writing the code is the first step of the handover, not the last. Stopping at a working diff leaves
the task unfinished.

## 1. Verify before handing over

Gates green — the lint, typecheck and full-test commands listed in
[Coding Guidelines](<project-root>/agent-instructions/CODING_GUIDELINES.md) § Project Commands — and `git --no-pager diff --stat`
matching what the change was supposed to touch. If this fails, the task is not ready: fix it or
report the blocker.

"It compiles" is not verification.

## 2. Update the documentation the change invalidated

The Definition of Done in [Coding Guidelines](<project-root>/agent-instructions/CODING_GUIDELINES.md) requires documentation to be
up to date. Work the mapping, not a vague intention:

| The change | Update |
|---|---|
| A config option added, renamed, removed, or with a changed default or validation | The configuration reference under `docs/`, in the section for that option |
| A new failure mode, validation error, or confusing message a user can hit | The troubleshooting page under `docs/` |
| How the system is run or operated — a new or changed command, argument, mode, or a worked example | The user or operations guide under `docs/` |
| A new component or extension point; a changed boundary or dependency direction; new data-flow semantics | [ARCHITECTURE.md](<project-root>/docs/ARCHITECTURE.md) — the affected sections |
| Setup, build or test commands; a new task or script; a new dependency | [Coding Guidelines](<project-root>/agent-instructions/CODING_GUIDELINES.md) |
| A new rule or convention the next contributor must follow | The matching file under `agent-instructions/` |

Two things that are missed more often than additions:

- **A limitation you removed** — delete the line in ARCHITECTURE.md § Limitations. A documented
  limitation that no longer holds is read as truth and shapes decisions for months.
- **An example that no longer runs** — a changed option name silently breaks every snippet that
  uses it. Grep the docs for the old name; a config key appears in more files than you expect.

Doc changes are committed **with** the change, not afterwards. Then state the outcome explicitly —
`Docs: docs/<page>.md § <section>` or `Docs: none needed`. An empty answer means
you checked and found nothing, not that the question was skipped.

## 3. Complete the plan

Mark the associated plan as completed by moving it from `backlog/` to `backlog/done/`.

```bash
git mv backlog/<date>-<slug>.md backlog/done/<date>-<slug>.md
```

## 4. Commit, push and create the MR/PR

[Version Control](<project-root>/agent-instructions/VERSION_CONTROL.md) owns every convention here: branch model and naming, commit format, task
references, MR/PR title and description, and the tool used to reach the hosting platform. Follow it
exactly. If it is missing or silent on something you need, ask the user; do not invent a convention.

**Stop here and ask first.** Summarise the proposed MR/PR — branch name, commit subject, title,
description outline and files touched — then ask the user whether to proceed with its construction.
Wait for an explicit go-ahead before committing, pushing or creating the MR/PR.

After approval:

```bash
git --no-pager status
git checkout -b <branch>
git add <specific files>
git commit
git push -u origin <branch>
```

Stage named files, never `git add -A` — that is how secrets, jars and local artefacts get
committed. Include the completed plan move in this commit; never create a separate commit only to
move it.

Then open the MR/PR and link the plan file under `backlog/done/` in its description.

## 5. Sweep the knowledge base

Did this task turn up a hard fact that would cost the next person real time to rediscover? Run the
sweep in the `lab-knowledge-base` skill. Most tasks turn up nothing — that is the normal answer, not a failure.

## 6. Report

The final reply names the MR, what is covered by tests, **what is not covered**, the documentation
touched (or `none needed`), and the words "ready for review". The uncovered part is the one a
reviewer cannot infer from the diff.

## Blockers

If a step is genuinely blocked, say so — do not skip it silently:

```
Blocker at step <N>: <what failed>
Tried: <what you attempted>
Needs: <what unblocks this — a decision, a credential, a fix elsewhere>
```

A skipped step that nobody was told about is the one that gets discovered at merge time.
