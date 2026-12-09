---
{
  "id": "CD-0139",
  "title": "Unstamped builds isolate store migration",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "durable-authority",
  "applies_to_domain_ids": [],
  "law_relations": [
    {
      "kind": "refines",
      "target_id": "CD-0257"
    }
  ]
}
---
# CD-0139: Unstamped builds isolate store migration

- **Status:** Accepted
- **Date:** 2026-09-12
- **Scope:** Schema migration behavior for an unstamped development build
- **Approval:** The operator approved this decision for the development-store isolation fix.
- **Related:** CD-0002, CD-0082, CD-0257
- **Preserves:** Stamped release migration behavior and the existing repository-path refusal

## Context

An unstamped development build uses `internal/version.Value == "dev"`. It can
contain schema migrations that a released binary does not define.

The default database path is the durable store shared by every binary. An
unstamped build that opens that store can apply migrations and make the store
unusable by the installed release. The 2026-09-02 outage demonstrated this
failure mode.

## Decision

### D1. An unstamped build does not migrate an existing store

An unstamped build applies no migration at `Open` or `Upgrade` when the
schema manifest already contains an applied migration. The refusal writes no schema state and is safe to retry.

### D2. An unstamped build may create a fresh store

An unstamped build may create the schema manifest and apply all known migrations
when the manifest contains no applied migration. This is the isolated
development-store route.

### D3. An up-to-date existing store remains usable

An unstamped build may operate an existing store when every migration known to
the build is already applied and CD-0240 D1 admits the build to that store.
It does not run a migration pass in that case.

### D4. The refusal names the isolation route

The refusal names `CONCORD_DB_PATH` with a path outside any repository. The
repository-path refusal itself remains unchanged.

### D5. Stamped releases retain current behavior

A stamped release follows CD-0257 D2 for migration. On a store in a data root
the installer manages, it does so only as a core the installer placed there
(CD-0240 D1).

## Verification

- `internal/store.TestUnstampedOpenDoesNotMigrateAnExistingStore` checks
  refusal and an unchanged manifest version for existing stores with pending
  migrations (D1).
- `internal/store.TestUnstampedUpgradeDoesNotMigrateAnExistingStore` checks
  the corresponding upgrade refusal, unchanged manifest version, retry safety,
  and isolation-route guidance (D1, D4).
- `internal/store.TestUnstampedOpenStillCreatesAFreshStore` checks the fresh
  store's manifest version and migration count (D2).
- `internal/store.TestOpenRefusesPendingAdditiveWithoutWriting` checks a
  stamped open refuses a pending additive migration without changing the store
  file or permissions; `internal/store.TestUpgradeAppliesAllPendingMigrations`
  checks a stamped upgrade applies the pending tail (D5).
- `cmd/concord.TestUpgradeSnapshotPrecedesMigration` checks a stamped
  upgrade verifies a pre-migration snapshot and applies the pending tail (D5).
