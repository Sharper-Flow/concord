---
{
  "id": "CD-0203",
  "title": "The admission model derives every condition and research cannot skip its contract",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "workflow-engine",
  "applies_to_domain_ids": [],
  "law_relations": [
    {
      "kind": "refines",
      "target_id": "CD-0201"
    }
  ]
}
---
# CD-0203: The admission model derives every condition and research cannot skip its contract

- **Status:** Accepted
- **Date:** 2026-10-04
- **Scope:** The workflow liveness, well-formed-exit, and conformance checks;
  the contract-step admission those checks proved stranded
- **Preserves:** CD-0201 D2, the liveness law; every route refusal keeps its scope
- **Related:** CD-0016, CD-0173
- **Approval:** The operator directed in session chat on 2026-10-02 that the
  checks stay strict, with no named exception, and that the engine routes
  change until the law holds.

## Context

CD-0201 D2 states the liveness law. Each well-formed nonterminal admission
state admits an exit, and each reachable nonterminal state reaches a terminal
step. The first checks covered only a subset of the admission conditions. An
exit that the subset could not prove was not counted, and a state that the
subset could not reach was not checked.

The checks must derive every condition that action admission reads, over the
workflow types
([CD-0242 D14](CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d14-generated-contracts-derive-from-one-source)).
Research declares `frame_research` in advance mode beside `approve_contract`
on its frame step. A contractless advance can move the work past the only
step that binds a contract, and completion refuses without one.

## Decision

The same derived admission state owns premise confirmation and ordinary action
writes and preserves evidence and non-hold exits. CD-0013 D11
requires the authenticated coordinator for premise confirmation; operator
decisions follow CD-0243 in conversation.

### D1. The contract step requires contract recording

An advancing action with no active contract refuses at the contract step,
except `approve_contract`. The refusal kind is an illegal lifecycle
transition. Approval records the contract without advancing the step; an
admitted step-completion action advances it.

### D2. Premise confirmation uses the authenticated coordinator

The active contract's coordinator confirmation records directly. Ordinary record replacements follow
[workflow-engine contract §4.2](../specs/workflow-engine-contract.md#42-ordinary-retry-and-record-correction).
They supply no independent Review by themselves. Work-pin and action admission
use the same folded prerequisites.

### D3. The checks derive every admission condition

The liveness and well-formed-exit checks enumerate the abstract states over
every condition that action admission reads. The conformance replay compares the
loaded state with the abstract successor on the fields that admission
reads. The step-kind checks cover every workflow type and the
confirmation action uses the same folded prerequisites as the engine.

**Nothing enforces this clause now.** No code runs these checks. The duty stands,
as [CD-0201 D2](CD-0201-workflow-action-admission-is-derived-once-and-every-reachable-state-stays-live.md#d2-the-liveness-law)
states.

Admission code and definition content have separate owners.

## Alternatives considered

- Name the strands as exceptions in the checks. Rejected: the
  operator directed that the law holds without exceptions, and an excepted
  strand still strands real work.
- Repair admission by changing definition content. Rejected: the strand is in
  admission code, so changing definition content leaves the refusal in place.
- Rewrite a step's kind at read time.
  Rejected: a read-time rewrite would make runtime behavior diverge from the
  generated source (CD-0242 D14).

## Consequences

Research cannot skip its contract. Once D3's checks exist, a change that
strands any workflow type fails them with a witness.

## Verification

`internal/agent.TestResearchFramingRequiresContractApprovalBeforeInvestigate`
checks that framing holds the research step, investigation refuses before
approval, approval leaves the step at frame, and `complete_step` reaches
investigation. `internal/store.TestContractStepRefusesWithoutApproval`
checks contractless step-completion refusal across change, removal and research
(D1). D3 has no check; review carries it.
