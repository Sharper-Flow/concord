---
{
  "id": "CD-0240",
  "title": "A binary the installer did not place never opens the installed store",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "durable-authority",
  "applies_to_domain_ids": [],
  "law_relations": [
    {
      "kind": "refines",
      "target_id": "CD-0139"
    }
  ]
}
---
# CD-0240: A binary the installer did not place never opens the installed store

- **Status:** Accepted
- **Date:** 2026-10-19
- **Scope:** Which binaries may open a store whose directory is a data root
  the installer manages
- **Preserves:** CD-0139 D1, D2, and D4; the repository-path refusal of the
  database override; [CD-0257](CD-0257-an-install-activates-its-release-at-once.md)
  D2 migration behavior for the binaries the installer places
- **Approval:** 2026-10-19. Operator approval of this text for
  [Concord (CON) issue 992](https://linear.app/sharper-flow/issue/CON-992).

## Context

CD-0139 stops an unstamped build from migrating an existing store. Its D3 still
lets that build operate any store whose migrations it already knows, and no
rule checks a stamped build at all. Every host shell carries `CONCORD_DB_PATH`
naming the installed store, so a binary an agent builds from a branch, or runs
as a test, opens that store before its command body runs. A host instruction
that set a synthetic path per session was the only guard, and it is retired.

The version stamp cannot tell an installed release from a test build: the
release-pair and black-box tests stamp their builds with release versions. The
location can. The installer marks a data root it manages with the `current`
entry, and it places every core it runs against the store at one of two paths
under that root: a
release tree, `<data_root>/<version>/bin/concord`, and a staged candidate,
`<data_root>/.concord-transactions/<id>/stage/version/bin/concord`. Being under
the root is not enough, because Concord's managed worktrees also live there, so
a build made in one would pass.

## Decision

### D1. Only a core the installer placed opens a managed store

A data root is managed when it holds a `current` entry of any kind. A binary
opens, migrates, plans, backs up into, verifies, restores into, or recovers a
store whose directory is a managed data root only when its resolved
executable is a core the installer placed there: `<version>/bin/concord`,
where `<version>` has the installer's release form `vMAJOR.MINOR.PATCH`, or
`.concord-transactions/<id>/stage/version/bin/concord`. Any other binary
refuses, whatever its version stamp, before it touches the store or the root's
locks and fences. A store reached through a symbolic link belongs to
the directory of the link and to the directory of the file it names, even
when that file does not exist yet. A data
root or executable that cannot be resolved refuses.

### D2. The refusal names the installed release and the isolation route

The refusal names the running binary, the data root, and the release that
`current` names. Its recovery is to run the installed release, or to set
`CONCORD_DB_PATH` to a fresh path outside any repository and restore a backup
there to work against the same history.

### D3. CD-0139 applies outside a managed data root

An unstamped build operates an up-to-date existing store only when D1 admits it.
A stamped build keeps its
migration behavior for a managed store only when D1 admits it. CD-0139 D1, D2,
and D4 stand.

## Alternatives considered

- Refuse only unstamped builds. Rejected: test builds stamp release versions.
- Admit any binary under the data root. Rejected: managed worktrees live
  there, so a branch build made in one would open the installed store.
- Admit a stamp that equals the release `current` names. Rejected: a staged
  candidate runs its upgrade before activation moves `current`, and a test
  build can carry any stamp.
- Refuse only writes. Rejected: opening a store in write-ahead-log mode writes
  beside it, and a test build has no reason to read live state.
- Keep the host instruction. Rejected: an instruction is not a mechanism.

## Consequences

A developer who needs the installed history restores a backup of it to a fresh
path and points the build there. A release binary run from anywhere else, such
as a downloaded archive or a build in a managed worktree, refuses the installed
store until the installer places it. The installer places
only stamped release builds, so an unstamped build reaches that refusal only on
an unmanaged store, which has no owning release.

## Verification

- `internal/store.TestAdmitStorePathAdmitsOnlyInstallerPlacedBinaries` admits
  installed and retained release trees, a symlinked launcher, a transaction
  stage, an aliased data root, and an unmanaged store. It refuses the tested
  non-installer binary paths, relative path to a managed store, database
  symbolic links into the root including a dangling link, and an unlocatable
  binary (D1).
- `internal/store.TestAdmitStorePathFailsClosedOnAnUnexplainedCurrentEntry`
  refuses an outside binary when `current` is a regular file or dangling link
  (D1).
- `internal/store.TestReleaseManagedStoreRefusesEveryPathEntryPoint` refuses
  the tested open, upgrade, migration planning, backup, verification and
  restore routes for development and stamped builds. It compares root entries
  and regular-file contents before and after each refusal (D1).
- `cmd/concord.TestReleaseManagedStoreRefusesABinaryTheInstallerDidNotPlace`
  refuses backup and upgrade for development and stamped builds, checks the
  installed release and recovery text, and compares root entries and
  regular-file contents (D1, D2).
- `cmd/concord.TestReleaseManagedRestoreDestinationRefuses` refuses a restore
  into a managed data root and compares root entries and regular-file contents
  (D1).
