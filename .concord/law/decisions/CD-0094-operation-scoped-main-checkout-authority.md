---
{
  "id": "CD-0094",
  "title": "Operation-scoped main-checkout authority",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "agent-call-boundary",
  "applies_to_domain_ids": []
}
---
# CD-0094: Allow operation-scoped main-checkout lifecycle authority

- **Status:** Accepted
- **Date:** 2026-09-01
- **Scope:** Operation-level authority from a registered Project's default checkout for `concord_work_transition.lifecycle` and D5's conditional `concord_work_transition.remove` allowance; the authority boundary in `internal/agent/authority.go`.
- **Related:** CD-0008, CD-0072, CD-0089, CD-0092, issue #660

**Approval amendment:** [CD-0243 D7](CD-0243-four-roles-and-six-operator-approval-classes.md#d7-the-remaining-owners-use-the-same-approval-boundary)
qualifies every operator-consent clause in this record, including tables and
acceptance criteria. Other admission, safety, evidence, and historical-pin
requirements remain unchanged.

## Context

CD-0092 scopes the main-checkout refusal by capability. It refuses the entire
`work_transition` capability because that capability includes operations that
can perform implementation-bearing workflow actions.

`concord_work_transition.lifecycle` has a different write surface. Its plan
writes exactly one `work.transitioned` event in the store. It does not write a
repository checkout path and it does not claim a worktree. Terminal targets
require verification evidence for completion; cancellation requires a reason.

After a merged change, a host-captured work item can need a lifecycle
transition from `needed` to `completed`. The merged pull request is completion
authority, but CD-0092 prevents the state event from the default checkout. The
capability-level refusal therefore blocks post-merge reconciliation even though
this operation writes Product state only.

## Decision

The operation-scoped checkout authorization preserves completion evidence,
live-workflow completion refusal, and historical-pin requirements. Operator
decisions follow CD-0243 D2 in conversation. A main checkout acquires no
implementation authority.


### D1. Main-checkout authority is operation-scoped

The main checkout allows a capability when the capability is in the closed
capability allowlist, or when the pair of capability and operation is in the
closed operation allowlist. The declaration remains in one authority module.

`work_transition.lifecycle` is the first operation-scoped allowance. The
allowance does not apply to other operations under `work_transition`.

### D2. Lifecycle is Product-state-only

`concord_work_transition.lifecycle` writes one `work.transitioned` event in the
store. It writes no checkout path and claims no implementation worktree.

Completion without verification evidence returns `missing_evidence`.
Cancellation requires a reason but not evidence; supplied evidence is retained.
Other lifecycle and workflow gates remain in force. The conversational operator
ask follows CD-0243's classes.

`workflow_action` remains refused from the main checkout with the typed CD-0092 refusal. Removal receives only D5's conditional allowance.

### D3. The boundary is declared once and tested on both sides

`internal/agent/authority.go` declares the capability allowlist and the
operation-scoped extension. The authority-boundary tests prove that lifecycle
authority grants from a registered Project's default checkout and that the
implementation-bearing operations keep their typed refusal.

The same tests prove that completion evidence remains required. They also prove
that a completion refusal without evidence is
`missing_evidence`, not `unauthorized`.

### D4. CD-0092 is amended at this boundary

Main-checkout authorization follows the closed capability allowlist and the
closed operation allowlist declared in `internal/agent/authority.go`.

### D5. Default-checkout shelving after cancellation

From a registered Project's default checkout, `concord_work_transition.remove` may remove one item with reason `shelved` only when all of the following hold:

1. Its sole Project is the caller's resolved Project, its sole Product is the selected Product, and existing caller authority covers both.
2. Its lifecycle and any workflow instance are `cancelled`, subject to historical-pin requirements.
3. Every existing non-ownership removal safety, version, handoff and authority requirement passes.

Authorization admits only this operation pair, not general `work_transition` authority. The removal planner and core check fresh eligibility before any effect and revalidate state, scope and work version in the removal transaction. Incomplete proof, observed change or uncertainty refuses removal without force or recovery bypass. Worktree ownership and native retirement proof do not gate this store-only removal (CD-0088 D2).

The allowance performs only the existing removal's store effects and receipt; it grants no checkout or provider execution authority. Other operations and removal routes keep their admission.

An identical committed removal replays through its retained authorized scope before live-item eligibility is evaluated. Replay checks current caller authority and the original request binding; it neither recreates the identity nor issues new removal authority.

## Consequences

- A registered Project can reconcile a merged work item from its default
  checkout by recording a lifecycle transition with merge evidence.
- Completion requires verification evidence; cancellation requires a reason.
  Operator approval follows CD-0243's classes.
- Removal receives only D5's allowance; other implementation-bearing operations remain refused.
- A future main-checkout exception requires an operation-level decision that
  names its write surface and adds tests for both the grant and refusal sides.

## Verification

- `internal/agent.TestLifecycleTransitionAllowsMainCheckout` checks a non-terminal
  transition. `internal/agent.TestMainCheckoutLifecyclePreservesTerminalGates`
  checks missing-evidence refusal and evidenced completion.
  `internal/agent.TestCancellationWithoutEvidenceAllowsFreshCapture` checks
  missing-reason refusal and cancellation without evidence in both checkout contexts.
- `internal/agent.TestMainCheckoutRefusesImplementationOperations` checks the
  typed `workflow_action` refusal. `internal/agent.TestMainCheckoutAllowlistDeclaresBothSides`
  checks the closed capability and operation entries.
- D5: `internal/agent.TestDefaultCheckoutShelvingRemoval` checks removal and
  replay. `internal/agent.TestDefaultCheckoutShelvingRefusals` checks lifecycle,
  reason, safety, version and Linear identity refusals without removal effects.
  `internal/agent.TestDefaultCheckoutShelvingScopeAndWorkflow` checks scope and
  uncancelled-workflow refusals; `internal/agent.TestDefaultCheckoutShelvingTransactionRaces`
  checks version and lifecycle changes between planning and execution.
  `internal/agent.TestDefaultCheckoutShelvingRollbackAndReplay` checks rollback
  and changed-authority, digest, key and scope replay refusals.
