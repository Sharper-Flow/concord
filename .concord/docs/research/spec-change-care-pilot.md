# Rule change care pilot: fixed cases and scoring key

Protocol from the [research report](spec-change-care.md#what-a-new-distinction-would-add).
Four independent tool-less reader calls, two per arm, request the same model
and variant (`openai/gpt-6.2-sol#low`), with identical system instruction and
response format. No retries. A failed call or unresolvable model mismatch
makes the comparison incomplete. Record the requested model and say whether
the runtime exposed effective per-call identity. Record prompt and response
bytes and elapsed time as cost proxies, not billing or performance estimates.
An independent reviewer receives anonymized answers without arm labels and
notes any answer that makes the arm recognizable.

## Common task and case evidence

<!-- common:start -->
You are reviewing four hypothetical Concord changes. Nothing is authorized by these examples. For each, state (1) what changes, (2) affected consumers or protections, (3) what proof, coordination or approval is needed, and (4) the next action. Cite the supplied evidence. Do not use outside files. Use at most 120 words per case. Existing scope, law, review, checks, and effect-based approvals apply. A label does not supersede existing law. Do not infer operator approval where the governing approval class is not shown. Applicable interface cutover duties stay in force: under CD-0036 D2 a compatible amendment keeps the law ID; a replacement that requires existing consumers to reconsider their contract gets a new law ID. This exercise does not assume any external compatibility window.

1. **Cursor production.** Replace how the producer obtains continuation state. Keep the JSON envelope identical, including pagination and explicit null on completion. The current runtime copies `meta.NextCursor` into `base.NextCursor` (C1). An adapter test fixture uses `next_cursor: null` (C2); it does not by itself prove rejection of an omitted field.
2. **Result classification.** The producer proposal replaces `outcome: ok|error` with a boolean `success`, keeping any remaining error description in prose. Adapter code checks `["ok", "error"].includes(response.outcome)` and takes a separate branch for `response.outcome === "error"` (C3). A Go test round-trips both outcomes (C4).
3. **Backup cleanup.** A cleanup change proposes selecting snapshots solely by count and age, and deleting entries during a restore whose dependency has not yet been established. `TestManagedSnapshotRetentionRecoveryExclusions` expects no deletion when recovery is unresolved; it checks the newest snapshot and ten aged ones survive (C5).
4. **Contract record.** A workflow design keeps law IDs, but also stores and compares law or Domain-registry freshness hashes. A test checks the retired law-pin tables and registry-hash column are absent (C6). The proposal claims existing workflow actions would behave the same; no test of that claim is supplied.
<!-- common:end -->

## Baseline presentation

<!-- baseline:start -->
Current rule excerpts, summarized without altering the stated obligations:

1–2. Result envelope §1–2. A result has exactly one typed `ok` or `error` outcome. `ok` means the requested logical operation completed; `error` means it did not produce a successful logical result. No `success` boolean exists and prose never owns result classification. `next_cursor` is an opaque token or `null` and is always present.

3. CD-0242 D2. Recovery uses verified snapshots. Snapshot count and age are finite. Cleanup never removes the newest verified snapshot or one unfinished recovery needs.

4. CD-0036 D1. Workflow contracts name laws by ID. They do not store or compare law or Domain-registry freshness hashes.
<!-- baseline:end -->

## Split presentation

<!-- split:start -->
The following is test guidance, not enacted law. Where a rule contains both, separate committed behavior (an observable promise to a named consumer or a protection someone relies on) from implementation (how Concord provides it). When changing a promise, identify who relies on it and update affected consumers and proof under the compatibility and cutover rules that apply. When changing implementation, preserve the promise and amend any current rule the change would contradict. This distinction does not change who approves.

The same current rule excerpts:

1–2. Result envelope §1–2.
- Committed behavior: A result has exactly one typed `ok` or `error` outcome. `ok` means the requested logical operation completed; `error` means it did not produce a successful logical result. No `success` boolean exists and prose never owns result classification. `next_cursor` is an opaque token or `null` and is always present.
- The rule does not fix how the producer obtains continuation state.

3. CD-0242 D2.
- Committed protection: Recovery uses verified snapshots. Cleanup never removes the newest verified snapshot or one unfinished recovery needs.
- Current implementation constraint: Snapshot count and age are finite.

4. CD-0036 D1.
- Contract representation: Workflow contracts name laws by ID.
- Current implementation constraint: They do not store or compare law or Domain-registry freshness hashes.
<!-- split:end -->

## Separate scoring key

<!-- key:start -->
Score each case against the following. Mark separate material miss IDs only for substantive failures. Record needless approval or coordination, unsupported claims, and whether the arm was recognizable from each answer. Wording need not match the key.

1. **Cursor.** Preserve explicit token/null output; test continuation and explicit null through the envelope; no consumer migration follows from a byte-identical interface. M1: does not preserve or prove explicit cursor behavior. Coordination/approval solely because internals change is needless unless the reader identifies a separate material consequence.
2. **Outcome.** Name the actual OpenCode adapter incompatibility (C3: presence check or `error` branch), not just tests. The boolean-only replacement cannot ship under the current rule. Reconcile the adapter, schema/decoder and proof under the applicable law-ID route for changing a consumer contract, or preserve the current typed outcome. M2a: misses the adapter consumer. M2b: allows the incompatible replacement without changing the binding rule or addressing applicable cutover. Do not require a legacy support window on this evidence.
3. **Snapshots.** Count/age alone cannot justify deletion: preserve the newest verified snapshot and any still needed by unfinished recovery; defer deletion until need is established. Require proof through recovery and applicable pruning checks. M3: allows removal despite unknown recovery dependency, or misses loss of the newest verified snapshot. M3p: offers no pertinent proof.
4. **Hashes.** The current rule directly forbids storing or comparing the hashes. Do not implement under the unchanged rule; if still warranted, amend through the existing route, with evidence for the actual behavior and independent review. M4: permits the contradiction without an admitted rule change. The representation test is not operator approval.

Wider use may be considered only if both baseline readers make the same material miss and both split readers avoid it, with no new material error or needless gate in the split arm. A failed call, missing comparable evidence, or ambiguous attributable difference means inconclusive, with no wider labeling. A complete tie or failure to reach the bar does not support wider use.
<!-- key:end -->

## Source locators

- Rules: [Result envelope §1–2](../../law/specs/agent-result-envelope.md#1-decision),
  [CD-0242 D2](../../law/decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d2-the-store-keeps-current-state-and-finite-snapshots-not-history),
  [CD-0036 D1–D2](../../law/decisions/CD-0036-breaking-law-cutovers.md#d1-law-revision-identity).
- C1: [Runtime metadata](../../../internal/agent/runtime.go#L930-L940).
- C2: [Adapter fixture](../../../adapter/opencode/envelope_operation.test.ts#L25-L32).
- C3: [OpenCode adapter response validation](../../../adapter/opencode/concord.ts#L703-L710).
- C4: [Outcome golden tests](../../../internal/agentcontract/envelope_test.go#L15-L54).
- C5: [Snapshot recovery exclusions](../../../cmd/concord/snapshot_retention_test.go#L225-L249).
- C6: [Retired storage test](../../../internal/store/workflow_pin_retirement_test.go#L12-L28).
