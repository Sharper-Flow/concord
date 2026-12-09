package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestSupportedMigrationFixture(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fixture.db")
	if err := openMigratedTo(t, path, 199).Close(); err != nil {
		t.Fatal(err)
	}
	if got := manifestMax(t, path); got != 199 {
		t.Fatalf("fixture schema = %d, want 199", got)
	}
}

// pendingWindow selects the first pending migration above the supported baseline.
func pendingWindow(t *testing.T) (pending migration, applied int) {
	t.Helper()
	for _, m := range migrations {
		if m.Version > 199 {
			return m, 199
		}
	}
	t.Fatal("no migration follows the supported baseline")
	return migration{}, 0
}

func manifestMax(t *testing.T, path string) int {
	t.Helper()
	db, err := sql.Open(driverName, dataSourceName(path))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var version int
	if err := db.QueryRowContext(context.Background(), `SELECT max(version) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	return version
}

func TestOpenStopsBeforeAPendingMigration(t *testing.T) {
	useStampedBuild(t)
	breaking, applied := pendingWindow(t)
	path := filepath.Join(t.TempDir(), "older.db")
	if err := openMigratedTo(t, path, applied).Close(); err != nil {
		t.Fatal(err)
	}

	_, err := Open(context.Background(), path)
	var failure *Failure
	if !failureAs(err, &failure) || failure.Kind != KindUpgradeRequired {
		t.Fatalf("Open() error = %v, want %s", err, KindUpgradeRequired)
	}
	if !strings.Contains(failure.Detail, strconv.Itoa(breaking.Version)) {
		t.Fatalf("refusal %q must name migration %d", failure.Detail, breaking.Version)
	}
	if !strings.Contains(failure.RecoveryAction, "concord upgrade") {
		t.Fatalf("recovery %q must name concord upgrade", failure.RecoveryAction)
	}
	if strings.Contains(failure.Detail+failure.RecoveryAction, "restart") {
		t.Fatalf("refusal %q %q must not ask for a restart", failure.Detail, failure.RecoveryAction)
	}
	if !failure.RetrySafe {
		t.Fatal("a refusal that writes nothing must be retry safe")
	}
	if got, want := manifestMax(t, path), applied; got != want {
		t.Fatalf("schema version after open = %d, want %d: open must not apply the breaking step", got, want)
	}

	// A second open refuses the same way without changing the manifest.
	_, err = Open(context.Background(), path)
	assertFailureKind(t, err, KindUpgradeRequired)
	if got, want := manifestMax(t, path), applied; got != want {
		t.Fatalf("schema version after second open = %d, want %d", got, want)
	}
}

func TestOpenAppliesEveryMigrationToAFreshDatabase(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "fresh.db")
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if got := manifestMax(t, path); got != CurrentSchemaVersion() {
		t.Fatalf("fresh database schema version = %d, want %d", got, CurrentSchemaVersion())
	}
}

func TestUpgradeMigratesOlderSchemaAppearingAfterEmptyManifestProbe(t *testing.T) {
	useStampedBuild(t)
	path := filepath.Join(t.TempDir(), "concord.db")
	hits := 0
	ctx := context.WithValue(context.Background(), schemaAbsentHookKey{}, func(probe string) {
		if probe != "migrationManifestCurrent" {
			return
		}
		hits++
		if err := openMigratedTo(t, path, 199).Close(); err != nil {
			t.Fatalf("close initializer: %v", err)
		}
	})
	report, err := Upgrade(ctx, path)
	if hits != 1 || err != nil {
		t.Fatalf("probe hits = %d, Upgrade() error = %v", hits, err)
	}
	want, current := migrationVersionsAfter(199), CurrentSchemaVersion()
	if !slices.Equal(report.Applied, want) || report.SchemaVersion != current || manifestMax(t, path) != current {
		t.Errorf("Upgrade() report = %+v, want migrations %v at schema %d", report, want, current)
	}
}

func TestUpgradeFreshStoreAndCurrentStore(t *testing.T) {
	useStampedBuild(t)
	path := filepath.Join(t.TempDir(), "concord.db")
	report, err := Upgrade(context.Background(), path)
	if err != nil || report.SchemaVersion != CurrentSchemaVersion() || len(report.Applied) == 0 {
		t.Fatalf("fresh Upgrade() = %+v, error = %v; want initialized store", report, err)
	}
	report, err = Upgrade(context.Background(), path)
	if err != nil || report.SchemaVersion != CurrentSchemaVersion() || len(report.Applied) != 0 {
		t.Fatalf("current Upgrade() = %+v, error = %v; want no migrations", report, err)
	}
}
