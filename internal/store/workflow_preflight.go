package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"

	"github.com/sharper-flow/concord/internal/payloadschema"
)

type WorkflowActionPreflightRequest struct {
	WorkID          string
	ExpectedVersion int64
	StepID          string
	ActionID        string
	Payload         json.RawMessage
	Actor           WorkflowActor
	// SessionProjectID is the Project the acting session's authenticated
	// directory resolves. Project-handoff admission binds to it.
	SessionProjectID string
}

// WorkflowActionDefinitionFor answers whether the named action passes preflight.
// It reads a snapshot; the owning boundary revalidates before any effect.
func WorkflowActionDefinitionFor(ctx context.Context, s *Store, request WorkflowActionPreflightRequest) (WorkflowActionDefinition, error) {
	if s == nil || s.db == nil {
		return WorkflowActionDefinition{}, newFailure(KindUnavailable, "workflow_action_preflight", "store is not open", false, "open the authority database")
	}
	ctx, err := s.PrepareWorkflowActionProof(ctx, request.ActionID, request.WorkID, request.Payload)
	if err != nil {
		return WorkflowActionDefinition{}, err
	}
	readTx, err := beginReadTx(ctx, s.db)
	if err != nil {
		return WorkflowActionDefinition{}, wrapFailure(KindUnavailable, "workflow_action_preflight", "cannot begin workflow admission read snapshot", true, "retry once the database is readable", err)
	}
	defer func() { _ = readTx.Rollback() }()
	return workflowActionPreflightTx(ctx, readTx, request)
}

// PrepareWorkflowActionProof establishes, before any transaction for the
// action opens, the knowledge-source proof the action reads inside it.
// Approval verifies the law and Domains the contract binds, including a
// proposed contract that is not active yet; confirm_premise validates Domain
// refs against the committed registry; a Product-changing type pick verifies
// the on-mode home its contract will bind; a research pick and completion need
// no proof; every other action follows the work's own demand
// (PrepareWorkLawProof). Git runs only here, outside the pool.
// The agent boundary, the preflight, and the owning transaction share this one
// rule, so none refuses for a missing proof another would hold. An
// unreachable or invalid law home refuses: a law or registry boundary has no
// degraded form. A context that already carries a proof passes through; the
// transaction revalidates it against the live heads.
func (s *Store) PrepareWorkflowActionProof(ctx context.Context, actionID, workID string, payload json.RawMessage) (context.Context, error) {
	if knowledgeSourceSetProofFrom(ctx) != nil {
		return ctx, nil
	}
	switch actionID {
	case "complete":
		return ctx, nil
	case "pick_type":
		if !productChangingPick(payload) {
			return ctx, nil
		}
		var homeMode, workMode string
		err := s.db.QueryRowContext(ctx, `SELECT p.repository_mode,w.repository_mode FROM work_projects wp JOIN projects w ON w.id=wp.project_id JOIN product_projects pp ON pp.project_id=wp.project_id JOIN product_knowledge_homes h ON h.product_id=pp.product_id JOIN projects p ON p.id=h.project_id WHERE wp.work_id=? AND wp.role='primary' LIMIT 1`, workID).Scan(&homeMode, &workMode)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && homeMode != "on") {
			return ctx, nil
		}
		if err != nil {
			return ctx, wrapFailure(KindUnavailable, "workflow_action", "cannot resolve Product-law home mode", true, "retry once the Product projection is readable", err)
		}
		verified, err := s.EstablishKnowledgeSourceSetProof(ctx, workID)
		return verified, pickTypeHomeFailure(err, workMode)
	case "approve_contract", "confirm_premise":
		return s.EstablishKnowledgeSourceSetProof(ctx, workID)
	}
	return s.PrepareWorkLawProof(ctx, workID)
}

func productChangingPick(payload json.RawMessage) bool {
	var pick struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(payload, &pick) != nil {
		return false
	}
	return pick.Type == "change" || pick.Type == "fix" || pick.Type == "removal"
}

func pickTypeHomeFailure(err error, workMode string) error {
	if err == nil || workMode != "off" {
		return err
	}
	const recovery = "repair or commit the Domain registry in the separate on-mode knowledge-home repository, designate such a repository, or handle the work outside Concord"
	var failure *Failure
	if errors.As(err, &failure) {
		refusal := *failure
		if refusal.RecoveryAction != "" {
			refusal.RecoveryAction += "; or "
		}
		refusal.RecoveryAction += recovery
		return &refusal
	}
	return wrapFailure(KindUnavailable, "workflow_action", "cannot verify the Product-law home", true, recovery, err)
}

// workflowPickTypeAdmissionTx admits a type pick. A research pick changes no
// Product and needs no Product-law home; every other pick needs a usable
// on-mode home with a committed Domain registry.
func workflowPickTypeAdmissionTx(ctx context.Context, tx *sql.Tx, workID string, fields map[string]json.RawMessage) error {
	if typ, _ := workflowFieldString(fields, "type"); typ == "research" {
		return nil
	}
	product, err := architectureBindingProductIDTx(ctx, tx, workID)
	if err != nil {
		return err
	}
	var mode string
	if err := tx.QueryRowContext(ctx, `SELECT p.repository_mode FROM work_projects wp JOIN projects p ON p.id=wp.project_id WHERE wp.work_id=? AND wp.role='primary'`, workID).Scan(&mode); err != nil {
		return err
	}
	recovery := "designate a separate on-mode knowledge-home repository with a committed Domain registry, or handle the work outside Concord"
	home, locator, err := productKnowledgeHomeTx(ctx, tx, product)
	if err != nil {
		var failure *Failure
		if mode == "off" && errors.As(err, &failure) && failure.Kind == KindUnknownScope {
			return newFailure(KindUnknownScope, "workflow_action", "Product has no usable Product-law home", false, recovery)
		}
		return err
	}
	var homeMode string
	if err := tx.QueryRowContext(ctx, `SELECT repository_mode FROM projects WHERE id=?`, home).Scan(&homeMode); err != nil {
		return err
	}
	if homeMode != "on" {
		return newFailure(KindUnknownScope, "workflow_action", "Product-law home is not an on-mode repository", false, recovery)
	}
	if err := requireKnowledgeSourceSetProof(ctx, tx, home, locator); err != nil {
		return pickTypeHomeFailure(err, mode)
	}
	snapshot, err := lawSnapshotForSource(ctx, KnowledgeHome{HomeProjectID: home, HomeLocatorID: locator}, "workflow_action")
	if err != nil {
		return pickTypeHomeFailure(err, mode)
	}
	_, err = snapshot.Registry()
	return pickTypeHomeFailure(err, mode)
}

// AuthorizeWorkflowActionAtBoundaryTx is the owning-action transaction
// coordinator. The preflight, authorization, and the persisted action callback
// share one transaction and one write guard, so a callback error or mutation
// failure commits nothing.
func AuthorizeWorkflowActionAtBoundaryTx(ctx context.Context, s *Store, request WorkflowActionPreflightRequest, authorize func(*Transaction) error, mutate func(*Transaction) error) error {
	return authorizeWorkflowActionAtBoundaryCore(ctx, s, request, nil, authorize, mutate)
}

// AuthorizeWorkflowActionAtBoundaryWithPreflightTx lets an owning dispatcher
// inspect durable idempotency before the version-sensitive preflight. This
// preserves exact replay when concurrent requests share one action key.
func AuthorizeWorkflowActionAtBoundaryWithPreflightTx(ctx context.Context, s *Store, request WorkflowActionPreflightRequest, beforePreflight func(*Transaction) (bool, error), authorize func(*Transaction) error, mutate func(*Transaction) error) error {
	if beforePreflight == nil {
		return AuthorizeWorkflowActionAtBoundaryTx(ctx, s, request, authorize, mutate)
	}
	return authorizeWorkflowActionAtBoundaryCore(ctx, s, request, beforePreflight, authorize, mutate)
}

func authorizeWorkflowActionAtBoundaryCore(ctx context.Context, s *Store, request WorkflowActionPreflightRequest, beforePreflight func(*Transaction) (bool, error), authorize func(*Transaction) error, mutate func(*Transaction) error) (retErr error) {
	if s == nil || s.db == nil {
		return newFailure(KindUnavailable, "workflow_action_boundary", "store is not open", false, "open the authority database")
	}
	if mutate == nil {
		return newFailure(KindInvalidOperation, "workflow_action_boundary", "owning action mutation is required", false, "supply the persisted action operation")
	}
	ctx, err := s.PrepareWorkflowActionProof(ctx, request.ActionID, request.WorkID, request.Payload)
	if err != nil {
		return err
	}
	tx, err := s.beginDurableTx(ctx)
	if err != nil {
		return wrapFailure(KindUnavailable, "workflow_action_boundary", "cannot begin owning action", true, "retry once the database is writable", err)
	}
	transaction := &Transaction{tx: tx.Tx}
	defer tx.finish(&retErr)
	defer func() { transaction.tx = nil }()
	scope, err := beginWrite(ctx, tx.Tx)
	if err != nil {
		return err
	}
	transaction.write = scope
	defer func() { _ = scope.close(ctx) }()
	if beforePreflight != nil {
		handled, err := beforePreflight(transaction)
		if err != nil {
			return err
		}
		if handled {
			if err := scope.close(ctx); err != nil {
				return err
			}
			if err := tx.Commit(); err != nil {
				return err
			}
			return nil
		}
	}
	// Confirmation is admitted by its event constructor in this transaction;
	// evaluating it here too would check the same facts twice per write.
	action, err := workflowActionPreflightCoreTx(ctx, tx.Tx, request, false)
	if err != nil {
		return err
	}
	if action.Consequence != ActionInternalSQLite {
		// Project-session handoff admission: a
		// session whose receiving Project holds an unconsumed or stale
		// frontier executes no managed external effect until a session of
		// that Project consumes the addressed handoff under the active
		// contract. A work with no handoffs is unaffected.
		if err := RefuseUnconsumedProjectHandoffTx(ctx, tx.Tx, request.WorkID, request.SessionProjectID, request.Actor.SessionRef); err != nil {
			return err
		}
	}
	if authorize != nil {
		if err := authorize(transaction); err != nil {
			return err
		}
	}
	if err := mutate(transaction); err != nil {
		return err
	}
	if err := scope.close(ctx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return nil
}

// workflowPlanActionAdmissionTx is shared with the dispatcher: it reads one
// snapshot and selects the action's frontier step without mutating the plan.
func workflowPlanActionAdmissionTx(ctx context.Context, tx *sql.Tx, workID string, expectedVersion int64, actionID string, payload json.RawMessage) (WorkflowActionDefinition, *WorkflowStepPlan, string, error) {
	action, err := catalogAction(actionID)
	if err != nil {
		return action, nil, "", err
	}
	fields, err := validateWorkflowPlanActionPayload(actionID, payload)
	if err != nil {
		return action, nil, "", err
	}
	step, state, err := readWorkflowActionStateTx(ctx, tx, workID, expectedVersion)
	if err != nil {
		return action, nil, "", err
	}
	plan, err := readWorkflowPlanTx(ctx, tx, workID)
	if err != nil {
		return action, nil, "", err
	}
	// A terminal instance admits only a completed item's record_delivery
	// replacement over its retained delivery record (§4.2): the write keeps
	// the terminal lifecycle, state and plan, and carries the plan step that
	// declares the action.
	if state == "completed" || state == "cancelled" {
		owner, err := workflowPlanTerminalAdmissionTx(ctx, tx, workID, actionID, state, step, plan)
		return action, plan, owner, err
	}
	if _, err := readWorkflowPreludeTx(ctx, tx, workID); err != nil {
		return action, nil, "", err
	}
	step, err = workflowPlanFrontierAdmissionTx(ctx, tx, workID, actionID, step, plan, fields)
	if err != nil {
		return action, plan, step, err
	}
	if actionID == "bind_evidence" {
		if _, err := activeWorkflowContractVersion(ctx, tx, workID, "workflow_action"); err != nil && err != sql.ErrNoRows {
			return action, plan, step, err
		}
	}
	return action, plan, step, nil
}

func workflowPlanTerminalAdmissionTx(ctx context.Context, tx *sql.Tx, workID, actionID, state, step string, plan *WorkflowStepPlan) (string, error) {
	if state == "completed" && actionID == "record_delivery" {
		owner := "delivery"
		if plan != nil {
			owner = workflowPlanDeclaringStep(plan, actionID)
		}
		records, recordsErr := workflowCurrentRecords(ctx, tx, workID)
		if recordsErr != nil {
			return owner, recordsErr
		}
		if plan == nil {
			var exists bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM workflow_delivery_state WHERE work_id=?)`, workID).Scan(&exists); err != nil {
				return owner, workflowProjectionError(err, "cannot read retained delivery")
			}
			records["record_delivery"] = exists
		}
		if owner != "" && records["record_delivery"] {
			return owner, nil
		}
	}
	return step, newFailure(KindInvalidOperation, "workflow_action", "terminal workflow cannot change", false, "reread the work item")
}

// workflowPlanCompleteConfirmationTx reports the declaring step that carries
// the plan-level premise confirmation and whether the active
// contract's confirmation is already recorded. A completed plan has no
// frontier, yet completion requires that confirmation, so the declaring step
// keeps the action while the confirmation is missing. Admission uses the step
// while it is missing; the action_completed fold uses it once the paired
// premise_confirmed event has recorded it. Every other action, any incomplete
// plan, and a work with no active contract return no step.
func workflowPlanCompleteConfirmationTx(ctx context.Context, q queryer, workID string, plan *WorkflowStepPlan, actionID string) (string, bool, error) {
	if plan == nil || actionID != "confirm_premise" || !WorkflowStepPlanComplete(*plan) {
		return "", false, nil
	}
	version, err := activeWorkflowContractVersion(ctx, q, workID, "workflow_action")
	if err != nil {
		if err == sql.ErrNoRows {
			return "", false, nil
		}
		return "", false, err
	}
	var confirmed bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM workflow_premise_confirmations WHERE work_id=? AND contract_version=?)`, workID, version).Scan(&confirmed); err != nil {
		return "", false, wrapFailure(KindUnavailable, "workflow_action", "cannot read the premise confirmation", true, "retry once the database is readable", err)
	}
	return workflowPlanDeclaringStep(plan, actionID), confirmed, nil
}

// workflowPlanCompleteEvidenceBindingTx reports the declaring step when a
// completed plan has exactly one active contract. This route never closes:
// the action's own fold records each binding, and prior bindings do not prevent
// fresh independent evidence.
func workflowPlanCompleteEvidenceBindingTx(ctx context.Context, q queryer, workID string, plan *WorkflowStepPlan, actionID string) (string, error) {
	if plan == nil || actionID != "bind_evidence" || !WorkflowStepPlanComplete(*plan) {
		return "", nil
	}
	versions, err := activeWorkflowContractVersions(ctx, q, workID)
	if err != nil {
		return "", err
	}
	if len(versions) != 1 {
		return "", nil
	}
	return workflowPlanDeclaringStep(plan, actionID), nil
}

// workflowPlanCompletePrerequisiteTx reports the declaring step that carries
// a completion-prerequisite action on a completed plan, whether the
// prerequisite is recorded, and whether the action's own fold records it
// after admission. On a completed plan the declaring step keeps admitting
// the action while the prerequisite is missing: approve_contract's paired
// contract_approved event folds first, so its fold admits once the contract
// exists, while record_delivery records the delivery assertion inside its
// own fold, so its fold admits while the assertion is still missing. No
// other action records the initial contract. Once the prerequisite is
// recorded, the frontier and retained-record rules own the action again.
func workflowPlanCompletePrerequisiteTx(ctx context.Context, q queryer, workID string, plan *WorkflowStepPlan, actionID string) (string, bool, bool, error) {
	if plan == nil || !WorkflowStepPlanComplete(*plan) {
		return "", false, false, nil
	}
	var (
		recorded       bool
		afterAdmission bool
	)
	switch actionID {
	case "approve_contract":
		_, err := activeWorkflowContractVersion(ctx, q, workID, "workflow_action")
		if err != nil && err != sql.ErrNoRows {
			return "", false, false, err
		}
		recorded = err == nil
	case "record_delivery":
		if plan.Type == WorkflowStepPlanResearch {
			return "", false, false, nil
		}
		if err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM workflow_delivery_state WHERE work_id=?)`, workID).Scan(&recorded); err != nil {
			return "", false, false, wrapFailure(KindUnavailable, "workflow_action", "cannot read the delivery assertion", true, "retry once the database is readable", err)
		}
		afterAdmission = true
	default:
		return "", false, false, nil
	}
	return workflowPlanDeclaringStep(plan, actionID), recorded, afterAdmission, nil
}

// workflowPlanCompleteActionTx shares the completed-plan admission state
// between preflight, projection and folding. Paired events record the contract
// and confirmation before action completion; delivery and evidence bindings
// are recorded afterwards. Successor links and fresh evidence remain available.
func workflowPlanCompleteActionTx(ctx context.Context, q queryer, workID string, plan *WorkflowStepPlan, actionID string, folding bool) (string, error) {
	owner, recorded, afterAdmission, err := workflowPlanCompletePrerequisiteTx(ctx, q, workID, plan, actionID)
	if err != nil {
		return "", err
	}
	if actionID == "confirm_premise" {
		owner, recorded, err = workflowPlanCompleteConfirmationTx(ctx, q, workID, plan, actionID)
		if err != nil {
			return "", err
		}
	}
	if actionID == "bind_evidence" {
		owner, err = workflowPlanCompleteEvidenceBindingTx(ctx, q, workID, plan, actionID)
		if err != nil {
			return "", err
		}
		// The route never closes: every binding is fresh independent
		// evidence, so the recorded flag stays false on both paths.
		recorded, afterAdmission = false, true
	}
	if actionID == "link_successor" && plan != nil && WorkflowStepPlanComplete(*plan) {
		owner = workflowPlanDeclaringStep(plan, actionID)
		recorded, afterAdmission = false, true
	}
	if owner != "" && recorded == (folding && !afterAdmission) {
		return owner, nil
	}
	return "", nil
}

func workflowPlanFrontierAdmissionTx(ctx context.Context, tx *sql.Tx, workID, actionID, step string, plan *WorkflowStepPlan, fields map[string]json.RawMessage) (string, error) {
	switch actionID {
	case "record_intake", "insert_step":
	case "pick_type":
		return step, workflowPickTypeAdmissionTx(ctx, tx, workID, fields)
	case "complete_step", "record_review":
		step, _ = workflowFieldString(fields, "step_id")
		return step, workflowPlanStepAttemptAdmissionTx(ctx, tx, workID, plan, step, actionID)
	case "complete":
		if plan == nil || !WorkflowStepPlanComplete(*plan) {
			if plan == nil {
				prelude, err := readWorkflowPreludeTx(ctx, tx, workID)
				if err != nil {
					return step, err
				}
				if prelude != nil && prelude.Intake.Outcome == WorkflowIntakeAlreadyHandled {
					return step, newFailure(KindIllegalLifecycleTransition, "workflow_action", "already handled intake has no workflow plan", false, "complete the work item through lifecycle with verification evidence")
				}
			}
			return step, newFailure(KindIllegalLifecycleTransition, "workflow_action", "workflow plan is not complete", false, "complete every plan step")
		}
		contractVersion, contractErr := completionActiveContractVersion(ctx, tx, workID)
		if contractErr != nil {
			return step, contractErr
		}
		if err := requireWorkflowCompletionFactsTx(ctx, tx, workID, plan.Type, contractVersion); err != nil {
			return step, err
		}
	default:
		return workflowPlanActionOwnerTx(ctx, tx, workID, actionID, step, plan)
	}
	return step, nil
}

func workflowPlanActionOwnerTx(ctx context.Context, tx *sql.Tx, workID, actionID, step string, plan *WorkflowStepPlan) (string, error) {
	if owner := workflowPlanFrontierActionOwner(plan, actionID); owner != "" {
		return owner, nil
	}
	owner, err := workflowPlanCompleteActionTx(ctx, tx, workID, plan, actionID, false)
	if err != nil {
		return step, err
	}
	if owner != "" {
		return owner, nil
	}
	owner, _ = workflowRetainedRecordOwner(plan, actionID, nil)
	if owner == "" {
		return step, newFailure(KindIllegalLifecycleTransition, "workflow_action", "action is not declared on a frontier step", false, workflowFrontierRemedy(plan))
	}
	records, err := workflowCurrentRecords(ctx, tx, workID)
	if err != nil {
		return step, err
	}
	owner, retained := workflowRetainedRecordOwner(plan, actionID, records)
	if !retained {
		return step, newFailure(KindIllegalLifecycleTransition, "workflow_action", "action has no current record to replace", false, "record it on its frontier step first")
	}
	return owner, nil
}

func workflowRetainedRecordOwner(plan *WorkflowStepPlan, actionID string, records map[string]bool) (string, bool) {
	if plan == nil || !workflowRecordAction(actionID) {
		return "", false
	}
	owner := workflowPlanDeclaringStep(plan, actionID)
	if owner == "" {
		return "", false
	}
	if records[actionID] {
		return owner, true
	}
	step, found := stepByID(plan.Steps, owner)
	return owner, actionID == "record_plan" && owner == "plan" && found && !workflowPlanStepOpen(*plan, step) && slices.Contains(WorkflowStepPlanTemplateActions(plan.Type, owner), actionID)
}

func workflowPlanFrontierActionOwner(plan *WorkflowStepPlan, actionID string) string {
	if plan != nil {
		for _, candidate := range WorkflowStepPlanFrontier(*plan) {
			if workflowStepDeclaresAction(plan, candidate.ID, actionID) {
				return candidate.ID
			}
		}
	}
	return ""
}

// workflowPlanStepAttemptAdmissionTx adds the tx-scoped contract-step rule to
// the pure attempt admission: a step that declares approve_contract requires
// its approval record before completion advances the step (CD-0203 D1).
func workflowPlanStepAttemptAdmissionTx(ctx context.Context, q queryer, workID string, plan *WorkflowStepPlan, step, actionID string) error {
	if err := workflowPlanStepAttemptAdmission(plan, step, actionID); err != nil {
		return err
	}
	return requireWorkflowContractStepApprovalTx(ctx, q, workID, plan, step)
}

// Production events enter through admission. Historical streams contain
// contractless closes, so a fold guard would break replay and the completed-plan
// approval recovery those items retain.
func requireWorkflowContractStepApprovalTx(ctx context.Context, q queryer, workID string, plan *WorkflowStepPlan, stepID string) error {
	if plan == nil || !workflowStepDeclaresAction(plan, stepID, "approve_contract") {
		return nil
	}
	_, err := activeWorkflowContractVersion(ctx, q, workID, "workflow_action")
	if err == sql.ErrNoRows {
		return newFailure(KindIllegalLifecycleTransition, "workflow_action", "step declares approve_contract and no active contract exists", false, "approve the contract before completing this step")
	}
	return err
}

func workflowPlanStepAttemptAdmission(plan *WorkflowStepPlan, step, actionID string) error {
	if plan == nil {
		return newFailure(KindIllegalLifecycleTransition, "workflow_action", "workflow has no plan", false, "pick a workflow type")
	}
	item, found := stepByID(plan.Steps, step)
	if !found || (len(item.Attempts) == 0 && !workflowPlanAllowsAction(plan, step, "complete_step")) {
		return newFailure(KindIllegalLifecycleTransition, "workflow_action", "step is not a frontier or completed step", false, "reread the workflow plan")
	}
	if actionID == "record_review" && !item.Reviewed {
		return newFailure(KindIllegalLifecycleTransition, "workflow_action", "step does not require review", false, workflowUnreviewedStepRemedy(item))
	}
	return nil
}

// workflowRemedyBudget bounds one refusal remedy in bytes. The agent
// boundary keeps at most 1000 bytes of a remedy whole and marks a longer one
// cut, so a remedy that lists the frontier renders inside this budget and
// counts what it leaves out.
const workflowRemedyBudget = 1000

const (
	workflowFrontierRemedyHead  = "resend an action the current frontier declares: "
	workflowFrontierRemedyTail  = "; naming an action is not its admission: its payload, prerequisites and actor rules still apply"
	workflowFrontierOmittedNote = "; frontier steps not listed: %d; read next_steps from concord_work_trace.resume"
)

// workflowFrontierRemedy names what the current frontier declares. Steps and
// their actions keep plan and template order, so one plan yields one text. A
// step is listed whole or not at all, the first is always listed, and the
// steps left out are counted. An empty frontier names no step action.
func workflowFrontierRemedy(plan *WorkflowStepPlan) string {
	if plan == nil {
		return "the workflow has no plan, so no frontier step declares an action; reread the workflow plan"
	}
	frontier := WorkflowStepPlanFrontier(*plan)
	if len(frontier) == 0 {
		if WorkflowStepPlanComplete(*plan) {
			return "every plan step is complete, so no frontier step declares an action; reread the workflow plan"
		}
		return "no plan step is on the frontier, so no frontier step declares an action; reread the workflow plan"
	}
	var remedy strings.Builder
	remedy.WriteString(workflowFrontierRemedyHead)
	for index, candidate := range frontier {
		entry := candidate.ID + " (" + strings.Join(workflowPlanStepActions(plan, candidate), ", ") + ")"
		if index > 0 {
			entry = ", " + entry
		}
		// Room stays for the count a later stop would add.
		reserve := 0
		if later := len(frontier) - index - 1; later > 0 {
			reserve = len(fmt.Sprintf(workflowFrontierOmittedNote, later))
		}
		if index > 0 && remedy.Len()+len(entry)+reserve+len(workflowFrontierRemedyTail) > workflowRemedyBudget {
			return remedy.String() + fmt.Sprintf(workflowFrontierOmittedNote, len(frontier)-index) + workflowFrontierRemedyTail
		}
		remedy.WriteString(entry)
	}
	return remedy.String() + workflowFrontierRemedyTail
}

// workflowUnreviewedStepRemedy answers a review record sent to a step that
// needs none. Admission has already placed the step on the frontier or among
// completed steps, and an unreviewed step with an attempt never reopens, so
// a step without attempts is completed without review fields and one with
// attempts needs nothing. A caller that wants to record a review reads
// steps[].reviewed from its latest pin or the resume read to find a reviewed
// step.
func workflowUnreviewedStepRemedy(step WorkflowPlanStep) string {
	const findReviewed = "to record a review, target a reviewed step: read steps[].reviewed from the latest work pin or concord_work_trace.resume"
	if len(step.Attempts) == 0 {
		return fmt.Sprintf("step %q does not require review: record its completion with complete_step, supplying step_id %q and note, and omit reviewer, result, commit, and link; the step's other completion prerequisites still apply; %s", step.ID, step.ID, findReviewed)
	}
	return fmt.Sprintf("step %q is complete and requires no review; %s", step.ID, findReviewed)
}

func workflowActionPreflightTx(ctx context.Context, tx *sql.Tx, request WorkflowActionPreflightRequest) (WorkflowActionDefinition, error) {
	return workflowActionPreflightCoreTx(ctx, tx, request, true)
}

func workflowActionPreflightCoreTx(ctx context.Context, tx *sql.Tx, request WorkflowActionPreflightRequest, checkConfirmation bool) (WorkflowActionDefinition, error) {
	action, plan, currentStep, err := workflowPlanActionAdmissionTx(ctx, tx, request.WorkID, request.ExpectedVersion, request.ActionID, request.Payload)
	if err != nil {
		return action, err
	}
	if request.StepID != "" && request.StepID != currentStep {
		return action, newFailure(KindIllegalLifecycleTransition, "workflow_action_preflight", "workflow action request does not match the current plan step", false, "reread the workflow plan")
	}
	if err := ValidateWorkflowActor(request.Actor); err != nil {
		return action, err
	}
	if _, err := WorkflowActorRef(request.Actor); err != nil {
		return action, err
	}
	if checkConfirmation && request.ActionID == "confirm_premise" {
		fields, err := workflowActionObject(request.Payload)
		if err != nil {
			return action, err
		}
		actor, err := WorkflowActorRef(request.Actor)
		if err != nil {
			return action, err
		}
		if _, err := workflowConfirmationAdmissionTx(ctx, tx, plan.Type, request.WorkID, actor, fields, &request.Actor); err != nil {
			return action, err
		}
	}
	return action, nil
}

// workflowLivePayloadSchemaDocument resolves declared schema references
// against the generated public authoring document.
func workflowLivePayloadSchemaDocument() map[string]any {
	return payloadschema.Document()
}

func validateWorkflowPayloadStructure(actionID string, definitionFields []WorkflowPayloadField, allowed map[string]WorkflowPayloadField, fields map[string]json.RawMessage) error {
	// The structural scan runs before any per-field value check and refuses
	// once for the whole object: missing required fields in declared order,
	// then undeclared fields sorted by name, each segment keeping the
	// per-field message. A payload missing N fields therefore costs one
	// retry, not N, and the sorted undeclared walk reports the same fields
	// in the same order on every run.
	required := make([]string, 0)
	for _, field := range definitionFields {
		if field.Required {
			required = append(required, field.Name)
		}
	}
	missing, undeclared := payloadschema.ObjectFieldNames(fields, required, func(name string) bool {
		_, ok := allowed[name]
		return ok
	})
	if len(missing) > 0 || len(undeclared) > 0 {
		segments := make([]string, 0)
		for _, name := range missing {
			segments = append(segments, fmt.Sprintf("workflow action payload field %q is required for action %q", name, actionID))
		}
		for _, name := range undeclared {
			segments = append(segments, fmt.Sprintf("workflow action payload field %q is not declared for action %q", name, actionID))
		}
		remedy := "supply every required registered action field"
		if len(undeclared) > 0 {
			if len(missing) > 0 {
				remedy = "supply every required registered action field and use only fields declared by the pinned definition"
			} else {
				remedy = "use only fields declared by the pinned definition"
			}
		}
		return newFailure(KindInvalidPayload, "workflow_action_preflight", strings.Join(segments, "; "), false, remedy)
	}
	return nil
}

func validateEvidenceBindingReferences(actionID string, fields map[string]json.RawMessage) error {
	if actionID != "bind_evidence" {
		return nil
	}
	for _, name := range []string{"evidence_ref", "immutable_subject_ref"} {
		raw, present := fields[name]
		if !present {
			continue
		}
		var value string
		if json.Unmarshal(raw, &value) != nil || !ValidReference(value) {
			return newFailure(KindInvalidPayload, "workflow_action_preflight", fmt.Sprintf("workflow action payload field %q must satisfy the reference rule: 2 to 128 bytes with no Unicode White_Space", name), false, "supply a bounded reference with no Unicode White_Space")
		}
	}
	return nil
}

// validateWorkflowPayloadSchema enforces the structure a payload field already
// declares by name. The registry carries schema_ref for its object and array
// fields, and the agent boundary resolves the same schema, so one declaration
// has one enforcement authority and every refusal is one a published contract
// states.
//
// The document argument is the public authoring document. A declared name
// that the document does not carry fails closed. A declaration pointing at a schema
// nobody generated enforces nothing, and silently passing it would admit a
// payload no contract checked.
func validateWorkflowPayloadSchema(document map[string]any, field WorkflowPayloadField, raw json.RawMessage) error {
	if len(raw) == 0 {
		return nil
	}
	// item_ref names the contract for each element. For a string list it
	// selects a built-in item kind, which validWorkflowPayloadListItem already
	// applied; for an array it names a generated schema.
	if field.ValueType == PayloadArray && field.ItemRef != "" {
		return validateWorkflowPayloadItems(document, field, raw)
	}
	if field.SchemaRef == "" {
		return nil
	}
	if !payloadschema.HasIn(document, field.SchemaRef) {
		return newFailure(KindInvalidPayload, "workflow_action_preflight", fmt.Sprintf("workflow action payload field %q declares schema %q, which is not generated", field.Name, field.SchemaRef), false, "regenerate the payload contracts or correct the declared schema reference")
	}
	// An array field frozen before item_ref could name a generated schema
	// describing one element rather than the whole value; those definitions
	// cannot be edited, so the element reading is preserved for them. A
	// definition written now chooses which it means by item_ref or schema_ref.
	if field.ValueType == PayloadArray && !payloadschema.DescribesArrayIn(document, field.SchemaRef) {
		return validateWorkflowPayloadItems(document, WorkflowPayloadField{Name: field.Name, ValueType: PayloadArray, ItemRef: field.SchemaRef}, raw)
	}
	if err := payloadschema.ValidateInDocument(document, field.SchemaRef, raw); err != nil {
		return newFailure(KindInvalidPayload, "workflow_action_preflight", fmt.Sprintf("workflow action payload field %q does not satisfy its declared schema %q: %v", field.Name, field.SchemaRef, err), false, "supply a value the declared field schema accepts")
	}
	return nil
}

// validateWorkflowPayloadItems checks every element of an array field against
// the schema its item reference names.
func validateWorkflowPayloadItems(document map[string]any, field WorkflowPayloadField, raw json.RawMessage) error {
	if !payloadschema.HasIn(document, field.ItemRef) {
		return newFailure(KindInvalidPayload, "workflow_action_preflight", fmt.Sprintf("workflow action payload field %q declares item schema %q, which is not generated", field.Name, field.ItemRef), false, "regenerate the payload contracts or correct the declared item schema reference")
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return newFailure(KindInvalidPayload, "workflow_action_preflight", fmt.Sprintf("workflow action payload field %q is not one JSON array", field.Name), false, "supply the declared action field type and bounds")
	}
	for index, item := range items {
		if err := payloadschema.ValidateInDocument(document, field.ItemRef, item); err != nil {
			return newFailure(KindInvalidPayload, "workflow_action_preflight", fmt.Sprintf("workflow action payload field %q item %d does not satisfy its declared schema %q: %v", field.Name, index, field.ItemRef, err), false, "supply items the declared item schema accepts")
		}
	}
	return nil
}

// validateWorkflowPayloadValue enforces the declared value type and bounds
// against the generated public authoring document.
func validateWorkflowPayloadValue(field WorkflowPayloadField, raw json.RawMessage) bool {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) != nil {
		return false
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return false
	}
	switch field.ValueType {
	case PayloadString, PayloadRef, PayloadDigest:
		return validateWorkflowPayloadText(field, value)
	case PayloadStringList:
		return validateWorkflowPayloadStringList(field, value)
	case PayloadInteger:
		return validateWorkflowPayloadInteger(field, value)
	case PayloadBoolean:
		_, ok := value.(bool)
		return ok
	case PayloadObject:
		// An object field must decode to exactly one strict JSON
		// object. UseNumber above preserves numeric literals, so the
		// decoded form is map[string]any (with json.Number values); any
		// other JSON type — array, scalar, null — fails closed. Structural
		// bounds beyond object-ness live in the contract schema, which
		// the generator embeds; this gate only enforces the registry's
		// declaration that the value is one object.
		_, ok := value.(map[string]any)
		return ok
	case PayloadArray:
		values, ok := value.([]any)
		if !ok {
			return false
		}
		return (field.MinItems == nil || int64(len(values)) >= *field.MinItems) && (field.MaxItems == nil || int64(len(values)) <= *field.MaxItems)
	default:
		return false
	}
}

func validateWorkflowPayloadText(field WorkflowPayloadField, value any) bool {
	text, ok := value.(string)
	if !ok {
		return false
	}
	if field.ValueType == PayloadRef && !ValidReference(text) {
		return false
	}
	if field.ValueType == PayloadDigest && !workflowDigestPattern.MatchString(text) {
		return false
	}
	if field.NonBlank && strings.TrimSpace(text) == "" || slices.Contains(field.Forbidden, text) {
		return false
	}
	if len(field.Enum) != 0 && !slices.Contains(field.Enum, text) {
		return false
	}
	// String bounds count UTF-8 bytes, not runes: every enforcing
	// workflowString guard counts bytes, so the declared limits carry
	// the enforcing owner's unit and a schema-bound payload cannot be
	// refused by a deeper guard for length alone. JSON Schema
	// minLength/maxLength count code points — that published
	// representation limit is recorded beside the corpus tests.
	if field.MinLength != nil && int64(len(text)) < *field.MinLength || field.MaxLength != nil && int64(len(text)) > *field.MaxLength {
		return false
	}
	return true
}

func validateWorkflowPayloadStringList(field WorkflowPayloadField, value any) bool {
	values, ok := value.([]any)
	if !ok {
		return false
	}
	if field.MinItems != nil && int64(len(values)) < *field.MinItems || field.MaxItems != nil && int64(len(values)) > *field.MaxItems {
		return false
	}
	seen := make(map[string]struct{}, len(values))
	for _, item := range values {
		text, ok := item.(string)
		if !ok || !validWorkflowPayloadListItem(field.ItemRef, text) || len(field.Enum) != 0 && !slices.Contains(field.Enum, text) {
			return false
		}
		count := int64(len([]rune(text)))
		if field.ItemMinCodePoints != nil && count < *field.ItemMinCodePoints || field.ItemMaxCodePoints != nil && count > *field.ItemMaxCodePoints {
			return false
		}
		if _, exists := seen[text]; exists {
			return false
		}
		seen[text] = struct{}{}
	}
	return true
}

func validateWorkflowPayloadInteger(field WorkflowPayloadField, value any) bool {
	number, ok := value.(json.Number)
	if !ok {
		return false
	}
	integer, err := number.Int64()
	if err != nil || integer < -2147483648 || integer > 2147483647 {
		return false
	}
	if field.Minimum != nil && integer < *field.Minimum || field.Maximum != nil && integer > *field.Maximum {
		return false
	}
	return true
}

func validWorkflowPayloadListItem(itemRef, value string) bool {
	switch itemRef {
	case "law_id":
		runes := []rune(value)
		return len(runes) >= 2 && len(runes) <= 256 && !unicode.IsSpace(runes[0]) && !unicode.IsSpace(runes[len(runes)-1])
	case "clarification_answer_text":
		return validWorkflowProseItem(value, 2048)
	case "", "reference":
		return ValidReference(value)
	default:
		document := payloadschema.Document()
		if !payloadschema.HasIn(document, itemRef) {
			return false
		}
		raw, err := json.Marshal(value)
		return err == nil && payloadschema.ValidateInDocument(document, itemRef, raw) == nil
	}
}

func validWorkflowProseItem(value string, upper int) bool {
	return len([]rune(value)) >= 1 && len([]rune(value)) <= upper && strings.TrimSpace(value) != ""
}
