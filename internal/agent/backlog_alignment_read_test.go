package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/sharper-flow/concord/internal/agentcontract"
	"github.com/sharper-flow/concord/internal/store"
)

func TestRecordDocumentReplayReturnsAdvancedPin(t *testing.T) {
	for _, tc := range []struct {
		action, step, next, nextAction string
		fields                         map[string]any
	}{
		{"record_diagnosis", "diagnose", "clarify", "record_clarify", map[string]any{"reproduction": "Reproduction.", "root_cause": "Cause.", "note": "Diagnosis recorded."}},
		{"record_clarify", "clarify", "plan", "record_plan", map[string]any{"resolved_questions": []string{}, "note": "Clarification recorded."}},
	} {
		t.Run(tc.action, func(t *testing.T) {
			s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_transition", "product_read"})
			version := seedAgentWorkflowAt(t, s, grant, store.WorkflowStepPlanFix, tc.step)
			scope, _, err := s.ScopeVersion(t.Context(), "project-1")
			if err != nil {
				t.Fatal(err)
			}
			raw, err := json.Marshal(map[string]any{"work_id": "work-1", "expected_version": version, "action_id": tc.action, "fields": tc.fields, "idempotency_key": "record-replay"})
			if err != nil {
				t.Fatal(err)
			}
			req := InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: raw}
			env := mutationEnvelope(grant, scope)
			first := dispatchMutation(t, s, service, req, env)
			if first.Outcome != agentcontract.OutcomeOK {
				t.Fatalf("record: %+v", first.Error)
			}
			retry := dispatchMutation(t, s, service, req, env)
			if retry.Outcome != agentcontract.OutcomeOK || !bytes.Equal(first.Result, retry.Result) {
				t.Fatalf("retry: first=%s retry=%s error=%+v", first.Result, retry.Result, retry.Error)
			}
			var result struct {
				WorkPins []store.WorkPin `json:"work_pins"`
				Intents  []struct {
					ActionID string `json:"action_id"`
				} `json:"next_valid_intents"`
			}
			if err := json.Unmarshal(first.Result, &result); err != nil {
				t.Fatal(err)
			}
			if len(result.WorkPins) != 1 || result.WorkPins[0].Step != tc.next || len(result.Intents) == 0 {
				t.Fatalf("advanced mutation result: %s", first.Result)
			}
			found := false
			for _, intent := range result.Intents {
				found = found || intent.ActionID == tc.nextAction
			}
			if !found {
				t.Fatalf("advanced intent %s missing: %s", tc.nextAction, first.Result)
			}
			pin, err := store.ReadWorkPin(t.Context(), s, "work-1")
			if err != nil || pin.Step != tc.next {
				t.Fatalf("advanced work pin: %+v err=%v", pin, err)
			}
			found = false
			for _, intent := range pin.NextValidIntents {
				found = found || intent.ActionID == tc.nextAction
			}
			if !found {
				t.Fatalf("work pin lacks advanced intent %s: %+v", tc.nextAction, pin.NextValidIntents)
			}
			var rawPlan string
			if err := s.DatabaseForTesting().QueryRow(`SELECT step_plan FROM workflow_instances WHERE work_id='work-1'`).Scan(&rawPlan); err != nil {
				t.Fatal(err)
			}
			var plan store.WorkflowStepPlan
			if err := json.Unmarshal([]byte(rawPlan), &plan); err != nil {
				t.Fatal(err)
			}
			for _, step := range plan.Steps {
				if step.ID == tc.step {
					if len(step.Attempts) != 1 {
						t.Fatalf("attempts after replay: %+v", step.Attempts)
					}
					return
				}
			}
			t.Fatalf("step %s missing", tc.step)
		})
	}
}

func TestDiagnosisEvidenceSurvivesUnrelatedWorkRemoval(t *testing.T) {
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_transition", "product_read"})
	version := seedAgentWorkflowAt(t, s, grant, store.WorkflowStepPlanFix, "diagnose")
	if err := store.ApplyOperation(context.Background(), s, store.Operation{Events: []store.Event{{
		EventID: "create-related", Kind: "work.created", SubjectType: store.SubjectWorkItem, SubjectID: "related",
		Actor: "operator", OccurredAt: fixedTime(), PayloadVersion: 4, Payload: json.RawMessage(`{"work_kind":"task","title":"Related work"}`),
	}, {
		EventID: "membership-related", Kind: "work.memberships_replaced", SubjectType: store.SubjectWorkItem, SubjectID: "related",
		Actor: "operator", OccurredAt: fixedTime(), PayloadVersion: 1, Payload: json.RawMessage(`{"memberships":[{"project_id":"project-1","role":"primary"}],"expected_version":1,"resulting_version":2}`),
	}}, ExpectedVersions: map[store.SubjectRef]int64{store.VersionRef(store.SubjectWorkItem, "related"): 0}}); err != nil {
		t.Fatal(err)
	}
	scope, _, err := s.ScopeVersion(t.Context(), "project-1")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{"work_id": "work-1", "expected_version": version, "action_id": "record_diagnosis", "fields": map[string]any{"reproduction": "The defect reproduces.", "root_cause": "The cause is identified.", "note": "Diagnosis recorded."}, "idempotency_key": "diagnosis-record"})
	if err != nil {
		t.Fatal(err)
	}
	response := dispatchMutation(t, s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: raw}, mutationEnvelope(grant, scope))
	if response.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("diagnosis: %+v", response.Error)
	}
	evidence := func() [5]string {
		t.Helper()
		var facts [5]string
		if err := s.DatabaseForTesting().QueryRow(`SELECT event_id,payload_digest FROM effect_receipts WHERE subject_id='work-1' AND kind=?`, store.WorkflowDiagnosisRecorded).Scan(&facts[0], &facts[1]); err != nil {
			t.Fatal(err)
		}
		if err := s.DatabaseForTesting().QueryRow(`SELECT canonical_digest,op_id,result_event_ids FROM idempotency_records WHERE idempotency_key='diagnosis-record'`).Scan(&facts[2], &facts[3], &facts[4]); err != nil {
			t.Fatal(err)
		}
		return facts
	}
	before := evidence()
	if err := s.Transact(t.Context(), func(tx *store.Transaction) error {
		_, err := store.RecordLinearIssueLinkTx(t.Context(), tx, store.LinearIssueLink{WorkID: "related", RemoteIssueUUID: "remote-related", HumanKey: "CON-1", URL: "https://linear.app/example/issue/CON-1"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	handoff := store.WorkRemovalHandoff{Findings: []string{"finding"}, RemainingScope: []string{"scope"}, Blockers: []string{"blocker"}, Artifacts: []string{"artifact"}, RenewalConditions: []string{"renewal"}}
	handoffJSON, err := json.Marshal(handoff)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(handoffJSON)
	scope, _, err = s.ScopeVersion(t.Context(), "project-1")
	if err != nil {
		t.Fatal(err)
	}
	removal, err := json.Marshal(map[string]any{"operation_id": "remove-related", "idempotency_key": "remove-related-key", "work_id": "related", "expected_version": workVersion(t, s, "related"), "reason": "shelved", "actor": "human-1", "product_id": "product-1", "execution_relinquished": true, "writes_reconciled": true, "effects_reconciled": true, "dependencies_resolved": true, "artifacts_verified": true, "handoff": handoff, "linear": store.LinearHandoffConfirmation{ProductID: "product-1", RemoteIssueUUID: "remote-related", Destination: "linear", HandoffDigest: fmt.Sprintf("sha256:%x", hash)}})
	if err != nil {
		t.Fatal(err)
	}
	if removed := dispatchMutation(t, s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "remove", Input: removal}, mutationEnvelope(grant, scope)); removed.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("removal: %+v", removed.Error)
	}
	if after := evidence(); after != before {
		t.Fatalf("diagnosis evidence changed: %v -> %v", before, after)
	}
}

func TestDiagnosisRefusesRetiredSearchInput(t *testing.T) {
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_transition", "product_read"})
	version := seedAgentWorkflowAt(t, s, grant, store.WorkflowStepPlanFix, "diagnose")
	scope, _, err := s.ScopeVersion(t.Context(), "project-1")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{"work_id": "work-1", "expected_version": version, "action_id": "record_diagnosis", "fields": map[string]any{"reproduction": "The defect reproduces.", "searched": "The backlog", "outcome": "none_found", "root_cause": "The cause.", "note": "Diagnosis recorded."}, "idempotency_key": "old-diagnosis"})
	if err != nil {
		t.Fatal(err)
	}
	response := dispatchMutation(t, s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: raw}, mutationEnvelope(grant, scope))
	if response.Outcome != agentcontract.OutcomeError || response.Error == nil || response.Error.Kind != "invalid_input" {
		t.Fatalf("retired input accepted: %+v", response)
	}
	if got := workVersion(t, s, "work-1"); got != version {
		t.Fatalf("refusal changed version: %d -> %d", version, got)
	}
}
