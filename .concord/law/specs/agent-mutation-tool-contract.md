---
{
  "id": "TS4",
  "title": "agent mutation tool contract",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "agent-contract",
  "applies_to_domain_ids": [],
  "criterion_bindings": [
    {
      "criterion": 1,
      "scenario": "AJ3-capture-work"
    },
    {
      "criterion": 2,
      "scenario": "AJ4-stale-version"
    },
    {
      "criterion": 3,
      "scenario": "AJ4-completion-missing-evidence"
    },
    {
      "criterion": 4,
      "scenario": "AJ5-resolve-domain-overlap"
    }
  ]
}
---
# Concord Agent Mutation-Tool Contract (TS4)

> **Status:** **Accepted — binding until superseded.**
> **Amended:** 2026-10-18.
> **Decision:** TS4; binding input to CD-0005 §4, TS5–TS6, agent-result-envelope, and TS8–TS9.
> **Binding inputs:** accepted PM3–PM6, compaction-retention-policy domain operations, TS1 jobs/scenarios,
> TS2 budget/granularity, TS3 read surface, and the capability-placement native-authority
> rule.
> **Does not decide:** request context/authorization/idempotency envelope (TS5),
> transport (TS6), shared result/error schema (agent-result-envelope), surface evolution (TS8),
> measurement evidence (TS9), or workflow-type and gate vocabulary.

## Context

TS1's mutation jobs need a bounded mutation surface. The binding inputs are
the accepted PM3 through PM6 and compaction-retention-policy domain operations, TS1 jobs and scenarios, TS2
budget and granularity, the TS3 read surface, and the capability-placement
native-authority rule. This record fixes the
on-demand mutation tools, their operation tables, the batch boundary,
and the inline-versus-durable execution rule. CD-0222 requires typed
architecture binding for Product-changing work; CD-0213 removes planning writes; CD-0042 makes the
generated manifest the only pre-go-live surface identity.
## Contract

CD-0222 requires typed architecture binding for Product-changing work.
Each mutation writes current rows in one transaction; no event append or replay
exists ([CD-0242](../decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md) D2).
CD-0042 makes the generated current manifest the only pre-go-live surface
identity. This contract does not authorize partial Domain writes or any planning write.

Operator decisions follow CD-0243 D2 in conversation: an agent asks the operator only when one of its six approval classes applies. Authority-expanding Product or client-policy changes grant access and require security approval. Explicit cross-Product mutations require `cross_scope`, otherwise `unauthorized`. All surviving authentication, capability, version, authorization, evidence, native proof, atomicity, and durable-operation checks remain required.


The binding contract is sections 1 through 4: the mutation-tool decision with the
native-authority rule, each tool's operation table with core effects, the
batch boundary of one domain intent per call, and the inline-versus-durable
execution rule. Sections 5 through 7
record scenario mapping including the native-run evidence law, rejected
shapes, and falsifiers, and carry no obligation.
## 1. Decision

Concord exposes these mutation tools through OpenCode’s own discovery. Each
entry presents one operation, or one action of `workflow_action`, and is not a
new tool or alias. A role denied a mutation tool cannot find or call its entries. The
[generated manifest](../../../contracts/agent-tool-surface.v1.json) owns the tool count
and the operation set; a difference from this record is a fault in this record.

1. `concord_work_define` — capture one work item, replace its mutable intent, or
   record its Linear issue link;
2. `concord_work_transition` — perform one accepted lifecycle or workflow action
   with required evidence, remove one item, or record or consume one Project
   handoff;
3. `concord_work_relate` — change work membership or typed work relations while
    preserving graph invariants.

The mutation tools do not count toward the always-visible cap in
[TS2 §1](agent-tool-surface-budget.md#1-decision). Exposure does not permit
collapsing authority or consequence boundaries.

External native authorities—GitHub, CI, databases, cloud providers, service
managers, and git itself—retain execution authority. Concord records work intent,
references, evidence, and status; it does not expose a generic external
`execute` tool or proxy provider APIs.

## 2. Tool contracts

### 2.1 `concord_work_define`

**Use when:** an agent must capture a new need or clarify the mutable intent of an
existing nonterminal item. Do not use it for lifecycle, scope, relation, evidence,
or terminal-note changes.

| Operation | Required domain input | Core effect |
|---|---|---|
| `capture` | title, kind hint, Project IDs with the primary first, Linear human key, remote issue UUID, and URL; optional short note (`task`) | Create one `work_item`, its membership set, and Linear link in one SQLite transaction. |
| `revise_intent` | work ID, expected version, title, kind hint, reason, optional task and complete `contract` | Replace title and kind; replace the note when task is supplied, otherwise preserve it. When supplied, append the next retained contract version atomically. An omitted `contract` leaves contract content unchanged. |
| `issue_link_record` | work ID, Linear human key, remote issue UUID and URL | Record the Linear issue identity that the caller read from Linear on one work item. Concord makes no Linear call ([CD-0213](../decisions/CD-0213-linear-mcp-is-the-only-planning-authority.md)). |

The mutable intent block is closed: title, task, and kind hint. Identity, lifecycle,
memberships, relations, evidence, versions, authority, and historical locator cannot
appear in it. Independent review under CD-0230 catches work scope that conflicts
with governing law; the agent cannot silently shrink the accepted scope.

The optional `contract` is separate from the intent block. Its validation,
version-addressed provenance, retained evidence, and current-proof requirements
follow [workflow-engine contract §4.1](workflow-engine-contract.md#41-ordinary-contract-updates).
It changes no workflow step or operator approval boundary.

`capture` is one item only. Multiple discovered needs become separate explicit
calls so each receives independent identity, value, scope, and conflict handling.

### 2.2 `concord_work_transition`

**Use when:** an agent must change canonical work lifecycle or perform one action
currently admitted for the work item: the intake prelude before a type is
picked, then its plan frontier.

| Operation | Required domain input | Core effect |
|---|---|---|
| `lifecycle` | work ID, expected version, target `needed|in_progress|completed|cancelled|reopen`, reason; verification evidence for completion, optional evidence for cancellation | Validate PM4 transition and workflow obligations; write the current rows atomically, retaining supplied evidence. |
| `workflow_action` | work ID, expected version, stable action ID admitted for the work item (intake prelude before the type pick, then the plan frontier), required fields/evidence | Execute the workflow-defined domain action atomically or reject it; action ID is authoritative data, not a caller-invented command. |
| `remove` | operation ID, work ID, expected version, reason `shelved\|cancelled`, actor, complete handoff, and the caller's five confirmations that execution is relinquished, writes and effects are reconciled, dependencies are resolved and artifacts are verified; Linear destination when one applies | Remove the work item and its execution rows atomically and keep a durable removal receipt with the handoff ([CD-0142](../decisions/CD-0142-operator-directed-execution-removal.md)). |
| `project_handoff_record` | work ID, receiving Project, bounded job and next action; optional changes, verification, artifact references and blockers | Verify the named artifacts in the session's worktree, then record one handoff addressed to the receiving Project ([CD-0182 D5](../decisions/CD-0182-session-opener.md#d5-the-project-selected-session-carries-a-bounded-addressed-handoff)). |
| `project_handoff_consume` | work ID and handoff ID | Bind the recorded handoff to the receiving Project under the current contract; refuse a missing, wrong-target or stale handoff. |

Completed or cancelled work may be reopened to `needed` with a reason, subject
to the one-live-Linear-issue rule in CD-0146. Contract changes use
`concord_work_define.revise_intent`.

`workflow_action` does not decide workflow admission or gate vocabulary. It is a
stable indirection to an action already declared for the work item: an intake
prelude action before the type pick, then an action declared by the plan
frontier. The core—not tool prose—validates whether the action is currently offered
and which evidence it requires.

### 2.3 `concord_work_relate`

**Use when:** an agent must change which Projects one work item touches or resolve
one concurrent Domain overlap.

| Operation | Required domain input | Core effect |
|---|---|---|
| `set_memberships` | work ID, expected version, complete resulting Project membership set with optional singular primary | Validate at least one membership, uniqueness, Project identity, and primary cardinality; replace the set atomically and return bounded Product-scope impact. |
| `resolve_overlap` | both work IDs/versions, both workflow-contract versions, resolution kind `depends_on\|blocks`, and reason | Record how two concurrent work items relate and create the typed relation atomically. |

Membership is complete-set replacement because add/remove patches can transiently
violate at-least-one and primary-cardinality invariants or depend on call order.
The rule binds every writer of work membership, not only the agent surface. A
writer that writes one membership row per Project in separate mutations
charges one version per Project, where replacement charges one for the whole set. Such a writer places
its work items at versions no agent call can produce, so a test fixture reading
one exercises arithmetic the product never performs. Test fixtures write
`work.memberships_replaced` for that reason.

Relation operations remain singular because each edge has its own graph oracle and
version conflict. `depends_on` is a stored relation distinct from `blocks`, not
its inverse read. The inverse read of `blocks` is `blocked_by`. `resolve_overlap`
writes either kind with its work-version, contract-version and scope checks. The
store's `relation.added` event also accepts both kinds, `parent`, `implements`,
and `raised_from` as a provenance relation, under PM4's graph rules. No agent
tool or CLI command emits that event; the agent mutation tool exposes no
ordinary `link` operation. The workflow `link_successor` action writes
`forward_link`.

## 3. Batch boundary

V1 mutation tools accept one work item, and one lifecycle/workflow action,
removal, handoff or relation, per call.

The only collection-valued mutation is `set_memberships`, which supplies the
complete resulting membership set for **one** work item and commits as one invariant.
It is not a batch.

No v1 mutation accepts arrays of work IDs, heterogeneous operation lists, arbitrary
transactions, or "continue on error." This avoids false top-level success and keeps
expected versions, evidence, idempotency, and recovery attributable to
one domain intent. A future batch requires a named failing scenario and per-item
typed outcomes; reducing calls alone is insufficient.

## 4. Inline versus durable execution

- SQLite-only define, transition, and relation operations are short, single-domain
  transactions and complete inline or fail without an effect.
- External ops execute through their native tools. Concord's corresponding work
  transition completes only after native evidence is supplied; Concord never
  returns success merely because a provider call was launched.
The [agent result envelope](agent-result-envelope.md) owns the common result/error fields.

Routine mutation success includes changed references, new versions and next valid
intents under the agent result envelope, including its oversized-result transport.

## 5. Scenario mapping

| Tool | TS1 scenarios |
|---|---|
| `concord_work_define` | AJ3 capture |
| `concord_work_transition` | AJ4 start, complete, missing evidence, stale version; AJ8 budget refusal and native execution |
| `concord_work_relate` | AJ5 Domain-overlap resolution |

Native-run actions (`start_run`, `record_health`, `rollback_run`, `cleanup_run`)
belong only to the archived `workflow.ops_runbook` family (CD-0218 D1).
Admission refuses them, and no route records a new native-run report. Reports
recorded under CD-0039 stay readable (CD-0218 D4): each
`workflow.native_run_recorded` record carries the reporting client, subject,
evidence, and both times alongside the status. The adapter never derives
outcomes from provider output.

Every native-run record embeds the shared CD-0040 capture component and carries
its verification participation: reads return the record unverified, diverged,
or verified — never a bare status — and binding it as completion evidence
requires the attributed record verified first. The shared component retains
exact provenance, an examined universe whose completeness is earned (witness,
anchor, reconciled totals, zero unresolved omissions), and content-hashed
freshness/divergence policy references derived from the reviewed per-kind
register. Reporting and verifying authorities derive from the authenticated
trusted client.

AJ8 native execution/rollback/reclamation is deliberately not claimed as a Concord
mutation. Its Concord-visible intent/evidence/lifecycle uses define/transition;
the accepted native authority performs and proves the real operation.

## 6. Rejected shapes

- Generic `create_entity`, `update`, patch, field mask, JSON merge-patch, SQL, or
  arbitrary command dispatcher.
- Separate tools for start, pause, complete, cancel, reopen, link, unlink, approve,
  evidence, archive, or repair.
- Client-sequenced membership add/remove/promote calls.
- One mixed mutation batch or a global success boolean hiding per-item failure.
- A generic Concord cloud/database/GitHub/system executor.
- Pretending git+SQLite or Concord+provider effects share one transaction.
- Returning a bare asynchronous ID with no typed authority, step, or recovery path.
- Agent-exposed pruning, rebuild, destructive repair, or backfill without an
  accepted deterministic scenario and TS8/TS9 evidence.

## 7. Falsifiers and amendment rule

Reopen TS4 when:

- an accepted TS1 mutation scenario cannot be expressed without client-sequenced
  invariant maintenance;
- supported agents repeatedly confuse two mutation tools or operation variants;
- `revise_intent` full replacement causes demonstrated legitimate partial-edit
  failures that a stricter domain operation would solve;
- single-relation calls create measured call overhead without independent graph or
  version semantics;
- a recurring native operation lacks an authoritative tool and requires new Concord
  execution ownership; or
- a homogeneous batch is required by a named scenario and can preserve per-item
  authorization, version, idempotency, evidence, and result truth.

Any added mutation must name its domain invariant, authority/consequence boundary,
retry identity, successful state oracle, and recovery path. An existing CLI command
or storage method is not sufficient evidence.

## Acceptance criteria

- Given a valid capture with Project membership
  When `concord_work_define.capture` commits
  Then the work item and its complete membership set
  commit in one SQLite transaction.

- Given a transition carrying a stale expected version
  When any mutation tool dispatches it
  Then the core refuses before any effect and returns
  the current version.

- Given a completion without its required evidence
  When `concord_work_transition.lifecycle` attempts it
  Then the core blocks the terminal transition with a typed error and no
  mutation.

- Given two overlapping Product-changing items
  When `concord_work_relate.resolve_overlap` resolves one
  Then one typed relation of the resolved kind is created atomically with the
  resolution; a resolution that would close a cycle is refused. Both work
  versions, both workflow-contract versions, and scope checks remain required.
  The agent asks the operator in conversation only when a
  CD-0243 D2 approval class applies, subject to D3's Concord deletion exemption.

## Verification

- Criterion 1: scenario `AJ3-capture-work` observes the created work and
  membership and checks replay. `internal/agent.TestDispatchCaptureCreatesWorkAndMembershipsAtomically`
  checks the successful dispatch's joined work and membership rows and replay.
- Criterion 2: scenario `AJ4-stale-version` checks a stale lifecycle
  transition returns the current version and leaves the lifecycle, version and
  transition receipts unchanged.
- Criterion 3: scenario `AJ4-completion-missing-evidence` checks the typed
  refusal and unchanged current rows, receipts and effect sequence.
- Criterion 4: scenario `AJ5-resolve-domain-overlap` checks a directed
  `depends_on` resolution and its linked relation and endpoint versions.
  `internal/agent.TestResolveOverlapDependsOnRecordsDirectedSequencingWithoutConsent`
  also checks the directed `blocks` resolution.
  `internal/store.TestRelationKindsEnforceTheirOwnGraphRules` exercises ordinary
  `blocks` writes; `internal/store.TestQ8RelationNodes` exercises ordinary
  `depends_on` writes. `internal/agent.TestRegressionDefect5_CycleRefusalCarriesTypedViolations`
  checks cycle refusal without a partial resolution or endpoint version change.
  `internal/store.TestOverlapResolutionVersionConflictNamesTheStaleEndpoint`
  checks stale work-version refusal for each endpoint at the store seam.
