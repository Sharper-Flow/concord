// Package store holds Concord's local SQLite authority: current domain rows,
// effect receipts, and transactional write guards.
//
// One database file is the whole live authority for an installation.
// Product and Project scope are domain concepts inside that file, never
// separate files.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/sharper-flow/concord/internal/store/internal/sqlitedb"
	"github.com/sharper-flow/concord/internal/version"
)

const (
	driverName        = sqlitedb.DriverName
	pragmaBusyTimeout = sqlitedb.BusyTimeout
)

// Store is an open handle to the local authority.
type Store struct {
	db    *sql.DB
	path  string
	Clock func() time.Time

	// retireProbeInterleave is the deterministic test seam that runs between
	// the retirement evaluation's git probe phase and its final transaction,
	// so a test can interleave a committed state change into exactly that
	// window. Production leaves it nil.
	retireProbeInterleave func()

	// durableCommits counts the durable transactions this handle committed.
	durableCommits atomic.Uint64
}

func (s *Store) now() time.Time {
	if s == nil || s.Clock == nil {
		return time.Now().UTC()
	}
	return s.Clock().UTC()
}

func nowFromClock(clock func() time.Time) time.Time {
	if clock == nil {
		return time.Now().UTC()
	}
	return clock().UTC()
}

func firstClock(clocks []func() time.Time) func() time.Time {
	if len(clocks) == 0 {
		return nil
	}
	return clocks[0]
}

// DatabaseForTesting exposes the raw handle only to tests and fixtures.
// Production code must use typed store operations so the store owns its
// transaction and projection boundaries. boundary_test.go enforces this
// seam through the toolchain parser.
func (s *Store) DatabaseForTesting() *sql.DB {
	if s == nil {
		return nil
	}
	return s.db
}

// Path reports the database file backing this store.
func (s *Store) Path() string { return s.path }

// Close releases the handle.
func (s *Store) Close() error { return s.db.Close() }

// DefaultPath reports the platform data-directory location of the single local
// authority. The database lives outside any Project repository.
func DefaultPath() (string, error) {
	if dataHome := os.Getenv("XDG_DATA_HOME"); dataHome != "" {
		return filepath.Join(dataHome, "concord", "concord.db"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", newFailure(KindUnavailable, "default_path",
			"neither XDG_DATA_HOME nor a user home directory is set", false,
			"set XDG_DATA_HOME or HOME, or pass an explicit database path")
	}
	return filepath.Join(home, ".local", "share", "concord", "concord.db"), nil
}

// Open prepares the authority at path, creating the file and its parent
// directory when absent. A fresh store migrates; an existing store with pending
// migrations refuses with KindUpgradeRequired.
// An unstamped build migrates only a fresh store and admits an existing
// store only when every known migration is already applied.
func Open(ctx context.Context, path string) (*Store, error) {
	s, err := openUnmigrated(ctx, path, true)
	if err != nil {
		return nil, err
	}
	if err := s.migrateOpen(ctx); err != nil {
		_ = s.db.Close()
		return nil, err
	}
	if err := s.finishOpen(ctx); err != nil {
		_ = s.db.Close()
		return nil, err
	}
	return s, nil
}

// OpenMaintenance admits an existing current-schema store without initialization
// or migration. The caller must exclude sessions for the handle's lifetime.
func OpenMaintenance(ctx context.Context, path string) (*Store, error) {
	present, fresh, pending, err := inspectPendingMigrations(ctx, path)
	if err != nil {
		return nil, err
	}
	if !present || fresh || pending {
		return nil, newFailure(KindUnavailable, "maintenance_open", "store is not initialized at the current schema", false, "upgrade the store before maintenance")
	}
	ro, err := openReadonlyStore(path)
	if err != nil {
		return nil, err
	}
	var journal string
	err = ro.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journal)
	if err == nil && !strings.EqualFold(journal, "wal") {
		err = fmt.Errorf("store is not in WAL mode")
	}
	if err == nil {
		_, err = InstallationKey(ctx, ro)
	}
	if err == nil {
		err = mechanismFailure(sqlitedb.RefuseStrandedWriteGuard(ctx, ro))
	}
	if err == nil {
		err = validateMembershipInvariants(ctx, ro)
	}
	_ = ro.Close()
	if err != nil {
		return nil, err
	}
	db, err := sqlitedb.Open(dataSourceName(path) + "&mode=rw")
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, path: path, Clock: func() time.Time { return time.Now().UTC() }}
	if err := s.verifyPragmas(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// migrateOpen migrates only a fresh store.
func (s *Store) migrateOpen(ctx context.Context) error {
	var err error
	unstampedFresh := false
	if version.Value == version.Development {
		_, unstampedFresh, err = unstampedStoreFresh(ctx, s.db)
		if err != nil {
			return err
		}
	}
	if version.Value != version.Development || unstampedFresh {
		if version.Value == version.Development {
			err = migrateUnstamped(ctx, s.db, s.Clock)
		} else {
			err = migrateAtOpen(ctx, s.db, s.Clock)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// UpgradeReport states what one Upgrade call applied.
type UpgradeReport struct {
	// Applied lists the migration versions this call applied, in order.
	Applied []int `json:"applied"`
	// SchemaVersion is the highest applied migration after the call.
	SchemaVersion int `json:"schema_version"`
}

// Upgrade applies every pending migration. An unstamped build refuses pending
// migrations in an existing store and applies them only to a fresh store.
func Upgrade(ctx context.Context, path string) (UpgradeReport, error) {
	s, err := openUnmigrated(ctx, path, version.Value == version.Development)
	if err != nil {
		return UpgradeReport{}, err
	}
	defer func() { _ = s.db.Close() }()
	unstampedFresh := false
	var before map[int]appliedMigration
	if version.Value == version.Development {
		before, unstampedFresh, err = unstampedStoreFresh(ctx, s.db)
	}
	if err != nil {
		return UpgradeReport{}, err
	}
	var after map[int]appliedMigration
	var committed []int
	if version.Value == version.Development && !unstampedFresh {
		after = before
	} else {
		if version.Value == version.Development {
			committed, err = migrate(ctx, s.db, migrateForUnstamped, s.Clock)
		} else {
			committed, err = migrate(ctx, s.db, migrateForUpgrade, s.Clock)
		}
		if err != nil {
			return UpgradeReport{}, err
		}
		after, err = manifestVersions(ctx, s.db)
		if err != nil {
			return UpgradeReport{}, err
		}
	}
	if err := s.finishOpen(ctx); err != nil {
		return UpgradeReport{}, err
	}
	report := UpgradeReport{Applied: []int{}}
	report.Applied = append(report.Applied, committed...)
	for version := range after {
		if version > report.SchemaVersion {
			report.SchemaVersion = version
		}
	}
	return report, nil
}

// manifestVersions reads the applied manifest; a database with no manifest
// table reads as empty.
func manifestVersions(ctx context.Context, db *sql.DB) (map[int]appliedMigration, error) {
	snapshot := inspectManifestSnapshot(ctx, db, "manifestVersions")
	if snapshot.inspectErr != nil {
		return nil, wrapFailure(KindUnavailable, "upgrade", "cannot inspect the schema manifest", true,
			"confirm the database is readable", snapshot.inspectErr)
	}
	if !snapshot.present {
		return map[int]appliedMigration{}, snapshot.emptyErr
	}
	if snapshot.appliedErr != nil {
		return nil, snapshot.appliedErr
	}
	if len(snapshot.applied) == 0 {
		return nil, unknownManifest()
	}
	return snapshot.applied, checkManifest(snapshot.applied)
}

// openUnmigrated prepares the file, the directory, and the connection without
// touching the schema. Open and Upgrade share it and differ only in the
// migration scope they apply next. With refusePending, an existing store with
// pending migrations is refused in the read-only preflight, before any effect;
// the migration pass rechecks inside its transaction.
func openUnmigrated(ctx context.Context, path string, refusePending bool) (*Store, error) {
	if path == "" {
		return nil, newFailure(KindUnavailable, "open", "empty database path", false,
			"pass a database path or use DefaultPath")
	}
	if err := AdmitStorePath(path); err != nil {
		return nil, err
	}
	if err := preflightExistingStore(ctx, path, refusePending); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil { //nolint:gosec // path is the explicit operator-selected authority path and private permissions constrain its parent.
		return nil, wrapFailure(KindUnavailable, "open", "cannot create the data directory", true,
			"check directory permissions", err)
	}
	if err := os.Chmod(filepath.Dir(path), 0o700); err != nil { //nolint:gosec // the explicit authority parent is forced to private directory permissions.
		return nil, wrapFailure(KindUnavailable, "open", "cannot secure the data directory", true,
			"check directory permissions", err)
	}

	db, err := sqlitedb.Open(dataSourceName(path))
	if err != nil {
		return nil, wrapFailure(KindUnavailable, "open", "cannot open the database", true,
			"check the database path and permissions", err)
	}

	s := &Store{db: db, path: path, Clock: func() time.Time { return time.Now().UTC() }}
	if err := s.verifyPragmas(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func preflightExistingStore(ctx context.Context, path string, refusePending bool) error {
	if _, err := os.Stat(path); err != nil { //nolint:gosec // path is the explicit operator-selected authority path AdmitStorePath already admitted.
		if os.IsNotExist(err) {
			return nil
		}
		return wrapFailure(KindUnavailable, "open", "cannot inspect the database path", true, "check the database path and permissions", err)
	}
	db, err := openReadonlyStore(path)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	applied, fresh, err := readAppliedFromDB(ctx, db, path)
	if err != nil || fresh {
		return err
	}
	if err := checkManifest(applied); err != nil || !refusePending {
		return err
	}
	for _, m := range migrations {
		if _, done := applied[m.Version]; !done {
			if version.Value == version.Development {
				return unstampedMigrationRefused(applied)
			}
			return upgradeRequired(m)
		}
	}
	return nil
}

// finishOpen runs the post-migration steps every opener shares: the stranded
// write-guard refusal, private file permissions, the installation key, and the
// membership invariants. A committed write_guard row means a write scope never
// closed cleanly, so ordinary use stays refused until offline recovery runs.
func (s *Store) finishOpen(ctx context.Context) error {
	if err := mechanismFailure(sqlitedb.RefuseStrandedWriteGuard(ctx, s.db)); err != nil {
		return err
	}
	if err := os.Chmod(s.path, 0o600); err != nil { //nolint:gosec // the explicit authority file is forced to private file permissions after migration.
		return wrapFailure(KindUnavailable, "open", "cannot secure the database file", true,
			"check database file permissions", err)
	}
	if err := ensureInstallationKey(ctx, s.db, s.now()); err != nil {
		return err
	}
	return validateMembershipInvariants(ctx, s.db)
}

// ensureInstallationKey supplies the open lifecycle's timestamp and failure envelope.
func ensureInstallationKey(ctx context.Context, db *sql.DB, createdAt ...time.Time) error {
	when := nowFromClock(nil)
	if len(createdAt) > 0 {
		when = createdAt[0]
	}
	return mechanismFailure(sqlitedb.EnsureInstallationKey(ctx, db, when))
}

// InstallationKey returns the authority-owned key for authenticated cursors.
// The bytes are never serialized into an agent response.
//
// The queryer must be a live handle; callers guard their own handle before
// calling in.
func InstallationKey(ctx context.Context, q queryer) ([]byte, error) {
	key, err := sqlitedb.InstallationKey(ctx, q)
	return key, mechanismFailure(err)
}

// dataSourceName builds the connection string. Every setting travels in the
// data source name because SQLite applies these settings per connection: a
// one-off statement after opening would configure a single pooled connection
// and silently leave the rest at their defaults.
//
// The busy timeout is listed first so it is already in force if this connection
// is the one that converts the journal to write-ahead logging.
func dataSourceName(path string) string {
	return sqlitedb.DSN(path)
}

// SQLiteFileURI returns a file: URI without connection options for a filesystem
// path. It escapes SQLite's filename delimiters and leaves other bytes unchanged.
func SQLiteFileURI(path string) string {
	return sqlitedb.FileURI(path)
}

// verifyPragmas reads the settings back from a live connection. A data source
// name that is accepted but not applied is a silent failure mode, so the
// settings are confirmed rather than assumed.
func (s *Store) verifyPragmas(ctx context.Context) error {
	return mechanismFailure(sqlitedb.VerifyPragmas(ctx, s.db))
}
