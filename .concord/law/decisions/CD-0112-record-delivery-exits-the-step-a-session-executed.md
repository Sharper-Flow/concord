---
{
  "id": "CD-0112",
  "title": "record_delivery records delivery at its declared step",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "workflow-engine",
  "applies_to_domain_ids": []
}
---
# CD-0112: record_delivery records delivery at its declared step

- **Status:** Accepted
- **Date:** 2026-09-05
- **Scope:** Producing-step delivery
- **Related:** CD-0013, CD-0016, CD-0242

## Context

A context handoff must preserve findings without claiming that production
finished. Delivery needs its own explicit result.

## Decision

### D2. record_delivery records at its declared step without moving it

A plan step that declares `record_delivery` carries it with an internal
SQLite consequence and no independent approval. Applicable approvals remain
required. Native
Task execution neither supplies delivery nor prevents this route. Delivery does
not move the step and requires no step start; the actions that write step
attempts are listed in
[workflow-engine contract §12.1](../specs/workflow-engine-contract.md#121-action-to-event-mapping).

Replacing an existing delivery record follows
[workflow-engine contract §4.2](../specs/workflow-engine-contract.md#42-ordinary-retry-and-record-correction).
The replacement holds the current step and lifecycle, including completed work;
it reruns no completion and asserts no new execution.

### D3. Retained decision records stay readable

`workflow_decision_records` rows written before the step-plan cutover remain
readable as recorded decisions. No current action writes new rows: in-flight
decisions travel in the six-part plan record.

## Alternatives considered

- Advance on a handoff summary. Rejected: continuity does not establish delivery.
- Infer delivery from a subagent result. Rejected: the coordinator owns the
  explicit subject-bound delivery claim.

## Consequences

The workflow has one producing-step delivery route and no lane-result exit or
worker-failure recording lifecycle. Required proof remains independent of the
host's subagent execution.

## Verification

- `internal/agent.TestRecordDeliveryExitsTheStepTheSessionExecuted` proves
  delivery at review does not move the step (D2).
- `internal/agent.TestRecordDeliveryOnInsertedFrontier` proves delivery records
  the artifact without a start or a plan change (D2).
- `internal/agent.TestMigratedTerminalDeliveryReplacementReplay` proves a
  completed item's delivery replacement holds lifecycle and replays without
  another effect (D2).
- `internal/store.TestWorkflowRetainedDecisionRecordRead` checks that retained
  decision records remain readable on the item-scoped full read (D3).
