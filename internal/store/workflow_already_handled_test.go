package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func alreadyHandledRequest(id string, version int64, evidence bool) WorkflowActionExecutionRequest {
	actor := WorkflowActor{PrincipalRef: "principal/operator", ClientRef: "client/concord", AgentRef: "agent/concord", SessionRef: "session/bootstrap-" + id, ActorClass: ActorOperator}
	request := WorkflowActionExecutionRequest{
		WorkID: id, ExpectedVersion: version, ActionID: "record_intake",
		Payload: mustJSONValue(map[string]any{"outcome": "already_handled"}), Actor: actor,
		AcceptedInputsDigest: "sha256:" + strings.Repeat("e", 64), IdempotencyIdentity: "intake-" + id,
		OperationID: "intake-" + id, PrincipalRef: actor.PrincipalRef, Tool: "concord_work_transition",
		IdempotencyKey: "intake-" + id, RequestID: "request-" + id, ContractDigest: testManifestDigest,
		Now: time.Date(2026, 9, 3, 1, 0, 0, 0, time.UTC),
	}
	if evidence {
		request.EvidenceRefs = []string{"README.md"}
		request.EvidenceKinds = []string{"verification"}
	}
	return request
}

func TestAlreadyHandledIntakeCompletes(t *testing.T) {
	ctx := context.Background()
	id := "already-handled"
	s, version := seedBootstrapCapturedWork(t, id)
	active := func() []WorkItem {
		t.Helper()
		list, err := s.QueryQ3(ctx, Q3Request{Product: "product", LifecycleStates: []string{"needed", "in_progress"}})
		if err != nil {
			t.Fatal(err)
		}
		return list.Items
	}
	if len(active()) != 1 || active()[0].ID != id {
		t.Fatal("captured item is missing from the active list")
	}
	var result WorkflowActionExecutionResult
	err := s.Transact(ctx, func(tx *Transaction) error {
		var err error
		result, err = ApplyWorkflowActionTx(ctx, tx, alreadyHandledRequest(id, version, true))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var lifecycle, state, prelude, reason, refs string
	var gotVersion int64
	err = s.db.QueryRow(`SELECT w.lifecycle,w.version,w.transition_reason,w.transition_evidence_refs,i.instance_state,i.prelude_state FROM work_items w JOIN workflow_instances i ON i.work_id=w.id WHERE w.id=?`, id).Scan(&lifecycle, &gotVersion, &reason, &refs, &state, &prelude)
	if err != nil {
		t.Fatal(err)
	}
	if lifecycle != "completed" || state != "cancelled" || !strings.Contains(prelude, `"already_handled"`) || reason != "already handled at intake" || refs != `["README.md"]` || gotVersion != version+2 || result.ResultingVersion != version+2 {
		t.Fatalf("lifecycle=%s state=%s prelude=%s reason=%q refs=%s version=%d result=%d; want completed with retained evidence at version %d", lifecycle, state, prelude, reason, refs, gotVersion, result.ResultingVersion, version+2)
	}
	pin, err := ReadWorkPin(ctx, s, id)
	if err != nil || len(pin.NextValidIntents) != 0 {
		t.Fatalf("terminal pin=%+v err=%v", pin, err)
	}
	var response struct {
		NextValidIntents []json.RawMessage `json:"next_valid_intents"`
	}
	if err := json.Unmarshal(result.Result, &response); err != nil || len(response.NextValidIntents) != 0 {
		t.Fatalf("terminal result=%s err=%v", result.Result, err)
	}
	if items := active(); len(items) != 0 {
		t.Fatalf("completed item remains active: %+v", items)
	}
}

func TestAlreadyHandledIntakeRequiresEvidence(t *testing.T) {
	for _, evidence := range []string{"none", "other_kind"} {
		t.Run(evidence, func(t *testing.T) {
			ctx := context.Background()
			id := "already-handled-" + evidence
			s, version := seedBootstrapCapturedWork(t, id)
			request := alreadyHandledRequest(id, version, evidence == "other_kind")
			if evidence == "other_kind" {
				request.EvidenceKinds[0] = "review"
			}
			err := s.Transact(ctx, func(tx *Transaction) error {
				_, err := ApplyWorkflowActionTx(ctx, tx, request)
				return err
			})
			var failure *Failure
			if !errors.As(err, &failure) || failure.Kind != KindMissingEvidence || failure.RecoveryAction != "provide_evidence" || failure.EffectPossible {
				t.Fatalf("refusal=%+v err=%v; want missing_evidence and no effect", failure, err)
			}
			var lifecycle string
			var prelude *string
			var got int64
			if err := s.db.QueryRow(`SELECT w.lifecycle,w.version,i.prelude_state FROM work_items w JOIN workflow_instances i ON i.work_id=w.id WHERE w.id=?`, id).Scan(&lifecycle, &got, &prelude); err != nil {
				t.Fatal(err)
			}
			if lifecycle != "needed" || got != version || prelude != nil {
				t.Fatalf("refusal changed state: lifecycle=%s version=%d prelude=%v", lifecycle, got, prelude)
			}
		})
	}
}

func seedRecordedIntake(t *testing.T, s *Store, id string, version int64, outcome string) {
	t.Helper()
	ctx := context.Background()
	actor := alreadyHandledRequest(id, version, false).Actor
	ref := mustActorRef(t, actor)
	event := workflowTypedEvent("seed-"+id, WorkflowIntakeRecorded, id, ref, time.Date(2026, 9, 3, 1, 0, 0, 0, time.UTC), version, map[string]any{"outcome": outcome})
	if err := applyWorkflowTestOperation(ctx, s, Operation{Events: []Event{event}, ExpectedVersions: map[SubjectRef]int64{VersionRef(SubjectWorkItem, id): version}}); err != nil {
		t.Fatal(err)
	}
}

func transitionIntake(t *testing.T, s *Store, id, from string, version int64) error {
	t.Helper()
	event := Event{EventID: "transition-" + id, Kind: "work.transitioned", SubjectType: SubjectWorkItem, SubjectID: id, Actor: "principal/operator", OccurredAt: time.Date(2026, 9, 3, 2, 0, 0, 0, time.UTC), PayloadVersion: 1, Payload: mustJSONValue(map[string]any{"from": from, "to": "completed", "reason": "verified", "evidence_refs": []string{"README.md"}, "expected_version": version, "resulting_version": version + 1})}
	return ApplyOperation(context.Background(), s, Operation{Events: []Event{event}, ExpectedVersions: map[SubjectRef]int64{VersionRef(SubjectWorkItem, id): version}})
}

func TestAlreadyHandledExistingIntakeCompletion(t *testing.T) {
	id := "already-handled-existing"
	s, version := seedBootstrapCapturedWork(t, id)
	seedRecordedIntake(t, s, id, version, "already_handled")
	version++
	if err := transitionIntake(t, s, id, "in_progress", version); err != nil {
		t.Fatalf("lifecycle completion: %v", err)
	}
	var lifecycle, state string
	if err := s.db.QueryRow(`SELECT w.lifecycle,i.instance_state FROM work_items w JOIN workflow_instances i ON i.work_id=w.id WHERE w.id=?`, id).Scan(&lifecycle, &state); err != nil {
		t.Fatal(err)
	}
	if lifecycle != "completed" || state != "cancelled" {
		t.Fatalf("lifecycle=%s workflow=%s", lifecycle, state)
	}
}

func TestAlreadyHandledCompleteNamesLifecycle(t *testing.T) {
	ctx := context.Background()
	id := "already-handled-remedy"
	s, version := seedBootstrapCapturedWork(t, id)
	seedRecordedIntake(t, s, id, version, "already_handled")
	request := alreadyHandledRequest(id, version+1, false)
	request.ActionID = "complete"
	request.Payload = mustJSONValue(map[string]any{"impact_verdict": "non-breaking"})
	err := s.Transact(ctx, func(tx *Transaction) error {
		_, err := ApplyWorkflowActionTx(ctx, tx, request)
		return err
	})
	var failure *Failure
	if !errors.As(err, &failure) || failure.Kind != KindIllegalLifecycleTransition || !strings.Contains(failure.RecoveryAction, "lifecycle") {
		t.Fatalf("refusal=%+v err=%v; want lifecycle recovery", failure, err)
	}
}

func TestIntakeCompletionGuardStillRefuses(t *testing.T) {
	for _, outcome := range []string{"plain", "proceed", "decline", "split_or_merge"} {
		t.Run(outcome, func(t *testing.T) {
			id := "guard-" + outcome
			s, version := seedBootstrapCapturedWork(t, id)
			from := "needed"
			if outcome != "plain" {
				seedRecordedIntake(t, s, id, version, outcome)
				version++
				from = "in_progress"
			}
			err := transitionIntake(t, s, id, from, version)
			var failure *Failure
			if !errors.As(err, &failure) || failure.Kind != KindNotTerminal {
				t.Fatalf("refusal=%+v err=%v; want not_terminal", failure, err)
			}
		})
	}
}
