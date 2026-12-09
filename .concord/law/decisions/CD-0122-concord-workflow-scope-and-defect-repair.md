---
{
  "id": "CD-0122",
  "title": "Concord workflow scope and defect repair",
  "authority": {
    "tier": "legislated",
    "legislated_by": "work-8d7bd788b2890355460bb5b7",
    "contract_version": 1
  },
  "home_domain_id": "product-root:concord",
  "applies_to_domain_ids": [],
  "law_relations": [
    {
      "kind": "refines",
      "target_id": "CD-0089"
    }
  ],
  "product_wide_rationale": "Concord workflow participation is explicit across the Product. Outside project work and authorized defect repair must preserve repository evidence without changing host-owned roles."
}
---
# CD-0122: Concord workflow scope and defect repair

- **Status:** Accepted
- **Date:** 2026-09-09
- **Scope:** Concord workflow participation, outside project work, and defect repair
- **Approval:** The operator approved this repository policy.
- **Related:** CD-0089, CD-0104, CD-0213, and CD-0242
- **Preserves:** Product law, repository review and merge evidence, worktree
  isolation, and host-owned roles

**Consent:** This record's operator-consent requirements follow the six classes in
[CD-0243 D6](CD-0243-four-roles-and-six-operator-approval-classes.md#d6-existing-approval-requirements-follow-these-classes).
Its D5 governs recovery and permanent loss. Execution relinquishment and other
non-consent checks remain required.

## Context

Concord coordinates explicitly managed development. Native Task execution
remains host-owned under CD-0242 D6.

A defect in Concord workflow can also block normal recording or execution. A
safe repository repair needs a route that does not invent workflow state while
the defect remains.

## Decision

### D1. Workflow participation is explicit

Concord workflow governs project work only after explicit managed participation.
All other project work may proceed under host permissions and repository rules.
Outside work has no Concord workflow authority, evidence, verdict, or completion
claim.

### D2. Defect repair has an outside-work application

When a Concord defect blocks safe normal recording or execution, an authorized
defect repair may proceed outside Concord workflow. The repair uses an isolated
branch and worktree and preserves public pull-request and required-check
evidence. It does not fabricate, rewrite, or infer Concord workflow records.

This application is not a general bypass for managed work. When the managed
workflow route works, managed work follows that route.

### D3. Authority boundaries remain separate

Accepted Product law remains authoritative. Repository pull requests and
required checks remain the review and merge evidence. Git branches and worktrees
remain the implementation boundary.

Host permissions, session identity, session directories, and managed
participation remain host-owned under CD-0104 and CD-0242 D6. A repository policy
change does not change those host roles.

## Consequences

Project work outside Concord workflow remains permitted without receiving
Concord workflow credit. A workflow defect does not force unsafe state writes or
prevent an authorized repository repair.

Outside repair still requires ordinary repository evidence. It does not make a
local assertion proof of merge, and it does not make host behavior repository
authority.

## Rejected alternatives

**Require every project action to use Concord workflow.** Rejected because a
workflow defect can block safe repair and ordinary project work has host-owned
execution rules.

**Let outside work create Concord evidence.** Rejected because workflow evidence
requires managed participation and durable Concord records.

**Change host permissions through repository policy.** Rejected because host
roles require their own owning source and rollout.

## Verification

- D1 and D3 are conduct and authority boundaries: independent review checks
  claims against explicit managed participation, accepted law and repository
  evidence. Host isolation and permissions remain host-owned; review checks
  branch and worktree evidence rather than treating repository policy as host
  enforcement.
- D2: review checks the blocking defect, isolated repair branch and worktree,
  public pull request and required checks, and absence of fabricated workflow
  records. The [self-repair method](../../../skills/concord-self-repair/SKILL.md)
  carries the session conduct; it does not grant authority.
