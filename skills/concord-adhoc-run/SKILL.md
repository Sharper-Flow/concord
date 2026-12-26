---
name: concord-adhoc-run
description: Run a build or fix outside the workflow engine when a Product has no Linear team and the operator directs an ad-hoc run or repository instructions require one.
---

# Ad-hoc run

Use this method when an operator asks for a build or fix in a repository whose Product has no Linear team, and directs an ad-hoc run or the repository's own agent instructions say its work runs this way. The run follows the workflow's steps as a procedure: no work item is captured and no workflow action is recorded. The pull request is the record.

Work outside the workflow is permitted and carries no Concord workflow authority, evidence, verdict or completion claim ([CD-0122 D1](https://github.com/Sharper-Flow/concord/blob/main/.concord/law/decisions/CD-0122-concord-workflow-scope-and-defect-repair.md)). A Product with no Linear team has no planning route ([CD-0213 D6](https://github.com/Sharper-Flow/concord/blob/main/.concord/law/decisions/CD-0213-linear-mcp-is-the-only-planning-authority.md)). This method adds no step, approval, capability or check ([CD-0246 D4](https://github.com/Sharper-Flow/concord/blob/main/.concord/law/decisions/CD-0246-concord-ships-portable-engineering-methods.md)).

## 1. Confirm the route applies
- The operator directs an ad-hoc run for this request, or the repository's own agent instructions say its work runs this way. Never start it because Linear is unreachable or an issue is missing.
- The request is a change or a fix. A Product with a Linear team, research, removal, a change to Product law, and work that must pause and resume across sessions or be coordinated by a release train engineer use a Linear issue and the managed workflow.

When the request needs one of those, say so and stop. Planned work for the repository gets a Linear project. This step ends when the request, the affected party and a checkable end state are stated.

## 2. Keep the record in the pull request
The pull request body holds the problem, the affected party, the end state, each settled decision, each check with its result, and the review outcome. Write it with the `concord-pr-writing` skill.

- Capture no work item. Record no workflow action, evidence binding or Linear issue.
- Report outcomes as ordinary repository facts: which checks ran and how they ended, and what the review found.
- Claim no Concord completion, verdict or evidence.

## 3. Follow the steps the contract names
Take the type `change`, or `fix` when the request reports a defect. The template contract is the single authority for each type's ordered steps, their skills and their helpers (section 2.1 of the [workflow engine contract](https://github.com/Sharper-Flow/concord/blob/main/.concord/law/specs/workflow-engine-contract.md#21-one-template-contract)); this method restates none of them. Open [steps.md](steps.md) beside this skill: it is generated from the template contract and lists each type's steps for this installed release. Follow every step for the type in order. steps.md omits the contract's `actions`: they are engine operations, and this route calls none of them.

For each step, load the skill and use the helper that steps.md lists for it.
- Clarify and plan run in the conversation with the operator: establish the purpose, settle material decisions in dependency order, then state the outcomes, approach, touched paths, merge split and risks. Bring the operator every decision in the approval classes of [CD-0243 D2](https://github.com/Sharper-Flow/concord/blob/main/.concord/law/decisions/CD-0243-four-roles-and-six-operator-approval-classes.md) and any fact only the operator holds, one question at a time. Settle other decisions yourself.
- Implement through the implement helper: one bounded slice per delegation, each with its objective, write set, exclusions, checks and return point (`concord-handoff-writing` skill), on one isolated branch in its own worktree. Follow every slice with a review pass.
- Review through the review helper: after each slice, and once more as a final clean review of the combined change. For a one-slice change, brief the slice review as final for the whole change and count it for both only if it passes without edits and nobody edits the change afterwards; otherwise use a fresh final reviewer. Give the helper the base, the candidate and the plan stated in the conversation; there is no ticket or recorded plan to read.
- Verify with the narrowest sufficient checks, run through the repository's declared pre-push or pre-merge checks and existing host admission.

The run is finished only when the final review passes without fixes, the pull request is open with its record, and its required checks pass. A failing required check leaves the run unfinished.

## 4. Stops and limits
- Stop only for an operator decision, a refusal or a boundary. The stop lives in the conversation and does not carry to another session: write no handoff, resume note or brief for a later session.
- A follow-up found during the run goes in the pull request body and the reply; the operator decides where it is filed.
- Run a command that may outlive one tool call only through a host route that admits work without a ticket. Otherwise keep commands within the host's foreground bound and report the gap.
- If the session ends before the run is finished, the branch and any pull request are ordinary repository state, not a resumable run. A later session starts again at step 1, on fresh operator direction, or the operator moves the work to a Linear issue.

## Example
Before: asked for a fix in a repository whose Product has no Linear team, an agent invents an issue key to capture a work item, or skips review and pushes.
After: the agent confirms the operator wants an ad-hoc run, follows the steps of the `fix` type with the same skills and helpers, and opens a pull request whose body states the problem, the end state, each check with its result and the review outcome. Concord holds nothing for the run.
