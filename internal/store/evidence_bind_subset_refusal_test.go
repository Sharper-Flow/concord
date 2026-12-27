package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// runEvidenceAction submits one workflow action with an explicit top-level
// evidence-ref list and its parallel per-entry evidence kinds, mirroring the
// agent layer's evidenceLocators and evidenceKinds threading.
func runEvidenceAction(t *testing.T, s *Store, workID, action string, payload json.RawMessage, evidenceRefs []string, evidenceKinds ...string) error {
	t.Helper()
	// The owning action's boundary reads the committed law inside its
	// transaction; the source-set proof is established before it opens.
	ctx, err := prepareTerminalTestContext(context.Background(), s, workID, action)
	if err != nil {
		return err
	}
	version := readWorkVersion(t, s, workID)
	tx, err := s.DatabaseForTesting().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	owner := WorkflowActor{PrincipalRef: "principal/operator", ClientRef: "client/concord-1", AgentRef: "agent/owner", SessionRef: "session/" + workID, ActorClass: ActorAgent}
	requestID := "request:" + action + "-" + workID + "-" + fmt.Sprint(version)
	var fields map[string]any
	if err := json.Unmarshal(payload, &fields); err != nil {
		return err
	}
	if _, ok := fields["producer_watermark"]; !ok {
		fields["producer_watermark"] = requestID
	}
	payload = mustJSONValue(fields)
	if _, err := applyWorkflowActionRawTx(ctx, tx, newWriteScope(tx), WorkflowActionExecutionRequest{
		EvidenceRefs: evidenceRefs, EvidenceKinds: evidenceKinds, WorkID: workID, ExpectedVersion: version, ActionID: action, Payload: payload, Actor: owner,
		AcceptedInputsDigest: "sha256:" + strings.Repeat("b", 64) + fmt.Sprint(version), IdempotencyIdentity: action + "-" + workID + "-" + fmt.Sprint(version), OperationID: action + "-" + workID + "-" + fmt.Sprint(version),
		PrincipalRef: owner.PrincipalRef, Tool: "concord_work_transition", IdempotencyKey: action + "-" + workID + "-" + fmt.Sprint(version), RequestID: requestID, ContractDigest: testManifestDigest, Now: time.Unix(9, 0).UTC(),
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// One bind_evidence call that submits several evidence entries returns ok and
// durably binds only the first entry's locator (workflowEvidenceBindingEvents
// reads request.EvidenceRefs[0] alone). The unbound entries are silently
// dropped: the caller believes the evidence set is durable and completion
// later refuses refs it cannot find. A bind that cannot honor every submitted
// subject must refuse at the point of the mistake instead.
func TestBindEvidenceRefusesToBindOnlyASubsetOfSubmittedSubjects(t *testing.T) {
	t.Parallel()
	const workID = "evidence-bind-subset"
	s := seedMandateRecoveryItem(t, workID)
	const (
		firstRef  = "ci:run/111"
		secondRef = "ci:run/222"
		thirdRef  = "ci:run/333"
	)

	err := runEvidenceAction(t, s, workID, "bind_evidence", json.RawMessage(`{"evidence_kind":"verification"}`), []string{firstRef, secondRef, thirdRef})
	if err == nil {
		t.Fatal("bind_evidence admitted a call submitting several subjects while it can bind only one")
	}
	got := err.Error()
	if !strings.Contains(got, "bind_evidence") || !strings.Contains(got, "one") {
		t.Fatalf("refusal does not name the one-subject-per-call rule: %s", got)
	}

	// Whichever subject a later reference names must be either fully
	// bound or refused at bind time; nothing may be half-submitted.
	for _, ref := range []string{secondRef, thirdRef} {
		var bound int
		if err := s.DatabaseForTesting().QueryRow(`SELECT count(*) FROM workflow_evidence_bindings WHERE work_id=? AND json_extract(payload,'$.immutable_subject_ref')=?`, workID, ref).Scan(&bound); err != nil {
			t.Fatal(err)
		}
		if bound != 0 {
			t.Fatalf("refusal still durably bound %s", ref)
		}
	}
}

// The reference rule the declared payload fields already enforce also bounds
// a subject derived from the evidence array. Without this an array entry
// outside ValidReference mints durable evidence that no completion
// reference can ever name.
func TestBindEvidenceRefusesArraySubjectOutsideTheReferenceRule(t *testing.T) {
	t.Parallel()
	const workID = "evidence-bind-array-domain"
	s := seedMandateRecoveryItem(t, workID)
	const subject = "1234567890abcdef1234567890abcdef12345678"
	const invalidLocator = "scripts/check exports — exit 0; 1 test passed; exports: ok"
	payload := mustJSONValue(map[string]any{"immutable_subject_ref": subject})
	err := runEvidenceAction(t, s, workID, "bind_evidence", payload, []string{invalidLocator}, "verification")
	if err == nil || !strings.Contains(err.Error(), "reference rule") {
		t.Fatalf("bind_evidence refusal = %v, want the immutable subject reference rule", err)
	}
	if err := runEvidenceAction(t, s, workID, "bind_evidence", payload, []string{subject}, "verification"); err != nil {
		t.Fatalf("bind_evidence refused the same call with a matching SHA locator: %v", err)
	}
}

func TestRecordReportRefusesArraySubjectOutsideTheReferenceRule(t *testing.T) {
	t.Parallel()
	const workID = "evidence-report-array-domain"
	fixture := seedWorkflowReturnRouteFixtureWithPlan(t, workID, WorkflowStepPlanResearch, "conclude", nil)
	err := runEvidenceAction(t, fixture.store, workID, "record_report", json.RawMessage(`{}`), []string{"test passed"}, "verification")
	if err == nil || !strings.Contains(err.Error(), "record_report immutable subject") || !strings.Contains(err.Error(), "reference rule") {
		t.Fatalf("record_report refusal = %v, want the immutable subject reference rule", err)
	}
}

// One locator submitted under two kinds binds two durably bound events, one
// per kind, because the per-entry kinds travel with the submission instead of
// collapsing into the single payload evidence_kind.
func TestBindEvidenceBindsOneEventPerSubmittedKind(t *testing.T) {
	t.Parallel()
	const workID = "evidence-bind-per-kind"
	s := seedMandateRecoveryItem(t, workID)
	const subject = "ci:run/777"
	before := readWorkVersion(t, s, workID)

	if err := runEvidenceAction(t, s, workID, "bind_evidence", json.RawMessage(`{"evidence_kind":"verification"}`), []string{subject}, "verification", "review"); err != nil {
		t.Fatalf("two-kind bind of one subject refused: %v", err)
	}
	if after := readWorkVersion(t, s, workID); after <= before {
		t.Fatalf("two-kind bind did not advance the work version: %d to %d", before, after)
	}
	// accept_worker_result also mints a bound event for the attempt id, so
	// the count scopes to the subject this bind submitted.
	rows, err := s.DatabaseForTesting().Query(`SELECT json_extract(payload,'$.evidence_kind'), json_extract(payload,'$.immutable_subject_ref') FROM workflow_evidence_bindings WHERE work_id=? AND json_extract(payload,'$.immutable_subject_ref')=? ORDER BY binding_seq`, workID, subject)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	type binding struct {
		kind, subject string
	}
	var bound []binding
	for rows.Next() {
		var item binding
		if err := rows.Scan(&item.kind, &item.subject); err != nil {
			t.Fatal(err)
		}
		bound = append(bound, item)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(bound) != 2 {
		t.Fatalf("one locator under two kinds bound %d events (%v), want 2", len(bound), bound)
	}
	for i, want := range []string{"verification", "review"} {
		if bound[i].kind != want || bound[i].subject != subject {
			t.Fatalf("bound event %d = (%s, %s), want (%s, %s)", i, bound[i].kind, bound[i].subject, want, subject)
		}
	}
}
