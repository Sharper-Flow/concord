---
{
  "id": "CD-0129",
  "title": "Premise confirmation and architecture at contract approval",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "workflow-engine",
  "applies_to_domain_ids": [],
  "law_relations": [
    {
      "kind": "refines",
      "target_id": "CD-0113"
    }
  ]
}
---
# CD-0129: Premise confirmation and architecture at contract approval

- **Status:** Accepted
- **Date:** 2026-09-09
- **Scope:** Coordinator premise confirmation and architecture at contract approval
- **Related:** CD-0113, and issues #903, #1010
- **Preserves:** Contract authority, architecture binding at approval,
  evidence provenance, and the recorded facts the store keeps
  ([CD-0242](CD-0242-knowledge-first-workflows-keep-current-state-not-history.md) D2)

## Context

A coordinator can spend an operator decision on a question its own
investigation should settle. An operator question must not spend a decision
on an investigation the agent can settle.

## Decision

### D1. Premise confirmation records the active contract

`confirm_premise` requires an active contract and an authenticated agent-class
coordinator. An optional contract version must match the active version.
Confirmation records that version and coordinator. It checks no acceptance
deliverables or final-predicate evidence and records no semantic choice or
human decision-context digest. Operator decisions follow CD-0243 in conversation;
the step machine projects no operator question or withholding.

### D4. Architecture stays where it already was

The architecture obligation stays at approval for Product-changing work,
where the complete architecture binding is already refused when absent.
This record adds no approval gate for architecture.

## Verification

- `internal/store.TestEngineeringConfirmation` checks the recorded coordinator
  and rejects an operator-class invoker (D1).
- `internal/store.TestConfirmPremiseRecordsActiveContractWithoutEvidenceGate`
  checks that confirmation records the active contract without an evidence gate (D1).
- `internal/agent.TestConfirmPremiseEnvelopeKeepsThePublishedWireFormat`
  checks that confirmation has no choice or decision-context digest input (D1).
- `internal/store.TestWorkPinEngineeringConfirmPremiseOmitsDigest` checks
  that the advertised confirmation intent requires no fields, and
  `internal/store.TestConfirmPremisePayloadValidation` checks that the
  action payload refuses choice and digest fields (D1).
- `internal/store.TestWorkflowContractProductGuardRequiresBinding` checks that
  a Product-changing approval or successor contract without an architecture
  binding refuses (D4). `internal/store.TestWorkflowArchitectureBindingStrictShape`
  checks that a binding missing or nulling any field refuses (D4).
- Operator decisions in conversation are checked by conduct review (D1).
