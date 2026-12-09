package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"testing"

	"github.com/sharper-flow/concord/internal/agentcontract"
	"github.com/sharper-flow/concord/internal/store"
)

func TestRecordPlanPathOverlap(t *testing.T) {
	ctx := context.Background()
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_define", "work_transition", "product_read"})
	seedCurrentWorkflowDomainFixture(t, s)
	env := mutationEnvelope(grant, mustScopeVersion(t, s))
	peer := captureCompositionWork(t, ctx, s, service, env, "Peer", "task", "", "overlap-peer")
	source := captureCompositionWork(t, ctx, s, service, env, "Source", "task", "", "overlap-source")
	denied := captureCompositionWork(t, ctx, s, service, env, "Denied", "task", "", "overlap-denied-third")
	for _, id := range []string{peer, source, denied} {
		compositionAction(t, ctx, s, service, env, id, "record_intake", map[string]any{"outcome": "proceed"})
		compositionAction(t, ctx, s, service, env, id, "pick_type", map[string]any{"type": "change", "reason": "Fixture"})
		compositionAction(t, ctx, s, service, env, id, "record_clarify", map[string]any{"resolved_questions": []string{}, "note": "No questions."})
	}
	compositionRecordPlan(t, ctx, s, service, env, peer)
	input, err := json.Marshal(map[string]any{
		"work_id": source, "expected_version": agentCompositionWorkVersion(t, s, source),
		"action_id": "record_plan", "fields": agentPlanFields(), "idempotency_key": "overlap-source-plan",
	})
	if err != nil {
		t.Fatal(err)
	}
	response, err := Dispatch(ctx, s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: input}, env)
	if err != nil || response.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("record plan: response=%+v err=%v", response, err)
	}
	found := false
	for _, warning := range response.Warnings {
		if warning.Kind == "planned_path_overlap" && warning.SourceID == peer && warning.Details["path"] == "file:one" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing overlap warning for %s file:one: %+v", peer, response.Warnings)
	}
	replay, err := Dispatch(ctx, s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: input}, env)
	if err != nil || replay.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("replay: response=%+v err=%v", replay, err)
	}
	for _, warning := range replay.Warnings {
		if warning.Kind == "planned_path_overlap" || warning.Kind == "planned_path_overlap_incomplete" {
			t.Fatalf("replay included transient warning: %+v", warning)
		}
	}
	err = service.UpdateTrustedClientPolicy(ctx, grant.ClientRef, TrustedClientPolicy{
		PrincipalRef: grant.PrincipalRef, Capabilities: []agentcontract.Capability{"work_define", "work_transition"},
		ProductScope: []string{"product-1"}, ProjectScope: []string{"project-1"}, AgentScope: []string{grant.AgentRef},
	})
	if err != nil {
		t.Fatal(err)
	}
	input, err = json.Marshal(map[string]any{
		"work_id": denied, "expected_version": agentCompositionWorkVersion(t, s, denied),
		"action_id": "record_plan", "fields": agentPlanFields(), "idempotency_key": "overlap-denied-plan",
	})
	if err != nil {
		t.Fatal(err)
	}
	response, err = Dispatch(ctx, s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: input}, env)
	if err != nil || response.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("read-denied plan: response=%+v err=%v", response, err)
	}
	for _, warning := range response.Warnings {
		if warning.Kind == "planned_path_overlap" || warning.Kind == "planned_path_overlap_incomplete" {
			t.Fatalf("read-denied plan disclosed diagnostic: %+v", warning)
		}
	}
}

func overlapReadyWork(t *testing.T, s *store.Store, service *Service, env CallEnvelope, key string) string {
	t.Helper()
	ctx := context.Background()
	id := captureCompositionWork(t, ctx, s, service, env, key, "task", "", key)
	compositionAction(t, ctx, s, service, env, id, "record_intake", map[string]any{"outcome": "proceed"})
	compositionAction(t, ctx, s, service, env, id, "pick_type", map[string]any{"type": "change", "reason": "Fixture"})
	compositionAction(t, ctx, s, service, env, id, "record_clarify", map[string]any{"resolved_questions": []string{}, "note": "No questions."})
	return id
}

func overlapSavePlan(t *testing.T, s *store.Store, service *Service, env CallEnvelope, id, key string, touches []map[string]any) agentcontract.Envelope {
	t.Helper()
	fields := agentPlanFields()
	fields["touches"] = touches
	input := retryJSON(map[string]any{
		"work_id": id, "expected_version": agentCompositionWorkVersion(t, s, id),
		"action_id": "record_plan", "fields": fields, "idempotency_key": key,
	})
	response, err := Dispatch(context.Background(), s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: input}, env)
	if err != nil || response.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("record plan: response=%+v err=%v", response, err)
	}
	return response
}

func TestRecordPlanOverlapFiltersRoles(t *testing.T) {
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_define", "work_transition", "product_read"})
	seedCurrentWorkflowDomainFixture(t, s)
	env := mutationEnvelope(grant, mustScopeVersion(t, s))
	peer := overlapReadyWork(t, s, service, env, "roles-peer")
	source := overlapReadyWork(t, s, service, env, "roles-source")
	overlapSavePlan(t, s, service, env, peer, "roles-peer-plan", []map[string]any{
		{"path": "file:shared", "role": "change"},
		{"path": "file:peer-reader", "role": "reader"},
		{"path": "file:source-reader", "role": "change"},
	})
	response := overlapSavePlan(t, s, service, env, source, "roles-source-plan", []map[string]any{
		{"path": "file:shared", "role": "change"},
		{"path": "file:peer-reader", "role": "change"},
		{"path": "file:source-reader", "role": "reader"},
	})
	count := 0
	for _, warning := range response.Warnings {
		if warning.Kind == "planned_path_overlap" {
			count++
			if warning.SourceID != peer || warning.Details["path"] != "file:shared" {
				t.Fatalf("unexpected overlap: %+v", warning)
			}
		}
	}
	if count != 1 {
		t.Fatalf("got %d overlap warnings, want one: %+v", count, response.Warnings)
	}
}

func TestRecordPlanOverlapResultCapAndOrder(t *testing.T) {
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_define", "work_transition", "product_read"})
	seedCurrentWorkflowDomainFixture(t, s)
	env := mutationEnvelope(grant, mustScopeVersion(t, s))
	peer := overlapReadyWork(t, s, service, env, "cap-peer")
	source := overlapReadyWork(t, s, service, env, "cap-source")
	var touches []map[string]any
	for i := 14; i >= 1; i-- {
		touches = append(touches, map[string]any{"path": fmt.Sprintf("file:%02d", i), "role": "change"})
	}
	overlapSavePlan(t, s, service, env, peer, "cap-peer-plan", touches)
	response := overlapSavePlan(t, s, service, env, source, "cap-source-plan", touches)
	count, incomplete := 0, false
	for _, warning := range response.Warnings {
		switch warning.Kind {
		case "planned_path_overlap":
			count++
			if warning.SourceID != peer || warning.Details["path"] != fmt.Sprintf("file:%02d", count) {
				t.Fatalf("overlap %d out of order: %+v", count, warning)
			}
		case "planned_path_overlap_incomplete":
			incomplete = true
		}
	}
	if count != 13 || !incomplete {
		t.Fatalf("got %d overlaps, incomplete=%v: %+v", count, incomplete, response.Warnings)
	}
}

func TestRecordPlanOverlapSkipsLegacyPeer(t *testing.T) {
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_define", "work_transition", "product_read"})
	seedCurrentWorkflowDomainFixture(t, s)
	env := mutationEnvelope(grant, mustScopeVersion(t, s))
	legacy := overlapReadyWork(t, s, service, env, "legacy-peer")
	valid := overlapReadyWork(t, s, service, env, "valid-peer")
	source := overlapReadyWork(t, s, service, env, "legacy-source")
	compositionRecordPlan(t, context.Background(), s, service, env, legacy)
	compositionRecordPlan(t, context.Background(), s, service, env, valid)
	execPopulationStatement(t, s, `UPDATE workflow_plan_records SET event_ref='legacy-without-receipt' WHERE work_id=?`, legacy)
	response := overlapSavePlan(t, s, service, env, source, "legacy-source-plan", []map[string]any{{"path": "file:one", "role": "change"}})
	count, incomplete := 0, false
	for _, warning := range response.Warnings {
		switch warning.Kind {
		case "planned_path_overlap":
			count++
			if warning.SourceID != valid || warning.Details["path"] != "file:one" {
				t.Fatalf("unexpected overlap: %+v", warning)
			}
		case "planned_path_overlap_incomplete":
			incomplete = true
		}
	}
	if count != 1 || !incomplete {
		t.Fatalf("got %d overlaps, incomplete=%v: %+v", count, incomplete, response.Warnings)
	}
}

func TestRecordPlanOverlapSkipsMalformedPeer(t *testing.T) {
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_define", "work_transition", "product_read"})
	seedCurrentWorkflowDomainFixture(t, s)
	env := mutationEnvelope(grant, mustScopeVersion(t, s))
	malformed := overlapReadyWork(t, s, service, env, "malformed-peer")
	valid := overlapReadyWork(t, s, service, env, "malformed-valid-peer")
	source := overlapReadyWork(t, s, service, env, "malformed-source")
	compositionRecordPlan(t, context.Background(), s, service, env, malformed)
	compositionRecordPlan(t, context.Background(), s, service, env, valid)
	execPopulationStatement(t, s, `UPDATE workflow_plan_records SET payload=json_set(payload,'$.touches','invalid') WHERE work_id=?`, malformed)
	response := overlapSavePlan(t, s, service, env, source, "malformed-source-plan", []map[string]any{{"path": "file:one", "role": "change"}})
	count, incomplete := 0, false
	for _, warning := range response.Warnings {
		switch warning.Kind {
		case "planned_path_overlap":
			count++
			if warning.SourceID != valid || warning.Details["path"] != "file:one" {
				t.Fatalf("unexpected overlap: %+v", warning)
			}
		case "planned_path_overlap_incomplete":
			incomplete = true
		}
	}
	if count != 1 || !incomplete {
		t.Fatalf("got %d overlaps, incomplete=%v: %+v", count, incomplete, response.Warnings)
	}
}

func TestRecordPlanOverlapRevisionUsesLatestPlans(t *testing.T) {
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_define", "work_transition", "product_read"})
	seedCurrentWorkflowDomainFixture(t, s)
	env := mutationEnvelope(grant, mustScopeVersion(t, s))
	peer := overlapReadyWork(t, s, service, env, "revision-peer")
	source := overlapReadyWork(t, s, service, env, "revision-source")
	overlapSavePlan(t, s, service, env, peer, "revision-peer-initial", []map[string]any{{"path": "file:old", "role": "change"}})
	overlapSavePlan(t, s, service, env, source, "revision-source-initial", []map[string]any{{"path": "file:initial", "role": "change"}})

	revise := func(id, key string, touches []map[string]any) agentcontract.Envelope {
		t.Helper()
		fields := agentPlanFields()
		fields["reason"] = "Plan scope changed."
		fields["touches"] = touches
		input := retryJSON(map[string]any{
			"work_id": id, "expected_version": agentCompositionWorkVersion(t, s, id),
			"action_id": "record_plan", "fields": fields, "idempotency_key": key,
		})
		response, err := Dispatch(context.Background(), s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: input}, env)
		if err != nil || response.Outcome != agentcontract.OutcomeOK {
			t.Fatalf("revise plan: response=%+v err=%v", response, err)
		}
		return response
	}
	revise(peer, "revision-peer-updated", []map[string]any{{"path": "file:new", "role": "change"}})
	response := revise(source, "revision-source-updated", []map[string]any{
		{"path": "file:old", "role": "change"},
		{"path": "file:new", "role": "change"},
	})
	count := 0
	for _, warning := range response.Warnings {
		if warning.Kind == "planned_path_overlap" {
			count++
			if warning.SourceID != peer || warning.Details["path"] != "file:new" {
				t.Fatalf("unexpected overlap after revision: %+v", warning)
			}
		}
	}
	if count != 1 {
		t.Fatalf("got %d overlaps after revision, want one: %+v", count, response.Warnings)
	}
}

func TestRecordPlanOverlapExcludesReplacedMembership(t *testing.T) {
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_define", "work_transition", "work_relate", "product_read"})
	seedCurrentWorkflowDomainFixture(t, s)
	env := mutationEnvelope(grant, mustScopeVersion(t, s))
	moved := overlapReadyWork(t, s, service, env, "membership-replaced-peer")
	valid := overlapReadyWork(t, s, service, env, "membership-valid-peer")
	source := overlapReadyWork(t, s, service, env, "membership-source")
	compositionRecordPlan(t, context.Background(), s, service, env, moved)
	compositionRecordPlan(t, context.Background(), s, service, env, valid)
	input := retryJSON(map[string]any{
		"work_id": moved, "expected_version": agentCompositionWorkVersion(t, s, moved),
		"memberships": []map[string]any{{"project_id": "project-1", "role": "primary"}},
		"idempotency_key": "membership-replaced-after-plan",
	})
	replaced, err := Dispatch(context.Background(), s, service, InvokeRequest{Tool: "concord_work_relate", Operation: "set_memberships", Input: input}, env)
	if err != nil || replaced.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("replace memberships: response=%+v err=%v", replaced, err)
	}
	response := overlapSavePlan(t, s, service, env, source, "membership-source-plan", []map[string]any{{"path": "file:one", "role": "change"}})
	count := 0
	for _, warning := range response.Warnings {
		if warning.Kind == "planned_path_overlap" {
			count++
			if warning.SourceID != valid || warning.Details["path"] != "file:one" {
				t.Fatalf("unexpected overlap after membership replacement: %+v", warning)
			}
		}
	}
	if count != 1 {
		t.Fatalf("got %d overlaps after membership replacement, want one: %+v", count, response.Warnings)
	}
}

func TestRecordPlanOverlapOrdersEqualPathsByWorkID(t *testing.T) {
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_define", "work_transition", "product_read"})
	seedCurrentWorkflowDomainFixture(t, s)
	env := mutationEnvelope(grant, mustScopeVersion(t, s))
	first := overlapReadyWork(t, s, service, env, "ordering-first-peer")
	second := overlapReadyWork(t, s, service, env, "ordering-second-peer")
	source := overlapReadyWork(t, s, service, env, "ordering-source")
	compositionRecordPlan(t, context.Background(), s, service, env, second)
	compositionRecordPlan(t, context.Background(), s, service, env, first)
	response := overlapSavePlan(t, s, service, env, source, "ordering-source-plan", []map[string]any{{"path": "file:one", "role": "change"}})
	want := []string{first, second}
	sort.Strings(want)
	var got []string
	for _, warning := range response.Warnings {
		if warning.Kind == "planned_path_overlap" {
			if warning.Details["path"] != "file:one" {
				t.Fatalf("unexpected path: %+v", warning)
			}
			got = append(got, warning.SourceID)
		}
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("overlap work IDs = %v, want %v", got, want)
	}
}
