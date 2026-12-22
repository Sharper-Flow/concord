package store

import "testing"

func TestWorkflowPlanAdmissionReviewAndMandate(t *testing.T) {
	const workID = "plan-admission-review-mandate"
	f := seedWorkflowReturnRouteFixtureWithPlan(t, workID, WorkflowStepPlanChange, "implement", nil)
	payload := mustJSONValue(map[string]any{"step_id": "implement", "note": "independent review", "reviewer": "concord-review", "result": "pass", "commit": "commit:fixture", "link": "https://example.com/review"})
	version := readWorkVersion(t, f.store, workID)
	request := planAdmissionRequest(workID, "record_review", version, f.owner, payload)
	if err := planAdmissionPreflight(t, f.store, request); err != nil {
		t.Fatalf("review preflight: %v", err)
	}
	if err := planAdmissionDispatch(t, f.store, request); err != nil {
		t.Fatalf("review dispatch: %v", err)
	}
	plan, err := readWorkflowPlanTx(t.Context(), f.store.db, workID)
	if err != nil || plan == nil {
		t.Fatalf("read plan: %v", err)
	}
	step, ok := stepByID(plan.Steps, "implement")
	if !ok || len(step.Attempts) != 1 || step.Attempts[0].Reviewer != "concord-review" || step.Attempts[0].Result != "pass" {
		t.Fatalf("recorded review attempt: %+v", step)
	}
}
