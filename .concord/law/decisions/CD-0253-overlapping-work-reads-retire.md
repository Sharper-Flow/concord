---
{
  "id": "CD-0253",
  "title": "Overlapping work reads retire",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "agent-contract",
  "applies_to_domain_ids": [],
  "law_relations": [
    {"kind": "refines", "target_id": "TS3"},
    {"kind": "refines", "target_id": "product-memory-query"},
    {"kind": "refines", "target_id": "CD-0005"},
    {"kind": "refines", "target_id": "CD-0113"},
    {"kind": "refines", "target_id": "CD-0224"}
  ]
}
---
# CD-0253: Overlapping work reads retire

- **Status:** Accepted
- **Date:** 2026-11-04
- **Scope:** Overlapping work reads and their projections
- **Related:** CD-0005, CD-0113, CD-0224, CD-0243

## Context

Several reads overlap with the work resume, list, and relation views. Their
separate projections make a caller choose between ways to inspect the same work.

## Decision

The agent surface retires `concord_work_browse.ready`, `blocked`, and `scope`.
No operation replaces them and no compatibility path remains. The list read
retains `lifecycle` and the per-item `ready` value. A needed item is ready
exactly when no live blocker holds it. A needed item with `ready` absent or
false is blocked; the relations read returns the bounded blocker graph.
Item-scoped list with full detail supplies the work facts needed by version
and membership refresh intents. It reports a work item's Project IDs, primary
first, but not each membership's role or the work narrative; no read replaces
the role list or the narrative `scope` returned.

List full detail no longer embeds a WorkPin. Mutation results retain their pins
and derived intents under CD-0113 D1–D3.
History no longer carries the `workflow` sub-projection. Agent reads retire for the `record_delivery` assertion and parked-delivery state, `record_diagnosis` backlog-alignment search, and intake answers. Linear owns planning, so Concord serves no planning projection of these records: workflow gates retain their internal facts, mutation results provide `next_valid_intents`, and resume provides step state. The explicit documents view of `concord_work_trace.resume` serves agent reads of the `record_removal_scope` document and returns the retained plan, Clarify, diagnosis and removal-scope documents as stored, for execution and review ([CD-0016](CD-0016-context-continuity.md)).
The history read's `contract_version` selector retires with that sub-projection.

The Product snapshot and work list retain their derived readiness behavior. The
relation vocabulary and the effect of `blocks` on readiness remain unchanged;
the list exposes that readiness.

## Verification

`internal/store.TestOverlapBlocksRemovesWorkFromReady` checks that a live
`blocks` relation makes the needed item unready, that the relation read
returns its blocker, and that a terminal blocker releases readiness.
Review checks retirement of the overlapping reads and projections.
