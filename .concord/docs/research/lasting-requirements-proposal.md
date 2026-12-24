# Approved reservation wording and initial lasting requirements

The operator chose the model and approved the exact reservation wording below
for Concord's own rules. When the coordinator named cost, single-machine
operation, and OpenCode as omissions, the operator agreed to include them.
That response did not approve exact wording. The operator later approved the
five exact entries below as lasting for Concord's own Product rules.
[Priorities](../../law/constitution/priorities.md#lasting-requirements-and-current-design)
now holds the approved text as law. Applying the model to another Product needs
its own decision.
This research does not choose a folder or authorize changes to law, approval
gates, code, or production data.

## First decision: the reservation rule

> For Concord's own Product rules, a lasting requirement is an outcome or
> protection whose exact wording the operator has explicitly approved as lasting.
> Every other rule is current design, temporary if it names an end condition.
> Neither a rule's wording or location nor past approval of a change makes it
> lasting.
>
> An agent must obtain the operator's approval of the exact text to add, amend,
> or retire a lasting requirement before implementation. A change that stops
> meeting a lasting requirement must amend or retire it with or before that
> change. An agent may change how Concord meets a lasting requirement without
> this approval.
>
> This reservation is additional to the six approval classes and takes
> precedence over Concord's deletion exemption and the six-classes-only rule
> for law changes, solely for additions, amendments, and retirements of lasting
> requirements. Other approvals, operator-only gates, stated operator preferences,
> and tool refusals keep their current force and limits.

This adds a narrow trigger: a change to a listed lasting requirement would
need approval even if its effect would otherwise be agent-owned. In particular,
[CD-0243 D3](../../law/decisions/CD-0243-four-roles-and-six-operator-approval-classes.md#d3-decisions-outside-those-classes-belong-to-agents)
would no longer let an agent retire a listed requirement on its own. The
exemption and existing checks still apply to ordinary Concord design. Enactment
would reconcile CD-0243 D3 and D4,
[CD-0230 D4](../../law/decisions/CD-0230-the-conflict-rules-are-one-checked-table-and-an-agent-changes-law-that-is-not-serious.md)
and [P12](../../law/constitution/priorities.md#appendix-a-conflict-rules-approved-by-the-operator-2026-10-16)
in one coherent change. [CD-0243 D2](../../law/decisions/CD-0243-four-roles-and-six-operator-approval-classes.md#d2-the-operator-approves-six-classes-of-decision)
already requires exact wording when changing what needs operator approval.

## Initial list: approved exact wording

| Approved text | Operator-originated evidence | What would newly need approval |
|---|---|---|
| A person or agent picking up a change managed by Concord can tell, without the prior session, what must be true, who decided it, what is still open, and what proves it. Concord pursues the lowest cost per accepted change that still meets this outcome and its protections; an increase in cost on its own does not breach the requirement. | The operator approved the wording in the [Concord North Star](../product-vision.md#north-star): “anyone, person or agent, can pick up a change cold and know what must be true, who decided it, what is still open and what proves it, at the lowest cost per accepted change.” The cost objective is included as an obligation to pursue, not a cost ceiling. [CD-0242](../../law/decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md) separately records that the operator required fresh-session recovery without full workflow history. | An agent could no longer use Concord's deletion exemption to remove this pickup outcome. Product-vision changes already require approval. The exemption could not be used to drop the cost objective either. This sets no numeric cap and reserves no recovery mechanism. |
| An agent reading a Concord rule can tell who may change it, whether it is a lasting requirement, current design, or temporary design, and what outcome or protection a change must preserve when that could be confused with how Concord provides it. | The operator's request to distinguish forever requirements from for-now requirements, and subsequent selection of the authority model, are retained in the item evidence. The [approved design wording](spec-change-care-pilot-result.md#approved-presentation-wording) separates what a change must preserve from the means when a reader could confuse them. | Removing either distinction from the agent's available context, even when framed as reducing prompt or record size. Moving or abbreviating the presentation while keeping the answer clear does not trigger this reservation. |
| Concord's own development must find and remove slop and dead code: in the same change for bloat that change introduced, and through follow-up to closure for unrelated cleanup. | Before enactment, [Concord priorities](../../law/constitution/priorities.md#constraints) quoted “Not allowing slop or dead code to continue existing or go unnoticed”; its surrounding text, not the quotation, said the constraint must not change. [R1](../../law/constitution/priorities.md#appendix-a-conflict-rules-approved-by-the-operator-2026-10-16) records the operator's words: “if the bloat was made by the fix then remove, otherwise create a follow up tech debt item”. | Dropping detection or allowing known slop or dead code to remain indefinitely, even as an internal policy change. The text preserves the follow-up route; methods can change without this approval. |
| Concord can coordinate agent-led software development on one machine without requiring a second machine to run Concord. | The [operator's vision](../product-vision.md#purpose) quotes “a single machine solution using Opencode to coordinate agent led code development of software products.” [CD-0006 D8](../../law/decisions/CD-0006-concord-root-product-policy.md#d8-one-installation-per-host-is-permanent-scope) separately limits the current operating envelope. | An agent could no longer use the deletion exemption to remove single-machine operation, even if the proposal does not otherwise trigger product-direction approval. This does not ban external planning or model services or change the current installation limit. |
| Concord supports coordinating agent-led software development through OpenCode. | The [same operator statement](../product-vision.md#purpose) names “using Opencode”. | An agent could no longer use the deletion exemption to drop OpenCode support, even if the proposal does not otherwise trigger product-direction approval. This does not reserve the current adapter, invocation protocol or how OpenCode integration is implemented. |

The list does not make a numeric cost target, review method, store,
workflow, test count, file layout, or specific adapter implementation permanent.
The design must still carry the named protections and proof that they work.

## Existing decisions this proposal does not displace

These are current decision gates, not extra entries on the lasting list. Keep
them unless a later authorized change names and amends the gate explicitly.
For a one-time gate, keep it where it still applies; do not reopen a completed
cutover or create a new ritual.

- **Keep** — changing the approval boundary requires the operator's approval of
  its exact wording, including changing that requirement itself: CD-0243 D2 and
  D4. This remains an independent gate, not a duplicate list entry.
- **Keep** — release activation under
  [CD-0243 D7](../../law/decisions/CD-0243-four-roles-and-six-operator-approval-classes.md#d7-the-remaining-owners-use-the-same-approval-boundary)
  and destructive workflow cutover under [CD-0218 D5](../../law/decisions/CD-0218-the-live-workflow-catalog-retains-its-execution-types.md#d5-cutover-is-an-operator-owned-boundary)
  and [CD-0242 D13](../../law/decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d13-the-cutover-is-one-documented-migration-with-a-verified-snapshot).
- **Keep** — opting a Project into or out of Concord repository mode:
  [CD-0255 D1](../../law/decisions/CD-0255-per-project-repository-mode.md#d1-each-project-carries-an-explicit-repository-mode).
- **Keep** — choosing a non-Linear planning destination for removal:
  [CD-0142 D3](../../law/decisions/CD-0142-operator-directed-execution-removal.md),
  retained by [CD-0243 D7](../../law/decisions/CD-0243-four-roles-and-six-operator-approval-classes.md#d7-the-remaining-owners-use-the-same-approval-boundary).
- **Keep** — making an exact-source exception when verification is unavailable:
  [CD-0040 D9](../../law/decisions/CD-0040-verifiable-external-observations.md),
  also retained by CD-0243 D7.
- **Keep** — approvals under all applicable classes, existing operator-only
  gate waivers, and the force of stated operator preferences:
  [CD-0243 D2–D4](../../law/decisions/CD-0243-four-roles-and-six-operator-approval-classes.md).
  Do not convert a preference into lasting Product law by implication.

This is a list of gates identified in the research's scope, not proof that a
migration has covered every source or runtime gate. Before enactment, trace
the affected authority and implementation routes; stop on an unmapped
existing gate. Omission is not approval to drop it.

## Not proposed as lasting

- **The one-installation-per-host limit, the no-team-server rule, or a fixed
  OpenCode integration.** The proposed one-machine capability and OpenCode
  support do not re-enact every detail of the operating envelope in [CD-0006 D8](../../law/decisions/CD-0006-concord-root-product-policy.md#d8-one-installation-per-host-is-permanent-scope).
  The existing envelope still binds. Agents may propose support for additional
  machines or other hosts without giving up either capability; product-direction
  changes still need their ordinary approval.
- **Keeping or dropping full event history.** The operator accepted losing it
  in a specific design. The proposed cold-pickup rule preserves the outcome,
  not a requirement to keep or to discard any particular storage model.
- **Independent challenge, authenticated decisions, evidence binding and safe
  retries.** These are current protections. The evidence reviewed supports
  preserving them through the redesign, not placing each under a new lasting
  reservation based on an approved contract or a description of a mechanism.
  Current review, security and other applicable approval requirements still bind.
- **SQLite, Linear's integration, OpenCode adapter internals, specific roles, path names, and current
  release evidence machinery.** Choosing or relying on a mechanism does not
  reserve it. Naming a different mechanism does not retire its safeguards.

[Agentic Atlas on operator checkpoints](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/patterns/operator-checkpoints.md)
supports placing explicit operator decisions at their consequential boundary;
[rule lifecycle](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/syntheses/rule-lifecycle.md)
supports testing whether a reader acts on a rule after loading it. Neither
selects Concord's exact reservations. If the evidence or operator's intent
supports a narrower list, keep the omitted rule as current design and retain
any independent approval or protection that still applies.
