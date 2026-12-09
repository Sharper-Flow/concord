---
{
  "id": "CD-0257",
  "title": "An install activates its release at once",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "operator-surface",
  "applies_to_domain_ids": []
}
---
# CD-0257: An install activates its release at once

- **Status:** Accepted
- **Date:** 2026-12-08
- **Scope:** Release activation, store migration, session restart, and maintenance admission
- **Related:** CD-0139, CD-0240, PM10

## Decision

### D1. Installation activates the candidate

An install stages and verifies the candidate, runs the candidate core's
`concord upgrade` against the managed store, then moves the launcher and
`current` and removes the replaced release directory in the same install
transaction. No release is retained for running sessions.

The installer holds the shared maintenance lock (D4) from recovery through
cleanup, and the candidate's upgrade runs under that held lock. The upgrade
targets the managed store; an inherited database override cannot redirect it.

### D2. Upgrade alone migrates an existing store

Only `concord upgrade` migrates an existing store. Store open never migrates an
existing store and refuses with `upgrade_required` while migrations are pending.
A fresh store migrates at open.

Under the shared maintenance lock, after D4's fence and exclusive admission
lock exclude ordinary calls, upgrade takes and verifies a snapshot before
applying any migration to an existing store, using the backup verb's
verification rules, and reports the verified snapshot path. A fresh store needs no snapshot; upgrade takes none when nothing is
pending. A snapshot or verification failure applies no migration and names the
cause and snapshot path; the installer leaves the prior release active.
After a migration commits, installer recovery rolls forward to the candidate
and never reactivates an older release against the migrated store.

### D3. Older sessions restart

The adapter calls the installation's current core at the stamped path, never
through `PATH`. A core receiving a call envelope whose manifest digest differs
from its own refuses before taking any lock or opening the store. The adapter
reports `manifest_mismatch` with no effect and a message saying the session
predates the installed release and must restart. A binary facing an applied
migration at or above the supported floor (CD-0082 D4) that it does not define
refuses with no effect and names a session restart as recovery. A refused session resumes from durable records after restart.

### D4. Maintenance excludes in-flight calls

Every command that opens the installed store for ordinary work holds a shared
admission lock while using the store. It refuses with `resource_busy`, no effect,
and safe retry while a maintenance fence exists or the admission lock is held
exclusively. Upgrade, compact and relation-attribution write the fence, then
take the admission lock exclusively with a bounded wait. If in-flight calls do
not finish within the bound, the command refuses and removes its fence. A fence
retained after a partial write keeps refusing ordinary calls until operator
recovery removes it.

One maintenance command runs at a time under the shared data-root maintenance
lock, which the installer also takes. The lock is a non-blocking flock on the
data root directory itself, taken before recovery or staging. The root is
created before opening it; a symlinked root is refused without following it.
After the flock, the holder compares the descriptor's device and inode with
the path without following symlinks. If the root was removed or replaced, it
releases the stale descriptor and a bounded local sequence reopens the current
path without sleeping or waiting on contention.

No cleanup removes the data root. The empty root and its necessary ancestors,
including a root another participant created or recreated, remain after a
failed installation, a maintenance release and an uninstall. Uninstall removes
only the intended installed content. This does not promise exclusion against
arbitrary external replacement of the root.

### D5. Unreadable manifests require offline bootstrap

The core and installer do not guess or repair an unreadable store manifest.
The operator ends every session, stops the launcher, copies the database aside,
and rebuilds the manifest with a release binary that defines the schema, or
restores the copy. The refusal names this route.

## Consequences

Every install needs open sessions restarted. On the first install of a release
with this rule, sessions started on the previous release still pin a core path
that the install removes. Until restarted, those sessions fail with a spawn
error rather than the typed refusal.

## Acceptance criteria

```gherkin
Scenario: an install activates immediately
  Given an installed release and a verified candidate
  When the installer upgrades the managed store with the candidate
  Then it activates the candidate and removes the replaced release in the install transaction

Scenario: upgrade protects an existing store
  Given an existing store with pending migrations
  When the candidate runs upgrade
  Then it verifies a backup snapshot before applying migrations and reports the snapshot path
  And a snapshot or verification failure applies no migration and leaves the prior release active
  And recovery after a committed migration rolls forward to the candidate

Scenario: an old session is refused
  Given an adapter whose digest differs from the current core
  When it calls the current core
  Then the core refuses before taking a lock or opening the store
  And the adapter reports manifest_mismatch with no effect and says to restart

Scenario: maintenance excludes calls
  Given an ordinary call holds the shared admission lock
  When maintenance writes its fence and takes the exclusive admission lock
  Then new ordinary calls refuse with resource_busy and safe retry
  And maintenance refuses and removes its fence if the call exceeds the bounded wait
  And a fence retained after a partial write blocks calls until operator recovery
```

## Verification

- Installer tests prove immediate activation, replaced-release removal and
  candidate roll-forward after committed migration.
- `cmd/concord` upgrade snapshot tests prove verification and failure handling;
  maintenance CLI tests prove fence and admission-lock refusals.
- `internal/store` tests prove existing-store open refusals and fresh-store migration.
- Adapter tests prove `manifest_mismatch` and restart guidance.
- Installer and maintenance lock tests prove data-root lock identity and retention.
