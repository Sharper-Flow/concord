package store

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenRefusesPendingAdditiveWithoutWriting(t *testing.T) {
	useStampedBuild(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "store.db")
	current := CurrentSchemaVersion()
	if err := openMigratedTo(t, path, current).Close(); err != nil {
		t.Fatal(err)
	}
	for _, target := range []struct {
		path string
		mode os.FileMode
	}{{dir, 0o755}, {path, 0o644}} {
		if err := os.Chmod(target.path, target.mode); err != nil {
			t.Fatal(err)
		}
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	original := migrations
	t.Cleanup(func() { migrations = original })
	migrations = append(append([]migration(nil), migrations...), migration{
		Version: current + 1, Name: "additive_probe", SQL: `CREATE TABLE additive_probe (value TEXT);`,
	})
	s, err := Open(context.Background(), path)
	if s != nil {
		_ = s.Close()
	}
	var failure *Failure
	if !failureAs(err, &failure) || failure.Kind != KindUpgradeRequired || failure.EffectPossible {
		t.Fatalf("Open = %v; want no-effect upgrade_required", err)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(before) {
		t.Fatalf("refused open changed the store file: %v", err)
	}
	for _, target := range []struct {
		path string
		mode os.FileMode
	}{{dir, 0o755}, {path, 0o644}} {
		info, err := os.Stat(target.path)
		if err != nil || info.Mode().Perm() != target.mode {
			t.Fatalf("refused open changed %s permissions: %v %v", target.path, info, err)
		}
	}
	if got := manifestMax(t, path); got != current {
		t.Fatalf("manifest advanced to %d", got)
	}
}

func TestOpenUnknownMigrationRequiresRestart(t *testing.T) {
	useStampedBuild(t)
	path := filepath.Join(t.TempDir(), "store.db")
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.db.ExecContext(context.Background(), `INSERT INTO schema_migrations (version, name, checksum, applied_at, breaking) VALUES (9999, 'future', 'x', 'now', 0)`)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	s, err = Open(context.Background(), path)
	if s != nil {
		_ = s.Close()
	}
	var failure *Failure
	if !failureAs(err, &failure) || failure.Kind != KindSchemaUnsupported || failure.EffectPossible || !strings.Contains(failure.RecoveryAction, "restart") {
		t.Fatalf("Open = %v; want no-effect schema_unsupported with restart recovery", err)
	}
}

func TestUpgradeAppliesAllPendingMigrations(t *testing.T) {
	useStampedBuild(t)
	path := filepath.Join(t.TempDir(), "store.db")
	if err := openMigratedTo(t, path, 199).Close(); err != nil {
		t.Fatal(err)
	}
	report, err := Upgrade(context.Background(), path)
	if err != nil || report.SchemaVersion != CurrentSchemaVersion() || manifestMax(t, path) != CurrentSchemaVersion() {
		t.Fatalf("Upgrade = %+v, %v; want all pending steps", report, err)
	}
}
