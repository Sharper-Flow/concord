package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/agentcontract"
)

// TestWorkflowActionCrossProductRequiresCapability proves a workflow action
// whose derived Product scope includes a non-selected Product needs
// cross_scope, and commits normally when the grant holds it.
func TestWorkflowActionCrossProductRequiresCapability(t *testing.T) {
	for _, tc := range []struct {
		name         string
		capabilities []agentcontract.Capability
		allowed      bool
	}{
		{name: "without cross_scope", capabilities: []agentcontract.Capability{"work_transition"}},
		{name: "with cross_scope", capabilities: []agentcontract.Capability{"work_transition", "cross_scope"}, allowed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			s, service, grant := crossProductDispatchFixture(t, tc.capabilities)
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
			if err != nil {
				t.Fatal(err)
			}
			records := countRows(t, s.DatabaseForTesting(), `SELECT count(*) FROM idempotency_records WHERE idempotency_key='cross-workflow'`)
			_, after := readWorkFromStore(t, s, "work-1")
			if tc.allowed {
				if response.Outcome != agentcontract.OutcomeOK || records != 1 || after != version+1 {
					t.Fatalf("cross-Product workflow with cross_scope response=%+v error=%+v records=%d version=%d; want committed at %d", response, response.Error, records, after, version+1)
				}
				return
			}
			if response.Error == nil || response.Error.Kind != "unauthorized" || !strings.Contains(response.Error.Message, "cross_scope capability") {
				t.Fatalf("cross-Product workflow response=%+v error=%+v; want unauthorized for missing cross_scope", response, response.Error)
			}
			if records != 0 || after != version {
				t.Fatalf("refused cross-Product workflow left records=%d version=%d; want none at %d", records, after, version)
			}
		})
	}
}
