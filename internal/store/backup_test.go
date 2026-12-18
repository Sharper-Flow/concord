package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sharper-flow/concord/internal/store/internal/sqlitedb"
	"github.com/sharper-flow/concord/internal/version"
)

// useDevelopmentBuild pins the build as an unstamped development build for one
// test, the inverse of useStampedBuild, so the staging migration rule can be
// observed under both build stamps.
func useDevelopmentBuild(t *testing.T) {
	t.Helper()
	previous := version.Value
	version.Value = version.Development
	t.Cleanup(func() { version.Value = previous })
}

func TestBackupUsesOnlineSnapshotAndPM10Manifest(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := openTemp(t)
	defer s.Close()
	destination := filepath.Join(t.TempDir(), "snapshot.db")
	manifest, err := BackupWithOptions(ctx, s, destination, BackupOptions{
		SnapshotID:   "snapshot-test-1",
		GitCommitIDs: map[string]string{"repo": "abc123"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if manifest.SnapshotID != "snapshot-test-1" || manifest.DBChecksum == "" || manifest.EventWatermark < 0 || manifest.BinaryVersion == "" {
		t.Fatalf("manifest missing PM10 fields: %+v", manifest)
	}
	if manifest.GitCommitIDs["repo"] != "abc123" {
		t.Fatalf("manifest git inventory = %+v", manifest.GitCommitIDs)
	}
	verified, err := VerifyBackup(ctx, destination)
	if err != nil {
		t.Fatal(err)
	}
	if verified.DBChecksum != manifest.DBChecksum || verified.EventWatermark != manifest.EventWatermark || verified.SnapshotID != manifest.SnapshotID {
		t.Fatalf("verified manifest = %+v, original = %+v", verified, manifest)
	}
}

func TestInterruptedBackupRemovesPartialSnapshotAndManifest(t *testing.T) {
	t.Parallel()
	s := openTemp(t)
	defer s.Close()
	destination := filepath.Join(t.TempDir(), "interrupted.db")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Backup(ctx, s, destination); err == nil {
		t.Fatal("Backup() with a cancelled context succeeded")
	}
	if _, err := os.Stat(destination); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial snapshot stat error = %v", err)
	}
	if _, err := os.Stat(manifestPath(destination)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial manifest stat error = %v", err)
	}
}

func TestBackupCancellationAfterCopyStepRemovesStaging(t *testing.T) {
	t.Parallel()
	s := openTemp(t)
	defer s.Close()
	ctx := context.Background()
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE backup_source (value BLOB NOT NULL);
		INSERT INTO backup_source VALUES (randomblob(2097152))`); err != nil {
		t.Fatal(err)
	}
	var pageCount int
	if err := s.db.QueryRowContext(ctx, `PRAGMA page_count`).Scan(&pageCount); err != nil {
		t.Fatal(err)
	}
	if pageCount <= int(backupStepPages) {
		t.Fatalf("source has %d pages, want more than one backup step", pageCount)
	}
	var before []byte
	if err := s.db.QueryRowContext(ctx, `SELECT value FROM backup_source`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	destination := filepath.Join(dir, "snapshot.db")
	backupCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	completedSteps := 0
	backupCtx = context.WithValue(backupCtx, backupStartedContextKey{}, func(steps int) {
		if steps > 0 {
			completedSteps = steps
			cancel()
		}
	})
	_, err := Backup(backupCtx, s, destination)
	if !errors.Is(err, context.Canceled) || completedSteps != 1 {
		t.Fatalf("backup error = %v, completed steps = %d; want cancellation after one step", err, completedSteps)
	}
	for _, path := range []string{destination, manifestPath(destination)} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("unexpected published file %s: %v", path, err)
		}
	}
	staging, err := filepath.Glob(filepath.Join(dir, ".concord-backup-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(staging) != 0 {
		t.Errorf("backup staging files remain: %v", staging)
	}
	var after []byte
	if err := s.db.QueryRowContext(ctx, `SELECT value FROM backup_source`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, before) {
		t.Error("backup changed the source row")
	}
}

// TestBackupRefusesClockWhoseManifestTimeCannotRoundTrip proves Backup never
// publishes a manifest its own verification rules reject: a store clock past
// year 9999 renders CreatedAt as a five-digit year that time.Parse with
// time.RFC3339Nano refuses, so Backup must fail typed and leave neither
// snapshot nor manifest behind for a consumer to refuse later.
func TestBackupRefusesClockWhoseManifestTimeCannotRoundTrip(t *testing.T) {
	t.Parallel()
	s := openTemp(t)
	defer s.Close()
	s.Clock = func() time.Time {
		return time.Date(10000, time.January, 1, 0, 0, 0, 0, time.UTC)
	}
	destination := filepath.Join(t.TempDir(), "wrong-clock.db")
	_, err := Backup(context.Background(), s, destination)
	var failure *Failure
	if !errors.As(err, &failure) || failure.Kind != KindInvalidPayload || !strings.Contains(failure.Detail, "creation time") {
		t.Fatalf("Backup() error = %v, want a typed refusal naming the manifest creation time", err)
	}
	if _, statErr := os.Stat(destination); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("refused backup snapshot must be absent: %v", statErr)
	}
	if _, statErr := os.Stat(manifestPath(destination)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("refused backup manifest must be absent: %v", statErr)
	}
}

func TestRestoreBackupUsesCleanOnlineRestoreAndPromotesVerifiedDatabase(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	source := openTemp(t)
	defer source.Close()
	snapshot := filepath.Join(t.TempDir(), "snapshot.db")
	want, err := Backup(ctx, source, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(t.TempDir(), "restored.db")
	report, err := RestoreBackup(ctx, snapshot, destination)
	if err != nil {
		t.Fatal(err)
	}
	if report.SourceSnapshot.SnapshotID != want.SnapshotID || report.SourceSnapshot.SchemaVersion != want.SchemaVersion || report.SourceSnapshot.EventWatermark != want.EventWatermark || report.SourceSnapshot.DBChecksum != want.DBChecksum {
		t.Fatalf("source snapshot inventory = %+v, want %+v", report.SourceSnapshot, want)
	}
	if report.RestoredDatabase.SchemaVersion != CurrentSchemaVersion() || report.RestoredDatabase.EventWatermark != want.EventWatermark {
		t.Fatalf("restored database inventory = %+v, want schema %d watermark %d", report.RestoredDatabase, CurrentSchemaVersion(), want.EventWatermark)
	}
	if restoredChecksum, err := fileSHA256(destination); err != nil || restoredChecksum != report.RestoredDatabase.DBChecksum {
		t.Fatalf("restored checksum = %q err = %v, want the promoted inventory checksum %q", restoredChecksum, err, report.RestoredDatabase.DBChecksum)
	}
	if snapshotChecksum, err := fileSHA256(snapshot); err != nil || snapshotChecksum != want.DBChecksum {
		t.Fatalf("snapshot checksum after restore = %q err = %v, want the verified %q", snapshotChecksum, err, want.DBChecksum)
	}
	if _, err := os.Stat(manifestPath(destination)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("restore destination manifest stat error = %v", err)
	}
	restored, err := Open(ctx, destination)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	integrity, quick, foreign, err := verifySQLiteTriple(ctx, restored.DatabaseForTesting())
	if err != nil {
		t.Fatal(err)
	}
	if integrity != "ok" || quick != "ok" || len(foreign) != 0 {
		t.Fatalf("restored triple = integrity=%q quick=%q foreign=%v", integrity, quick, foreign)
	}
	if matches, err := filepath.Glob(filepath.Join(filepath.Dir(destination), ".concord-restore-*")); err != nil || len(matches) != 0 {
		t.Fatalf("restore staging files = %v (err=%v)", matches, err)
	}
}

func TestRestoreBackupRefusesExistingDestinationUntouched(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	source := openTemp(t)
	defer source.Close()
	snapshot := filepath.Join(t.TempDir(), "snapshot.db")
	if _, err := Backup(ctx, source, snapshot); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(t.TempDir(), "live.db")
	want := []byte("existing live destination")
	if err := os.WriteFile(destination, want, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreBackup(ctx, snapshot, destination); err == nil {
		t.Fatal("RestoreBackup() replaced an existing destination")
	}
	got, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("existing destination = %q, want %q", got, want)
	}
}

func TestInterruptedRestoreRemovesStagingAndLeavesDestinationAbsent(t *testing.T) {
	t.Parallel()
	source := openTemp(t)
	defer source.Close()
	snapshot := filepath.Join(t.TempDir(), "snapshot.db")
	if _, err := Backup(context.Background(), source, snapshot); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	destination := filepath.Join(dir, "restored.db")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx = context.WithValue(ctx, restoreStageReadyContextKey{}, func(string) { cancel() })
	if _, err := RestoreBackup(ctx, snapshot, destination); err == nil {
		t.Fatal("interrupted RestoreBackup() succeeded")
	}
	if _, err := os.Stat(destination); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("interrupted destination stat error = %v", err)
	}
	if matches, err := filepath.Glob(filepath.Join(dir, ".concord-restore-*")); err != nil || len(matches) != 0 {
		t.Fatalf("interrupted restore staging files = %v (err=%v)", matches, err)
	}
}

// TestBackupDeletesForeignKeyCorruptCandidate runs Backup over a live store
// whose only defect is a foreign-key violation. Candidate verification must
// refuse it on foreign_key_check alone, and Backup must delete the failed
// candidate, its sidecars, its manifest and every staging file (PM10
// section 3).
func TestBackupDeletesForeignKeyCorruptCandidate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "live.db")
	s := openTempAtPath(t, path)
	defer s.Close()
	db, err := sql.Open(driverName, SQLiteFileURI(path)+"?_pragma=foreign_keys(0)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA foreign_keys=OFF`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO write_guard(active) VALUES(1); INSERT INTO relations(work_id_from,work_id_to,kind,created_at) VALUES('missing-from','missing-to','blocks','2026-01-01T00:00:00Z'); DELETE FROM write_guard`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	destination := filepath.Join(dir, "snapshot.db")
	_, err = Backup(ctx, s, destination)
	var failure *Failure
	if !errors.As(err, &failure) || failure.Kind != KindInvariantViolation || !strings.Contains(failure.Detail, `integrity_check="ok" quick_check="ok" foreign_key_check=[relations:`) {
		t.Fatalf("Backup() error = %v, want the typed foreign-key-only verification refusal", err)
	}
	for _, candidate := range []string{destination, destination + "-wal", destination + "-shm", manifestPath(destination)} {
		if _, statErr := os.Stat(candidate); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("failed backup left %s: %v", candidate, statErr)
		}
	}
	if matches, globErr := filepath.Glob(filepath.Join(dir, ".concord-backup-*")); globErr != nil || len(matches) != 0 {
		t.Fatalf("failed backup left staging files = %v (err=%v)", matches, globErr)
	}
}

func TestBackupRejectsForeignKeyOnlyCorruption(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := openTemp(t)
	defer s.Close()
	snapshot := filepath.Join(t.TempDir(), "snapshot.db")
	if _, err := Backup(ctx, s, snapshot); err != nil {
		t.Fatal(err)
	}
	corrupt := filepath.Join(t.TempDir(), "corrupt.db")
	data, err := os.ReadFile(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(corrupt, data, 0o600); err != nil {
		t.Fatal(err)
	}
	manifestData, err := os.ReadFile(manifestPath(snapshot))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath(corrupt), manifestData, 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open(driverName, SQLiteFileURI(corrupt)+"?_pragma=foreign_keys(0)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA foreign_keys=OFF`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO write_guard(active) VALUES(1); INSERT INTO relations(work_id_from,work_id_to,kind,created_at) VALUES('missing-from','missing-to','blocks','2026-01-01T00:00:00Z'); DELETE FROM write_guard`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	manifestData, err = os.ReadFile(manifestPath(corrupt))
	if err != nil {
		t.Fatal(err)
	}
	var corruptManifest BackupManifest
	if err := json.Unmarshal(manifestData, &corruptManifest); err != nil {
		t.Fatal(err)
	}
	corruptManifest.DBChecksum, err = fileSHA256(corrupt)
	if err != nil {
		t.Fatal(err)
	}
	manifestData, err = json.Marshal(corruptManifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath(corrupt), manifestData, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyBackup(ctx, corrupt); err == nil {
		t.Fatal("VerifyBackup() accepted a foreign-key-only corrupt snapshot")
	}
	if _, err := RestoreBackup(ctx, corrupt, filepath.Join(t.TempDir(), "restored.db")); err == nil {
		t.Fatal("RestoreBackup() accepted a foreign-key-only corrupt snapshot")
	}
}

// captureEvidenceRows reads one ordered projection fingerprint as opaque row
// strings so a witness can compare a full population byte-for-byte between
// two stores. Row order is fixed by the query's ORDER BY, so equal stores
// produce equal fingerprints.
func captureEvidenceRows(t *testing.T, db *sql.DB, query string) []string {
	t.Helper()
	rows, err := db.Query(query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var captured []string
	for rows.Next() {
		scanned := make([]sql.RawBytes, len(columns))
		values := make([]any, len(columns))
		for i := range scanned {
			values[i] = &scanned[i]
		}
		if err := rows.Scan(values...); err != nil {
			t.Fatal(err)
		}
		row := make([]string, len(columns))
		for i, raw := range scanned {
			row[i] = string(raw)
		}
		captured = append(captured, strings.Join(row, "\x1f"))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return captured
}

// TestBackupRestorePreservesLivingEvidence checks workflow plans and law IDs, the
// knowledge-home binding, evidence bindings, issue identity, and retained reports
// through snapshot and restore.
func TestBackupRestorePreservesLivingEvidence(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const workID = "evidence-living-work"
	const boundWork = "evidence-bound-work"
	s := openTemp(t)
	defer s.Close()

	seedWork(t, s, workID)
	seedWork(t, s, boundWork)
	seedWorkflowLaw(t, s)

	// Initialize the actor and retain the actual type template on the work item.
	owner := WorkflowActor{PrincipalRef: "principal:evidence", ClientRef: "client:evidence", AgentRef: "agent:evidence", SessionRef: "session:evidence", ActorClass: ActorAgent}
	ownerRef, err := WorkflowActorRef(owner)
	if err != nil {
		t.Fatal(err)
	}
	ctx, err = s.EstablishKnowledgeSourceSetProof(ctx, workID)
	if err != nil {
		t.Fatal(err)
	}
	initTx, err := s.DatabaseForTesting().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := initializeWorkflowRawTx(ctx, initTx, WorkflowInitializationRequest{WorkID: workID, Actor: owner, Now: time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)}); err != nil {
		initTx.Rollback()
		t.Fatal(err)
	}
	if err := initTx.Commit(); err != nil {
		t.Fatal(err)
	}
	seedWorkflowPlanFrontier(t, s, workID, WorkflowStepPlanChange, "plan")
	workVersionBeforeApproval := readWorkVersion(t, s, workID)

	// The approved contract retains its law mandate through backup and restore.
	approval := workflowEventWithActor("evidence-contract", WorkflowContractApproved, workID, ownerRef, map[string]any{
		"work_id": workID, "expected_version": workVersionBeforeApproval, "resulting_version": workVersionBeforeApproval + 1, "contract_version": int64(1),
		"legislative_subjects": []string{}, "spec_mandate": []string{"spec:one"}, "law_modifies": []string{},
		"law_boundary_version": 1, "consequence_class": "internal_sqlite",
		"architecture_binding": WorkflowArchitectureBinding{
			HomeDomainID: "root", AffectedDomainIDs: []string{"root"},
			DomainAdditions: []string{},
			DomainModifies:  []string{}, DomainRelationModifies: []WorkflowDomainRelationModification{}, LawAdditions: []WorkflowLawAddition{}, VerificationObligations: []WorkflowVerificationObligation{},
		},
	})
	approval.PayloadVersion = CurrentEventPayloadVersion(WorkflowContractApproved)
	if err := applyWorkflowTestOperation(ctx, s, Operation{Events: []Event{approval}, ExpectedVersions: workVersion(workID, workVersionBeforeApproval)}); err != nil {
		t.Fatalf("law-bearing contract approval refused: %v", err)
	}

	// Recorded Linear issue identity on the same work item.
	if err := s.Transact(ctx, func(tr *Transaction) error {
		_, err := RecordLinearIssueLinkTx(ctx, tr, LinearIssueLink{WorkID: workID, RemoteIssueUUID: "uuid-evidence-1", HumanKey: "CON-9001", URL: "https://linear.app/example/issue/CON-9001"})
		return err
	}); err != nil {
		t.Fatalf("RecordLinearIssueLink error = %v", err)
	}
	execInFold(t, s, `UPDATE linear_issue_links SET version=3 WHERE work_id='`+workID+`'`)

	// The workflow contract uses the committed Domain registry in the
	// already-designated knowledge home.
	seedWorkContextDomainRegistry(t, s)

	// Initialize a second workflow with its own approved contract.
	boundOwner := WorkflowActor{PrincipalRef: "principal:evidence", ClientRef: "client:evidence", AgentRef: "agent:evidence", SessionRef: "session:evidence-bound", ActorClass: ActorAgent}
	boundOwnerRef, err := WorkflowActorRef(boundOwner)
	if err != nil {
		t.Fatal(err)
	}
	ctx, err = s.EstablishKnowledgeSourceSetProof(ctx, boundWork)
	if err != nil {
		t.Fatal(err)
	}
	boundTx, err := s.DatabaseForTesting().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := initializeWorkflowRawTx(ctx, boundTx, WorkflowInitializationRequest{WorkID: boundWork, Actor: boundOwner, Now: time.Date(2026, 10, 12, 1, 0, 0, 0, time.UTC)}); err != nil {
		boundTx.Rollback()
		t.Fatal(err)
	}
	if err := boundTx.Commit(); err != nil {
		t.Fatal(err)
	}
	seedWorkflowPlanFrontier(t, s, boundWork, WorkflowStepPlanFix, "implement")
	boundContractVersion := readWorkVersion(t, s, boundWork)
	boundContract := workflowEventWithActor("evidence-bound-contract", WorkflowContractApproved, boundWork, boundOwnerRef, map[string]any{
		"work_id": boundWork, "expected_version": boundContractVersion, "resulting_version": boundContractVersion + 1, "contract_version": 1, "legislative_subjects": []string{}, "spec_mandate": []string{}, "law_modifies": []string{},
		"law_boundary_version": 1, "consequence_class": "internal_sqlite",
		"architecture_binding": WorkflowArchitectureBinding{
			HomeDomainID: workContextTestRoot, AffectedDomainIDs: []string{workContextTestRoot, workContextTestChild},
			DomainAdditions: []string{},
			DomainModifies:  []string{}, DomainRelationModifies: []WorkflowDomainRelationModification{}, LawAdditions: []WorkflowLawAddition{}, VerificationObligations: []WorkflowVerificationObligation{},
		},
	})
	boundContract.PayloadVersion = CurrentEventPayloadVersion(WorkflowContractApproved)
	if err := applyWorkflowTestOperation(ctx, s, Operation{Events: []Event{boundContract}, ExpectedVersions: map[SubjectRef]int64{VersionRef(SubjectWorkItem, boundWork): boundContractVersion}}); err != nil {
		t.Fatalf("bound-evidence contract refused: %v", err)
	}
	seedWorkflowAuthority(t, s, "evidence-backup-producer", boundWork, "principal:backup-producer", "request:backup-producer", []string{"artifact:backup-proof"})
	if err := runVerdictActionAs(t, s, boundWork, "bind_evidence", mustJSONValue(map[string]any{
		"evidence_kind": "artifact", "immutable_subject_ref": "artifact:backup-proof", "producer_id": "principal:backup-producer", "producer_run_ref": "evidence-backup-producer", "producer_watermark": "request:backup-producer",
	}), 0, boundOwner); err != nil {
		t.Fatalf("bind evidence: %v", err)
	}

	// Fingerprint every living-evidence population on the source store.
	fingerprints := []struct {
		name  string
		query string
	}{
		{"effect_receipts", `SELECT effect_seq,event_id,kind,subject_type,subject_id,actor,payload_version,payload_digest,delivery_assertion,relation_seq FROM effect_receipts ORDER BY effect_seq`},
		{"workflow_evidence_bindings", `SELECT work_id,binding_seq,binding_id,actor,payload FROM workflow_evidence_bindings ORDER BY work_id,binding_seq`},
		{"workflow_instances", `SELECT work_id,workflow_type,step_plan,prelude_state,instance_state,completed_at,completion_payload,completion_occurred_at FROM workflow_instances ORDER BY work_id`},
		{"workflow_contracts", `SELECT work_id,contract_version,spec_mandate,law_boundary_version FROM workflow_contracts ORDER BY work_id,contract_version`},
		{"linear_issue_links", `SELECT work_id,remote_issue_uuid,human_key,url,created_at,updated_at,version FROM linear_issue_links ORDER BY work_id`},
		{"knowledge_homes", `SELECT product_id,project_id,locator_id FROM product_knowledge_homes ORDER BY product_id`},
	}
	want := map[string][]string{}
	for i := range fingerprints {
		want[fingerprints[i].name] = captureEvidenceRows(t, s.DatabaseForTesting(), fingerprints[i].query)
	}
	if len(want["effect_receipts"]) < 12 {
		t.Fatalf("receipt population = %d, want the seeded living-evidence identities", len(want["effect_receipts"]))
	}
	// The committed Domain registry lives in the Product's designated Git
	// home (law-folder-authority.md, Committed reads), so the store carries
	// the home binding the registry reads resolve through, not registry rows.
	if len(want["knowledge_homes"]) != 1 {
		t.Fatalf("knowledge home population = %d, want the one Product knowledge-home binding", len(want["knowledge_homes"]))
	}
	if !strings.Contains(strings.Join(want["workflow_evidence_bindings"], "\x1e"), "artifact:backup-proof") {
		t.Fatalf("evidence binding fingerprint lost the artifact")
	}
	if len(want["workflow_instances"]) != 2 || len(want["workflow_contracts"]) != 2 {
		t.Fatalf("workflow population = %d instances, %d contracts, want the two evidence instances with their contracts", len(want["workflow_instances"]), len(want["workflow_contracts"]))
	}
	for _, fixture := range []struct {
		workID   string
		planType WorkflowStepPlanType
		frontier string
	}{{workID, WorkflowStepPlanChange, "plan"}, {boundWork, WorkflowStepPlanFix, "implement"}} {
		plan, err := readWorkflowPlanTx(ctx, s.db, fixture.workID)
		if err != nil || plan == nil || plan.Type != fixture.planType {
			t.Fatalf("%s plan=%+v err=%v, want type %s", fixture.workID, plan, err, fixture.planType)
		}
		frontier := WorkflowStepPlanFrontier(*plan)
		if len(frontier) != 1 || frontier[0].ID != fixture.frontier {
			t.Fatalf("%s frontier=%v, want %s", fixture.workID, frontier, fixture.frontier)
		}
	}
	var mandate string
	if err := s.DatabaseForTesting().QueryRow(`SELECT spec_mandate FROM workflow_contracts WHERE work_id=? AND contract_version=1`, workID).Scan(&mandate); err != nil || mandate != `["spec:one"]` {
		t.Fatalf("law mandate = %q, err=%v, want spec:one", mandate, err)
	}
	if len(want["linear_issue_links"]) != 1 || !strings.HasPrefix(want["linear_issue_links"][0], workID+"\x1fuuid-evidence-1\x1fCON-9001\x1fhttps://linear.app/example/issue/CON-9001\x1f") {
		t.Fatalf("linear identities = %v, want the recorded CON-9001 identity", want["linear_issue_links"])
	}
	if !strings.HasSuffix(want["linear_issue_links"][0], "\x1f3") {
		t.Fatalf("linear identity version = %v, want 3", want["linear_issue_links"])
	}
	compareFingerprints := func(stage string, db *sql.DB) {
		t.Helper()
		for _, fp := range fingerprints {
			got := captureEvidenceRows(t, db, fp.query)
			if strings.Join(got, "\x1e") != strings.Join(want[fp.name], "\x1e") {
				t.Fatalf("%s: %s fingerprint =\n%s\nwant\n%s", stage, fp.name, strings.Join(got, "\n"), strings.Join(want[fp.name], "\n"))
			}
		}
	}

	// Backup with a verified manifest, restore into an independent store.
	var watermark int64
	if err := s.DatabaseForTesting().QueryRow(`SELECT last FROM store_sequences WHERE name='effect'`).Scan(&watermark); err != nil || watermark <= 0 {
		t.Fatalf("effect watermark = %d err = %v, want a positive sequence", watermark, err)
	}
	snapshot := filepath.Join(t.TempDir(), "evidence-snapshot.db")
	manifest, err := BackupWithOptions(ctx, s, snapshot, BackupOptions{SnapshotID: "snapshot-evidence-1", GitCommitIDs: map[string]string{"repo": "abc123"}})
	if err != nil {
		t.Fatal(err)
	}
	verified, err := VerifyBackup(ctx, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if verified.DBChecksum != manifest.DBChecksum || verified.EventWatermark != manifest.EventWatermark || verified.SnapshotID != manifest.SnapshotID {
		t.Fatalf("verified manifest = %+v, original = %+v", verified, manifest)
	}
	restoredPath := filepath.Join(t.TempDir(), "evidence-restored.db")
	if _, err := RestoreBackup(ctx, snapshot, restoredPath); err != nil {
		t.Fatal(err)
	}
	restored, err := Open(ctx, restoredPath)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()

	// The restored store carries every population with full identity.
	compareFingerprints("restored", restored.DatabaseForTesting())

	var boundLifecycle string
	if err := restored.DatabaseForTesting().QueryRow(`SELECT lifecycle FROM work_items WHERE id=?`, boundWork).Scan(&boundLifecycle); err != nil {
		t.Fatal(err)
	}
	if boundLifecycle != "in_progress" {
		t.Fatalf("bound-evidence work lifecycle=%s, want in_progress", boundLifecycle)
	}
}

// TestBackupRestoreDoesNotInterpretHistoryPayloads checks that recovery retains
// the digest of a historical payload without interpreting it or changing
// materialized Product rows.
func TestBackupRestoreDoesNotInterpretHistoryPayloads(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	// The payload is not a valid mutation. Only its digest is retained.
	invalid := Event{EventID: "gate-invalid", Kind: "product.created", SubjectType: SubjectProduct, SubjectID: "gate-product", Actor: "tester", OccurredAt: time.Unix(2, 0).UTC(), PayloadVersion: 1, Payload: mustJSONValue(map[string]any{"id": "gate-product", "display_name": "whatever", "bogus_field": true})}
	s := openTemp(t)
	defer s.Close()
	valid := []Event{productCreatedEvent("gate-product", "gate-product-created"), locatorProjectEvent("gate-project"), locatorMembershipEvent("gate-product", "gate-project")}
	if err := ApplyOperation(ctx, s, Operation{Events: valid}); err != nil {
		t.Fatal(err)
	}
	wantDigest, err := effectPayloadDigest(invalid.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO write_guard(active) VALUES(1); INSERT INTO effect_receipts(event_id,effect_seq,kind,subject_type,subject_id,actor,payload_version,payload_digest) VALUES(?,4,?,?,?,?,?,?); UPDATE store_sequences SET last=4 WHERE name='effect'; DELETE FROM write_guard`, invalid.EventID, invalid.Kind, invalid.SubjectType, invalid.SubjectID, invalid.Actor, invalid.PayloadVersion, wantDigest); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	destination := filepath.Join(dir, "snapshot.db")
	if _, err := Backup(ctx, s, destination); err != nil {
		t.Fatalf("backup interpreted history: %v", err)
	}
	restoredPath := filepath.Join(t.TempDir(), "restored.db")
	if _, err := RestoreBackup(ctx, destination, restoredPath); err != nil {
		t.Fatalf("restore interpreted history: %v", err)
	}
	restored, err := sql.Open(driverName, readOnlyDataSource(restoredPath))
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	query := `SELECT id,display_name,version FROM products ORDER BY id`
	if got, want := captureEvidenceRows(t, restored, query), captureEvidenceRows(t, s.db, query); !reflect.DeepEqual(got, want) {
		t.Fatalf("restored Products = %v, want materialized %v", got, want)
	}
	if matches, err := filepath.Glob(filepath.Join(dir, ".concord-backup-verify-*")); err != nil || len(matches) != 0 {
		t.Fatalf("backup left verification staging files = %v (err=%v)", matches, err)
	}
	for _, db := range []*sql.DB{s.db, restored} {
		var stored string
		var storedVersion int
		if err := db.QueryRow(`SELECT payload_digest,payload_version FROM effect_receipts WHERE event_id=?`, invalid.EventID).Scan(&stored, &storedVersion); err != nil {
			t.Fatal(err)
		}
		if stored != wantDigest || storedVersion != invalid.PayloadVersion {
			t.Fatalf("recorded receipt changed: %q v%d, want %q v%d", stored, storedVersion, wantDigest, invalid.PayloadVersion)
		}
	}
}

// TestRestoreReportSeparatesSourceSnapshotFromRestoredDatabase pins the
// restore report contract: the source snapshot inventory equals the verified
// manifest, the restored database inventory describes the promoted bytes, and
// no destination manifest exists.
func TestRestoreReportSeparatesSourceSnapshotFromRestoredDatabase(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := openTemp(t)
	defer s.Close()
	if err := ApplyOperation(ctx, s, Operation{Events: []Event{productCreatedEvent("report-product", "report-product-created"), locatorProjectEvent("report-project"), locatorMembershipEvent("report-product", "report-project")}}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	snapshot := filepath.Join(dir, "snapshot.db")
	manifest, err := BackupWithOptions(ctx, s, snapshot, BackupOptions{SnapshotID: "snapshot-report-1"})
	if err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(dir, "restored.db")
	report, err := RestoreBackup(ctx, snapshot, destination)
	if err != nil {
		t.Fatal(err)
	}
	if report.SourceSnapshot.SnapshotID != "snapshot-report-1" || report.SourceSnapshot.SchemaVersion != manifest.SchemaVersion || report.SourceSnapshot.EventWatermark != manifest.EventWatermark || report.SourceSnapshot.DBChecksum != manifest.DBChecksum {
		t.Fatalf("source snapshot inventory = %+v, want the verified manifest %+v", report.SourceSnapshot, manifest)
	}
	if report.RestoredDatabase.SchemaVersion != CurrentSchemaVersion() || report.RestoredDatabase.SchemaVersion != manifest.SchemaVersion {
		t.Fatalf("restored schema = %d, want the current %d from source %d", report.RestoredDatabase.SchemaVersion, CurrentSchemaVersion(), manifest.SchemaVersion)
	}
	if report.RestoredDatabase.EventWatermark != manifest.EventWatermark {
		t.Fatalf("restored watermark = %d, want %d", report.RestoredDatabase.EventWatermark, manifest.EventWatermark)
	}
	restoredChecksum, err := fileSHA256(destination)
	if err != nil {
		t.Fatal(err)
	}
	if report.RestoredDatabase.DBChecksum != restoredChecksum {
		t.Fatalf("restored inventory checksum = %q, want the promoted file %q", report.RestoredDatabase.DBChecksum, restoredChecksum)
	}
	snapshotChecksum, err := fileSHA256(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if snapshotChecksum != manifest.DBChecksum {
		t.Fatalf("snapshot checksum after restore = %q, want the verified %q", snapshotChecksum, manifest.DBChecksum)
	}
	if _, err := os.Stat(manifestPath(destination)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("restore destination manifest stat error = %v", err)
	}
}

// TestBackupVerifiesAnOlderSchemaOnlyUnderAStampedBuild runs without
// t.Parallel so the build stamp cannot flip underneath it. A development build
// owns no migration for an existing store, so promotion refuses instead of
// bypassing that rule; a stamped release migrates the staging copy forward, so
// the same snapshot promotes, restores at the current schema, and opens
// without another upgrade while its source keeps the old schema.
func TestBackupVerifiesAnOlderSchemaOnlyUnderAStampedBuild(t *testing.T) {
	ctx := context.Background()
	_, applied := pendingWindow(t)
	root := t.TempDir()
	sourcePath := filepath.Join(root, "older.db")
	if err := openMigratedTo(t, sourcePath, applied).Close(); err != nil {
		t.Fatal(err)
	}
	wantSourceSchema := manifestMax(t, sourcePath)
	if wantSourceSchema >= CurrentSchemaVersion() {
		t.Fatalf("older-schema fixture holds schema %d, want below %d", wantSourceSchema, CurrentSchemaVersion())
	}

	useDevelopmentBuild(t)
	devSnapshot := filepath.Join(root, "dev-snapshot.db")
	_, err := BackupDatabase(ctx, sourcePath, devSnapshot)
	if err == nil {
		t.Fatal("a development build migrated an older-schema snapshot to promote it")
	}
	assertFailureKind(t, err, KindInvalidOperation)
	if !strings.Contains(err.Error(), "unstamped development build refuses schema migration") {
		t.Fatalf("development refusal = %v, want the unstamped migration rule", err)
	}
	// The staging copy refuses inside its migration transaction; the carrier
	// is read from that transaction's manifest.
	assertUnstampedFacts(t, err, "unstamped development build refuses schema migration for an existing store", applied)
	for _, candidate := range []string{devSnapshot, manifestPath(devSnapshot)} {
		if _, err := os.Stat(candidate); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("refused development backup left %s: %v", candidate, err)
		}
	}
	if got := manifestMax(t, sourcePath); got != wantSourceSchema {
		t.Fatalf("source schema = %d after refusal, want %d", got, wantSourceSchema)
	}

	useStampedBuild(t)
	snapshot := filepath.Join(root, "stamped-snapshot.db")
	manifest, err := BackupDatabase(ctx, sourcePath, snapshot)
	if err != nil {
		t.Fatalf("stamped backup of an older-schema store: %v", err)
	}
	if manifest.SchemaVersion != wantSourceSchema {
		t.Fatalf("snapshot manifest schema = %d, want the unmigrated %d", manifest.SchemaVersion, wantSourceSchema)
	}
	destination := filepath.Join(root, "restored.db")
	report, err := RestoreBackup(ctx, snapshot, destination)
	if err != nil {
		t.Fatalf("restore of an older-schema snapshot: %v", err)
	}
	if report.SourceSnapshot.SchemaVersion != wantSourceSchema {
		t.Fatalf("source snapshot schema = %d, want %d", report.SourceSnapshot.SchemaVersion, wantSourceSchema)
	}
	if report.RestoredDatabase.SchemaVersion != CurrentSchemaVersion() {
		t.Fatalf("restored schema = %d, want the migrated %d", report.RestoredDatabase.SchemaVersion, CurrentSchemaVersion())
	}
	restoredChecksum, err := fileSHA256(destination)
	if err != nil {
		t.Fatal(err)
	}
	if report.RestoredDatabase.DBChecksum != restoredChecksum {
		t.Fatalf("restored inventory checksum = %q, want the promoted file %q", report.RestoredDatabase.DBChecksum, restoredChecksum)
	}
	restored, err := Open(ctx, destination)
	if err != nil {
		t.Fatalf("promoted older-schema restore does not open: %v", err)
	}
	if err := restored.Close(); err != nil {
		t.Fatal(err)
	}
	snapshotChecksum, err := fileSHA256(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if snapshotChecksum != manifest.DBChecksum {
		t.Fatalf("snapshot checksum after verification = %q, want the verified %q", snapshotChecksum, manifest.DBChecksum)
	}
	if got := manifestMax(t, sourcePath); got != wantSourceSchema {
		t.Fatalf("source schema = %d after backup verification, want %d", got, wantSourceSchema)
	}
}

// TestInterruptedBackupVerificationDiscardsSnapshotAndStaging cancels the
// backup once its verification staging clone holds the snapshot bytes, so the
// interrupted phase is current-state verification. The refusal leaves no
// partial snapshot, no manifest, and no staging residue.
func TestInterruptedBackupVerificationDiscardsSnapshotAndStaging(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := openTemp(t)
	defer s.Close()
	if err := ApplyOperation(ctx, s, Operation{Events: []Event{productCreatedEvent("interrupt-product", "interrupt-product-created"), locatorProjectEvent("interrupt-project"), locatorMembershipEvent("interrupt-product", "interrupt-project")}}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	destination := filepath.Join(dir, "snapshot.db")
	backupCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	backupCtx = context.WithValue(backupCtx, restoreStageReadyContextKey{}, func(string) { cancel() })
	_, err := Backup(backupCtx, s, destination)
	if err == nil {
		t.Fatal("interrupted backup verification succeeded")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("interrupted verification error = %v, want the cancelled context", err)
	}
	for _, candidate := range []string{destination, manifestPath(destination)} {
		if _, err := os.Stat(candidate); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("interrupted backup left %s: %v", candidate, err)
		}
	}
	if matches, err := filepath.Glob(filepath.Join(dir, ".concord-backup-*")); err != nil || len(matches) != 0 {
		t.Fatalf("interrupted backup left staging files = %v (err=%v)", matches, err)
	}
	assertTableCount(t, s, "effect_receipts", 3)
}

// A malformed manifest has unknown provenance and cannot be backed up.
func TestBackupRejectsSnapshotWithoutSchemaHistory(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "pre-schema.db")
	db, err := sql.Open(driverName, sqlitedb.FileURI(path))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE schema_migrations (version INTEGER NOT NULL PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	_, err = verifyBackupFile(ctx, path, CurrentSchemaVersion(), nil)
	var failure *Failure
	if !errors.As(err, &failure) || failure.Kind != KindReadinessUnknown {
		t.Fatalf("verifyBackupFile() error = %v, want the typed provenance refusal", err)
	}

	destination := filepath.Join(t.TempDir(), "snapshot.db")
	_, err = BackupDatabase(ctx, path, destination)
	if !errors.As(err, &failure) || failure.Kind != KindReadinessUnknown {
		t.Fatalf("BackupDatabase() error = %v, want the typed provenance refusal", err)
	}
	for _, candidate := range []string{destination, manifestPath(destination)} {
		if _, statErr := os.Stat(candidate); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("refused backup left %s: %v", candidate, statErr)
		}
	}
}
