---
{
  "id": "TS5",
  "title": "agent call context contract",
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
      "exemption": "Mutation ambiguity is below scenario grain; see Verification for refusal evidence."
    },
    {
      "criterion": 2,
      "exemption": "Context freshness is below scenario grain; see Verification for refresh and refusal evidence."
    },
    {
      "criterion": 3,
      "exemption": "Replay across scope drift is a dispatch property; see Verification for the tested scope."
    },
    {
      "criterion": 4,
      "exemption": "Cross-scope authorization is an envelope property; see Verification for capability evidence."
    }
  ]
}
---
# Concord Agent Call Context, Authorization, and Idempotency (TS5)

> **Status:** **Accepted — binding until superseded.**
> **Amended:** 2026-10-18.
> **Accepted by operator:** 2026-08-06.
> **Decision:** TS5; binding input to CD-0005 §5, TS6, agent-result-envelope, and TS8–TS9.
> **Binding inputs:** PM2 global local authority, PM5 Product/Project/work
> membership, accepted TS1–TS4 job/tool contracts, CD-0003 short-lived CLI, and
> Concord's ambient-context/native-authority constraints.
> **Does not decide:** transport/adapter implementation (TS6), result/error field
> layout ([agent result envelope](agent-result-envelope.md)), manifest identity/change evidence (TS8), measurement evidence (TS9), user-interface
> rendering.

## Context

Every tool call needs one typed scope, authorization, and idempotency
envelope. The binding inputs are PM2 global local authority, PM5 membership
semantics, the accepted TS1 through TS4 contracts, CD-0003's short-lived CLI,
and the ambient-context native-authority constraints. This record fixes the
call envelope fields, ambient context resolution and freshness, the principal
and capability model, human consent, expected versions, and
idempotency.
## Contract

The binding contract is sections 1 through 8: the typed call envelope,
ambient context resolution including ambiguity and explicit scope, context
freshness, principal and authorization with the capability classes, human
consent, expected versions, idempotency with its key and replay
contract, and request identity and audit. Sections 9 through 11 record
scenario requirements, rejected alternatives, and falsifiers, and carry no
obligation.
## 1. Decision

Every Concord call carries one **typed call envelope** beside its tool-specific
domain input. The model does not repeatedly supply routine path, trust, actor, or
session fields. The accepted adapter/host derives them from authenticated client and
repository context; the Go core re-resolves and validates them on every short-lived
invocation.

The envelope contains:

```text
schema_version
request_id
client_ref
principal_ref
session_ref
agent_ref
directory                  # git host path; scope is re-derived from it on every call
worktree
ambient_project_id
selected_product_id?       # absent while unresolved/ambiguous
scope_version
idempotency_key?           # required for mutation; absent for reads
```

Tool-specific inputs continue to carry stable work/Project/Product IDs and expected
entity versions where the requested intent needs them. Filesystem paths, repository
names, display names, URLs, and trust booleans never confer scope or authority.

There is no mutable protocol session and no ambient state held by a daemon. The
envelope is a self-contained scope assertion over PM2's durable authority. A cached
envelope may save resolution work, but the core treats its IDs/version as assertions
to verify—not authority to trust.

## 2. Ambient context resolution

### 2.1 Establishment

At client/session entry, the accepted host resolves the current repository through
its stable Project locator, then asks the core for:

- `ambient_project_id`;
- all owning Product candidates;
- `selected_product_id` when ownership is singular or an operator explicitly
  selects one; and
- `scope_version`, the current Product↔Project membership/version watermark used
  for that resolution.

The watermark covers every Product↔Project link of each Product that owns the
ambient Project. Adding, removing, or changing a sibling membership changes
`scope_version`.

The model receives the resolved Product/Project summary as context, not a path it
must thread through every call. TS3 `concord_product_view.resolve` remains available
when the agent needs to inspect or change the explicit Product selection.

### 2.2 Ambiguity

If one Project belongs to multiple Products, `selected_product_id` remains absent.
Any Product-scoped operation returns typed `ambiguous_scope` with bounded candidates
until the caller selects a stable Product ID. Project-local identity alone never
silently chooses a Product, and primary membership is not an ambiguity tiebreaker.
A selected Product must be in the trusted client's Product scope and must own
the ambient Project.

### 2.3 Explicit scope

Routine calls use the selected ambient Product. Explicit stable scope is accepted
only when the intent itself requires it:

- resolving ambiguity;
- reading another authorized Product;
- creating or changing explicit multi-Project/cross-Product work membership; or
- acting on a stable work ID whose derived Product scope must be verified.

There is no generic `target_path`, `target_confirmed`, or `trust_remote` argument.
Cross-Product mutations require an explicit complete membership/resulting-scope
intent plus the `cross_scope` capability. The core derives Product scope
from PM5 memberships and returns it; callers never store Product copies on work.

## 3. Context freshness

The core compares `scope_version` with current membership authority on every call.
Mutation admission re-reads current Product authority before permitting an effect.

- **Current:** execute normally.
- **Outdated but semantically unchanged:** a read may execute and returns the new
  scope version with explicit `context_refreshed`; a mutation fails `stale_context`
  before any effect.
- **Changed ownership, selected Product no longer valid, or newly ambiguous:** all
  Product-scoped calls fail with typed `stale_context` or `ambiguous_scope` and the
  current bounded candidates/recovery action.
- **Unreachable authority:** fail `unreachable`; never authorize from cached scope.

This gives safe read ergonomics without allowing a stale mutation target. Source
freshness remains separate: a current scope can still point at stale or incomplete
data, which reads handle under the [Product-memory query contract](product-memory-query-contract.md).

## 4. Principal and authorization

### Additive trusted-client policy changes

`client-policy-update` replaces the complete capability, Product, Project, and
agent-scope arrays and restates the principal. `client-policy-expand` widens an
active trusted client policy by union. Every stored grant survives unchanged,
and the stored principal is untouched. Changing a principal uses the replace
verb, not expansion.

An expansion that names an unknown capability, an oversized entry, or a union
past a policy bound refuses typed and leaves the stored policy unchanged.
Replaying the same expansion applies no further change; an expansion with no
additions changes nothing. The client-policy tests must prove preservation of
every existing grant, unchanged principal, idempotency, and refusal without
partial changes. These safeguards apply independently of any migration use.

### 4.1 Principal source and authorization

Authorization is computed on every invocation. There is no bearer token. The
core reads the trusted client record named by `client_ref` and refuses unless
the client and its key are both active. The attributable human, agent, or
delegated automation principal comes from that record. `principal_ref` in the
envelope is optional corroboration: when present it must equal the client's
principal, and a mismatch is refused.

Capability classes and the allowed Product scope come from the registered
client policy. The core resolves `directory` and `worktree` to a Project and
reads the current scope version. The policy Project list bounds which Project a
session may resolve from, and the resolved Project must belong to a Product the
policy authorizes. Every Product in the policy is authorized. Project authority
follows current Product membership, and holds every Project in every authorized
Product, including every current Project in the selected Product. The resolved
Project anchors the ambient Product selection and does not limit authority to
that Project. Explicit Project policy entries do not replace current Product
membership as the source of Project authority.

Removing a sibling membership removes the authority that membership grants on
the next invocation. The core refuses a mutation that names a Project outside
the authorized Product scope before any effect.

Tool input cannot name or impersonate a principal, widen scope, or add
capabilities. `manifest_digest` must equal the core's generated manifest digest,
so a stale or forged surface is refused.

`client_ref` identifies the calling integration for audit and is not
independent authority. Model name, prompt text, or an agent-asserted role
confers no authority.

### 4.2 Core-owned policy

The core authorizes the tuple:

```text
principal × tool operation × resolved Product/Project/work scope × consequence class
```

Operation definitions declare their required capability in core
code generated from the same canonical contract used by adapters. Plugin prose,
tool descriptions, instructions, and caller booleans cannot weaken it.

The initial capability classes are deliberately small:

| Capability | Permits |
|---|---|
| `product_read` | TS3 reads in authorized Product scope |
| `work_define` | capture/revise non-consequential work intent |
| `work_transition` | lifecycle/workflow actions whose own obligations pass |
| `work_relate` | membership/relation mutations in authorized scope |
| `cross_scope` | explicit mutation spanning outside selected ambient Product |

These are policy capabilities, not roles, assignments, or new agent tools. A
principal receives only the capabilities its trusted client policy declares.
Product/Project restrictions are evaluated in addition to capability class.

## 5. Human approval

Operator consent is conversational, governed by CD-0243 D2's six operator
approval classes: when a class applies, the agent asks the operator in
conversation and records the answer in the existing work record; when no class
applies, no ask is owed.

Authorization is the trusted client's capability scope plus
the core's own admission checks.

Rejected consent forms:

- `approved: true`, `target_confirmed`, or other self-asserted booleans;
- natural-language approval copied into a tool argument;
- consent inferred from an earlier unrelated action or chat message; or
- an adapter-only permission check with no core validation.

## 6. Expected versions

Every mutation of an existing canonical entity carries its expected version.

- `revise_intent`, lifecycle, and workflow actions carry the work version.
- membership replacement carries the work version.
- relation link/unlink carries every affected endpoint version.
- capture has no prior entity version but requires idempotency.

Version mismatch fails before any effect and returns current
version plus safe reread/retry guidance under the [agent result envelope](agent-result-envelope.md). The core never silently rebases a
mutation onto newer state.

## 7. Idempotency

### 7.1 Key contract

Every mutation requires a caller-stable `idempotency_key`; reads use only
`request_id`. The trusted orchestrator/client creates the key for one logical intent
and reuses it for every transport retry or recovery of that intent. Randomly
generating a new key on each network attempt is invalid client behavior.

The core first looks up deduplication by the immutable tuple:

```text
principal_ref × tool × operation × idempotency_key
```

This lookup occurs before deriving a new scope for a retry. On first authorization,
the record stores the canonical request digest, immutable authorized-scope snapshot,
accepted event/durable-operation reference, and latest result identity. The request
digest excludes transport-attempt fields (`request_id`, refreshed context version)
but includes all domain inputs, explicit scope selection, expected entity versions,
and the consequence-bearing scope selection.

### 7.2 Replay behavior

Idempotent request replay returns the committed result; no event replay exists
([CD-0242](../decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md) D2).

- Same key + same canonical request digest: re-authorize the caller against the
  original authorized scope, then return the original committed result or current
  durable-operation state; create no new effect. Later membership drift cannot make
  the retry miss its original record.
- Same key + different digest: fail `idempotency_conflict`; create no effect.
- Original attempt not committed: a retry may execute normally.

Idempotency identity remains reconstructable for as long as the referenced
recorded mutation or durable operation remains authoritative. No short time to live (TTL) may make a valid
retry duplicate a durable effect.

The replay window is the lifetime of that authority, not a calendar duration.
A durable operation can own the committed result without a duplicate response
copy in the replay index. Removing that copy must preserve the original scope,
request digest, result classification, evidence, and no-second-effect guarantee.
Every replay path reads the same authoritative result owner.

Legacy idempotency records written before response snapshotting may replay the
valid, complete original result from its retained result owner with no new
effect. That owner is the replay index copy, or the durable operation when the
index copy is a placeholder. A legacy mutation result is unrecoverable when its
record retains neither an original WorkPin nor facts establishing a permitted
omission under [CD-0113](../decisions/CD-0113-mutation-results-carry-a-workpin.md),
or when a placeholder's durable operation no longer exists. The core must not
reconstruct or substitute a subsequent pin, invent omission facts, or treat the
missing owner as an uncommitted attempt. Replaying such a record returns
`malformed_response` with `contact_operator`, `retry_safe=false`, and
`effect_state=possible`. The refusal states which original fact was not
retained and directs the caller to inspect current state through
`concord_work_trace.resume` (or `concord_work_browse.list` scoped to the work
IDs when the work is no longer resumable). Current-state inspection does not
reconstruct the original response or authorize repeating the mutation.

## 8. Request identity and audit

`request_id` is unique per transport attempt and links logs/metrics. It does not
deduplicate. Recorded mutations and durable operations record principal, client,
request ID, idempotency identity, resolved
scope/version, and resulting entity versions.

Sensitive credentials, raw prompt text, and process exhaust are
not copied into Product memory. References identify protected evidence held by its
own authority.

## 9. Scenario requirements

TS5 adds/requires these variants in the TS1 runner:

| Scenario | Passing oracle |
|---|---|
| Singular ambient Project | Product resolves without model-supplied path/scope fields. |
| Shared Project | Mutation blocks with bounded candidates; no Product guessed. |
| Stale unchanged context read | Read succeeds with explicit refreshed context version. |
| Stale context mutation | No effect; current scope/version and recovery returned. |
| Wrong/cross Product | No silent mutation; explicit scope plus valid `cross_scope` capability required, otherwise `unauthorized`. |
| Missing/spoofed principal | Mutation denied; caller cannot self-assign identity. |
| Duplicate delivery | Same key/digest returns same result/effect count; changed digest conflicts. |

## 10. Rejected alternatives

- Repeating filesystem target paths and trust booleans in every tool schema.
- CWD/repository name as unverified authority.
- Mutable server-session context or adapter cache as the only scope truth.
- Product IDs copied onto work instead of PM5-derived scope.
- Silent context refresh for mutations.
- Role strings or model identity supplied by the agent.
- Plugin-only authorization.
- Request IDs used as idempotency keys.
- Expiring deduplication before the underlying durable effect can no longer replay.
- Silent last-write-wins on version conflict.

## 11. Falsifiers and amendment rule

Reopen TS5 when:

- the accepted primary client cannot inject an authenticated envelope without
  exposing routine plumbing to the model;
- context resolution cannot remain correct across shared/cross-Product Projects;
- Product-wide default client scope proves too broad for least-privilege operation;
- unchanged stale-read refresh causes a demonstrated authority error;
- idempotency records become the dominant retained-state cost; or
- a supported non-OpenCode client requires a different principal/context proof that
  cannot map to this logical envelope.

Any amendment must preserve core-owned authorization, explicit cross-scope intent,
expected-version conflict detection, and durable retry
identity.

## Acceptance criteria

- Given a Project owned by multiple Products
  When a Product-scoped mutation dispatches without an explicit selection
  Then the core blocks it with typed `ambiguous_scope` and bounded candidates
  before any effect.

- Given a scope version outdated but semantically unchanged
  When a read and then a mutation dispatch
  Then the read executes with an explicit refreshed context version and the
  mutation fails `stale_context` before any effect.

- Given the same idempotency key replayed after ambient scope drift
  When the retry dispatches
  Then the core returns the original committed result with no new effect, and
  a changed digest fails `idempotency_conflict`.

- Given a mutation spanning outside the selected ambient Product
  When it dispatches
  Then the core requires the `cross_scope` capability or returns `unauthorized`,
  and self-asserted booleans never authorize.

## Verification

- Criterion 1: scenario `AJ1-ambiguous-product` checks read-side refusal
  and candidate IDs. `internal/agent.TestAmbiguousProductRefusesMutationBeforeEffects`
  checks mutation refusal and unchanged current rows and receipts.
- Criterion 2: `internal/agent.TestStaleUnchangedScopePermitsReadAndRejectsMutationBeforeAnyEffect`
  checks a successful stale read with a `context_refreshed` warning, then
  a `stale_context` mutation refusal without an effect sequence change.
- Criterion 3: `internal/agent.TestDispatchIdempotentReplaySurvivesAmbientScopeDrift`
  checks the original capture result and unchanged effect sequence on replay
  after envelope scope-version drift, and a changed-digest conflict.
- Criterion 4: `internal/agent.TestDispatchCrossProductCaptureKeepsCapabilityWithoutConsent`
  checks a shared-Project capture is denied without `cross_scope` and succeeds
  with it, retaining both Products in the authorized scope snapshot.
- `internal/agent.TestSameProductSiblingMembershipMutationNeedsNoConsent`
  checks that a same-Product sibling mutation succeeds and sets the work's
  membership to the sibling Project (§4.1).
- `internal/agent.TestSharedProjectStaysAmbiguousUntilProductSelected` checks
  that an unselected shared Project is ambiguous and that either of the fixture's
  owning Products can be selected (§2.2).
- `internal/store.TestScopeVersionMovesWhenProductMembershipChanges` checks that
  adding a sibling changes `scope_version` (§2.1).
- `internal/agent.TestProjectOutsideAuthorizedProductRefusesBeforeEffect`
  checks that a removed sibling mutation is refused with a stale or refreshed
  scope version and leaves the work version unchanged (§3, §4.1).
- `internal/agent.TestRemovedProjectLosesAuthorityOnNextInvocation` checks that
  the next invocation excludes a removed sibling from its derived Project scope
  (§4.1).
