# Concord agent tools

This guide explains what each of Concord's agent tools does and why it exists. It is not law: the [generated agent tool surface](.concord/docs/generated-agent-tool-surface.md) is the authority for the operation list. For command-line commands, run `concord --help`.

The four read tools are direct. For a mutation, use
`search({ query: "concord.<name>", limit: 1 })`, where `<name>` is the operation
name or workflow action ID. The tables use canonical contract names; the
on-demand entry takes the input without those selectors.

## Why these tools exist

Concord groups repeated agent jobs by intent rather than turning every storage operation or command into a tool. A closed, focused surface avoids both a sprawling catalog and a generic dispatcher that crosses authority or recovery boundaries. The [Product vision](.concord/docs/product-vision.md) sets these goals:

- **A. Formal product law and domain architecture:** make governing knowledge retrievable and changes accountable to it.
- **B. Fast, right-sized delivery:** match ceremony and proof to the work.
- **C. Plain workflow definitions and reusable implementations:** keep required steps in one contract and reuse runtime actions.
- **D. Programmed tools over prose instructions:** give agents functions for repeated jobs and important context.
- **E. Quality, including removal of bloat:** maintain quality and remove waste.
- **F. The conflict rules are built into Concord:** make the rules a mechanism, not just prose.

The [canonical jobs](.concord/law/specs/agent-tool-surface-jobs.md) describe the outcomes these tools support. The jobs span tools; a tool is not necessarily a whole job.

## Read tools

### `concord_product_view`

**Value:** Goal D (programmed tools over prose instructions): the tool resolves Product scope and returns a bounded overview of its work. It serves job AJ1 (orient to a Product and choose work).

| Operation | What it does | Why it exists |
|---|---|---|
| `concord_product_view.resolve` | Resolves Product and Project context or reports ambiguity. | An agent needs an explicit scope before choosing work. |
| `concord_product_view.snapshot` | Returns a bounded Product work snapshot with counts and previews. | An agent can orient across a Product without an unbounded work listing. |

### `concord_work_browse`

**Value:** Goal D (programmed tools over prose instructions): the tool lists current work with readiness derived at read time. It serves job AJ1 (orient to a Product and choose work).

| Operation | What it does | Why it exists |
|---|---|---|
| `concord_work_browse.list` | Lists current work or reads an item in full, including derived readiness. | An agent can find ready work and inspect its scope without treating a stored flag as readiness. |

### `concord_work_trace`

**Value:** Goal D (programmed tools over prose instructions): the tool explains one item from stored records and recovers its current plan in a new session. It serves jobs AJ2 (explain why work is blocked) and AJ4 (transition work with evidence).

| Operation | What it does | Why it exists |
|---|---|---|
| `concord_work_trace.history` | Reads retained records of mutations to an item. | An agent can inspect recorded changes without assuming an event log exists. |
| `concord_work_trace.relations` | Reads a bounded graph of work relations. | An agent can explain blockers and their relationships. |
| `concord_work_trace.resume` | Reads the step summary by default, the stored step plan with attempts, or the retained plan, Clarify, diagnosis and removal-scope documents. | Current records, not a lossy model summary, supply work context across sessions. |
| `concord_work_trace.mutation_result` | Reads a retained original mutation result in fragments. | An agent can recover the original result when it does not fit in one response. |
| `concord_work_trace.project_retirement` | Reads whether a Project session is ready to close or be replaced. | A cross-repository session needs preservation and departure facts before host-owned placement changes. |

### `concord_domain`

**Value:** Goal A (formal product law and domain architecture): the tool makes a Product's Domains and their current law retrievable. [TS2](.concord/law/specs/agent-tool-surface-budget.md) gives it the Domain navigation and detail intents.

| Operation | What it does | Why it exists |
|---|---|---|
| `concord_domain.list` | Lists a Product's Domains. | Domains provide the stable architectural route to Product knowledge. |
| `concord_domain.detail` | Reads one Domain's details, current law and relations. | An agent can inspect the architectural home and governing context of work. |

## Mutation tools

### `concord_work_define`

**Value:** Goal D (programmed tools over prose instructions): one typed call records one work intent. Goal A (formal product law and domain architecture): for Product-changing work, a revised contract names the affected Domains, the governing law and the intended law changes, and Concord checks them against the Domain registry and current law ([CD-0222](.concord/law/decisions/CD-0222-architecture-bound-product-law-with-package-boundary-code-ownership.md) D5 and D7). It serves job AJ3 (capture needed work without silently cutting scope).

| Operation | What it does | Why it exists |
|---|---|---|
| `concord_work_define.capture` | Creates a work item with Project membership and a Linear issue link. | A need gets one identity and explicit scope without silently narrowing it. |
| `concord_work_define.revise_intent` | Revises an item's intent and optionally its contract. | An agent can clarify a need without changing its identity or lifecycle. |
| `concord_work_define.issue_link_record` | Records a reported Linear issue identity on a work item. | Linear owns planning; Concord retains the link without writing to Linear. |

### `concord_work_transition`

**Value:** Goal C (plain workflow definitions and reusable implementations): shared workflow machinery advances each item's stored plan. Goal B (fast, right-sized delivery) says no change ships with zero proof: the tool refuses completion without its required verification evidence. It serves jobs AJ4 (transition work with evidence) and AJ8 (execute operational work with consequence controls).

| Operation | What it does | Why it exists |
|---|---|---|
| `concord_work_transition.lifecycle` | Applies an admitted lifecycle transition with its required evidence. | A work state change must be atomic and completion must carry its required evidence. |
| `concord_work_transition.remove` | Removes a work execution identity and its owned projections after required checks and planning handoff. | Shelved execution must leave operational views while preserving the planning record and removal receipt. |
| `concord_work_transition.workflow_action` | Applies an action admitted by the work item's current workflow. | Shared workflow machinery advances the stored plan without free-form advancement. |
| `concord_work_transition.project_handoff_record` | Records a bounded job addressed to another member Project. | A repository-local session needs a preserved handoff to continue shared work in another repository. |
| `concord_work_transition.project_handoff_consume` | Binds an addressed handoff to the receiving Project under the current contract. | The receiving session must have the right handoff before managed external effects. |

### `concord_work_relate`

**Value:** Goal A (formal product law and domain architecture): when two items change the same law or Domain, an agent can sequence them with both contract versions pinned ([CD-0222](.concord/law/decisions/CD-0222-architecture-bound-product-law-with-package-boundary-code-ownership.md) D6). The tool also replaces an item's Project membership as one complete set. It serves job AJ5 (relate and scope work).

| Operation | What it does | Why it exists |
|---|---|---|
| `concord_work_relate.set_memberships` | Replaces one work item's complete Project membership set. | One atomic replacement preserves membership invariants across Projects. |
| `concord_work_relate.resolve_overlap` | Records a version-pinned sequencing relation between two items. | Agents can coordinate concurrent work without treating overlap itself as a block; Git reconciles later merges. |

## Rules shared by the tools

- Each tool has a closed set of operations. Unknown operations and invalid requests fail closed.
- Reads are bounded, report omissions or unavailable authority, and never mutate or repair state.
- A mutation call expresses one domain intent. Its Concord SQLite effects commit atomically; it is not a mixed batch.
- Mutations use expected versions where applicable, so stale state is refused, and an idempotency key, so a retry does not duplicate an effect.
- SQLite-only operations complete inline or fail without effect. Native systems such as git, GitHub and CI retain execution authority; Concord records intent, evidence and status. External effects are not part of the SQLite transaction.

## Records behind the guide

| Record | Rules or context |
|---|---|
| [CD-0005](.concord/law/decisions/CD-0005-concord-agent-tool-surface.md) | Current read and mutation surface, invariants and authority boundaries. |
| [TS1 jobs](.concord/law/specs/agent-tool-surface-jobs.md) and [TS2 granularity](.concord/law/specs/agent-tool-surface-budget.md) | Agent outcomes and how tools are grouped. |
| [TS3 reads](.concord/law/specs/agent-read-tool-contract.md) and [TS4 mutations](.concord/law/specs/agent-mutation-tool-contract.md) | Read bounds, mutation boundaries and native execution. |
| [CD-0222](.concord/law/decisions/CD-0222-architecture-bound-product-law-with-package-boundary-code-ownership.md) and [CD-0060](.concord/law/decisions/CD-0060-domain-registry-enactment.md) | Domain identity, law and coordination. |
| [CD-0213](.concord/law/decisions/CD-0213-linear-mcp-is-the-only-planning-authority.md) | Linear planning and recorded issue identity. |
| [CD-0178](.concord/law/decisions/CD-0178-each-repository-gets-its-own-coordinator-session.md) and [CD-0182](.concord/law/decisions/CD-0182-session-opener.md) | Repository-local sessions, handoffs and retirement readiness. |
| [CD-0016](.concord/law/decisions/CD-0016-context-continuity.md) and [C19](.concord/docs/clarifications.md#c19-agent-context-continuity) | Current-state reads and context continuity. |
| [CD-0142](.concord/law/decisions/CD-0142-operator-directed-execution-removal.md) and [retention policy](.concord/law/specs/compaction-retention-policy.md) | Execution removal and retained work. |
| [CD-0013](.concord/law/decisions/CD-0013-workflow-engine-mechanism.md), [CD-0229](.concord/law/decisions/CD-0229-plain-workflow-definitions-without-work-item-size-classification.md) and [CD-0201](.concord/law/decisions/CD-0201-workflow-action-admission-is-derived-once-and-every-reachable-state-stays-live.md) | Workflow actions, definitions and admission. |
