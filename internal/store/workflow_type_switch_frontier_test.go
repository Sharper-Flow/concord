package store

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestWorkflowTypeSwitchFrontierTypedActions(t *testing.T) {
	for _, action := range []string{"record_removal_scope", "complete_step"} {
		t.Run(action, func(t *testing.T) {
			s := openTemp(t)
			defer s.Close()
			const work = "switch-frontier"
			seedWork(t, s, work)
			seedWorkflowLaw(t, s)
			owner := stepFixtureActor()
			if err := s.Transact(t.Context(), func(tx *Transaction) error {
				return InitializeWorkflowTx(t.Context(), tx, WorkflowInitializationRequest{WorkID: work, Actor: owner, Now: time.Unix(1, 0).UTC()})
			}); err != nil {
				t.Fatal(err)
			}
			seedWorkflowPlanFrontier(t, s, work, WorkflowStepPlanChange, "clarify")
			seq := 0
			act := func(id string, fields map[string]any) error {
				seq++
				_, err := applyTestAction(t, s, work, readWorkVersion(t, s, work), id, fmt.Sprintf("switch-op-%d", seq), fields, owner)
				return err
			}
			for _, step := range []struct {
				id     string
				fields map[string]any
			}{
				{"record_clarify", map[string]any{"resolved_questions": []string{}, "note": "No questions remain."}},
				{"pick_type", map[string]any{"type": "removal", "reason": "The work is a removal."}},
			} {
				if err := act(step.id, step.fields); err != nil {
					t.Fatalf("%s: %v", step.id, err)
				}
			}
			before, err := readWorkflowPlanTx(t.Context(), s.db, work)
			if err != nil {
				t.Fatal(err)
			}
			pin, err := ReadWorkPin(t.Context(), s, work)
			if err != nil {
				t.Fatal(err)
			}
			advertised := map[string]bool{}
			for _, intent := range pin.NextValidIntents {
				advertised[intent.ActionID] = true
			}
			if !advertised[action] {
				t.Fatalf("pin does not advertise %s", action)
			}
			if advertised["record_delivery"] {
				t.Fatal("pin advertises an action no frontier step admits")
			}
			if err := act("complete_step", map[string]any{"step_id": "implement", "note": "Not yet."}); err == nil {
				t.Fatal("non-frontier step accepted")
			}
			var oldDocument map[string]any
			if err := json.Unmarshal([]byte(testWorkflowPlanDocument), &oldDocument); err != nil {
				t.Fatal(err)
			}
			if err := act("record_plan", oldDocument); err == nil {
				t.Fatal("retained step admitted a document not declared by the current type")
			}
			if action == "record_removal_scope" {
				err = act(action, map[string]any{"removed": []string{"file:one"}, "retiring_clauses": []string{}, "note": "Retire this."})
			} else {
				err = act(action, map[string]any{"step_id": "plan", "note": "Retained step complete."})
			}
			if err != nil {
				t.Fatalf("%s on switched frontier: %v", action, err)
			}
			if action == "record_removal_scope" {
				var count int
				if err := s.db.QueryRowContext(t.Context(), `SELECT count(*) FROM workflow_removal_scopes WHERE work_id=?`, work).Scan(&count); err != nil || count != 1 {
					t.Fatalf("removal scope count=%d err=%v", count, err)
				}
			}
			after, err := readWorkflowPlanTx(t.Context(), s.db, work)
			if err != nil {
				t.Fatal(err)
			}
			for _, prior := range before.Steps {
				got, ok := stepByID(after.Steps, prior.ID)
				if !ok || !reflect.DeepEqual(got.After, prior.After) {
					t.Fatalf("lost step or edges: %s", prior.ID)
				}
				if prior.ID != "plan" && !reflect.DeepEqual(got.Attempts, prior.Attempts) {
					t.Fatalf("changed prior attempts: %s", prior.ID)
				}
				if prior.ID == "plan" && action == "complete_step" && len(got.Attempts) != len(prior.Attempts)+1 {
					t.Fatal("missing retained step attempt")
				}
			}
		})
	}
}

func TestWorkflowTypeSwitchRecordsFirstPlan(t *testing.T) {
	s := openTemp(t)
	defer s.Close()
	const work = "switch-first-plan"
	seedWork(t, s, work)
	seedWorkflowLaw(t, s)
	owner := stepFixtureActor()
	if err := s.Transact(t.Context(), func(tx *Transaction) error {
		return InitializeWorkflowTx(t.Context(), tx, WorkflowInitializationRequest{WorkID: work, Actor: owner, Now: time.Unix(1, 0).UTC()})
	}); err != nil {
		t.Fatal(err)
	}
	seedWorkflowPlanFrontier(t, s, work, WorkflowStepPlanFix, "plan")
	seq := 0
	act := func(id string, fields map[string]any) error {
		seq++
		_, err := applyTestAction(t, s, work, readWorkVersion(t, s, work), id, fmt.Sprintf("first-plan-%d", seq), fields, owner)
		return err
	}
	var document map[string]any
	if err := json.Unmarshal([]byte(testWorkflowPlanDocument), &document); err != nil {
		t.Fatal(err)
	}
	if err := act("pick_type", map[string]any{"type": "research", "reason": "Investigate first."}); err != nil {
		t.Fatal(err)
	}
	if err := act("record_plan", document); err == nil {
		t.Fatal("research admitted plan document")
	}
	if err := act("complete_step", map[string]any{"step_id": "plan", "note": "Retained plan complete."}); err != nil {
		t.Fatal(err)
	}
	if err := act("pick_type", map[string]any{"type": "fix", "reason": "Implement fix."}); err != nil {
		t.Fatal(err)
	}
	before, err := readWorkflowPlanTx(t.Context(), s.db, work)
	if err != nil {
		t.Fatal(err)
	}
	pin, err := ReadWorkPin(t.Context(), s, work)
	if err != nil || !workPinContainsAction(pin.NextValidIntents, "record_plan") {
		t.Fatalf("first plan not advertised: %+v, %v", pin, err)
	}
	for _, intent := range pin.NextValidIntents {
		if intent.ActionID == "record_plan" && slices.Contains(intent.RequiredFields, "reason") {
			t.Fatal("first plan incorrectly requires a reason")
		}
	}
	if err := act("record_plan", document); err != nil {
		t.Fatalf("first record_plan after type switch: %v", err)
	}
	after, err := readWorkflowPlanTx(t.Context(), s.db, work)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("record_plan changed step plan: %v", err)
	}
	documents, err := ReadWorkflowDocuments(t.Context(), s, work)
	if err != nil || documents.Documents.Plan == nil {
		t.Fatalf("plan document missing: %+v, %v", documents, err)
	}
	var stored map[string]any
	if err := json.Unmarshal([]byte(documents.Documents.Plan.Document), &stored); err != nil || !reflect.DeepEqual(stored, document) {
		t.Fatalf("plan document = %v, err = %v", stored, err)
	}
	actorRef, err := WorkflowActorRef(owner)
	if err != nil {
		t.Fatal(err)
	}
	var recordedActor string
	if err := s.db.QueryRowContext(t.Context(), `SELECT actor FROM workflow_plan_records WHERE work_id=?`, work).Scan(&recordedActor); err != nil || recordedActor != actorRef {
		t.Fatalf("recorded actor = %q, want %q: %v", recordedActor, actorRef, err)
	}
	pin, err = ReadWorkPin(t.Context(), s, work)
	if err != nil || !workPinContainsAction(pin.NextValidIntents, "record_plan") {
		t.Fatalf("plan revision not advertised: %+v, %v", pin, err)
	}
	for _, intent := range pin.NextValidIntents {
		if intent.ActionID == "record_plan" && !slices.Contains(intent.RequiredFields, "reason") {
			t.Fatal("plan revision did not advertise required reason")
		}
	}
	if err := act("record_plan", document); err == nil || !strings.Contains(err.Error(), "plan revision requires a reason") {
		t.Fatalf("revision without reason: %v", err)
	}
	document["reason"] = "New evidence."
	if err := act("record_plan", document); err != nil {
		t.Fatalf("revision with reason: %v", err)
	}
}
