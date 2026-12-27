---
{
  "id": "TS6",
  "title": "agent adapter transport contract",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "agent-adapter",
  "applies_to_domain_ids": [
    "agent-contract"
  ],
  "criterion_bindings": [
    {
      "criterion": 1,
      "exemption": "Client registration is an authorization property below scenario grain; see Verification."
    },
    {
      "criterion": 2,
      "exemption": "Client identity and envelope non-exposure are transport properties below scenario grain; see Verification."
    },
    {
      "criterion": 3,
      "exemption": "Single-envelope stdout and malformed-response classification are transport properties below scenario grain; see Verification."
    },
    {
      "criterion": 4,
      "exemption": "Same-key retry is a transport property below scenario grain; see Verification for core replay evidence."
    }
  ]
}
---
# Concord Agent Adapter and Transport Contract (TS6)

> **Status:** **Accepted — binding until superseded.**
> **Accepted by operator:** 2026-08-06.
> **Decision:** TS6; binding input to CD-0005 §6, agent-result-envelope and TS8–TS9.
> **Binding inputs:** CD-0003 short-lived Go CLI/no daemon; accepted TS1–TS5
> contracts; capability-placement native-authority rule; pinned OpenCode 2.4.1
> plugin, tool, session, and configuration source cited in §9.
> **Does not decide:** agent-result-envelope result/error field layout, TS8 digest identity/change
> evidence, TS9 pre-go-live measurements, adapter package/repository name, or UI styling.

## Context

Concord's Go core needs one primary client transport. The binding inputs are
CD-0003's short-lived Go CLI decision, the accepted TS1 through TS5
contracts, the capability-placement native-authority rule, and the official
OpenCode 2.4.1 plugin, tool, session, and configuration source cited in §9.
The thin TypeScript adapter provides the accepted custom tools
through a plugin entry module, with transport to the short-lived CLI and the
host context responsibilities.

## Contract

Every recorded write is one current-row mutation; no event append exists
([CD-0242](../decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md) D2).

Operator questions use the host question tool under CD-0243 or, when the
operator directs it, a comment on the work item's linked Linear issue, as
[workflow-engine-contract §8.1](workflow-engine-contract.md#81-operator-decisions-stay-in-conversation)
admits; neither is a Concord projection or selection envelope. Missing
required context transport still fails closed.

The binding contract is sections 1 through 5: the adapter boundary and its
host responsibilities, the process and transport rules including client
bootstrap, the registration and schema rules including the hidden
TS5 envelope, the consequential-mutation flow, and the adapter
boundary of allowed and forbidden behaviors. Sections 6 through 11 describe
registration, alternatives, evidence, implementation acceptance, and
falsifiers, and carry no obligation.

## 1. Decision

Concord's primary OpenCode integration is a **thin TypeScript adapter**. The
`concord.ts` module defines the generated current tools and adapts calls to
CD-0003's short-lived Go CLI. The `concord-plugin.ts` entry module registers
that surface through OpenCode’s plugin API, following each tool’s manifest `exposure`.
The directory plugin's default export is a plain `{id, setup}` object, and it
imports `@opencode/plugin` only for types. Setup location is never session authority.

The adapter's domain-tool interface has two host-specific responsibilities:

1. register the four direct tools and the on-demand entries through
   `ctx.tool.transform`; and
2. inject session and agent context and the session's current directory into
   TS5's hidden envelope; core resolves the worktree and scope.

The plugin entry also registers only the host runtime hooks that accepted
decisions require. Work context reaches agents through explicit Concord reads
under [CD-0016](../decisions/CD-0016-context-continuity.md), not automatic
per-turn injection. Every domain decision, scope resolution, authorization check,
expected-version check, idempotency decision, recorded write, recovery
state, and result classification stays in the Go core.

## 2. Process and transport

Routine call:

```text
LLM → OpenCode custom tool → `concord.ts`
    → spawn `concord invoke` with argv + JSON stdin
    → short-lived Go process validates/executes
    → one typed JSON result on stdout
    → adapter returns it to OpenCode
```

- Routine call: one short-lived CLI process and one logical core invocation.
- Transport: argv array plus JSON stdin/stdout; never shell interpolation, command
  strings, temporary argument files, or environment-variable payloads.
- Stdout: exactly one agent result JSON envelope. Bounded diagnostics use stderr and cannot
  be mistaken for success.
- OpenCode's execution `signal` propagates abort to the child. The core still reports whether a committed or
  external effect occurred; cancellation never fabricates rollback.
- Caller budget passes unchanged. Unsupported budgets receive a typed core refusal.
- SQLite operations finish in-process as atomic versioned mutations.

No adapter-owned daemon, worker, database connection pool, HTTP server, IPC socket,
or background reconciliation loop exists.

### 2.1 Client registration

The adapter carries no bearer credential and runs no bootstrap handshake. Every
domain call is one short-lived `concord invoke`. The core authorizes each call
from the registered client policy and the repository the envelope names. It
refuses a client that is not active. Session and path fields carry no
authority of their own.

This protects the model/tool-call boundary and rejects unregistered clients. Concord's
local single-installation threat boundary still trusts the OS account, OpenCode process,
installed adapter; arbitrary code already controlling
that account/process is outside Concord's authority model.

## 3. Registration and schemas

The adapter registers each tool marked `direct` under its canonical
`concord_*` name, with `codemode: false`, no namespace, and its
request-wrapped schema. For each tool marked `on_demand`, it registers one
entry per operation, except `workflow_action`, which has one entry per action.
The entry uses the operation name or action ID in the `concord` namespace.
OpenCode owns discovery. Agents look up the full entry path with
`search({ query: "concord.<name>", limit: 1 })`. Concord adds no search or catalog tool.

An entry is not an additional tool or alias. It presents the existing closed
input schema without the request wrapper, operation selector, or fixed action
selector. The adapter restores the fixed selectors and dispatches the canonical
tool and operation through the same transport. OpenCode filters the entries
by the canonical tool’s permission; the adapter enforces the canonical role
guard before transport. A role denied a tool cannot find or call its entries.

Descriptions and strict discriminated schemas are generated or verified from one
canonical contract shared with Go validators. TypeScript may perform structural
parsing required by OpenCode; it cannot maintain divergent semantic validation or
invent defaults absent from the core contract.

Generated-contract parity, published-schema conformance tests, and the pinned-host
declaration typecheck own schema verification, and each stays required. The
contract checker runs no separate host schema probe or host permission-merge
probe.

Direct contract-request authoring descriptions expose the accepted shape and a minimal illustrative example for each constrained field. The generator derives both from the canonical schema, including referenced and composed constraints, and validates each example against that field's effective schema. Examples are not defaults, real entity identities, approvals, or evidence, and do not promise admission by a pinned workflow or a live registry. No separately maintained field-specific format or example table owns this guidance.

Every model-visible Concord tool input exposes its enforced numeric, string-length, byte-length, collection-cardinality, and object-property-count minima and maxima before the first call. On-demand entries use the host’s signature for rendered constraints and attach guidance for constraints the signature omits, including UTF-8 byte bounds. They preserve authored guidance without duplicating generated shape text or examples. Guidance states each bound's value, count unit, and endpoint inclusion. It derives from the effective canonical contract, including references and composed constraints; branch-specific bounds remain labeled by branch. A host signature's omission of a schema keyword does not waive this obligation. The same schema-derived guidance mechanism serves contract requests and other tool inputs; no separately maintained field-specific bound table owns the descriptions. Publication and enforcing validators must agree on values and count units. Descriptions introduce no defaults, authority, evidence, or workflow admission.

The TS5 envelope is not model-visible. Execute receives `agent`, `sessionID`,
`messageID`, and `signal`. On every call the adapter reads
`ctx.session.get({ sessionID })` and uses `location.directory`; a failed read or
absent directory fails closed. It sends context beside domain input. Core resolves the worktree
and stable Project/Product identity and rejects untrusted/stale assertions.

The adapter reads and holds no private client key. It sends the registered
`client_ref`, an identifier rather than a secret, to the core. Correctness never
depends on restoring adapter state.

## 4. Consequential mutations

Consequential mutation flow:

1. The adapter sends the canonical request with a stable idempotency key.
2. Core validates the declared action, payload, authenticated identity, current
   state, scope and expected version before any effect.
3. Core returns the typed refusal with its pinned facts, or executes and
   returns the durable-operation state.

The adapter adds no authorization of its own. Operator answers are quoted in
ordinary step records; the adapter does not turn prose into an actor or grant.
Question projections, withholding fields, semantic choices and human context
digests are not part of the transport contract.

Release must pin `@opencode/cli@2.4.1` and `@opencode/plugin@2.4.1` and verify
their exact tool-context field names.
Missing or drifted behavior fails consequential mutations closed — never
approval prose or `approved: true`.

## 5. Adapter boundary

### Allowed

- register the generated tool surface and strict schemas according to manifest exposure;
- capture documented OpenCode execution context;
- serialize one canonical request and parse one canonical response;
- propagate cancellation and caller budget;
- classify malformed/non-JSON CLI output as transport failure; and
- attach adapter/client identity for audit only.

### Forbidden

- steer host sessions or tool availability, render closure receipts, or inject
  completion text or notices outside the envelope
  ([CD-0084 D5](../decisions/CD-0084-tool-results-are-host-tool-results.md#d5-the-host-owns-sessions-and-tool-availability-the-agent-writes-completion));
- open SQLite or git authority directly;
- derive Product scope or trust from path;
- authorize or choose idempotency outcome;
- implement lifecycle, relation, membership, recovery, or native-system
  rules;
- cache Product/work state;
- rewrite typed core errors into guessed success/prose;
- retry mutation with a new idempotency key;
- execute GitHub/cloud/database/service-manager operations; or
- expose internal CLI commands as tools.

The adapter may retry one failed transport attempt only when no typed core response
was received, using the same request and idempotency key. Core decides whether the
retry returns a prior result, resumes a durable operation, or executes.

## 6. Plugin entry and transport module

`concord-plugin.ts` owns registration and the host hooks required by accepted
decisions. `concord.ts` stays transport-only and reads the host session directory
per call for authenticated Project resolution under
[CD-0104 D1](../decisions/CD-0104-a-session-worktree-is-its-actual-directory.md#d1-the-sessions-worktree-is-the-directory-it-runs-in).
One session `context` hook carries the agent-switch notice.

Native Task is the host's own surface. Concord adds no authorization,
packaging, completion readback or recovery bridge for it (CD-0242 D6).

## 7. Why not MCP

OpenCode supports local/remote MCP and automatically adds their tools. Its official
docs warn that MCP tools consume context and large sets can exceed context limits.

MCP is rejected for v1 because:

- no concrete second client exists;
- CD-0003 selects short-lived CLI and forbids a persistent MCP daemon/server;
- custom tools provide strict schemas and primary-client context;
- MCP adds process lifecycle, config, timeout, and context failure modes; and
- generic MCP auth does not replace TS5 scope, capability authorization, or idempotency.

The JSON CLI contract is the stable internal client boundary. A future concrete
client may add another thin adapter. Persistent MCP requires TS8/TS9 comparison and
explicit CD-0003 D2 reconsideration. It must preserve the same seven semantics.

## 8. Alternatives

| Candidate | Decision |
|---|---|
| Agent calls CLI via `bash` | Rejected: loses schemas, hidden TS5 context, and selection reliability. |
| Thin plugin entry with shared `concord.ts` transport | **Selected:** generated tool registration and accepted host runtime hooks; domain authority stays in Go. |
| Seven tool files + shared library | Viable but rejected: more deployment/naming surface with no gain. |
| Local/remote MCP | Rejected for v1: no second client, extra context/lifecycle, no-daemon conflict. |
| TypeScript core/SQLite access | Rejected: second authority/validator. |
| FFI/WASM/native addon | Rejected: needless distribution/crash complexity. |

## 9. Evidence

- Tool context and execution signal:
  [plugin tool source](https://github.com/anomalyco/opencode/blob/6f0514052a3c859894ad01bb14cc14dda1e44b96/packages/plugin/src/promise/tool.ts#L11).
- Plugin registration and session hooks:
  [plugin source](https://github.com/anomalyco/opencode/blob/6f0514052a3c859894ad01bb14cc14dda1e44b96/packages/plugin/src/promise/plugin.ts),
  [session source](https://github.com/anomalyco/opencode/blob/6f0514052a3c859894ad01bb14cc14dda1e44b96/packages/plugin/src/promise/session.ts).
- Permissions use `allow|ask|deny`, input patterns, and per-agent overrides:
  <https://opencode.ai/docs/permissions/>.
- MCP local/remote behavior and context caveat:
  <https://opencode.ai/docs/mcp-servers/>.

## 10. Implementation acceptance

Before release, prove:

- all seven names/schemas match canonical registry and Go validators;
- wrong-client, inactive-client, and wrong-worktree invocations fail closed;
  registered key rotation/revocation takes effect;
- directory/worktree/session/agent reaches core scope correctly;
- the adapter holds no private client key and sends the registered client identifier;
- changed-input and version-mismatch rejection;
- cancellation before/after commit reports authoritative outcome;
- malformed stdout/stderr, missing binary, timeout, and crash never report success;
- transport retry reuses idempotency key;
- adapter reload leaves no canonical state and the next call recovers; and
- measured spawn overhead stays within budget.

## 11. Falsifiers

Reopen TS6 when:

- custom-tool context cannot populate the TS5 envelope without model plumbing;
- adapter lifecycle/crash risk exceeds an alternative transport in measured runs;
- spawn overhead fires CD-0003 reversal;
- a concrete second client requires portable transport; or
- OpenCode adds a simpler external-binary tool adapter preserving schema, context,
  permission evidence, and cancellation.

Any replacement preserves one core authority, seven semantics, hidden verified
context, operation-bound authorization, same-key retries, and native-system ownership.

## Acceptance criteria

- Given a registered client and an invocation envelope
  When the core authorizes the call
  Then the client and its key must both be active, and an unknown client,
  inactive key, or unresolvable worktree fails closed.

- Given a registered client and its envelope
  When the model sends a tool call
  Then the adapter reads and holds no private client key, sends the client
  identifier to the core, and the TS5 envelope never enters model-visible
  arguments, logs, artifacts, or output.

- Given a CLI invocation that completes
  When stdout returns
  Then it carries exactly one agent result envelope and malformed output classifies as
  a typed transport failure, never success.

- Given a failed transport attempt with no typed core response
  When the adapter retries
  Then it reuses the same request and idempotency key, and never retries a
  mutation with a new key.

## Verification

- `cmd/concord.TestCLIEndToEndRegistersClientAndInvokesRead` checks a
  registered client can invoke a read and its stdout decodes as one valid
  envelope (criteria 1 and 3).
- `internal/agent.TestAuthorityRefusalsCarryTheUnauthorizedKind` checks a
  missing client and other authority failures produce an unauthorized error
  (criterion 1).
- `cmd/concord.TestInvokeRejectsUnknownFieldWithoutEcho` checks that a rejected
  unknown field's value is absent from stdout and stderr (criterion 2).
- `adapter/opencode/concord.test.ts#a native subagent call preserves ordinary caller grants without an ancestry read`
  checks that the request envelope carries the client identifier (criterion 2).
  Review of the adapter transport and credential module carries the no-private-key
  rule because the adapter has no private-key input to exercise in a test.
- `adapter/opencode/concord.test.ts#I/O, malformed, timeout, and cancellation outcomes remain schema-valid`
  checks malformed read responses, including multiple JSON values, produce
  schema-valid error envelopes (criterion 3), and that I/O and malformed-response
  failures report no effect and direct `retry_same_request` (criterion 4).
- `internal/agent.TestDispatchIdempotentReplaySurvivesAmbientScopeDrift`
  checks core replay of the same request after scope drift returns the original
  result without another effect and rejects changed input under the same key
  (criterion 4).
