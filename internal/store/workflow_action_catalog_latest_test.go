package store

import (
	"fmt"
	"testing"
)

func TestCatalogActionResolvesNewPolicy(t *testing.T) {
	const id = "test_new_policy"
	builtinActionPolicies[id] = actionPolicy(ActionInternalSQLite, ActionHold, ActionEventGeneric)
	t.Cleanup(func() { delete(builtinActionPolicies, id) })
	action, err := catalogAction(id)
	if err != nil || action.ID != id {
		t.Fatalf("catalogAction(%q) = %+v, %v", id, action, err)
	}
}

func TestCatalogActionUnknownFailure(t *testing.T) {
	_, err := catalogAction("unknown_action")
	var failure *Failure
	if !failureAs(err, &failure) || failure.Kind != KindDefinitionActionUnknown || failure.Detail != fmt.Sprintf("action %s is not in the action catalog", "unknown_action") {
		t.Fatalf("unknown action failure = %v", err)
	}
}

func TestCatalogActionClonesPayloadBounds(t *testing.T) {
	action, err := WorkflowPlanActionContract("approve_contract")
	if err != nil {
		t.Fatal(err)
	}
	var field *WorkflowPayloadField
	for i := range action.Payload.Fields {
		if action.Payload.Fields[i].Name == "spec_mandate" {
			field = &action.Payload.Fields[i]
		}
	}
	if field == nil || field.ItemMinCodePoints == nil {
		t.Fatal("spec_mandate item minimum missing")
	}
	original := *field.ItemMinCodePoints
	*field.ItemMinCodePoints = 999
	t.Cleanup(func() { *field.ItemMinCodePoints = original })
	again, err := WorkflowPlanActionContract("approve_contract")
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range again.Payload.Fields {
		if got.Name == "spec_mandate" {
			if *got.ItemMinCodePoints != original {
				t.Fatalf("mutation leaked into subsequent lookup: %d", *got.ItemMinCodePoints)
			}
			return
		}
	}
	t.Fatal("spec_mandate missing from subsequent lookup")
}

func TestCatalogActionUsesCurrentCatalog(t *testing.T) {
	for id := range builtinActionPolicies {
		got, err := catalogAction(id)
		if err != nil || got.ID != id {
			t.Fatalf("current action %s = %+v, %v", id, got, err)
		}
	}
	action, err := catalogAction("record_review")
	if err != nil || action.RequiredCapability != "work_transition" {
		t.Fatalf("record_review capability = %q, %v", action.RequiredCapability, err)
	}
}
