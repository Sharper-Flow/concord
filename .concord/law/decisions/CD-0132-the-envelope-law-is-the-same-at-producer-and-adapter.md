---
{
  "id": "CD-0132",
  "title": "The envelope law is the same at producer and adapter",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "agent-call-boundary",
  "applies_to_domain_ids": [
    "agent-adapter",
    "agent-contract"
  ]
}
---
# CD-0132: The envelope law is the same at producer and adapter

- **Status:** Accepted
- **Date:** 2026-09-11
- **Scope:** The [agent result envelope](../specs/agent-result-envelope.md) and its two validators: the Go
  producer-side validator and the adapter TypeScript validator, and the
  error outcome's carriage of committed refs
- **Approval:** The operator approved the contract in Concord
  work-f0b589d86cab4ccfe4875866 on 2026-09-10, after issue 1039 showed the
  two validators disagreeing on the same envelope.
- **Related:** CD-0040, CD-0075, issue 757, issue 1039
- **Preserves:** Closed-world envelope validation, effect truth on partial
  application, and generated-artifact single-sourcing

## Context

The agent result envelope schema expresses its closed-world rule on `ok`, `partial`, and
`errorOutcome` through `unevaluatedProperties: false`. The Go validator
implemented only `additionalProperties: false`, so it accepted envelopes
the adapter refused. `auditReclaimPostCommitFailure` attached
`changed_refs` to an error envelope without validating it: the audit's
committed writes reached callers only as adapter salvage, and the failure
surfaced as an unrelated `operation_ref` member (issue 1039).

## Decision

### D1. The two validators enforce one law

The Go validator tracks evaluated properties through `allOf`, `anyOf`,
and `oneOf`, and enforces `unevaluatedProperties: false`. Any envelope the
adapter refuses is refused at the producer before it reaches the wire.

### D2. An error outcome may carry committed refs

`errorOutcome` admits `changed_refs`, a changedRef array bounded at 32.
Effect truth on a partially-applied mutation is exactly what
`changed_refs` states; refusing it forced the truth into salvage.

## Verification

- `internal/agent.TestGeneratedContractRejectsUndeclaredAllOfMembers` checks
  producer rejection of an undeclared envelope member (D1).
- `internal/agentcontract.TestEnvelopeRejectsUnknownFieldsAcrossEveryOutcome`
  checks decoding rejects an unknown top-level field on ok and error envelopes
  and an unknown nested error field (D1).
- `internal/payloadschema.TestUnevaluatedRefusalNamesEveryLeftoverField`
  checks rejection of unevaluated properties (D1).
- `internal/agent.TestErrorOutcomeContractAdmitsChangedRefs` checks that an
  error outcome admits a committed reference (D2).
- `adapter/opencode/concord.test.ts#a mutation error preserves committed refs through the adapter boundary`
  checks a simulated core error's changed reference survives the adapter
  boundary (D2).
