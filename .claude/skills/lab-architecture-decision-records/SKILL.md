---
name: lab-architecture-decision-records
description: Capture architectural decisions as numbered ADR markdown files in docs/documents/architecture/adr/ with context, alternatives considered, consequences, and an index README. Use when the user says 'record this decision' or 'ADR this', chooses between frameworks or databases, discusses trade-offs, or asks why the codebase is shaped this way.
---

# Architecture Decision Records

Capture architectural decisions as they happen during coding sessions. Instead of decisions living only in Slack threads, PR comments, or someone's memory, this skill produces structured ADR documents that live alongside the code.

## ADR Format

Use the ADR template in [templates/template.md](templates/template.md): copy it for every new ADR.

## Workflow

Explicit approval of the proposed ADR or revision is required before creating, updating,
deprecating, or superseding an ADR. Approval of the underlying decision or implementation plan
does not approve writing the ADR.

### Capturing a New ADR

When a decision moment is detected:

1. **Check for an ADR directory** — if `docs/documents/architecture/adr/` does not exist, include creating it and its index `README.md` in the approval request. Do not create them yet.
2. **Identify the decision** — extract the core architectural choice being made
3. **Gather context** — what problem prompted this? What constraints exist?
4. **Document alternatives** — what other options were considered? Why were they rejected?
5. **State consequences** — what are the trade-offs? What becomes easier/harder?
6. **Assign a number** — scan existing ADRs in `docs/documents/architecture/adr/` and increment, or start at `0001` if there are none.
7. **Confirm and write** — present the draft ADR to the user for review. Only after explicit approval, initialize the directory and index if needed, then write `docs/documents/architecture/adr/NNNN-decision-title.md`. If the user declines, discard the draft without writing any files.
8. **Update the index** — append to `docs/documents/architecture/adr/README.md` (see ADR Index Format below).

### Updating an Existing ADR

1. Present the proposed revision or status change, including any replacement ADR and links.
2. Wait for explicit approval. If the user declines, leave the ADR and its index unchanged.
3. After approval, make the agreed edits and update the index to match. If superseding the ADR,
   link to the approved replacement.

### Reading Existing ADRs

When a user asks "why did we choose X?":

1. Check if `docs/documents/architecture/adr/` exists — if not, respond: "No ADRs found in this project. Would you like to start recording architectural decisions?"
2. If it exists, scan `docs/documents/architecture/adr/README.md` index for relevant entries
3. Read matching ADR files and present the Context and Decision sections
4. If no match is found, respond: "No ADR found for that decision. Would you like to record one now?"

### ADR Directory Structure

```
docs/documents/architecture/
└── adr/
    ├── README.md              ← index of all ADRs
    ├── 0001-use-nextjs.md
    ├── 0002-postgres-over-mongo.md
    └── 0003-rest-over-graphql.md
```

### ADR Index Format

```markdown
# Architecture Decision Records

| ADR | Title | Status | Date |
|-----|-------|--------|------|
| [0001](0001-use-nextjs.md) | Use Next.js as frontend framework | accepted | 2026-01-15 |
| [0002](0002-postgres-over-mongo.md) | PostgreSQL over MongoDB for primary datastore | accepted | 2026-01-20 |
| [0003](0003-rest-over-graphql.md) | REST API over GraphQL | accepted | 2026-02-01 |
```

## Decision Detection Signals

Watch for these patterns in conversation that indicate an architectural decision:

**Explicit signals**
- "Let's go with X"
- "We should use X instead of Y"
- "The trade-off is worth it because..."
- "Record this as an ADR"

**Implicit signals** (suggest recording an ADR — do not auto-create without user confirmation)
- Comparing two frameworks or libraries and reaching a conclusion
- Making a database schema design choice with stated rationale
- Choosing between architectural patterns (monolith vs microservices, REST vs GraphQL)
- Deciding on authentication/authorization strategy
- Selecting deployment infrastructure after evaluating alternatives

## What Makes a Good ADR

### Do
- **Be specific** — "Use Prisma ORM" not "use an ORM"
- **Record the why** — the rationale matters more than the what
- **Include rejected alternatives** — future developers need to know what was considered
- **State consequences honestly** — every decision has trade-offs
- **Keep it short** — an ADR should be readable in 2 minutes
- **Use present tense** — "We use X" not "We will use X"

### Don't
- Record trivial decisions — variable naming or formatting choices don't need ADRs
- Write essays — if the context section exceeds 10 lines, it's too long
- Omit alternatives — "we just picked it" is not a valid rationale
- Backfill without marking it — if recording a past decision, note the original date
- Let ADRs go stale — superseded decisions should reference their replacement

## ADR Lifecycle

```
proposed → accepted → [deprecated | superseded by ADR-NNNN]
```

- **proposed**: decision is under discussion, not yet committed
- **accepted**: decision is in effect and being followed
- **deprecated**: decision is no longer relevant (e.g., feature removed)
- **superseded**: a newer ADR replaces this one (always link the replacement)

## Categories of Decisions Worth Recording

| Category | Examples |
|----------|---------|
| **Technology choices** | Framework, language, database, cloud provider |
| **Architecture patterns** | Monolith vs microservices, event-driven, CQRS |
| **API design** | REST vs GraphQL, versioning strategy, auth mechanism |
| **Data modeling** | Schema design, normalization decisions, caching strategy |
| **Infrastructure** | Deployment model, CI/CD pipeline, monitoring stack |
| **Security** | Auth strategy, encryption approach, secret management |
| **Testing** | Test framework, coverage targets, E2E vs integration balance |
| **Process** | Branching strategy, review process, release cadence |

## Integration with OpenSpec (ignore if openspec is not used in the project)

- ADRs hold decisions that span the whole platform. A decision that belongs to a single piece of work stays in the `design.md` of its OpenSpec change.
- **`/openspec-propose`**: when a design decision applies beyond its change, suggest creating an ADR and link it from `design.md`.
- **`/openspec-archive-change`**: when a change alters an accepted decision, propose an ADR status update or a superseding ADR and follow the approval workflow above.
