package agent

import (
	"context"
	"testing"

	"github.com/sharper-flow/concord/internal/agentcontract"
)

func TestWorkflowActionCrossProductRequiresCapability(t *testing.T) {
	ctx := context.Background()
	s, service, grant := crossProductDispatchFixture(t, []agentcontract.Capability{"work_transition"})
	version := seedAgentWorkflow(t, s, grant)
	scopeVersion, _, err := s.ScopeVersion(ctx, "project-1")
	if err != nil {
		t.Fatal(err)
	}
	request := InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: retryJSON(map[string]any{
		"work_id": "work-1", "expected_version": version, "action_id": "insert_step",
		"fields":          map[string]any{"id": "plan-review", "after": []string{"clarify"}, "before": []string{"implement"}, "helper": "concord-review", "reviewed": true, "reason": "review plan"},
		"idempotency_key": "cross-workflow",
	})}
	response, err := Dispatch(ctx, s, service, request, mutationEnvelope(grant, scopeVersion))
	if err != nil || response.Error == nil || response.Error.Kind != "unauthorized" {
		t.Fatalf("cross-Product workflow response=%+v error=%+v err=%v; want unauthorized", response, response.Error, err)
	}
}
