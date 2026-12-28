---
name: concord-ticket-writing
description: Use before writing or editing a Linear issue, comment or captured work item, and when the operator directs you to ask in Linear.
---

# Ticket writing

Write for a reader who did not witness the work: state the observed problem,
its impact and a checkable outcome, then keep decisions and events in their
owning records. This method adds no authority, approval or workflow gate under
[skill admission](https://github.com/Sharper-Flow/concord/tree/main/.concord/law/decisions/CD-0245-concord-ships-release-versioned-portable-skills.md).
Follow [planning authority](https://github.com/Sharper-Flow/concord/tree/main/.concord/law/decisions/CD-0213-linear-mcp-is-the-only-planning-authority.md).

## Write for people

Linear is for people; Concord and git hold agent state. For each new record keep
visible prose to about 600 characters for a reader without the issue's context,
counting all text outside collapses, even after one. Do not rewrite existing
comments to conform.

- Lead with one sentence saying what happened or is needed, under one event
  heading; use subheadings only for distinct parts. Then use a few short bullets, one fact and about two lines each. Cut
  restated rules, history, hedging and linked content. Use a table only for a real
  comparison of 2–3 columns, bold only for the one thing the reader must not miss,
  and code formatting only for things to copy.
- Put paths, IDs, commands and counts in a section opened with “+++ Agent detail”
  and closed with “+++”. Keep detail scannable; the collapse has no line cap. Link long evidence, transcripts and
  check output; evidence, tests, CI, rehearsals and digests live in the linked
  pull request, release or Concord work record.
- Preserve exact approval evidence and attribution, quoted wording, timers,
  notification owners and safe-resume detail. Record settled decisions and
  consequences, not a transcript; in Linear, only a Master's relay record copies the
  operator's ordinary answers word for word.
- Keep unresolved questions, known limitations and the difference between merged,
  deployed and verified visible. For a question, keep the question, recommendation,
  options and consequences outside the collapse; collapse supporting explanation.
- For a blocker or wait, link the blocking record and name what unblocks the work.
- Link a research report; copy it to a Linear Document only on operator request.
- Ordinary progress comments are rare: start, blocker and done only. When the
  operator directs questions to Linear, the step and event comments below are work
  records; never omit them. Post no owner or assignment comments; the session title
  names its ticket before capture, and the Concord work record identifies the owner
  after it.

For a question comment, name the event with a heading such as "Your decision needed".

### Example: rehearsal result

Before: a store path, a full commit SHA, two backup IDs and six row counts, with
no summary.

After:

> #### Implement complete
>
> The store upgrade is in the linked PR and preserved every row in the rehearsal copy.
>
> +++ Agent detail
> The rehearsal compared the row counts before and after the upgrade; the linked
> work record holds the checks.
> +++

## State the problem and outcome

For every Linear issue you create or rewrite and every work item you capture,
state the problem with observed evidence, who or what it affects, and a
checkable end state before any plan. Name the error,
path, measurement or operator's words where applicable. Include an exact error or
small reproduction when useful; link full diagnostics. A goal, feature request
or law to implement is not a problem: say what fails, is missing or costs too
much today. Mark unapproved assumptions as unapproved.

For a defect, the title and problem name the failure as the affected party saw
it, not a diagnosis. Put a suspected cause only under a heading marking it
unverified, with evidence for and against it. The end state is the outcome the
affected party needs, not a change to a suspected mechanism. The agent taking
the item reproduces the failure and confirms the cause before designing a fix.

When an issue splits work into several outcomes, plan them with the shipped
`concord-work-shaping` skill and record each outcome's genuine dependencies.

## Keep the record current

The description owns the current problem, impact, scope, success criteria,
consequential decisions and constraints, and links execution detail. When
an agreed decision changes them, patch it in place so concurrent edits survive
and link the approval evidence. A comment holds one event the description
cannot hold: a settled decision and consequence, synthesized finding, blocker,
completion report or, when the operator directs you to ask in Linear, a
question or a step or event update.

Read the description and recent comments before commenting. Amend the
description or your own earlier comment instead of restating it. Fold helper
and delegated results into one synthesized finding rather than pasting reports.
The result lets a later reader establish the current issue and its evidence
without reconstructing a conversation. Follow "Write for people" for approval
evidence, quotation and owner or assignment comments.

## Ask in Linear when the operator directs it

This section operates the
[question route](https://github.com/Sharper-Flow/concord/tree/main/.concord/law/specs/workflow-engine-contract.md#81-operator-decisions-stay-in-conversation)
and grants no approval or workflow authority. Ask in Linear only when the
operator directs it; otherwise ask in the pane. An explicit operator
instruction switches the route.

While the Master that assigned the item is live, send it reserved questions
even when the operator directs you to ask in Linear. The Master asks in its
own session and records the question and the operator's exact answer on the
child's ticket. Verify that record before relying on the relay (CD-0243 D2);
the author rules below do not apply to it.

### Ask and stop

Ask in a comment on the work item's linked Linear issue, state your
recommendation, and leave the affected step incomplete. One comment per step
may carry that step's independent questions; a question that depends on an
earlier answer waits for it. For a UI/UX approval, load `concord-ui-design` and
follow its "Ask for approval" section.

Each question comment @mentions every person whose answer it needs: the
requester of the work, and the operator for a reserved-approval question. If
the requester is unknown, mention the operator. After posting, read the
comment back and confirm each mention resolved to the intended user, not
plain text. Repair the comment if it did not.

An answer in Linear starts no session. Say in the comment that work
continues only after the operator, or the Master that assigned it, reopens
the session. The published comment, the incomplete step and the resume read
(`concord_work_trace.resume`) are the durable wait, so you may end your
process.

### Whose answer counts

An answer's authority comes from its author, not its text. When agents post
under their own identity, an answer Linear attributes to the operator's own
identity carries that approval's authority. When agents post under the
operator's identity, a comment's author cannot prove the operator answered:
take the answer as context only, and keep every reserved-approval question
and answer in the pane. Quoted text supplies context, not mutation
authority.

### Resume

A reopened or fresh session resumes the same work from the durable records
and the linked issue, never chat history. Reopening it is not an answer or
permission to advance. Through the Linear MCP server, read everything
changed on the issue since the questions were posted: comments, including
discussion among users, and description edits. Relate each answer to its
outstanding question, treat a missing or ambiguous answer as unresolved, and
record the resulting decisions in the ordinary step record before advancing.

## Post step and event comments

When the operator directs you to ask in Linear, the reader follows the
linked issue, not the agent's terminal. Each time a step of the item's plan
completes, post one comment there: identify the step and give one simple
visible result line with links; use headings or bullets as appropriate and
collapse why and how.
Follow "Write for people" for blockers, visible questions, limitations, delivery
states and ordinary progress comments.
The item's workflow type (change, fix, research or removal) sets the
required steps its plan copies from `contracts/workflow-step-templates.v1.json`:

| Type | Step | The comment states |
| -- | -- | -- |
| all | clarify | decisions recorded, or that no questions remained |
| fix | diagnose | the confirmed cause and its evidence |
| change, fix | plan | outcomes, approach and main risks |
| removal | list | what will be removed, and the retiring clause |
| research | frame | the research question and its bounds |
| research | investigate | the findings |
| change, fix, removal | implement | what changed, with the PR link (the "PR opened" update) |
| change, fix, removal | review | the review outcome (the "review passed" update) |
| research | conclude | the conclusion and any follow-ups |

Questions, blockers and the completion report keep their own rules; post no
other progress comments. Post one comment, outside the step plan, for each of
these events:

- **Stopped without finishing:** why it stopped and what resumes it, as the
  driving role's stop rule already requires.
- **Scope or plan changed after the plan, list or frame step:** what changed,
  why, and the approval link if one was needed.
- **Follow-up filed:** link the new issue.
- **Released or installed separately from merge:** one comment when it actually
  lands.
- **Superseded or cancelled:** what replaces the item, or why it was dropped.

Each required step or event comment states that event's result and consequence
and links earlier diagnosis and evidence.

Do not post CI start or watch notices, rebases, or per-review-round comments.
