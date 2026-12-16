package store

import (
	"encoding/json"
	"testing"
)

func TestWorkPinStatus(t *testing.T) {
	useStampedBuild(t)
	db := terminalStepsMigrationFixture(t)
	const id = "work-upgrade-to"
	cases := []struct {
		name, typ, step, lifecycle, state, want string
	}{
		{"intake", "", "", "in_progress", "running", "Triaging"},
		{"change clarify", "change", "clarify", "in_progress", "running", "Clarifying"},
		{"change plan", "change", "plan", "in_progress", "running", "Planning"},
		{"change implement", "change", "implement", "in_progress", "running", "Implementing"},
		{"change review", "change", "review", "in_progress", "running", "Final review"},
		{"removal clarify", "removal", "clarify", "in_progress", "running", "Clarifying"},
		{"removal list", "removal", "list", "in_progress", "running", "Scoping the removal"},
		{"removal implement", "removal", "implement", "in_progress", "running", "Removing"},
		{"removal review", "removal", "review", "in_progress", "running", "Final review"},
		{"inserted", "change", "plan-review_check.extra", "in_progress", "running", "Plan review check extra"},
		{"completed lifecycle", "", "", "completed", "running", "Done"},
		{"cancelled lifecycle", "", "", "cancelled", "running", "Cancelled"},
		{"completed instance", "", "", "in_progress", "completed", "Done"},
		{"cancelled instance", "", "", "in_progress", "cancelled", "Cancelled"},
		{"completed lifecycle cancelled instance", "", "", "completed", "cancelled", "Done"},
		{"cancelled lifecycle completed instance", "", "", "cancelled", "completed", "Cancelled"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var raw, typ any
			if tc.typ != "" {
				typ = tc.typ
				plan, err := WorkflowStepPlanTemplate(WorkflowStepPlanType(tc.typ))
				if err != nil {
					t.Fatal(err)
				}
				if tc.step == "plan-review_check.extra" {
					plan.Steps = []WorkflowPlanStep{{ID: tc.step, After: []string{}}}
				} else {
					for i := range plan.Steps {
						if plan.Steps[i].ID == tc.step {
							break
						}
						attempt := WorkflowPlanAttempt{Note: "done", CompletedAt: "2026-01-01T00:00:00Z"}
						if plan.Steps[i].Reviewed {
							attempt.Reviewer, attempt.Result, attempt.Commit, attempt.Link = "reviewer", "pass", "commit", "link"
						}
						plan.Steps[i].Attempts = []WorkflowPlanAttempt{attempt}
					}
				}
				data, err := json.Marshal(plan)
				if err != nil {
					t.Fatal(err)
				}
				raw = string(data)
			}
			retirementUpgradeExec(t, db, `INSERT INTO write_guard VALUES(1)`)
			retirementUpgradeExec(t, db, `UPDATE work_items SET lifecycle=? WHERE id=?`, tc.lifecycle, id)
			retirementUpgradeExec(t, db, `UPDATE workflow_instances SET instance_state=?,workflow_type=?,step_plan=? WHERE work_id=?`, tc.state, typ, raw, id)
			retirementUpgradeExec(t, db, `DELETE FROM write_guard`)
			tx, err := db.BeginTx(t.Context(), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			pin, err := ReadWorkPinTx(t.Context(), tx, id)
			if err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(pin)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]any
			if err := json.Unmarshal(data, &fields); err != nil {
				t.Fatal(err)
			}
			if fields["status"] != tc.want {
				t.Errorf("status = %v, want %q", fields["status"], tc.want)
			}
			resume, err := readWorkflowResumeTx(t.Context(), tx, id)
			if err != nil {
				t.Fatal(err)
			}
			data, err = json.Marshal(resume)
			if err != nil {
				t.Fatal(err)
			}
			var resumeFields map[string]any
			if err := json.Unmarshal(data, &resumeFields); err != nil {
				t.Fatal(err)
			}
			if resumeFields["status"] != tc.want || resumeFields["status"] != fields["status"] {
				t.Errorf("resume status = %v, pin status = %v, want %q", resumeFields["status"], fields["status"], tc.want)
			}
		})
	}
}

func TestWorkPinPlanProjection(t *testing.T) {
	useStampedBuild(t)
	db := terminalStepsMigrationFixture(t)
	ctx := t.Context()
	const id = "work-upgrade-to"
	set := func(prelude any, plan *WorkflowStepPlan) {
		t.Helper()
		var preludeJSON, planJSON, typ any
		if prelude != nil {
			raw, err := json.Marshal(prelude)
			if err != nil {
				t.Fatal(err)
			}
			preludeJSON = string(raw)
		}
		if plan != nil {
			raw, err := json.Marshal(plan)
			if err != nil {
				t.Fatal(err)
			}
			planJSON, typ = string(raw), string(plan.Type)
		}
		retirementUpgradeExec(t, db, `INSERT INTO write_guard VALUES(1)`)
		retirementUpgradeExec(t, db, `UPDATE workflow_instances SET prelude_state=?, workflow_type=?, step_plan=? WHERE work_id=?`, preludeJSON, typ, planJSON, id)
		retirementUpgradeExec(t, db, `DELETE FROM write_guard`)
	}
	read := func(step, typ string, present, absent []string) {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		pin, err := ReadWorkPinTx(ctx, tx, id)
		if err != nil {
			t.Fatal(err)
		}
		if pin.Step != step || pin.WorkflowType != typ {
			t.Fatalf("step/type = %q/%q, want %q/%q", pin.Step, pin.WorkflowType, step, typ)
		}
		for _, intent := range pin.NextValidIntents {
			if intent.ExpectedVersion != pin.Version {
				t.Fatalf("intent version %d, pin version %d", intent.ExpectedVersion, pin.Version)
			}
		}
		for _, action := range present {
			if !workPinContainsAction(pin.NextValidIntents, action) {
				t.Errorf("missing %s: %+v", action, pin.NextValidIntents)
			}
		}
		for _, action := range absent {
			if workPinContainsAction(pin.NextValidIntents, action) {
				t.Errorf("unexpected %s: %+v", action, pin.NextValidIntents)
			}
		}
	}
	set(nil, nil)
	read("intake", "", []string{"record_intake"}, []string{"pick_type", "complete"})
	clarify := workflowPreludeState{Intake: workflowIntakeRecord{Outcome: WorkflowIntakeProceed}}
	set(clarify, nil)
	read("intake", "", []string{"pick_type"}, []string{"record_clarify"})
	plan, err := WorkflowStepPlanTemplate(WorkflowStepPlanChange)
	if err != nil {
		t.Fatal(err)
	}
	set(clarify, &plan)
	read(plan.Steps[0].ID, string(plan.Type), []string{"insert_step", "pick_type", "complete_step"}, []string{"complete"})
	for i := range plan.Steps {
		plan.Steps[i].Attempts = []WorkflowPlanAttempt{{Note: "done", CompletedAt: "2026-01-01T00:00:00Z", Reviewer: "reviewer", Result: "pass", Commit: "commit", Link: "link"}}
		if !plan.Steps[i].Reviewed {
			plan.Steps[i].Attempts[0] = WorkflowPlanAttempt{Note: "done", CompletedAt: "2026-01-01T00:00:00Z"}
		}
		set(clarify, &plan)
		if i+1 < len(plan.Steps) {
			read(plan.Steps[i+1].ID, string(plan.Type), []string{"complete_step"}, []string{"complete"})
			if i == 0 {
				plan.Steps = append(plan.Steps, WorkflowPlanStep{ID: "extra", After: []string{plan.Steps[0].ID}})
				set(clarify, &plan)
				read(plan.Steps[1].ID, string(plan.Type), []string{"complete_step", "record_review", "record_delivery", "link_successor", "bind_evidence"}, []string{"complete"})
				plan.Steps = plan.Steps[:len(plan.Steps)-1]
			}
		}
	}
	read(plan.Steps[len(plan.Steps)-1].ID, string(plan.Type), []string{"complete", "insert_step", "pick_type"}, nil)
}
