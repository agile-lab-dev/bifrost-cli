---
name: lab-code-review
description: "Use whenever a task requires reviewing a code change on this repository, including \"review my MR\", \"review PR\" or \"review my branch\". Orchestrates the review: gathers context, checks CI, delegates the technical review to an installed review skill and applies the Lab verdict policy."
---

# Code Review Skill

Reviews code changes for correctness, architectural consistency, and compliance with repository rules.

By default, review staged, unstaged, and committed changes against the main branch. If the user specifies another review perimeter, follow it.

For MR/PR discovery, diffs, CI inspection, and posting comments, use the platform and tool defined in
`<project-root>/agent-instructions/VERSION_CONTROL.md`. If it does not name one, ask the user.

## Context

Read the following files when available:

1. **Change goal** — `<project-root>/agent-instructions/ISSUE_TRACKING.md`. May be absent for small changes.
2. **Architecture** — `<project-root>/docs/ARCHITECTURE.md`.
3. **Contributing** — `<project-root>/CONTRIBUTING.md`. Follow its links to the applicable
   guidelines, including `agent-instructions/CODING_GUIDELINES.md` and, for Git and MR/PR rules,
   `agent-instructions/VERSION_CONTROL.md` linked from the coding guidelines.

Use the change description or associated issue to understand the intended behaviour.

## Review Policy

- **Every finding is blocking.** If an issue is not worth blocking the change, do not report it as a finding.
- **Binary verdict:** `request-changes` when at least one blocking finding exists; otherwise `approve`.
- Ground every finding in a documented repository rule or a concrete, observable defect.
- Do not raise subjective stylistic preferences without an applicable rule.
- Never edit source code during a review. Report, do not fix.
- Do not report speculative defects without sufficient evidence.
- Do not confuse missing evidence with evidence of correctness.

## Workflow

### 1. Establish the Review Perimeter

Identify the change goal, changed files, and target baseline.

For MRs/PRs, retrieve the MR/PR and its latest diff.

For local changes, inspect the appropriate Git diff against the requested baseline, including uncommitted changes.

Read surrounding code when the diff alone does not provide sufficient context.

### 2. Validate Quality Gates

For MRs/PRs, inspect the associated pipeline.

Apply the following policy:

- **Failed pipeline:** blocking finding, identifying the failing job and relevant logs.
- **Missing or skipped pipeline:** inspect CI rules. If source, tests, build, or dependency files changed and the expected pipeline did not run, report a blocking finding.
- **Passed pipeline:** do not repeat locally the quality gates already proven successful.
- **No CI pipeline configured:** run the applicable lint, typecheck, and test gates documented in `agent-instructions/CODING_GUIDELINES.md`

For local reviews without an associated CI pipeline, run the documented applicable quality gates when feasible.

Report checks that could not be executed or verified. Never claim that an unexecuted check passed.

### 3. Delegate the Technical Review

Do not review the code yourself: run a review skill (`quick-review`, `super-review`, `code-review`
or any other). Use the one the user names. Otherwise use the one available, asking if there are
several. Only if there is none, review the change yourself.

Give it the perimeter, the change goal and these requirements on top of its own:

- **Architecture:** `ARCHITECTURE.md` boundaries, responsibilities, contracts and invariants hold.
- **Contributing:** the rules in `CONTRIBUTING.md` and its linked guidelines are followed.
- **Tests:** they assert observable behaviour and cannot pass vacuously.
- **Documentation:** `ARCHITECTURE.md`, `README.md` and `docs/` stay accurate. Material staleness is
  a finding.

Ask for findings only: it must not post anything or decide the verdict.

### 4. Apply the Review Policy

Check each finding against the Review Policy and drop those that do not meet it, whatever severity
the review skill gave them. Check yourself any requirement above that it did not cover.

### 5. Report

Produce a structured report in chat before posting anything to the MR/PR.

```markdown
## Review of <change or MR/PR id> — <title>

**Verdict:** request-changes | approve
**CI:** <status and job summary>
**Reviewed with:** <review skill, or none>

### Findings

1. `<path>:<line>` — <violated rule or concrete defect>
   - Problem: <what is wrong>
   - Expected: <required change>
   - Evidence: <rule reference or observable behaviour>

### Verified

- <checks that passed>

### Not Verified

- <checks that could not be completed, if any>
```

Use only findings severe enough to justify blocking the change.

If evidence is insufficient to assess an important risk, explicitly report the limitation rather than inventing a defect.

### 6. Publish Review

Only for MRs/PRs, and **only after user confirmation**:

1. Refresh the latest diff.
2. Revalidate each finding against the latest change.
3. Post one line-anchored comment per valid finding.
4. Post the overall verdict and summary.

Every posted finding must state the violated rule or concrete defect and the expected change.

Do not post the `Verified` or `Not Verified` sections.

If the MR/PR changes after the report, do not blindly publish stale findings.
