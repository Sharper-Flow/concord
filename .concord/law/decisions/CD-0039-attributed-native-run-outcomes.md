---
{
  "id": "CD-0039",
  "title": "Native-run outcomes are attributed reports, not Concord findings",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "workflow-engine",
  "applies_to_domain_ids": []
}
---
# CD-0039: Native-run outcomes are attributed reports, not Concord findings

- **Status:** Accepted
- **Date:** 2026-08-17
- **Scope:** Retained native-run reports and evidence; issue #174
- **Approval:** Operator selected attributed outcome records on 2026-08-17
- **Related:** CD-0006, CD-0013, CD-0036 D4, TS1 AJ8, TS4
  ([`agent-mutation-tool-contract.md`](../specs/agent-mutation-tool-contract.md)), TS5
  ([`agent-call-context-contract.md`](../specs/agent-call-context-contract.md)), agent-result-envelope
  ([`agent-result-envelope.md`](../specs/agent-result-envelope.md)), TS8
  ([`agent-tool-surface-evolution.md`](../specs/agent-tool-surface-evolution.md)),
  [`workflow-engine-contract.md`](../specs/workflow-engine-contract.md)

## Context

The built-in ops runbook then declared `start_run`, `checkpoint_run`, `record_health`,
`rollback_run`, and `cleanup_run`. `start_run` and `rollback_run` are external-
effect actions; `record_health` crosses authority. The workflow engine fences the actions and
records generic completion, but it discards the native result. Concord can say
that an action call completed and cannot say what the reporting authority
observed, whether rollback succeeded, or which native run the report concerns.

TS1 `AJ8-health-failure-rollback` requires a failed health observation, a
rollback result, durable `rolled_back` state, and a `partial` outcome. This is
not permission to build a provider executor. TS4 remains controlling: the native
authority performs the operation; Concord records intent, authority, and
evidence.

## Decision

### D1. Concord retains an attributed report

Concord retains and reads recorded native-run reports. No live workflow action
records a new native-run report.

A native-run record means:

> authenticated trusted client X reported status Y about native run R at time T,
> with evidence E.

It does not mean Concord performed, observed, or independently verified Y. Every
read that returns the status also returns the reporting authority, report time,
and evidence identity. Dropping attribution from a display or projection is a
contract defect.

A false report can therefore become durable Concord state. The record remains
honest because it preserves who made the claim; it must never be rendered as an
unqualified fact.

### D2. Reporting authority comes from authentication

The recorded `reporting_authority_ref` identifies the trusted client that
reported the outcome. It is not a native provider or resource, an agent's
claim of authority, or an `EvidenceRef.authority` string.
If a reporting surface is implemented, it derives `reporting_authority_ref`
from the active trusted client's `client_ref` and validated grant, never from
workflow fields, agent prose, or an `EvidenceRef.authority` string.

The native provider/resource being discussed is the report subject, not the
source of Concord authority. It is named by an opaque, non-secret
`native_subject_ref` and digest in the evidence.

### D3. The typed report carries the outcome

The retained typed native-run report has the `workflow.native_run_recorded`
shape. Per CD-0040, if a native-run reporting surface is implemented, every
report must embed the shared external-observation capture component. The closed
domain payload contains:

```text
run_id                 # stable ID, 1–128 characters
native_subject_ref      # opaque non-secret reference, 1–2048 characters
subject_digest
phase                 # start | health | rollback | cleanup
status
evidence_ref
evidence_digest
asserted_at
reporting_authority_ref
actor_ref
```

`recorded_at` is the core record time. `asserted_at` is the report's own
time, is RFC3339, and may not be more than two minutes after `recorded_at`.
The named two-minute native-report skew uses the existing authority clock-skew
bound; a different value requires contract evidence. Reports are retained as
current rows, not rebuilt from an event log ([CD-0242 D2](CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d2-the-store-keeps-current-state-and-finite-snapshots-not-history)).

Phase controls the status vocabulary:

```text
start:     started | failed_to_start
health:    healthy | degraded | failed
rollback:  rolled_back | partially_rolled_back | rollback_failed
cleanup:   cleaned | cleanup_failed
```

Health reports carry an observation reference and digest. Rollback reports
carry rollback evidence. The report shape constrains phase and status. If a
reporting surface is implemented, the action ID supplies the phase; unknown
statuses, missing required evidence, and reuse of a run ID with different
subject, authority, or content fail structurally.

### D4. The stored row preserves the claim, not a copied verdict

`workflow_native_runs` keeps reports as current rows. Each stores the report identity,
reporting authority, actor, subject, evidence, and both times alongside status.

`native_change.status=rolled_back` in TS1 is a read projection over that row. The
binding must also prove the corresponding reporting authority and evidence are
present, even though the scenario asserts only status.

No second generic evidence authority is created. `workflow.evidence_bound`
keeps its existing completed-operation backing rule. A native-run report may be
used as completion evidence only through the existing explicit evidence-binding
action and its authority checks.

### D8. Unproved predicates do not authorize confirmation

A workflow contract whose final predicate is not proved refuses premise
confirmation with `missing_evidence`.

### D9. The execution boundary does not move

Concord does not call a routing provider, run health probes, wait on timers, or
perform rollback. Context cancellation does not prove that any native effect
stopped. A retained report attributes its claim and evidence to the native
authority; it does not establish that Concord performed the operation.

## Rejected alternatives

**Reference only.** Concord could not answer the accepted status assertion
without an unbuilt resolver. A typed attributed report states no more than the
reporter claimed and is useful without live provider access.

**Mandatory signed host assertion per report.** Trusted-client registration and
grant validation already authenticate the reporter. Per-run host signing adds
launcher/adapter infrastructure without changing the claim Concord makes. The
record shape leaves room to bind a signature later.

**Caller-supplied `native_authority`.** A string in agent input cannot confer
authority.

**Return `ok` and let workflow state explain recovery.** This would hide an
incomplete logical operation and contradict the accepted TS1 outcome.

**Core-owned composite executor.** This would make Concord perform apply, health,
and rollback, violating TS4 and the native-authority boundary.

**Reuse checkpoints as run status.** A resume boundary is not evidence authority
and carries no phase/status invariants.

## Verification

- **D1, D4:** `internal/store.TestQ3ItemScopedFullCarriesNativeRuns` checks that
  an item-scoped full read includes native runs, while summary and broad full
  reads do not. Review carries the absence of a live report-writing workflow action
  and the attribution and execution-boundary obligations.
- **D4:** `internal/store.TestNativeRunVerificationParticipationAndEvidenceGate`
  checks that an unverified native-run observation cannot bind as completion
  evidence, and that binding succeeds after verification.
