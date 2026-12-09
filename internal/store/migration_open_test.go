package store

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenRefusesPendingAdditiveWithoutWriting(t *testing.T) {
	useStampedBuild(t)
	path := filepath.Join(t.TempDir(), "store.db")
	current := CurrentSchemaVersion()
	if err := openMigratedTo(t, path, current).Close(); err != nil {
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
