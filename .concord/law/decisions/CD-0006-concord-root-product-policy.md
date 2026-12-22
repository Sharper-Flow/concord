---
{
  "id": "CD-0006",
  "title": "Concord root Product policy",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "product-root:concord",
  "applies_to_domain_ids": [],
  "product_wide_rationale": "Establishes the root Product identity, the one-installation-per-host rule, and the human-approval constitution. Every child Domain operates inside those constraints; none of them owns the constraint itself."
}
---
# CD-0006: Concord Root Product Policy

**Status:** Accepted
**Date:** 2026-08-06
**Decision owner:** Operator
**Scope:** Concord purpose, workflow constitution, governance, operator boundary,
knowledge authority, audience policy, release evidence, and migration policy.

## Context

product-memory-query, PM2–PM10, TS1–TS6, agent-result-envelope, and TS8–TS9 settle Concord's Product-memory
and agent-surface mechanics. Root Product documents still carried older
leans: indefinite coexistence with a prior system, Product-by-Product usability before full
readiness, workflow ownership left open, exposure inferred as reachability, a future
team-server ambition, and production-call evidence before initial release.

The operator resolved those root questions in a sequential clarification session.
This record captures the accepted policy. Three bounded research questions remain
explicitly deferred; they do not weaken the accepted constraints.

## Decisions

CD-0222 governs Domain-bound Product law, architecture-overlap resolution, and
the priority order in D5/D10/R3. D1 and D2 follow product-vision.md and CD-0082 D1.
[CD-0243 D6](CD-0243-four-roles-and-six-operator-approval-classes.md#d6-existing-approval-requirements-follow-these-classes)
governs D5 and D10: law mandates and enactment require approval only under its six classes.

### D1. Product direction follows the goals

[`product-vision.md`](../../docs/product-vision.md) owns Concord's purpose, goals, and measures. Concord
has no successor-readiness requirement toward any other system.

Usability and delivery are judged against those goals and applicable current law.
This removes no accepted release, maturity, quality, or data-integrity obligation.

### D2. Demand-driven migration and correction

Migration and correction follow
[`CD-0082`](CD-0082-migration-is-demand-driven.md) D1. Each selected operation
keeps its local authority and safeguards.

### D3. Full workflow coordination engine; native effects

Concord owns durable workflow progression, branching, retries, evidence, recovery,
and the eventual accepted composition model. Native systems still own external
effects such as git, CI, cloud, database, and service-manager operations.

New execution picks one of four workflow types — `change`, `fix`, `research`, and
`removal` — whose required steps live once in the template contract
[`contracts/workflow-step-templates.v1.json`](../../../contracts/workflow-step-templates.v1.json);
the work kind stays capture metadata and does not classify
([CD-0218 D1](CD-0218-the-live-workflow-catalog-retains-its-execution-types.md#d1-four-workflow-types-own-new-execution)).
Arbitrary inline workflow languages are not accepted.

Workflow composition is accepted in §Resolved research R1.

### D4. Proportional rigor uses independent obligation bands

Rigor uses user-declared **audience commitment**:

- `operator_only` — no stability commitment outside the operator;
- `limited` — known testers/early adopters may rely on it;
- `public` — general users may reasonably rely on it.

Audience commitment is independent of maturity, repository visibility, deployment
visibility, or observed traffic. Concord never infers it.

Maturity and audience commitment contribute independent evidence obligations; the
combined work must satisfy both. Concord defines a global minimum policy.
Product/Domain policy may strengthen that floor but never weaken it.
Concrete obligation bands are accepted in §Resolved research R2.

### D5. Specs are laws

Spec-law conflicts are detected at every scope-changing boundary. Planning owns
clarification, spec evolution, and conscious governed scope reduction so execution
normally proceeds against settled law.

- Related requirements are grouped by root conflict.
- Unrelated conflicts remain separate.
- One planning checkpoint presents conflicts sequentially, one decision at a time.
- Agents detect, explain, and draft changes.
- Law changes and governed scope cuts need operator approval only as
  [CD-0243 D2 and D3](CD-0243-four-roles-and-six-operator-approval-classes.md#d2-the-operator-approves-six-classes-of-decision)
  set it.
- A new execution-time conflict stops and returns to planning.

### D6. Context-rich navigation, not a control center

Substantive approval, conflict resolution, editing,
history and planning happen inside the selected Product/workflow.

Every human question must first provide the purpose, relevant context, concrete
example, and consequence of each option. Concord never asks the operator to choose
between unexplained internal labels.

### D7. Durable authority is divided by fact type

- Concord operational memory owns live workflow state, blockers, approvals,
  versions, and active relations.
- Versioned Product knowledge owns accepted specs/laws, decisions, runbooks, and
  durable completion narratives.
- Search indexes, summaries, and browse views are rebuildable
  projections.

The same fact must never have two authorities.

### D8. One installation per host is permanent scope

Concord runs as one installation per host: one authority store and one set of host
sessions. More than one human may hold the operator role on an installation. Each
acts and approves under their own identity, as verified by the host or frontend
that carries the answer. An approval binds only when its author is a human who
holds the operator role; agent-authored text and shared credentials never count.
Separate installations keep independent live workflow memories. Concord does not
grow a team server, shared boards or a user directory of its own; the host decides
who holds the operator role.

### D9. Initial release evidence is synthetic/scenario-based

product-memory-query/TS1 deterministic conformance remains the pre-go-live release evidence gate.
Supported-model evaluation and production telemetry may inform research but do not
block a pre-go-live release. The first-go-live decision must define supported
populations and re-accept any future measurement gate.

### D10. Approved spec mandate prevents self-blocking execution

When planning approves a change that includes spec deltas, the approved change
contract carries a **spec mandate** listing exactly which specs that change is
authorized to modify. During execution:

- Modifications to mandated specs are authorized work, not law violations.
- Specs not listed in the mandate still enforce as laws.
- If execution discovers it needs to modify a spec outside the mandate, that is a
  genuine new conflict → routes back to planning.

This prevents the failure mode where a change created to replace a spec
blocks itself during execution because the agent treats its own approved purpose as
a violation. The legislator (human) enacted the spec change during planning;
execution is enacting that approval.

## Resolved research (accepted 2026-08-06)

### R1. Workflow composition — forward-linked successors

A workflow may create/link the next workflow or work item, then finish. Each
workflow keeps independent durable authority and recovery. No nested child
execution; no parent waiting on child completion. Bounded parent/child is a
future extension only if a named scenario proves forward-linking is insufficient
and measured evidence justifies the complexity.

Research: [`research/R1-workflow-composition.md`](https://github.com/Sharper-Flow/concord/blob/a98dfe5db3fa2af53bd2d82829aec840e94e64c4/.concord/docs/research/R1-workflow-composition.md).

### R2. Concrete C16 obligation bands — independent bands with high-water-mark combine

Combine formula: `effective_rigor = floor ∪ max(maturity_obligation, audience_obligation)`.

Global floor (all work): stated purpose + owner, at least one proof artifact,
no silent weakening. Maturity bands: prototype (proof artifact), alpha
(functional verification), beta (draft SLOs + graduation criteria), production
(SLO + production readiness review (PRR) + monitoring + rollback), deprecated (sunset date + migration path).
Audience bands: operator_only (minimal threat model), limited (opt-in terms +
proportional review), public (full threat model + security review). Products may
strengthen but never weaken the floor. Prototype/operator_only/limited are
medium-confidence pending calibration against real work.

Research: [`research/R2-obligation-bands.md`](https://github.com/Sharper-Flow/concord/blob/a98dfe5db3fa2af53bd2d82829aec840e94e64c4/.concord/docs/research/R2-obligation-bands.md).

### R3. Workflow composition and boundary freshness

Typed `modifies`, hard/soft `depends_on`, and `forward_link` edges govern
workflow composition. Boundary checks validate pinned revisions. Heuristics may
suggest overlap but never author blocking edges. The completion verdict
classifies the delivered change. No polling, timers, or automatic downstream
rewrites.

## Consequences

### Positive

- Workflow ownership and native execution ownership have separate boundaries.
- Product rigor reflects declared responsibility rather than repository visibility.
- Human legislative authority and operator interaction are explicit.
- One-installation-per-host scope avoids speculative team-server architecture.
- Release evidence does not depend on post-release calls before release exists.

### Cost

- Full coordination is a larger Product commitment than a registry-only workflow
  surface.
- Separate installations may duplicate overlapping work; Concord does not
  solve live cross-installation coordination.

## Supersession and amendments

R1–R3 are accepted. Any future amendment follows the standard operator-decision process.
