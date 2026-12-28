package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/hostlease"
	"github.com/sharper-flow/concord/internal/store"
	"github.com/sharper-flow/concord/internal/version"
)

func snapshotUpgradeFixture(t *testing.T) (string, string) {
	t.Helper()
	return snapshotUpgradeFixtureAt(t, 199)
}

func snapshotUpgradeFixtureAt(t *testing.T, predecessor int) (string, string) {
	t.Helper()
	previous := version.Value
	version.Value = "v-test"
	t.Cleanup(func() { version.Value = previous })
	path, root := cliStoreRoot(t)
	seedCLIMigrationPrefix(t, path, predecessor)
	pending, err := store.PendingMigrations(context.Background(), path)
	if err != nil || !pending {
		t.Fatalf("fixture must have pending migrations: %v %v", pending, err)
	}
	return path, root
}

func TestUpgradeSnapshotPrecedesMigration(t *testing.T) {
	const predecessor = 204
	path, root := snapshotUpgradeFixtureAt(t, predecessor)
	before := migrationVersions(t, path)
	backup := snapshotDatabase
	t.Cleanup(func() { snapshotDatabase = backup })
	observed := false
	snapshotDatabase = func(ctx context.Context, source, destination string) (store.BackupManifest, error) {
		observed = true
		if fence, err := hostlease.ReadFence(root); err != nil || fence == nil {
			t.Errorf("snapshot must follow admission exclusion: %+v %v", fence, err)
		}
		pending, err := store.PendingMigrations(ctx, source)
		if err != nil || !pending || migrationVersions(t, source) != before {
			t.Errorf("snapshot started after a migration: %v %v", pending, err)
		}
		return backup(ctx, source, destination)
	}
	code, out, errOut := runUpgradeStdin(t, `{}`)
	if code != 0 || !observed {
		t.Fatalf("upgrade must invoke snapshot before migrating: %d observed=%v %s", code, observed, errOut)
	}
	var report struct {
		Backup string `json:"backup"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("upgrade must emit one JSON report: %v: %s", err, out)
	}
	if !strings.HasPrefix(report.Backup, filepath.Join(root, "backups")+string(filepath.Separator)) {
		t.Fatalf("the report must name a snapshot under the data root: %+v", report)
	}
	manifest, err := store.VerifyBackup(context.Background(), report.Backup)
	if err != nil || manifest.SchemaVersion != predecessor {
		t.Fatalf("snapshot must preserve pre-upgrade schema: %+v %v", manifest, err)
	}
	assertSnapshotLacksMigration(t, report.Backup, 205)
	pending, err := store.PendingMigrations(context.Background(), path)
	if err != nil || pending {
		t.Fatalf("upgrade did not apply the migration tail: %v %v", pending, err)
	}
	if fence, err := hostlease.ReadFence(root); err != nil || fence != nil {
		t.Fatalf("successful upgrade must close its fence: %+v %v", fence, err)
	}
}

func TestUpgradeSnapshotFailureCommitsNothingAndClosesOwnedFence(t *testing.T) {
	for _, failure := range []string{"destination", "verification"} {
		t.Run(failure, func(t *testing.T) {
			path, root := snapshotUpgradeFixture(t)
			before := migrationVersions(t, path)
			var failures []string
			if failure == "destination" {
				if err := os.WriteFile(filepath.Join(root, "backups"), []byte("not a directory"), 0o600); err != nil {
					t.Fatal(err)
				}
			} else {
				failures = seedSnapshotForeignKeyCorruption(t, path, "write_guard")
			}
			code, _, errOut := runUpgradeStdin(t, `{}`)
			if code != 1 {
				t.Fatalf("snapshot failure must refuse upgrade: code=%d error=%s", code, errOut)
			}
			if !strings.Contains(errOut, "snapshot") || !strings.Contains(errOut, filepath.Join(root, "backups", "pre-upgrade-")) {
				t.Errorf("refusal must name the snapshot cause and path: %s", errOut)
			}
			if failure == "verification" {
				assertSnapshotIntegrityAttribution(t, errOut, failures)
				assertNoQualifiedSnapshot(t, root)
			}
			pending, err := store.PendingMigrations(context.Background(), path)
			if err != nil || !pending || migrationVersions(t, path) != before {
				t.Errorf("snapshot failure changed schema: pending=%v error=%v", pending, err)
			}
			if fence, err := hostlease.ReadFence(root); err != nil || fence != nil {
				t.Errorf("snapshot failure must close its owned fence: %+v %v", fence, err)
			}
		})
	}
}

func TestUpgradeSnapshotSkippedWithoutPendingMigrations(t *testing.T) {
	for _, state := range []string{"absent", "current"} {
		t.Run(state, func(t *testing.T) {
			path, root := cliStoreRoot(t)
			if state == "current" {
				s, err := store.Open(context.Background(), path)
				if err != nil {
					t.Fatal(err)
				}
				if err := s.Close(); err != nil {
					t.Fatal(err)
				}
			}
			code, out, errOut := runUpgradeStdin(t, `{}`)
			var report struct {
				Backup string `json:"backup"`
			}
			if code != 0 || json.Unmarshal([]byte(out), &report) != nil || report.Backup != "" {
				t.Fatalf("upgrade without pending migrations: code=%d report=%s error=%s", code, out, errOut)
			}
			assertNoUpgradeSnapshot(t, root)
		})
	}
}

func assertNoUpgradeSnapshot(t *testing.T, root string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, "backups")); !os.IsNotExist(err) {
		t.Fatalf("run created a backup directory: %v", err)
	}
}

func TestUpgradeSnapshotRefusesExistingEmptyDatabase(t *testing.T) {
	path, root := cliStoreRoot(t)
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := runUpgradeStdin(t, `{}`)
	if code != 1 || !strings.Contains(errOut, "snapshot") {
		t.Errorf("only an absent source is exempt from snapshot verification: %d %s", code, errOut)
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() != 0 {
		t.Errorf("empty database snapshot refusal changed database: %v %v", info, err)
	}
	if fence, err := hostlease.ReadFence(root); err != nil || fence != nil {
		t.Fatalf("empty database refusal retained its owned fence: %+v %v", fence, err)
	}
}
