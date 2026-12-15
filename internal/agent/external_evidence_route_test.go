package agent

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/agentcontract"
	"github.com/sharper-flow/concord/internal/store"
)

func TestExternalEvidenceBindingAfterReview(t *testing.T) {
	t.Parallel()
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_define", "work_transition"})
	scope, _, err := s.ScopeVersion(context.Background(), "project-1")
	if err != nil {
		t.Fatal(err)
	}
	env := mutationEnvelope(grant, scope)
	work, version := ekbWorkAtExecute(t, context.Background(), s, service, env, "after-review")
	started, version := ekbDispatch(t, s, service, env, work, version, "start_execution", nil, nil, "after-review-start")
	if started.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("start: %+v", started.Error)
	}
	for _, step := range []string{"implement", "review"} {
		fields := map[string]any{"step_id": step, "note": "Review passed.", "reviewer": "concord-review", "result": "pass", "commit": "commit:fixture", "link": "https://example.com/review"}
		var response agentcontract.Envelope
		response, version = ekbDispatch(t, s, service, env, work, version, "record_review", fields, nil, "after-review-"+step)
		if response.Outcome != agentcontract.OutcomeOK {
			t.Fatalf("review %s: %+v", step, response.Error)
		}
	}
	resume, err := store.ReadWorkflowResume(context.Background(), s, work)
	if err != nil || resume.State != "running" || len(resume.NextSteps) != 0 {
		t.Fatalf("resume after review: %+v, %v", resume, err)
	}
	locator := "https://github.com/example/project/actions/runs/123"
	input := map[string]any{"work_id": work, "expected_version": version, "action_id": "bind_evidence", "idempotency_key": "after-review-bind", "evidence": []agentcontract.EvidenceRef{{Kind: "verification", Authority: "github", LocatorKind: "check_run", Locator: locator}}}
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	env.RequestID = "request:after-review-bind"
	bound := dispatchMutation(t, s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: raw}, env)
	after := agentCompositionWorkVersion(t, s, work)
	if bound.Outcome != agentcontract.OutcomeOK || after <= version || len(ekbEvidenceBoundEvents(t, s, work)) != 1 {
		t.Fatalf("bind: %+v version=%d want >%d", bound.Error, after, version)
	}
	var result struct {
		OperationID string `json:"operation_id"`
	}
	if err := json.Unmarshal(bound.Result, &result); err != nil || result.OperationID == "" {
		t.Fatalf("result=%s err=%v", bound.Result, err)
	}
	var subject, kind, producer, op, watermark string
	if err := s.DatabaseForTesting().QueryRow(`SELECT json_extract(payload,'$.immutable_subject_ref'),json_extract(payload,'$.evidence_kind'),json_extract(payload,'$.producer_id'),json_extract(payload,'$.producer_run_ref'),json_extract(payload,'$.producer_watermark') FROM workflow_evidence_bindings WHERE work_id=?`, work).Scan(&subject, &kind, &producer, &op, &watermark); err != nil {
		t.Fatal(err)
	}
	if subject != locator || kind != "verification" || producer != env.PrincipalRef || op != result.OperationID || watermark != env.RequestID {
		t.Fatalf("unexpected binding: %q %q %q %q %q", subject, kind, producer, op, watermark)
	}
}

func TestRepeatExecutionCheckpointReportsOccupiedEpoch(t *testing.T) {
	t.Parallel()
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_define", "work_transition"})
	scope, _, err := s.ScopeVersion(context.Background(), "project-1")
	if err != nil {
		t.Fatal(err)
	}
	env := mutationEnvelope(grant, scope)
	work, version := ekbWorkAtExecute(t, context.Background(), s, service, env, "repeat-checkpoint")
	start, version := ekbDispatch(t, s, service, env, work, version, "start_execution", nil, nil, "repeat-start")
	if start.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("start: %+v", start.Error)
	}
	assertCheckpointIntent := func(want bool) {
		t.Helper()
		pin, err := store.ReadWorkPin(context.Background(), s, work)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, intent := range pin.NextValidIntents {
			if intent.ActionID == "checkpoint_execution" {
				found = true
			}
		}
		if found != want {
			t.Errorf("checkpoint intent present=%v want=%v pin=%+v", found, want, pin)
		}
	}
	assertCheckpointIntent(true)
	evidence := []agentcontract.EvidenceRef{{Kind: "verification", Authority: "github", LocatorKind: "check_run", Locator: "https://github.com/example/project/actions/runs/123"}}
	firstVersion := version
	first, version := ekbDispatch(t, s, service, env, work, version, "checkpoint_execution", nil, evidence, "repeat-first")
	if first.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("first checkpoint: %+v", first.Error)
	}
	assertCheckpointIntent(false)
	var checkpointID string
	if err := s.DatabaseForTesting().QueryRow(`SELECT checkpoint_id FROM workflow_checkpoints WHERE work_id=?`, work).Scan(&checkpointID); err != nil {
		t.Fatal(err)
	}
	replay, replayVersion := ekbDispatch(t, s, service, env, work, firstVersion, "checkpoint_execution", nil, evidence, "repeat-first")
	if replay.Outcome != agentcontract.OutcomeOK || string(replay.Result) != string(first.Result) || replayVersion != version {
		t.Errorf("replay outcome=%s error=%+v result=%s first=%s version=%d want=%d", replay.Outcome, replay.Error, replay.Result, first.Result, replayVersion, version)
	}
	second, after := ekbDispatch(t, s, service, env, work, version, "checkpoint_execution", nil, evidence, "repeat-second")
	var count int
	if err := s.DatabaseForTesting().QueryRow(`SELECT count(*) FROM workflow_checkpoints WHERE work_id=?`, work).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if second.Outcome != agentcontract.OutcomeError || second.Error == nil {
		t.Fatalf("second checkpoint outcome=%s error=%+v version=%d rows=%d", second.Outcome, second.Error, after, count)
	}
	if second.Error.EffectState != "none" || after != version || count != 1 {
		t.Errorf("second checkpoint error=%+v version=%d want=%d rows=%d want=1", second.Error, after, version, count)
	}
	if second.Error.Kind != "invalid_transition" || second.Error.RecoveryAction.Kind != "reread_entities" || !strings.Contains(second.Error.Message, checkpointID) {
		t.Errorf("occupied epoch refusal lacks typed reread or checkpoint identity: error=%+v", second.Error)
	}
	detail, _ := second.Error.Details["recovery_detail"].(string)
	if !strings.Contains(detail, "reread the work item") || !strings.Contains(detail, "checkpoint") {
		t.Errorf("occupied epoch refusal lacks actionable recovery: error=%+v", second.Error)
	}
	errorJSON, err := json.Marshal(second.Error)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(errorJSON), "append a new workflow version") {
		t.Errorf("occupied epoch must not advise appending a workflow version: error=%s", errorJSON)
	}
	restarted, version := ekbDispatch(t, s, service, env, work, version, "start_execution", nil, nil, "repeat-restart")
	if restarted.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("restart: %+v", restarted.Error)
	}
	assertCheckpointIntent(true)
	next, _ := ekbDispatch(t, s, service, env, work, version, "checkpoint_execution", nil, evidence, "repeat-next")
	if next.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("next epoch checkpoint: %+v", next.Error)
	}
}

func TestExternalEvidenceRecordingAndBinding(t *testing.T) {
	t.Parallel()
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_define", "work_transition"})
	scope, _, err := s.ScopeVersion(context.Background(), "project-1")
	if err != nil {
		t.Fatal(err)
	}
	env := mutationEnvelope(grant, scope)
	work, version := ekbWorkAtExecute(t, context.Background(), s, service, env, "external-route")
	start, version := ekbDispatch(t, s, service, env, work, version, "start_execution", nil, nil, "external-start")
	if start.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("start: %+v", start.Error)
	}
	var plan string
	var contract string
	if err := s.DatabaseForTesting().QueryRow(`SELECT step_plan FROM workflow_instances WHERE work_id=?`, work).Scan(&plan); err != nil {
		t.Fatal(err)
	}
	const contractQuery = `SELECT json_array(contract_version,consequence_class,approved_at,approved_by,spec_mandate,law_modifies,law_boundary_version,self_repair_json,changes_product_truth,legislative_subjects) FROM workflow_contracts WHERE work_id=? AND superseded_by IS NULL`
	if err := s.DatabaseForTesting().QueryRow(contractQuery, work).Scan(&contract); err != nil {
		t.Fatal(err)
	}
	locator := "https://github.com/example/project/actions/runs/123"
	evidence := []agentcontract.EvidenceRef{{Kind: "verification", Authority: "github", LocatorKind: "check_run", Locator: locator}}
	recordingRequestID := "request:external-record:" + strconv.FormatInt(version, 10)
	recorded, version := ekbDispatch(t, s, service, env, work, version, "checkpoint_execution", nil, evidence, "external-record")
	if recorded.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("checkpoint: %+v", recorded.Error)
	}
	var result struct {
		OperationID string `json:"operation_id"`
	}
	if err := json.Unmarshal(recorded.Result, &result); err != nil || result.OperationID == "" {
		t.Fatalf("recording result=%s err=%v", recorded.Result, err)
	}
	counts := func() (int, int) {
		t.Helper()
		var operations, receipts int
		if err := s.DatabaseForTesting().QueryRow(`SELECT (SELECT count(*) FROM durable_operations WHERE work_id=?1), (SELECT count(*) FROM effect_receipts WHERE subject_id=?1)`, work).Scan(&operations, &receipts); err != nil {
			t.Fatal(err)
		}
		return operations, receipts
	}
	operations, receipts := counts()
	for _, tc := range []struct{ name, producer, op, watermark, subject, message string }{
		{"fabricated", "github", "https://github.com/example/project/actions/runs/123", "github-run:123", locator, "no durable operation record"},
		{"principal", "github", result.OperationID, recordingRequestID, locator, "producer_id"},
		{"watermark", env.PrincipalRef, result.OperationID, "wrong-request", locator, "producer_watermark"},
		{"omitted-run", env.PrincipalRef, "", "github-run:123", locator, "producer_watermark"},
		{"locator", env.PrincipalRef, result.OperationID, recordingRequestID, "https://github.com/example/project/actions/runs/456", "locator mismatch"},
	} {
		fields := map[string]any{"evidence_kind": "verification", "immutable_subject_ref": tc.subject, "producer_id": tc.producer, "producer_run_ref": tc.op, "producer_watermark": tc.watermark}
		if tc.name == "omitted-run" {
			delete(fields, "producer_run_ref")
		}
		refused, after := ekbDispatch(t, s, service, env, work, version, "bind_evidence", fields, nil, "external-refuse-"+tc.name)
		if refused.Outcome != agentcontract.OutcomeError || refused.Error == nil || !strings.Contains(refused.Error.Message, tc.message) || refused.Error.EffectState != "none" || after != version || len(ekbEvidenceBoundEvents(t, s, work)) != 0 {
			t.Fatalf("%s refusal=%+v version=%d want %d", tc.name, refused.Error, after, version)
		}
		if tc.name == "fabricated" || tc.name == "omitted-run" {
			detail, ok := refused.Error.Details["recovery_detail"].(string)
			if !ok {
				t.Fatalf("missing recovery_detail: %+v", refused.Error.Details)
			}
			for _, instruction := range []string{"external locator in the bind_evidence call", "top-level evidence or declared fields", "omit producer_id, producer_run_ref and producer_watermark", "otherwise admitted workflow action", "operation_id as producer_run_ref", "request_id as producer_watermark", "recording principal as producer_id", "omit producer_id when that principal binds"} {
				if !strings.Contains(detail, instruction) {
					t.Errorf("recovery_detail %q omits %q", detail, instruction)
				}
			}
		}
		if tc.name == "locator" {
			detail, ok := refused.Error.Details["recovery_detail"].(string)
			if !ok || !strings.Contains(detail, "bind a locator the producer operation recorded") || !strings.Contains(detail, "top-level evidence or declared fields") || !strings.Contains(detail, "omit producer_id, producer_run_ref and producer_watermark") {
				t.Fatalf("locator recovery: %+v", refused.Error.Details)
			}
		}
		if gotOperations, gotReceipts := counts(); gotOperations != operations || gotReceipts != receipts {
			t.Fatalf("%s refusal changed operations %d -> %d or receipts %d -> %d", tc.name, operations, gotOperations, receipts, gotReceipts)
		}
	}
	// The recording response does not show the principal; an omitted
	// producer_id defaults to the binding caller's principal.
	fields := map[string]any{"evidence_kind": "verification", "immutable_subject_ref": locator, "producer_run_ref": result.OperationID, "producer_watermark": recordingRequestID}
	bound, after := ekbDispatch(t, s, service, env, work, version, "bind_evidence", fields, nil, "external-bind")
	if bound.Outcome != agentcontract.OutcomeOK || after <= version || len(ekbEvidenceBoundEvents(t, s, work)) != 1 {
		t.Fatalf("bind: %+v version=%d", bound.Error, after)
	}
	var afterPlan string
	var afterContract string
	if err := s.DatabaseForTesting().QueryRow(`SELECT step_plan FROM workflow_instances WHERE work_id=?`, work).Scan(&afterPlan); err != nil {
		t.Fatal(err)
	}
	if err := s.DatabaseForTesting().QueryRow(contractQuery, work).Scan(&afterContract); err != nil {
		t.Fatal(err)
	}
	if plan != afterPlan || contract != afterContract {
		t.Fatalf("frontier or contract changed: contract %s -> %s", contract, afterContract)
	}
	var subject, producer, op, watermark string
	if err := s.DatabaseForTesting().QueryRow(`SELECT json_extract(payload,'$.immutable_subject_ref'),json_extract(payload,'$.producer_id'),json_extract(payload,'$.producer_run_ref'),json_extract(payload,'$.producer_watermark') FROM workflow_evidence_bindings WHERE work_id=?`, work).Scan(&subject, &producer, &op, &watermark); err != nil {
		t.Fatal(err)
	}
	if subject != locator || producer != env.PrincipalRef || op != result.OperationID || watermark != recordingRequestID {
		t.Fatalf("bound unexpected attribution: %q %q %q %q", subject, producer, op, watermark)
	}
}
