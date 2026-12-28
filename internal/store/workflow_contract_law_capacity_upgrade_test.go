package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const (
	lawCapacityPredecessor = 204
	lawCapacitySuccessor   = 205
)

func TestWorkflowContractLawCapacityUpgradePreservesPopulatedStore(t *testing.T) {
	useStampedBuild(t)
	path := filepath.Join(t.TempDir(), "store.db")
	db := lawCapacityFixture(t, path)
	before := retirementUpgradeSnapshot(t, db)
	schema := lawCapacitySchema(t, db)
	wantDefinition := lawCapacityDefinition(t, db)
	for _, column := range []string{"spec_mandate", "law_modifies"} {
		wantDefinition = lawCapacityReplaceBound(t, wantDefinition, column)
	}
	assertLawCapacityBackup(t, path, before)

	report, err := Upgrade(t.Context(), path)
	if err != nil {
		t.Fatalf("upgrade populated schema 204: %v", err)
	}
	if report.SchemaVersion != lawCapacitySuccessor || !reflect.DeepEqual(report.Applied, []int{lawCapacitySuccessor}) {
		t.Errorf("upgrade report = %+v, want only migration %d", report, lawCapacitySuccessor)
	}
	after := retirementUpgradeSnapshot(t, db)
	if got, old := after["schema_migrations"], before["schema_migrations"]; len(got) != len(old)+1 ||
		!reflect.DeepEqual(got[:len(old)], old) || got[len(old)][0] != int64(lawCapacitySuccessor) {
		t.Errorf("upgrade manifest must preserve every predecessor record and append only %d", lawCapacitySuccessor)
	}
	for _, name := range []string{"schema", "schema_migrations", "store_revision"} {
		delete(before, name)
		delete(after, name)
	}
	assertLawCapacityRows(t, after, before)
	for _, row := range schema {
		if row[1] == "table" && row[2] == "workflow_contracts" {
			row[5] = wantDefinition
		}
	}
	if got := lawCapacitySchema(t, db); !reflect.DeepEqual(got, schema) {
		t.Error("sqlite_schema must differ only in the two workflow_contracts CHECK bounds")
	}
	assertLawCapacityIntegrity(t, db)

	freshPath := filepath.Join(t.TempDir(), "fresh.db")
	fresh, err := Open(t.Context(), freshPath)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	if got, want := lawCapacityDefinition(t, db), lawCapacityDefinition(t, fresh.db); got != want {
		t.Errorf("upgraded workflow_contracts definition differs from fresh:\nupgraded: %s\nfresh: %s", got, want)
	}
	for _, column := range []string{"spec_mandate", "law_modifies"} {
		t.Run(column, func(t *testing.T) {
			assertLawCapacityInsertBoundary(t, db, column)
		})
	}

	pinned := lawCapacityFixture(t, filepath.Join(t.TempDir(), "pinned.db"))
	if err := migrateLawCapacityOnSameConnection(t, pinned); err != nil {
		t.Fatalf("Migrate on a single connection: %v", err)
	}
}

func TestWorkflowContractLawCapacityUpgradeRefusesUnexpectedDefinition(t *testing.T) {
	useStampedBuild(t)
	path := filepath.Join(t.TempDir(), "store.db")
	db := lawCapacityFixture(t, path)
	unexpected := lawCapacityReplaceBound(t, lawCapacityDefinition(t, db), "law_modifies")
	retirementUpgradeExec(t, db, `PRAGMA writable_schema=ON`)
	retirementUpgradeExec(t, db, `UPDATE sqlite_schema SET sql=? WHERE type='table' AND name='workflow_contracts'`, unexpected)
	retirementUpgradeExec(t, db, `PRAGMA writable_schema=OFF`)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	// Reopen so SQLite parses the changed definition rather than using its cache.
	db, err := sql.Open(driverName, dataSourceName(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	assertLawCapacityIntegrity(t, db)
	before := retirementUpgradeSnapshot(t, db)
	schema := lawCapacitySchema(t, db)
	assertUnchanged := func() {
		t.Helper()
		assertLawCapacityRows(t, retirementUpgradeSnapshot(t, db), before)
		if got := lawCapacitySchema(t, db); !reflect.DeepEqual(got, schema) {
			t.Error("refused upgrade changed sqlite_schema")
		}
	}
	assertRefused := func(operation string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "workflow_contracts") {
			t.Errorf("%s with an unexpected workflow_contracts definition = %v, want schema refusal", operation, err)
		}
	}
	report, err := Upgrade(t.Context(), path)
	assertRefused("Upgrade", err)
	if len(report.Applied) != 0 {
		t.Errorf("refused upgrade reported applied migrations: %+v", report)
	}
	assertUnchanged()
	assertRefused("Migrate", migrateLawCapacityOnSameConnection(t, db))
	assertUnchanged()
	assertLawCapacityIntegrity(t, db)
}

func TestWorkflowContractLawCapacityUpgradeResetsWritableSchemaOnSQLError(t *testing.T) {
	db := lawCapacityFixture(t, filepath.Join(t.TempDir(), "store.db"))
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	retirementUpgradeExec(t, db, `CREATE TEMP TABLE law_capacity_connection (marker INTEGER)`)
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	// Force the UPDATE to fail after enabling writable_schema but before RESET.
	if _, err := tx.ExecContext(t.Context(), `PRAGMA query_only=ON`); err != nil {
		t.Fatal(err)
	}
	var step migration
	for _, candidate := range migrations {
		if candidate.Version == lawCapacitySuccessor {
			step = candidate
			break
		}
	}
	if step.Version == 0 {
		t.Fatal("no law capacity migration")
	}
	if err := applyMigration(t.Context(), tx, step); err == nil || !strings.Contains(err.Error(), "readonly") {
		t.Errorf("migration error = %v, want the SQLite read-only refusal", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	assertMigrationConnectionSafe(t, db)
}

func TestWorkflowContractLawCapacityUpgradeResetsWritableSchemaOnCancellation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.db")
	seed := lawCapacityFixture(t, path)
	schema := lawCapacitySchema(t, seed)
	if err := seed.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	connector := &schemaEditCancelConnector{base: &restoreFaultConnector{dsn: dataSourceName(path)}, cancel: cancel}
	db := sql.OpenDB(connector)
	defer db.Close()
	db.SetMaxOpenConns(1)
	retirementUpgradeExec(t, db, `CREATE TEMP TABLE law_capacity_connection (marker INTEGER)`)

	versions, err := migrateOnce(ctx, db, migrateForUpgrade)
	if !connector.reached.Load() {
		t.Fatalf("cancellation did not reach the schema edit: %v", err)
	}
	var failure *Failure
	if len(versions) != 0 || !errors.Is(err, context.Canceled) || !errors.As(err, &failure) || failure.EffectPossible {
		t.Errorf("canceled migration = %v, %v, want a cancellation with a proved rollback", versions, err)
	}
	assertMigrationConnectionSafe(t, db)
	if got := lawCapacitySchema(t, db); !reflect.DeepEqual(got, schema) {
		t.Error("canceled migration changed sqlite_schema")
	}
	assertLawCapacityIntegrity(t, db)
}

// schemaEditCancelConnector cancels the caller after the real driver has edited
// sqlite_schema and before the migration resets writable_schema.
type schemaEditCancelConnector struct {
	base    *restoreFaultConnector
	cancel  context.CancelFunc
	reached atomic.Bool
}

func (c *schemaEditCancelConnector) Driver() driver.Driver { return c.base.Driver() }

func (c *schemaEditCancelConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.base.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &schemaEditCancelConn{restoreFaultConn: conn.(*restoreFaultConn), owner: c}, nil
}

// schemaEditCancelConn forwards the session interfaces so database/sql pools
// the connection after a rollback, as it does with the unwrapped driver.
type schemaEditCancelConn struct {
	*restoreFaultConn
	owner *schemaEditCancelConnector
}

func (c *schemaEditCancelConn) ResetSession(ctx context.Context) error {
	return c.Conn.(driver.SessionResetter).ResetSession(ctx)
}

func (c *schemaEditCancelConn) IsValid() bool {
	return c.Conn.(driver.Validator).IsValid()
}

func (c *schemaEditCancelConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	edit, _, found := strings.Cut(query, "PRAGMA writable_schema=RESET;")
	if !found {
		return c.restoreFaultConn.ExecContext(ctx, query, args)
	}
	if _, err := c.restoreFaultConn.ExecContext(ctx, edit, args); err != nil {
		return nil, err
	}
	c.owner.reached.Store(true)
	c.owner.cancel()
	// A transaction bound to the canceled context would be settled by
	// database/sql in this window. The expected result does not depend on it.
	time.Sleep(20 * time.Millisecond)
	return nil, ctx.Err()
}

func lawCapacityFixture(t *testing.T, path string) *sql.DB {
	t.Helper()
	db := openMigratedTo(t, path, lawCapacityPredecessor)
	actor := DeriveWorkflowActorRef("principal:one", "client:one", "agent:one", "session:one")
	exec := func(query string, args ...any) { retirementUpgradeExec(t, db, query, args...) }
	exec(`INSERT INTO write_guard(active) VALUES(1);
INSERT INTO work_items(id,kind,title,lifecycle,version,created_at,updated_at) VALUES
    ('work-one','task','First work','needed',1,'time','time'),
    ('work-two','task','Other work','needed',1,'time','time');
INSERT INTO products(id,display_name,stage_maturity,stage_audience_commitment,version,created_at,updated_at)
    VALUES('product','Product','prototype','operator_only',1,'time','time');
INSERT INTO projects(id,display_name,version,created_at,updated_at) VALUES('project','Project',1,'time','time');
INSERT INTO product_projects(product_id,project_id,role) VALUES('product','project','primary');
INSERT INTO work_projects(work_id,project_id,role) VALUES('work-one','project','primary'),('work-two','project','primary');
INSERT INTO workflow_actors(actor_ref,principal_ref,client_ref,agent_ref,session_ref,actor_class,first_seen_at)
    VALUES(?,'principal:one','client:one','agent:one','session:one','agent','time');`, actor)
	const insert = `INSERT INTO workflow_contracts(work_id,contract_version,consequence_class,approved_at,approved_by,spec_mandate,law_modifies,law_boundary_version)
VALUES(?,?,'internal_sqlite','time',?,?,?,1)`
	for _, v := range []int{1, 2} {
		exec(insert, "work-one", v, actor, lawCapacityList(t, fmt.Sprintf("spec-%d", v), 32), lawCapacityList(t, fmt.Sprintf("law-%d", v), 32))
	}
	exec(insert, "work-two", 1, actor, "[]", "[]")
	exec(`UPDATE workflow_contracts SET superseded_by=2,supersession_seq=1 WHERE work_id='work-one' AND contract_version=1;
INSERT INTO workflow_architecture_bindings VALUES('work-one',2,'product','domain-home','sha256:' || lower(hex(zeroblob(32))));
INSERT INTO workflow_contract_affected_domains VALUES('work-one',2,'domain-affected');
INSERT INTO workflow_contract_domain_additions VALUES('work-one',2,'domain-new');
INSERT INTO workflow_law_addition_reservations VALUES('product','law:new','work-one',2,'domain-home');
INSERT INTO workflow_contract_law_additions VALUES('work-one',2,'product','law:new','domain-home','work-one',2);
INSERT INTO workflow_contract_verification_obligations VALUES('work-one',2,'law:new','verify-new');
INSERT INTO effect_receipts(event_id,effect_seq,kind,subject_type,subject_id,actor,payload_version)
    VALUES('overlap-receipt',1,'workflow.overlap','work_item','work-one',?,1);
INSERT INTO workflow_overlap_resolutions(resolution_id,event_seq,product_id,from_work_id,to_work_id,from_contract_version,to_contract_version,resolution_kind,reason,created_at)
    VALUES('overlap',1,'product','work-one','work-two',2,1,'compatible_with','separate changes','time');
INSERT INTO workflow_premise_confirmations VALUES('work-one',2,?,'time');
DELETE FROM write_guard`, actor, actor)
	if err := ensureInstallationKey(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	assertLawCapacityIntegrity(t, db)
	return db
}

func lawCapacityList(t *testing.T, prefix string, size int) string {
	t.Helper()
	list := make([]string, size)
	for i := range list {
		list[i] = fmt.Sprintf("%s:%03d", prefix, i)
	}
	payload, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	return string(payload)
}

func lawCapacityDefinition(t *testing.T, db *sql.DB) string {
	t.Helper()
	var definition string
	if err := db.QueryRowContext(t.Context(), `SELECT sql FROM sqlite_schema WHERE type='table' AND name='workflow_contracts'`).Scan(&definition); err != nil {
		t.Fatal(err)
	}
	return definition
}

func lawCapacityReplaceBound(t *testing.T, definition, column string) string {
	t.Helper()
	bound := "json_array_length(" + column + ") BETWEEN 0 AND "
	if strings.Count(definition, bound+"32") != 1 {
		t.Fatalf("schema 204 fixture must have one 32-entry %s CHECK", column)
	}
	return strings.Replace(definition, bound+"32", bound+"128", 1)
}

func expectWorkflowContractLawCapacitySchema(t *testing.T, schema [][]any) {
	t.Helper()
	for _, row := range schema {
		if row[0] == "table" && row[1] == "workflow_contracts" {
			row[3] = lawCapacityReplaceBound(t, lawCapacityReplaceBound(t, row[3].(string), "spec_mandate"), "law_modifies")
			return
		}
	}
	t.Fatal("missing workflow_contracts table definition")
}

func lawCapacitySchema(t *testing.T, db *sql.DB) [][]any {
	t.Helper()
	return retirementUpgradeRows(t, db, `SELECT rowid,type,name,tbl_name,rootpage,sql FROM sqlite_schema ORDER BY rowid`)
}

func assertLawCapacityRows(t *testing.T, got, want map[string][][]any) {
	t.Helper()
	for name, wantRows := range want {
		if gotRows, ok := got[name]; !ok || !reflect.DeepEqual(gotRows, wantRows) {
			t.Errorf("%s rows changed", name)
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("unexpected table %s", name)
		}
	}
}

func assertLawCapacityBackup(t *testing.T, path string, before map[string][][]any) {
	t.Helper()
	snapshot := filepath.Join(t.TempDir(), "predecessor.db")
	manifest, err := BackupDatabase(t.Context(), path, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := VerifyBackup(t.Context(), snapshot)
	if err != nil || verified.SchemaVersion != lawCapacityPredecessor || verified.DBChecksum == "" || verified.DBChecksum != manifest.DBChecksum {
		t.Fatalf("verified predecessor snapshot = %+v, %v", verified, err)
	}
	db, err := sql.Open(driverName, readOnlyDataSource(snapshot))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	assertLawCapacityRows(t, retirementUpgradeSnapshot(t, db), before)
}

func assertLawCapacityIntegrity(t *testing.T, db *sql.DB) {
	t.Helper()
	assertRetirementForeignKeys(t, db)
	if got := retirementUpgradeRows(t, db, `PRAGMA integrity_check`); !reflect.DeepEqual(got, [][]any{{"ok"}}) {
		t.Fatalf("integrity_check = %v", got)
	}
}

func assertLawCapacityInsertBoundary(t *testing.T, db *sql.DB, column string) {
	t.Helper()
	ctx := t.Context()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := enterWrite(ctx, tx); err != nil {
		t.Fatal(err)
	}
	// Keep the other column empty so neither rejection can mask a weak CHECK.
	insert := `INSERT INTO workflow_contracts(work_id,contract_version,consequence_class,approved_at,approved_by,spec_mandate,law_modifies)
SELECT work_id,?,consequence_class,approved_at,approved_by,?,? FROM workflow_contracts WHERE work_id='work-one' AND contract_version=2`
	for _, size := range []int{128, 129} {
		spec, laws := "[]", "[]"
		switch column {
		case "spec_mandate":
			spec = lawCapacityList(t, "spec", size)
		case "law_modifies":
			laws = lawCapacityList(t, "law", size)
		}
		result, err := tx.ExecContext(ctx, insert, size, spec, laws)
		if size == 128 {
			if err != nil {
				t.Errorf("%s insert at 128 entries failed: %v", column, err)
				continue
			}
			if count, err := result.RowsAffected(); err != nil || count != 1 {
				t.Errorf("%s insert at 128 affected %d rows: %v", column, count, err)
			}
			continue
		}
		var sqliteErr *sqlite.Error
		if !errors.As(err, &sqliteErr) || sqliteErr.Code() != sqlite3.SQLITE_CONSTRAINT_CHECK ||
			!strings.Contains(err.Error(), "json_array_length("+column+")") {
			t.Errorf("%s insert at 129 entries = %v, want SQLite CHECK for %s", column, err, column)
		}
	}
}

func migrateLawCapacityOnSameConnection(t *testing.T, db *sql.DB) error {
	t.Helper()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	// A TEMP table establishes that the connection was not replaced after Migrate.
	retirementUpgradeExec(t, db, `CREATE TEMP TABLE law_capacity_connection (marker INTEGER)`)
	err := Migrate(t.Context(), db)
	assertMigrationConnectionSafe(t, db)
	return err
}

func assertMigrationConnectionSafe(t *testing.T, db *sql.DB) {
	t.Helper()
	if got := retirementUpgradeRows(t, db, `SELECT name FROM sqlite_temp_schema WHERE name='law_capacity_connection'`); !reflect.DeepEqual(got, [][]any{{"law_capacity_connection"}}) {
		t.Fatal("migration connection not retained")
	}
	if got := retirementUpgradeRows(t, db, `PRAGMA writable_schema`); !reflect.DeepEqual(got, [][]any{{int64(0)}}) {
		t.Errorf("writable_schema after migration = %v, want off", got)
	}
}
