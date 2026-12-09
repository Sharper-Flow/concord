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

### D1. Premise confirmation requires acceptance deliverables

`confirm_premise` requires the acceptance
deliverables. It records the authenticated coordinator, with no semantic choice
or human decision-context digest. Operator decisions follow CD-0243 in
conversation; the step machine projects no operator question or withholding.

### D4. Architecture stays where it already was

The architecture obligation stays at approval for Product-changing work,
where the complete architecture binding is already refused when absent.
This record adds no approval gate for architecture.

## Verification

- `internal/store.TestEngineeringConfirmation` checks the recorded coordinator
  and rejects an operator-class invoker (D1).
- `internal/agent.TestConfirmPremiseEnvelopeKeepsThePublishedWireFormat`
  checks that confirmation has no choice or decision-context digest input (D1).
- `internal/store.TestWorkPinEngineeringConfirmPremiseOmitsDigest` checks
  that the advertised confirmation intent requires no fields, and
  `internal/store.TestConfirmPremisePayloadValidation` checks that the
  action payload refuses choice and digest fields (D1).
- `adapter/opencode/concord.test.ts#confirm_premise refusals come from the core, not the adapter`
  checks that the adapter passes through a simulated core refusal (D1); it
  does not establish that the core enforces an acceptance-deliverable gate.
- `internal/store.TestWorkflowArchitectureBindingStrictShape` checks the
  binding shape, including missing and null fields (D4); it does not establish
  approval refusal when the complete binding is absent.
- Operator decisions in conversation are checked by conduct review (D1).
