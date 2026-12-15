---
name: concord-handoff-writing
description: Use when writing or editing an assignment brief, session handoff, or subagent delegation prompt.
---

# Handoff writing

Give the next agent compact, durable context tailored to its purpose. Point to
the records that own facts rather than copying them into a second account. This
method adds no authority, approval or workflow gate under
[skill admission](https://github.com/Sharper-Flow/concord/tree/main/.concord/law/decisions/CD-0245-concord-ships-release-versioned-portable-skills.md).
Respect the [workflow contract](https://github.com/Sharper-Flow/concord/tree/main/.concord/law/specs/workflow-engine-contract.md).

## Linear records: writing and placement

Follow `records.md` and the primary profile's conduct for the Linear writing standard and
placement.

### Example: pending timer handoff

Before: a Linear assignment comment holding a long history of the repair, with
no timer or resume owner.

After:

> Spawning message: As the implementation helper, resume the export repair in
> the assigned worktree and report the result to the assigning agent.
>
> The export repair waits for the verification timer before the next check.
>
> - Objective: finish the export summary repair.
> - Write set: the export summary and its tests; exclude the storage layer.
> - Check: run the export summary tests.
> - Timer: pending until 14:00 UTC on 2026-01-02; no check before then.
> - Notification: the verification owner will notify the repair owner at expiry.
> - Stop state: no stop recorded; if a stop arrives, hold until its resume condition is met.
> - After notification, run the assigned check and report to the assigning agent.

## Bound the work

State task identity, objective, scope and stop conditions in the assignment.
For a delivery stream, specify its write set, exclusions, checks and return
point: who reports what to whom. Say what the next agent will
be used for and tailor the handoff to that purpose.

Follow `records.md` for the delegation brief and its placement. Host locators
such as session identifiers and worktree paths belong in
the spawning message, not the description.

Name relevant methods when they help the next agent carry out
the assigned work, without granting a new scope or authority.

## Preserve the source of truth

Point to owning files and records by path or URL. Keep standing rules in the
files that own them, and link those files instead of repeating their rules in
the assignment. Move added context to its owning file instead of expanding the
prompt. Preserve unresolved decisions and evidence in their
owning records; link them from the handoff.

When an assignment depends on a settled operator decision, identify its owning
record and version when applicable. In the brief, quote only the relevant exact
recorded words, including context that limits their scope. Label the
assignment's application or interpretation separately from the quote. If you
cannot find the source, or the words appear to conflict with the assignment or
another record, leave the affected work out of the brief and return the gap to
whoever assigned your work. Tell the recipient to do the same: leave affected
work unchanged and report the gap, without changing the decision or inferring
approval.

For example, a synthetic decision reads “Show the banner only on the preview
page.” A brief that says “show the banner” drops the limit. Quote the whole
sentence with its owning record; label “add the banner to the preview page” as
the application. A recipient asked to add the banner to every page reports
that conflict instead of resolving it.

Otherwise, do not duplicate content already captured in specs, plans, issues,
commits or diffs. Redact secrets and private data. A good handoff lets the next
agent find the current assignment, act within its bounds and return the result
without reconstructing a transcript.
