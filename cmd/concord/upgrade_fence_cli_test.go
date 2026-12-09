package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/hostlease"
	"github.com/sharper-flow/concord/internal/store"
	"github.com/sharper-flow/concord/internal/version"
	_ "modernc.org/sqlite"
)

func cliStoreRoot(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, "concord.db")
	t.Setenv(dbOverrideEnv, path)
	return path, root
}

func runUpgradeStdin(t *testing.T, stdin string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := runWithInput([]string{"upgrade"}, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

func pendingBreakingStore(t *testing.T, path string, unpoison bool) {
	t.Helper()
	seedCLIMigrationPrefix(t, path, 199)
	if unpoison {
		return
	}
	db, err := sql.Open("sqlite", store.SQLiteFileURI(path)+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("open raw: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TRIGGER fixture_reject_migration BEFORE INSERT ON schema_migrations WHEN NEW.version=200 BEGIN SELECT RAISE(ABORT, 'fixture migration failure'); END`); err != nil {
		t.Fatal(err)
	}
}

func migrationVersions(t *testing.T, path string) string {
	t.Helper()
	db, err := sql.Open("sqlite", store.SQLiteFileURI(path)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var versions string
	if err := db.QueryRow(`SELECT json_group_array(version) FROM (SELECT version FROM schema_migrations ORDER BY version)`).Scan(&versions); err != nil {
		t.Fatal(err)
	}
	return versions
}

func removeMigrationManifestTail(db *sql.DB, from int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.Query(`SELECT version FROM schema_migrations ORDER BY version`)
	if err != nil {
		return err
	}
	var versions []int
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return err
		}
		versions = append(versions, v)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for i, v := range versions {
		if v > store.CurrentSchemaVersion() {
			return fmt.Errorf("unknown fixture migration %d", v)
		}
		if v != i+199 {
			return fmt.Errorf("incomplete fixture manifest: missing migration %d", i+199)
		}
	}
	if len(versions) == 0 {
		return fmt.Errorf("empty fixture manifest")
	}
	if from == 0 {
		from = versions[len(versions)-1]
	}
	if from < 200 || from > versions[len(versions)-1] {
		return fmt.Errorf("invalid fixture manifest floor %d", from)
	}
	if _, err := tx.Exec(`DELETE FROM schema_migrations WHERE version >= ?`, from); err != nil {
		return fmt.Errorf("cannot remove the manifest tail: %w", err)
	}
	return tx.Commit()
}

func TestUpgradeFailureClosesItsOwnFenceAndCommitsNothing(t *testing.T) {
	previous := version.Value
	version.Value = "v-test"
	t.Cleanup(func() { version.Value = previous })
	path, root := cliStoreRoot(t)
	pendingBreakingStore(t, path, false)
	code, _, errOut := runUpgradeStdin(t, `{}`)
	if code != 1 {
		t.Fatalf("a colliding migration must fail the upgrade: %d %s", code, errOut)
	}
	fence, err := hostlease.ReadFence(root)
	if err != nil || fence != nil {
		t.Fatalf("a failed upgrade must close the fence it opened: %+v %v", fence, err)
	}
	pending, err := store.PendingMigrations(context.Background(), path)
	if err != nil || !pending {
		t.Fatalf("the failed upgrade changed the pending tail: %v %v", pending, err)
	}
}

func TestUpgradeKeepsTheFenceWhenFinishOpenFailsAfterACommit(t *testing.T) {
	previous := version.Value
	version.Value = "v-test"
	t.Cleanup(func() { version.Value = previous })
	path, root := cliStoreRoot(t)
	pendingBreakingStore(t, path, true)
	db, err := sql.Open("sqlite", store.SQLiteFileURI(path)+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DROP TABLE agent_installation_keys`); err != nil {
		t.Fatalf("cannot drop the installation cursor key table: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runUpgradeStdin(t, `{}`)
	if code != 1 {
		t.Fatalf("a poisoned finishOpen must refuse the upgrade: %d %s", code, errOut)
	}
	var outcome struct {
		Committed *bool  `json:"migration_committed"`
		Backup    string `json:"backup"`
	}
	if err := json.Unmarshal([]byte(out), &outcome); err != nil || outcome.Committed == nil || !*outcome.Committed || outcome.Backup == "" {
		t.Fatalf("post-commit outcome %q: %+v, %v", out, outcome, err)
	}
	pending, err := store.PendingMigrations(context.Background(), path)
	if err != nil || pending {
		t.Fatalf("the migration did not commit before the failure: %v %v", pending, err)
	}
	fence, err := hostlease.ReadFence(root)
	if err != nil || fence == nil {
		t.Fatalf("a post-commit error must retain the fence: %+v %v", fence, err)
	}
	if !strings.Contains(errOut, "fence retained") {
		t.Fatalf("the refusal must name the retained fence: %s", errOut)
	}
	entries, err := os.ReadDir(filepath.Join(root, "backups"))
	if err != nil {
		t.Fatal(err)
	}
	var snapshots []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), "pre-upgrade-") && !strings.Contains(entry.Name(), ".json") && !strings.HasSuffix(entry.Name(), "-wal") && !strings.HasSuffix(entry.Name(), "-shm") {
			snapshots = append(snapshots, filepath.Join(root, "backups", entry.Name()))
		}
	}
	if len(snapshots) != 1 {
		t.Fatalf("finish-open failure must retain one snapshot: %v", snapshots)
	}
	if _, err := store.VerifyBackup(context.Background(), snapshots[0]); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errOut, snapshots[0]) {
		t.Fatalf("finish-open failure must name retained snapshot: %s", errOut)
	}
}
