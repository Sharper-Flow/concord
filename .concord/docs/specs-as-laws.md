# Concord Specs-as-Laws: Conflict Surfacing & Evolution

> **Status:** Aligned v2 under CD-0006, CD-0015, CD-0036,
> CD-0222, and CD-0230. Those accepted decisions are binding; this
> companion explains them.
> **Purpose:** How Concord makes pruned, architecture-bound specifications its
> primary Product deliverable while applying the six operator approval classes
> and preventing silent scope cuts or contradictory
> concurrent work.
> **Origin:** User direction, 2026-07-25.

[CD-0243 D7](../law/decisions/CD-0243-four-roles-and-six-operator-approval-classes.md#d7-the-remaining-owners-use-the-same-approval-boundary)
qualifies every operator-consent clause in this record, including tables and
acceptance criteria. Other admission, safety, evidence, and historical-pin
requirements remain required.

## TL;DR

Specs are Product law, organized through one canonical Domain architecture. When
a **user's request** challenges existing law, Concord identifies and records the
conflict. An agent evolves law within its scope and records why; it asks the
operator only when an approval class or, for Concord's own rules, the
lasting-requirements reservation applies, or information needed to decide is
missing. Agents never silently cut scope. Concurrent Product-changing
work also declares its Domain footprint and exact law revisions, so two cleanly
merging changes cannot silently enact contradictory Product truth. **The
approval boundary follows the six classes and that reservation, not seriousness,
size, or Domain count ([CD-0243](../law/decisions/CD-0243-four-roles-and-six-operator-approval-classes.md) D2-D4).**

---

## 1. The problem this fixes

In the prior system, specs were laws, change validation detected conflicts, and
agents were pushed back. But when a user request implied behavior that conflicted with a spec,
agents too often **silently cut scope** during research / design / prep — *"this
goes against spec law X, so I'll drop that part"* — instead of explicitly
resolving the conflict. The user discovered the scope reduction
**late**, after the agent already complied.

The conflict needs an explicit resolution, not an unrecorded scope cut. The
approval boundary determines whether that resolution belongs to the operator
or the agent.

---

## 2. The principle: specs are laws; law-change authority follows CD-0230

- **Specs are laws:** agents respect them; drift is prevented. (Prior-system
  strength — unchanged.)
- **Law changes use the six approval classes:** operator approval is required
  only under CD-0243 D2 and, for Concord's own rules, the
  [lasting-requirements reservation](../law/constitution/priorities.md#lasting-requirements-and-current-design).
  Seriousness, size, and Domain count are not independent triggers. Otherwise
  the agent changes law within scope and records why. A revision enacted
  without operator approval has the `derived` authority tier, including when the prior revision was operator-approved
  ([CD-0230](../law/decisions/CD-0230-the-conflict-rules-are-one-checked-table-and-an-agent-changes-law-that-is-not-serious.md) D4).
- **A law conflict requires an explicit resolution.** Ask the operator when a
  class or the lasting-requirements reservation applies, or needed information
  is missing; otherwise decide and record the reason. Never silently cut governed scope to avoid the conflict.

---

## 3. The conflict-surfacing flow

When a user request (during research / design / prep) touches behavior governed by
an existing spec law **and** the request implies conflict or stretch:

1. **DETECT** — identify the specific spec law(s) challenged.
2. **Classify** — apply CD-0243 D2-D4. A conflict alone does not require approval.
3. **Resolve** — use §4. Ask only for an applicable approval class, a lasting
   requirement or missing information; otherwise decide within scope and record
   why. Keep current tool gates and admitted recovery routes (CD-0243 D6-D7).
4. **RECORD** — whichever path is chosen, the decision is auditable (§5).

This flow is a **required step**, not optional agent behavior.

---

## 4. The three options

| Option | Meaning | When |
|---|---|---|
| **(a) Clarify intent** | The conflict may be a misunderstanding; disambiguate the request. No spec change. | The request is ambiguous or the agent misread the law's scope. |
| **(b) Evolve the spec** | The agent records an explicit law delta and its reason. Operator approval follows the six classes and, for Concord's own rules, the lasting-requirements reservation; without it, the revision is `derived`. | The request genuinely requires the law to change. |
| **(c) Consciously accept scope reduction** | The user agrees to cut scope to comply. Recorded explicitly as a user decision — never silent. | The user decides the law should stand and the scope cut is acceptable. |

---

## 5. Structural enforcement (not just agent policy)

Silent scope-cut can't be fixed by instruction alone — agents will still drift.
Concord enforces **structurally**:

- A check that detects when a change's scope was reduced relative to the user's
  request **and** a spec law governed the cut area → blocks unless the user
  explicitly chose (c) or the law was explicitly evolved through (b).
- The conflict-surfacing step is **required**, not advisory.
- (Exact enforcement mechanism — gate hook, validator invariant, or structural
  block — is a design question; see §7.)

CD-0006 fixes the workflow policy:

- detect conflicts at every scope-changing boundary;
- gather and resolve them during planning so execution normally runs against settled
  law;
- group requirements that share one root conflict while keeping unrelated conflicts
  separate;
- present one planning checkpoint, then ask the human one decision at a time;
- apply the six approval classes and, for Concord's own rules, the
  lasting-requirements reservation to law changes, record the reason for agent-owned
  amendments, and retain operator approval for governed scope reductions
  ([CD-0230](../law/decisions/CD-0230-the-conflict-rules-are-one-checked-table-and-an-agent-changes-law-that-is-not-serious.md) D4; CD-0243 D2-D7);
- route newly discovered execution conflicts back to planning; and
- block completion while any law conflict remains unresolved.

CD-0006 D10 adds the **spec mandate** refinement:

- When planning approves spec deltas, the approved change contract carries a
  mandate listing exactly which specs that change may modify.
- During execution, modifications to mandated specs are authorized work, not law
  violations. This prevents the failure mode where a change created to
  replace a spec blocks itself during execution.
- Specs outside the mandate still enforce as laws.

CD-0036 separates compatible amendment from breaking replacement:

- a compatible amendment keeps the same stable law ID and changes its content
  hash;
- a replacement that requires existing consumers to reconsider their contract
  deletes the old record and uses a new law ID; no relation records it
  (CD-0036 D2); and
- workflow contracts name laws by ID and store no law freshness hashes
  (CD-0036 D1), while Git remains the sole law author.

This rule removes the overwrite-or-replace guess from workflow authority. The
operator's Git delta declares the answer, and Concord enforces its consequence.

CD-0222 makes Product law architecture-bound and primary:

- every current specification and decision has exactly one home Domain;
- every Product-changing work contract names one home Domain, all affected
  Domains, exact governing law revisions, authorized additions/modifications,
  and verification obligations;
- concurrent edits to the same law or Domain reconcile through Git, without a
  shared-Domain execution gate or compatibility resolution (CD-0222 D6); and
- the checks rerun transactionally at every authoritative consequential action.

Independently introduced law can contradict inside one Domain without sharing
an ID. The later-merging item integrates main and reassesses changed dependencies
under CD-0222 D6-D7. Semantic similarity cannot author a law decision.

The current-law view stays pruned structurally: one canonical Domain home per law,
explicit replacement, no dangling relations, and deleted law outside the
default browse path. Semantic deduplication remains human-owned because no
heuristic can prove two obligations equivalent.

---

## 6. Auditability

Every spec-law challenge during a change is recorded: *which law, which request,
which option chosen, by whom, when.* No silent compliance. The change's history
shows the legislative moments explicitly.

---

## 7. Relationship to prior-system evidence

| Prior-system behavior | Concord treatment |
|---|---|
| Change validation detected spec conflicts | **Preserved as an outcome, redesigned structurally** through Git-derived law checks and typed refusals. |
| Spec deltas modified or superseded accepted law | **Preserved as an outcome** through Git law deltas and revision identity, with approval following CD-0243 D2 and D4. |
| Agreement/design checkpoints surfaced legislative choices | **Preserved as explicit decisions** with operator consent only under the six classes, without requiring one universal workflow shape. |
| Concurrent changes may affect the same architecture | **CD-0222 D6-D7** requires Git integration and dependency-specific revalidation, not an overlap gate. |

These rows record how observed prior-system outcomes map to Concord shapes.
Concord does not call, mirror, or dual-write another coordination system's runtime state.

---

## 8. Implementation state

CD-0036 breaking-law cutovers are implemented. CD-0222 is accepted constitutional law, but its Domain
identity, architecture-bound contract,
and read-surface mechanisms remain follow-up implementation work. Issue #192 does
not claim those runtime outcomes are complete.

---

## 9. Relationship to other docs

| Doc | Link |
|---|---|
| [`specs-as-laws.md`](./specs-as-laws.md) §2 | The guiding principle: specs are laws; law-change authority follows CD-0230 D4. |
| [`../law/decisions/CD-0012-bind-stated-goals-to-delivered-outcomes.md`](../law/decisions/CD-0012-bind-stated-goals-to-delivered-outcomes.md) | **Accepted CD-0012** — the counterpart direction. This document governs scope **contraction** under spec-law pressure; CD-0012 governs outcome **substitution and dilution** through explicit clarification, ordinary contract revision, or deferral. Contract updates do not waive law-conflict resolution or permit silent contraction. |
| [`../law/decisions/CD-0036-breaking-law-cutovers.md`](../law/decisions/CD-0036-breaking-law-cutovers.md) | **Accepted CD-0036** — contracts that name laws by ID, compatible same-ID amendments, and breaking replacement by deletion and a new law ID. |
| [`../law/decisions/CD-0222-architecture-bound-product-law-with-package-boundary-code-ownership.md`](../law/decisions/CD-0222-architecture-bound-product-law-with-package-boundary-code-ownership.md) | **Accepted CD-0222** — Domain-owned law, architecture-bound work contracts, Git reconciliation of concurrent changes, and retained SQLite execution authority. CD-0213 places business grouping in Linear. |

---

*Specifications are Concord's Product deliverable. Laws bind agents through one
Domain architecture; law changes follow CD-0230 D4, and only the operator
accepts a governed scope cut.*
