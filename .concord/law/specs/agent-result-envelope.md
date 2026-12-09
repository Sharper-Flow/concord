---
{
  "id": "agent-result-envelope",
  "title": "Agent result envelope",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "agent-call-boundary",
  "applies_to_domain_ids": [
    "agent-adapter",
    "agent-contract"
  ],
  "criterion_bindings": [
    {
      "criterion": 1,
      "exemption": "Envelope closure is a per-call schema property. The guarantee is proved by TestEnvelopeRejectsUnknownVariantsAndFields and TestEnvelopeRejectsUnknownFieldsAcrossEveryOutcome (internal/agentcontract/envelope_test.go)."
    },
    {
      "criterion": 2,
      "exemption": "Completeness and refusal are per-call properties. TestDispatchWorkRemovalCommitsWithRecordedLinearIssue (internal/agent/work_removal_linear_test.go) checks the named work-pin omission, and TestUnavailableStoreRefusalMarshalsAsUnreachable (internal/agent/unreachable_envelope_test.go) checks the typed unreachable refusal and payload exclusion."
    },
    {
      "criterion": 3,
      "exemption": "Output bounds are producer-enforced per call. TestEnvelopeHasHardSerializedLimit (internal/agentcontract/envelope_test.go), TestMutationResultProducerAcceptsCanonicalPayload and TestMutationResultProducerRejectsMalformedAndOverBudgetResults (internal/agent/envelope_test.go) prove the inline bound and producer refusal. TestFullWorkReadBytePagesEnumerateExactlyOnce and TestWorkSummaryBytePagesKeepContinuation (internal/agent/read_envelope_budget_test.go) prove byte-bounded pages and continuation. TestMutationProjectionRequiresRetainedIdentity, TestMutationResultReceiptFailureRollsBackEffect and TestMutationResultRetainedBytesScopeAndReplay (internal/agent/mutation_projection_test.go) prove mutation projection, rollback and retained fragments. TestFullWorkListProjectionMixedEnumeration, TestFullWorkListProjectionCursorIntegrity and TestFullWorkListProjectionMultibyteEnvelopeFit (internal/agent/work_list_projection_test.go) prove full-list projection and continuation."
    },
    {
      "criterion": 4,
      "exemption": "Cursor binding is a dispatch property. The guarantee is proved by TestAuthenticatedCursorBindsOperationAndRejectsTampering (internal/agent/runtime_test.go)."
    },
    {
      "criterion": 5,
      "exemption": "Durable-outcome honesty is an envelope property. TestOutcomeMismatchIsClosedAndCannotDowngrade (internal/agentcontract/envelope_test.go) proves closed outcome classification without a publication operation."
    }
  ]
}
---
# Concord Agent Result, Error, Evidence, and Pagination Envelope

> **Canonical schema:** [`agent-tool-envelope.schema.json`](../../../contracts/agent-tool-envelope.schema.json).
> **Binding inputs:** [Product-memory queries](product-memory-query-contract.md) and accepted TS1–TS6
> job/tool/context/transport contracts.
> **Does not decide:** operation-specific payload fields already owned by TS3/TS4,
> surface identity/change evidence (TS8), measurement evidence (TS9), or UI rendering.

## Context

Every tool call needs one shared result law. This record fixes the strict JSON envelope with exactly one
outcome per call, its universal fields, the durable outcomes, the typed error
contract, pagination and output bounds, and adapter transport failures.
## Contract

Recovery reconciles current state and names a caller action; no replay exists
([CD-0242](../decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md) D2 and D12).

The binding contract is sections 1 through 9: the four-outcome decision,
universal fields, the `ok` payload forms, durable `pending` and `partial`
outcomes, the closed error contract with recovery actions, omission semantics,
pagination and output bounds with the producer-side completeness obligation,
and adapter transport failures. Sections 10 through 12 record scenario requirements, rejected
alternatives, and falsifiers, and carry no obligation.
## 1. Decision

Every Concord tool returns one strict JSON envelope with exactly one outcome:

| Outcome | Meaning |
|---|---|
| `ok` | The requested logical operation completed. For mutations, all claimed effects are authoritative and attributable. |
| `pending` | One durable typed operation exists and has not reached a final state. This is not success. |
| `partial` | At least one cross-authority step occurred, but the logical operation did not complete. Completed/failed steps and recovery are explicit. This is not success. |
| `error` | The request did not produce a successful logical result. Retry and recovery semantics are typed. |

No `success` boolean exists. A committed-but-incomplete operation cannot hide under
`ok`; a transport timeout cannot imply failure if the core has a durable pending or
partial operation; and prose never owns result classification.

## 2. Universal fields

Every outcome carries:

| Field | Contract |
|---|---|
| `schema_version` | Envelope schema version. |
| `manifest_digest` | Exact generated current-manifest digest bound to this client, session, invocation, and result. |
| `origin` | `core` for a schema-valid core response. `adapter` only when no core envelope exists, for a fail-closed transport error or a pre-dispatch input refusal with no effect. |
| `tool`, `operation` | One accepted TS3/TS4 pair. A pre-dispatch wrapper refusal uses an empty `operation` if no accepted pair can be resolved. |
| `outcome` | `ok|pending|partial|error`. |
| `next_cursor` | Opaque continuation token or `null`; always present, so absent never means silently truncated. |
| `omissions` | Typed known omissions; empty when complete. |
| `warnings` | Typed non-fatal warnings; empty when none. |

Operation-specific schemas validate the
payload nested under exactly one of `items` (collection) or `result` (singular).
The envelope schema validates their placement; the canonical registry validates
their domain fields.

## 3. `ok` outcome

`ok` contains exactly one payload form:

- `items`: bounded collection page; or
- `result`: singular/aggregate operation result.

Mutation success additionally returns:

- `changed_refs`: stable entity kind/ID/new version only—not a copied full state;
- `next_valid_intents`: bounded typed tool/operation choices currently valid that no returned WorkPin carries. A returned WorkPin carries its work item's choices; neither the envelope nor the result repeats them.

Routine success must be enough to choose the next action. An agent must not call a
separate status/show tool merely to learn the resulting version, canonical reference,
or next valid intent. The oversized-result transport in [§8.2](#82-lossless-oversized-result-transport)
is the exception.

## 4. Durable outcomes

### `pending`

Returns one `operation_ref` with stable operation ID, kind, version, current state,
current step, update time, and safe `next_action`. The reference is the TS4 recovery
authority, not a generic queue ID.

### `partial`

Returns:

- the same versioned `operation_ref`;
- ordered `completed_steps`;
- optional `failed_step`;
- typed `error`; and
- one structural `recovery_action`.

`partial` never includes `success` or starts a second operation on retry.
Reconciliation uses the same operation ID,
expected operation version, and idempotency identity.

## 5. Error contract

Every error contains:

```text
kind
retry_safe
recovery_action
effect_state         # none | possible; `partial` outcomes require partial
message?             # human aid only; agents branch on kind/action
current_versions[]?
candidates[]?
violations[]?
details?             # closed scalar/list values; bounded, no nested dump
adapter_reason?      # required closed reason when origin=adapter
```

`recovery_action` names a closed strategy and required references:

```text
none
correct_request
retry_same_request
refresh_context
reread_entities
provide_evidence
reduce_limit
use_next_cursor
restart_query
adjust_budget
reconcile_operation
resolve_ambiguity
contact_operator
```

Closed error kinds:

| Family | Kinds |
|---|---|
| Scope/auth | `unknown_scope`, `ambiguous_scope`, `stale_context`, `unauthorized` |
| Concurrency/retry | `version_conflict`, `idempotency_conflict`, `operation_conflict`, `resource_busy` |
| Domain | `invalid_transition`, `invalid_relation`, `invariant_violation`, `missing_evidence`, `not_terminal`, `outcome_mismatch` |
| Authority/freshness | `stale_requires_review`, `degraded_not_allowed`, `unreachable` |
| Bounds/input | `invalid_cursor`, `limit_exceeded`, `budget_refused`, `invalid_input` |
| Execution/transport | `cancelled`, `timeout`, `transport_failure`, `malformed_response`, `internal_error` |

Expected domain outcomes such as `not_compacted`, canonical-note `missing`, or
canonical-note `ambiguous` remain typed `ok.result` variants when the query itself
succeeded. They are not infrastructure errors.

`retry_safe=true` means repeating the **same canonical request with the same
idempotency key** cannot create another effect. It does not mean retrying immediately
will succeed; `recovery_action` owns preparation.

Error kind structurally constrains recovery: ambiguity resolves candidates; stale
context refreshes; version/domain conflicts reread entities; evidence errors
request their missing proof; limit errors reduce the limit where the operation
exposes one, or name an executable recovery for that operation under
[§8.2](#82-lossless-oversized-result-transport); budget refusal adjusts
the budget; invalid cursors restart the query; operation conflicts reconcile.
Unreachable and internal failures contact the operator or use their
explicitly allowed same-request retry. An unauthorized refusal contacts the
operator or identifies the authority required for the ordinary action; it does
not offer a correction route around that boundary. Cancellation/timeout may
use an `error` outcome only when `effect_state=none`; possible effects become
`operation_conflict` with the recovery this section permits.

### 5.1 Contract-request validation guidance

A pre-effect contract-request input refusal identifies the relevant failing field and constraint. Its message includes the accepted shape and a minimal illustrative example derived from that field's effective canonical schema. The diagnostic fits within the existing message and envelope bounds without cutting the field, constraint, shape, or example.

Validation still evaluates every required schema branch. Diagnostic selection does not change which requests pass, including oneOf exclusivity. A branch contradicted by a supplied discriminator or closed fieldset does not contribute an unqualified field error when another branch accepts that discriminator or fieldset. When no single branch applies, the message labels the alternatives rather than treating one branch's local restriction as a rule for the whole request.

The same schema owns authoring guidance and refusal guidance. An example establishes syntax only; it grants no authority, evidence, entity existence, or workflow admission. Error kind, retry safety, recovery action, effect state, approval requirements, and all existing bounds remain unchanged.

## 6. Completeness and omissions

An empty result is `ok` with empty `items`, not an error. When a result omits
known records or sources, `omissions` names them and why, including when no items
are returned. A required authority
that cannot answer returns `unreachable` without a data payload. Stale data
follows the operation's accepted policy: an explicitly incomplete result,
`stale_requires_review`, or blocked execution—never silent fallback.

Warnings do not replace omissions when a condition changes completeness.

## 7. Evidence

Evidence required by an operation remains bound to its store authority and is
returned through the operation's typed payload when required. The envelope never
embeds raw sub-agent transcripts, screenshots, logs, binary bytes, full git
documents, credentials, client keys, or approval secrets. Agents retrieve
bounded evidence from its authority only when needed.

## 8. Pagination and output bounds

- Summary collections: default 20, requested maximum 100.
- `detail=full` collections: maximum 20.
- Snapshot previews: default 5, maximum 20 per requested bucket; duplicate work
  across buckets is emitted once with view flags.
- Relation graphs: depth maximum 3, 100 nodes, 200 edges.
- Serialized envelope: hard maximum 51,200 bytes.
- Warnings: 16; omissions: 16; changed refs: 32; next valid
  intents: 83; error candidates/violations: 20 each. The
  intent bound covers the current finite producer: 16 step actions, 64
  registered declarations, and 3 single-fire appends.

Operation result payload schemas declare no per-field maximums of their own; a
definition an operation input also uses keeps its input bounds. Producers
enforce the page and graph bounds above; the serialized envelope ceiling and its
typed whole-result `limit_exceeded` refusal bound all other result content.
Envelope fields keep the bounds this section lists.

If the requested page would cross any bound, the core returns fewer complete items
plus a non-null cursor and explicit omission/continuation metadata. It never cuts an
item except through the lossless transport in [§8.2](#82-lossless-oversized-result-transport),
emits malformed JSON, silently truncates, or substitutes an unbounded file.

The opaque authenticated cursor binds tool, operation, resolved scope, filters,
detail, ordering, source identity, and last emitted key. Except for resume document
and oversized work-list fragment paging under §8.2, the source identity is the
source watermark. Cursor tampering, wrong operation/scope/filter reuse, or
invalidated source version returns `invalid_cursor`. No server session is required.

### 8.1 Producer-side completeness obligation

The OpenCode adapter returns one host `Tool.Result` per call. Its `content` is
the single serialized envelope string; `metadata` carries no envelope copy and
never contains `truncated`, and the result has no `output` key. OpenCode bounds
tool output at 2,000 lines or 51,200 bytes, so the Concord envelope cap matches
the pinned host byte limit. Before host handling, the adapter replaces an
envelope exceeding 51,200 bytes with a valid error envelope.

Every delegated or mutation-result producer validates the exact tool/operation
payload against its closed generated output schema before exchange. It also
checks the 51,200-byte serialized envelope cap, per-operation pagination and
cardinality bounds, and the envelope's completeness markers before returning
`ok`. A producer refuses an over-budget result unless it uses the bounded
lossless transport in [§8.2](#82-lossless-oversized-result-transport); it does not
silently cut an item, array, cursor, omission, or evidence reference.

One repair attempt is permitted only for a stored result carrying a recognized,
durable legacy contract version with an existing migration path. Fresh current
schema defects fail closed. Repair never re-executes an effect and never falls
back to generic or guessed output. Persistent producer failure uses the existing
closed `malformed_response`/`invalid_input`, `limit_exceeded`, or
`budget_refused` kinds and their typed recovery actions.

Consumers reject malformed or oversized structured output. They never replace a
rejected result with a head, tail, middle, or other excerpt; legitimate partial
coverage uses only the existing `partial`, `omissions`, and pagination
mechanisms.

### 8.2 Lossless oversized-result transport

Mutation results carry complete WorkPins inline whenever the final serialized envelope fits the unchanged 51,200-byte limit. When it does not fit, the producer may return a closed projection reference instead of the oversized content. The reference identifies the affected work items and versions, the source operation, the exact document digest and byte length, and the declared read route that returns that document as lossless authenticated pages.

For a mutation, the complete document is computed inside the mutation transaction and retained atomically with the write. Replay and projection reads refer to that same immutable post-state document, not a later WorkPin. Changed references and truthful effect metadata remain in the mutation envelope. An unavailable or unretainable document refuses the mutation before effect.

A projection reference or fragment grants no complete pin, intent, question, or acceptance authority. A consumer reconstructs the complete document, verifies its identity, length and digest, and validates its schema before using that authority. The reconstructed mutation result carries every required WorkPin at its changed-reference version and every intent derived from those pins. This oversized-result transport is the exception to the routine-success rule against a follow-up status read.

A full work-list read may page within an otherwise oversized single item by the same lossless transport. It preserves the complete item and the list continuation, with no missing or duplicated item. Fragment continuations bind one captured document and the original query; unchanged document bytes remain valid across unrelated store writes, and drift refuses before emitting a fragment from a different document. Inline and item-count continuations, including the continuation after the final fragment, remain bound to the source watermark of the captured enumeration. An invalidated watermark refuses the continuation with `invalid_cursor` and `restart_query`.

A resume read may page an oversized document by the same lossless transport. Its continuation binds the original query, authority and document identity. Unchanged document bytes remain valid across unrelated store writes; document drift refuses before emitting a fragment from a different document.

Tests prove both inline and reconstructed results meet the same completeness, version, derivation and schema obligations. No recorded failure, context, evidence or other required content is discarded to fit the envelope. A size refusal names an executable recovery for that operation; it does not prescribe reducing a limit the operation does not expose.

## 9. Adapter failures and local refusals

When no valid core envelope is available, TS6's adapter may construct a minimal
`error` envelope with `origin=adapter`. Adapter origin includes
transport failures, pre-dispatch input refusals,
and native host failures. It never claims core authority.

The [canonical envelope schema](../../../contracts/agent-tool-envelope.schema.json)
owns the machine vocabulary. [Section 5](#5-error-contract) constrains recovery for each kind.
Adapter errors admit effect `none` or `possible`, never `partial`.
The schema admits these adapter-origin kinds:

| Kind | Meaning | Effect | Recovery |
|---|---|---|---|
| `transport_failure` | Host context, lease admission, binary, spawn, I/O, or bootstrap failure. | `none` | The typed action from section 5; bootstrap mismatch requires `contact_operator`. |
| `malformed_response` | No schema-valid core response exists. | `none`; an uncertain effect follows the rule at the end of this section. | The typed action from section 5; uncertain effects require recovery before retry. |
| `timeout` | The deadline ended with no authoritative effect. | `none` | `retry_same_request` |
| `cancelled` | Cancellation completed with no authoritative effect. | `none` | `retry_same_request` |
| `operation_conflict` | A failed operation needs reconciliation. | `none` or `possible` | `reconcile_operation` |
| `invalid_input` | The host wrapper, tool arguments, or CLI input failed validation before dispatch. | `none`, with `retry_safe=false` | `correct_request` |

If the wrapper refusal cannot resolve an accepted tool/operation pair, `operation` is
the empty string. Only this no-effect wrapper refusal may
carry an empty operation. It never fabricates an accepted operation.

The CLI reserves exit 64 with empty stdout for required-field validation and
strict invoke JSON decode refusals before dispatch. The adapter maps that signal
to `invalid_input` with reason `invalid_cli_input`. It never derives this state
from stderr text. Other exits and nonempty malformed stdout do not prove no effect.
If a previous mutation invocation may have effects, a later exit 64 does not
remove that uncertainty. The adapter returns `operation_conflict` with recovery
`reconcile_operation`.

Every adapter error carries one closed `adapter_reason`. These reasons describe
the producer's failure and recovery. They do not add schema couplings between
a reason and a kind beyond the input and manifest rules named below.

| Reason | Failure | Effect | Recovery |
|---|---|---|---|
| `missing_binary` | The CLI binary is unavailable. | `none` | `contact_operator` |
| `spawn_failure` | The CLI transport cannot start. | `none` | `contact_operator` |
| `io_failure` | The CLI transport cannot return a read or context result. | `none` | `retry_same_request` or `contact_operator` |
| `malformed_core_response` | The response is not one valid core envelope. | `none` | `retry_same_request` or `contact_operator`, as the typed action states. |
| `timeout_no_effect` | The deadline ended without an effect. | `none` | `retry_same_request` |
| `cancelled_no_effect` | Cancellation ended without an effect. | `none` | `retry_same_request` |
| `manifest_mismatch` | The core and adapter manifests disagree. | `none` | `contact_operator`: regenerate the current manifest and restart the session. |
| `context_resolution_failed` | Host directory or ambient context resolution failed before invocation without a classified cause. | `none` | `contact_operator` |
| `host_lease_missing` | The host lease admission gate refused invocation. | `none` | `contact_operator` |
| `unknown_effect` | A mutation's effect remains uncertain. | `possible` | `reconcile_operation` |
| `session_directory_unreadable` | The host cannot read the session directory. | `none` | `retry_same_request` |
| `invalid_cli_input` | The CLI refused input before dispatch. | `none`, with `retry_safe=false` | `correct_request` |
| `invalid_request_wrapper` | The host request wrapper is absent or malformed. | `none`, with `retry_safe=false` | `correct_request` |
| `invalid_tool_input` | Host tool arguments failed validation before dispatch. | `none`, with `retry_safe=false` | `correct_request` |

`manifest_mismatch` requires kind `transport_failure`, effect `none`, and recovery `contact_operator`.
The three input reasons require kind `invalid_input`, effect `none`, recovery `correct_request`, and
`retry_safe=false`. Unknown reasons fail validation.

An agent may correct and resend any request refused with `effect_state: none`,
within unchanged authority and scope, whatever its `recovery_action`.
`correct_request` identifies malformed input and requires `invalid_input`, effect
`none`, and `retry_safe=false`: unchanged replay is not a correction. No correction
may replace required approval, evade an operator denial or authority boundary,
or replace a committed mutation. Possible or unknown effects must be reconciled
before resending; a later no-effect refusal does not clear that uncertainty.

If an effect may have occurred, adapter returns `operation_conflict`/recovery to
re-read or reconcile; it never guesses no effect. Raw stderr is bounded diagnostic
evidence, not parsed domain state.

## 10. Scenario and current-surface requirements

The agent result envelope must pass:

- every Product-memory query result/error assertion;
- every TS1 final-state/communication/prohibited-effect scenario;
- all TS5 stale/version/approval/idempotency variants;
- mutation success without a routine follow-up status call;
- complete empty, explicitly omitted coverage, and unreachable refusal;
- cursor continuation/tampering/cross-operation misuse;
- maximum-byte/page/graph/warning/evidence bounds; and
- malformed stdout, timeout, cancellation, and unknown error-kind rejection.

Unknown outcome/error/recovery discriminants fail schema validation. TS8 owns exact
manifest-digest identity and change evidence; adapters do not accept unknown
variants as generic prose.

## 11. Rejected alternatives

- `success: true|false` with nested errors.
- HTTP-status-only or natural-language-only failures.
- One giant result object with optional fields for every outcome.
- Silent truncation or absent cursor meaning "maybe more."
- Full state after every mutation.
- Routine mutation success requiring another status/show call.
- Generic queue/job IDs without typed version/current step/recovery.
- Inline raw logs, transcripts, screenshots, documents, credentials, or process
  exhaust.
- Adapter-defined error semantics that diverge from core.

## 12. Falsifiers

Reopen this contract when:

- supported agents cannot recover from a typed error without parsing `message`;
- routine successful mutation still requires a follow-up read to choose next action;
- legitimate Product-memory query/TS1 payloads cannot fit bounded pagination;
- the 51,200-byte cap regularly forces pathological extra calls;
- cursor binding prevents legitimate continuation after accepted source changes;
- evidence locators cannot identify required proof without embedding raw content;
- adapters/clients cannot validate the canonical schema consistently; or
- a new accepted operation requires a genuinely distinct outcome/recovery class.

Any new outcome, error kind, or recovery action requires a named scenario and TS8
compatibility treatment. Prose convenience is not sufficient evidence.

## Acceptance criteria

- Given any envelope
  When it is validated
  Then unknown outcome, error, or recovery discriminants are rejected, and no
  `success` boolean exists anywhere.

- Given a result with known omissions or an unavailable required authority
  When the call returns
  Then known omissions are named, and an unavailable authority returns an
  `unreachable` refusal without a data payload.

- Given a requested page that would cross any output bound
  When the core responds
  Then it returns fewer complete items plus a non-null cursor or uses the
  lossless oversized-result transport in §8.2, and a producer refuses an
  over-budget result rather than silently cutting content.

- Given a cursor from one operation
  When another operation, scope, or tampering attempt consumes it
  Then the core returns `invalid_cursor`.

- Given a committed-but-incomplete cross-authority operation
  When the caller inspects it
  Then the outcome is `pending` or `partial` with a versioned operation
  reference and recovery action, never `ok`.

## Verification

The envelope is a per-call property below scenario grain, so every criterion
carries a typed exemption in the record naming the envelope test that proves
the guarantee.

- Criterion 1 is proved by `TestEnvelopeRejectsUnknownVariantsAndFields` and
  `TestEnvelopeRejectsUnknownFieldsAcrossEveryOutcome`
  (`internal/agentcontract/envelope_test.go`).
- Criterion 2 is proved by `TestDispatchWorkRemovalCommitsWithRecordedLinearIssue`
  (`internal/agent/work_removal_linear_test.go`), which checks the named work-pin
  omission, and `TestUnavailableStoreRefusalMarshalsAsUnreachable`
  (`internal/agent/unreachable_envelope_test.go`), which checks the typed refusal
  and payload exclusion.
- Criterion 3's inline bound and producer refusal are proved by
  `TestEnvelopeHasHardSerializedLimit` (`internal/agentcontract/envelope_test.go`),
  `TestMutationResultProducerAcceptsCanonicalPayload` and
  `TestMutationResultProducerRejectsMalformedAndOverBudgetResults`
  (`internal/agent/envelope_test.go`). Byte-bounded pages and continuation are
  proved by `TestFullWorkReadBytePagesEnumerateExactlyOnce` and
  `TestWorkSummaryBytePagesKeepContinuation` (`internal/agent/read_envelope_budget_test.go`).
  Mutation projection, rollback and retained fragments are proved by
  `TestMutationProjectionRequiresRetainedIdentity`,
  `TestMutationResultReceiptFailureRollsBackEffect` and
  `TestMutationResultRetainedBytesScopeAndReplay` (`internal/agent/mutation_projection_test.go`).
  Full-list projection and continuation are proved by
  `TestFullWorkListProjectionMixedEnumeration`, `TestFullWorkListProjectionCursorIntegrity`
  and `TestFullWorkListProjectionMultibyteEnvelopeFit`
  (`internal/agent/work_list_projection_test.go`).
- Criterion 4 is proved by `TestAuthenticatedCursorBindsOperationAndRejectsTampering`
  (`internal/agent/runtime_test.go`).
- Criterion 5 is proved by `TestOutcomeMismatchIsClosedAndCannotDowngrade`
  (`internal/agentcontract/envelope_test.go`).
  Section 12 records the falsifiers for each guarantee.
