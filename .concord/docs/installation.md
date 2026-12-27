# Installing Concord

Concord releases support Linux amd64 only. The published release contains the
binary, a reproducible bundle with the OpenCode adapter, a SHA-256 checksum
file, a software bill of materials (SBOM), and the installer itself.

## Prerequisites

The installer performs all checks before changing the operator environment. It
refuses to continue when any of these are missing:

- Linux amd64;
- `git` and `opencode` commands; and
- the installer's binary directory on `PATH`.

The installer also refuses to overwrite an existing user-authored adapter,
launcher, version directory, or incompatible OpenCode configuration. When it
cannot safely add the stable skills path, it prints the exact `skills` array
entry to add manually.

## Install or upgrade

Download the installer from the intended public release, then run it with the
published version. The installer downloads the matching bundle and checksum,
verifies the bundle and its contained binary before installing anything, and
then installs files under a durable, journaled recovery protocol:

```sh
python3 concord-installer.py install --version v0.1.0
```

For local artifact verification, use a directory containing the published
`concord-v0.1.0.tar.gz` and `concord-v0.1.0.sha256` files:

```sh
python3 concord-installer.py install \
  --version v0.1.0 \
  --artifact-dir ./published-assets
```

Versioned assets live under:

```text
${XDG_DATA_HOME:-$HOME/.local/share}/concord/v0.1.0/
├── adapter/opencode/  (including release-entry.ts)
├── agents/
├── bin/concord
├── instructions/
│   ├── evidence.md
│   ├── voice.md
│   └── editing/
│       ├── change.md
│       ├── completion.md
│       └── repository-mode.md
└── skills/
```

The managed `concord` launcher is placed under `$HOME/.local/bin/`, and the
adapter files remain in the versioned release. The installer removes obsolete
copies in OpenCode's `tools/` directory only when the manifest records them
and their contents still match. It leaves user-owned files untouched.
Existing managed files are not overwritten when their contents have changed.
Installing a newer version replaces the prior Concord-managed version after
the new artifact is verified. It does not remove user-authored files.

The installer copies the release entry to the real directory
`${XDG_DATA_HOME:-$HOME/.local/share}/concord/adapter-entry/index.ts` and
registers `adapter-entry` in the host `plugins` array. The entry pins the
active release for the host process. The entry is a derived copy, so the
installer replaces it when it differs and removes it on uninstall, even if
its contents were edited. Registering `current/adapter/opencode`
directly is unsafe: OpenCode resolves a plugin path once per server process, so
a project that opens after an upgrade re-points `current` gets no Concord tools
until OpenCode restarts. When the
installer cannot safely edit the `plugins` array, it refuses and names the
configuration that needs manual correction.

### Crash recovery

Before the first managed change, the installer writes a bounded transaction
journal and durable backups under
`${XDG_DATA_HOME:-$HOME/.local/share}/concord/.concord-transactions/`.
The journal contains hashes, fixed target paths, phases, and backup locators,
not credentials or configuration contents; temporary backups are private and
removed after recovery.
All release files are staged and hash-checked on the same filesystem before
activation. The journal advances after version, adapter, launcher, config, and
manifest phases, and every later installer invocation (including `status`)
recovers an incomplete transaction before reading the normal manifest.
The invariant is strict: a phase is advanced only after every file and both
directory entries referenced by that phase have been fsync-durable.
Tree copies fsync every file and directory plus the destination parent;
cross-directory renames fsync both source and destination parents, while
same-directory replacements fsync their containing directory.

The recovery policy is deterministic: before a migration commits, recovery
restores the old coherent installation; after a migration commits, recovery
rolls forward to the candidate and never reactivates the older release against
the migrated store. If a managed file changed after the journal was written,
recovery refuses with a conflict instead of overwriting it. A crash can leave
the journal and backups temporarily; a subsequent invocation removes them
after successful recovery. Cross-file replacement is recoverable rather than
one filesystem-wide atomic rename.

To explicitly trigger recovery and inspect the resulting state without
installing or uninstalling, run:

```sh
python3 concord-installer.py status
```

For helper-to-helper-to-utility delegation, set `experimental.subagent_depth` to `3` in
the host configuration. Concord does not set this host-owned value.

After every install, restart open sessions in a fresh OpenCode host process.
The adapter calls the installation's current core through its stamped path,
not `PATH`. A digest mismatch refuses without effect and tells the session to
restart; resume work from durable records. A session started before the first
release with this rule may instead fail with a spawn error because its pinned
core path was removed. A new pane may reuse an existing host process and is not
necessarily a fresh host. The installer also registers project-scoped conduct
when linking a project; it does not modify unrelated configuration keys.

### Shared requirements and Product knowledge

The release ships generated primary profiles, native step helpers and read-only utilities in its agents
directory and the shared conduct corpus in its instructions directory. The
installer owns these assets and registers the corpus through an absolute
`current/instructions/*.md` pointer in each linked project's OpenCode
configuration. The glob loads only the top-level Markdown files. The editing
sources ship under `current/instructions/editing/`, outside that glob. The
generated profiles for Concord, implement, design and review include change and
completion conduct; only Concord includes repository-mode conduct. An agent whose
profile lacks a part reads its editing source before acting:

- Change and completion conduct: before changing files, data, configuration or
  access, committing or pushing, or any other action that may require approval.
- Repository-mode conduct: before staging, committing, pushing or changing
  Concord's Git exclusions. This includes implement, design and review.

The installer does not copy Concord's source documentation into the adopting
Product.

| Requirement | Canonical owner and authority | Applicability and delivery |
|---|---|---|
| Planning through Linear MCP | [CD-0213](../law/decisions/CD-0213-linear-mcp-is-the-only-planning-authority.md) | Reusable across Products; the generated primary states the operative planning rule. |
| Source-edit boundary | [CD-0220](../law/decisions/CD-0220-repository-authoring-follows-approved-scope.md) | Approved scope and law-change authority remain distinct from host tool permission. |
| Committed-content conduct | [Editing conduct](../instructions/editing/change.md) under [CD-0063](../law/decisions/CD-0063-shipped-operator-conduct-rules.md) | Projected into editing profiles, or read from the installed editing folder; never inferred from a Product-relative filename. |
| Concord repository engineering | [Concord's AGENTS.md](../../AGENTS.md) and the explicitly Concord-specific item 2 in [development authority](../law/specs/managed-development-authority.md#preserved-boundaries) | Repository instruction, not part of the shipped conduct corpus. Other boundaries keep their stated scope. |
| An adopting Product's law and facts | That Product's canonical knowledge home | Product-scoped knowledge reads and declared reading sources; not inherited from Concord's source checkout. |

Decision identifiers in a generated profile identify Concord's governing source;
they are not paths to similarly named files in the adopting Product. The profile
states its required behavior without requiring that source checkout. Product law
needed for an assignment retains its declared source identity and approval
scope. The coordinator supplies native Task assignments; Concord does not
package or attest subagent prompts.

Intentional user instruction entries continue to load alongside the installed
corpus. A local `.concord/instructions/editing/change.md` is not the shipped rule merely
because its name matches; it loads only through a supported instruction entry.

### Customize agents without editing shipped files

Concord owns the generated agent files it records in the install manifest and
updates them from each verified release. Do not edit those files in
`~/.config/opencode/agents/`: a modified managed file blocks installation or
repair rather than losing your edits. Other agent files in that directory stay
host-owned. If a new release ships a name you already use for a host-authored
agent, installation refuses; it does not merge, adopt, or delete your file.

Keep machine-wide agent overrides in `~/.opencode/opencode.jsonc` (or an
existing `~/.opencode/opencode.json`), and extra instructions in a separate file
listed in your global `opencode.jsonc`:

```json
{
  "agent": {
    "concord-explore": {
      "model": "provider/model-id",
      "permissions": [
        { "action": "read", "resource": "*", "effect": "deny" },
        { "action": "shell", "resource": "custom-command *", "effect": "allow" }
      ]
    }
  }
}
```

```json
{
  "instructions": ["~/my-agent-instructions.md"]
}
```

OpenCode loads `~/.opencode/opencode.jsonc` after Concord's generated agents and
after project configuration, with no launcher setting. Check the resolved agent
and ordered permissions after changing an override. Move existing machine-specific
`agent.<name>` keys from the global JSON to this file when they must override
shipped settings.

Keep only `agent` settings in that file. Do not put agent markdown in
`~/.opencode/agents/`: it loads last and overrides every field it defines,
including your JSON settings in the same directory. Concord never writes or
removes anything under `~/.opencode/` unless you link your home directory itself
as a project.

OpenCode loads the listed instructions for every agent, alongside its agent
prompt. Use an instruction such as “For concord-explore, …” when a rule applies
only to that role. Concord never writes the instruction file or changes those
user agent keys. It edits only its own plugin, skills, and project conduct registrations.

OpenCode merges global JSON before discovered markdown agents. Fields the
shipped markdown defines win over conflicting global JSON fields: its body
replaces `agent.<name>.prompt`, and its permission rules can override your
global rules. Do not use a global `prompt` value to append instructions or
assume a global permission addition overrides a shipped deny.

For project-specific settings, add an `agent` entry to `opencode.jsonc` (or the
existing `opencode.json`) inside the consuming project's `.opencode` directory.
That file loads after the global agent definition and before
`~/.opencode/opencode.jsonc`.
Machine settings therefore also win over project settings for the same key.

Do not duplicate the agent markdown to customize it. Linking, upgrading,
repairing, unlinking, and uninstalling preserve these user keys. Host permission
grants do not grant Concord workflow authority. Check the result with
`opencode debug agents` and `opencode debug config`, then start a new session to
use changed host configuration. `concord session-prepare` reads the JSON array
from `opencode debug agents` to check the calling agent.

Installer regression tests use temporary home and configuration roots. To also check the
resolved agent with an existing OpenCode binary, run:

```sh
bin/oc-test targeted -- env CONCORD_INSTALLER_HOST_PROBE="$(command -v opencode)" \
  python3 scripts/test-installer.py \
  InstallerTests.test_user_agent_layers_survive_upgrade_repair_and_uninstall
```

The host probe copies the installed agent bytes and user settings into an
isolated config root. It excludes the test release's synthetic adapter files,
uses `--pure`, and makes no provider request. It checks resolved model and
permissions, tool visibility, and instruction registration against an upgraded
definition with conflicting defaults, not a captured model request.

## Upgrade and maintenance admission

Existing stores must be at schema version 199 or later. Upgrade an older store
with [bridge release v67.0.0](https://github.com/Sharper-Flow/concord/releases/tag/v67.0.0) first.

The installer stages and verifies the candidate, runs its `concord upgrade`
against the managed store, then activates the candidate and removes the replaced
release in the install transaction. The candidate's upgrade uses the managed
store rather than an inherited database override. An existing store with pending
migrations requires a verified snapshot before migration, using the backup
command's verification rules. Upgrade reports the snapshot path. Snapshot or
verification failure names the cause and path, applies no migration, and leaves
the prior release active. No snapshot is needed for a fresh store or when no
migration is pending. Store open migrates a fresh store, but refuses an existing
store with pending migrations with `upgrade_required`. A binary that does not
define an applied migration refuses and tells the session to restart.

Upgrade, compact and relation-attribution write a maintenance fence, then take
an exclusive admission lock with a bounded wait for in-flight calls. Ordinary
commands hold a shared admission lock while using the installed store, and refuse
with `resource_busy` and safe retry while fenced or exclusively locked. If calls
outlast the bound, maintenance refuses and removes its fence. A fence retained
after a partial write blocks ordinary calls until operator recovery removes it.
The installer and maintenance commands also share a non-blocking data-root
maintenance lock, so only one maintenance command runs at a time.

If the store manifest cannot be read, the installer and core do not guess it.
End every session, stop the launcher, copy the database aside, and rebuild the
manifest with a release binary that defines the schema, or restore the copy.

## Repair

An incomplete deployment of the installed release — missing runtime modules, a
stale manifest that records fewer files than the release ships, or a missing
registration — is repaired with the published installer from an ordinary shell.
Download `concord-installer.py` from the intended public release. If the installed
core runs and a work database exists, first create a verified backup at a fresh
absolute path outside any repository:

```sh
printf '{"destination":"%s"}\n' "$HOME/concord-before-repair-$(date -u +%Y%m%dT%H%M%SZ).db" | concord backup &&
python3 concord-installer.py repair
```

Stop if the backup fails. The installer does not create a database backup or
open the work database. Repair keeps the installed release: it never upgrades
or downgrades. The report names the repaired files and verification result.

Offline repair uses locally published assets:

```sh
python3 concord-installer.py repair --artifact-dir /path/to/assets
```

The directory must hold the release archive and its checksum file. Run the
same separate backup step first when the installed core is usable. If the
`concord` executable itself is missing, run the published installer directly
and retain existing verified database backups.

Repair refuses before changing anything when an asset fails its checksum, when
the release archive is incomplete, or when a managed file was modified so that
it matches neither the installed manifest nor the release. The refusal names
the offending artifact or path. The work database, worktrees, credentials, and
unrelated configuration are outside the managed paths and are never touched.

### Compact a store

Run `printf '{}\n' | concord compact`. The command takes the maintenance lock,
writes the fence and takes the exclusive admission lock after in-flight calls
finish. It takes a verified compact snapshot, proves a scratch restore, then
takes SQLite's exclusive lock on the store and refuses while another process has
the store open. Under that lock it compares all source rows, including implicit
rowids, writes the snapshot back in one SQLite backup transaction, checkpoints,
and verifies the result. The report names the snapshot and its hold, page counts,
sizes, available and required disk space, and timings. A store with no free pages
needs no write-back.

Keep the reported snapshot and hold until the operator releases the hold. To
release it, stop maintenance operations and remove the exact reported hold file;
do not remove the snapshot or its manifest. A failure before write-back closes
the fence and changes no row. A failure after write-back starts retains the
maintenance fence, which keeps refusing ordinary calls. Recover using the held
snapshot through the operator-owned offline recovery route.

### Clear unprovable relation attribution

`concord relation-attribution` clears the stored reason and record version of
history-displayed relations created before a cutoff, so history stops
displaying attribution the store cannot prove. It never changes the relation graph or effect receipts. Run it with a released
binary on a store at that binary's schema; it refuses an uninitialized store
or one with pending migrations. The command uses the same maintenance lock,
fence and exclusive admission lock as compaction.

1. Inspect: pipe `{"action":"inspect","cutoff":"<RFC 3339 time>"}`. The
   command takes a verified snapshot with a `.compact-hold.json` hold and
   prints the snapshot, hold and a manifest of candidate relation IDs,
   fingerprints and graph and receipt digests. Adding `"backup_path"` re-derives
   the manifest from an existing verified snapshot without touching the store.
   Review the manifest privately; it identifies store rows, so keep it out of
   repositories and public records.
2. Clear: pipe `{"action":"clear","backup_path":"<inspected snapshot>",
   "manifest":<reviewed manifest>,"idempotency_key":"<new key>"}`. The command
   uses the manifest as given and never regenerates it. It refuses the whole
   operation unless the snapshot sits in the data root's `backups` directory
   with its matching hold, the snapshot still yields the manifest, and the
   store's candidates, graph and receipts match it exactly. Repeating the same request returns the
   recorded result, even after the snapshot moves.
3. Verify: send the clear's input with `"action":"verify"` and the clear's
   key. It reads only, and classifies each candidate as treated, restored, gone
   or changed, with digest preservation. A verify result is not acceptance.
4. Undo: send the clear's input with `"action":"undo"`, a new
   `idempotency_key` and the clear's key as `"clear_key"`. Undo first takes a
   held safety snapshot, then restores, from the original treatment snapshot,
   only rows still exactly as the clear left them. It reports gone and changed
   rows and never reinserts a relation.

Keep the treatment snapshot and its hold until undo is no longer needed. Each
valid hold keeps its snapshot from managed cleanup; release one by removing the exact hold
file. A refusal before treatment closes a newly opened fence and writes no row. A clear
or undo failure that may have written reports `fence retained: true`: repeat
the identical request. The command adopts only its matching request fence. A
committed operation replays its recorded result; an uncommitted one re-checks
the manifest. After success, it closes the fence and ordinary calls resume. A
different request or operation, or a fence without a request digest, refuses
and leaves the fence unchanged. A further uncertain failure retains the fence.
A crash can leave a hidden
`.concord-attribution-*` copy of a snapshot, with SQLite sidecars, beside it.
The copy holds store data; delete it while no attribution command runs.

### Managed snapshot retention

After a successful upgrade that made a verified snapshot, Concord
keeps at most eight verified managed snapshots no older than 30 days. It ranks
them by verified manifest creation time, newest first, with descending filename
as the stable tie-break. The newest verified snapshot and the snapshot the
finishing operation just made count toward eight but are never deleted, even
when older than 30 days or outranked by a clock-skewed creation time.

Cleanup owns only regular snapshot/manifest pairs in the data root's `backups`
directory with the reserved `pre-upgrade-<release>-<timestamp>` or
`pre-repair-<release>-<timestamp>` name. Each manifest must pass backup verification.
Foreign names, invalid or incomplete pairs, symlinks, and snapshots with pending
SQLite sidecar data remain untouched. Operator-selected exports outside this
managed namespace are not subject to cleanup.

The maintenance lock serializes cleanup with upgrade and installer operations.
Restore from a managed snapshot holds its source data root's maintenance lock
even when its destination is elsewhere; it never starts cleanup.
Cleanup runs only after its command removes its maintenance fence. Any entry in
`.concord-transactions`, or `.concord-restore-*` staging in the data root or its backups directory excludes
the entire snapshot set from cleanup. Malformed records also exclude cleanup;
their age never proves recovery finished. A valid `.compact-hold.json` file
keeps only the snapshot it names. That snapshot still counts toward eight and,
when outside the ordinary limits, is reported as protected excess. An unreadable
or malformed hold, or one naming a different snapshot, defers cleanup of the
entire set. The operator releases a hold by removing the exact hold file.
Rerunning `concord upgrade` adopts a retained upgrade fence and clears it only
when the upgrade succeeds.

Upgrade reports `snapshot_retention` in its JSON result, including the
deleted count, protected excess, and any exclusion reason. Protected excess
counts verified snapshots outside the ordinary count or age limit that safety
rules kept. Recovery can therefore keep more than eight snapshots indefinitely.
Failed snapshot creation or a failed upgrade never prunes. Restore
never prunes. A cleanup failure reports that the operation finished but cleanup
failed, in the upgrade's `snapshot_retention.error`,
and keeps the operation's success exit status. An interrupted pair removal can
leave an orphan manifest, which is not treated as a verified snapshot on a
later pass.

## Recovery

Recovery restores a verified snapshot and reconciles current rows, and a refusal to open the authority database states the recovery action the caller may take ([CD-0242 D2](../law/decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d2-the-store-keeps-current-state-and-finite-snapshots-not-history), [CD-0242 D12](../law/decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d12-every-refusal-states-an-action-the-caller-may-take)); the store keeps no append-only event log to rebuild from.

## Uninstall

Remove only files recorded as Concord-managed:

```sh
python3 concord-installer.py uninstall
```

If a managed file was edited, uninstall refuses to remove it rather than
deleting operator changes. User configuration and unrelated files remain.

## First-use requirements

The authority database is outside a project repository at
`${XDG_DATA_HOME:-$HOME/.local/share}/concord/concord.db`. `CONCORD_DB_PATH` may
select another location, but Concord refuses an override inside a Git
repository or worktree.

Host resolution is deliberately strict. The `directory` or
`worktree` must be a real Git repository, and that repository must have a
registered Concord Project locator (`canonical_path` or matching `git_remote`).
The installer does not invent a Product, Project, locator, or key, and
it does not modify a repository. Complete that operator bootstrap separately
before using adapter tools.

## Version and migration policy

One Concord semantic version covers the core, adapter, contracts, workflows,
and shipped skills. Squash-merged conventional titles determine the next
version: breaking changes require a major release, `feat` a minor release,
and `fix` a patch. The highest required version change since the last release
wins. Other types do not require a release by themselves.
The [release script](../../scripts/release.py) also requires at least a patch
when files it tracks as shipped change. For example, a `docs:` change to a
shipped skill triggers a patch; editing this guide alone does not.

A release is immutable: install or upgrade to a published version rather than
changing files inside its version directory. Installation runs the candidate's
explicit upgrade before activation; migration preserves the database authority
and recovery contract.
