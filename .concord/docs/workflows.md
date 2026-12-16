# Concord Workflows

> **Authority:**
> [CD-0218](../law/decisions/CD-0218-the-live-workflow-catalog-retains-its-execution-types.md)
> and
> [CD-0229](../law/decisions/CD-0229-plain-workflow-definitions-without-work-item-size-classification.md).
> [CD-0242](../law/decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md) D2, D4, D6, D13, and D14 govern generated contracts, current state, and finite snapshots.
> Companion to [`README.md`](./README.md),
> [`specs-as-laws.md`](./specs-as-laws.md),
> [`product-data-model.md`](./product-data-model.md).
> **Purpose:** New execution picks one of four workflow types
> (CD-0218 D1); §4 lists them. Each type's required steps live once in the
> step-template contract; work has no size class (§7; CD-0229).
> **Primary surface:** Defined by [`../law/constitution/priorities.md`](../law/constitution/priorities.md); an admin
> panel or web UI is optional and secondary.

**Approval amendment:** [CD-0243 D7](../law/decisions/CD-0243-four-roles-and-six-operator-approval-classes.md#d7-the-remaining-owners-use-the-same-approval-boundary)
qualifies current contract consent and revision authority. Generated contracts
derive from one canonical source with no released workflow-definition version retained
for history (CD-0242 D14). The operator-owned release cutover retains its
existing requirements.

## TL;DR

The live workflow catalog holds four workflow types for new work
(CD-0218 D1; §4). Work has no size class (§7; CD-0229). Public projections
derive from the step-template contract, and no released workflow-definition
version, pin, or catalog list is retained for history (CD-0242 D14). The cutover
is one documented migration with a verified snapshot and the operator's approval
of its destructive operation (CD-0242 D13).

The primary operator interacts through host-started agent sessions: the
operator starts each session, and agents use Concord's typed work and workflow
operations. Optional grid/table views are projections, not the
primary interface.

The canonical Concord priorities are maintained in [`../law/constitution/priorities.md`](../law/constitution/priorities.md); this document
follows them without restating them.

---

## 0. Audience and primary surface (resolved)

- **Primary operator surface:** follows [`../law/constitution/priorities.md`](../law/constitution/priorities.md).
  The host starts each session and owns its worktree placement (CD-0088 D1).
- **Entry responsibility:** narrow start/resume actions. Substantive
  workflow decisions happen after selection.
- **Human questions:** provide purpose, relevant context, concrete examples, and
  consequences before asking one decision at a time.
- **Web / admin panel:** optional; a grid/table projection for humans, not the
  daily operating surface.
- **Session entry:** the host owns operator session start and resume
  (CD-0078) and worktree lifecycle (CD-0088 D1). Concord derives session
  context; no Concord command starts a session or owns its worktree.
- **Agent surface:** CD-0005's eight scenario-validated tools through the accepted
  `concord.ts` custom-tool adapter and short-lived Go CLI. No plugin/MCP v1 and no
  separate human-only GUI required for correctness.

---

## 1. The shift: from one workflow to a plurality

Concord owns durable progression, branching, attempts, evidence, and recovery
across its workflow types; each launch is one admitted attempt with its own
authority (CD-0242 D6). Native systems still execute git, CI, cloud,
database, and other external effects. Arbitrary inline workflow languages are
out of scope.

- **Types:** new execution picks one of the four workflow types; a
  retired family ref refuses before any capture or contract write (CD-0218 D1).
  §4 lists them.
- **Canonical source:** each type's required steps live once in the
  step-template contract, and no released workflow-definition version, pin, or catalog list is
  retained for history (CD-0242 D14). No event log, fold, upcaster, or replay
  exists; the store keeps current state and finite snapshots (CD-0242 D2).

---

## 2. The workflow-type model

A **workflow type** is an execution type in the live catalog. Its ordered
required steps live once in the step-template contract (§4; CD-0229 D1), and
the live catalog holds four types (CD-0218 D1). What a type fixes:

| Aspect | Meaning |
|---|---|
| **Steps** | The type's ordered required steps, declared once in the step-template contract (§4; CD-0218 D1). |
| **Artifacts** | What it produces (a spec delta? a report? findings? nothing durable?). |
| **Completion criteria** | How it's "done" (a contract satisfied? a report submitted? a signal fired?). |
| **Value statement** | One sentence stating the work value: what it delivers and why it matters. |
| **Contract** | The contract fields recorded for the work. See §2.1a. |
| **Product-truth effect** | Closed `changes_product_truth` classification; architecture bindings and permitted law revisions follow [CD-0222 D5](../law/decisions/CD-0222-architecture-bound-product-law-with-package-boundary-code-ownership.md), as amended by [CD-0230 D4](../law/decisions/CD-0230-the-conflict-rules-are-one-checked-table-and-an-agent-changes-law-that-is-not-serious.md). |
| **Staleness rule** | Whether execution is blocked while the workflow's inputs or upstream state are stale. |
| **Active visibility** | Which gates/problems are surfaced by default vs. hidden behind history. |

Common runtime action and payload implementations remain shared; there is no
definition registry, digest, parts catalog or composition compiler
(CD-0229 D1). Public schemas and tool contracts derive from the template
contract under CD-0242 D14.

### 2.1 Value statement invariant

Every work item must carry a **one-sentence value statement**,
recorded at creation and reviewed at each gate. It is not a marketing blurb; it
answers:

> *If this succeeds, what concrete product capability or risk is changed?*

The value statement is part of the durable workflow record and is visible in the
Product → Domain browse surface.

The value statement answers *why the work matters*. The plan states the
observable outcome and proof strategy; independent Review judges the delivery.

### 2.1a Contract and plan

Every work item carries a contract. The approved plan records
the observable outcome and proof strategy. A newly recorded plan lists each outcome with its done condition, evidence and dependencies, each touched path with its role, and each decision with its status; a plan recorded earlier is served as stored. Work discovered outside the agreed
scope forward-links as successor work under CD-0006 R1; it never substitutes.

The driving agent can [insert a reviewed step as a prerequisite](../law/specs/workflow-engine-contract.md#12-workflow-types-prelude-and-step-admission)
of eligible steps, which then wait for its completion. The
[architecture-writing method](../../skills/concord-architecture-writing/SKILL.md#plan-an-architectural-change)
uses this to put an independent plan review before implementation. The driving
agent gets that review before approving the contract; the engine does not
enforce that approval order.

The default `concord_work_trace.resume` view summarizes each stored step,
including derived `completed` and `reviewed` flags, without attempts.
`view=attempts` reads the stored step plan including attempts.
`view=documents` reads the retained plan, Clarify, diagnosis and removal-scope text with the
work version at which each was recorded. Any view can use lossless fragments. These documents are read on
demand, never injected at session boot
([CD-0016](../law/decisions/CD-0016-context-continuity.md)).
A retained document is a record, not approval evidence. A document recorded
before a contract or type change is served as stored.

Contract changes use [workflow-engine contract §4.1](../law/specs/workflow-engine-contract.md#41-ordinary-contract-updates).
The update appends the next retained version without resetting the step or
discarding evidence. Earlier version content remains immutable; the candidate
still needs applicable independent proof. An execution-time
law conflict still stops work for planning resolution before execution resumes.

Research may conclude that no change is needed. Independent native Task Review
records its reviewer, result, commit and actual result link on the reviewed
step. A final review requires a clean pass.

### 2.2 Factored lifecycle truth

See [`clarifications.md`](./clarifications.md) R3.

### 2.3 Structural staleness review / block rules

See [`clarifications.md`](./clarifications.md) R2.

CD-0222 adds one non-optional preflight for Product-changing workflow types. An
approved contract carries one home Domain, all affected Domains, exact governing
law revisions, authorized law/Domain/relation modifications, and law-linked
verification obligations. Overlap with another nonterminal Product-changing
contract blocks neither item: an agent may record the sequencing as a
`depends_on` or `blocks` relation through
`concord_work_relate.resolve_overlap`, and the item that merges later
reconciles through Git
([CD-0222 D6](../law/decisions/CD-0222-architecture-bound-product-law-with-package-boundary-code-ownership.md#d6-concurrent-work-reconciles-through-git)).
Architecture and law checks rerun inside the transaction at every consequential
mutation (D7).

### 2.4 Minimal active-work visibility

Default Concord views are intentionally minimal:

- Show **active gates** and **active problems** first.
- Show **what blocks execution right now**.
- Completed history, archived work, and passive context are available through
  explicit drill-down, not cluttering the default Product view.

This applies to the session entry, any admin panel, and agent-tool read
surfaces.

### 2.5 Product → Domain navigation

Workflows are reached primarily by **Product → Domain**, not by a flat list of
changes or external planning groups.

- A Product owns canonical Domains and has Project memberships. Projects do not
  become architecture identity.
- Each Domain lists current law, typed dependencies, active workflows, evidence,
  decisions, and recent changes.
- A workflow or change is **architecture-bound history** from the Domain view, not the
  top-level browse path.
- Business grouping lives in Linear under CD-0213 and owns no architecture authority.

---

## 3. Complete work-kind taxonomy

Concord covers the full spectrum of work a Product accumulates:
feature delivery, operations, database work, defect repair, configuration,
infrastructure, options research, evidence research, architectural decisions,
RCA, and static-analysis runs. These are business work categories, not the
operator-kind vocabulary.

Operator kinds (task, bug, research, decision, other) and workflow types are
two closed vocabularies, kept separate (CD-0077 D1). The kind stays capture
metadata: after intake the driving agent picks the type — `change`, `fix`,
`research`, or `removal` — and Concord copies that type's required steps from
the template contract (CD-0218 D1; CD-0229 D1). Work has no size class.

A single workflow can spawn another: research may surface a defect, which
matures into fix work, which may grow into a change.

---

## 4. Workflow types

Every workflow starts with intake, then picks a type. A newly copied plan
requires Clarify before its planning step; older plans without Clarify do not
gain it on a type switch. Each type's ordered required steps — with each
step's skill, helper, reviewed flag and admitted actions — are listed once in
the machine-readable template contract
[`contracts/workflow-step-templates.v1.json`](../../contracts/workflow-step-templates.v1.json);
docs hold no hand-written copy. Research records findings, conclusions and
recommendations and may conclude `no_change`
(CD-0218 D1). The retired family refs select no new
execution, and no alias maps a retired ref to a type (CD-0218 D1).
[CD-0218](../law/decisions/CD-0218-the-live-workflow-catalog-retains-its-execution-types.md) requires
an architecture spike to resolve through a separate reviewed and accepted
decision and assigns that obligation to the cutover owner's approved
successor set. Research reports do not enact legislation (CD-0218 D1).

External analysis covers architecture-inconsistency detection, AI-slop
detection, and spec/implementation drift audit, among others. The host
selects and runs the external tool; tracked work in a workflow type records
the declared scope, report, and evidence (§5).

---

## 5. Coordinating external analysis tools

Analysis tooling is an external native authority. Concord does not implement
or ship scanners. Tracked analysis work records the external run's scope,
report, and evidence in the steps its plan declares; that output is advisory
input, not a verdict. Host-owned methodology selects the tool and analysis
procedure. This boundary
follows
[CD-0043 D1](../law/decisions/CD-0043-host-specific-methodology-stays-host-owned.md#d1-methodology-is-not-durable-coordination-state),
and [CD-0055 D4](../law/decisions/CD-0055-repository-check-authority.md#d4-heuristic-judgment-warns-it-never-blocks).

---

## 6. Relationship to work-type taxonomy

- **Business work categories** (ideas / bugs / optimization;
  the taxonomy in §3) describe *what the work is*.
- **Workflow types** describe *how that work executes*; §3 keeps business
  categories and operator kinds separate from the type vocabulary.

---

## 7. Composition

[CD-0229](../law/decisions/CD-0229-plain-workflow-definitions-without-work-item-size-classification.md)
is accepted law. This section states its model, not the current implementation
status.

1. **Composition across work items — resolved:** forward-link the successor
   workflow/work item, then let the current workflow finish. Each retains
   independent authority and recovery. No nested child execution or parent
   waiting (CD-0006 R1).
2. **One template contract:** each type's required steps live once in the
   step-template contract, and picking the type copies them into the item's
   stored plan. Public schemas and tool
   contracts derive from the template contract, without a definition
   registry, digest, parts catalog or
   composition compiler (CD-0229 D1; CD-0242 D14).
   Retry and correction use the owning ordinary action, including replacement
   of an existing record after its step has passed. Record-only writes hold the
   step and lifecycle; completed delivery-link edits do not reopen work
   ([workflow-engine contract §4.2](../law/specs/workflow-engine-contract.md#42-ordinary-retry-and-record-correction)).
3. **Mandatory stages:** each live type's template supplies its required steps.
   Work has no size classification or size-derived review gate (CD-0229 D4).
   Main may add research, architecture or planning depth but cannot waive a
   mandatory stage or operator approval (CD-0242 D4).

---

## 8. Relationship to other docs

| Doc | Link |
|---|---|
| `product-data-model.md` §6 | Product → Domain navigation. |
| `specs-as-laws.md` | Workflow evolution couples to spec evolution. |
| `design-constraints.md` §3 | Workflow evolution constraints; public projections derive from the step-template contract (§7; CD-0229 D1; CD-0242 D14). |
| [CD-0218](../law/decisions/CD-0218-the-live-workflow-catalog-retains-its-execution-types.md) | Four workflow types own new execution (CD-0218 D1); the store keeps current state, and the cutover is one documented migration (CD-0242 D2, D13). |
| [CD-0229](../law/decisions/CD-0229-plain-workflow-definitions-without-work-item-size-classification.md) | Plain workflow definitions without size classification. |

---

*New execution picks one of the four workflow types (§4); public projections
derive from the step-template contract (§7; CD-0242 D14).*
