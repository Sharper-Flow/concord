package store

import (
	"context"
	"database/sql"
	"unicode/utf8"
)

type WorkflowRetainedDocument struct {
	RecordedWorkVersion int64  `json:"recorded_work_version"`
	Document            string `json:"document"`
}

type WorkflowDocuments struct {
	Plan         *WorkflowRetainedDocument `json:"plan,omitempty"`
	Clarify      *WorkflowRetainedDocument `json:"clarify,omitempty"`
	Diagnosis    *WorkflowRetainedDocument `json:"diagnosis,omitempty"`
	RemovalScope *WorkflowRetainedDocument `json:"removal_scope,omitempty"`
}

type WorkflowResumeLinearIssue struct {
	Key string `json:"key"`
	URL string `json:"url"`
}

func readResumeLinearIssueTx(ctx context.Context, tx *sql.Tx, workID string) (*WorkflowResumeLinearIssue, error) {
	link, found, err := readLinearLinkCore(ctx, tx, workID)
	if err != nil || !found {
		return nil, err
	}
	return &WorkflowResumeLinearIssue{Key: link.HumanKey, URL: link.URL}, nil
}

type WorkflowDocumentsRead struct {
	SourceVersionWatermark int64                      `json:"-"`
	WorkID                 string                     `json:"work_id"`
	Version                int64                      `json:"version"`
	LinearIssue            *WorkflowResumeLinearIssue `json:"linear_issue,omitempty"`
	Documents              WorkflowDocuments          `json:"documents"`
}

func ReadWorkflowDocuments(ctx context.Context, s *Store, workID string) (WorkflowDocumentsRead, error) {
	var out WorkflowDocumentsRead
	if s == nil || s.db == nil {
		return out, newFailure(KindUnavailable, "C19.Resume", "store is not open", false, "open the authority database")
	}
	if len(workID) < 2 || len(workID) > 128 {
		return out, newFailure(KindInvalidPayload, "C19.Resume", "work ID is out of bounds", false, "supply one bounded work ID")
	}
	tx, err := beginReadTx(ctx, s.db)
	if err != nil {
		return out, wrapFailure(KindUnavailable, "C19.Resume", "cannot open a consistent documents read", true, "retry once the database is readable", err)
	}
	defer tx.Rollback()
	out.SourceVersionWatermark, err = storeRevision(ctx, tx)
	if err != nil {
		return out, err
	}
	if err := publishedWorkAbsenceQ(ctx, tx, workID, "C19.Resume"); err != nil {
		return out, err
	}
	err = tx.QueryRowContext(ctx, `SELECT w.version FROM work_items w JOIN workflow_instances i ON i.work_id=w.id WHERE w.id=?`, workID).Scan(&out.Version)
	if err == sql.ErrNoRows {
		return out, newFailure(KindProjectionNotFound, "C19.Resume", "work item or workflow instance is not recorded", false, "reread_entities")
	}
	if err != nil {
		return out, wrapFailure(KindUnavailable, "C19.Resume", "cannot read the work version", true, "retry once the database is readable", err)
	}
	out.WorkID = workID
	out.LinearIssue, err = readResumeLinearIssueTx(ctx, tx, workID)
	if err != nil {
		return out, err
	}
	for _, item := range []struct {
		query  string
		target **WorkflowRetainedDocument
	}{
		{`SELECT work_version,payload FROM workflow_plan_records WHERE work_id=?`, &out.Documents.Plan},
		{`SELECT work_version,payload FROM workflow_clarify_records WHERE work_id=?`, &out.Documents.Clarify},
		{`SELECT work_version,payload FROM workflow_diagnosis_records WHERE work_id=?`, &out.Documents.Diagnosis},
		{`SELECT work_version,payload FROM workflow_removal_scopes WHERE work_id=?`, &out.Documents.RemovalScope},
	} {
		var record WorkflowRetainedDocument
		err := tx.QueryRowContext(ctx, item.query, workID).Scan(&record.RecordedWorkVersion, &record.Document)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return out, wrapFailure(KindUnavailable, "C19.Resume", "cannot read a retained workflow document", true, "retry once the database is readable", err)
		}
		if record.RecordedWorkVersion < 1 || !utf8.ValidString(record.Document) || !isJSONObject([]byte(record.Document)) {
			return out, newFailure(KindInvariantViolation, "C19.Resume", "retained workflow document is invalid", false, "restore a verified backup into a new path with concord restore, then swap")
		}
		*item.target = &record
	}
	return out, nil
}

// The default resume view. A session resuming a work item reads a summary of
// each stored step with the derived next steps and the work version; the
// attempts view reads the stored steps with their attempts. Before the type is
// picked, the stored plan has no frontier: the plan is nil and the read derives
// the remaining opening steps from the opening-phase prelude, which records the
// intake outcome and type-pick reason. A terminal item still answers with its
// steps but offers no next or opening step: nothing remains to resume.

// WorkflowResumeStep is a read-side projection; completion is never stored.
type WorkflowResumeStep struct {
	ID        string   `json:"id"`
	Required  bool     `json:"required"`
	After     []string `json:"after"`
	Skill     *string  `json:"skill,omitempty"`
	Helper    *string  `json:"helper,omitempty"`
	Reviewed  bool     `json:"reviewed"`
	Reason    string   `json:"reason,omitempty"`
	Completed bool     `json:"completed"`
}

// WorkflowResumeRead reports step summaries and the derived frontier.
type WorkflowResumeRead struct {
	SourceVersionWatermark int64                      `json:"-"`
	WorkID                 string                     `json:"work_id"`
	Version                int64                      `json:"version"`
	State                  string                     `json:"state"`
	Status                 string                     `json:"status"`
	LinearIssue            *WorkflowResumeLinearIssue `json:"linear_issue,omitempty"`
	Type                   WorkflowStepPlanType       `json:"type,omitempty"`
	Steps                  []WorkflowResumeStep       `json:"steps,omitempty"`
	NextSteps              []string                   `json:"next_steps,omitempty"`
	OpeningSteps           []string                   `json:"opening_steps,omitempty"`
}

// WorkflowResumeAttemptsRead retains the stored steps and their attempts.
type WorkflowResumeAttemptsRead struct {
	SourceVersionWatermark int64                      `json:"-"`
	WorkID                 string                     `json:"work_id"`
	Version                int64                      `json:"version"`
	State                  string                     `json:"state"`
	Status                 string                     `json:"status"`
	LinearIssue            *WorkflowResumeLinearIssue `json:"linear_issue,omitempty"`
	Type                   WorkflowStepPlanType       `json:"type,omitempty"`
	Steps                  []WorkflowPlanStep         `json:"steps,omitempty"`
	NextSteps              []string                   `json:"next_steps,omitempty"`
	OpeningSteps           []string                   `json:"opening_steps,omitempty"`
}

// ReadWorkflowResume answers the default resume view for one work item. The read
// derives; it never writes. An item whose execution state is not retained
// answers the typed published-absence failure, like every per-item read.
func ReadWorkflowResume(ctx context.Context, s *Store, workID string) (WorkflowResumeRead, error) {
	full, err := ReadWorkflowResumeAttempts(ctx, s, workID)
	if err != nil {
		return WorkflowResumeRead{}, err
	}
	return summarizeWorkflowResume(full), nil
}

// ReadWorkflowResumeAttempts returns the stored plan with all attempts.
func ReadWorkflowResumeAttempts(ctx context.Context, s *Store, workID string) (WorkflowResumeAttemptsRead, error) {
	var out WorkflowResumeAttemptsRead
	if s == nil || s.db == nil {
		return out, newFailure(KindUnavailable, "C19.Resume", "store is not open", false, "open the authority database")
	}
	if len(workID) < 2 || len(workID) > 128 {
		return out, newFailure(KindInvalidPayload, "C19.Resume", "work ID is out of bounds", false, "supply one bounded work ID")
	}
	tx, err := beginReadTx(ctx, s.db)
	if err != nil {
		return out, wrapFailure(KindUnavailable, "C19.Resume", "cannot open a consistent resume read", true, "retry once the database is readable", err)
	}
	defer tx.Rollback()
	return readWorkflowResumeAttemptsTx(ctx, tx, workID)
}

func readWorkflowResumeTx(ctx context.Context, tx *sql.Tx, workID string) (WorkflowResumeRead, error) {
	full, err := readWorkflowResumeAttemptsTx(ctx, tx, workID)
	if err != nil {
		return WorkflowResumeRead{}, err
	}
	return summarizeWorkflowResume(full), nil
}

func summarizeWorkflowResume(full WorkflowResumeAttemptsRead) WorkflowResumeRead {
	out := WorkflowResumeRead{
		SourceVersionWatermark: full.SourceVersionWatermark, WorkID: full.WorkID,
		Version: full.Version, State: full.State, Status: full.Status, Type: full.Type,
		LinearIssue: full.LinearIssue,
		NextSteps:   full.NextSteps, OpeningSteps: full.OpeningSteps,
	}
	if full.Steps != nil {
		out.Steps = summarizeWorkflowPlanSteps(WorkflowStepPlan{Type: full.Type, Steps: full.Steps})
	}
	return out
}

// summarizeWorkflowPlanSteps derives each stored step's summary. The default
// resume read and the WorkPin both report it. A stored plan may hold null
// after edges; the summary reports them as an empty array.
func summarizeWorkflowPlanSteps(plan WorkflowStepPlan) []WorkflowResumeStep {
	steps := make([]WorkflowResumeStep, 0, len(plan.Steps))
	for _, step := range plan.Steps {
		steps = append(steps, WorkflowResumeStep{
			ID: step.ID, Required: step.Required, After: append([]string{}, step.After...), Skill: step.Skill,
			Helper: step.Helper, Reviewed: step.Reviewed, Reason: step.Reason,
			Completed: !workflowPlanStepOpen(plan, step),
		})
	}
	return steps
}

func readWorkflowResumeAttemptsTx(ctx context.Context, tx *sql.Tx, workID string) (WorkflowResumeAttemptsRead, error) {
	var out WorkflowResumeAttemptsRead
	var err error
	out.SourceVersionWatermark, err = storeRevision(ctx, tx)
	if err != nil {
		return out, err
	}
	if err := publishedWorkAbsenceQ(ctx, tx, workID, "C19.Resume"); err != nil {
		return out, err
	}
	var typ, raw sql.NullString
	var lifecycle string
	err = tx.QueryRowContext(ctx, `SELECT w.version,w.lifecycle,i.instance_state,i.workflow_type,i.step_plan FROM work_items w JOIN workflow_instances i ON i.work_id=w.id WHERE w.id=?`, workID).Scan(&out.Version, &lifecycle, &out.State, &typ, &raw)
	if err == sql.ErrNoRows {
		exists, existsErr := workExistsCore(ctx, tx, workID)
		if existsErr != nil {
			return out, existsErr
		}
		if !exists {
			return out, newFailure(KindProjectionNotFound, "C19.Resume", "work item is not recorded", false, "reread_entities")
		}
		return out, newFailure(KindProjectionNotFound, "C19.Resume", "work item carries no workflow instance", false, "reread_entities")
	}
	if err != nil {
		return out, wrapFailure(KindUnavailable, "C19.Resume", "cannot read the workflow plan", true, "retry once the database is readable", err)
	}
	out.WorkID = workID
	out.LinearIssue, err = readResumeLinearIssueTx(ctx, tx, workID)
	if err != nil {
		return out, err
	}
	terminal := workflowInstanceTerminal(out.State)
	if !typ.Valid && !raw.Valid {
		out.Status = workPinStatus(lifecycle, out.State, nil, "intake")
		// Intake: no type has been picked, so the plan is nil and the read
		// answers the remaining opening steps from the recorded prelude.
		prelude, preludeErr := readResumePreludeTx(ctx, tx, workID)
		if preludeErr != nil {
			return out, preludeErr
		}
		if !terminal {
			out.OpeningSteps = workflowOpeningSteps(prelude)
		}
		return out, nil
	}
	plan, err := decodeStoredPlanTx(typ, raw)
	if err != nil {
		return out, err
	}
	out.Type = plan.Type
	out.Steps = plan.Steps
	step, _ := workPinPlanStep(*plan)
	out.Status = workPinStatus(lifecycle, out.State, plan, step.ID)
	if terminal {
		return out, nil
	}
	frontier := WorkflowStepPlanFrontier(*plan)
	out.NextSteps = make([]string, 0, len(frontier))
	for _, step := range frontier {
		out.NextSteps = append(out.NextSteps, step.ID)
	}
	return out, nil
}

// workflowInstanceTerminal reports the instance states that end the item's
// workflow; no step remains to take in them.
func workflowInstanceTerminal(state string) bool {
	return state == "completed" || state == "cancelled"
}

// readResumePreludeTx reads the opening-phase prelude's intake outcome and
// type-pick reason for the resume read. Unlike readWorkflowPreludeTx, which
// guards writes, a terminal item still answers: the read reports state, it
// never refuses on lifecycle.
func readResumePreludeTx(ctx context.Context, tx *sql.Tx, workID string) (*workflowPreludeState, error) {
	var raw sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT prelude_state FROM workflow_instances WHERE work_id=?`, workID).Scan(&raw); err != nil && err != sql.ErrNoRows {
		return nil, wrapFailure(KindUnavailable, "C19.Resume", "cannot read the workflow prelude", true, "retry once the database is readable", err)
	}
	if !raw.Valid {
		return nil, nil
	}
	var prelude workflowPreludeState
	if err := unmarshalWorkflowPrelude(raw.String, &prelude); err != nil {
		return nil, err
	}
	return &prelude, nil
}

// workflowOpeningSteps derives the remaining opening steps from the recorded
// prelude through the same admission predicates the prelude folds enforce:
// intake first, then picking the type. The outcomes that end or
// replace the item without a type pick leave no opening step.
func workflowOpeningSteps(prelude *workflowPreludeState) []string {
	switch {
	case prelude == nil:
		return []string{"intake", "pick_type"}
	case workflowPreludeAdmitsTypePick(prelude):
		return []string{"pick_type"}
	default:
		return []string{}
	}
}
