package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/sharper-flow/concord/internal/store/internal/sqlitedb"
)

// KindReadinessUnknown indicates that the store's manifest cannot be trusted.
const KindReadinessUnknown FailureKind = "readiness_unknown"

// PendingMigrations reports whether an existing, initialized store has pending
// migrations. An absent or empty store returns false.
func PendingMigrations(ctx context.Context, path string) (bool, error) {
	present, fresh, pending, err := inspectPendingMigrations(ctx, path)
	return present && !fresh && pending, err
}

func inspectPendingMigrations(ctx context.Context, path string) (present, fresh, pending bool, err error) {
	if strings.TrimSpace(path) == "" {
		return false, false, false, newFailure(KindReadinessUnknown, "readiness", "empty database path", false, "pass the store path")
	}
	if err = AdmitStorePath(path); err != nil {
		return
	}
	if _, err = os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, true, false, nil
		}
		return false, false, false, wrapFailure(KindReadinessUnknown, "readiness", "cannot inspect the store", false, "confirm the path and permissions", err)
	}
	present = true
	db, err := openReadonlyStore(path)
	if err != nil {
		return present, false, false, err
	}
	defer func() { _ = db.Close() }()
	applied, fresh, err := readAppliedFromDB(ctx, db, path)
	if err != nil || fresh {
		return present, fresh, false, err
	}
	if err = checkManifest(applied); err != nil {
		return present, false, false, err
	}
	for _, m := range migrations {
		if _, ok := applied[m.Version]; !ok {
			return present, false, true, nil
		}
	}
	return present, false, false, nil
}

func openReadonlyStore(path string) (*sql.DB, error) {
	db, err := sqlitedb.Open(sqlitedb.ReadOnlyReadinessDSN(path))
	if err != nil {
		return nil, wrapFailure(KindReadinessUnknown, "readiness", "cannot open the store read-only", false, "confirm the database is readable", err)
	}
	if err := db.PingContext(context.Background()); err != nil {
		_ = db.Close()
		return nil, wrapFailure(KindReadinessUnknown, "readiness", "cannot reach the store read-only", false, "confirm the database is readable", err)
	}
	return db, nil
}

func readAppliedFromDB(ctx context.Context, db beginTxSource, path string) (map[int]appliedMigration, bool, error) {
	tx, err := beginReadTx(ctx, db)
	if err != nil {
		return nil, false, wrapFailure(KindReadinessUnknown, "readiness", "cannot begin the read-only snapshot", false, "confirm the database is readable", err)
	}
	defer func() { _ = tx.Rollback() }()
	var present string
	err = tx.QueryRowContext(ctx, `SELECT name FROM sqlite_schema WHERE type='table' AND name='schema_migrations'`).Scan(&present)
	if errors.Is(err, sql.ErrNoRows) {
		var objects int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema`).Scan(&objects); err != nil {
			return nil, false, wrapFailure(KindReadinessUnknown, "readiness", "cannot read the store's schema", false, "confirm the database is readable", err)
		}
		if objects == 0 {
			return nil, true, nil
		}
		return nil, false, newFailure(KindReadinessUnknown, "readiness", fmt.Sprintf("the store at %s has no schema manifest; its provenance is unknown", path), false, "do not activate; run the operator-owned offline bootstrap to rebuild the manifest")
	}
	if err != nil {
		return nil, false, wrapFailure(KindReadinessUnknown, "readiness", "cannot read the schema manifest", false, "confirm the database is readable", err)
	}
	applied, err := appliedMigrations(ctx, tx)
	if err != nil {
		return nil, false, wrapFailure(KindReadinessUnknown, "readiness", "cannot read the applied migrations", false, "do not activate; run the operator-owned offline bootstrap", err)
	}
	if len(applied) == 0 {
		return nil, false, newFailure(KindReadinessUnknown, "readiness", "the schema manifest is empty on a non-fresh store", false, "do not activate; run the operator-owned offline bootstrap")
	}
	return applied, false, nil
}
