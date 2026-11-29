package store

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func assertWorkflowProgress(t *testing.T, s *Store, id string) WorkPin {
	t.Helper()
	pin, err := ReadWorkPin(t.Context(), s, id)
	if err != nil {
		t.Fatal(err)
	}
	if isTerminalLifecycle(pin.Lifecycle) {
		return pin
	}
	for _, intent := range pin.NextValidIntents {
		if intent.ActionID != "insert_step" && (intent.ActionID != "pick_type" || pin.WorkflowType == "") {
			return pin
		}
	}
	t.Fatalf("nonterminal pin has no progress intent: %+v", pin)
	return pin
}

func TestIntakeCancellationProgress(t *testing.T) {
	for _, outcome := range []string{"decline", "split_or_merge"} {
		t.Run(outcome, func(t *testing.T) {
			id := "progress-" + outcome
			s, version := seedBootstrapCapturedWork(t, id)
			pin := assertWorkflowProgress(t, s, id)
			if !workPinContainsAction(pin.NextValidIntents, "record_intake") {
				t.Fatal("record_intake not advertised")
			}
			request := alreadyHandledRequest(id, version, false)
			request.Payload = mustJSONValue(map[string]any{"outcome": outcome})
			if err := s.Transact(t.Context(), func(tx *Transaction) error {
				_, err := ApplyWorkflowActionTx(t.Context(), tx, request)
				return err
			}); err != nil {
				t.Fatalf("record_intake: %v", err)
			}
			pin = assertWorkflowProgress(t, s, id)
			if len(pin.NextValidIntents) != 1 {
				t.Fatalf("expected cancellation intent, got %+v", pin.NextValidIntents)
			}
			intent := pin.NextValidIntents[0]
			if intent.Tool != "concord_work_transition" || intent.Operation != "lifecycle" || intent.ReasonCode != "intake_cancellation" || intent.ActionID != "" || intent.ExpectedVersion != pin.Version || len(intent.RequiredFields) != 2 || intent.RequiredFields[0] != "target" || intent.RequiredFields[1] != "reason" {
				t.Fatalf("unexpected cancellation intent: %+v", intent)
			}
			raw, err := json.Marshal(intent)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]any
			if err := json.Unmarshal(raw, &fields); err != nil {
				t.Fatal(err)
			}
			if _, ok := fields["action_id"]; ok {
				t.Fatalf("lifecycle intent carries action_id: %s", raw)
			}
			event := Event{EventID: "cancel-" + id, Kind: "work.transitioned", SubjectType: SubjectWorkItem, SubjectID: id, Actor: "principal/operator", OccurredAt: time.Date(2026, 9, 3, 2, 0, 0, 0, time.UTC), PayloadVersion: 1, Payload: mustJSONValue(map[string]any{"from": pin.Lifecycle, "to": "cancelled", "reason": "intake decision", "expected_version": pin.Version, "resulting_version": pin.Version + 1})}
			if err := ApplyOperation(t.Context(), s, Operation{Events: []Event{event}, ExpectedVersions: map[SubjectRef]int64{VersionRef(SubjectWorkItem, id): pin.Version}}); err != nil {
				t.Fatalf("advertised lifecycle cancellation refused: %v", err)
			}
			if pin = assertWorkflowProgress(t, s, id); pin.Lifecycle != "cancelled" {
				t.Fatalf("after cancellation: %+v", pin)
			}
		})
	}
}

func TestAlreadyHandledProgressWalk(t *testing.T) {
	id := "progress-already-handled"
	s, version := seedBootstrapCapturedWork(t, id)
	pin := assertWorkflowProgress(t, s, id)
	if !workPinContainsAction(pin.NextValidIntents, "record_intake") {
		t.Fatal("record_intake not advertised")
	}
	if err := s.Transact(t.Context(), func(tx *Transaction) error {
		_, err := ApplyWorkflowActionTx(t.Context(), tx, alreadyHandledRequest(id, version, true))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if pin = assertWorkflowProgress(t, s, id); pin.Lifecycle != "completed" {
		t.Fatalf("already handled did not complete: %+v", pin)
	}
}

func TestWorkflowProgressWalk(t *testing.T) {
	for _, tc := range []struct {
		name, typ                         string
		switchType, switchOpen, twoSlices bool
	}{
		{"change", "change", false, false, false},
		{"fix", "fix", false, false, false},
		{"research", "research", false, false, false},
		{"removal", "removal", false, false, false},
		{"type-switch", "change", true, false, false},
		{"type-switch-open-plan", "change", false, true, false},
		{"two-slices", "fix", false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			typ := tc.typ
			id := "progress-walk-" + tc.name
			s, _ := seedBootstrapCapturedWork(t, id)
			seedWorkflowLaw(t, s)
			actor := alreadyHandledRequest(id, 0, false).Actor
			actor.ActorClass = ActorAgent
			actor.AgentRef = "agent/owner"
			actor.SessionRef = "session/owner-" + id
			f := acceptanceRecoveryFixture{store: s, workID: id, owner: actor}
			seq := 0
			act := func(action string, payload any) {
				t.Helper()
				pin := assertWorkflowProgress(t, s, id)
				if !workPinContainsAction(pin.NextValidIntents, action) {
					t.Fatalf("action %s not advertised at %s: %+v", action, pin.Step, pin.NextValidIntents)
				}
				seq++
				if err := f.run(t.Context(), action, fmt.Sprintf("walk-%d", seq), pin.Version, mustJSONValue(payload), nil); err != nil {
					t.Fatalf("advertised %s at %s refused: %v", action, pin.Step, err)
				}
				assertWorkflowProgress(t, s, id)
			}
			act("record_intake", map[string]any{"outcome": "proceed"})
			act("pick_type", map[string]any{"type": typ, "reason": "initial choice"})
			if typ == "fix" {
				act("record_diagnosis", map[string]any{"reproduction": "The defect reproduces.", "root_cause": "The cause is confirmed."})
				act("complete_step", map[string]any{"step_id": "diagnose", "note": "Diagnosis complete."})
			}
			act("record_clarify", map[string]any{"resolved_questions": []string{}, "note": "No questions remain."})
			act("complete_step", map[string]any{"step_id": "clarify", "note": "Clarification complete."})
			if tc.switchOpen {
				act("pick_type", map[string]any{"type": "removal", "reason": "The work is a removal."})
				plan, err := readWorkflowPlanTx(t.Context(), s.db, id)
				if err != nil {
					t.Fatal(err)
				}
				if entry, ok := stepByID(plan.Steps, "clarify"); !ok || len(entry.Attempts) == 0 {
					t.Fatalf("switch lost completed clarify: %+v", plan)
				}
				if _, ok := stepByID(plan.Steps, "plan"); !ok {
					t.Fatalf("switch dropped the open plan step: %+v", plan)
				}
				act("complete_step", map[string]any{"step_id": "plan", "note": "Retained step complete."})
				typ = "removal"
			}
			var step string
			switch typ {
			case "change", "fix":
				step = "plan"
				act("record_plan", testWorkflowPlanFields())
			case "research":
				step = "frame"
				act("frame_research", map[string]any{})
			case "removal":
				step = "list"
				act("record_removal_scope", map[string]any{"removed": []string{"file:one"}, "retiring_clauses": []string{}, "note": "Retire this."})
			}
			approval := map[string]any{"legislative_subjects": []string{}, "spec_mandate": []string{}, "law_modifies": []string{}}
			if typ != "research" {
				approval["architecture_binding"] = map[string]any{"home_domain_id": "root", "affected_domain_ids": []string{"root"}, "domain_additions": []string{}, "domain_modifies": []string{}, "domain_relation_modifies": []string{}, "law_additions": []string{}, "verification_obligations": []string{}}
			}
			act("approve_contract", approval)
			act("complete_step", map[string]any{"step_id": step, "note": "Planning complete."})
			if tc.switchType {
				act("pick_type", map[string]any{"type": "removal", "reason": "The work is a removal."})
				plan, err := readWorkflowPlanTx(t.Context(), s.db, id)
				if err != nil {
					t.Fatal(err)
				}
				for _, retained := range []string{"clarify", "plan"} {
					entry, ok := stepByID(plan.Steps, retained)
					if !ok || len(entry.Attempts) == 0 {
						t.Fatalf("switch lost completed %s: %+v", retained, plan)
					}
				}
				act("record_removal_scope", map[string]any{"removed": []string{"file:one"}, "retiring_clauses": []string{}, "note": "Retire this."})
				act("complete_step", map[string]any{"step_id": "list", "note": "Scope complete."})
			}
			if typ == "research" {
				act("complete_step", map[string]any{"step_id": "investigate", "note": "Investigation complete."})
				step = "conclude"
			} else {
				act("start_execution", map[string]any{})
				act("record_review", map[string]any{"step_id": "implement", "note": "Implementation reviewed.", "reviewer": "concord-review", "result": "pass", "commit": "commit:fixture", "link": "https://example.com/review"})
				if tc.twoSlices {
					act("start_execution", map[string]any{})
					act("record_review", map[string]any{"step_id": "implement", "note": "Second slice reviewed.", "reviewer": "concord-review", "result": "pass", "commit": "commit:fixture", "link": "https://example.com/review"})
				}
				step = "review"
			}
			act("confirm_premise", map[string]any{})
			if typ != "research" {
				act("record_delivery", map[string]any{"delivery_artifact": "https://example.com/delivery", "delivery_state": "asserted"})
			}
			act("record_review", map[string]any{"step_id": step, "note": "Final review complete.", "reviewer": "concord-review", "result": "pass", "commit": "commit:fixture", "link": "https://example.com/review"})
			act("complete", map[string]any{"impact_verdict": "non-breaking"})
			if pin := assertWorkflowProgress(t, s, id); pin.Lifecycle != "completed" {
				t.Fatalf("walk did not complete: %+v", pin)
			}
		})
	}
}
