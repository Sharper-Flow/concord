package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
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
		"memberships":     []map[string]any{{"project_id": "project-1", "role": "primary"}},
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

// overlapWarnings returns the overlap pairs as "work|path" in envelope order
// and whether the incomplete-scan warning is present.
func overlapWarnings(response agentcontract.Envelope) ([]string, bool) {
	var pairs []string
	incomplete := false
	for _, warning := range response.Warnings {
		switch warning.Kind {
		case "planned_path_overlap":
			pairs = append(pairs, fmt.Sprintf("%s|%v", warning.SourceID, warning.Details["path"]))
		case "planned_path_overlap_incomplete":
			incomplete = true
		}
	}
	return pairs, incomplete
}

func overlapRevisePlan(t *testing.T, s *store.Store, service *Service, env CallEnvelope, id, key string, touches []map[string]any) agentcontract.Envelope {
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

// cloneOverlapPeers copies template's work item, single Project-1 membership,
// workflow instance, retained plan and plan receipt into count peers named by
// idFormat, each planning one change path named by pathFormat. A peer
// population of scan-cap size through 100 full plan sequences would dominate
// the test; the clones carry the same rows those sequences retain.
func cloneOverlapPeers(t *testing.T, s *store.Store, template string, count int, idFormat, pathFormat string) {
	t.Helper()
	var base int64
	if err := s.DatabaseForTesting().QueryRow(`SELECT last FROM store_sequences WHERE name='effect'`).Scan(&base); err != nil {
		t.Fatal(err)
	}
	const series = `WITH RECURSIVE n(i) AS (SELECT 0 UNION ALL SELECT i+1 FROM n WHERE i+1<?1) `
	execPopulationStatement(t, s, series+`INSERT INTO work_items(id,kind,title,lifecycle,version,created_at,updated_at)
SELECT printf(?2,i),kind,title,lifecycle,version,created_at,updated_at FROM n, work_items WHERE id=?3`, count, idFormat, template)
	execPopulationStatement(t, s, series+`INSERT INTO work_projects(work_id,project_id,role)
SELECT printf(?2,i),'project-1','primary' FROM n`, count, idFormat)
	execPopulationStatement(t, s, series+`INSERT INTO workflow_instances(work_id,workflow_type,step_plan,instance_state,started_at)
SELECT printf(?2,i),workflow_type,step_plan,instance_state,started_at FROM n, workflow_instances WHERE work_id=?3`, count, idFormat, template)
	execPopulationStatement(t, s, series+`INSERT INTO workflow_plan_records(work_id,work_version,payload,recorded_at,actor,event_ref)
SELECT printf(?2,i),work_version,json_set(payload,'$.touches',json_array(json_object('path',printf(?4,i),'role','change'))),recorded_at,actor,printf(?2,i)||':semantic'
FROM n, workflow_plan_records WHERE work_id=?3`, count, idFormat, template, pathFormat)
	execPopulationStatement(t, s, series+`INSERT INTO effect_receipts(event_id,effect_seq,kind,subject_type,subject_id,actor,payload_version)
SELECT printf(?2,i)||':semantic',?4+1+i,r.kind,r.subject_type,printf(?2,i),r.actor,r.payload_version
FROM n, workflow_plan_records p JOIN effect_receipts r ON r.event_id=p.event_ref WHERE p.work_id=?3`, count, idFormat, template, base)
	execPopulationStatement(t, s, `UPDATE store_sequences SET last=? WHERE name='effect'`, base+int64(count))
}

func TestRecordPlanOverlapScanCapFollowsWorkIDOrder(t *testing.T) {
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_define", "work_transition", "product_read"})
	seedCurrentWorkflowDomainFixture(t, s)
	env := mutationEnvelope(grant, mustScopeVersion(t, s))
	peer := overlapReadyWork(t, s, service, env, "scan-peer")
	source := overlapReadyWork(t, s, service, env, "scan-source")
	shared := []map[string]any{{"path": "file:shared", "role": "change"}}
	overlapSavePlan(t, s, service, env, peer, "scan-peer-plan", shared)
	// Captured IDs are work-<hex>, so every clone sorts after the peer.
	cloneOverlapPeers(t, s, peer, 99, "work-zzzz-cap-%03d", "file:clone-%03d")
	pairs, incomplete := overlapWarnings(overlapSavePlan(t, s, service, env, source, "scan-source-at-cap", shared))
	if len(pairs) != 1 || pairs[0] != peer+"|file:shared" || incomplete {
		t.Fatalf("at 100 candidates: pairs=%v incomplete=%v", pairs, incomplete)
	}
	// The 101st candidate in work ID order shares the path but lies past the cap.
	cloneOverlapPeers(t, s, peer, 1, "work-zzzz-cap-last", "file:shared")
	pairs, incomplete = overlapWarnings(overlapRevisePlan(t, s, service, env, source, "scan-source-over-cap", shared))
	if len(pairs) != 1 || pairs[0] != peer+"|file:shared" || !incomplete {
		t.Fatalf("at 101 candidates: pairs=%v incomplete=%v", pairs, incomplete)
	}
}

func overlapCaptureWork(t *testing.T, s *store.Store, service *Service, env CallEnvelope, key string, issue int, projects []string) string {
	t.Helper()
	input := retryJSON(map[string]any{
		"title": key, "kind": "task", "project_ids": projects,
		"human_key": "ZZ-" + strconv.Itoa(issue), "remote_issue_uuid": "fixture-" + key,
		"url": "https://linear.app/example/issue/ZZ", "idempotency_key": key,
	})
	response, err := Dispatch(context.Background(), s, service, InvokeRequest{Tool: "concord_work_define", Operation: "capture", Input: input}, env)
	if err != nil || response.Outcome != agentcontract.OutcomeOK || response.ChangedRefs == nil {
		t.Fatalf("capture %s: error=%+v err=%v", key, response.Error, err)
	}
	id := (*response.ChangedRefs)[0].ID
	ctx := context.Background()
	compositionAction(t, ctx, s, service, env, id, "record_intake", map[string]any{"outcome": "proceed"})
	compositionAction(t, ctx, s, service, env, id, "pick_type", map[string]any{"type": "change", "reason": "Fixture"})
	compositionAction(t, ctx, s, service, env, id, "record_clarify", map[string]any{"resolved_questions": []string{}, "note": "No questions."})
	compositionRecordPlan(t, ctx, s, service, env, id)
	return id
}

func TestRecordPlanOverlapExcludesOtherProjectsAndTerminalPeers(t *testing.T) {
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_define", "work_transition", "product_read"})
	seedCurrentWorkflowDomainFixture(t, s)
	execPopulationStatement(t, s, `INSERT INTO projects(id,display_name,version,created_at,updated_at) VALUES('project-2','Second project',1,'now','now')`)
	execPopulationStatement(t, s, `INSERT INTO product_projects(product_id,project_id,role) VALUES('product-1','project-2','secondary')`)
	env := mutationEnvelope(grant, mustScopeVersion(t, s))
	valid := overlapCaptureWork(t, s, service, env, "scope-valid-peer", 8101, []string{"project-1"})
	multi := overlapCaptureWork(t, s, service, env, "scope-multi-project-peer", 8102, []string{"project-1", "project-2"})
	other := overlapCaptureWork(t, s, service, env, "scope-other-project-peer", 8103, []string{"project-1"})
	// A same-Product peer whose single membership is another Project, with
	// no membership receipt after its plan: only the Project filter excludes it.
	execPopulationStatement(t, s, `UPDATE work_projects SET project_id='project-2' WHERE work_id=?`, other)
	terminal := overlapCaptureWork(t, s, service, env, "scope-cancelled-peer", 8104, []string{"project-1"})
	cancel := retryJSON(map[string]any{"work_id": terminal, "expected_version": agentCompositionWorkVersion(t, s, terminal), "target": "cancelled", "reason": "Superseded fixture", "idempotency_key": "scope-cancel-peer"})
	if out, err := Dispatch(context.Background(), s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "lifecycle", Input: cancel}, env); err != nil || out.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("cancel peer: response=%+v err=%v", out, err)
	}
	source := overlapReadyWork(t, s, service, env, "scope-source")
	pairs, incomplete := overlapWarnings(overlapSavePlan(t, s, service, env, source, "scope-source-plan", []map[string]any{{"path": "file:one", "role": "change"}}))
	if len(pairs) != 1 || pairs[0] != valid+"|file:one" || incomplete {
		t.Fatalf("pairs=%v incomplete=%v; want only %s (excluded multi=%s other=%s terminal=%s)", pairs, incomplete, valid, multi, other, terminal)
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
