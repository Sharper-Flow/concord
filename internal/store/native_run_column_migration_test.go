package store

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestNativeRunVerificationColumnUpgrade(t *testing.T) {
	useStampedBuild(t)
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "upgrade.db")
	db := openMigratedTo(t, path, 202)
	s := &Store{db: db}
	work := seedNativeRunFixture(t, s)
	actor := WorkflowActor{PrincipalRef: "principal-1", ClientRef: "client-1", AgentRef: "agent-1", SessionRef: "session-1", ActorClass: ActorAgent}
	for i, phase := range []string{"start", "health"} {
		status := []string{"started", "healthy"}[i]
		event, err := buildNativeRunEvent("op:"+phase, work, actor, time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC), int64(i+2), phase, "run-gate-1", "routing://prod", status, "https://evidence.invalid/run", "sha256:"+repeatHex("a"), "2026-08-20T12:00:00Z")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Transact(ctx, func(tx *Transaction) error {
			_, err := applyWorkflowOperationTx(ctx, tx.tx, Operation{Events: []Event{event}}, newWriteScope(tx.tx))
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	execInFold(t, s, `UPDATE workflow_native_runs SET verification_state='diverged_unexpected' WHERE phase='start'`, `UPDATE workflow_native_runs SET observation_id=NULL WHERE phase='health'`, `UPDATE external_observations SET verification_state='verified'`)
	const rowsQuery = `SELECT work_id,run_id,phase,status,event_id,reporting_authority_ref,actor_ref,native_subject_ref,subject_digest,evidence_ref,evidence_digest,asserted_at,recorded_at,capture_method,observed_universe,freshness_policy_ref,divergence_policy_ref,observation_id FROM workflow_native_runs ORDER BY phase`
	before := retirementUpgradeRows(t, db, rowsQuery)
	if len(before) != 2 {
		t.Fatalf("fixture rows = %d", len(before))
	}
	const tableSchema = `SELECT type,name,sql FROM sqlite_schema WHERE tbl_name='workflow_native_runs' ORDER BY type,name`
	schemaBefore := retirementUpgradeRows(t, db, tableSchema)
	const droppedColumn = ",\n    verification_state     TEXT NOT NULL DEFAULT 'unverified' CHECK(verification_state IN ('unverified','verified','diverged_expected','diverged_unexpected','unverifiable'))"
	wantSchema := make([][]any, 0, len(schemaBefore))
	for _, row := range schemaBefore {
		if row[0] == "table" {
			ddl, _ := row[2].(string)
			if !strings.Contains(ddl, droppedColumn) {
				t.Fatalf("predecessor table DDL lacks the dropped column definition: %s", ddl)
			}
			row = []any{row[0], row[1], strings.Replace(ddl, droppedColumn, "", 1)}
		}
		wantSchema = append(wantSchema, row)
	}
	report, err := Upgrade(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(report.Applied, []int{203, 204, 205}) {
		t.Fatalf("applied migrations = %v", report.Applied)
	}
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('workflow_native_runs') WHERE name='verification_state'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("verification_state remains after upgrade")
	}
	if after := retirementUpgradeRows(t, db, rowsQuery); !reflect.DeepEqual(before, after) {
		t.Fatalf("rows changed: before=%v after=%v", before, after)
	}
	if got := retirementUpgradeRows(t, db, tableSchema); !reflect.DeepEqual(got, wantSchema) {
		t.Fatalf("upgraded native run schema = %v, want %v", got, wantSchema)
	}
	reports := readNativeRuns(t, s, work)
	if len(reports) != 2 || reports[0].Phase != "health" || reports[0].VerificationState != "unverified" || reports[1].Phase != "start" || reports[1].VerificationState != "verified" {
		t.Fatalf("upgraded reports = %+v", reports)
	}
	err = s.Transact(ctx, func(tx *Transaction) error {
		scope, err := beginWrite(ctx, tx.tx)
		if err != nil {
			return err
		}
		defer func() { _ = scope.close(ctx) }()
		_, err = tx.tx.Exec(`UPDATE workflow_native_runs SET status='invalid' WHERE phase='start'`)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "workflow native run phase and status are not a declared pair") {
		t.Fatalf("invalid status refusal = %v", err)
	}
}
