package agent

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"testing"

	"github.com/sharper-flow/concord/internal/agentcontract"
	"github.com/sharper-flow/concord/internal/pm1fixture"
	"github.com/sharper-flow/concord/internal/store"
)

func capturedTypePickFixture(t *testing.T, kind string) *spineFixture {
	t.Helper()
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_define", "work_transition", "product_read"})
	setWorkflowFixtureHomeOn(t, s)
	if _, err := pm1fixture.SeedCommittedProductDomain(context.Background(), s, "product-1", "project-1", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	scope, _, err := s.ScopeVersion(context.Background(), "project-1")
	if err != nil {
		t.Fatal(err)
	}
	f := &spineFixture{s: s, service: service, env: mutationEnvelope(grant, scope)}
	response := spineOK(t, f.call(t, "concord_work_define", "capture", map[string]any{
		"title": "Need", "kind": kind, "project_ids": []string{"project-1"},
		"human_key": "ZZ-7000", "remote_issue_uuid": "fixture-type-pick",
		"url": "https://linear.app/example/issue/ZZ-7000", "idempotency_key": "capture-type-pick",
	}))
	if response.ChangedRefs == nil || len(*response.ChangedRefs) != 2 {
		t.Fatalf("capture omitted work identity: %+v", response)
	}
	f.work = (*response.ChangedRefs)[0].ID
	return f
}

func TestPickTypeCopiesEachTemplateAndCaptureKindSetsNone(t *testing.T) {
	for _, tc := range []struct {
		kind     string
		planType store.WorkflowStepPlanType
	}{
		{"bug", store.WorkflowStepPlanChange},
		{"task", store.WorkflowStepPlanFix},
		{"other", store.WorkflowStepPlanResearch},
		{"research", store.WorkflowStepPlanRemoval},
	} {
		t.Run(string(tc.planType), func(t *testing.T) {
			f := capturedTypePickFixture(t, tc.kind)
			var kind string
			var workflowType, rawPlan *string
			err := f.s.DatabaseForTesting().QueryRow(`SELECT w.kind, i.workflow_type, i.step_plan FROM workflow_instances i JOIN work_items w ON w.id=i.work_id WHERE i.work_id=?`, f.work).Scan(&kind, &workflowType, &rawPlan)
			if err != nil {
				t.Fatal(err)
			}
			if kind != tc.kind || workflowType != nil || rawPlan != nil {
				t.Fatalf("capture kind=%q type=%v plan=%v; want kind=%q and no type or plan", kind, workflowType, rawPlan, tc.kind)
			}
			spineOK(t, f.action(t, "record_intake", map[string]any{"outcome": "proceed"}))
			spineOK(t, f.action(t, "pick_type", map[string]any{"type": tc.planType, "reason": "The work requires this type."}))
			err = f.s.DatabaseForTesting().QueryRow(`SELECT w.kind, i.workflow_type, i.step_plan FROM workflow_instances i JOIN work_items w ON w.id=i.work_id WHERE i.work_id=?`, f.work).Scan(&kind, &workflowType, &rawPlan)
			if err != nil {
				t.Fatal(err)
			}
			if kind != tc.kind || workflowType == nil || *workflowType != string(tc.planType) || rawPlan == nil {
				t.Fatalf("picked kind=%q type=%v plan=%v", kind, workflowType, rawPlan)
			}
			var got store.WorkflowStepPlan
			if err := json.Unmarshal([]byte(*rawPlan), &got); err != nil {
				t.Fatal(err)
			}
			want, err := store.WorkflowStepPlanTemplate(tc.planType)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("picked plan = %+v, want template %+v", got, want)
			}
		})
	}
}

func TestPickTypeNamingARetiredWorkflowFamilyRefusesBeforeAnyWrite(t *testing.T) {
	f := capturedTypePickFixture(t, "bug")
	spineOK(t, f.action(t, "record_intake", map[string]any{"outcome": "proceed"}))
	before := storeTableRowCounts(t, f.s.DatabaseForTesting())
	for _, retired := range []string{"implementation", "workflow.implementation", "break_fix", "workflow.break_fix"} {
		t.Run(retired, func(t *testing.T) {
			response := f.action(t, "pick_type", map[string]any{"type": retired, "reason": "Test retired type."})
			if response.Outcome != agentcontract.OutcomeError || response.Error == nil {
				t.Fatalf("retired type %q admitted: %+v", retired, response)
			}
			t.Logf("retired type %q refused with kind %q", retired, response.Error.Kind)
			if response.Error.Kind != "invalid_input" {
				t.Fatalf("retired type %q error = %+v, want invalid_input", retired, response.Error)
			}
			if after := storeTableRowCounts(t, f.s.DatabaseForTesting()); !maps.Equal(before, after) {
				t.Fatalf("store rows changed after %q: before=%v after=%v", retired, before, after)
			}
		})
	}
	spineOK(t, f.action(t, "pick_type", map[string]any{"type": "change", "reason": "The work changes behavior."}))
	var plan *string
	if err := f.s.DatabaseForTesting().QueryRow(`SELECT step_plan FROM workflow_instances WHERE work_id=?`, f.work).Scan(&plan); err != nil {
		t.Fatal(err)
	}
	if plan == nil || *plan == "" {
		t.Fatalf("current type did not write a plan: %v", plan)
	}
}
