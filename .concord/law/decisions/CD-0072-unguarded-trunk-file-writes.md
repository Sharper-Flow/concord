---
{
  "id": "CD-0072",
  "title": "File-write trunk protection is accepted as unguarded",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "repository-verification",
  "applies_to_domain_ids": []
}
---
# CD-0072: File-write trunk protection is accepted as unguarded

- **Status:** Accepted
- **Date:** 2026-08-24
- **Scope:** Trunk file-write enforcement and worktree isolation; issues #317, #130
- **Approval:** Operator decision of 2026-08-21 accepted losing this
  enforcement rather than shipping an editor plugin to retain it; recorded
  here on that authority (surfaced by issue #317)
- **Related:** #130 (worktree isolation as external safety authority),
  CD-0008, [`capability-placement.md`](../../docs/capability-placement.md) §1
- **Preserves:** the grant-level main-checkout refusal
  (`internal/agent/authority.go`)

## Context

Trunk protection was once enforced in two halves. The first —
refusing a *mutating grant* bound to the main checkout — is Concord law and
code: `authority.go` refuses the grant before any operation runs. The second
— intercepting raw file writes (edit, write, delete) in the trunk checkout
through an editor-host hook before execution — shipped as a plugin in the
prior tooling.

Ordinary file-write protection belongs to the host that owns write execution.
Concord does not intercept ordinary writes by their target or checkout.

On 2026-08-21 the operator chose to accept losing this enforcement rather
than ship an editor plugin to retain it. The choice was never recorded, and
the coverage row for worktree isolation read as though the full combined
guarantee stood.

## Decision

### D1. Raw file-write trunk protection is excluded, deliberately

No Concord component guards ordinary file writes to the trunk checkout made
through host tooling. The enforcement gap is accepted, not pending: no
follow-up intends to close it, because closing it requires a surface
Concord's placement rubric does not offer.

### D2. What remains in force

- Grant-level refusal: a mutating grant bound to the main checkout is
  refused before any Concord operation runs (`internal/agent/authority.go`),
  except for the capability that
  [CD-0092 D2](CD-0092-main-checkout-capability-scope.md) allows and the
  operations that
  [CD-0094 D1 and D5](CD-0094-operation-scoped-main-checkout-authority.md)
  allow.
- Host tools own worktree isolation and removal (CD-0088 D1).

These are weaker than a combined guarantee and are not
presented as equivalent. An operator wanting trunk protection at the file
level must configure it host-side; Concord records the boundary honestly
instead.

## Invariants

1. Concord does not intercept ordinary file writes by their target or checkout.
   Native tool permissions remain host-owned; Concord supplies no filesystem sandbox.
2. The grant-level main-checkout refusal is not weakened to make the halves
   read consistently.

## Verification

- `internal/agent.TestAuthorizeRefusesMutationOnMainWorktree` checks refusal
  of implementation-bearing authority on the main worktree (D2).
- Review carries the absence of a Concord raw-file-write guard; host tools
  own worktree isolation (D1, D2).
