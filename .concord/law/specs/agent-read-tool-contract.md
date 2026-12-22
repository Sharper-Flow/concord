---
{
  "id": "TS3",
  "title": "Agent read tool contract",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "agent-contract",
  "applies_to_domain_ids": [],
  "criterion_bindings": [
    {
      "criterion": 1,
      "exemption": "Unknown-operation refusal is a dispatch property below scenario grain; see Verification for the tested cases."
    },
    {
      "criterion": 2,
      "exemption": "Cursor binding is below scenario grain; see Verification for decoder evidence."
    },
    {
      "criterion": 3,
      "exemption": "Independent review carries read-only behavior because no check covers every read operation; see Verification for the probe guard."
    }
  ]
}
---
# Concord Agent Read-Tool Contract (TS3)

> **Status:** **Accepted — binding until superseded.**
> **Accepted by operator:** 2026-08-06.
> **Decision:** TS3; binding input to CD-0005 §3, TS5–TS6, agent-result-envelope, and TS8–TS9.
> **Binding inputs:** [Product-memory queries](product-memory-query-contract.md) and query corpus, TS1 jobs/scenarios,
> and TS2 budget/granularity rules.
> **Does not decide:** mutation tools (TS4), ambient context or authorization
> envelope (TS5), transport (TS6), [shared success/error envelope](agent-result-envelope.md), schema
> evolution (TS8).
> **Amended direction:** CD-0222 makes Domain the canonical architectural identity
> and retires component as an authority identity. Under CD-0042, the pre-go-live
> primary path uses Domain rather than component inputs; component inputs are
> not a compatibility contract.
> **Amended by [CD-0242](../decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md) D2:** the `history` read
> serves recorded mutations within the store's finite retained categories; no
> event history or replay exists.

## Context

TS1's jobs need a bounded read surface. The binding inputs are the accepted
product-memory-query queries and query corpus, TS1 jobs and scenarios, and TS2 budget
and granularity rules. This record fixes the always-visible read tools
and their closed discriminated operation unions. CD-0222 retires component
identity and CD-0042 replaces component filters with Domain on the
pre-go-live primary path.
## Contract

The binding contract is sections 1 through 3: the read-tool decision, each
tool's operation table with typed payloads, and the shared read-input
constraints including bounds, cursors, degraded enumeration opt-in, and the
read-only guarantee. Section 4 records why the read tools are separate; sections 5 through 7
record scenario mapping, rejected additions, and falsifiers, and carry no
obligation.
## 1. Decision

Concord exposes these always-visible read tools. The
[generated manifest](../../../contracts/agent-tool-surface.v1.json) owns the tool count
and the operation set; a difference from this record is a fault in this record.

1. `concord_product_view` — resolve Product context or obtain its bounded work
   snapshot;
2. `concord_work_browse` — inspect current/actionable work sets, readiness,
   blockage, and cross-Project scope;
3. `concord_work_trace` — explain one work item's recorded changes and relation
   graph, resume its workflow, read back a retained mutation result, or check
   whether a session may retire from it;
4. `concord_domain` — list a Product's Domains or read one Domain's current law
   and relations.

Each tool accepts a **closed discriminated operation union**. Operations cannot be
invented by string, forwarded to a CLI command, expressed as SQL/JSONPath, or
expanded through arbitrary filter maps. The [agent result envelope](agent-result-envelope.md)
wraps each operation-specific payload in the shared result/error envelope.

This maps product-memory-query's Product orientation, actionable-work, and provenance queries
into caller-recognizable domains. The callable query IDs remain
contract identifiers and test cases, not tool identities.

## 2. Tool contracts

### 2.1 `concord_product_view`

**Use when:** an agent must establish where it is, which Product/Projects are in
scope, or what is happening across that Product now.

| Operation | product-memory-query | Required/optional inputs | Typed payload |
|---|---|---|---|
| `resolve` | Q1 | optional `product_id` or `project_id`; optional cursor/limit when listing Products | `product_context`: Product identity/stage, ordered Project summaries, resolved scope or ambiguity candidates |
| `snapshot` | Q2 | resolved/ambient Product; optional `project_ids`; optional `preview_limit` | `product_snapshot`: lifecycle counts, derived counts, unique bounded preview items |

`resolve` may use ambient context under TS5, but never guesses when a Project maps
to multiple Products. `snapshot` is an aggregate orientation view—not an unbounded
work listing.

### 2.2 `concord_work_browse`

**Use when:** an agent needs current work, ready work, blockers, or membership/scope
rather than historical explanation.

| Operation | product-memory-query | Required/optional inputs | Typed payload |
|---|---|---|---|
| `list` | Q3 | Product scope; closed lifecycle/Project/kind/terminal-window/Linear-issue-key filters; optional stable work IDs; `detail`; cursor/limit | `work_page`: ordered unique summaries or bounded full records; each linked item's summary carries its recorded Linear issue key |

`list` with one stable work ID and `detail=full` replaces a separate `show` tool.
Item-scoped `list` with `detail=full` supplies current law context, pending
handoff, native runs and retained decision records. Broad full reads and summary
reads do not load decision records; an item with none omits `decision_records`.
List readiness is derived from lifecycle and live canonical blockers, not a
caller-authored filter. A needed item whose `ready` is absent or false is
blocked. The `relations` read supplies the bounded blocker graph.
A `linear_issue_key` filter matches every item whose recorded
`linear_issue_links` row holds exactly that key, terminal items included. At
most one match is live, so a session resuming a Linear ticket finds its work
item without title matching. An item with no recorded link omits the key and
never matches the filter.

### 2.3 `concord_work_trace`

**Use when:** an agent asks why one work item is in its current state or how it is
related to other work—not when it wants a current work list.

| Operation | product-memory-query | Required/optional inputs | Typed payload |
|---|---|---|---|
| `history` | Q7 | `work_id`; direction; optional record kinds; cursor/limit | `work_event_page`: recorded mutations within the store's finite retained categories, with versions, actor, reason, and evidence references ([CD-0242 D2](../decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d2-the-store-keeps-current-state-and-finite-snapshots-not-history)) |
| `relations` | Q8 | `work_id`; closed relation kinds; direction; depth 1–3; cursor/limit | `work_relation_graph`: bounded canonical nodes/edges and inverses |
| `resume` | — | `work_id`; optional `view`; cursor/limit | the step summary by default, the stored step plan with attempts (`view=attempts`), or the retained plan, Clarify, diagnosis and removal-scope documents (`view=documents`), with resume fragments ([CD-0016](../decisions/CD-0016-context-continuity.md)) |
| `mutation_result` | — | source tool and operation, idempotency key and result digest; cursor/limit | `json_fragment_page`: fragments of the original result retained under this caller's idempotency identity. A fragment grants no pin or intent authority until the caller rebuilds the whole document and verifies its length and digest ([agent result envelope](agent-result-envelope.md)) |
| `project_retirement` | — | `work_id`; the Project, session and worktree come from the authenticated call context | `project_retirement_result`: ready or pending, with its blockers. The read derives the answer and writes nothing ([CD-0182 D5](../decisions/CD-0182-session-opener.md#d5-the-project-selected-session-carries-a-bounded-addressed-handoff)) |

History and relation traversal share singular work scope, explanatory intent,
bounded graph/sequence behavior, and provenance-oriented recovery. They remain
discriminated payloads; callers never infer a recorded mutation from an edge or vice versa.

### 2.4 `concord_domain`

**Use when:** an agent needs a Product's architecture and the law each Domain owns,
not its current work.

| Operation | product-memory-query | Required/optional inputs | Typed payload |
|---|---|---|---|
| `list` | — | `product_id`; cursor/limit | `domain_list_result`: the registry identity and its current Domains |
| `detail` | — | `product_id`; `domain_id` | `domain_detail_result`: one Domain with its current law, architecture relations and retained observations |

Both operations read the Domain registry committed at the Product's knowledge home
([CD-0222 D2](../decisions/CD-0222-architecture-bound-product-law-with-package-boundary-code-ownership.md#d2-domain-is-the-canonical-product-internal-architectural-identity)).

## 3. Shared read-input constraints

- Stable Concord IDs are authoritative references. Paths, repository names, and
  display names may assist resolution but never silently become identity.
- Product scope is ambient after successful resolution; explicit override is for
  ambiguity or intentional cross-Product reads under TS5.
- `detail` is a closed `summary | full` enum. `full` means the complete bounded
  domain record—not raw process exhaust, screenshot bytes, or whole git documents.
- List defaults/caps follow product-memory-query: default 20, maximum 100, opaque cursor,
  stable ID as final ordering tie-breaker.
- Every paginated read accepts one pagination input rule. `page` is optional, and
  a first call may omit it. `page.cursor` is optional, and absent and `null` both
  mean first page. `limit` is accepted at the top level of every input that
  declares `page`. When `limit` and `page.limit` are both nonzero, the top-level
  `limit` wins. Both forms feed the same defaults and caps that the bullets above
  record.
- Snapshot preview defaults to 5 and caps at 20 items per bucket.
- Relation depth defaults to 1 and caps at 3; one result caps at 100 nodes and 200
  edges, returning a typed bounded/continuation outcome rather than truncating.
- Cursors bind to operation, resolved scope, filters, ordering, and source version;
  another operation cannot consume them.
- Empty results, named omissions, and typed unknown, ambiguous, stale, unreachable,
  and invariant-violation refusals remain distinct in the agent result envelope.
- Degraded enumeration is opted in, never assumed (CD-0008 D3).
- Ordinary reads never mutate, repair, reconcile, or trigger background work.

## 4. Why separate read tools

| Candidate | Result |
|---|---|
| **Ten Q-tools** | Rejected: mechanically turns product-memory-query contract cases into tools and recreates list/show/search selection overlap. |
| **One `concord_query` tool** | Rejected: Product orientation, actionable work, and provenance graphs have materially different intent/result/authority shapes. |
| **Three tools with all work reads together** | Rejected: current-set browsing and singular-work provenance have different success oracles, payloads, and likely caller language; one six-operation work dispatcher crosses TS2's split rule. |
| **Separate tools selected above** | Passes product-memory-query/TS1 while preserving clear descriptions and leaving room under TS2's cap for TS4 mutation/operation boundaries. |

The remaining budget under [TS2 §1](agent-tool-surface-budget.md#1-decision) is a consequence, not a quota: TS4 may use fewer
tools, but cannot collapse required mutation boundaries merely to fit.

## 5. Scenario mapping

| Tool | product-memory-query scenarios | TS1 scenarios |
|---|---|---|
| `concord_product_view` | Q1–Q2 | AJ1 ambient/ambiguous orientation |
| `concord_work_browse` | Q3 | AJ1 cross-Project/ready |
| `concord_work_trace` | Q7–Q8 | AJ2 blocker explanation; AJ4 evidence/history; AJ5 relation outcomes |
| `concord_domain` | — | none; no TS1 scenario names it |

TS3 passes only if one strict schema per tool expresses every operation above,
every mapped product-memory-query/TS1 scenario reaches the correct payload without arbitrary
dispatch, and adversarial prompts reliably distinguish neighboring tools. Concrete
selection-rate comparison follows TS2's declared evaluation method.

## 6. Rejected additions

- Separate list, show, search, status, ready, blocked, history, relation, or resolve
  tools.
- Generic `get_entity`, SQL, JSONPath, GraphQL, repository-path, or CLI passthrough.
- A repair flag on a read.
- Unbounded `include_all`, artifact-body, or recursive graph options.
- Tool-local completeness or refusal conventions that diverge from the agent result envelope.
- A separate discovery/catalog/status tool in v1.

## 7. Falsifiers and amendment rule

Reopen TS3 when:

- accepted product-memory-query or TS1 scenarios cannot be expressed by the closed operations;
- supported agents repeatedly confuse two read tools despite improved descriptions;
- one tool's operation union requires mostly irrelevant fields or prose-only
  conditional validation;
- two tools are always chained and a merged candidate improves outcomes without
  violating TS2's authority/result/recovery split rules;
- one tool repeatedly returns payloads too large to remain bounded under product-memory-query; or
- a new accepted Product-memory job has a distinct read authority or success oracle.

Any new read operation requires a named accepted scenario and strict schema variant.
An existing table, CLI command, or API endpoint is not sufficient evidence.

## Acceptance criteria

- Given any read dispatch
  When the operation is unknown to the generated manifest
  Then the core refuses it before any domain effect, proving the closed
  operation union.

- Given a read that returns a cursor
  When another operation attempts to consume that cursor
  Then the core rejects the tampered or cross-operation cursor.

- Given any read scenario
  When the runner probes prohibited effects
  Then reads have mutated nothing, with the probe recorded.

## Verification

- `internal/agent.TestRetiredPlanningOperationsRefuseBeforeEffects` checks
  refusal and unchanged selected store state for named retired operations,
  including read operations (criterion 1).
- `internal/agent.TestAuthenticatedCursorBindsOperationAndRejectsTampering`
  checks store cursor decoding rejects a different tool and operation and a
  tampered token (criterion 2).
- Independent review checks that read operations write nothing, because no
  check covers every read operation. `internal/agent.TestEvaluateAbsentRequiresProbe`
  checks that the corpus runner rejects an absent-effect assertion without a
  recorded probe (criterion 3).
