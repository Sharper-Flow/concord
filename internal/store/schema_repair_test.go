package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// openMigrated returns a database at the current schema version.
func openMigrated(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "repair.db")
	db, err := sql.Open("sqlite", SQLiteFileURI(path))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if err := Migrate(context.Background(), db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

// One database that has not changed must produce one refusal, whichever order
// the range happens to take. checkManifest reads a map, and Go randomizes map
// order, so a refusal built from the first entry reached names a different
// migration between runs and reads as the database advancing under the
// operator. Repetition is the assertion here: a single call cannot tell a
// stable answer from a lucky one.
func TestManifestRefusalNamesTheSameMigrationEveryTime(t *testing.T) {
	t.Parallel()

	baseline := func() map[int]appliedMigration {
		applied := map[int]appliedMigration{}
		for _, m := range migrations {
			applied[m.Version] = appliedMigration{Checksum: m.checksum()}
		}
		return applied
	}
	const attempts = 200

	t.Run("drift names the earliest divergence", func(t *testing.T) {
		t.Parallel()
		applied := baseline()
		// Two historical migrations drift at once. The earliest is the point
		// where the live schema and this binary parted, so it is the one the
		// operator must restore first.
		early, late := migrations[1].Version, migrations[len(migrations)-1].Version
		applied[early] = appliedMigration{Checksum: "forged-early"}
		applied[late] = appliedMigration{Checksum: "forged-late"}

		want := "migration " + strconv.Itoa(early) + " "
		for i := 0; i < attempts; i++ {
			err := checkManifest(applied)
			var failure *Failure
			if !failureAs(err, &failure) || failure.Kind != KindSchemaDrift {
				t.Fatalf("attempt %d: err=%v, want schema_drift", i, err)
			}
			if !strings.Contains(failure.Detail, want) {
				t.Fatalf("attempt %d: refusal %q must name migration %d, the earliest drift", i, failure.Detail, early)
			}
		}
	})

	t.Run("unsupported names the highest unknown version", func(t *testing.T) {
		t.Parallel()
		applied := baseline()
		lower := CurrentSchemaVersion() + 1
		highest := CurrentSchemaVersion() + 5
		for version := lower; version <= highest; version++ {
			applied[version] = appliedMigration{Checksum: "future"}
		}

		want := "migration " + strconv.Itoa(highest)
		for i := 0; i < attempts; i++ {
			err := checkManifest(applied)
			var failure *Failure
			if !failureAs(err, &failure) || failure.Kind != KindSchemaUnsupported {
				t.Fatalf("attempt %d: err=%v, want schema_unsupported", i, err)
			}
			if !strings.Contains(failure.Detail, want) {
				t.Fatalf("attempt %d: refusal %q must name schema version %d, the highest breaking migration", i, failure.Detail, highest)
			}
		}
	})
}
