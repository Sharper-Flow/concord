---
{
  "id": "CD-0218",
  "title": "The live workflow catalog retains its execution types",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "workflow-engine",
  "applies_to_domain_ids": []
}
---
# CD-0218: The live workflow catalog retains its execution types

- **Status:** Accepted
- **Date:** 2026-10-09
- **Scope:** Live workflow catalog, typed authoring, and authorized cutover. No
  live migration or release activation is authorized.
- **Planning record:** [Concord (CON) issue 902](https://linear.app/sharper-flow/issue/CON-902/delete-redundant-workflow-ceremony-retain-minimal-authorized-agent)
- **Approval:** The operator approved this decision on 2026-10-09
  at 19:35 Eastern Daylight Time (EDT), relayed through the Snowball
  coordinator. Live migration and release activation require separate authority.
- **Candidate supersession set:** CD-0007, CD-0012, CD-0013, CD-0039,
  CD-0077, CD-0198. The D5 owner must resolve its current successor
  identities before cutover.
- **Related:** CD-0007, CD-0012, CD-0013, CD-0036, CD-0039, CD-0077,
  CD-0198

[CD-0243 D6](CD-0243-four-roles-and-six-operator-approval-classes.md#d6-existing-approval-requirements-follow-these-classes)
governs D1: Product-law changes require approval only under its six classes. Workflow-type and repository-law-route requirements remain required.

[CD-0243 D7](CD-0243-four-roles-and-six-operator-approval-classes.md#d7-the-remaining-owners-use-the-same-approval-boundary)
qualifies every operator-consent clause in this record, including tables and
acceptance criteria. Other admission, safety, evidence, and historical-pin
requirements remain required.

## Context

The live workflow catalog then required seven families. Four families repeated bounded
job, independent evidence, and delivery duties that the retained execution owners
already carry; their public authoring retired, and what remains is the four workflow
types D1 names. The store keeps current state and finite snapshots, and the one documented cutover retires what the migration discards ([CD-0242 D2](CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d2-the-store-keeps-current-state-and-finite-snapshots-not-history) and [D13](CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d13-the-cutover-is-one-documented-migration-with-a-verified-snapshot)).

Research conclusions do not enact binding Product law.

## Decision

The store keeps current state, finite snapshots, and attribution facts ([CD-0242 D2](CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d2-the-store-keeps-current-state-and-finite-snapshots-not-history)). Review inspects the accumulated solution and verifies the corrected candidate; Main records the reviewed step and actual link. Completion and premise confirmation use their authorized coordinators. No retired family gains a new authoring route.

### D1. Four workflow types own new execution

New execution picks one of four workflow types after intake: `change`, `fix`,
`research`, or `removal`, whose required steps come from the template contract
[`contracts/workflow-step-templates.v1.json`](../../../contracts/workflow-step-templates.v1.json)
and are copied into the item's own step plan
([workflow engine contract §2](../specs/workflow-engine-contract.md#2-workflow-type-templates-and-step-plans)). There is no per-kind family default: the work
kind stays capture metadata and the driving agent picks the type. No
compatibility alias maps a retired family ref to a type. A retired ref refuses
before any capture or contract write.

Research reports about architecture or analysis do not enact legislation.
Product-law changes require the existing operator-approved Git law route.
Removing ops choreography adds no provider executor, health observer, rollback
claim, timer service, or new authority for external effects.

### D2. Fewer calls carry the same enforceable facts

Each type's template sets its required steps, fix keeps diagnosis and the
regression test that fails before the fix, and no agent waives a required step
or an operator approval. The driving agent may insert steps between required
steps; an insertion may add itself as the last prerequisite of required steps
with no recorded execution start, checkpoint or completion attempt. An
insertion never otherwise rewrites a required step and never removes one.
The [workflow engine contract](../specs/workflow-engine-contract.md#12-workflow-types-prelude-and-step-admission)
specifies eligible steps and the plan-write check.

### D3. Ordinary writes preserve authority and proof

Attributed contract recording and premise confirmation remain separate from
independent Review. Actor/session/Project/worktree bindings and operation and
idempotency keys remain executable admission facts.

One admission owner serves ordinary writes and closure; admission validates current rows in one transaction ([CD-0242 D2](CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d2-the-store-keeps-current-state-and-finite-snapshots-not-history)). Host preauthorization remains at its own
boundaries. No caller-supplied echo replaces dispatch-owned provenance.

Contract content changes use the ordinary record update in
[workflow-engine contract §4.1](../specs/workflow-engine-contract.md#41-ordinary-contract-updates),
preserving version-addressed provenance and current-proof validity without a
step reset. Existing records are replaced through their ordinary actions under
[workflow-engine contract §4.2](../specs/workflow-engine-contract.md#42-ordinary-retry-and-record-correction),
without moving the current step or lifecycle. Ordinary evidence binding remains
available with its producer watermark.

Law and registry changes require no contract re-pin; they reconcile through
Git under CD-0036. An ordinary update supplies no fresh Review or authority to
bypass completion requirements.

Exact shared-write conflicts, exclusive step claims, host-owned session/worktree
placement under CD-0088 D1,
cross-repository handoff, uncertain-effect recovery, typed shared context,
and GitHub delivery receipts remain.
Shared affected-Domain membership alone grants no effect authority and creates
no compatible-with approval requirement.

### D4. Recorded work reads back exactly

The store keeps current state and verified finite snapshots ([CD-0242 D2](CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d2-the-store-keeps-current-state-and-finite-snapshots-not-history)).

### D5. Cutover is an operator-owned boundary

The cutover is one documented migration that inventories what survives, preserves every worktree and its uncommitted files, verifies the target, and needs the operator's approval of its destructive operation ([CD-0242 D13](CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d13-the-cutover-is-one-documented-migration-with-a-verified-snapshot)).

### D6. Unchanged obligations must survive publication

The candidate supersession set names records, not clause-level runtime overrides.
Before publication, carry every unaffected obligation from those records into
the accepted successor text or an approved coherent successor set. Retain the
bootstrap/platform floor and independent Review,
vocabulary ownership, the identities active work
needs, and CD-0198's evidence and approval floors.
Native Task remains host-owned; workflow result recording keeps scope and
safety checks ([CD-0242 D6](CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d6-native-task-belongs-to-the-host)).

Do not publish this draft with only a prose exception to still-accepted rules.
The publication owner must update old record status, manifest identities,
content hashes, successor relations, and consumer-cutover evidence together.
Other simplification scopes must use the same legislative identities rather
than publish competing overrides.

## Acceptance Criteria

```gherkin
  Given a new capture names a retired workflow family
  When the authenticated capture route validates it
  Then the route refuses before any work or contract write
```

```gherkin
  Given a fix diagnosis lacks its reproduction or root-cause section
  When the coordinator records the diagnosis
  Then no diagnosis or step advance commits
```

```gherkin
  Given a completed item
  When the store reads that item back
  Then every retained actor, subject and evidence remain unchanged
  And execution state collected under CD-0242 D2 returns typed absence with the canonical outcome locator
  And the reader never fabricates historical evidence or a live artifact reference
```

```gherkin
  Given a running item on a current workflow type needs an ordinary contract update
  When the authenticated coordinator supplies its complete contract through revise_intent
  Then the update commits without moving the step or discarding retained evidence
```

## Alternatives considered

- Delete historical definitions and recover them manually from Git. The one documented cutover migration, not manual recovery, retires what it discards ([CD-0242 D13](CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d13-the-cutover-is-one-documented-migration-with-a-verified-snapshot)).
- Remap old families to implementation. The replacement would change authority,
  actors, graph exits, and the meaning of existing evidence.
- Replace typed records with a progress field bag. Structural admission would
  become a model claim.
- Remove independent acceptance or its signed checkpoint. Fewer tool calls do
  not discharge those authorization duties.
- Publish breaking clauses as same-ID amendments. CD-0036 forbids this route.

## Consequences

Live law publication, consumer disposition, and release activation require D5's authority.
At that boundary, old record status, manifest identities, content hashes,
successor relations, and consumer-cutover evidence update together, never before.

CD-0007 governs bootstrap, platform, and authority duties.
CD-0012 governs explicit end-state, non-vacuity, immutable approval, and
independent acceptance. CD-0013 governs current-state workflow recording,
declared actions, and independent acceptance. CD-0039 D1 through D4 and D7 through
D9 govern attributed reports, failures, and effects.

CD-0077 governs operator kind separation, stored historical names, and immutable
migration checksums. CD-0198 governs evidence, approval, and start floors.

An architecture spike requires a separate reviewed and accepted decision. D5 cutover must
resolve that obligation through an approved successor set.

## Verification

- D1: `internal/agent.TestCaptureOpensIntakeForEveryWorkKind` checks intake without a type or plan for all five kinds. `internal/agent.TestPickTypeCopiesEachTemplateAndCaptureKindSetsNone` checks exact template copies for all four types through dispatch. `internal/store.TestWorkflowStepPlanTemplatesCopyValid` checks valid, ordered, required, unattempted steps; `internal/store.TestWorkflowStepPlanTypePickRefusesNonTemplatePlan` checks refusal of altered template copies.
- D1 and criterion 1: `internal/agent.TestCaptureNamingARetiredWorkflowFamilyRefusesBeforeAnyWrite` and `internal/agent.TestPickTypeNamingARetiredWorkflowFamilyRefusesBeforeAnyWrite` check refusals with unchanged table row counts. The `approve_contract` input schema has no workflow family or type ref field.
- D2: `internal/store.TestWorkflowStepPlanCompletionOrderingAndImmutability` checks refusal of required-step removal and prerequisite changes. `internal/store.TestWorkflowInsertBeforeUnstartedStep` checks insertion as the last prerequisite; `internal/store.TestWorkflowInsertBeforeStartedOrCheckpointed` and `internal/store.TestWorkflowStepPlanEdgeInsertionRefusesCompletedTarget` check refusals for started, checkpointed and completed targets.
- D2: The [fix template](../../../contracts/workflow-step-templates.v1.json) requires diagnosis. A regression test that fails before the fix is a [conduct rule](../../instructions/completion.md) judged by Review, not an engine check.
- Criterion 2: `internal/store.TestRecordDiagnosisRefusalsLeaveZeroWrites` checks refusal without a diagnosis event or step advance; `internal/store.TestRecordDiagnosisRecordsAllSectionsAtomically` is the positive control.
- Criterion 3: `internal/store.TestReportedCompletionDiscardsStepsAndPreservesDelivery` checks that completion leaves delivery and evidence-binding rows unchanged, sets completed instance and lifecycle state, and leaves receipts and completed operations present; it does not compare receipt, operation or work identity rows before and after completion. `internal/store.TestPublishedIssueLinksSurviveWithRetainedLinkage` checks retained issue identity and authorization scope, and issue identity after outcome-note deletion. `internal/store.TestPublishedExecutionAbsenceReaders` checks typed absence with the canonical home, note path, commit and hash, without fabricated values; `internal/store.TestPublishedExecutionAbsenceProjectGuards` checks that out-of-scope reads do not reveal the note path.
- Criterion 4: `internal/agent.TestContractRevisionPreservesExecutionAndLegislativeSubjects` checks through dispatch that a running fix item's `revise_intent` commits the next contract version without changing its step, plan or evidence rows, and that confirmation and completion succeed with that proof under [workflow-engine contract §4.1](../specs/workflow-engine-contract.md#41-ordinary-contract-updates).

These runtime witnesses establish enforcement, not live consumer disposition,
supersession publication or release activation. D5 still governs those operator actions.
