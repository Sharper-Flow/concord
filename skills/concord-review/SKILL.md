---
name: concord-review
description: Review a change or a completed implementation step against the repository's documented standards and the ticket's end state or plan. Use for intermediate step review, branch or pull-request review, and the final clean review before delivery.
---

# Review

Use this method within the review the caller assigned. It adds no workflow step,
gate, record, or editing authority under
[method admission](https://github.com/Sharper-Flow/concord/tree/main/.concord/law/decisions/CD-0246-concord-ships-portable-engineering-methods.md).

## Establish the review

Identify the base, the candidate, the assigned step, and the permitted repair
scope. Include uncommitted changes when they are part of the assigned candidate.
Establish whether the caller requested an intermediate or final review.

For managed work, read the recorded plan through the explicit documents view
in [context continuity](https://github.com/Sharper-Flow/concord/tree/main/.concord/law/decisions/CD-0016-context-continuity.md).
The recorded plan is not approval evidence. Reconstruct and verify any fragments before parsing the plan's `document`
string. Use the ticket for unmanaged work or when the complete result has no
plan. Read the repository's applicable standards, including contribution
guidance and local instructions for affected files. Follow their references
where the change depends on them. Return missing inputs to the caller rather
than inventing requirements from the diff.

Before reading the diff, note what each owed outcome looks like when met and what
evidence would show it.

For the final review of an architectural change, or of a change that altered
a documented boundary, flow, or state authority, load the shipped
`concord-architecture-writing` skill. Account for every lasting plan output
using its final-review routing method. Check each required destination against
the delivered change, and check that any work-record explanation for no update
is supported. A missing required destination or unsupported explanation is a
finding that blocks delivery. Ordinary work with no architectural outputs owes
no architecture documents solely for this review.

### A recorded plan as the candidate

When the assigned candidate is a recorded plan rather than code, read it through
the explicit documents view named in
[context continuity](https://github.com/Sharper-Flow/concord/tree/main/.concord/law/decisions/CD-0016-context-continuity.md)
and name its recorded work version and the base commit it was written against.
Check the ticket end state, the repository standards the implementation will
meet, and the governing law: every outcome has a checkable done condition and
evidence, its dependencies name outcomes that exist, the touched paths cover the
callers and readers, and every operator-reserved decision is settled or routed.
For a plan that adds or changes a repository check, including what blocks lint
or CI, load the shipped `concord-codebase-design` skill and apply its Check
authority method. A missing or invalid authority class or blocking justification
is a finding; so is blocking beyond the check's authority.
Return pass, fixed with the corrections the owner records, or blocked.

## Review two axes

Keep the two assessments distinct; passing one cannot compensate for failing
the other. Neither requires another subagent.

### Repository standards

Compare the change with each applicable documented rule. Read surrounding code
and affected callers where needed to decide whether the rule holds. Cite the
rule for a violation. Keep design concerns separate from documented violations;
explain their concrete cost rather than promoting a preference into a standard.

Use existing automated results for rules they cover. Spend review attention on
what those checks cannot decide, not on duplicating their diagnostics.

For implementation that adds or changes a repository check, including what
blocks lint or CI, load the shipped `concord-codebase-design` skill and apply its
Check authority method to the check and its plan. A missing or invalid authority
class or blocking justification is a finding; so is blocking beyond the check's
authority.

### Ticket end state or plan

Account for every outcome the assigned step owes. Identify missing or partial
requirements, implementation that does the wrong thing, and changes beyond the
agreed scope. Trace affected behavior far enough to assess the outcome, including
callers and failure paths outside the diff. For intermediate review, distinguish
work the step owes now from work the plan assigns to a later step.

For each owed outcome, give evidence or report a gap. Evidence is an applicable
check run, a test that would fail without the outcome, or a traced code path. For
law, guidance or other text, it is the exact passage, read for meaning against
the outcome and the text it replaces. Reuse applicable evidence under the shipped
Completion instructions. A commit message, an author's claim or a resolved thread
is not evidence; neither is a green suite that does not exercise the outcome.

When the change adds or changes tests, load the shipped `concord-test-design`
skill and judge the tests by it. A new test without a recorded lifetime and
reason, or a change-only test left in the final candidate, prevents a pass.

## Report and repair findings

Report actionable findings in severity order, retaining their axis. Use the
repository's severity scale when it defines one; otherwise use:

- **High:** defeats the change's primary outcome or risks serious incorrect behavior,
  security failure, or data loss.
- **Medium:** a material defect, incomplete requirement, or documented-standard
  violation that needs correction before this step passes.
- **Low:** a limited issue with a concrete consequence, not a stylistic preference.

Before reporting or repairing a finding, confirm it applies to the current code,
including existing guards. An automated warning is a lead, not a finding. When a
check you wrote fails, confirm the check is valid before treating the failure as
a finding.

Mark an unproven concern as an open question, not a confirmed defect.

Repair findings within the caller's authorized scope and verify those repairs:
check every path the finding names, and check that the repair broke nothing else.
Return out-of-scope findings and decisions to the caller. If a finding or missing
input prevents a supported pass, return blocked with the exact unresolved need.
Keep low-severity issues visible even when the repository permits them to remain.

## Return the result

Assess both axes and return these result fields to the caller:

- reviewed step;
- reviewed candidate commit, noting any uncommitted changes included; for a
  recorded plan, its work version and base commit;
- resulting subject, when repairs changed the candidate;
- verdict: pass, fixed or blocked;
- for each owed outcome, its brief evidence or gap;
- findings, each with axis, severity, location, rule or outcome contradicted,
  defect and consequence, correction, whether it was repaired and how the repair
  was verified;
- checks run, with results;
- open questions and limits.

When the caller supplies a result schema, return the same facts through it and
put nothing required only in prose. Otherwise end the report with these fields.

An intermediate review may return fixed after its repairs are verified. A final
review passes only when it needs no fixes. If it fixed anything, return blocked
pending another final review, with the fixes and resulting candidate; do not
report a final pass from the review that made the fixes. A blocked verdict never
counts as a completed review. The caller owns that next review and any workflow
transition or completion decision.
