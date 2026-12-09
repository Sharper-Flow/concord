---
{
  "id": "CD-0198",
  "title": "Small items batch, merge, and derive routine workflow actions",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "workflow-engine",
  "applies_to_domain_ids": [],
  "law_relations": [
    {
      "kind": "refines",
      "target_id": "CD-0183"
    }
  ]
}
---
# CD-0198: Small items batch, merge, and derive routine workflow actions

- **Status:** Accepted
- **Date:** 2026-09-30
- **Scope:** Typed diagnosis and derived producing-step starts
- **Related:** CD-0012, CD-0173, CD-0183, CD-0242, CD-0243

## Context

Separate calls for each diagnosis section and step start add
coordination cost without adding an independent judgment.

## Decision

Contract authority, evidence and independent Review remain mandatory. Consent
follows CD-0243's six classes in conversation. Premise confirmation uses
authenticated coordinator identity. Concord attests no subagent identity.

### D2. The fix type records one typed diagnosis

`record_diagnosis` records the reproduction, root cause and a required note
atomically, each with its guards. While the diagnose step is on the plan
frontier, unreviewed and unattempted, the record also closes that step in the
same transaction, with the note as its attempt note. Otherwise the record
corrects the document under
[workflow-engine contract §4.2](../specs/workflow-engine-contract.md#42-ordinary-retry-and-record-correction)
and appends no attempt.

### D3. The fenced implement start derives the step-start fact

The fenced `start_execution` at the item's implement step derives the
step-start fact in its own transaction. The first start wins, opens the
epoch and binds the fence from its actor. No separate step start, lease
acquisition, live Git freshness or exact tooling argv comparison is required. Current rows own these facts;
per-item plans copy one canonical template contract.

Whole-work delivery uses `record_delivery` and its complete admission. A Review
outcome is recorded separately through `record_review`; it does not combine
subagent acceptance, delivery or retry dispatch.

## Alternatives considered

- Replace typed actions with a progress paragraph. Rejected: prose cannot
  preserve per-action validation.

## Consequences

Batching changes transport and derivation, not evidence or approval owners.
No worker-failure record, combined worker acceptance or retry launcher exists.

## Verification

- `internal/store.TestDiagnosisDocumentReadThrough` checks the retained
  reproduction, root cause and note; `internal/store.TestRecordDiagnosisRecordsAllSectionsAtomically`
  checks that a diagnosis advances the frontier; and
  `internal/store.TestRecordDiagnosisRefusalsLeaveZeroWrites` checks malformed
  sections refuse without advancing or changing the work version (D2).
- `internal/store.TestOrdinaryDiagnosisReplacementRollback` checks diagnosis
  correction, rollback after a failed replacement, and the retained attempt
  note without an additional attempt (D2).
- `internal/store.TestNativeExecutionStartFenceAndAtomicRefusals` checks the
  implement start's epoch and actor fence and that refused starts leave them
  unchanged (D3).
