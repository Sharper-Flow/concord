# How much care does a spec change need?

Research proposal. This does not amend the operator-approved
[reservation wording](lasting-requirements-proposal.md#first-decision-the-reservation-rule).
This distinction describes what a rule says, not who may change it. An
observable promise can be lasting if the operator expressly reserves it, or
current design otherwise. Current design is temporary if it names an end
condition. Existing approval rules still apply.

## Decision to propose

> A rule in Concord's own Product law separates committed behavior from
> implementation where it contains both. Committed behavior is an observable
> promise to a named consumer or a protection an
> operator, workflow, or data owner relies on. Implementation is how Concord
> provides it.
>
> An agent changing committed behavior identifies who relies on it and updates
> affected consumers and their proof, following every applicable compatibility
> and cutover rule. An agent changing only implementation preserves the
> committed behavior.
>
> This distinction changes the care a change needs, not who approves it. It is
> separate from whether a rule is lasting, current, or temporary. Both kinds
> of change stay within assigned scope and keep all existing approvals, checks,
> evidence, independent review, and safety rules.

The distinction is useful only if a reader can name what would break. Presence, call count, and a test
that checks an internal shape are not proof that a promise exists. A published
wire shape can be committed behavior even if it looks like an implementation
detail. A specification may have both kinds, even in one paragraph. Split the
claims, not necessarily the files. Do not invent an empty section to satisfy a
template.

“Updates affected consumers” applies to a changed promise, not to every
caller of an unchanged interface. Reconcile owned consumers and their proof
with the change where they can move together. If consumers cannot move
together, follow existing compatibility and cutover duties. The distinction
creates no new support window for old clients, and it does not narrow the
[new-law-ID rule](../../law/decisions/CD-0036-breaking-law-cutovers.md#d2-amendment-and-replacement).
Review alone does not substitute for required evidence.

## Alternatives compared

| Option | What the reader can tell | Cost and failure mode |
|---|---|---|
| **Committed behavior and implementation, separate from lasting status** | A named consumer or protection determines change care. A reader still sees separate lasting/default/timing information. | Two simple prompts: “who relies on this?” and “what test shows it?” A mixed clause needs splitting. Mislabeling a public promise as internal would hide migration work. |
| Numbered care scale, separate from approval | For example, 0 is local replacement, 1 needs consumer coordination, 2 needs a cutover or protected state. None automatically requires approval. | A number loses the reason and still needs a named consumer and route. A single rule can be local under one replacement and a multi-release cutover under another; fixed thresholds misclassify it or shift regrading onto reviewers. |
| Split only lasting requirements from implementation | The reader can see whether the operator reserved a rule. Ordinary planning can still discover dependent consumers. | A published interface, a safe recovery promise, and a private data layout all look alike until the agent separately investigates. The category supplies no earlier signal to distinguish changing the promise from changing its implementation. |

The named split is preferable if it makes needed work visible without
introducing a new gate. A number is useful only if a real workflow needs a
checked ordering and readers can consistently infer the correct care from the
same evidence; the examples below do not establish such a use. Keep a binary
read if ordinary change context already makes behavior and consumers equally
clear without extra classification.

## Real-clause desk check

Trace ten targeted clauses from the current corpus, not random cases or
independent agent trials. For each, identify the dependency and what a
replacement would need to preserve or migrate. The examples test the wording's
ability to explain change care. They do not show the proposed labels improve
agent behavior. These classifications do not determine approval; current
law and approval gates still apply.

| Current clause | Evidence of dependence | What would change with a replacement |
|---|---|---|
| [Result envelope §1](../../law/specs/agent-result-envelope.md#1-decision): exactly one typed outcome | The [envelope validator](../../../internal/agentcontract/envelope.go#L165-L327) branches on outcome and [round-trip tests](../../../internal/agentcontract/envelope_test.go#L15-L54) use both branches. | **Committed:** callers distinguish success from error without interpreting prose. Changing the wire vocabulary means updating consumers and fixtures; rewriting the Go validator alone does not. |
| [Result envelope §2](../../law/specs/agent-result-envelope.md#2-universal-fields): explicit cursor, even when null | The [runtime supplies it](../../../internal/agent/runtime.go#L930-L940); the [adapter fixture](../../../adapter/opencode/envelope_operation.test.ts#L25-L32) represents completion as null. No dedicated missing-field proof was found in this pass. | **Committed:** pagination readers distinguish a complete page from a continuation. Changing the field shape calls for migration; changing how the store cursor reaches the envelope does not. |
| [Result envelope §4](../../law/specs/agent-result-envelope.md#4-effect-uncertainty): possible effects reconcile before retry | The [adapter reads back state](../../../adapter/opencode/concord.ts#L835-L854); its [test](../../../adapter/opencode/concord.test.ts#L664-L704) exercises the typed uncertain result. | **Committed protection:** preserve the stop before repeating a possible effect. A different readback mechanism is changeable; show the retry remains safe. Do not infer approval to weaken a protection. |
| [Result envelope §5.1](../../law/specs/agent-result-envelope.md#51-contract-request-validation-guidance): effective schema and actionable refusal | The [guidance code](../../../internal/payloadschema/guidance.go#L201-L242) validates examples. The [request recovery test](../../../internal/agent/workflow_request_recovery_test.go#L15-L112) covers actionable diagnostics and unchanged authority, not every branch/example combination. | **Mixed:** preserve valid guidance and unchanged admission; the renderer or generator is implementation. A different source arrangement must not create a second authority or let examples drift. |
| [CD-0036 D1](../../law/decisions/CD-0036-breaking-law-cutovers.md#d1-law-revision-identity): contract law IDs without stored freshness hashes | [Retirement test](../../../internal/store/workflow_pin_retirement_test.go#L12-L28) checks the internal absence of pin storage; it does not prove consumer dependence on a column's absence. | **Mixed:** law IDs are a contract reference, and changing their public meaning would change the consumer contract. Absence of the particular persisted hash storage is implementation; a redesign must still preserve D3's separate behavior. |
| [CD-0036 D3](../../law/decisions/CD-0036-breaking-law-cutovers.md#d3-later-law-changes-reconcile-through-git): unrelated law edits do not invalidate approved work | [Action-survival test](../../../internal/store/workflow_pin_retirement_test.go#L31-L70) exercises a review action across amendment, deletion, and unrelated registry edit. | **Committed:** an active contract does not fail solely because law freshness changed. Preserving that result leaves the reconciliation implementation open. Removing it affects in-flight work and requires a scoped transition and proof. |
| [CD-0242 D2](../../law/decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d2-the-store-keeps-current-state-and-finite-snapshots-not-history): current rows instead of event log | [Fresh-store test](../../../internal/store/event_log_retirement_test.go#L10-L60) checks old representation is absent, current writes work, and unguarded writes fail. | **Implementation:** current rows versus event log is not itself the consumer outcome. The replacement must still support safe writes and recovery. A production-data migration has its ordinary safeguards and approvals, not a new “implementation” exemption. |
| [CD-0242 D2](../../law/decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d2-the-store-keeps-current-state-and-finite-snapshots-not-history): retain verified and recovery-needed snapshots during cleanup | The decision's [verification section](../../law/decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#verification) names newest-snapshot and in-flight recovery exclusions. | **Committed protection:** unfinished recovery must not lose its usable snapshot. Selection/retention implementation can change while preserving the protection and applicable data-safety rules. A condition on an individual snapshot is not a date that ends the rule. |
| [CD-0255 D1](../../law/decisions/CD-0255-per-project-repository-mode.md#d1-each-project-carries-an-explicit-repository-mode): repository opt-in changes only at the operator's direction | The [repository-mode test](../../../internal/store/project_repository_mode_test.go#L8-L61) exercises the explicit transition, receipts, and refusals. | **Committed behavior plus existing authority:** changing storage need not change the operator-only action. It is still operator-only independently of whether any requirement is newly reserved. |
| [CD-0042 D1/D6](../../law/decisions/CD-0042-pre-go-live-single-path.md): pre-go-live exception ends on an accepted go-live decision | The [digest-refusal regression](../../../cmd/concord/digest_before_store_regression_test.go#L12-L38) exercises one refusal, not whether the go-live trigger has occurred. | **Temporary design:** the compatibility posture affects clients while the rule applies. Verify the operator's go-live condition, not just a release number. No trigger occurrence is established by this desk check. |

The first four rows live in one spec. Its wire promise, safety outcome, and
generator can have different change care without creating four approval
tiers. The storage pair provides the same contrast: the absence of event
tables is a shape check; unfinished recovery is a consumer protection.
The mode gate and pre-go-live rule cannot be represented as mere higher
numbers without losing why they matter. A scale could carry independent
notes for those facts, but the notes—not the number—would tell the agent
what to do.

## What the blind trial can answer

The [frozen CON-2104 setup](rule-permanence-trial/README.md) compares rule
authority presentation only. It does not tag committed behavior or test how
agents move its consumers. Keep the frozen commit unchanged so that comparison
does not mix separate questions. Test this distinction independently before any
bulk migration; include a stable interface with a private redesign, a changed
interface with a consumer, and a protection carried by ordinary current design.

[Agentic Atlas on rule text and enforcement](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/syntheses/rule-text-and-enforcement.md)
distinguishes stating a rule from enforcing it.
The [lifecycle pattern](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/patterns/agentic-development-lifecycle.md#nouns-and-authority)
separates decisions and rules from designs and work records. Neither source
establishes numbered stickiness or this split. Reverse the choice if readers
reliably identify downstream changes without the distinction, or if the
distinction induces unnecessary approvals or coordination.
