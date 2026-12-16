---
{
  "id": "CD-0230",
  "title": "Each conflict rule names its mechanism, and law changes follow the operator's approval boundary",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "product-root:concord",
  "applies_to_domain_ids": [],
  "law_relations": [
    {
      "kind": "refines",
      "target_id": "CD-0006"
    },
    {
      "kind": "refines",
      "target_id": "CD-0013"
    },
    {
      "kind": "refines",
      "target_id": "CD-0036"
    },
    {
      "kind": "refines",
      "target_id": "CD-0159"
    },
    {
      "kind": "refines",
      "target_id": "CD-0218"
    },
    {
      "kind": "refines",
      "target_id": "CD-0222"
    }
  ],
  "product_wide_rationale": "It carries the priorities.md Appendix A conflict rules and the authority to change Product law, which bind every child Domain and every law record, so no single child Domain can own it."
}
---
# CD-0230: Each conflict rule names its mechanism, and law changes follow the operator's approval boundary

- **Status:** Accepted
- **Date:** 2026-10-17
- **Scope:** How Concord applies the conflict rules of `priorities.md` Appendix A:
  the mechanism that enforces each rule, the record of each application, law-change authority under R3 and P12, the
  operator approval classes, and the follow-up ledger
- **Implements:** [`product-vision.md`](../../docs/product-vision.md) goal F for the conflict rules in
  [`priorities.md`](../constitution/priorities.md) Appendix A, and goal E's measure that follow-up items get closed
- **Preserves:** CD-0159 D1, D3, D6, and D7, the authority tier and its checks;
  the ban on a silent scope cut and a substituted outcome in CD-0006 and
  [CD-0012](CD-0012-bind-stated-goals-to-delivered-outcomes.md); CD-0036's law
  identity, amendment/replacement and Git reconciliation rules;
  [CD-0122](CD-0122-concord-workflow-scope-and-defect-repair.md), work outside
  the workflow; [CD-0213](CD-0213-linear-mcp-is-the-only-planning-authority.md),
  Linear as the only planning authority
- **Approval:** The Snowball coordinator approved this record on 2026-10-17
  under the operator's delegation. The record is serious under P12 because it
  affects more than one Domain.

## Context

Appendix A of `priorities.md` is accepted constitutional law. It gives a rule for
each pair of goals (A1) and for each conflict situation (A2).
Goal F asks that the rules become "a mechanism inside Concord, not prose", so
the operator's spot checks can show that agents follow them.

Today the rules exist only as text in `priorities.md` and in coordinator
instructions. No record shows which rule settled a conflict. Accepted records
still require operator approval for every law change: CD-0006 D5 ("Human
approval is always required to enact law changes or governed scope cuts"),
CD-0159 D4 ("Human approval remains required to enact a law change"),
CD-0222 D1 ("it carries an operator-approved mandate"), and CD-0218 D1
("Product-law changes require the existing operator-approved Git law route"). CD-0006 D10, CD-0013 D9, and CD-0222 D4 and D5 bound each law change
by an operator-approved spec mandate. Rule R3 says instead: "change the law or
if serious than consult the user", and P12 defines serious.

## Decision

### D1. Appendix A is the only copy of the rules

The rule text lives only in `priorities.md` Appendix A. No contract table,
generated catalog, or content-hash tie copies it. This record's Verification
names each rule's enforcing mechanism or its gap.

### D2. Each rule names how it is enforced

A rule's mechanism kind is one of five: a programmed check that refuses or
reports; a review that records the rule it applied; a coordinator decision
that a tool records; an operator boundary where the operator approves or
accepts; or a gap. Each rule uses the cheapest kind that upholds it (Appendix
A P3). A prose instruction alone is not a mechanism.

A gap names, in this record's Verification, the follow-up item that will
build its mechanism.

For S, P10, A2 row 9 and P8:

Use recorded independent review for the data-loss and quality-cost conflict
rules. Before risking permanent loss, the agent records what may be lost and
the verified recovery route, or its absence. Where existing approval rules
require consent, the operator must approve that specific loss after receiving
the explanation; general task approval is insufficient. Before building an
operator-requested behavior the agent judges unnecessarily complex, the agent
records its quality-cost explanation once, with evidence, and honors the
operator's decision. Review cites the source records and checks that the
explanation, and any required approval, preceded execution. Missing, late or
unverifiable evidence leaves compliance unproved. No new approval class or
automatic execution gate is added. Existing consent and safety gates remain.
Review may detect a violation only after the action, and Concord cannot
intercept external tools it does not mediate.

For A2 row 5:

Review repairs in-scope findings in its own pass and verifies the repairs
(CD-0242 D5); the rest become D6 follow-up items. A high or medium problem is a
Review finding of severity `P0`, `P1` (high) or `P2` (medium); `P3` is low.
Every change keeps CD-0242 D5's reviewed-step rule: a Review that leaves an
open in-scope blocking finding records neither a pass nor a fixed result, so
its reviewed step stays open, and the final review stays open until a clean
pass. No size-specific severity gate applies. The
coordinator ends the loop. No review count, ledger or separate final evaluator
is added.

### D3. Applying a rule leaves a record

When an agent, the coordinator, or the operator settles a conflict, the work
record names the rule ID and the outcome. The operator's
spot checks read these records. No dedicated store record carries a
settlement: Review records it as a finding, and other settlements name the rule
in the existing work record or pull request.

A conflict between a law's letter and its stated intent is a law conflict. The
agent raises it under R3 and does not apply the letter silently.

### D4. Law changes follow the operator's approval boundary

An agent changes a law and records why. Operator approval applies only when
the change falls within a class defined by
[CD-0243 D2](CD-0243-four-roles-and-six-operator-approval-classes.md#d2-the-operator-approves-six-classes-of-decision).
Seriousness, Domain count, and crucial size do not independently require
approval. The P12 Domain test counts the child Domains of the laws a change
adds, modifies, or removes, not its footprint record. Adding, removing, or reclassifying an operator approval always
requires the operator's approval of its exact wording.

Law changes and law mandates require operator approval only under CD-0243 D2.
An agent-owned change carries the agent's recorded reason.

A law revision enacted without the operator's
approval gives the record the `derived` tier, whatever tier it held before,
including a default tier from the closed D5 cohort.

Independent review checks the reason in the work record and pull request, the
authored authority tier, and the published law delta. Concord completion runs
no law-attribution or enactment gate and stores no law-change reason, removal
list or before-state. These duties do not depend on a separate contract payload.

A governed scope cut is not a law change. It follows D5 and CD-0243 D3's
Concord deletion exemption, and is never silent. Within assigned work on
Concord, retiring Concord's own law, unwanted mechanisms and systems, and tests
of retired behavior needs no per-deletion product-direction, UI/UX or governed-scope-cut approval.
CD-0243 D3 owns the exemption's delivery duties, exclusions and retained gates.

An agent corrects a factual documentation error inside its work item without an operator prompt when the correction changes neither intended behavior nor an operator decision, and such a correction is not a law change under P12 ([CD-0242 D10](CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d10-knowledge-is-an-input-and-a-law-edit-changes-only-what-it-changes)).

### D5. The operator approves only at the operator's boundaries

The six classes and their boundaries are defined by CD-0243 D2: product
direction, UI/UX, production application data, security, increased spending,
and legal obligations. Every applicable class counts. Decisions outside them
belong to agents under CD-0243 D3.

The UI/UX class includes approval of a development preview of the final candidate before it is pushed to a shared remote or merged ([CD-0242 D9](CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d9-verification-owns-proof-completion-records-delivery)).

The agent asks the operator directly, with its recommendation and material
risks. The release train engineer (RTE) coordinates dependencies; it does not decide operator choices.
An advisor supplies a second opinion, not operator approval. A spawned review
subagent counts as external review, with required checks and evidence intact.

CD-0243 D5 governs recovery and permanent loss. The operator may explicitly
approve explained irreversible loss without a verified recovery route.
Customer-data loss remains reserved. Lack of recovery outside the classes is
not a separate approval requirement or absolute veto. An implementation gap
does not authorize bypassing a current tool gate (CD-0243 D6).

### D6. Follow-up items form a checkable ledger

A follow-up item that a rule creates is a Linear issue linking the change that
raised it. The D3 settlement record names the rule and the follow-up item.
Together these links form the ledger: a reader can find each follow-up from the
raising change and check whether it closed, as goal E requires. Review checks
the links where follow-ups are filed. The ledger uses no label, saved Linear
view, store record or programmed check: CD-0213 keeps planning facts in Linear,
and the D3 record already names the rule.

## Alternatives considered

- Keep the rules as prose and rely on review. Goal F rules this out.
- Keep a machine-readable copy of the rules, checked against `priorities.md`
  by content hash. The copy cost a CI round on every `priorities.md` edit and
  its generation counter collided across changes, while review still decided
  whether a rule was applied.
- Require approval based on seriousness or Domain count alone. CD-0243 D2
  reserves approval for six classes, including changes to that boundary.
- Keep the follow-up ledger in the store. CD-0213 keeps planning facts in
  Linear, and D3 records the rule and follow-up in the settlement.

## Consequences

A law change outside the six classes needs no operator turn. An agent records
its reason and review checks the applicable approval classes.

A record the operator legislated becomes `derived` when an agent revises it
without operator approval, so its standing shows who last enacted it.

Current tool refusals still follow their admitted recovery routes until aligned.

## Verification

Complete rule enforcement is not implemented. R3, P12 and A2 row 3 use D4's
recorded reason, authored tier and independent review. The store does not
verify their enactment at completion.
`internal/agent.TestWorkflowUnclassifiedLawChangeAdmission` proves current
law-modification admission through public dispatch, not publication or the
substance of a reason. Review owns the consequence-class and reason judgments.
That admission check does not detect code that contradicts current law without a law edit;
review and goal A's spot checks own that detection.
Work outside the workflow has no Concord workflow authority or evidence under
CD-0122 D1. Its pull request's independent review and required CI carry D4's
judgments.

P5 uses the existing operator boundary: the agent asks the operator directly
when the choice falls within a CD-0243 D2 class. Whether a class applies
remains a review judgment.

U and A2 row 7 use the existing operator boundary. The agent asks the operator
directly for preview and early visual-design approval under CD-0242 D9 and
records the answer in the existing work record. They do not prove approval of a final
preview or mockup, renewed approval of a changed experience, or interception of
a Git push or merge.

S, P10, A2 row 9 and P8 use D2's recorded-review method.
The reviewed step's `record_review` attempt carries the applied-rule claims in
its note and links the review result.
`internal/store.TestWorkflowReviewAttemptTuple` refuses an attempt without its
result, reviewer, commit or link. No test proves that the carrier retains exact
claim text, evidence references or source ordering, or that the context
supplied to the reviewer is current and untampered. Carrier tests never prove
the judgment that an explanation is adequate or consent informed.
`scripts/testdata/conflict-review-cases.md` supplies safe positive and
negative cases for independent application of the method, including late or
unverifiable evidence, informed approval without recovery, and an operator's
quality-cost decision. The delivery's recorded independent review supplies
that application evidence; shipping the instruction alone does not.
Missing source or ordering proof remains unproved, never compliant by default.

P1, P2 and P3 use D2's recorded-review method.
The same `record_review` carrier holds P1/P2/P3 claims; no test protects their
inputs.
`scripts/testdata/conflict-review-law-cases.md` supplies ownership, retirement
order, cheapest-means, and missing-evidence cases for independent application of
the existing method.
Review judges the law's behavior owner rather than a declared home name, and
whether the chosen means catches the relevant violation rather than merely
resolving an anchor. For P2, review checks that the merged change retires the
requirement itself, not only its wording or location, and that no merged state
removes code a current law still requires; a law retirement in the same change
complies, as
[CD-0042 D3](CD-0042-pre-go-live-single-path.md#d3-superseded-development-paths-are-deleted)
expects. P3 permits adequate guidance for an ordinary law; D2's ban
on prose-only mechanisms governs the conflict rules. The cases' source
labels are fictional inputs, not real operation receipts. Carrier tests do not
prove those judgments.
The delivery's recorded independent review supplies the application evidence;
the method adds no runtime gate or ad-hoc-route enforcement.

P7, P9 and P11 use D2's recorded-review method.
The same `record_review` carrier holds P7/P9/P11 claims; no test protects their
inputs.
`scripts/testdata/conflict-review-parts-cases.md` supplies first- and
second-occurrence, prose-versus-tool, shared-part repair, out-of-scope part fix
and operator-request cases for independent application of the existing method.
Review judges occurrence from recorded source and planning evidence, not the
author's claim; a missing search or scope assessment leaves the outcome unproved.
Carrier tests do not prove those judgments; the delivery's recorded independent
review supplies the application evidence.
No repetition counter, part registry or automatic tool builder is added.

P4 and P6 use D2's recorded-review method.
The same `record_review` carrier holds P4/P6 claims; no test protects their
inputs.
`scripts/testdata/conflict-review-architecture-cases.md` supplies kept, crossed
and moved Domain boundaries, forced duplication, and parameterized, copied and
special-cased shared-part variant cases for independent application of the
existing method. Review judges a boundary move against a recorded architect
step, and a variant's fit against analysis of the shared part, not the author's
claim; missing records leave the outcome unproved. Carrier tests do not prove
those judgments; the delivery's recorded independent review supplies the
application evidence. Review also checks A2 row 4's architect decision for a
boundary move and P12's applicable approval; shared stages alone do not prove
that handling.

R1 and A2 row 1 use D2's recorded-review method.
The same `record_review` carrier holds R1/A2-1 claims; no test protects their
inputs.
`scripts/testdata/conflict-review-bloat-cases.md` supplies removed and retained
fix-made bloat, older bloat with and without a follow-up item, older bloat removed
outside the change's scope, and unknown-origin cases for independent application
of the existing method. Review judges whether the fix made the bloat against the
change's recorded base, not the author's claim. When a follow-up item covers the
bloat, missing base evidence leaves the outcome unproved; bloat shipped without
one violates R1 whatever its origin. Carrier tests do not prove those judgments; the delivery's
recorded independent review supplies the application evidence.

A2 row 5 uses CD-0242 D5's reviewed-step rule.
`internal/store.TestWorkflowReviewAttemptTuple` refuses a reviewed attempt
without a `pass` or `fixed` result, reviewer, commit or link.
`internal/agent.TestSpineCurrentReviewCorrectionAdmission` proves a fixed final
review keeps completion refused until a later clean pass. Carrier tests do not
prove that Review withheld a result for an open blocking finding; the delivery's
linked review result supplies that application evidence.
`scripts/testdata/conflict-review-repair-cases.md` supplies
in-scope repair, unverified fix, and dropped and claimed follow-up
cases for independent application of the existing review method,
which judges in-scope repair and follow-up filing that the check does not decide.

D3 has no dedicated carrier. Review records an applied rule as a finding whose
statement starts `conflict-rule:<rule ID>` in the `record_review` note. Nothing
checks that statement form. Final review checks settlements visible in the
pull request or work record. No mechanism detects a conflict an agent never
reports; goal A's spot checks are the remaining check.

The remaining enforcement and proof is assigned below:

| Clauses | Mechanism and limit of proof |
|---|---|
| D3's letter-versus-intent conflict | Recorded review carries the duty where the conflict is visible in the evidence. The law-side review cases exercise raised and silently applied conflicts, not conflicts an agent never reports. |
| R2, A2 row 2 | The coordinator records the waiting change with `resolve_overlap` and names the shared step in its reason. A `blocks` resolution removes the waiting change from ready while the blocker is needed. Re-resolving the pair as `depends_on` releases it explicitly; a terminal blocker also releases it. `internal/store.TestOverlapBlocksRemovesWorkFromReady`, `internal/store.TestOverlapReResolutionReleasesBlockedWork` and `internal/agent.TestResolveOverlapDependsOnRecordsDirectedSequencingWithoutConsent` prove the effects and directed sequencing. No test checks that the reason names the right step; review checks the coordinator's judgment. |
| A2 row 4 | The approved contract's architecture binding records the decision to add a Domain in `domain_additions`. `internal/store.TestArchitectureBindingCurrentValidationFailures` refuses an undeclared Domain in its `unknown domain` case; `internal/store.TestArchitectureBindingRejectsRegisteredDomainAdditionsAtAnyStatus` refuses re-adding a registered Domain. Final review judges whether the decision is right and checks P12's applicable approval. A boundary move uses the P4 and P6 review above. |
| D4 and D5; CD-0243 runtime alignment | Recorded review carries D4's reason, tier and published-law judgments and the applicable approval-class judgment; the operator boundary carries required approvals. Review does not establish prevention of external data loss or automatic six-class inference. Contract-time consent does not establish informed approval of a specific loss. `internal/agent.TestOrdinaryTerminalLifecycleNeedsNoConsent` and `internal/agent.TestResolveOverlapDependsOnRecordsDirectedSequencingWithoutConsent` prove consent-free routine operations; no test proves that every runtime consent gate falls within the six classes. Review carries future drift; a later mismatch is an implementation gap under CD-0243 D6. |
| A2 row 6; D6 | Recorded review carries unrelated-failure handling: the change does not fix the failure inline, and a bug item links the change. No synthetic case file proves that application. The coordinator schedules a shipping-blocking bug first with a `blocks` resolution from the bug to the change; the readiness tests in the R2 row prove the effect. `resolve_overlap` records it only after both items hold an approved contract in the same Product. D6 and review carry the follow-up ledger and its links. |

The surviving outcomes still need executable proof or an explicit
owning law disposition. CD-0242 D4–D7 replaces the old
execution machinery; D6 retires production-line caps and mandatory splitting.
CD-0243 replaces seriousness, Domain count, crucial size, and unclassified
approval points as independent consent triggers. Neither replacement makes
an unproved retained rule satisfied or permits bypassing a current gate.

- `internal/store.TestWorkflowCompletionIgnoresRetiredContractClauses` proves
  completion does not check mandated-law presence, so an absent mandated law
  cannot refuse it. It does not prove who deleted the law, whether a declared revision
  became a deletion, or whether the published tier is correct; D4's review owns
  those judgments.
