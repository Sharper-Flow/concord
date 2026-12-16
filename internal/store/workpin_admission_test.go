package store

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"
)

func TestWorkPinIntentsMatchPlanFrontiers(t *testing.T) {
	checked := 0
	for _, planType := range WorkflowStepPlanTypes {
		for _, step := range currentWorkflowPlanFixture(t, planType).Steps {
			t.Run(string(planType)+"/"+step.ID, func(t *testing.T) {
				s := openTemp(t)
				const workID = "pin-admission"
				seedWorkWithUrgency(t, s, workID, "standard", 10)
				actor := WorkflowActor{PrincipalRef: "principal/pin", ClientRef: "client/pin", AgentRef: "agent/pin", SessionRef: "session/pin", ActorClass: ActorAgent}
				if err := s.Transact(context.Background(), func(tx *Transaction) error {
					return InitializeWorkflowTx(context.Background(), tx, WorkflowInitializationRequest{WorkID: workID, Actor: actor, Now: time.Unix(1, 0).UTC()})
				}); err != nil {
					t.Fatal(err)
				}
				seedWorkflowPlanFrontier(t, s, workID, planType, step.ID)
				pin, err := ReadWorkPin(t.Context(), s, workID)
				if err != nil {
					t.Fatal(err)
				}
				plan, err := readWorkflowPlanTx(t.Context(), s.db, workID)
				if err != nil || plan == nil || pin.Step != step.ID || pin.WorkflowType != string(planType) {
					t.Fatalf("pin=%+v plan=%+v err=%v", pin, plan, err)
				}
				frontier := WorkflowStepPlanFrontier(*plan)
				ids := make([]string, 0, len(frontier))
				for _, candidate := range frontier {
					ids = append(ids, candidate.ID)
				}
				want := []string{step.ID}
				if step.ID == "review" && stepIDExists(plan.Steps, "implement") {
					want = []string{"implement", "review"}
				}
				if !slices.Equal(ids, want) {
					t.Fatalf("frontier = %v, want %v", ids, want)
				}
				assertWorkPinReplacementAdmission(t, s, workID, pin, plan)
				for _, intent := range pin.NextValidIntents {
					if intent.Tool != "concord_work_transition" || intent.Operation != "workflow_action" || intent.ExpectedVersion != pin.Version {
						t.Errorf("intent does not name an action at its pin version: %+v", intent)
					}
					checked++
				}
			})
		}
	}
	if checked == 0 {
		t.Fatal("no emitted intent was checked")
	}
}

func assertWorkPinReplacementAdmission(t *testing.T, s *Store, workID string, pin WorkPin, plan *WorkflowStepPlan) {
	t.Helper()
	tx, err := s.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, intent := range pin.NextValidIntents {
		if intent.ActionID == "record_review" {
			admitted := false
			for _, step := range plan.Steps {
				if workflowPlanStepAttemptAdmissionTx(t.Context(), tx, workID, plan, step.ID, "record_review") == nil {
					admitted = true
					break
				}
			}
			if !admitted {
				t.Error("advertised record_review refused on every plan step")
			}
			continue
		}
		if intent.ActionID == "insert_step" || intent.ActionID == "pick_type" || (intent.ActionID == "complete" && WorkflowStepPlanComplete(*plan)) || (!workflowRecordAction(intent.ActionID) && slices.ContainsFunc(WorkflowStepPlanFrontier(*plan), func(step WorkflowPlanStep) bool {
			return workflowPlanAllowsAction(plan, step.ID, intent.ActionID)
		})) {
			continue
		}
		step := workflowPlanFrontierActionOwner(plan, intent.ActionID)
		if step == "" {
			step = pin.Step
		}
		rawStep, err := json.Marshal(step)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := workflowPlanFrontierAdmissionTx(t.Context(), tx, workID, intent.ActionID, step, plan, map[string]json.RawMessage{"step_id": rawStep}); err != nil {
			t.Errorf("advertised action %s refused by admission: %v", intent.ActionID, err)
		}
	}
}
