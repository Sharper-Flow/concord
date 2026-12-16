package store

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestWorkPinTerminalDeliveryAdmission(t *testing.T) {
	for _, variant := range []string{"plan", "migrated", "missing_delivery"} {
		t.Run(variant, func(t *testing.T) {
			work := "terminal-delivery-pin-" + variant
			f := qCurrentAcceptanceWithDelivery(t, work, "file:internal/store/output.go")
			s := f.store
			ctx, err := s.EstablishKnowledgeSourceSetProof(t.Context(), work)
			if err != nil {
				t.Fatal(err)
			}
			if err := f.run(ctx, "confirm_premise", "confirm", readWorkVersion(t, s, work), nil, nil); err != nil {
				t.Fatal(err)
			}
			completeWorkflowPlanFixture(t, s, work)
			if err := f.run(ctx, "complete", "complete", readWorkVersion(t, s, work), json.RawMessage(`{"impact_verdict":"non-breaking"}`), nil); err != nil {
				t.Fatal(err)
			}
			if variant != "plan" {
				if _, err := s.db.ExecContext(ctx, `INSERT INTO write_guard VALUES(1); UPDATE workflow_instances SET workflow_type=NULL, step_plan=NULL WHERE work_id=?; DELETE FROM write_guard`, work); err != nil {
					t.Fatal(err)
				}
			}
			if variant == "missing_delivery" {
				if _, err := s.db.ExecContext(ctx, `INSERT INTO write_guard VALUES(1); DELETE FROM workflow_delivery_state WHERE work_id=?; DELETE FROM write_guard`, work); err != nil {
					t.Fatal(err)
				}
			}
			pin, err := ReadWorkPin(ctx, s, work)
			if err != nil {
				t.Fatal(err)
			}
			if variant == "missing_delivery" {
				if len(pin.NextValidIntents) != 0 {
					t.Fatalf("intents without retained delivery: %+v", pin.NextValidIntents)
				}
				return
			}
			if len(pin.NextValidIntents) != 1 {
				t.Fatalf("intents = %+v, want record_delivery", pin.NextValidIntents)
			}
			intent := pin.NextValidIntents[0]
			if intent.ActionID != "record_delivery" || intent.ExpectedVersion != pin.Version || !reflect.DeepEqual(intent.RequiredFields, []string{"delivery_artifact", "delivery_state"}) {
				t.Fatalf("unexpected delivery intent: %+v, pin version %d", intent, pin.Version)
			}
			_, err = WorkflowActionDefinitionFor(ctx, s, WorkflowActionPreflightRequest{
				WorkID: work, ExpectedVersion: intent.ExpectedVersion, ActionID: intent.ActionID,
				Payload: json.RawMessage(`{"delivery_artifact":"artifact:replacement","delivery_state":"asserted"}`), Actor: f.owner,
			})
			if err != nil {
				t.Fatalf("advertised intent is not admitted: %v", err)
			}
		})
	}
}
