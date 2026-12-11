---
{
  "id": "CD-0258",
  "title": "Root tool guide placement override",
  "authority": {"tier": "derived"},
  "home_domain_id": "product-memory",
  "applies_to_domain_ids": [],
  "law_relations": [
    {"kind": "refines", "target_id": "CD-0194"}
  ]
}
---
# CD-0258: Root tool guide placement override

- **Status:** Accepted
- **Date:** 2026-12-10
- **Scope:** Placement of Concord's agent tool guide
- **Related:** [CD-0194 D2](CD-0194-product-knowledge-lives-under-concord.md#d2-the-only-escape-is-a-recorded-operator-override), [CD-0159 D2](CD-0159-authority-tier-for-product-law.md#d2-the-deliverable-sets-the-tier-not-the-presence-of-an-approval)
- **Approval:** The operator chose root placement with a recorded override on
  2026-12-10 on work item `work-07d18d7d172f56639563d91e`, linked to
  [CON-2071](https://linear.app/sharper-flow/issue/CON-2071/no-guide-says-what-each-concord-agent-tool-is-for).
  This decision is `derived` under CD-0159 D2: no operator-approved
  contract names it.

## Context

A person opening the repository should find the agent tool guide beside the
README. CD-0194 D2 requires an accepted decision carrying an explicit operator
override for Product knowledge outside `.concord/`.

## Decision

<!-- concord-operator-override
product: concord
path: concord-commands.md
decision: approve
-->

The override admits `concord-commands.md` for Product `concord`. It admits no
directory, no other file and no later rename. It permits non-law placement only:
the guide is not law. The [generated surface reference](../../docs/generated-agent-tool-surface.md)
remains the authority for the operation list.

## Consequences

The guide sits beside the README. All other Product knowledge placements remain
subject to CD-0194.

## Verification

`python3 scripts/check-doc-links.py` checks links and
`python3 scripts/check-domain-registry.py` checks the Domain homing.
Independent review checks the block and the path, Product, instruction record
and reason against CD-0194 D2. No repository script reads the override block.
