package store

import (
	"encoding/json"
	"testing"
)

func TestWorkflowDocumentsReadAdmittedReplacements(t *testing.T) {
	for _, tc := range []struct {
		name, step, action, first, second string
	}{
		{"diagnosis", "diagnose", "record_diagnosis", `{"reproduction":"first reproduction","root_cause":"first cause","note":"First diagnosis."}`, `{"reproduction":"second reproduction","root_cause":"second cause","note":"Second diagnosis."}`},
		{"clarify", "clarify", "record_clarify", `{"resolved_questions":[],"note":"first note"}`, `{"resolved_questions":[],"note":"second note"}`},
		{"plan", "plan", "record_plan", testWorkflowPlanDocument, `{"outcomes":[{"id":"outcome:two","statement":"second outcome","done_condition":"works","evidence":"test","depends_on":[]}],"approach":"bounded change","decisions":[],"touches":[{"path":"file:one","role":"change"}],"merge_split":"one item","risks":"bounded risk","reason":"new evidence"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			work := "documents-replacement-" + tc.name
			f := seedWorkflowReturnRouteFixture(t, work, WorkflowStepPlanFix, tc.step)
			for i, payload := range []string{tc.first, tc.second} {
				if err := runWorkflowActionWithIdentity(t, f.store, work, tc.action, json.RawMessage(payload), f.owner, []string{"first", "second"}[i]); err != nil {
					t.Fatalf("write %d: %v", i, err)
				}
				got, err := ReadWorkflowDocuments(t.Context(), f.store, work)
				if err != nil {
					t.Fatal(err)
				}
				record := map[string]*WorkflowRetainedDocument{"diagnosis": got.Documents.Diagnosis, "clarify": got.Documents.Clarify, "plan": got.Documents.Plan}[tc.name]
				if record == nil || record.RecordedWorkVersion < 1 || got.Version != readWorkVersion(t, f.store, work) {
					t.Fatalf("result: %+v", got)
				}
				if record.Document != payload {
					t.Fatalf("document %q want %q", record.Document, payload)
				}
				if tc.name != "plan" {
					plan, err := readWorkflowPlanTx(t.Context(), f.store.db, work)
					if err != nil {
						t.Fatal(err)
					}
					step, ok := stepByID(plan.Steps, tc.step)
					if !ok || len(step.Attempts) != 1 {
						t.Fatalf("step attempts after write %d: %+v", i, step.Attempts)
					}
				}
			}
		})
	}
}

func TestWorkflowRecordedOpenStepClosesOnCorrection(t *testing.T) {
	for _, tc := range []struct {
		step, action, table, first, second string
	}{
		{"diagnose", "record_diagnosis", "workflow_diagnosis_records", `{"reproduction":"old","root_cause":"old"}`, `{"reproduction":"new","root_cause":"new","note":"Diagnosis corrected."}`},
		{"clarify", "record_clarify", "workflow_clarify_records", `{"resolved_questions":[],"note":"old"}`, `{"resolved_questions":[],"note":"Clarification corrected."}`},
	} {
		t.Run(tc.step, func(t *testing.T) {
			work := "recorded-open-" + tc.step
			f := seedWorkflowReturnRouteFixture(t, work, WorkflowStepPlanFix, tc.step)
			err := f.store.Transact(t.Context(), func(tx *Transaction) error {
				scope := newWriteScope(tx.tx)
				if err := scope.enter(t.Context()); err != nil {
					return err
				}
				_, err := tx.tx.ExecContext(t.Context(), `INSERT INTO `+tc.table+`(work_id,work_version,payload) VALUES(?,1,?)`, work, tc.first)
				if err != nil {
					return err
				}
				return scope.close(t.Context())
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := runWorkflowActionWithIdentity(t, f.store, work, tc.action, json.RawMessage(tc.second), f.owner, "correction"); err != nil {
				t.Fatal(err)
			}
			plan, err := readWorkflowPlanTx(t.Context(), f.store.db, work)
			if err != nil {
				t.Fatal(err)
			}
			step, ok := stepByID(plan.Steps, tc.step)
			if !ok || len(step.Attempts) != 1 {
				t.Fatalf("attempts after correction: %+v", step.Attempts)
			}
		})
	}
}

func TestWorkflowRecordOffFrontierAppendsNoAttempt(t *testing.T) {
	const work = "recorded-off-frontier"
	f := seedWorkflowReturnRouteFixture(t, work, WorkflowStepPlanFix, "clarify")
	err := f.store.Transact(t.Context(), func(tx *Transaction) error {
		scope := newWriteScope(tx.tx)
		if err := scope.enter(t.Context()); err != nil {
			return err
		}
		if _, err := tx.tx.ExecContext(t.Context(), `INSERT INTO workflow_clarify_records(work_id,work_version,payload) VALUES(?,1,?)`, work, `{"resolved_questions":[],"note":"old"}`); err != nil {
			return err
		}
		return scope.close(t.Context())
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := runVerdictActionAs(t, f.store, work, "insert_step", json.RawMessage(`{"id":"extra","after":["diagnose"],"before":["clarify"],"reason":"more evidence"}`), 0, f.owner); err != nil {
		t.Fatalf("insert step: %v", err)
	}
	if err := runWorkflowActionWithIdentity(t, f.store, work, "record_clarify", json.RawMessage(`{"resolved_questions":[],"note":"Clarification corrected."}`), f.owner, "off-frontier"); err != nil {
		t.Fatal(err)
	}
	plan, err := readWorkflowPlanTx(t.Context(), f.store.db, work)
	if err != nil {
		t.Fatal(err)
	}
	step, ok := stepByID(plan.Steps, "clarify")
	if !ok || len(step.Attempts) != 0 {
		t.Fatalf("off-frontier record appended an attempt: %+v", step.Attempts)
	}
	if got := currentStep(t, f.store, work); got != "extra" {
		t.Fatalf("frontier = %q, want extra", got)
	}
}

func TestWorkflowDocumentsInvalidOrUnreadableRefuses(t *testing.T) {
	for _, variant := range []string{"not an object", "invalid UTF-8", "unreadable"} {
		t.Run(variant, func(t *testing.T) {
			const work = "documents-invalid"
			f := seedWorkflowReturnRouteFixture(t, work, WorkflowStepPlanFix, "diagnose")
			db := f.store.DatabaseForTesting()
			if _, err := db.Exec(`INSERT INTO write_guard(active) VALUES(1)`); err != nil {
				t.Fatal(err)
			}
			if variant != "unreadable" {
				if _, err := db.Exec(`PRAGMA ignore_check_constraints=ON`); err != nil {
					t.Fatal(err)
				}
				payload := `[]`
				if variant == "invalid UTF-8" {
					payload = "{\"root_cause\":\"\xff\"}"
				}
				if _, err := db.Exec(`INSERT INTO workflow_diagnosis_records(work_id,work_version,payload) VALUES(?,1,?)`, work, payload); err != nil {
					t.Fatal(err)
				}
				if _, err := db.Exec(`PRAGMA ignore_check_constraints=OFF`); err != nil {
					t.Fatal(err)
				}
			} else if _, err := db.Exec(`DROP TABLE workflow_diagnosis_records`); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`DELETE FROM write_guard`); err != nil {
				t.Fatal(err)
			}
			_, err := ReadWorkflowDocuments(t.Context(), f.store, work)
			want := KindInvariantViolation
			if variant == "unreadable" {
				want = KindUnavailable
			}
			assertFailureKind(t, err, want)
		})
	}
}

func TestWorkflowDocumentsRemovalScopeInvalidRefuses(t *testing.T) {
	const work = "documents-invalid-removal"
	f := seedWorkflowReturnRouteFixture(t, work, WorkflowStepPlanRemoval, "list")
	db := f.store.DatabaseForTesting()
	if _, err := db.Exec(`INSERT INTO write_guard(active) VALUES(1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA ignore_check_constraints=ON`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workflow_removal_scopes(work_id,work_version,payload,recorded_at,actor,event_ref) SELECT ?,1,'[]','now',actor_ref,'event:scope' FROM workflow_actors LIMIT 1`, work); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA ignore_check_constraints=OFF`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM write_guard`); err != nil {
		t.Fatal(err)
	}
	_, err := ReadWorkflowDocuments(t.Context(), f.store, work)
	assertFailureKind(t, err, KindInvariantViolation)
}
