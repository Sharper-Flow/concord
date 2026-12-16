package agent

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"

	"github.com/sharper-flow/concord/internal/agentcontract"
)

func TestAlreadyHandledIntakeDispatch(t *testing.T) {
	ctx := context.Background()
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_define", "work_transition"})
	seedCurrentWorkflowDomainFixture(t, s)
	scope, _, err := s.ScopeVersion(ctx, "project-1")
	if err != nil {
		t.Fatal(err)
	}
	env := mutationEnvelope(grant, scope)
	id := captureCompositionWork(t, ctx, s, service, env, "Already handled", "task", "", "already-handled")
	version := agentCompositionWorkVersion(t, s, id)
	raw, err := json.Marshal(map[string]any{"work_id": id, "expected_version": version, "action_id": "record_intake", "fields": map[string]any{"outcome": "already_handled"}, "evidence": []map[string]string{{"kind": "verification", "authority": "test", "locator_kind": "file", "locator": "README.md"}}, "idempotency_key": "already-handled-intake"})
	if err != nil {
		t.Fatal(err)
	}
	durableBefore := s.DurableCommits()
	response, err := Dispatch(ctx, s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: raw}, env)
	if err != nil || response.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("intake: response=%+v err=%v", response, err)
	}
	if response.ChangedRefs == nil || len(*response.ChangedRefs) == 0 || (*response.ChangedRefs)[0].Version != strconv.FormatInt(version+2, 10) {
		t.Fatalf("intake changed refs=%+v, want version %d", response.ChangedRefs, version+2)
	}
	var lifecycle, state, evidence string
	if err := s.DatabaseForTesting().QueryRow(`SELECT w.lifecycle,i.instance_state,w.transition_evidence_refs FROM work_items w JOIN workflow_instances i ON i.work_id=w.id WHERE w.id=?`, id).Scan(&lifecycle, &state, &evidence); err != nil {
		t.Fatal(err)
	}
	if lifecycle != "completed" || state != "cancelled" || evidence != `["README.md"]` {
		t.Fatalf("lifecycle=%s state=%s evidence=%s", lifecycle, state, evidence)
	}
	if s.DurableCommits() <= durableBefore {
		t.Fatal("terminal intake did not use a durable commit")
	}
	reopenInput, err := json.Marshal(map[string]any{"work_id": id, "expected_version": agentCompositionWorkVersion(t, s, id), "target": "reopen", "reason": "more work", "idempotency_key": "already-handled-reopen"})
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := Dispatch(ctx, s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "lifecycle", Input: reopenInput}, env)
	if err != nil || reopened.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("reopen: response=%+v err=%v", reopened, err)
	}
	var prelude *string
	if err := s.DatabaseForTesting().QueryRow(`SELECT w.lifecycle,i.instance_state,i.prelude_state FROM work_items w JOIN workflow_instances i ON i.work_id=w.id WHERE w.id=?`, id).Scan(&lifecycle, &state, &prelude); err != nil {
		t.Fatal(err)
	}
	if lifecycle != "needed" || state != "intake" || prelude != nil {
		t.Fatalf("reopen: lifecycle=%s state=%s prelude=%v", lifecycle, state, prelude)
	}
	compositionAction(t, ctx, s, service, env, id, "record_intake", map[string]any{"outcome": "proceed"})
}

func TestAlreadyHandledIntakeDispatchRequiresEvidence(t *testing.T) {
	ctx := context.Background()
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_define", "work_transition"})
	seedCurrentWorkflowDomainFixture(t, s)
	scope, _, err := s.ScopeVersion(ctx, "project-1")
	if err != nil {
		t.Fatal(err)
	}
	env := mutationEnvelope(grant, scope)
	id := captureCompositionWork(t, ctx, s, service, env, "Already handled", "task", "", "already-handled-no-evidence")
	version := agentCompositionWorkVersion(t, s, id)
	raw, err := json.Marshal(map[string]any{"work_id": id, "expected_version": version, "action_id": "record_intake", "fields": map[string]any{"outcome": "already_handled"}, "idempotency_key": "already-handled-no-evidence"})
	if err != nil {
		t.Fatal(err)
	}
	response, err := Dispatch(ctx, s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: raw}, env)
	if err != nil || response.Outcome != agentcontract.OutcomeError || response.Error == nil || response.Error.Kind != "missing_evidence" || response.Error.EffectState != "none" {
		t.Fatalf("intake refusal: response=%+v err=%v", response, err)
	}
	var lifecycle string
	var got int64
	if err := s.DatabaseForTesting().QueryRow(`SELECT lifecycle,version FROM work_items WHERE id=?`, id).Scan(&lifecycle, &got); err != nil {
		t.Fatal(err)
	}
	if lifecycle != "needed" || got != version {
		t.Fatalf("refusal changed state: lifecycle=%s version=%d, want needed and %d", lifecycle, got, version)
	}
}
