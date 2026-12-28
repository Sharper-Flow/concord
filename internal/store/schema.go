package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// migration is one ordered, immutable step of the schema manifest. A recorded
// migration is never edited: its checksum is compared on every open, so an
// edited step is reported instead of silently diverging from the live schema.
type migration struct {
	Version            int
	Name               string
	SQL                string
	usesWritableSchema bool
}

// migrationRunner is the narrow surface one migration step needs: read the
// schema it is about to change, then change it.
type migrationRunner interface {
	queryer
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// applyMigration runs one step's SQL.
func applyMigration(ctx context.Context, q migrationRunner, m migration) error {
	if _, err := q.ExecContext(ctx, m.SQL); err != nil {
		if m.usesWritableSchema {
			// The SQL batch stops at its first error; RESET may not have run.
			_, resetErr := q.ExecContext(context.WithoutCancel(ctx), "PRAGMA writable_schema=RESET")
			err = errors.Join(err, resetErr)
		}
		return wrapFailure(KindUnavailable, "migrate",
			fmt.Sprintf("migration %d (%s) failed", m.Version, m.Name), false,
			"correct the migration definition", err)
	}
	return nil
}

// migrations is the ordered manifest. Append new steps; never rewrite applied
// ones.
var migrations = []migration{
	{
		Version: 199, Name: "retire_workflow_design_proposal_records",
		SQL: `
DROP TABLE workflow_design_records;
DROP TABLE workflow_proposal_records;
`,
	},
	{
		Version: 200, Name: "retire_workflow_contract_law_modifications",
		SQL: `
DROP TABLE workflow_contract_law_modifications;
`,
	},
	{
		Version: 201, Name: "retire_runtime_state_writers",
		SQL: `
DROP TABLE runtime_state_writers;
`,
	},
	{
		Version: 202, Name: "workflow_diagnosis_records",
		SQL: `
CREATE TABLE workflow_diagnosis_records (
    work_id TEXT PRIMARY KEY REFERENCES work_items(id) ON DELETE RESTRICT,
    work_version INTEGER NOT NULL CHECK(work_version > 0),
    payload TEXT NOT NULL CHECK(json_valid(payload) AND json_type(payload)='object'),
    recorded_at TEXT,
    actor TEXT REFERENCES workflow_actors(actor_ref) ON DELETE RESTRICT,
    event_ref TEXT
);
CREATE TRIGGER workflow_diagnosis_records_guard_insert BEFORE INSERT ON workflow_diagnosis_records BEGIN SELECT RAISE(ABORT, 'workflow_diagnosis_records is write-seam-only') WHERE NOT EXISTS (SELECT 1 FROM write_guard WHERE active=1); END;
CREATE TRIGGER workflow_diagnosis_records_guard_update BEFORE UPDATE ON workflow_diagnosis_records BEGIN SELECT RAISE(ABORT, 'workflow_diagnosis_records is write-seam-only') WHERE NOT EXISTS (SELECT 1 FROM write_guard WHERE active=1); END;
CREATE TRIGGER workflow_diagnosis_records_guard_delete BEFORE DELETE ON workflow_diagnosis_records BEGIN SELECT RAISE(ABORT, 'workflow_diagnosis_records is write-seam-only') WHERE NOT EXISTS (SELECT 1 FROM write_guard WHERE active=1); END;
`,
	},
	{
		Version: 203, Name: "retire_workflow_native_run_verification_state",
		SQL: `
ALTER TABLE workflow_native_runs DROP COLUMN verification_state;
`,
	},
	{
		Version: 204, Name: "linear_issue_link_version",
		SQL: `
ALTER TABLE linear_issue_links ADD COLUMN version INTEGER NOT NULL DEFAULT 1 CHECK(typeof(version)='integer' AND version > 0);
`,
	},
	{
		Version: 205, Name: "workflow_contracts_law_list_capacity", usesWritableSchema: true,
		// A constraint-only edit avoids rewriting a table with inbound RESTRICT
		// references. Creating and dropping the assertion table updates the
		// schema cookie so other connections reload the definition.
		SQL: `
PRAGMA writable_schema=ON;
WITH bounds(mod_old, mod_new, mandate_old, mandate_new) AS (VALUES (
    'json_array_length(law_modifies) BETWEEN 0 AND 32)', 'json_array_length(law_modifies) BETWEEN 0 AND 128)',
    'json_array_length(spec_mandate) BETWEEN 0 AND 32)', 'json_array_length(spec_mandate) BETWEEN 0 AND 128)'
))
UPDATE sqlite_schema
SET sql=replace(replace(sql, mod_old, mod_new), mandate_old, mandate_new)
FROM bounds
WHERE type='table' AND name='workflow_contracts'
    AND instr(sql, mod_new)=0 AND instr(sql, mandate_new)=0
    AND length(sql)-length(replace(sql, mod_old, ''))=length(mod_old)
    AND length(sql)-length(replace(sql, mandate_old, ''))=length(mandate_old);
PRAGMA writable_schema=RESET;
CREATE TABLE assert_workflow_contracts_bounds (ok INTEGER CHECK(ok=1));
INSERT INTO assert_workflow_contracts_bounds VALUES (changes());
DROP TABLE assert_workflow_contracts_bounds;
`,
	},
}

// schemaManifestDDL creates the manifest itself. It is applied before any
// migration and is not part of the versioned sequence.
const schemaManifestDDL = `
CREATE TABLE IF NOT EXISTS schema_migrations (
    version    INTEGER PRIMARY KEY,
    name       TEXT NOT NULL,
    checksum   TEXT NOT NULL,
    applied_at TEXT NOT NULL,
    breaking   INTEGER NOT NULL DEFAULT 1
);`

func (m migration) checksum() string {
	sum := sha256.Sum256([]byte(m.SQL))
	return hex.EncodeToString(sum[:])
}

// CurrentSchemaVersion returns the highest checksummed migration known to this
// binary.
func CurrentSchemaVersion() int {
	return migrations[len(migrations)-1].Version
}

// migrationLockBudget bounds how long a concurrent opener waits for another
// process to finish migrating. Every migration lengthens the single migrating
// transaction while the connection busy timeout stays fixed, so one timeout is
// not a safe ceiling: the budget must cover a full manifest apply, not one
// lock acquisition. It is bounded to fail rather than hang.
const migrationLockBudget = 90 * time.Second

const (
	migrationRetryInitialDelay = 25 * time.Millisecond
	migrationRetryMaxDelay     = 500 * time.Millisecond
)

type schemaAbsentHookKey struct{}

func afterSchemaManifestAbsent(ctx context.Context, probe string) {
	if hook, ok := ctx.Value(schemaAbsentHookKey{}).(func(string)); ok {
		hook(probe)
	}
}

type manifestSnapshot struct {
	present    bool
	inspectErr error
	emptyErr   error
	count      int
	countErr   error
	applied    map[int]appliedMigration
	appliedErr error
}

func inspectManifestSnapshot(ctx context.Context, db *sql.DB, probe string) manifestSnapshot {
	var result manifestSnapshot
	tx, err := beginReadTx(ctx, db)
	if err != nil {
		result.inspectErr = err
		return result
	}
	defer func() { _ = tx.Rollback() }()
	return inspectManifest(ctx, tx, probe)
}

func inspectManifest(ctx context.Context, tx queryer, probe string) manifestSnapshot {
	var result manifestSnapshot
	var err error
	var present string
	err = tx.QueryRowContext(ctx, `SELECT name FROM sqlite_schema WHERE type='table' AND name='schema_migrations'`).Scan(&present)
	if err == sql.ErrNoRows {
		if probe != "" {
			afterSchemaManifestAbsent(ctx, probe)
		}
		result.emptyErr = requireEmptySchema(ctx, tx)
		return result
	}
	if err != nil {
		result.inspectErr = err
		return result
	}
	result.present = true
	result.countErr = tx.QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations`).Scan(&result.count)
	result.applied, result.appliedErr = appliedMigrations(ctx, tx)
	return result
}

// migrationScope selects which pending steps one migration pass may apply.
type migrationScope int

const (
	// migrateForOpen applies pending steps only to a fresh database.
	migrateForOpen migrationScope = iota
	// migrateForUpgrade applies every pending step.
	migrateForUpgrade
	// migrateForUnstamped applies every pending step only after the caller has
	// established that no migration is recorded. The transaction checks that
	// precondition again to prevent concurrent development openers from racing
	// into an existing store.
	migrateForUnstamped
)

// Migrate brings the database up to this binary's schema version. It is
// idempotent, applies the manifest and all pending
// steps in one transaction, and fails closed on drift or on a database
// written by a newer binary. Open uses migrateAtOpen instead.
//
// Concurrent openers of one database are serialized by SQLite. The first
// caller applies the manifest; the rest observe a busy database. Because the
// migrating transaction grows with every added step while the connection busy
// timeout does not, a single blocked attempt is retried within a bounded
// budget, and each retry re-checks the read-only fast path so a waiter returns
// as soon as the winner commits.
func Migrate(ctx context.Context, db *sql.DB, clock ...func() time.Time) error {
	_, err := migrate(ctx, db, migrateForUpgrade, clock...)
	return err
}

func migrateUnstamped(ctx context.Context, db *sql.DB, clock ...func() time.Time) error {
	_, err := migrate(ctx, db, migrateForUnstamped, clock...)
	return err
}

// migrateAtOpen migrates a fresh store and refuses pending migrations on an
// existing store with KindUpgradeRequired.
func migrateAtOpen(ctx context.Context, db *sql.DB, clock ...func() time.Time) error {
	_, err := migrate(ctx, db, migrateForOpen, clock...)
	return err
}

func migrate(ctx context.Context, db *sql.DB, scope migrationScope, clock ...func() time.Time) ([]int, error) {
	deadline := time.Now().Add(migrationLockBudget)
	delay := migrationRetryInitialDelay
	for {
		current, err := migrationManifestCurrent(ctx, db, scope)
		if err != nil {
			return nil, err
		}
		if current {
			return nil, nil
		}
		applied, err := migrateOnce(ctx, db, scope, clock...)
		if err == nil {
			return applied, nil
		}
		if !migrationLockContended(err) || !time.Now().Before(deadline) {
			return nil, err
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, wrapFailure(KindUnavailable, "migrate", "schema migration was cancelled while waiting for another process", true,
				"retry once the database is writable", ctx.Err())
		case <-timer.C:
		}
		if delay < migrationRetryMaxDelay {
			delay *= 2
			if delay > migrationRetryMaxDelay {
				delay = migrationRetryMaxDelay
			}
		}
	}
}

// migrationManifestCurrent reports whether the database is already at this
// binary's schema version. It reads without opening a write transaction, so a
// routine open of an up-to-date database never contends for the write lock.
// Drift and newer-binary detection still run here: skipping the write
// transaction must never skip the manifest check. An open-scoped pass refuses
// any pending migration without a write transaction.
func migrationManifestCurrent(ctx context.Context, db *sql.DB, scope migrationScope) (bool, error) {
	snapshot := inspectManifestSnapshot(ctx, db, "migrationManifestCurrent")
	if snapshot.inspectErr != nil {
		if migrationLockContended(snapshot.inspectErr) {
			return false, nil
		}
		return false, wrapFailure(KindUnavailable, "migrate", "cannot inspect the schema manifest", true,
			"confirm the database is readable", snapshot.inspectErr)
	}
	if !snapshot.present {
		return false, snapshot.emptyErr
	}
	if snapshot.appliedErr != nil {
		return false, nil
	}
	applied := snapshot.applied
	if len(applied) == 0 {
		return false, unknownManifest()
	}
	if err := checkManifest(applied); err != nil {
		return false, err
	}
	for _, m := range migrations {
		if _, done := applied[m.Version]; !done {
			if scope == migrateForOpen {
				return false, upgradeRequired(m)
			}
			return false, nil
		}
	}
	return true, nil
}

func unknownManifest() error {
	return newFailure(KindReadinessUnknown, "migrate", "the store has no usable schema manifest; its provenance is unknown", false, "do not activate; use the operator-owned offline bootstrap")
}

func requireEmptySchema(ctx context.Context, q queryer) error {
	var objects int
	if err := q.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE name NOT LIKE 'sqlite_%'`).Scan(&objects); err != nil {
		return wrapFailure(KindUnavailable, "migrate", "cannot inspect the store schema", true, "confirm the database is readable", err)
	}
	if objects != 0 {
		return unknownManifest()
	}
	return nil
}

// unstampedStoreFresh reads the manifest without changing it. An unstamped
// binary may migrate only a store with no applied migrations. An up-to-date
// existing store is admitted without a migration pass.
func unstampedStoreFresh(ctx context.Context, db *sql.DB) (map[int]appliedMigration, bool, error) {
	snapshot := inspectManifestSnapshot(ctx, db, "unstampedStoreFresh")
	if snapshot.inspectErr != nil {
		return nil, false, wrapFailure(KindUnavailable, "open", "cannot inspect the schema manifest", true,
			"confirm the database is readable", snapshot.inspectErr)
	}
	if !snapshot.present {
		return map[int]appliedMigration{}, true, snapshot.emptyErr
	}
	if snapshot.countErr != nil {
		return nil, false, wrapFailure(KindUnavailable, "open", "cannot count applied migrations", true,
			"confirm the database is readable", snapshot.countErr)
	}
	if snapshot.count == 0 {
		return nil, false, unknownManifest()
	}
	if snapshot.appliedErr != nil {
		return nil, false, snapshot.appliedErr
	}
	applied := snapshot.applied
	if err := checkManifest(applied); err != nil {
		return nil, false, err
	}
	for _, m := range migrations {
		if _, done := applied[m.Version]; !done {
			return nil, false, unstampedMigrationRefused(applied)
		}
	}
	return applied, false, nil
}

// unstampedRefusal is what an unstamped build reports when it refuses to
// migrate an existing store: the applied head and the pending tail
// this build defines. No manifest row names the release that applied it.
type unstampedRefusal struct {
	SchemaVersion    int
	HeadName         string
	FirstPending     int
	FirstPendingName string
	Pending          int
}

// UnstampedRecovery is the isolation route every unstamped migration refusal
// names.
const UnstampedRecovery = "set CONCORD_DB_PATH to a fresh path outside any repository, then retry"

func unstampedMigrationRefused(applied map[int]appliedMigration) *Failure {
	return unstampedRefusalFacts(applied).failure("unstamped development build refuses schema migration for an existing store")
}

func (refusal unstampedRefusal) failure(lead string) *Failure {
	return newFailure(KindInvalidOperation, "open", fmt.Sprintf("%s at schema version %d (%q); this build would apply %d pending migration(s) from %d %q; the store does not record which release applied its migrations",
		lead, refusal.SchemaVersion, refusal.HeadName, refusal.Pending, refusal.FirstPending, refusal.FirstPendingName), true, UnstampedRecovery)
}

func unstampedRefusalFacts(applied map[int]appliedMigration) unstampedRefusal {
	var refusal unstampedRefusal
	for recorded := range applied {
		refusal.SchemaVersion = max(refusal.SchemaVersion, recorded)
	}
	for _, m := range migrations {
		if m.Version == refusal.SchemaVersion {
			refusal.HeadName = m.Name
		}
		if _, done := applied[m.Version]; done {
			continue
		}
		if refusal.Pending == 0 {
			refusal.FirstPending, refusal.FirstPendingName = m.Version, m.Name
		}
		refusal.Pending++
	}
	return refusal
}

// migrationLockContended reports whether a failure means another process holds
// the write lock. It never treats drift or an unsupported schema as contention.
func migrationLockContended(err error) bool {
	var failure *Failure
	if errors.As(err, &failure) {
		if failure.Kind != KindUnavailable || failure.EffectPossible {
			return false
		}
		err = failure.Err
	}
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "database is locked") || strings.Contains(err.Error(), "database table is locked")
}

// upgradeRequired is the open-time refusal for a pending step. It
// writes nothing and names the command that applies the step.
func upgradeRequired(m migration) *Failure {
	return newFailure(KindUpgradeRequired, "open",
		fmt.Sprintf("the database has pending migration %d (%s); this binary defines schema version %d", m.Version, m.Name, CurrentSchemaVersion()),
		true, "run concord upgrade")
}

func migrateOnce(ctx context.Context, db *sql.DB, scope migrationScope, clock ...func() time.Time) ([]int, error) {
	// Keep lock acquisition cancellable. After BEGIN, this owner must roll
	// back explicitly so it can reset connection-local writable_schema
	// before database/sql releases the connection.
	txCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	stopBeginCancellation := context.AfterFunc(ctx, cancel)
	write, err := beginWriteTx(txCtx, db, nil, schemaWriteAdmission)
	stopBeginCancellation()
	if err != nil {
		return nil, wrapFailure(KindUnavailable, "migrate", "cannot begin schema migration", true,
			"retry once the database is writable", err)
	}
	tx := write.Tx
	rollback := func(cause error) ([]int, error) {
		write.finish(&cause)
		return nil, cause
	}
	snapshot := inspectManifest(ctx, tx, "")
	if snapshot.inspectErr != nil {
		return rollback(snapshot.inspectErr)
	}
	if !snapshot.present {
		if snapshot.emptyErr != nil {
			return rollback(snapshot.emptyErr)
		}
	} else {
		if snapshot.appliedErr != nil {
			return rollback(snapshot.appliedErr)
		}
		applied := snapshot.applied
		if len(applied) == 0 {
			return rollback(unknownManifest())
		}
		if err := checkManifest(applied); err != nil {
			return rollback(err)
		}
		if scope == migrateForOpen {
			for _, m := range migrations {
				if _, done := applied[m.Version]; !done {
					return rollback(upgradeRequired(m))
				}
			}
		}
	}
	if scope == migrateForUnstamped {
		stop, err := inspectUnstampedManifest(ctx, tx)
		if stop || err != nil {
			return rollback(err)
		}
	}

	if _, err := tx.ExecContext(ctx, schemaManifestDDL); err != nil {
		return rollback(wrapFailure(KindUnavailable, "migrate", "cannot create the schema manifest", true,
			"check database permissions", err))
	}

	applied, err := appliedMigrations(ctx, tx)
	if err != nil {
		return rollback(err)
	}
	if err := checkManifest(applied); err != nil {
		return rollback(err)
	}
	if !snapshot.present {
		if _, err := tx.ExecContext(ctx, schemaBaseline198); err != nil {
			return rollback(wrapFailure(KindUnavailable, "migrate", "cannot initialize the fresh store baseline", true, "check database permissions", err))
		}
	}

	versions, err := applyPendingMigrations(ctx, tx, applied, clock...)
	if err != nil {
		return rollback(err)
	}
	if err := ctx.Err(); err != nil {
		return nil, ordinaryCommitFailure(ctx, write, "migrate", "cannot commit schema migration", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, ordinaryCommitFailure(ctx, write, "migrate", "cannot commit schema migration", err)
	}
	return versions, nil
}

func inspectUnstampedManifest(ctx context.Context, tx *sql.Tx) (bool, error) {
	var count int
	err := tx.QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations`).Scan(&count)
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			count = 0
		} else {
			return false, wrapFailure(KindUnavailable, "migrate", "cannot inspect the schema manifest", true,
				"confirm the database is readable", err)
		}
	}
	if count > 0 {
		applied, err := appliedMigrations(ctx, tx)
		if err != nil {
			return false, err
		}
		for _, m := range migrations {
			if _, done := applied[m.Version]; !done {
				return false, unstampedMigrationRefused(applied)
			}
		}
		return true, nil
	}
	return false, nil
}

func applyPendingMigrations(ctx context.Context, tx *sql.Tx, applied map[int]appliedMigration, clock ...func() time.Time) ([]int, error) {
	var versions []int
	for i := range migrations {
		m := migrations[i]
		if _, done := applied[m.Version]; done {
			continue
		}
		if err := applyMigration(ctx, tx, m); err != nil {
			return nil, err
		}
		if err := advanceStoreRevision(ctx, tx); err != nil {
			return nil, err
		}
		// The retained compatibility column uses its existing default.
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO schema_migrations (version, name, checksum, applied_at) VALUES (?, ?, ?, ?)`,
			m.Version, m.Name, m.checksum(), nowFromClock(firstClock(clock)).Format(time.RFC3339Nano)); err != nil {
			return nil, wrapFailure(KindUnavailable, "migrate",
				fmt.Sprintf("cannot record migration %d (%s)", m.Version, m.Name), true,
				"retry once the database is writable", err)
		}
		versions = append(versions, m.Version)
	}
	return versions, nil
}

// appliedMigration is one manifest row.
type appliedMigration struct {
	Checksum string
}

// appliedMigrations reads the manifest through the caller's queryer, so the
// read opens no write transaction.
func appliedMigrations(ctx context.Context, tx queryer) (map[int]appliedMigration, error) {
	return readManifest(ctx, tx, `SELECT version, checksum FROM schema_migrations ORDER BY version`)
}

func readManifest(ctx context.Context, tx queryer, query string) (map[int]appliedMigration, error) {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, wrapFailure(KindUnavailable, "migrate", "cannot read the schema manifest", true,
			"confirm the database is readable", err)
	}
	defer func() { _ = rows.Close() }()

	applied := make(map[int]appliedMigration)
	for rows.Next() {
		var version int
		var checksum string
		if err := rows.Scan(&version, &checksum); err != nil {
			return nil, wrapFailure(KindUnavailable, "migrate", "cannot read a manifest row", true,
				"confirm the database is readable", err)
		}
		applied[version] = appliedMigration{Checksum: checksum}
	}
	if err := rows.Err(); err != nil {
		return nil, wrapFailure(KindUnavailable, "migrate", "cannot read the schema manifest", true,
			"confirm the database is readable", err)
	}
	return applied, nil
}

// checkManifest compares manifest against this binary's
// definition. Both directions matter: an edited historical step means the live
// schema no longer matches the code, and an unknown newer step means the
// database was written by a binary that knows more than this one.
// Either refusal chooses a deterministic version across the whole map: the
// earliest drifted migration or the highest migration this binary cannot define.
func checkManifest(applied map[int]appliedMigration) error {
	if len(applied) > 0 {
		if _, ok := applied[199]; !ok {
			return newFailure(KindSchemaUnsupported, "migrate", "the existing store is below the minimum supported schema version 199 or is missing its version 199 manifest entry", false, "upgrade the store with bridge release v67.0.0 before using this release")
		}
	}
	// Retained migrations apply in order inside one transaction, so a recorded
	// step after an unrecorded one means the manifest was altered.
	missing := 0
	for _, m := range migrations {
		if _, ok := applied[m.Version]; !ok {
			if missing == 0 {
				missing = m.Version
			}
			continue
		}
		if missing != 0 {
			return newFailure(KindSchemaDrift, "migrate", fmt.Sprintf("the schema manifest records migration %d without migration %d", m.Version, missing), false, "restore a verified store with an intact schema manifest")
		}
	}
	known := make(map[int]migration, len(migrations))
	for _, m := range migrations {
		known[m.Version] = m
	}

	unknown := 0
	drifted := 0
	for version, row := range applied {
		if version < 199 {
			continue
		}
		m, ok := known[version]
		if !ok {
			if version > unknown {
				unknown = version
			}
			continue
		}
		if m.checksum() != row.Checksum {
			if drifted == 0 || version < drifted {
				drifted = version
			}
		}
	}
	if drifted > 0 {
		return newFailure(KindSchemaDrift, "migrate",
			fmt.Sprintf("migration %d (%s) no longer matches its recorded checksum", drifted, known[drifted].Name),
			false, "restore the original migration definition; applied migrations are immutable")
	}
	if unknown > 0 {
		return newFailure(KindSchemaUnsupported, "migrate",
			fmt.Sprintf("the store contains migration %d, which this binary does not define", unknown),
			true, "this binary predates the installed store; restart the session to use the installed release")
	}
	return nil
}
