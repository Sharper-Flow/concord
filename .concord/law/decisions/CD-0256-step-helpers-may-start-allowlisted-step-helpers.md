---
{
  "id": "CD-0256",
  "title": "Step helpers may start allowlisted step helpers",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "agent-adapter",
  "applies_to_domain_ids": [],
  "law_relations": [
    {
      "kind": "refines",
      "target_id": "CD-0154"
    }
  ]
}
---
# CD-0256: Step helpers may start allowlisted step helpers

- **Status:** Accepted
- **Date:** 2026-12-08
- **Scope:** Which agents each native Task step helper may start, the host
  depth ceiling, and the authority of nested helper results
- **Related:** [CD-0154 D2](CD-0154-numbered-primary-agents-remain-host-owned.md),
  [CD-0149 D4](CD-0149-the-registry-gains-a-read-only-exploration-utility.md),
  [CD-0157 D5](CD-0157-the-registry-gains-an-advisory-utility.md),
  [workflow-engine-contract §2.4](../specs/workflow-engine-contract.md#24-step-helpers-are-the-default-delegates),
  [CON-2025](https://linear.app/sharper-flow/issue/CON-2025/step-helpers-cannot-delegate-to-other-step-helpers-so-review-cannot)

## Context

Step helpers need to split bounded assignments without transferring workflow
authority or allowing a read-only helper to start an edit-capable helper.

## Decision

Through native Task, a step helper may start these agents:

- `concord-review`: `concord-review`.
- `concord-implement` and `concord-design`: `concord-implement`,
  `concord-design` and `concord-verify`.
- `concord-research`: `concord-research` and the `concord-advisor` utility.
- `concord-verify`: none.

Every step helper may also start `concord-explore` and `concord-lookup`. No
allowed child has wider permissions than its parent. Implementers do not start
reviewers: a nested review cannot be the independent review required by
[workflow-engine-contract §6](../specs/workflow-engine-contract.md#6-independent-review).
Verifiers do not fan out because checks in one worktree run serially.
Any-to-any delegation would let a read-only helper start an edit-capable helper.

Each nested helper takes a disjoint, named part of its parent's assignment.
Edit-capable nested helpers run in parallel only on disjoint files. The parent
integrates their results and returns one result to its caller. A nested helper
reports only to its parent; the driving session alone records workflow state.
Nested results are never a step's review or verification evidence.

A helper started by another helper starts only the utilities its own list
allows. The host sets OpenCode `experimental.subagent_depth` to 3; Concord does
not set it. OpenCode's
[depth check](https://github.com/anomalyco/opencode/blob/6f0514052a3c859894ad01bb14cc14dda1e44b96/packages/core/src/session/subagent-depth.ts#L14)
admits three child generations, allowing primary → helper → helper → utility.
The ceiling backs up the conduct rule against chains and cycles. The host
enforces no fan-out width limit. Utility no-nesting boundaries remain under
[CD-0149 D4](CD-0149-the-registry-gains-a-read-only-exploration-utility.md)
and [CD-0157 D5](CD-0157-the-registry-gains-an-advisory-utility.md).

## Verification

- `scripts/test-generate-agent-profiles.py` `test_step_helper_task_allowlists`
  checks projected per-helper Task rules; `test_helper_refuses_non_allowlisted_task`
  checks generator refusal of invalid helper grants and missing required grants.
- The host carries the depth ceiling under CD-0088: host configuration sets
  `experimental.subagent_depth`, and host qualification through
  `scripts/qualify-opencode-host.py` `background_subagent` exercises
  helper → helper → utility at depth 3 on the pinned host.
- Independent review checks the conduct and evidence boundaries for nested
  results.
