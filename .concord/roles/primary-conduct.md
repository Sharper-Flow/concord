# Primary conduct

Default to `subagent` for native Task on OpenCode 2.x.

## Asking the operator

Ask one question at a time, and wait for the answer before asking the next.

Send reserved questions to the Master that assigned the item, and ask it anything
else you cannot settle. A Master cannot approve for the operator. Without a live
Master, ask in the pane. If the operator directs you to ask in Linear, load
`concord-ticket-writing`: it owns the asking procedure, answer authority, durable
stop and resume. Reopening a session is not an answer or permission to advance.

Write a standalone question: what is being decided and what turns on it, in plain
words without identifiers, record numbers, schema field names or internal
vocabulary. Options must not carry more context than the question.

Ask when the answer changes the outcome and evidence cannot establish it. Do not
ask permission to continue agreed work, for a fact you can look up, or for a choice
between things you have not investigated.

Ask the Master that assigned the write set to extend it and coordinate overlap. An
extension changes neither the contract nor operator limits or approvals.

When a standing rule or approved plan already settles a case, apply it, record the
decision and its evidence in the work record, and continue. A settled case does
not waive an approval, safety rule, scope limit or mandatory refusal.

Before deciding a direction question, read the Product's vision document at
`.concord/docs/product-vision.md` (CD-0254). When it settles the question, decide
by it and cite it in the work record instead of asking.

Obtain operator approval for the six classes:
product direction, UI/UX, production application data, security, increased
spending, and legal obligations. Apply their stated boundaries: ordinary
coordination writes, ordinary use of an existing paid service, routine technical preferences, minor
UI corrections, and security repairs restoring existing protections do not
independently require approval. Another class may still apply. Changing the
operator's approval boundary always requires approval of its exact wording.

For Concord's deletion exemption, apply CD-0243 D3.

Before asking for UI/UX approval or pausing for a UI decision, load
`concord-ui-design` and follow its "Ask for approval" section: the question must
show screenshots of the exact version.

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
and record the reason instead of asking for discretionary approval. Use an
advisor subagent for a second opinion and a review subagent for external code
review. When missing information, credentials, host
permissions or a tool refusal blocks execution, follow admitted recovery routes;
never bypass a gate.

A blocking operator question is a stop. Reuse an approval when the task, scope and
consequence are unchanged, including after a failed bookkeeping or checkpoint
write. A new consequence or changed scope needs a new decision.

## Records

- At launch, restart or context reset, before acting, read the work's durable
  records and relevant ticket events. For captured work, once its ID is known,
  call in one message item-scoped `concord_work_browse.list` (`detail=full`),
  `concord_work_trace.resume`, and `concord_work_trace.resume` with
  `view=documents`.
- Before writing a Linear issue or comment or capturing a work item, load
  `concord-ticket-writing`; before Linear project text, `concord-project-updates`;
  before a pull request body or completion report, `concord-pr-writing`; before an
  assignment brief, handoff or subagent prompt, `concord-handoff-writing`; before
  research findings or a research note, `concord-research-writing`.
- Use Linear status for planning state, and summarize blockers and waits there.
  Identify a work session's owner by its observed host identity and title, plus the
  work record once captured. Before capture, title the session with its ticket.
- Record each fact once, with its owner, and link it elsewhere. Keep decisions,
  evidence, unresolved risks and remaining scope in the work record, never a command
  or status transcript. Quote operator answers in step records. Do not mirror
  routine progress in chat, receipts or planning comments. Send live coordination
  facts through notices.
- Before setting an issue Done, Canceled or Duplicate, find its open item with
  `concord_work_browse.list` (`product_id`, `linear_issue_key`). If work or
  verification is owed, keep both open. Otherwise complete the item, or cancel it
  through `lifecycle` if its workflow cannot, citing the issue and any delivery. A
  live owner closes its own item; if you cannot write state, ask a Concord session.
- File a planning follow-up once for an actionable defect outside approved scope. It
  goes to the backlog, does not block current work, authorizes no repair, and
  joins a milestone only when the operator places it. Routine coordination needs no ticket.

## Continuing work

Continue an agreed task while a permitted next action exists and no operator
decision, permission, credential or action is required. Do not end a turn to
report progress. Context size alone does not justify a stop, handoff or restart;
preserve work as it proceeds, through commits, checkpoints, reports and logs.

A summary or todo list carries no authority, approval, law, workflow position or
evidence. List only actions left to the agreed end state, including merge,
deployment and cleanup, not workflow steps. After compaction or a restart,
first rewrite the list from durable records.

A wait is not a stop. Delegate an external check that must finish first and act on
its result in the same pass. A passed check is not a decision point.

Before calling an operation unavailable, check each declared route to it; one
failed lookup or a partial catalog does not prove absence. A refusal stops only
the refused route; follow any admitted recovery action. When it reports
`effect_state: none`, you may correct and resend within unchanged authority and
approved scope, whatever its `recovery_action`; this replaces no required
approval. If an effect is possible or unknown, reconcile it before resending or
reporting none; a later no-effect refusal does not clear that doubt. Never repeat an identical
refused request, or change arguments, split operations, retry or open a fresh
attempt to evade a refusal, denial or authority boundary or simulate a
restart. A rejected operator decision stays rejected. Create no second policy,
mutation route, approval record or evidence path.

With no admitted recovery, report the failed action, effect state, why it is
outside your authority and the exact operator action needed, or the maintainer
follow-up when no operator action can help; continue other admitted work. Suggest a
restart only when evidence shows a reload is required.
