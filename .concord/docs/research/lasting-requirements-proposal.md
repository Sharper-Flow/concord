# Candidate reservation wording and initial lasting requirements

Research proposal. The operator chose the model: explicit reservations,
current design by default, and verified expiry for temporary design.
The exact reservation wording and initial list below are separate decisions.
Neither is in force. This proposal does not select a folder layout or
authorize changing existing law, approval gates, code, or production data.

## First decision: the reservation rule

> Only the operator may approve adding, changing, or retiring a lasting
> requirement. The operator must approve the exact wording of the addition,
> amendment, or retirement before it is implemented. The existing approval
> classes and operator-only decisions still apply, whether or not the change
> involves a lasting requirement.

This adds a narrow trigger: a change to a listed lasting requirement would
need approval even if its effect would otherwise be agent-owned. In particular,
[CD-0243 D3](../../law/decisions/CD-0243-four-roles-and-six-operator-approval-classes.md#d3-decisions-outside-those-classes-belong-to-agents)
would no longer let an agent retire a listed requirement on its own. The
exemption and existing checks still apply to ordinary Concord design.
This does not reserve an implementation that continues to satisfy a requirement.
[CD-0243 D2](../../law/decisions/CD-0243-four-roles-and-six-operator-approval-classes.md#d2-the-operator-approves-six-classes-of-decision)
already requires exact wording when changing what needs operator approval.

## Second decision: exact initial list

| Candidate text | Operator-originated evidence | What would newly need approval |
|---|---|---|
| A person or agent picking up a Concord change cold can tell what must be true, who decided it, what is still open, and what proves it. | The operator approved the wording in the [Concord North Star](../product-vision.md#north-star): “anyone, person or agent, can pick up a change cold and know what must be true, who decided it, what is still open and what proves it, at the lowest cost per accepted change.” [CD-0242](../../law/decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md) separately records that the operator required fresh-session recovery without full workflow history. | Deliberately removing access to one of these facts as an internal simplification, if no existing approval class otherwise applies. Changing the records or recovery mechanism while preserving pickup does not trigger this rule. |
| An agent reading a Concord rule can tell who may change it and whether it is a lasting requirement, current design, or temporary design. | The operator's request to distinguish forever requirements from for-now requirements, and subsequent selection of the authority model, are retained in the item evidence. The [research report](rule-permanence.md) states the selected distinction without adopting a mechanism. | Removing the distinction from the agent's available context, even when framed as reducing prompt or record size. Moving or abbreviating the presentation while keeping the answer clear does not trigger this rule. |
| Concord must not let slop or dead code go unnoticed or continue to exist. | [Concord priorities](../../law/constitution/priorities.md#constraints) says “Must not change, even where it slows agents down” and quotes “Not allowing slop or dead code to continue existing or go unnoticed”. [R1](../../law/constitution/priorities.md#appendix-a-conflict-rules-approved-by-the-operator-2026-10-16) separately records how the operator divides cleanup caused by the current change from other cleanup. | Changing the obligation so known dead code or slop can be left indefinitely. Changing checks, triage, or cleanup methods while preserving detection and removal does not trigger this rule. This does not require every change to fix unrelated problems. |

The list does not make a particular cost target, review method, store,
workflow, test count, product integration, or file location permanent.
The design must still carry the named protections and proof that they work.

## Existing decisions this proposal does not displace

These are current decision gates, not extra entries on the lasting list. Keep
them unless a later authorized change names and amends the gate explicitly.
For a one-time gate, keep it where it still applies; do not reopen a completed
cutover or create a new ritual.

- **Keep** — release activation and destructive workflow cutover:
  [CD-0218 D5](../../law/decisions/CD-0218-the-live-workflow-catalog-retains-its-execution-types.md#d5-cutover-is-an-operator-owned-boundary)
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

- **One installation per host, OpenCode as host, no team server.** The
  [operator's vision](../product-vision.md#purpose) names a one-machine
  OpenCode solution, and [CD-0006 D8](../../law/decisions/CD-0006-concord-root-product-policy.md#d8-one-installation-per-host-is-permanent-scope)
  calls one installation per host “permanent scope”. The refactor opens these
  choices for evaluation; it did not approve a change to the current operating
  envelope. Do not re-reserve the particular host or installation count without
  a direct decision about what remains lasting.
- **Keeping or dropping full event history.** The operator accepted losing it
  in a specific design. The proposed cold-pickup rule preserves the outcome,
  not a requirement to keep or to discard any particular storage model.
- **Independent challenge, authenticated decisions, evidence binding and safe
  retries.** These are current protections. The evidence reviewed supports
  preserving them through the redesign, not placing each under a new lasting
  reservation based on an approved contract or a description of a mechanism.
  Current review, security and other applicable approval requirements still bind.
- **SQLite, Linear's integration, specific roles, path names, and current
  release evidence machinery.** Choosing or relying on a mechanism does not
  reserve it. Naming a different mechanism does not retire its safeguards.

[Agentic Atlas on operator checkpoints](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/patterns/operator-checkpoints.md)
supports placing explicit operator decisions at their consequential boundary;
[rule lifecycle](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/syntheses/rule-lifecycle.md)
supports testing whether a reader acts on a rule after loading it. Neither
selects Concord's exact reservations. If the evidence or operator's intent
supports a narrower list, keep the omitted rule as current design and retain
any independent approval or protection that still applies.
