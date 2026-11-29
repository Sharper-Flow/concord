package agent

import (
	"context"
	"encoding/json"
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
}
