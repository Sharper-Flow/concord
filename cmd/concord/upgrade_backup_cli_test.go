package main

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/store"
	"github.com/sharper-flow/concord/internal/version"
)

// The snapshot precedes the first migration, so a migration that fails still
// leaves the pre-upgrade copy behind.
func TestUpgradeKeepsTheSnapshotWhenTheMigrationFails(t *testing.T) {
	previous := version.Value
	version.Value = "v-test"
	t.Cleanup(func() { version.Value = previous })
	path, root := cliStoreRoot(t)
	pendingMigrationStore(t, path, true)
	backup := snapshotDatabase
	t.Cleanup(func() { snapshotDatabase = backup })
	snapshotDatabase = func(ctx context.Context, source, destination string) (store.BackupManifest, error) {
		manifest, err := backup(ctx, source, destination)
		if err != nil {
			return manifest, err
		}
		// The rollback snapshot must be restorable. A source-only collision
		// after verification exercises a later live migration failure.
		db, err := sql.Open("sqlite", store.SQLiteFileURI(source))
		if err != nil {
			return manifest, err
		}
		_, err = db.ExecContext(ctx, `CREATE TRIGGER fixture_reject_migration BEFORE INSERT ON schema_migrations WHEN NEW.version=200 BEGIN SELECT RAISE(ABORT, 'fixture migration failure'); END`)
		if closeErr := db.Close(); err == nil {
			err = closeErr
		}
		return manifest, err
	}

	code, _, errOut := runUpgradeStdin(t, `{}`)
	if code != 1 {
		t.Fatalf("a colliding migration must fail the upgrade: %d %s", code, errOut)
	}
	if !strings.Contains(errOut, "fixture migration failure") {
		t.Fatalf("the verified snapshot must precede the source-only migration collision: %s", errOut)
	}
	entries, err := os.ReadDir(filepath.Join(root, "backups"))
	if err != nil {
		t.Fatalf("the backup directory must exist: %v", err)
	}
	var snapshots []string
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() && strings.HasPrefix(name, "pre-upgrade-") && !strings.HasSuffix(name, ".json") && !strings.HasSuffix(name, "-wal") && !strings.HasSuffix(name, "-shm") {
			snapshots = append(snapshots, name)
		}
	}
	if len(snapshots) != 1 {
		t.Fatalf("exactly one pre-upgrade snapshot must remain: %v", entries)
	}
	snapshot := filepath.Join(root, "backups", snapshots[0])
	if !strings.Contains(errOut, snapshot) {
		t.Errorf("migration failure must report retained snapshot %s: %s", snapshot, errOut)
	}
	if _, err := store.VerifyBackup(context.Background(), snapshot); err != nil {
		t.Fatalf("the snapshot must verify: %v", err)
	}
	assertSnapshotLacksMigration(t, snapshot, 200)
}

func assertSnapshotLacksMigration(t *testing.T, snapshot string, migration int) {
	t.Helper()
	db, err := sql.Open("sqlite", store.SQLiteFileURI(snapshot)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var applied int
	if err := db.QueryRow(`SELECT count(*) FROM schema_migrations WHERE version=?`, migration).Scan(&applied); err != nil {
		t.Fatal(err)
	}
	if applied != 0 {
		t.Fatalf("the snapshot already carries migration %d", migration)
	}
}
