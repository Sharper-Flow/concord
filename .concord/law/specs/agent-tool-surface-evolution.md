---
{
  "id": "TS8",
  "title": "agent tool surface evolution",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "agent-evolution",
  "applies_to_domain_ids": [
    "agent-adapter",
    "agent-call-boundary",
    "agent-contract"
  ],
  "criterion_bindings": [
    {
      "criterion": 1,
      "exemption": "cmd/concord.TestManifestMismatchDoesNotCreateStore checks refusal of a mismatched invocation without creating the store."
    },
    {
      "criterion": 2,
      "exemption": "scripts/check-json.py runs the generator's drift check; review decides whether hand-maintained copies claim authority."
    },
    {
      "criterion": 3,
      "exemption": "cmd/concord.TestManifestMismatchDoesNotCreateStore checks refusal before store creation. The adapter checks a different returned digest."
    },
    {
      "criterion": 4,
      "scenario": "AJ5-resolve-domain-overlap"
    }
  ]
}
---
# Concord Agent Tool Surface Identity and Change (TS8)

> **Status:** Accepted and binding until superseded.
> **Decision:** TS8.
> **Current boundary:** Concord is pre-go-live. The current agent surface has one
> generated manifest and one identity: its exact manifest digest.

## Context

The agent surface needs one identity and one change law. The binding inputs
are the accepted TS1 through TS6 and agent-result-envelope contracts and CD-0042's rule making the
generated current manifest the only pre-go-live surface identity. Concord is
pre-go-live: the current surface has one generated manifest whose exact
digest is its identity.
## Contract

Operator consent follows [CD-0243 D7](../decisions/CD-0243-four-roles-and-six-operator-approval-classes.md#d7-the-remaining-owners-use-the-same-approval-boundary)
throughout this record, including tables and acceptance criteria.
Other admission, safety, evidence, and historical-pin requirements remain required.
No replay evidence exists; surface-change evidence is bound to its subject
([CD-0242](../decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md) D2 and D8).

CD-0013 D11 determines which overlap answers require consent; all retain exact work/version and judged-content authority. Changed contracts and projections derive from one canonical source under [CD-0242 D14](../decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d14-generated-contracts-derive-from-one-source), with no workflow-definition version retained for history. Sections 1–3 govern current manifest identity and fail-closed digest matching; [CD-0242 D8](../decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d8-evidence-is-captured-by-its-producer-and-bound-to-its-subject) owns subject-bound evidence.


The binding contract is sections 1 through 3: the canonical manifest as the
only source of agent-visible surface, the change rule before go-live with its
four required evidence elements and the named domain-overlap proof, and
digest failure and exposure. Section 4 records the first-go-live
trigger that must define the future compatibility law; section 5 records
evidence and falsifiers, and carries no obligation.
## 1. Current contract

The canonical manifest is the only source for agent-visible tools, operations,
strict schemas, capabilities, consequences, bounds, exposure, and generation. It generates
the Go and TypeScript contracts, JSON schemas, fixtures, tests, and documentation
fragments. Generated outputs are checked for drift; hand-maintained copies are not
authoritative.

Every invocation, session-boot packet, and result envelope binds the exact
manifest digest. A digest mismatch fails before a domain effect. There is no surface
version, version range, envelope-version negotiation, down-conversion, alias, or
fallback meaning. Schema, record, workflow, session, and release versions remain
where they identify real current formats or builds; they are not agent-surface
compatibility identities.

The manifest defines seven tools and their operations. Its `exposure` determines
which tools are always visible. Agents load the on-demand operations and actions
through OpenCode’s own discovery. Concord adds no search or catalog tool; one
entry presents one existing operation or action, not a new tool or alias. Roles
denied a tool cannot find or call its entries. The adapter owns host context and
transport; the Go core owns authority, transactions, and consequences.

## 2. Change rule before go-live

The primary path changes directly. When the accepted surface changes, remove
replaced fields, negotiation branches, aliases, migration hints, obsolete replay
paths, and prose that existed only for the old development shape. Keep historical
decision and research records readable, but do not keep runtime compatibility code
for hypothetical pre-go-live clients.

Each surface change must provide:

1. a named deterministic product-memory-query/TS1 scenario or executable reproduction showing the
   problem and the passing outcome;
2. the canonical manifest and generated artifacts updated together;
3. strict schema, generated-drift, negative-input, authority, transaction, and
   conformance evidence; and
4. explicit operator acceptance when the change alters Product authority or
   consequence.

The named domain-overlap proof is
`AJ5-resolve-domain-overlap`, bound to
`internal/agent.TestAgentJobsCorpus`, scenario `AJ5-resolve-domain-overlap`. It proves that an ordinary
relation does not grant overlap authority, that `resolve_overlap` resolves
overlap pinned to both work and workflow-contract versions. Operator consent for
an overlap resolution is conversational and follows
[CD-0243 D2](../decisions/CD-0243-four-roles-and-six-operator-approval-classes.md#d2-the-operator-approves-six-classes-of-decision);
the call consumes no stored approval.

## 3. Digest failure and static loading

The adapter sends the digest from its generated manifest. Core accepts only an
exact match with its generated current manifest. Unknown or mismatched digests
produce a typed fail-closed result before any domain call. The adapter also
reports a transport failure when a core envelope carries a different manifest
digest; it never guesses a contract or accepts unknown variants.

OpenCode registers the generated exports when a session starts. Only direct tool
schemas enter the standing request; on-demand entry schemas load on lookup.
A changed manifest requires regenerating the adapter and starting a session
with the matching digest. This is a build/session fact, not a compatibility window.

## 4. First-go-live trigger

Concord remains pre-go-live until an accepted operator decision names the first
supported release, client and model populations, and compatibility cohort. A tag,
installer, or development release does not create that obligation.

That first go-live decision must also define the future compatibility law:

- the contract identity exposed as a supported promise;
- whether semantic version labels add information beyond the manifest digest;
- supported populations and support periods, if any;
- migration and removal rules, if any; and
- evidence required to add, change, or remove a supported operation.

Until that decision, no implementation or living contract may prebuild those
policies.

## 5. Evidence and amendment

TS8 depends on the agent-surface contracts' deterministic jobs, strict schemas, authority boundaries,
transaction proofs, and envelope rules. TS9 defines the pre-go-live evidence
contract; it does not add a model-trial release gate. Operator acceptance remains
the authority for Product-consequence changes.

Reopen TS8 only when one generated manifest cannot express the current surface
without lossy exceptions, a concrete accepted client requires a different identity,
or the declared exposure cannot safely support a current operation. Any amendment keeps
one generated source, exact digest binding, strict unknown-input rejection, and
fail-closed authority.

## Acceptance criteria

- Given any invocation, session-boot packet, or result envelope
  When the core checks identity
  Then it binds the exact manifest digest and a mismatch fails before any
  domain effect, with no fallback meaning.

- Given a changed accepted surface
  When it lands
  Then the canonical manifest and every generated artifact update together,
  and hand-maintained copies hold no authority.

- Given an invocation digest that does not match the core's current manifest
  When a call arrives
  Then the core refuses with `unauthorized` before any domain call, with effect
  `none` and recovery `contact_operator`; the message tells the session to restart.
  When the adapter receives a valid core envelope with a different manifest digest,
  it returns `transport_failure` with adapter reason `manifest_mismatch`, effect
  `none`, and recovery `contact_operator`; the message names both digests and
  tells the session to restart (CD-0257 D3).

- Given a domain-overlap resolution request through an ordinary relation
  When the agent attempts it
  Then the ordinary link writes no overlap authority; only the version-pinned
  `resolve_overlap` resolves it, and operator consent is conversational
  under CD-0243 D2 and D7.

## Verification

- `cmd/concord.TestManifestMismatchDoesNotCreateStore` checks that a
  mismatched invocation returns an unauthorized error with effect `none`,
  recovery `contact_operator` and a restart message, and does not create the
  store (criteria 1 and 3).
- `scripts/check-json.py` runs the generated-artifact drift check. Review
  decides whether hand-maintained copies claim authority (criterion 2).
- `adapter/opencode/concord.test.ts#a read answered by a newer core contract is typed as version skew`
  checks that a read answered with a different digest reports
  `transport_failure` with reason `manifest_mismatch`, no effect,
  `contact_operator` recovery, a restart message and both digests
  (criterion 3).
- Scenario `AJ5-resolve-domain-overlap` checks that an ordinary relation is
  refused without writes and that an unsigned sequencing resolution records
  the directed relation and contract versions. Conversational consent follows
  CD-0243 D2 as conduct (criterion 4).
