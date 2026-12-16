---
{
  "id": "CD-0082",
  "title": "Migration and replacement controls are demand-driven",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "product-root:concord",
  "applies_to_domain_ids": [],
  "product_wide_rationale": "Keeps migration and correction demand-driven without a replacement mission, while preserving current release, maturity, and data-integrity requirements across Domains."
}
---
# CD-0082: Migration and replacement controls are demand-driven

- **Status:** Accepted
- **Date:** 2026-08-29
- **Scope:** Product-wide migration and correction, bounded Domain and work-item
  relations, and data-integrity controls; issue #571
- **Approval:** Operator approved the Product-law cleanup for issue #571 on
  2026-08-29.
- **Approval:** 2026-10-17. Coordinator approval under the operator's delegation
  for [Concord (CON) issue 1063](https://linear.app/sharper-flow/issue/CON-1063).
- **Related:** CD-0006 D1-D2, CD-0222, PM4, and issue #571
- **Preserves:** CD-0222's Domain `replaces` relation; immutable retained schema migrations and the other data-integrity
  controls that keep current state authoritative
  ([CD-0242](CD-0242-knowledge-first-workflows-keep-current-state-not-history.md) D2)

## Context

Current documents treated migration and replacement as a global Product-at-a-time
program. They also described generic replacement state, cutover steps, shadow
requirements, rollback limits, and final-retirement work that no accepted runtime
surface implements or needs.

Migration and correction start from a concrete demand and use an operation
whose scope and evidence fit that demand. No current demand requires an
importer or parallel migration mode.

## Decision

### D1. Migration and correction are demand-driven

Concord does not require a global Product-at-a-time migration policy. It does not
require all Projects to move together, a shadow requirement, a cutover checklist
or state, a rollback prohibition, a final-retirement sequence, or a mandatory
migration record.

When a concrete demand calls for migration or correction, the selected operation
defines its local authority, input, idempotency, provenance, recovery, and native
execution boundary. Concord has no inventory or import utility,
snapshot or harvest contract, or parallel migration mode. Their
implementation, importer-only store probes, and tests of those retired
behaviors are removed, not disabled or retained for compatibility.

Work already imported remains ordinary Concord work. Its identity, intent,
provenance metadata, lifecycle, and Project membership remain unchanged and
readable through ordinary work reads. Retirement performs no schema or data
rewrite. No capability obligation is retired here; each keeps its surviving
owner.

### D2. Readiness follows current Product law

CD-0006 D1 owns Product direction, without a full-successor requirement.
The first-usable floor is defined in
[`floor-readiness.md`](../../docs/floor-readiness.md). Accepted release,
maturity, and development-authority requirements keep their owning records;
migration activity does not prove them or create an adoption gate.

### D3. Bounded existing relations remain

CD-0222's Domain-specific `replaces` relation remains current.

No generic Product, Project, resource, or workflow replacement relation is added
by this decision. The store keeps current state in one transaction per mutation; immutable retained schema migrations, native authority, and the other data-integrity controls remain current ([CD-0242 D2](CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d2-the-store-keeps-current-state-and-finite-snapshots-not-history)).

### D4. Store upgrades have a supported history floor

Concord supports upgrades of existing stores at schema version 199 or later.
Before mutating an older store, Concord refuses it and directs the operator to
the [v67.0.0 bridge release](https://github.com/Sharper-Flow/concord/releases/tag/v67.0.0),
which upgrades it to schema version 199.

A fresh store starts from a literal schema version 198 baseline and applies the
retained migrations. The baseline reproduces the schema and seed rows that
released migrations 1–198 produced, so fresh and upgraded stores reach the same
schema. Released migrations 199 and later remain immutable. A supported store
keeps its existing manifest rows below 199; Concord does not validate their
checksums against retired definitions.

Migration definitions and callbacks for versions 1–198 are removed, with tests
solely of those retired upgrade histories. A test that uses a retired migration
to prove current behavior, such as current-state preservation, integrity checks,
a snapshot before an existing store migrates, or rollback of a failed step, moves to a
retained migration or a synthetic fixture instead. Supported-window upgrade
safety tests remain required.

## Consequences

- Current documents describe migration and correction as local, demand-driven
  operations.

## Rejected alternatives

**Keep a Product-at-a-time migration program.** Rejected because no current
demand requires a global authority transition.

**Add a generic replacement state machine.** Rejected because the accepted
Domain and PM4 relations already own their bounded semantics, while other
endpoint families lack a demonstrated Product need.

**Make shadow, cutover, or retirement a readiness gate.** Rejected because the
activities do not establish accepted release or maturity evidence.

## Verification

- **D1–D3:** Review checks local migration authority, readiness and bounded
  relations against their owning law and the changed operation.
- **D4:** `go_test` anchor `internal/store.TestOpenRefusesStoreBelowSupportedFloor`
  checks the bridge-release refusal and selected unchanged store and host
  properties. `internal/store.TestSchemaFloorFreshManifest` checks the fresh
  migration manifest, and `internal/store.TestSchemaFloorUpgradeFrom199`
  checks the upgrade report from version 199.
  `internal/store.TestSchemaFloorRetainedChecksumsAndAdmission` checks
  retained checksums and acceptance of an old manifest row.
- **D4:** `go_test` anchor `internal/store.TestSchemaBaselinePinMatchesDefinition`
  pins the baseline. Review of each baseline change compares baseline plus
  migration 199 with a fresh store from the bridge release.
