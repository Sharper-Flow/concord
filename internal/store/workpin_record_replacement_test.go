package store

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestWorkPinPlanRevisionFields(t *testing.T) {
	const work = "pin-plan-revision"
	f := seedWorkflowReturnRouteFixture(t, work, WorkflowStepPlanFix, "plan")
	check := func(wantReason bool) {
		t.Helper()
		pin, err := ReadWorkPin(t.Context(), f.store, work)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := readWorkflowPlanTx(t.Context(), f.store.db, work)
		if err != nil {
			t.Fatal(err)
		}
		assertWorkPinReplacementAdmission(t, f.store, work, pin, plan)
		for _, intent := range pin.NextValidIntents {
			if intent.ActionID == "record_plan" {
				if got := slices.Contains(intent.RequiredFields, "reason"); got != wantReason {
					t.Errorf("step %s record_plan reason required = %v, want %v: %+v", pin.Step, got, wantReason, intent)
				}
				return
			}
		}
		t.Errorf("step %s missing record_plan intent", pin.Step)
	}
	check(false)
	if err := runWorkflowActionWithIdentity(t, f.store, work, "record_plan", json.RawMessage(testWorkflowPlanDocument), f.owner, "first"); err != nil {
		t.Fatal(err)
	}
	check(true)
	if err := runVerdictActionAs(t, f.store, work, "complete_step", json.RawMessage(`{"step_id":"plan","note":"plan complete"}`), 0, f.owner); err != nil {
		t.Fatal(err)
	}
	pin, err := ReadWorkPin(t.Context(), f.store, work)
	if err != nil || pin.Step != "implement" {
		t.Fatalf("step = %s, err = %v, want implement", pin.Step, err)
	}
	plan, err := readWorkflowPlanTx(t.Context(), f.store.db, work)
	if err != nil {
		t.Fatal(err)
	}
	assertWorkPinReplacementAdmission(t, f.store, work, pin, plan)
	check(true)
}

func TestWorkPinRetainedDiagnosisIntent(t *testing.T) {
	const work = "pin-retained-diagnosis"
	f := seedWorkflowReturnRouteFixture(t, work, WorkflowStepPlanFix, "diagnose")
	if err := runWorkflowActionWithIdentity(t, f.store, work, "record_diagnosis", json.RawMessage(`{"reproduction":"first","root_cause":"cause","note":"first diagnosis"}`), f.owner, "first"); err != nil {
		t.Fatal(err)
	}
	pin, err := ReadWorkPin(t.Context(), f.store, work)
	if err != nil {
		t.Fatal(err)
	}
	if !workPinContainsAction(pin.NextValidIntents, "record_diagnosis") {
		t.Errorf("step %s missing retained record_diagnosis intent", pin.Step)
	}
	plan, err := readWorkflowPlanTx(t.Context(), f.store.db, work)
	if err != nil {
		t.Fatal(err)
	}
	assertWorkPinReplacementAdmission(t, f.store, work, pin, plan)
}

func TestPlanRevisionRequiresReason(t *testing.T) {
	const work = "pin-plan-reason-refusal"
	f := seedWorkflowReturnRouteFixture(t, work, WorkflowStepPlanFix, "plan")
	for i, id := range []string{"first", "second"} {
		err := runWorkflowActionWithIdentity(t, f.store, work, "record_plan", json.RawMessage(testWorkflowPlanDocument), f.owner, id)
		if i == 0 && err != nil {
			t.Fatal(err)
		}
		if i == 1 && (err == nil || !strings.Contains(err.Error(), "plan revision requires a reason")) {
			t.Fatalf("revision error = %v, want plan revision requires a reason", err)
		}
	}
}

func TestWorkPinCompletedPlanReviewReplacement(t *testing.T) {
	const work = "pin-completed-review"
	f := seedWorkflowReturnRouteFixtureWithPlan(t, work, WorkflowStepPlanFix, "implement", []string{})
	review := map[string]any{"step_id": "implement", "note": "slice reviewed", "reviewer": "concord-review", "result": "pass", "commit": "commit:fixture", "link": "https://example.com/review"}
	if err := runVerdictActionAs(t, f.store, work, "record_review", mustJSONValue(review), 0, f.owner); err != nil {
		t.Fatal(err)
	}
	review["step_id"] = "review"
	if err := runVerdictActionAs(t, f.store, work, "record_review", mustJSONValue(review), 0, f.owner); err != nil {
		t.Fatal(err)
	}
	plan, err := readWorkflowPlanTx(t.Context(), f.store.db, work)
	if err != nil || plan == nil || !WorkflowStepPlanComplete(*plan) {
		t.Fatalf("plan = %+v, err = %v; want completed plan", plan, err)
	}
	pin, err := ReadWorkPin(t.Context(), f.store, work)
	if err != nil {
		t.Fatal(err)
	}
	if !workPinContainsAction(pin.NextValidIntents, "record_review") {
		t.Error("completed plan missing record_review intent")
	}
	assertWorkPinReplacementAdmission(t, f.store, work, pin, plan)
}
