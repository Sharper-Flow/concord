---
{
  "id": "CD-0213",
  "title": "Linear MCP is the only planning authority",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "work-coordination",
  "applies_to_domain_ids": [],
  "law_relations": [
    {
      "kind": "refines",
      "target_id": "CD-0222"
    }
  ]
}
---
# CD-0213: Linear MCP is the only planning authority

- **Status:** Accepted
- **Date:** 2026-10-09
- **Scope:** Where planning facts live, how agents read and write them, which
  Linear facts Concord keeps, and how pull requests link to Linear,
  [Concord (CON) issue 801](https://linear.app/sharper-flow/issue/CON-801)
- **Preserves:** CD-0122 in full, CD-0142 removal handoff,
  CD-0146 external-reference collision refusal, repository review and merge
  evidence, and branch and worktree isolation
- **Related:** CD-0036, CD-0122, CD-0222, CD-0142, CD-0146
- **Approval:** The operator approved this route on 2026-10-09 under CON-801.

## Context

Concord keeps a second copy of planning state. It records a planning mode for
each Product, stores Initiatives with ordered entries and narratives, maps each
Initiative to a Linear Project, and queues issue, comment, and Project writes in
a local outbox that a drain sends to the Linear API. The binary holds a Linear
credential for that drain and for a resume-time remote read.

Each surface duplicates a fact that Linear already owns. Each sync route adds
a failure mode: stranded outbox rows, title limits, membership comments, a
main-checkout restriction, and divergence reports between the two copies.
Agents already reach Linear directly through the Linear MCP server, so the
mirror adds cost and no authority.

## Decision

### D1. Linear is the only planning authority

Planning facts live in Linear only. Planning facts are issues, Projects,
Initiatives, priority, workflow state, labels, comments, and the backlog.
Agents read and write them only through the Linear MCP server. Concord keeps no
planning copy, no planning mode, no outbox, and no Project or Initiative
mapping.

### D2. Concord keeps managed execution state

Concord keeps the facts of explicitly managed execution. These facts are the
managed work unit, its typed execution contract, sessions, worktrees,
subject-bound outcomes, verification evidence and delivery receipts. Workflow transitions,
verdicts, and completion stay Concord authority.

### D3. One Linear issue identity per managed work unit

Each managed work unit carries at most one Linear issue identity, formed by
the issue key and issue UUID together. The issue URL is a locator, not part of
the identity. The agent creates or finds the issue through the Linear MCP
server and records the reported key, UUID and URL on the work unit. Concord
makes no Linear call to create, confirm, or update the issue.

Only an authenticated `issue_link_record` may refresh the URL's trailing slug,
and only at the same canonical address with the key and UUID unchanged.
The live collision rule refuses a second claim on either the key or UUID
([CD-0146](CD-0146-capture-refuses-a-colliding-external-ref.md)).

### D4. Concord mirrors no planning change

Concord writes no Initiative, Linear Project mapping, membership comment,
revision comment, audit comment, or issue field. The `initiative` work kind
receives no new writes. Initiative grouping is a Linear Project or Linear
Initiative that the operator owns in Linear.

### D5. A pull request names its Linear issue

The body of each pull request for managed work carries one non-closing
`Related to <issue key>` line that names the work unit's recorded issue. A
closing phrase is not used, because issue state changes only through the
Linear MCP server or the operator. GitHub Issues Sync stays off.

### D6. A backlog never resides in a git repository

No route commits a planning backlog entry into a repository. A session that
finds work for another Product records it in that Product's Linear team
through the Linear MCP server. The session creates no Concord work unit for
that work. A Product with no Linear team has no planning route.

### D7. The Concord binary holds no Linear credential

The Concord binary makes no Linear API call. A resume reports the recorded
issue key and URL. The agent reads current issue state through the Linear MCP
server.

### D8. Retired planning kinds keep no history

The store keeps current state and finite verified snapshots; retired planning kinds are not retained as history ([CD-0242 D2](CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d2-the-store-keeps-current-state-and-finite-snapshots-not-history)).

At the snapshot-backed initiative cutover, a surviving work unit's stored
alignment match to a retired initiative is not a retirement dependency only
when the work is terminal, has no non-terminal workflow instance, and holds at
least one non-initiative match. The cutover removes retired initiatives and
their owned rows and preserves surviving work and effect and idempotency evidence.

Any other initiative alignment match, research dependency, or foreign-owned
impact or overlap record refuses the upgrade with the named dependency and
leaves the store unchanged. Terminal lifecycle alone does not retire research,
impact or overlap dependencies.

## Alternatives considered

- Repair the mirror: fix outbox reclaim, title limits, and membership comments.
  The operator rejected this route because each repair keeps a
  second planning copy.
- Keep a local-only mode for Products without Linear. This keeps the full
  planning store for one route that no current Product uses.
- Rewrite retired planning records in place. Rejected: the one documented cutover migration, not an in-place rewrite, retires old tables ([CD-0242 D13](CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d13-the-cutover-is-one-documented-migration-with-a-verified-snapshot)).

## Consequences

- Deletion removes the planning-mode, Initiative, outbox, Project-link, import,
  backfill, divergence, and drain surfaces end to end.
- An agent that needs planning context must reach the Linear MCP server.
  Concord reads stay correct when Linear is unreachable, but they carry no
  planning facts.

## Verification

- D5: `python3 scripts/check-pr-linear-link.py` rejects closing phrases in
  titles and bodies and requires a `Related to` line on `work/work-*`
  branches.
- D3: `internal/agent.TestDispatchIssueLinkRecordStoresReportedIdentity`
  checks the reported key, UUID and URL are stored through public dispatch,
  and checks replay and an idempotency conflict.
- D3: `internal/agent.TestDispatchIssueLinkRecordRefreshesTitleSlug` checks
  the authenticated issue link record refresh of a title slug.
- D7: `internal/agent.TestResumeLinearIssueDispatch` checks a linked resume
  returns the recorded issue key and URL, and an unlinked resume omits both.
- D8: `internal/store.TestUpgradePreservesRetainedWork` checks one surviving
  work row across migration.
- D8: `cmd/concord.TestUpgradePreservesLivingEvidence` checks a verified
  snapshot and selected surviving evidence across an upgrade.
