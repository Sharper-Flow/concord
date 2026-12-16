package store

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"testing"
	"time"
)

func TestVerificationStateChecksMatchTypedVocabulary(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, err := Open(ctx, t.TempDir()+"/concord.db")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	want := []string{
		string(VerificationUnverified),
		string(VerificationVerified),
		string(VerificationDivergedExpected),
		string(VerificationDivergedUnexpected),
		string(VerificationUnverifiable),
	}
	sort.Strings(want)
	for _, table := range []string{"external_observations", "workflow_native_runs"} {
		var ddl string
		if err := s.DatabaseForTesting().QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&ddl); err != nil {
			t.Fatalf("read %s DDL: %v", table, err)
		}
		got := verificationStateCheckValues(t, ddl)
		sort.Strings(got)
		if gotString, wantString := joinStrings(got), joinStrings(want); gotString != wantString {
			t.Errorf("%s verification_state CHECK values = %q, want %q", table, gotString, wantString)
		}
	}
}

func verificationStateCheckValues(t *testing.T, ddl string) []string {
	t.Helper()
	check := regexp.MustCompile(`(?s)verification_state\s+TEXT.*?CHECK\s*\(\s*verification_state\s+IN\s*\(([^)]*)\)\)`)
	match := check.FindStringSubmatch(ddl)
	if len(match) != 2 {
		t.Fatalf("verification_state CHECK not found in DDL: %s", ddl)
	}
	values := regexp.MustCompile(`'([^']*)'`).FindAllStringSubmatch(match[1], -1)
	got := make([]string, 0, len(values))
	for _, value := range values {
		got = append(got, value[1])
	}
	return got
}

func joinStrings(values []string) string {
	result := ""
	for i, value := range values {
		if i > 0 {
			result += ","
		}
		result += value
	}
	return result
}

// CD-0040 D11 verification participation, end to end: a native-run record
// embeds the shared component, a verification event answers its observation
// in native-run reports, and the D9 consumption gate refuses
// workflow.evidence_bound(native_run) until — and only until — the record is
// verified.
func TestNativeRunVerificationParticipationAndEvidenceGate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, err := Open(ctx, t.TempDir()+"/concord.db")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	workID := seedNativeRunFixture(t, s)

	actor := WorkflowActor{PrincipalRef: "principal-1", ClientRef: "client-1", AgentRef: "agent-1", SessionRef: "session-1", ActorClass: ActorAgent}
	report := func(phase, status string, version int64) Event {
		event, buildErr := buildNativeRunEvent("op:"+phase, workID, actor, time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC), version, phase, "run-gate-1", "routing://prod", status, "https://evidence.invalid/runs/run-gate-1/"+phase, "sha256:"+repeatHex("a"), "2026-08-20T12:00:00Z")
		if buildErr != nil {
			t.Fatalf("build %s report: %v", phase, buildErr)
		}
		return event
	}

	if err := s.Transact(ctx, func(tx *Transaction) error {
		_, applyErr := applyWorkflowOperationTx(ctx, tx.tx, Operation{Events: []Event{report("start", "started", 2)}}, newWriteScope(tx.tx))
		return applyErr
	}); err != nil {
		t.Fatal(err)
	}

	// The report reads unverified with its observation identity attached.
	reports := readNativeRuns(t, s, workID)
	if len(reports) != 1 {
		t.Fatalf("native reports=%d, want 1", len(reports))
	}
	if reports[0].VerificationState != string(VerificationUnverified) || !reports[0].Unverified {
		t.Fatalf("fresh native report read as %s", reports[0].VerificationState)
	}
	observationID := reports[0].ObservationID
	if observationID == "" {
		t.Fatal("native report carries no observation identity")
	}

	// The producer operation exists from the start, so the only variable in
	// both binds below is the verification state of the attributed record.
	if err := s.Transact(ctx, func(tx *Transaction) error {
		_, execErr := tx.tx.ExecContext(ctx, `INSERT INTO durable_operations(op_id,attempt_epoch,work_id,workflow_type_ref,workflow_type_digest,step_id,step_kind,accepted_inputs_digest,accepted_scope_snapshot,principal_ref,request_id,observed_at,contract_digest,result_kind,evidence_refs) VALUES('op:start',1,?,'workflow.ops_runbook',?,'execute','internal_sqlite','sha256:'+?,'{}','principal-1','req-1','2026-08-20T12:00:00Z','sha256:'+?,'completed',?)`, workID, testManifestDigest, repeatHex("b"), repeatHex("c"), workflowJSON([]string{observationID}))
		return execErr
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.Transact(ctx, func(tx *Transaction) error {
		_, applyErr := applyWorkflowOperationTx(ctx, tx.tx, Operation{Events: []Event{report("health", "healthy", 3)}}, newWriteScope(tx.tx))
		return applyErr
	}); err != nil {
		t.Fatal(err)
	}

	// D9 gate: binding the unverified record as completion evidence fails
	// closed, naming exactly why.
	if err := s.Transact(ctx, func(tx *Transaction) error {
		_, bindErr := applyWorkflowOperationTx(ctx, tx.tx, Operation{Events: []Event{workflowTypedEvent("op:bind-unverified", WorkflowEvidenceBound, workID, "actor:1", time.Date(2026, 8, 20, 12, 1, 0, 0, time.UTC), 4, map[string]any{
			"evidence_kind": "native_run", "immutable_subject_ref": observationID,
			"producer_id": "principal-1", "producer_run_ref": "op:start", "producer_watermark": "req-1",
			"observed_at": "2026-08-20T12:00:30Z",
		})}}, newWriteScope(tx.tx))
		return bindErr
	}); err == nil {
		t.Fatal("unverified native_run evidence satisfied a completion gate")
	} else {
		var failure *Failure
		if !errors.As(err, &failure) || failure.Kind != KindStaleRequiresReview {
			t.Fatalf("unverified native_run evidence refused for the wrong reason: %v", err)
		}
	}

	// The verification event names the shared observation.
	if err := s.Transact(ctx, func(tx *Transaction) error {
		return appendExternalObservationVerificationTx(ctx, tx, workID, "principal-1", time.Date(2026, 8, 20, 12, 2, 0, 0, time.UTC), ExternalObservationVerification{
			ObservationID: observationID, VerificationMethod: VerifyTrustedClientReport,
			VerifiedAt: "2026-08-20T12:02:00Z", VerifyingAuthorityRef: "client:verifier-1", Result: VerificationMatched,
		})
	}); err != nil {
		t.Fatal(err)
	}

	reports = readNativeRuns(t, s, workID)
	if len(reports) != 2 || reports[0].VerificationState != string(VerificationVerified) || reports[0].Unverified || reports[1].VerificationState != string(VerificationVerified) || reports[1].Unverified {
		t.Fatalf("verified observation did not reach the native report: %+v", reports)
	}

	if err := s.Transact(ctx, func(tx *Transaction) error {
		_, applyErr := applyWorkflowOperationTx(ctx, tx.tx, Operation{Events: []Event{report("cleanup", "cleaned", 4)}}, newWriteScope(tx.tx))
		return applyErr
	}); err != nil {
		t.Fatal(err)
	}
	reports = readNativeRuns(t, s, workID)
	var copiedState string
	if err := s.DatabaseForTesting().QueryRowContext(ctx, `SELECT verification_state FROM workflow_native_runs WHERE work_id=? AND phase='cleanup'`, workID).Scan(&copiedState); err != nil {
		t.Fatal(err)
	}
	if copiedState != string(VerificationUnverified) {
		t.Fatalf("late cleanup copied state = %q, want unverified", copiedState)
	}
	if len(reports) != 3 || reports[0].Phase != "cleanup" || reports[0].ObservationID != observationID {
		t.Fatalf("later phase did not share the observation: %+v", reports)
	}
	for _, report := range reports {
		if report.VerificationState != string(VerificationVerified) || report.Unverified {
			t.Fatalf("phase %s did not read verified: %+v", report.Phase, report)
		}
	}
	// The shared verified observation admits a phase reported after verification.
	if err := s.Transact(ctx, func(tx *Transaction) error {
		_, bindErr := applyWorkflowOperationTx(ctx, tx.tx, Operation{Events: []Event{workflowTypedEvent("op:bind-verified", WorkflowEvidenceBound, workID, "actor:1", time.Date(2026, 8, 20, 12, 3, 0, 0, time.UTC), 5, map[string]any{
			"evidence_kind": "native_run", "immutable_subject_ref": observationID,
			"producer_id": "principal-1", "producer_run_ref": "op:start", "producer_watermark": "req-1",
			"observed_at": "2026-08-20T12:00:30Z",
		})}}, newWriteScope(tx.tx))
		return bindErr
	}); err != nil {
		t.Fatalf("verified native_run evidence was still refused: %v", err)
	}
}

func TestNativeRunEvidenceRejectsVerifiedOtherObservation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, err := Open(ctx, t.TempDir()+"/concord.db")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	workID := seedNativeRunFixture(t, s)
	now := time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC)
	const observationID = "xobs:fedcba9876543210"
	policy := PolicyRef(mustPolicy(t, "environment"))
	capture := ExternalObservationCapture{
		ObservationID: observationID, SubjectKind: "environment", SubjectRef: "environment://example",
		CaptureMethod: CaptureTrustedClientReport, CapturedAt: "2026-08-20T12:00:00Z",
		ReportingAuthorityRef: "client:reporter-1",
		ObservedUniverse:      ObservedUniverse{Shape: UniverseItem, AppliedScope: "environment", Coverage: CoverageUnknown, TotalKind: TotalUnknown, CanonicalIdentityKey: "name"},
		FreshnessPolicyRef:    policy, DivergencePolicyRef: policy,
	}
	if err := s.Transact(ctx, func(tx *Transaction) error {
		return appendExternalObservationCaptureTx(ctx, tx, workID, "principal-1", now, capture)
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.Transact(ctx, func(tx *Transaction) error {
		return appendExternalObservationVerificationTx(ctx, tx, workID, "principal-1", now.Add(time.Minute), ExternalObservationVerification{
			ObservationID: observationID, VerificationMethod: VerifyTrustedClientReport,
			VerifiedAt: "2026-08-20T12:01:00Z", VerifyingAuthorityRef: "client:verifier-1", Result: VerificationMatched,
		})
	}); err != nil {
		t.Fatal(err)
	}
	if row := readExternalObservationProjection(t, s, workID, observationID); row.state != string(VerificationVerified) {
		t.Fatalf("observation state = %s, want verified", row.state)
	}
	if err := s.Transact(ctx, func(tx *Transaction) error {
		_, execErr := tx.tx.ExecContext(ctx, `INSERT INTO durable_operations(op_id,attempt_epoch,work_id,workflow_type_ref,workflow_type_digest,step_id,step_kind,accepted_inputs_digest,accepted_scope_snapshot,principal_ref,request_id,observed_at,contract_digest,result_kind,evidence_refs) VALUES('op:producer',1,?,'workflow.ops_runbook',?,'execute','internal_sqlite','sha256:'+?,'{}','principal-1','req-1','2026-08-20T12:00:00Z','sha256:'+?,'completed',?)`, workID, testManifestDigest, repeatHex("b"), repeatHex("c"), workflowJSON([]string{observationID}))
		return execErr
	}); err != nil {
		t.Fatal(err)
	}
	err = s.Transact(ctx, func(tx *Transaction) error {
		_, bindErr := applyWorkflowOperationTx(ctx, tx.tx, Operation{Events: []Event{workflowTypedEvent("op:bind-other", WorkflowEvidenceBound, workID, "actor:1", now.Add(2*time.Minute), 2, map[string]any{
			"evidence_kind": "native_run", "immutable_subject_ref": observationID,
			"producer_id": "principal-1", "producer_run_ref": "op:producer", "producer_watermark": "req-1",
			"observed_at": "2026-08-20T12:00:30Z",
		})}}, newWriteScope(tx.tx))
		return bindErr
	})
	var failure *Failure
	if !errors.As(err, &failure) || failure.Kind != KindMissingEvidence {
		t.Fatalf("binding verified environment observation as native_run: got %v, want KindMissingEvidence", err)
	}
}

func TestNativeRunVerificationRequiresMatchingObservation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, err := Open(ctx, t.TempDir()+"/concord.db")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	workID := seedNativeRunFixture(t, s)
	actor := WorkflowActor{PrincipalRef: "principal-1", ClientRef: "client-1", AgentRef: "agent-1", SessionRef: "session-1", ActorClass: ActorAgent}
	event, err := buildNativeRunEvent("op:start", workID, actor, time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC), 2, "start", "run-gate-1", "routing://prod", "started", "https://evidence.invalid/run", "sha256:"+repeatHex("a"), "2026-08-20T12:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Transact(ctx, func(tx *Transaction) error {
		_, err := applyWorkflowOperationTx(ctx, tx.tx, Operation{Events: []Event{event}}, newWriteScope(tx.tx))
		if err != nil {
			return err
		}
		_, err = ApplyOperationTx(ctx, tx, Operation{Events: storeFixtureEvents("other", "work-other", "Other")[3:]})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	reports := readNativeRuns(t, s, workID)
	if len(reports) != 1 || reports[0].ObservationID == "" {
		t.Fatalf("initial report and observation identity: %+v", reports)
	}
	observationID := reports[0].ObservationID
	assertState := func(name, want string) {
		t.Helper()
		reports := readNativeRuns(t, s, workID)
		if len(reports) != 1 || reports[0].VerificationState != want || reports[0].Unverified != (want != string(VerificationVerified)) {
			t.Fatalf("%s: reports = %+v, want state %s", name, reports, want)
		}
	}
	execInFold(t, s, `UPDATE workflow_native_runs SET verification_state='verified' WHERE work_id='work-gate'`)
	assertState("stale phase state", string(VerificationUnverified))
	execInFold(t, s, `UPDATE external_observations SET verification_state='verified' WHERE observation_id='`+observationID+`'`)
	assertState("matching observation", string(VerificationVerified))
	execInFold(t, s, `UPDATE workflow_native_runs SET observation_id=NULL WHERE work_id='work-gate'`)
	assertState("legacy null observation", string(VerificationUnverified))
	execInFold(t, s,
		`UPDATE workflow_native_runs SET observation_id='`+observationID+`' WHERE work_id='work-gate'`,
		`UPDATE external_observations SET work_id='work-other' WHERE observation_id='`+observationID+`'`)
	assertState("wrong work", string(VerificationUnverified))
	execInFold(t, s, `UPDATE external_observations SET work_id='work-gate', subject_kind='environment' WHERE observation_id='`+observationID+`'`)
	assertState("wrong subject kind", string(VerificationUnverified))
	execInFold(t, s, `UPDATE external_observations SET subject_kind='native_run', verification_state='diverged_unexpected' WHERE observation_id='`+observationID+`'`)
	assertState("diverged observation", string(VerificationDivergedUnexpected))
}

func readNativeRuns(t *testing.T, s *Store, workID string) []NativeRunReport {
	t.Helper()
	ctx := context.Background()
	var out []NativeRunReport
	if err := s.Transact(ctx, func(tx *Transaction) error {
		reports, readErr := readWorkflowNativeRunsTx(ctx, tx.tx, workID)
		out = reports
		return readErr
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

func repeatHex(char string) string {
	out := ""
	for i := 0; i < 64; i++ {
		out += char
	}
	return out
}

func seedNativeRunFixture(t *testing.T, s *Store) string {
	t.Helper()
	ctx := context.Background()
	if err := s.Transact(ctx, func(tx *Transaction) error {
		events := storeFixtureEvents("gate", "work-gate", "Gate")
		_, applyErr := ApplyOperationTx(ctx, tx, Operation{Events: events})
		return applyErr
	}); err != nil {
		t.Fatal(err)
	}
	return "work-gate"
}
