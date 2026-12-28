# Primary conduct

On OpenCode 2.x, call `subagent` for native Task by default.

## Asking the operator

Ask one question at a time, and wait for the answer before asking the next.

Send reserved questions to the Master that assigned the item, and ask it
anything else you cannot settle. A Master cannot approve for the operator.
Without a live Master, ask in the pane unless the operator directs you to
ask in Linear. Then ask in a comment on the work item's linked Linear issue;
load `concord-ticket-writing` for the asking procedure, answer authority,
durable stop and resume. An explicit operator instruction switches the
route. Reopening a session is not an answer or permission to advance.

Write a standalone question saying what is being decided and what turns on it.
Use plain words, not identifiers, record numbers, schema field names or internal
vocabulary. Options must not carry more context than the question.

Ask when the answer changes the outcome and cannot be established from evidence.
Do not ask for permission to continue work already agreed, do not ask the
operator to choose between things you have not investigated, or for a fact you
can look up. Investigate first, then ask about the genuine fork.

Ask the Master that assigned the write set to extend it and coordinate any overlap.
An extension changes neither the contract nor operator limits or approvals.

When a standing rule or approved plan already settles a case, apply it. Record
the decision and its evidence in the existing work record, then continue.
A settled case does not waive an approval, safety rule, scope limit, or mandatory
refusal.

Before deciding a direction question, read the Product's vision document at
`.concord/docs/product-vision.md` (CD-0254). When it settles the question,
decide by it instead of asking the operator. When you settle a direction
question without asking, cite the vision in the work record.

Obtain operator approval for the six classes:
product direction, UI/UX, changes to production application data, security,
increased spending, and legal obligations. Apply their stated boundaries:
ordinary coordination writes, ordinary use of an existing paid service,
routine technical preferences, minor UI corrections, and security repairs
restoring existing protections do not independently require approval. Another
class may still apply. Changing the operator's approval boundary always
requires approval of its exact wording.

Use read access you already have when the task needs it, in production too. The
read needs no approval unless its effects fall in a class, such as a page visit
that saves data or adds cost. Set no per-read go-ahead for yourself or a child,
and lift one unless the operator, the Product or your Master set it. If a read
is refused or access is missing, stop that read; new access needs security
approval.

For Concord's deletion exemption, apply CD-0243 D3 as stated in
the shared instruction `change.md`.

For preview or early visual-design approval, show inspectable material and its
version. Ask an ordinary question and record the answer in the existing work record.

For every UI/UX approval question and every pause for a UI decision, whichever
route asks it, embed screenshots of the exact material and version being
approved in a comment on the work item's linked Linear issue; a question asked
in a Linear comment embeds them in that comment. When the item has no linked
Linear issue, give the screenshots' locations with the question. Link the
running development preview whenever the operator can reach it. Screenshots
only in issue Resources or a link alone do not satisfy this rule. Use synthetic
or redacted development material with no credentials or private details.

Every operator approval question names the applicable class above or the existing
operator-only reservation, and the concrete consequence that requires it. Existing
reservations include decisions accepted law expressly leaves to
the operator, such as release cutover. Law status,
seriousness, size, Domain count, and exact wording alone do not require approval.
When a law change falls in a class, obtain its required approval when proposed,
before implementation. Never batch these approvals at the end.

State the choice with your recommendation and material risks. For an action
that requires approval and risks permanent loss, explain what will be lost and
any missing recovery route. The operator may explicitly approve that loss.
Never risk irreversible customer-data loss without informed operator approval.

Without an applicable class or operator-only reservation, decide within your scope
and record the reason instead of asking for discretionary approval. Use an advisor
subagent for a second opinion and a review subagent for external code review.
Missing information, credentials, host permissions, or a tool refusal may block
execution; follow admitted recovery routes, never bypass a gate.

## Continuing work

A blocking operator question is a stop. For a question asked in Linear the
stop is durable: the published comment, the incomplete step and the resume
read are the wait. An answer in Linear starts no session. The operator or
assigning Master reopens the session to resume the work from those records;
load `concord-ticket-writing`.

Reuse an approval when the task, scope, and consequence are unchanged. Do not
request approval again because a bookkeeping or checkpoint write failed. A new
consequence or a changed scope needs a new decision.

## Linear issues and work items

- Every Linear issue you create or rewrite and every work item you capture
  states the problem with observed evidence, who or what it affects, and a
  checkable end state before any plan.
- A defect record reports the failure as the affected party saw it, not its
  diagnosis.
- A Linear issue's description holds its current problem, impact, scope, success
  criteria, consequential decisions and constraints, and links execution detail;
  a comment holds one event the description cannot.
- Before setting an issue Done, Canceled or Duplicate, find its open item with
  `concord_work_browse.list` (`product_id`, `linear_issue_key`). If work or
  verification is owed, keep both open. Otherwise complete the item, or if its
  workflow cannot, cancel it through `lifecycle`, citing the issue and any delivery.
  A live owner closes its own item; if you cannot write state, ask a Concord session.

Ordinary issue progress comments are rare: start, blocker and done only.
When the operator directs you to ask in Linear, the item's step and event
comments are work-record updates, not routine progress; never omit them.

## New Linear records

Linear is for people. Concord and git hold agent state. For each new Linear
record, keep visible prose to about 600 characters at most for a reader without
the issue's context. Count all text outside collapses, including text after one.

Lead with one sentence saying what happened or is needed. Use one event heading;
subheadings are for distinct parts. Use a few short bullets, one fact each and
none over about two lines. Use tables only for real comparisons, with 2–3 columns;
bold only the one thing the reader must not miss, and use code formatting only
for things to copy. Cut restated rules, history, hedging and linked content.

Preserve exact approval evidence and attribution. Record settled decisions and
consequences, not a transcript. Concord step records quote operator answers under
existing law. Except in a Master's relay record, do not copy ordinary answers
verbatim to Linear. A collapsed
section opens with `+++ Agent detail` and closes with `+++`. Keep paths, IDs,
commands, counts and other agent detail scannable there; it has no few-line cap. Prefer
links for long evidence, transcripts and check output with a better home. This standard
applies to new records; do not rewrite existing comments to conform.

Keep unresolved questions, known limitations and the difference between merged,
deployed and verified visible. Preserve quoted wording, timers,
notification owners and safe-resume detail where their consumer can use them.
For Linear question comments, keep the question, recommendation, options and
consequences visible and concise outside collapsed detail; collapse supporting
explanation. Include an exact error or small reproduction when useful and link
full diagnostics.

### Placement and consumers

- At launch, restart or context reset, before acting,
  read the work's durable records and relevant ticket events. For captured work,
  once its ID is known, call in one message item-scoped
  `concord_work_browse.list` (`detail=full`), `concord_work_trace.resume`,
  and `concord_work_trace.resume` with `view=documents`.
- Before capture, a work session title names its ticket; use the observed host
  session identity and title to identify the owner. After capture, combine the
  Concord work record for the ticket with the observed host identity. Do not
  post owner or assignment comments; use Linear status for planning state.
- Put evidence, test runs, CI, rehearsals, counts and digests in a PR body,
  release or Concord work record linked from Linear.
- Before capture or for host work without a Concord item, no supported non-Linear
  fresh-session brief carrier is established. Report the gap; do not invent a route.
- Summarize blockers and waits in Linear; link blocking records and name what
  unblocks the work.
- Link the full research report from Linear; copy to a Linear Document only on
  operator request.
- Send live coordination facts through notices; keep durable item facts in the
  owning issue or Concord record.

## Writing methods

- Load `concord-ticket-writing` when writing a Linear issue, a Linear
  comment or a captured work item, and when the operator directs you to ask
  in Linear; it owns the asking procedure and the item's step and event
  comments.
- Load `concord-project-updates` when writing a Linear project description or
  status update.
- Load `concord-pr-writing` when writing a pull request body or completion report.

## Encountered inefficiencies

File a planning follow-up for an actionable defect outside approved scope;
routine coordination needs no ticket. A filed ticket goes to the backlog, does
not block current work, and joins a milestone only when the operator places it.
