---
{
  "id": "priorities",
  "title": "Concord priorities",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "product-root:concord",
  "applies_to_domain_ids": [],
  "product_wide_rationale": "The sole canonical source of the operating envelope, the lasting requirements, the constraints, and the conflict rules, and the standing law that serves Concord's goals. Every Domain defers to it."
}
---
# Concord Priorities

> **Status:** Public constitutional planning authority.\
> **Codename:** Concord (concordance: bringing scattered work into one view).\
> **Created:** 2026-07-25, from product-design work.\
> **Authority:** The public [`Sharper-Flow/concord`](https://github.com/Sharper-Flow/concord) repository is the authority for this document and its accepted companions. This file ranks first among Concord's law. It is the **sole canonical source** for the operating envelope, the lasting requirements, the constraints, the conflict rules (Appendix A), and the standing law that serves the operator's goals in [`../../docs/product-vision.md`](../../docs/product-vision.md). `product-vision.md` is guidance, not law. A decision record it cites stays the authority for what that record decides. Companion documents link here; they do not redefine them.

---

## Purpose

[`../../docs/product-vision.md`](../../docs/product-vision.md) records Concord's purpose, the operator's goals, and
their measures as guidance; it is not law. This file holds the rules that serve
those goals: the constraints, the conflict rules that decide between goals
(Appendix A), and the standing law.

Precedence:

- A companion document contradicts this file: this file wins.
- This file conflicts with an accepted decision record: this file sets the
  direction, and the conflicting record is amended under [`CD-0036`](../decisions/CD-0036-breaking-law-cutovers.md) D2
  (in place when compatible, by a superseding record when breaking) before
  work relies on it.

### Agent boost and automatic bookkeeping

Concord must supply the current work context, required files, and approved
bounded job when an agent starts or resumes work and when that context changes.
The agent needs no separate call to fetch them.

Concord records every fact it can derive from the worktree, Git, CI, its store,
or the planning link. An agent never transcribes those facts: `HEAD`, base,
ancestry, merge and CI results, delivery, lifecycle after merge, request identity,
and expected versions are derived at their owning boundary. A missing fact that
Concord can derive is derived at the point of use, not refused back to the agent
as bookkeeping.

An agent call to Concord is for a decision, such as an approval, a verdict, or a
choice between routes. Other coordination writes happen as side effects of work
already performed, with **zero extra bookkeeping calls**. Every refusal names
the exact supported next call, or Concord takes that call itself.

Automatic bookkeeping preserves required approvals, expected-version and
idempotency checks ([TS5](../specs/agent-call-context-contract.md) §§5–7), and
evidence binding to its immutable subject
([CD-0008](../decisions/CD-0008-concord-mechanism-hardening.md) D2). A derived
expected version is the version the agent's work read, never the version
current at the write. Bookkeeping never silently rebases a mutation onto newer
state, invents missing evidence, or takes over a native system's external
effects.

Concord records workflow calls, extra bookkeeping calls, and coordinator minutes
per work item, together with the observation window. Call counts include refused
and retried calls; unavailable measurements stay unknown, not zero. Targets for
total workflow calls and coordinator minutes stay open, with no numeric ceiling
or admission gate until the operator sets one.

---

## Lasting requirements and current design

This section covers Concord's own Product rules only. Another Product adopts it
through its own decision. The block quotes hold text the operator approved word
for word on 2026-12-23; the lines around them explain that text and add nothing
to it.

### Who may change a rule

> For Concord's own Product rules, a lasting requirement is an outcome or
> protection whose exact wording the operator has explicitly approved as lasting.
> Every other rule is current design, temporary if it names an end condition.
> Neither a rule's wording or location nor past approval of a change makes it lasting.
>
> An agent must obtain the operator's approval of the exact text to add, amend,
> or retire a lasting requirement before implementation. A change that stops
> meeting a lasting requirement must amend or retire it with or before that
> change. An agent may change how Concord meets a lasting requirement without this
> approval.
>
> This reservation is additional to the six approval classes and takes precedence
> over Concord's deletion exemption and the six-classes-only rule for law changes,
> solely for additions, amendments, and retirements of lasting requirements.
> Other approvals, operator-only gates, stated operator preferences, and tool
> refusals keep their current force and limits.

Where another Concord law says that only the six approval classes require
approval of a law change, this reservation still applies.

### Lasting requirements

These five are the only rules the operator has approved as lasting:

> 1. A person or agent picking up a change managed by Concord can tell, without
>    the prior session, what must be true, who decided it, what is still open,
>    and what proves it. Concord pursues the lowest cost per accepted change that
>    still meets this outcome and its protections; an increase in cost on its own
>    does not breach the requirement.
> 2. An agent reading a Concord rule can tell who may change it, whether it is
>    a lasting requirement, current design, or temporary design, and what outcome
>    or protection a change must preserve when that could be confused with how
>    Concord provides it.
> 3. Concord's own development must find and remove slop and dead code: in the
>    same change for bloat that change introduced, and through follow-up to
>    closure for unrelated cleanup.
> 4. Concord can coordinate agent-led software development on one machine
>    without requiring a second machine to run Concord.
> 5. Concord supports coordinating agent-led software development through
>    OpenCode.

### Rules that do not say which kind they are

Most Concord rules do not say which kind they are. Read a rule that is not
listed above as current design, or as temporary design if it names an end
condition. That includes a rule that says "permanent" or "must not change", and
one whose file records an operator approval. The rule still binds as written,
including any end condition, until it is amended or retired through the existing
route. Every approval requirement, operator-only gate, stated operator
preference and tool refusal that covers a change to it still applies.

### Outcomes and methods

> When Concord's Product law describes both an outcome or protection and how
> Concord provides it, state them separately if mixing them could obscure what a
> change must preserve. An implementation requirement remains binding until
> amended through the existing route. This distinction does not change any
> approval, review, or compatibility duty.

---

## Operating envelope

Concord is permanently scoped to one installation per host, while remaining
optimized for many concurrent agents.

- **Many concurrent agent sessions.** Many OpenCode sessions run in parallel against the same local state.
- **One installation per host.** More than one human may hold the operator role on
  an installation; each acts and approves under their own identity, verified by
  the host or frontend that carries the answer. A separate installation keeps
  its own live workflow memory.
- **Agents are first-class machine participants.** Agents read, write, and execute alongside the operator; they are not second-class consumers of a human-oriented GUI.
- **Web UI is optional.** A browser-based view may appear later, but it is not the design center.
- **No team-server ambition.** Concord grows no team server, shared boards, or
  user directory of its own; the host decides who holds the operator role. Git
  shares durable Product knowledge between independent installations.

If a proposed capability conflicts with this envelope, it does not belong in
Concord.

---

## Constraints

- Single machine.
- OpenCode is the agent host.
- Data safety follows S and P10. Modifying production application data and risking irreversible
  customer-data loss require operator approval. The operator may explicitly approve an explained
  irreversible loss without a verified recovery route. Lack of recovery is not a separate approval
  class or absolute stop outside the six classes (CD-0243 D2, D5).
- Slop and dead code: [lasting requirement 3](#lasting-requirements) holds even
  where it slows agents down. Rule R1 says which change removes the bloat.

---

## Ownership-aligned placement

See [`../../docs/capability-placement.md`](../../docs/capability-placement.md).

---

## Standing law

The order of the sections below carries no rank. The labels R3, P12, and U name
conflict rules in Appendix A.
[`CD-0230`](../decisions/CD-0230-the-conflict-rules-are-one-checked-table-and-an-agent-changes-law-that-is-not-serious.md)
owns their enforcement, recorded application, and law-change authority.

### Product law and Domain architecture (goal A)

Concord keeps a pruned, versioned, architecture-bound statement of what each
Product must keep true. Accepted specifications and decisions are law. Code,
workflows, and evidence serve that law. Agents enact and change law under R3.

- Durable Product knowledge is navigated through **Product → Domain**, with
  current law, active work, evidence, and decisions together.
- Every current law record has one canonical Domain home; Git history keeps
  a deleted law record, and the current view omits it.
- A clean Git merge, passing tests, or heuristic similarity score cannot prove
  Product concordance.
- Semantic analysis may suggest duplicate or conflicting law; it never owns
  persistence, supersession, or blocking.
- Product-changing work declares its affected Domains and governing law IDs
  under [`CD-0222`](../decisions/CD-0222-architecture-bound-product-law-with-package-boundary-code-ownership.md)
  D5.

See [`../decisions/CD-0222-architecture-bound-product-law-with-package-boundary-code-ownership.md`](../decisions/CD-0222-architecture-bound-product-law-with-package-boundary-code-ownership.md),
[`../../docs/specs-as-laws.md`](../../docs/specs-as-laws.md), and
[`../../docs/product-data-model.md`](../../docs/product-data-model.md).

### Data safety (constraint)

Concord-owned state is trustworthy, durable, and evolvable without destructive
migration or manual repair. The data model can grow, shrink, and reshape
without corrupting in-flight work or historical records.

- Agent-facing writes queue behind one writer with no escaped busy failure on the accepted population, no lost or duplicated effect, and no retry storm. Reads are lock-free. [CD-0045](../decisions/CD-0045-writer-admission-invariant.md) requires ten-process correctness proof, not a write-latency percentile target.
- The store keeps current state and finite verified snapshots, and each correction writes the corrected current rows ([CD-0242 D2](../decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d2-the-store-keeps-current-state-and-finite-snapshots-not-history)).
- Acknowledged consequential operations — approvals, workflow dispatch
  and terminal transitions, cross-authority step claims, and producer evidence —
  are durable across power loss and OS crash (CD-0050); ordinary writes are
  durable through the last consequential boundary and never corrupt the store.
- Workflow and schema changes must be safe for in-flight work.
- **SQLite sole authority** for operational state (CD-0002 I1), subject to CD-0011's accepted
  falsifiers. It writes current rows in one transaction, checked by an expected version and recorded by its idempotency key ([CD-0242 D2](../decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d2-the-store-keeps-current-state-and-finite-snapshots-not-history)).

### Quality (goal E)

Work is done correctly before it is declared done. Quality is defined by
attributes, not by a fixed gate count.

**Concord's quality attributes are:**
- Intent fidelity — the delivered outcome matches the stated intent.
- End-to-end traceability — from need to law to evidence to artifact.
- Evidence-backed completion — completion claims are supported by recorded proof.
- Independent challenge — a party other than the author reviews every change.
  A reviewer's own corrective edits are verified, not reviewed again.
- No silent drift — deviations from spec, architecture binding, or plan are surfaced, not papered over.
- Required-obligation blocking — unmet blocking obligations halt the work.
- Human authority at consequence boundaries — the operator decides the six classes in
  [CD-0243 D2](../decisions/CD-0243-four-roles-and-six-operator-approval-classes.md#d2-the-operator-approves-six-classes-of-decision),
  including law changes within those classes (U, R3, P12), and each addition,
  amendment or retirement of a [lasting requirement](#lasting-requirements-and-current-design).
  Seriousness, Domain count, and crucial size do not independently require approval.
- Durable proof — evidence is retained and inspectable after the work is finished.
- Proportional rigor — each type's template sets its mandatory steps in the item's plan, Main may add depth, and no agent may waive a mandatory step or an operator approval ([CD-0242 D4](../decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d4-types-compose-shared-stages-and-rules-set-the-minimum)).

**What scales proportional rigor.** One input to proportional rigor is the
**declared lifecycle stage** of the thing being worked on (`maturity` and
user-declared `audience_commitment`, at Product, Domain, and repo
level; see [`../../docs/product-data-model.md`](../../docs/product-data-model.md) §8). No stage is
an evidence exemption. Independent maturity and audience obligations combine;
Product-local policy may strengthen but never weaken Concord's global floor.

See [`../../docs/design-constraints.md`](../../docs/design-constraints.md) §10 and
[`../../docs/workflows.md`](../../docs/workflows.md).

### Visibility and continuity

The operator and agents can see the current state of the Product, its Domain
architecture, and its portfolio without blind spots, and they can trust that the
view is fresh enough to act on.

- Reads are bounded, fast, and scoped to a Product.
- Staleness is reviewed before action, with execution blocked according to risk.
- Continuity is preserved across agent sessions and worktree switches.
- Specs, decisions, runbooks, and durable workflow documents remain browsable
  through their Domain home; knowledge does not live only in chat history or a
  flat workflow list.
- **Scope boundary:** "without blind spots" covers what enters Product
  truth, not the session channel that directs agent labor. Operator direction
  given out-of-band is legitimate and invisible to Concord by design; when it
  changes a required end-state, the agent records the complete contract through
  the ordinary update in [workflow-engine contract §4.1](../specs/workflow-engine-contract.md#41-ordinary-contract-updates)
  before continuing against it. Operator approval follows CD-0243 D2; a chat
  message neither updates the contract nor waives current acceptance checks.

See [`../../docs/design-constraints.md`](../../docs/design-constraints.md) §2, §5 for the staleness
and read-path constraints.

### Planning and coordination

Work is planned and coordinated through the Product's Domain architecture, not
just inside individual repositories, initiatives, or changes. Dependencies,
sequences, architectural overlap, and resource contention are visible before
they become blockers or contradictory Product truth.

- Product is the primary planning scope; Domain is the primary architectural lane.
- Cross-project and cross-Domain dependencies are first-class.
- The operator sees what is ready, what is blocked, what overlaps, and what is next.
- Agents operate inside a Product and Domain context rather than hopping between disconnected projects.
- Business grouping lives in Linear under CD-0213 and owns no architectural or law authority.
- See [`CD-0230`](../decisions/CD-0230-the-conflict-rules-are-one-checked-table-and-an-agent-changes-law-that-is-not-serious.md)
  for applying and recording the R2 sequencing rule in
  Appendix A.

### Composable workflows (goal C)

A workflow picks a type and copies its mandatory steps from one template contract into its own plan ([CD-0242 D4](../decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d4-types-compose-shared-stages-and-rules-set-the-minimum)). Common runtime action and payload implementations remain shared.

- Concord owns a full workflow coordination engine: progression, branching,
  retries, evidence, recovery, and forward-linked successor composition. Native
  systems retain external effects.
- One plan-write check validates each plan change.
- Template changes do not alter copied plans for in-flight work.
- Each workflow declares its artifacts, completion evidence, and whether it
  changes Product truth.

See [`../../docs/workflows.md`](../../docs/workflows.md).

### How Concord's own development runs during the rebuild

- New assignments to develop Concord use Concord agents and Concord's workflow.
- Coordinators delegate through native Task, obtain independent Review, and
  record subject-bound outcomes under CD-0242 D5/D8. Concord does not launch
  or attest subagents.
- Work already underway outside the workflow finishes through its existing
  authorized route. It acquires no Concord workflow authority or evidence
  retroactively.
- An authorized repair of a Concord defect that blocks safe workflow recording
  or execution may proceed outside the workflow under
  [CD-0122 D2](../decisions/CD-0122-concord-workflow-scope-and-defect-repair.md#d2-defect-repair-has-an-outside-work-application).
- Delivery timings remain diagnostic; they do not gate workflow adoption.

---

## Companion documents

[`../../docs/README.md`](../../docs/README.md) names the companion documents and what each owns.

---

## Appendix A. Conflict rules (approved by the operator, 2026-10-16)
The operator: "We need to have more matrix thinking. For each conflict, we should have a defined rule." and "I
was thinking a cross-tabulation chart so we have an answer for each combo". The operator asked for proposals
("Fill this in to the best of your ability with rule proposals as well, and I will review") and approved them.

### A1. Goal-by-goal chart
Axes: Law = product law. Arch = domain architecture. Speed = fast, right-sized delivery. Quality = quality and
bloat removal. Safety = data safety. You = the six operator approval classes in CD-0243 D2. Parts =
reusable code and programmed tools. Each pair appears once.

|  | Arch | Speed | Quality | Safety | You | Parts |
|---|---|---|---|---|---|---|
| **Law** | P1 | R3 | P2 | S | R3 | P3 |
| **Arch** |  | R2 | P4 | S | P5 | P6 |
| **Speed** |  |  | R1 | S | U | P7 |
| **Quality** |  |  |  | S | P8 | P9 |
| **Safety** |  |  |  |  | P10 | S |
| **You** |  |  |  |  |  | P11 |

Rules the operator stated:
- R1 (Quality vs Speed): "if the bloat was made by the fix then remove, otherwise create a follow up tech debt
  item".
- R2 (Arch vs Speed): The coordinator identifies the work step that changes the shared Domain and records
  which change waits. The coordinator may pause the whole waiting change during that shared step, and
  explicitly releases it when the other change completes that step. Other changes and work before or after
  that shared step may continue independently.
- R3 (Law vs Speed, Law vs You): change the law and record why; ask the operator only when P12 requires it (CD-0243).

From the operator's earlier answers:
- S: establish data-loss risk and recovery before acting; apply P10 and CD-0243 D5.
- U: a new or changed UI/UX design or interaction waits for operator review and acceptance.
  Minor corrections that introduce no new design or interaction need no fresh approval (CD-0243 D2).
  Deletion within assigned work on Concord follows CD-0243 D3's exemption and its retained exclusions.

Approved proposals (situation, then rule):
- P1 Law vs Arch. A law's home domain no longer owns the behavior the law governs. The law states what must be
  true; the architecture states where it lives. Fix whichever is wrong, and move the law to the domain that
  owns the behavior. Apply R3's approval test.
- P2 Law vs Quality. A current law requires code the agent judges bloat. Never delete what a current law requires.
  Change or retire the law under R3 in the change that removes the code, or in an earlier change. Never merge
  the removal while the law still requires the code.
- P3 Law vs Parts. A law needs enforcement that no reusable part provides. The change that adds or changes the
  law names how the law is upheld, using the cheapest adequate means: an existing check, a focused test,
  review, or clear guidance. Build a new programmed check only when none of these catches a violation that
  matters. Never build a runtime system to enforce a rule that one of these already upholds.
- P4 Arch vs Quality. The cleanest code crosses a domain boundary, or a boundary forces duplicate code. Keep the
  boundary inside the change. An architect step may move the boundary. With no architect step, file a
  follow-up item.
- P5 Arch vs You. An architecture choice also changes what the operator sees or decides. Agents own
  architecture. Consult the operator only when the choice falls within CD-0243 D2's six approval classes.
- P6 Arch vs Parts. A domain needs a variant of a shared part. Extend the shared part with a parameter. Never
  copy it into a domain-local version. If the part cannot fit without a special case, file a follow-up item to
  redesign the part.
- P7 Speed vs Parts. A one-off script or prose instruction ships today; a reusable part or tool takes longer.
  The first time a need appears, ship the one-off and file a follow-up item for the part or tool. The second
  time, build the part or tool before shipping. Never add a new prose instruction where a tool can do the job.
- P8 Quality vs You. The operator asks for a behavior the agent judges adds complexity. The operator's decision
  wins. The agent states the quality cost once, with evidence, before building it.
- P9 Quality vs Parts. A shared part has bloat or fits the change badly. Use the part and fix the part itself,
  not a local workaround. If the fix is larger than the change's scope, file a follow-up item on the part.
- P10 Safety vs You. The agent explains permanent-loss risk and any missing recovery route before asking
  for required approval. The operator may explicitly approve irreversible loss. Without that approval,
  do not risk irreversible customer-data loss. Outside the six classes, lack of recovery alone is not
  an operator-approval requirement or an absolute stop (CD-0243 D2, D5).
- P11 You vs Parts. The operator wants a behavior that no reusable part supports. The operator decides what;
  the agent builds it as a new part or as a parameter of an existing part, not as a one-off.
- P12 Approval test for law changes under R3. Apply CD-0243 D2's six approval classes. Seriousness,
  Domain count, and crucial size do not independently require approval. Adding, removing, or reclassifying
  an operator approval always requires the operator's approval of its exact wording.
  So does adding, amending or retiring a
  [lasting requirement](#lasting-requirements-and-current-design); the exemption
  below does not cover it.
  CD-0243 D3 exempts deletion of Concord's own law, unwanted mechanisms and systems, and tests of retired
  behavior within assigned work on Concord from per-deletion product-direction, UI/UX and governed-scope-cut
  approval. Its recording, law-retirement, independent-review and required-CI duties, exclusions and gates remain.

### A2. Conflict situations

These rules apply without a work-item size classification.

| # | Conflict | Rule | Applied by |
|---|---|---|---|
| 1 | A fix meets bloat | R1 | Agent |
| 2 | Two agents change one domain at once | R2 | Coordinator |
| 3 | A change breaks a product law | R3, with P12 for approval | Agent; operator when P12 requires approval |
| 4 | A change needs a new domain or moves a domain boundary | The architect step decides; apply P12 | Agent; operator when P12 requires approval |
| 5 | Review finds problems | Review fixes problems inside the change's scope and verifies its fixes; file follow-up items for the rest. CD-0242 D5's in-scope blocking-finding rule governs execution exit. | Review fixes; the coordinator ends the loop |
| 6 | A check fails for a cause the change did not make | Do not fix it in the current change. File a bug item. If it blocks shipping, the coordinator schedules the bug first | Coordinator |
| 7 | A change affects UI/UX | U | Operator for new design or interaction; agent for minor corrections under U |
| 9 | Data safety is at risk | S; P10 | Agent assesses risk; operator when CD-0243 D2 requires approval |

## Appendix B. Open conflicts with current Concord text
Not a full sweep. In each case this file's rule wins, and the conflicting text is amended. Row numbers are stable identifiers.

| # | Current text | Conflicting decision |
|---|---|---|
| 3 | None left. CD-0006 D5, CD-0159 D4 and CD-0222 D4 follow CD-0243 D2. The row stays because CD-0243 D6 names it. | Agents change law with a recorded reason; approval follows R3 and P12. |
| 4 | CD-0222 D6: "only the operator may approve compatibility, merger, supersession, or a sequence that changes Product scope." | The coordinator sequences the overlapping step (R2). |
| 10 | Prose instruction files under `.concord/instructions/` given to every agent session. | Programmed tools wherever a tool can do the job (goal D, P7). |
