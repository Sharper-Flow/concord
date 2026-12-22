---
{
  "id": "CD-0092",
  "title": "Main-checkout capability scope",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "agent-call-boundary",
  "applies_to_domain_ids": []
}
---
# CD-0092: Scope the main-checkout refusal by capability class

- **Status:** Accepted
- **Date:** 2026-09-01
- **Scope:** Which capabilities the main checkout refuses; the authority
  boundary in `internal/agent/authority.go`; issue #627
- **Approval:** The operator approved the decision contract in issue #627 and
  directed its completion on 2026-09-01.
- **Related:** CD-0008, CD-0072, issue #611

## Context

`internal/agent/authority.go` refuses every capability except `product_read`
when the resolved scope is the main checkout. The rule uses a code-isolation
guard to gate Product-state writes.

CD-0008 D1 draws the opposite line for state: Product and workflow state never
branches with Git code, and worktree possession grants no Product authority.
Capturing a work item writes no file in any checkout; it writes the store
outside all repositories.

The fusion produced the bootstrap loop issue #611 describes: capture needs a
linked worktree because every mutation is refused from the main checkout, and
the atomic worktree bootstrap needs a captured work item to claim a worktree
for. Issue #627 recorded the required outcome and acceptance criteria; this
decision accepts them.

## Decision

### D1. The refusal follows the capability's write surface

A capability is refused on the main checkout when its operations can write into
the repository checkout. A capability whose
operations write only Product state — the store outside all repositories — is
allowed from a registered Project's default checkout.

### D2. `work_define` is Product-state-only

`concord_work_define` operations (`capture`, `revise_intent` and
`issue_link_record`) write work items, memberships and Linear issue links in the
store. None writes a checkout path. The capability is therefore allowed from
the default checkout.

The other mutating capabilities, `work_transition` and `work_relate`, remain
refused there with the existing typed refusal. Two `work_transition` operations
are exceptions: `lifecycle` and, for one conditional case, `remove`
([CD-0094 D1 and D5](CD-0094-operation-scoped-main-checkout-authority.md#d1-main-checkout-authority-is-operation-scoped)).

### D3. The boundary is declared once

A single declaration in `internal/agent` names the main-checkout capability
allowlist. A test proves each side: `work_define` grants from the main
checkout, and each refused capability keeps its typed refusal outside CD-0094's
operation exceptions.

### D4. CD-0072 D2 and CD-0008 D1 are amended at this boundary

Main-checkout access grants no implementation authority. Product-state
capture is distinct from implementation-bearing mutations; the closed
capability and operation declarations govern authorization.

## Consequences

- The operator and agents can record work from the default checkout without
  first creating a worktree, closing the #611 bootstrap loop at the authority
  layer.
- Implementation work still cannot run from the default checkout; the
  trunk-stays-clean invariant is unchanged for everything that touches files.
- A future capability joins the allowlist only through a decision naming its
  write surface.

## Verification

- **D1–D3:** `go_test` anchor `internal/agent.TestAuthorizeAllowsWorkDefineOnMainWorktree`
  checks authorization of `work_define` and `product_read` on the main
  checkout. `internal/agent.TestMainCheckoutAllowlistDeclaresBothSides` checks
  the capability and operation allowlists, including CD-0094's operation-scoped
  exceptions.
- **D1–D2:** `go_test` anchor `internal/agent.TestMainCheckoutRefusesImplementationOperations`
  checks the typed, no-effect refusal for `workflow_action`.
- **D4:** Host conduct and review check that main-checkout access grants no
  implementation authority.
