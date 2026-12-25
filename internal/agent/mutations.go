package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/sharper-flow/concord/internal/agentcontract"
	"github.com/sharper-flow/concord/internal/payloadschema"
	"github.com/sharper-flow/concord/internal/store"
)

type mutationMembership struct {
	ProjectID string `json:"project_id"`
	Role      string `json:"role"`
}
type captureMutationInput struct {
	Title           string   `json:"title"`
	Task            *string  `json:"task"`
	Kind            string   `json:"kind"`
	ProjectIDs      []string `json:"project_ids"`
	HumanKey        string   `json:"human_key"`
	RemoteIssueUUID string   `json:"remote_issue_uuid"`
	URL             string   `json:"url"`
	IdempotencyKey  string   `json:"idempotency_key"`
}
type reviseMutationInput struct {
	Contract        json.RawMessage             `json:"contract"`
	WorkID          string                      `json:"work_id"`
	ExpectedVersion int64                       `json:"expected_version"`
	Title           string                      `json:"title"`
	Task            *string                     `json:"task"`
	Kind            string                      `json:"kind"`
	Reason          string                      `json:"reason"`
	IdempotencyKey  string                      `json:"idempotency_key"`
	Evidence        []agentcontract.EvidenceRef `json:"evidence"`
}
type lifecycleMutationInput struct {
	WorkID          string                      `json:"work_id"`
	ExpectedVersion int64                       `json:"expected_version"`
	Target          string                      `json:"target"`
	Reason          string                      `json:"reason"`
	IdempotencyKey  string                      `json:"idempotency_key"`
	Evidence        []agentcontract.EvidenceRef `json:"evidence"`
}

type workRemovalMutationInput struct {
	OperationID           string                           `json:"operation_id"`
	IdempotencyKey        string                           `json:"idempotency_key"`
	WorkID                string                           `json:"work_id"`
	ExpectedVersion       int64                            `json:"expected_version"`
	Reason                string                           `json:"reason"`
	Actor                 string                           `json:"actor"`
	ProductID             string                           `json:"product_id"`
	Handoff               store.WorkRemovalHandoff         `json:"handoff"`
	Linear                *store.LinearHandoffConfirmation `json:"linear"`
	ExecutionRelinquished bool                             `json:"execution_relinquished"`
	WritesReconciled      bool                             `json:"writes_reconciled"`
	EffectsReconciled     bool                             `json:"effects_reconciled"`
	DependenciesResolved  bool                             `json:"dependencies_resolved"`
	ArtifactsVerified     bool                             `json:"artifacts_verified"`
}

type issueLinkRecordInput struct {
	WorkID          string `json:"work_id"`
	HumanKey        string `json:"human_key"`
	RemoteIssueUUID string `json:"remote_issue_uuid"`
	URL             string `json:"url"`
	IdempotencyKey  string `json:"idempotency_key"`
}
type actionMutationInput struct {
	WorkID          string                      `json:"work_id"`
	ExpectedVersion int64                       `json:"expected_version"`
	ActionID        string                      `json:"action_id"`
	Fields          json.RawMessage             `json:"fields"`
	IdempotencyKey  string                      `json:"idempotency_key"`
	Evidence        []agentcontract.EvidenceRef `json:"evidence"`
}
type membershipsMutationInput struct {
	WorkID          string               `json:"work_id"`
	ExpectedVersion int64                `json:"expected_version"`
	Memberships     []mutationMembership `json:"memberships"`
	IdempotencyKey  string               `json:"idempotency_key"`
}

type resolveOverlapMutationInput struct {
	FromWorkID          string `json:"from_work_id"`
	ToWorkID            string `json:"to_work_id"`
	FromExpectedVersion int64  `json:"from_expected_version"`
	ToExpectedVersion   int64  `json:"to_expected_version"`
	FromContractVersion int64  `json:"from_contract_version"`
	ToContractVersion   int64  `json:"to_contract_version"`
	ResolutionKind      string `json:"resolution_kind"`
	Reason              string `json:"reason"`
	IdempotencyKey      string `json:"idempotency_key"`
}

type mutationEffect func(context.Context, *store.Transaction, Authority) (json.RawMessage, []string, []agentcontract.ChangedRef, error)

func (r runtime) replayMutationBeforeScope(ctx context.Context, base agentcontract.Envelope, raw []byte, grant Authority, op agentcontract.ContractOperation) (agentcontract.Envelope, bool, error) {
	// project_handoff_consume replays state-driven: its recorded success
	// goes stale when its bind names another receiving session or the active
	// contract moved on. Every replay must reach the planner and re-read the
	// recorded state inside the transaction.
	if op.ID == "concord_work_transition.project_handoff_consume" {
		return agentcontract.Envelope{}, false, nil
	}
	key := idempotencyKey(raw)
	if key == "" {
		return agentcontract.Envelope{}, false, nil
	}
	digest := mutationDigest(r.Tool, r.Operation, r.Envelope, raw)
	idempotency := store.MutationIdempotencyKey{PrincipalRef: grant.PrincipalRef, Tool: r.Tool, OperationKind: r.Operation, IdempotencyKey: key}
	record, found, err := r.Store.LookupMutationIdempotency(ctx, idempotency)
	if err != nil {
		return agentcontract.Envelope{}, false, err
	}
	if !found {
		return agentcontract.Envelope{}, false, nil
	}
	storedDigest, scopeJSON := record.CanonicalDigest, record.AuthorizedScopeSnapshot
	if storedDigest != digest {
		return coreError(base, "idempotency_conflict", "idempotency key was reused with a different canonical request", "retry_same_request", false), true, nil
	}
	authorizedScope, scopeErr := authorizedScopeFromSnapshot(scopeJSON)
	if scopeErr != nil {
		return coreError(base, "unauthorized", "stored mutation scope is unreadable and cannot be re-authorized", "contact_operator", false), true, nil
	}
	if !scopeWithinAuthority(authorizedScope, grant) {
		return coreError(base, "unauthorized", "original mutation scope is no longer authorized by the current grant", "contact_operator", false), true, nil
	}
	if r.Tool == "concord_work_transition" && r.Operation == "lifecycle" {
		present, err := hasMutationResponse(scopeJSON)
		if err == nil && !present {
			var input lifecycleMutationInput
			if err := decodeOperationInput(raw, &input); err != nil {
				return incompleteMutationResponse(base, "committed lifecycle request is unreadable; contact the operator before retrying the same request"), true, nil
			}
		}
	}
	// The replay acknowledges the original authority, not only its observation
	// count. The operation's declared replay baseline and the persisted
	// durability binding select FULL; records without that binding use FULL
	// conservatively when a replay could repeat an external effect.
	declaredDurability, durabilityErr := mutationDurabilityFor(op)
	if durabilityErr != nil {
		return coreError(base, "invariant_violation", durabilityErr.Error(), "contact_operator", false), true, nil
	}
	durable, durabilityErr := mutationReplayDurability(declaredDurability.replay, authorizedScope, r.Envelope.SelectedProductID)
	if durabilityErr != nil {
		return coreError(base, "invariant_violation", durabilityErr.Error(), "contact_operator", false), true, nil
	}
	return r.replayAuthorizedMutation(ctx, base, op, record, authorizedScope, idempotency, durable)
}

func mutationReplayDurability(durable bool, authorizedScope map[string]any, selectedProduct string) (bool, error) {
	if rawDurability, present := authorizedScope["durable_commit"]; present {
		committedDurably, valid := rawDurability.(bool)
		if !valid {
			return false, errors.New("stored mutation durability binding is malformed")
		}
		durable = durable || committedDurably
	}
	// A replayed mutation that recorded a cross-Product binding stays
	// durable: a Product in the stored scope other than the selected one
	// marks the effect cross-Product.
	if products, present := authorizedScope["product_ids"].([]any); present && selectedProduct != "" {
		for _, rawProduct := range products {
			product, valid := rawProduct.(string)
			if !valid || product == "" {
				return false, errors.New("stored mutation Product binding is malformed")
			}
			if product != selectedProduct {
				durable = true
			}
		}
	}
	return durable, nil
}

func (r runtime) replayAuthorizedMutation(ctx context.Context, base agentcontract.Envelope, op agentcontract.ContractOperation, record store.MutationIdempotencyRecord, authorizedScope map[string]any, idempotency store.MutationIdempotencyKey, durable bool) (agentcontract.Envelope, bool, error) {
	var response agentcontract.Envelope
	if op.ID == "concord_work_transition.workflow_action" {
		if err := r.Store.Transact(ctx, func(tx *store.Transaction) error {
			var err error
			response, err = r.recordedMutationResultTx(ctx, tx, base, record, authorizedScope)
			return err
		}); err != nil {
			return agentcontract.Envelope{}, false, err
		}
	} else {
		response = r.recordedMutationResult(base, record)
	}
	if response.Outcome == agentcontract.OutcomeError {
		return response, true, nil
	}
	return r.finishMutationReplay(ctx, response, idempotency, durable)
}

func (r runtime) finishMutationReplay(ctx context.Context, response agentcontract.Envelope, key store.MutationIdempotencyKey, durable bool) (agentcontract.Envelope, bool, error) {
	if !durable {
		return response, true, nil
	}
	observed := r.Authority.now()
	// Consequential replay acknowledges the cached effect and every earlier
	// commit. The metadata update supplies a durable write without repeating
	// the business operation.
	err := r.Store.TransactDurable(ctx, func(tx *store.Transaction) error {
		return store.TouchMutationIdempotencyTx(ctx, tx, key, observed)
	})
	if err != nil {
		return agentcontract.Envelope{}, false, err
	}
	return response, true, nil
}

func scopeFromMap(scope map[string]any) *agentcontract.Scope {
	if scope == nil {
		return nil
	}
	result := &agentcontract.Scope{}
	if value, ok := scope["product_id"].(string); ok {
		result.ProductID = value
	}
	// product_ids is authorization bookkeeping, not part of the retained scope.
	// Normalize repeated identities in the retained scope lists.
	result.ProjectIDs = scopeListValues(scope["project_ids"])
	result.WorkIDs = scopeListValues(scope["work_ids"])
	if value, ok := scope["scope_version"].(string); ok {
		result.ScopeVersion = value
	}
	return result
}

// evidenceBindingFamily names the actions that bind caller-supplied evidence.
// The default fill and consistency refusal share this list.
func evidenceBindingFamily(actionID string) bool {
	switch actionID {
	case "bind_evidence", "record_report":
		return true
	default:
		return false
	}
}

// withEvidenceKindDefault carries the caller-supplied evidence kind into the
// payload of the evidence-binding action family when the fields omit it. The
// store derives the durable event's evidence_kind from the payload alone, so
// without this mapping a commit-kind evidence array silently records as
// verification and premise confirmation reads the kind as unbound. The default
// applies only when the array states one kind: an array carrying several
// kinds threads them per entry into the store, and stamping the first kind
// into the fields would contradict the rest and refuse the binding.
func withEvidenceKindDefault(actionID string, payload json.RawMessage, evidence []agentcontract.EvidenceRef) json.RawMessage {
	if !evidenceBindingFamily(actionID) {
		return payload
	}
	kind := ""
	for _, entry := range evidence {
		if entry.Kind == "" {
			continue
		}
		if kind == "" {
			kind = entry.Kind
		} else if entry.Kind != kind {
			return payload
		}
	}
	if kind == "" || len(payload) == 0 {
		return payload
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil || fields == nil {
		return payload
	}
	if _, present := fields["evidence_kind"]; present {
		return payload
	}
	kindJSON, err := json.Marshal(kind)
	if err != nil {
		return payload
	}
	fields["evidence_kind"] = kindJSON
	encoded, err := json.Marshal(fields)
	if err != nil {
		return payload
	}
	return encoded
}

// validateEvidenceKindBinding refuses different kinds under different
// locators and an explicit fields.evidence_kind that contradicts an entry.
// A bind accepts one subject per call; the store also refuses multiple
// subjects when their kinds match. One subject may bind an event per kind.
func validateEvidenceKindBinding(actionID string, payload json.RawMessage, evidence []agentcontract.EvidenceRef) error {
	if !evidenceBindingFamily(actionID) || len(evidence) == 0 {
		return nil
	}
	for i, entry := range evidence {
		if entry.Kind == "" {
			continue
		}
		for _, prior := range evidence[:i] {
			if prior.Kind != "" && entry.Kind != prior.Kind && entry.Locator != prior.Locator {
				return fmt.Errorf("evidence array carries more than one kind (%s at %q, %s at %q); split the submission into one bind per subject, and in each bind omit fields.evidence_kind unless every entry carries that kind", prior.Kind, prior.Locator, entry.Kind, entry.Locator)
			}
		}
	}
	if len(payload) == 0 {
		return nil
	}
	var fields struct {
		EvidenceKind string `json:"evidence_kind"`
	}
	if err := json.Unmarshal(payload, &fields); err != nil || fields.EvidenceKind == "" {
		return nil
	}
	for _, entry := range evidence {
		if entry.Kind != "" && entry.Kind != fields.EvidenceKind {
			return fmt.Errorf("fields.evidence_kind %q contradicts evidence array kind %q at %q; a bind accepts one immutable subject per call, so split the submission into one bind per subject when it names more than one, and in each bind omit fields.evidence_kind so each entry binds under its own kind, or keep it only when every entry kind in that bind matches fields.evidence_kind", fields.EvidenceKind, entry.Kind, entry.Locator)
		}
	}
	return nil
}

func workflowActionFields(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return json.RawMessage(`{}`), nil
	}
	if err := payloadschema.ValidateUniqueJSON(raw); err != nil {
		return nil, err
	}
	var object map[string]json.RawMessage
	if err := decodeOperationInput(raw, &object); err == nil && object != nil {
		return raw, nil
	}
	var fields []struct {
		Name  string          `json:"name"`
		Value json.RawMessage `json:"value"`
	}
	if err := decodeOperationInput(raw, &fields); err != nil {
		return nil, fmt.Errorf("workflow action fields must be a strict object or field list: %w", err)
	}
	object = make(map[string]json.RawMessage, len(fields))
	for _, field := range fields {
		if field.Name == "" {
			return nil, errors.New("workflow action field name is required")
		}
		if _, exists := object[field.Name]; exists {
			return nil, fmt.Errorf("workflow action field %q is duplicated", field.Name)
		}
		if field.Name == "payload" {
			var encoded string
			var payloadObject map[string]json.RawMessage
			if json.Unmarshal(field.Value, &encoded) == nil && json.Unmarshal([]byte(encoded), &payloadObject) == nil {
				field.Value, _ = json.Marshal(payloadObject)
			}
		}
		object[field.Name] = field.Value
	}
	encoded, err := json.Marshal(object)
	if err != nil {
		return nil, err
	}
	return encoded, nil
}

func (r runtime) replayWorkflowActionTx(ctx context.Context, tx *store.Transaction, base agentcontract.Envelope, prior store.MutationIdempotencyRecord, scope map[string]any) (agentcontract.Envelope, error) {
	operation, err := store.OperationResultTx(ctx, tx, prior.OperationID)
	if err != nil {
		var failure *store.Failure
		if errors.As(err, &failure) && !failure.RetrySafe && failure.Kind == store.KindProjectionNotFound {
			return unrecoverableMutationResult(base, "durable workflow result owner was not retained", scopeListValues(scope["work_ids"])), nil
		}
		if errors.As(err, &failure) && !failure.RetrySafe && (failure.Kind == store.KindSchemaUnsupported || failure.Kind == store.KindUnavailable || failure.Kind == store.KindInvalidOperation) {
			return incompleteMutationResponse(base, "durable workflow result is unavailable; contact the operator before retrying the same request"), nil
		}
		return agentcontract.Envelope{}, err
	}
	if err := agentcontract.ValidateOperationPayload(base.Tool, base.Operation, json.RawMessage(operation.ResultPayload), true); err != nil {
		response := coreError(base, "malformed_response", fmt.Sprintf("durable workflow result is not a valid current result: %v", err), "contact_operator", false)
		response.Error.EffectState = agentcontract.EffectPossible
		return response, nil
	}
	if present, err := hasMutationResponse(prior.AuthorizedScopeSnapshot); err == nil && !present {
		if !missingLegacyIndexDocument(prior.ResultPayload) {
			return r.legacyWorkflowIndexResult(base, prior, operation), nil
		}
		return r.legacyWorkflowResult(base, operation), nil
	}
	return r.recordedMutationResult(base, prior), nil
}

// recordedMutationResultTx renders a recorded result for an in-transaction
// replay. Workflow actions render from their durable operation result.
func (r runtime) recordedMutationResultTx(ctx context.Context, tx *store.Transaction, base agentcontract.Envelope, prior store.MutationIdempotencyRecord, scope map[string]any) (agentcontract.Envelope, error) {
	if r.Tool == "concord_work_transition" && r.Operation == "workflow_action" {
		return r.replayWorkflowActionTx(ctx, tx, base, prior, scope)
	}
	return r.recordedMutationResult(base, prior), nil
}

// knowledgeSourceProofForAction prepares the knowledge-source proof the
// action verifies inside its transaction (store.PrepareWorkflowActionProof).
// It runs after replay and approval admission, with
// no transaction open. A non-nil envelope carries the refusal.
func (r runtime) knowledgeSourceProofForAction(ctx context.Context, base agentcontract.Envelope, actionID, workID string, payload json.RawMessage) (context.Context, *agentcontract.Envelope) {
	verifiedCtx, proofErr := r.Store.PrepareWorkflowActionProof(ctx, actionID, workID, payload)
	if proofErr != nil {
		refusal := failureEnvelope(base, proofErr)
		return ctx, &refusal
	}
	return verifiedCtx, nil
}

type workflowActionAdmission struct {
	in        actionMutationInput
	preflight store.WorkflowActionPreflightRequest
	action    store.WorkflowActionDefinition
}

type stateAdmissionHook func(context.Context, runtime, agentcontract.Envelope, []byte, Authority, agentcontract.ContractOperation) (*workflowActionAdmission, *agentcontract.Envelope)

func mutationStateAdmission(op agentcontract.ContractOperation) stateAdmissionHook {
	if op.ID == "concord_work_transition.workflow_action" {
		return admitWorkflowAction
	}
	return nil
}

func admitWorkflowAction(ctx context.Context, r runtime, base agentcontract.Envelope, raw []byte, actor Authority, op agentcontract.ContractOperation) (*workflowActionAdmission, *agentcontract.Envelope) {
	refuse := func(err error) (*workflowActionAdmission, *agentcontract.Envelope) {
		out := failureEnvelope(base, err)
		return nil, &out
	}
	var in actionMutationInput
	if err := decodeOperationInput(raw, &in); err != nil {
		return refuse(newRuntimeFailure("invalid_input", err.Error(), "", false))
	}
	if len(in.WorkID) < 2 || len(in.WorkID) > 128 {
		return refuse(newRuntimeFailure("invalid_input", "workflow action work_id is malformed", "", false))
	}
	if err := r.Store.RequireActionableWork(ctx, in.WorkID, "workflow_action"); err != nil {
		return refuse(err)
	}
	payload, err := workflowActionFields(in.Fields)
	if err != nil {
		return refuse(newRuntimeFailure("invalid_input", err.Error(), "", false))
	}
	payload = withEvidenceKindDefault(in.ActionID, payload, in.Evidence)
	if err := validateEvidenceKindBinding(in.ActionID, payload, in.Evidence); err != nil {
		return refuse(newRuntimeFailure("invalid_input", err.Error(), "", false))
	}
	if in.ActionID == "approve_contract" {
		// The approval's architecture binding is verified inside the mutation
		// transaction, so a registry rebuild must happen here: the store pools one
		// connection, which that transaction would hold.
		if err := r.Store.EnsureWorkProductKnowledgeFresh(ctx, in.WorkID); err != nil {
			return refuse(err)
		}
	}
	preflight := store.WorkflowActionPreflightRequest{WorkID: in.WorkID, ExpectedVersion: in.ExpectedVersion, ActionID: in.ActionID, Payload: payload, Actor: store.WorkflowActor{PrincipalRef: actor.PrincipalRef, ClientRef: actor.ClientRef, AgentRef: actor.AgentRef, SessionRef: actor.SessionRef, ActorClass: store.ActorAgent}, SessionProjectID: r.Envelope.AmbientProjectID}
	action, err := store.WorkflowActionDefinitionFor(ctx, r.Store, preflight)
	if err != nil {
		// A concurrent identical request can commit after the pre-scope replay
		// lookup and close this state-derived action; recheck the receipt once.
		if replay, handled, replayErr := r.replayMutationBeforeScope(ctx, base, raw, actor, op); replayErr != nil {
			return refuse(replayErr)
		} else if handled {
			return nil, &replay
		}
		return refuse(err)
	}
	return &workflowActionAdmission{in: in, preflight: preflight, action: action}, nil
}

func workKindMutationRefusal(kind string, allowed bool, fallback string) (string, bool) {
	if allowed {
		return "", false
	}
	message, _, ok := store.WorkKindRefusalFor(kind)
	if ok {
		return message, true
	}
	return fallback, true
}

// mutationPlan carries what one operation handler prepares for the common
// executor: the scope, next intents, and transactional effect, plus optional
// overrides of the executor's defaults.
type mutationPlan struct {
	scope   map[string]any
	intents []agentcontract.NextIntent
	effect  mutationEffect
	// capability replaces the operation's declared capability for the
	// in-transaction authorization. Empty keeps the declaration.
	capability agentcontract.Capability
	// operationID names the retained operation. Empty derives it from the
	// request digest.
	operationID string
	// proofCtx carries the knowledge-source proof the handler verified
	// before any transaction. Nil lets the executor prepare the work-law
	// proof itself.
	proofCtx context.Context
	// runner owns the transaction that runs the replay, admission, and
	// apply phases. Nil runs them under the executor's own transaction.
	runner func(context.Context, *mutationExecution) error
	// plannedInitialDurability is the optional initial-durability fact a
	// planner raises from its own consequence branch. Nil leaves the
	// operation's declared baseline in force.
	plannedInitialDurability *bool
}

func newMutationPlan(envelope CallEnvelope) *mutationPlan {
	return &mutationPlan{
		scope: map[string]any{"product_id": envelope.SelectedProductID, "project_ids": []string{envelope.AmbientProjectID}, "scope_version": envelope.ScopeVersion},
	}
}

// declareInitialDurability records the executor's initial-durability fact.
// Only the operation's actual consequence branch supplies it.
func (plan *mutationPlan) declareInitialDurability(durable bool) {
	plan.plannedInitialDurability = &durable
}

// planCapture plans concord_work_define.capture.
func (r runtime) planCapture(ctx context.Context, base agentcontract.Envelope, raw []byte, digest string, _ Authority, _ agentcontract.ContractOperation, plan *mutationPlan) (agentcontract.Envelope, error, bool) {
	var in captureMutationInput
	if err := decodeOperationInput(raw, &in); err != nil {
		return base, err, true
	}
	if message, refused := workKindMutationRefusal(in.Kind, store.WorkKindAgentCaptureAllowed(in.Kind), "work kind is not capturable"); refused {
		return coreError(base, "invalid_input", message, "reread_entities", false), nil, true
	}
	if len(in.ProjectIDs) == 0 {
		return coreError(base, "invalid_input", "capture requires at least one Project membership", "reread_entities", false), nil, true
	}
	workID := "work-" + digest[7:31]
	productsByProject, scopeErr := r.Store.ProductsForProjectIDs(ctx, in.ProjectIDs)
	if scopeErr != nil {
		return failureEnvelope(base, scopeErr), nil, true
	}
	productIDs := captureProductIDs(productsByProject)
	for _, product := range productIDs {
		if r.Envelope.SelectedProductID != "" && product != r.Envelope.SelectedProductID {
			plan.declareInitialDurability(true)
		}
	}
	plan.scope["project_ids"] = in.ProjectIDs
	plan.effect = func(ctx context.Context, tx *store.Transaction, grant Authority) (json.RawMessage, []string, []agentcontract.ChangedRef, error) {
		return r.applyCaptureTx(ctx, tx, grant, in, digest, workID)
	}
	return agentcontract.Envelope{}, nil, false
}

func captureProductIDs(productsByProject map[string][]string) []string {
	productIDs := make([]string, 0, len(productsByProject))
	seenProducts := make(map[string]struct{})
	for _, products := range productsByProject {
		for _, product := range products {
			if _, seen := seenProducts[product]; seen {
				continue
			}
			seenProducts[product] = struct{}{}
			productIDs = append(productIDs, product)
		}
	}
	return productIDs
}

func (r runtime) applyCaptureTx(ctx context.Context, tx *store.Transaction, grant Authority, in captureMutationInput, digest, workID string) (json.RawMessage, []string, []agentcontract.ChangedRef, error) {
	// The captured note rides the work.created payload into the same
	// intent_json.task projection a revise writes, so one call persists
	// the operator's instruction identically to a later revise.
	payloadFields := map[string]any{"work_kind": in.Kind, "title": in.Title}
	if in.Task != nil {
		payloadFields["task"] = *in.Task
	}
	payload, _ := json.Marshal(payloadFields)
	memberships := make([]storeMembership, len(in.ProjectIDs))
	for i, project := range in.ProjectIDs {
		role := "secondary"
		if i == 0 {
			role = "primary"
		}
		memberships[i] = storeMembership{ProjectID: project, Role: role}
	}
	membershipPayload, _ := json.Marshal(map[string]any{"memberships": memberships, "expected_version": 1, "resulting_version": 2})
	now := r.Authority.now()
	result, err := store.ApplyOperationTx(ctx, tx, store.Operation{Events: []store.Event{
		{EventID: digest + ":create", Kind: "work.created", SubjectType: store.SubjectWorkItem, SubjectID: workID, Actor: grant.PrincipalRef, OccurredAt: now, PayloadVersion: 4, Payload: payload},
		{EventID: digest + ":memberships", Kind: "work.memberships_replaced", SubjectType: store.SubjectWorkItem, SubjectID: workID, Actor: grant.PrincipalRef, OccurredAt: now, PayloadVersion: 1, Payload: membershipPayload},
	}, ExpectedVersions: map[store.SubjectRef]int64{store.VersionRef(store.SubjectWorkItem, workID): 0}})
	if err != nil {
		return nil, nil, nil, err
	}
	// The Linear issue identity the caller read from the Linear MCP server
	// rides the same transaction as the capture: the link row
	// is the only Linear identity carrier, and its one-live-item rule is
	// the collision gate.
	if _, err := store.RecordLinearIssueLinkTx(ctx, tx, store.LinearIssueLink{WorkID: workID, RemoteIssueUUID: in.RemoteIssueUUID, HumanKey: in.HumanKey, URL: in.URL}); err != nil {
		return nil, nil, nil, err
	}
	actor := store.WorkflowActor{PrincipalRef: grant.PrincipalRef, ClientRef: grant.ClientRef, AgentRef: grant.AgentRef, SessionRef: grant.SessionRef, ActorClass: store.ActorAgent}
	if err := store.InitializeWorkflowTx(ctx, tx, store.WorkflowInitializationRequest{WorkID: workID, Actor: actor, Now: now}); err != nil {
		return nil, nil, nil, err
	}
	eventIDs := result.EventIDs
	changed := []agentcontract.ChangedRef{{EntityKind: "work_item", ID: workID, Version: "3"}, {EntityKind: "linear_issue_link", ID: workID, Version: "1"}}
	return mutationPayload(changed), eventIDs, changed, nil
}

// planReviseIntent plans concord_work_define.revise_intent.
func (r runtime) planReviseIntent(ctx context.Context, base agentcontract.Envelope, raw []byte, digest string, _ Authority, _ agentcontract.ContractOperation, plan *mutationPlan) (agentcontract.Envelope, error, bool) {
	var in reviseMutationInput
	if err := decodeOperationInput(raw, &in); err != nil {
		return base, err, true
	}
	if message, refused := workKindMutationRefusal(in.Kind, store.WorkKindFoldReviseAllowed(in.Kind), "work kind cannot be revised"); refused {
		return coreError(base, "invalid_input", message, "reread_entities", false), nil, true
	}
	plan.scope["work_ids"] = []string{in.WorkID}
	verifiedCtx := ctx
	if in.Contract != nil {
		if err := r.Store.EnsureWorkProductKnowledgeFresh(ctx, in.WorkID); err != nil {
			return failureEnvelope(base, err), nil, true
		}
		var proofErr error
		verifiedCtx, proofErr = r.Store.EstablishKnowledgeSourceSetProof(ctx, in.WorkID)
		if proofErr != nil {
			return failureEnvelope(base, proofErr), nil, true
		}
	}
	plan.effect = func(ctx context.Context, tx *store.Transaction, grant Authority) (json.RawMessage, []string, []agentcontract.ChangedRef, error) {
		return r.applyReviseIntentTx(verifiedCtx, tx, grant, in, digest)
	}
	return agentcontract.Envelope{}, nil, false
}

func (r runtime) applyReviseIntentTx(ctx context.Context, tx *store.Transaction, grant Authority, in reviseMutationInput, digest string) (json.RawMessage, []string, []agentcontract.ChangedRef, error) {
	payloadFields := map[string]any{"title": in.Title, "kind": in.Kind, "reason": in.Reason, "evidence_refs": evidenceLocators(in.Evidence), "expected_version": in.ExpectedVersion, "resulting_version": in.ExpectedVersion + 1}
	actor := store.WorkflowActor{PrincipalRef: grant.PrincipalRef, ClientRef: grant.ClientRef, AgentRef: grant.AgentRef, SessionRef: grant.SessionRef, ActorClass: store.ActorAgent}
	eventActor := grant.PrincipalRef
	if in.Contract != nil {
		payloadFields["contract"] = in.Contract
		payloadFields["actor"] = actor
		var err error
		eventActor, err = store.WorkflowActorRef(actor)
		if err != nil {
			return nil, nil, nil, err
		}
	}
	if in.Task != nil {
		payloadFields["task"] = *in.Task
	}
	payload, _ := json.Marshal(payloadFields)
	result, err := store.ApplyOperationTx(ctx, tx, store.Operation{Events: []store.Event{{EventID: digest + ":revise", Kind: "work.intent_revised", SubjectType: store.SubjectWorkItem, SubjectID: in.WorkID, Actor: eventActor, OccurredAt: r.Authority.now(), PayloadVersion: 1, Payload: payload}}, ExpectedVersions: map[store.SubjectRef]int64{store.VersionRef(store.SubjectWorkItem, in.WorkID): in.ExpectedVersion}})
	if err != nil {
		return nil, nil, nil, err
	}
	changedVersion := in.ExpectedVersion + 1
	eventIDs := result.EventIDs
	changed := []agentcontract.ChangedRef{{EntityKind: "work_item", ID: in.WorkID, Version: strconv.FormatInt(changedVersion, 10)}}
	return mutationPayload(changed), eventIDs, changed, nil
}

// planLifecycle plans concord_work_transition.lifecycle.
func (r runtime) planLifecycle(_ context.Context, base agentcontract.Envelope, raw []byte, digest string, _ Authority, _ agentcontract.ContractOperation, plan *mutationPlan) (agentcontract.Envelope, error, bool) {
	var in lifecycleMutationInput
	if err := decodeOperationInput(raw, &in); err != nil {
		return base, err, true
	}
	if in.Target != "needed" && in.Target != "in_progress" && in.Target != "completed" && in.Target != "cancelled" && in.Target != "reopen" {
		return coreError(base, "invalid_input", "unknown lifecycle target "+in.Target, "reread_entities", false), nil, true
	}
	if in.Target == "completed" && !slices.ContainsFunc(in.Evidence, func(e agentcontract.EvidenceRef) bool { return e.Kind == "verification" }) {
		response := coreError(base, "missing_evidence", "completion requires verification evidence", "provide_evidence", false)
		response.Error.Details = map[string]any{"operation_digest": digest, "work_id": in.WorkID, "expected_version": in.ExpectedVersion, "required_kind": "verification"}
		return response, nil, true
	}
	terminalTarget := in.Target == "completed" || in.Target == "cancelled"
	plan.declareInitialDurability(terminalTarget)
	plan.scope["work_ids"] = []string{in.WorkID}
	plan.intents = []agentcontract.NextIntent{{Tool: "concord_work_browse", Operation: "list", QueryID: "PM1.Q3", ReasonCode: "refresh_work_version", RequiredFields: []string{"work_ids", "detail"}}}
	plan.effect = func(ctx context.Context, tx *store.Transaction, grant Authority) (json.RawMessage, []string, []agentcontract.ChangedRef, error) {
		from, err := currentLifecycle(ctx, tx, in.WorkID)
		if err != nil {
			return nil, nil, nil, err
		}
		kind := "work.transitioned"
		if in.Target == "reopen" {
			// The reopened fold invalidates the item's overlap resolutions.
			kind = "work.reopened"
		}
		payloadFields := map[string]any{"from": from, "reason": in.Reason, "evidence_refs": evidenceLocators(in.Evidence), "expected_version": in.ExpectedVersion, "resulting_version": in.ExpectedVersion + 1}
		if kind == "work.transitioned" {
			payloadFields["to"] = in.Target
		}
		payload, _ := json.Marshal(payloadFields)
		result, err := store.ApplyOperationTx(ctx, tx, store.Operation{Events: []store.Event{{EventID: digest + ":transition", Kind: kind, SubjectType: store.SubjectWorkItem, SubjectID: in.WorkID, Actor: grant.PrincipalRef, OccurredAt: r.Authority.now(), PayloadVersion: 1, Payload: payload}}, ExpectedVersions: map[store.SubjectRef]int64{store.VersionRef(store.SubjectWorkItem, in.WorkID): in.ExpectedVersion}})
		if err != nil {
			return nil, nil, nil, err
		}
		changed := []agentcontract.ChangedRef{{EntityKind: "work_item", ID: in.WorkID, Version: strconv.FormatInt(in.ExpectedVersion+1, 10)}}
		resultPayload := mutationPayload(changed)
		return resultPayload, result.EventIDs, changed, nil
	}
	return agentcontract.Envelope{}, nil, false
}

// planIssueLinkRecord plans concord_work_define.issue_link_record: record the
// Linear issue identity the agent read from the Linear MCP server on one work
// item. Concord makes no Linear call, and the record bumps no work version.
func (r runtime) planIssueLinkRecord(_ context.Context, base agentcontract.Envelope, raw []byte, _ string, _ Authority, _ agentcontract.ContractOperation, plan *mutationPlan) (agentcontract.Envelope, error, bool) {
	var in issueLinkRecordInput
	if err := decodeOperationInput(raw, &in); err != nil {
		return base, err, true
	}
	plan.scope["work_ids"] = []string{in.WorkID}
	plan.effect = func(ctx context.Context, tx *store.Transaction, grant Authority) (json.RawMessage, []string, []agentcontract.ChangedRef, error) {
		revision, err := store.RecordLinearIssueLinkTx(ctx, tx, store.LinearIssueLink{WorkID: in.WorkID, RemoteIssueUUID: in.RemoteIssueUUID, HumanKey: in.HumanKey, URL: in.URL})
		if err != nil {
			return nil, nil, nil, err
		}
		changed := []agentcontract.ChangedRef{{EntityKind: "linear_issue_link", ID: in.WorkID, Version: strconv.FormatInt(revision, 10)}}
		return mutationPayload(changed), []string{in.WorkID}, changed, nil
	}
	return agentcontract.Envelope{}, nil, false
}

// projectHandoffRecordInput is concord_work_transition.project_handoff_record.
// The source Project and source session resolve from the
// authenticated call context; the input only names the receiving Project and
// the handoff content.
type projectHandoffRecordInput struct {
	IdempotencyKey  string   `json:"idempotency_key"`
	WorkID          string   `json:"work_id"`
	TargetProjectID string   `json:"target_project_id"`
	BoundedJob      string   `json:"bounded_job"`
	NextAction      string   `json:"next_action"`
	Changes         []string `json:"changes"`
	Verification    []string `json:"verification"`
	ArtifactRefs    []string `json:"artifact_refs"`
	Blockers        []string `json:"blockers"`
}

// projectHandoffConsumeInput is concord_work_transition.project_handoff_consume.
// The consuming Project and session resolve from the authenticated call
// context; a caller that names them is ignored.
type projectHandoffConsumeInput struct {
	IdempotencyKey string `json:"idempotency_key"`
	WorkID         string `json:"work_id"`
	HandoffID      string `json:"handoff_id"`
}

// planProjectHandoffRecord plans the source side of the Project-session
// handoff. The artifact-preservation probe runs here, in the plan phase,
// BEFORE the mutation transaction opens: it is a git/filesystem fact, and
// the single-connection store cannot observe a subprocess parked inside a
// transaction. The probe runs in the session's host-reported worktree, the
// tree whose changes the session's departure could lose; the authority
// already refused the call unless that worktree resolves the ambient Project
// and is not the main checkout. Content drift inside the probed tree after
// the probe is not re-probeable inside a transaction; the retirement read
// re-proves preservation from the recorded references before any readiness.
func (r runtime) planProjectHandoffRecord(ctx context.Context, base agentcontract.Envelope, raw []byte, _ string, grant Authority, _ agentcontract.ContractOperation, plan *mutationPlan) (agentcontract.Envelope, error, bool) {
	var in projectHandoffRecordInput
	if err := decodeOperationInput(raw, &in); err != nil {
		return base, err, true
	}
	project := r.Envelope.AmbientProjectID
	if project == "" {
		return coreError(base, "unknown_scope", "project handoff record requires a resolved Project", "refresh_context", false), nil, true
	}
	if grant.SessionRef == "" || grant.Worktree == "" {
		return coreError(base, "unknown_scope", "project handoff record requires the session's authenticated session and linked worktree", "refresh_context", false), nil, true
	}
	if r.Store == nil {
		return coreError(base, "unreachable", "project handoff record requires the store authority", "contact_operator", true), nil, true
	}
	plan.scope["work_ids"] = []string{in.WorkID}
	plan.scope["project_ids"] = []string{project, in.TargetProjectID}
	plan.intents = []agentcontract.NextIntent{{Tool: "concord_work_trace", Operation: "project_retirement", QueryID: "CD-0182.R1", ReasonCode: "verify_handoff_recorded", RequiredFields: []string{"work_id"}}}
	req := store.RecordProjectHandoffRequest{
		WorkID: in.WorkID, SourceProjectID: project, TargetProjectID: in.TargetProjectID, SourceSessionRef: grant.SessionRef,
		BoundedJob: in.BoundedJob, Changes: in.Changes, Verification: in.Verification, ArtifactRefs: in.ArtifactRefs,
		Blockers: in.Blockers, NextAction: in.NextAction,
	}
	// Outside any transaction: the probe reads git and the artifact files.
	if err := store.VerifyProjectHandoffArtifactPreservation(ctx, grant.Worktree, in.ArtifactRefs); err != nil {
		return failureEnvelope(base, err), nil, true
	}
	plan.effect = func(ctx context.Context, tx *store.Transaction, grant Authority) (json.RawMessage, []string, []agentcontract.ChangedRef, error) {
		recorded, err := store.RecordProjectHandoffTx(ctx, tx, req)
		if err != nil {
			return nil, nil, nil, err
		}
		payload, err := json.Marshal(map[string]any{
			"changed_refs":     mutationResultChangedRefs([]agentcontract.ChangedRef{}),
			"work_id":          in.WorkID,
			"handoff_id":       recorded.HandoffID,
			"already_recorded": recorded.AlreadyRecorded,
		})
		return payload, nil, []agentcontract.ChangedRef{}, err
	}
	return agentcontract.Envelope{}, nil, false
}

// planProjectHandoffConsume plans the receiving side of the Project-session
// handoff. The core binds the consume to the work item, the ambient
// receiving Project, and the active contract: a
// missing, wrong-target, or stale consume refuses with no event, a frontier
// another session of the Project already consumed resolves from the
// standing shared bind, and managed execution stays closed until a bind
// stands.
func (r runtime) planProjectHandoffConsume(_ context.Context, base agentcontract.Envelope, raw []byte, _ string, grant Authority, _ agentcontract.ContractOperation, plan *mutationPlan) (agentcontract.Envelope, error, bool) {
	var in projectHandoffConsumeInput
	if err := decodeOperationInput(raw, &in); err != nil {
		return base, err, true
	}
	project := r.Envelope.AmbientProjectID
	if project == "" {
		return coreError(base, "unknown_scope", "project handoff consume requires a resolved Project", "refresh_context", false), nil, true
	}
	if grant.SessionRef == "" {
		return coreError(base, "unknown_scope", "project handoff consume requires the session's authenticated session", "refresh_context", false), nil, true
	}
	plan.scope["work_ids"] = []string{in.WorkID}
	plan.scope["project_ids"] = []string{project}
	plan.intents = []agentcontract.NextIntent{{Tool: "concord_work_browse", Operation: "list", QueryID: "PM1.Q3", ReasonCode: "read_consumed_handoff_context", RequiredFields: []string{"work_ids", "detail"}}}
	req := store.ConsumeProjectHandoffRequest{
		WorkID: in.WorkID, HandoffID: in.HandoffID, ConsumerProjectID: project, ConsumerSessionRef: grant.SessionRef,
	}
	plan.effect = func(ctx context.Context, tx *store.Transaction, grant Authority) (json.RawMessage, []string, []agentcontract.ChangedRef, error) {
		consumed, err := store.ConsumeProjectHandoffTx(ctx, tx, req)
		if err != nil {
			return nil, nil, nil, err
		}
		payload, err := json.Marshal(map[string]any{
			"changed_refs":     mutationResultChangedRefs([]agentcontract.ChangedRef{}),
			"work_id":          in.WorkID,
			"handoff_id":       consumed.HandoffID,
			"already_consumed": consumed.AlreadyConsumed,
		})
		return payload, nil, []agentcontract.ChangedRef{}, err
	}
	return agentcontract.Envelope{}, nil, false
}

// planWorkRemoval plans the operator-controlled, per-item removal operation.
func (r runtime) planWorkRemoval(ctx context.Context, base agentcontract.Envelope, raw []byte, digest string, grant Authority, _ agentcontract.ContractOperation, plan *mutationPlan) (agentcontract.Envelope, error, bool) {
	var in workRemovalMutationInput
	if err := decodeOperationInput(raw, &in); err != nil {
		return base, err, true
	}
	product := in.ProductID
	if product == "" {
		product = r.Envelope.SelectedProductID
	}
	if product != "" {
		products, err := r.Store.ProductsForWorkIDs(ctx, []string{in.WorkID})
		if err != nil {
			return failureEnvelope(base, err), nil, true
		}
		if !slices.Contains(products[in.WorkID], product) {
			return coreError(base, "ambiguous_scope", "removal Product is not an authorized Product of the work item", "resolve_ambiguity", false), nil, true
		}
	}
	removalRequest := store.WorkRemovalRequest{
		OperationID: in.OperationID, IdempotencyKey: in.IdempotencyKey, WorkID: in.WorkID,
		ExpectedVersion: in.ExpectedVersion, Reason: in.Reason, Actor: grant.PrincipalRef,
		ProductID: product, Handoff: in.Handoff, Linear: in.Linear,
		ExecutionRelinquished: in.ExecutionRelinquished, WritesReconciled: in.WritesReconciled,
		EffectsReconciled: in.EffectsReconciled, DependenciesResolved: in.DependenciesResolved,
		ArtifactsVerified: in.ArtifactsVerified,
	}
	if grant.MainWorktree {
		if product != r.Envelope.SelectedProductID {
			return coreError(base, "unauthorized", "default-checkout shelving requires the selected Product", "contact_operator", false), nil, true
		}
		project, _ := grant.ScopeSnapshot["project_id"].(string)
		if err := r.Store.CheckDefaultCheckoutRemoval(ctx, removalRequest, project); err != nil {
			return failureEnvelope(base, err), nil, true
		}
	}
	plan.scope["work_ids"] = []string{in.WorkID}
	plan.scope["product_ids"] = nonEmpty(product)
	// No next intent is served. The work projection is deleted, so every
	// read that resolves live work scope refuses the removed identity, and
	// the retained document read (mutation_result) accepts workflow_action
	// sources only. A hand-written intent that names a work
	// mutation is barred, so advertising the replay is not allowed either. The
	// retained acknowledgement this result carries is the audit record;
	// replaying this operation re-serves it from the idempotency record.
	plan.effect = func(ctx context.Context, tx *store.Transaction, grant Authority) (json.RawMessage, []string, []agentcontract.ChangedRef, error) {
		removalRequest.Actor = grant.PrincipalRef
		if grant.MainWorktree {
			project, _ := grant.ScopeSnapshot["project_id"].(string)
			if err := store.CheckDefaultCheckoutRemovalTx(ctx, tx, removalRequest, project); err != nil {
				return nil, nil, nil, err
			}
		}
		prepared, err := store.PrepareWorkRemovalTx(ctx, tx, removalRequest)
		if err != nil {
			return nil, nil, nil, err
		}
		payload, err := store.MarshalWorkRemovedPayload(removalRequest, prepared.HandoffDigest)
		if err != nil {
			return nil, nil, nil, err
		}
		result, err := store.ApplyOperationTx(ctx, tx, store.Operation{Events: []store.Event{{EventID: "work.removed:" + in.OperationID, Kind: store.WorkRemoved, SubjectType: store.SubjectWorkItem, SubjectID: in.WorkID, Actor: grant.PrincipalRef, OccurredAt: r.Authority.now(), PayloadVersion: 1, Payload: payload}}, ExpectedVersions: map[store.SubjectRef]int64{store.VersionRef(store.SubjectWorkItem, in.WorkID): in.ExpectedVersion}})
		if err != nil {
			return nil, nil, nil, err
		}
		changed := []agentcontract.ChangedRef{{EntityKind: "work_item", ID: in.WorkID, Version: strconv.FormatInt(in.ExpectedVersion+1, 10)}}
		return mutationPayload(changed), result.EventIDs, changed, nil
	}
	_ = digest
	return agentcontract.Envelope{}, nil, false
}

// planSetMemberships plans concord_work_relate.set_memberships.
func (r runtime) planSetMemberships(_ context.Context, base agentcontract.Envelope, raw []byte, digest string, _ Authority, _ agentcontract.ContractOperation, plan *mutationPlan) (agentcontract.Envelope, error, bool) {
	var in membershipsMutationInput
	if err := decodeOperationInput(raw, &in); err != nil {
		return base, err, true
	}
	if len(in.Memberships) == 0 {
		return coreError(base, "invalid_input", "membership replacement cannot be empty", "reread_entities", false), nil, true
	}
	plan.declareInitialDurability(true)
	plan.scope["work_ids"] = []string{in.WorkID}
	plan.scope["project_ids"] = membershipIDs(in.Memberships)
	plan.intents = []agentcontract.NextIntent{{Tool: "concord_work_browse", Operation: "list", QueryID: "PM1.Q3", ReasonCode: "refresh_membership_scope", RequiredFields: []string{"work_ids", "detail"}}}
	plan.effect = func(ctx context.Context, tx *store.Transaction, grant Authority) (json.RawMessage, []string, []agentcontract.ChangedRef, error) {
		payload, _ := json.Marshal(map[string]any{"memberships": in.Memberships, "expected_version": in.ExpectedVersion, "resulting_version": in.ExpectedVersion + 1})
		result, err := store.ApplyOperationTx(ctx, tx, store.Operation{Events: []store.Event{{EventID: digest + ":memberships", Kind: "work.memberships_replaced", SubjectType: store.SubjectWorkItem, SubjectID: in.WorkID, Actor: grant.PrincipalRef, OccurredAt: r.Authority.now(), PayloadVersion: 1, Payload: payload}}, ExpectedVersions: map[store.SubjectRef]int64{store.VersionRef(store.SubjectWorkItem, in.WorkID): in.ExpectedVersion}})
		if err != nil {
			return nil, nil, nil, err
		}
		changed := []agentcontract.ChangedRef{{EntityKind: "work_item", ID: in.WorkID, Version: strconv.FormatInt(in.ExpectedVersion+1, 10)}}
		return mutationPayload(changed), result.EventIDs, changed, nil
	}
	return agentcontract.Envelope{}, nil, false
}

// planResolveOverlap plans concord_work_relate.resolve_overlap.
func (r runtime) planResolveOverlap(_ context.Context, base agentcontract.Envelope, raw []byte, digest string, _ Authority, _ agentcontract.ContractOperation, plan *mutationPlan) (agentcontract.Envelope, error, bool) {
	var in resolveOverlapMutationInput
	if err := decodeOperationInput(raw, &in); err != nil {
		return base, err, true
	}
	plan.declareInitialDurability(in.ResolutionKind != "depends_on")
	plan.scope["work_ids"] = []string{in.FromWorkID, in.ToWorkID}
	plan.scope["resolution_kind"] = in.ResolutionKind
	plan.scope["from_work_id"] = in.FromWorkID
	plan.scope["to_work_id"] = in.ToWorkID
	plan.scope["product_id"] = r.Envelope.SelectedProductID
	plan.intents = []agentcontract.NextIntent{{Tool: "concord_work_browse", Operation: "list", QueryID: "PM1.Q3", ReasonCode: "inspect_overlap_resolution", RequiredFields: []string{"work_ids", "detail"}}}
	plan.effect = func(ctx context.Context, tx *store.Transaction, grant Authority) (json.RawMessage, []string, []agentcontract.ChangedRef, error) {
		request := store.WorkflowDomainOverlapResolutionRequest{EventID: digest + ":overlap", FromWorkID: in.FromWorkID, ToWorkID: in.ToWorkID, FromExpectedVersion: in.FromExpectedVersion, ToExpectedVersion: in.ToExpectedVersion, FromContractVersion: in.FromContractVersion, ToContractVersion: in.ToContractVersion, ResolutionKind: in.ResolutionKind, Reason: in.Reason, Actor: grant.PrincipalRef, OccurredAt: r.Authority.now()}
		result, err := store.ResolveWorkflowDomainOverlapTx(ctx, tx, request)
		if err != nil {
			return nil, nil, nil, err
		}
		changed := []agentcontract.ChangedRef{{EntityKind: "work_item", ID: in.FromWorkID, Version: strconv.FormatInt(in.FromExpectedVersion+1, 10)}, {EntityKind: "work_item", ID: in.ToWorkID, Version: strconv.FormatInt(in.ToExpectedVersion+1, 10)}}
		return mutationPayload(changed), result.EventIDs, changed, nil
	}
	return agentcontract.Envelope{}, nil, false
}

// planWorkflowAction plans concord_work_transition.workflow_action. The
// owning-action boundary runs the phases: replay precedes the version-sensitive
// preflight and handoff refusal, which precede authorization and the effect.
func (r runtime) planWorkflowAction(ctx context.Context, base agentcontract.Envelope, digest string, plan *mutationPlan) (agentcontract.Envelope, bool) {
	if r.Store == nil || r.workflowAdmission == nil {
		return coreError(base, "invalid_input", "workflow action requires a workflow authority", "contact_operator", false), true
	}
	in, preflight, action := r.workflowAdmission.in, r.workflowAdmission.preflight, r.workflowAdmission.action
	plan.scope["work_ids"] = []string{in.WorkID}
	plan.operationID = "workflow-" + digest[7:31]
	// The action declares the capability its dispatcher must hold; an
	// undeclared capability defaults to work_transition.
	plan.capability = agentcontract.Capability("work_transition")
	if action.RequiredCapability != "" {
		plan.capability = agentcontract.Capability(action.RequiredCapability)
	}
	var takeover *store.WorkflowStartTakeover
	if store.WorkflowActionOpensHeldAttempt(action) {
		var err error
		takeover, err = store.WorkflowStartTakeoverRead(ctx, r.Store, action, preflight)
		if err != nil {
			return failureEnvelope(base, err), true
		}
	}
	verified, refusal := r.knowledgeSourceProofForAction(ctx, base, in.ActionID, in.WorkID, preflight.Payload)
	if refusal != nil {
		return *refusal, true
	}
	plan.proofCtx = verified
	scopeJSON, _ := json.Marshal(plan.scope)
	plan.effect = func(ctx context.Context, tx *store.Transaction, authorized Authority) (json.RawMessage, []string, []agentcontract.ChangedRef, error) {
		request := store.WorkflowActionExecutionRequest{WorkID: in.WorkID, ExpectedVersion: in.ExpectedVersion, ActionID: in.ActionID, Payload: preflight.Payload, EvidenceRefs: evidenceLocators(in.Evidence), EvidenceKinds: evidenceKinds(in.Evidence), Actor: store.WorkflowActor{PrincipalRef: authorized.PrincipalRef, ClientRef: authorized.ClientRef, AgentRef: authorized.AgentRef, SessionRef: authorized.SessionRef, ActorClass: store.ActorAgent}, ExpectedTakeover: takeover, AcceptedInputsDigest: digest, IdempotencyIdentity: in.IdempotencyKey, OperationID: plan.operationID, PrincipalRef: authorized.PrincipalRef, Tool: r.Tool, IdempotencyKey: in.IdempotencyKey, RequestID: r.Envelope.RequestID, AcceptedScope: string(scopeJSON), ContractDigest: agentcontract.ManifestDigest, Now: r.Authority.now()}
		execution, err := store.ApplyWorkflowActionTx(ctx, tx, request)
		if err != nil {
			return nil, nil, nil, err
		}
		version := execution.ResultingVersion
		if version == 0 {
			version = in.ExpectedVersion + 1
		}
		changed := []agentcontract.ChangedRef{{EntityKind: "work_item", ID: in.WorkID, Version: strconv.FormatInt(version, 10)}}
		return execution.Result, execution.EventIDs, changed, nil
	}
	// The owning-action boundary always opens a durable transaction.
	plan.runner = func(ctx context.Context, execution *mutationExecution) error {
		return store.AuthorizeWorkflowActionAtBoundaryWithPreflightTx(ctx, r.Store, preflight,
			func(tx *store.Transaction) (bool, error) { return execution.replayPhase(ctx, tx, true) },
			func(tx *store.Transaction) error { return execution.admitPhase(ctx, tx, true) },
			func(tx *store.Transaction) error { return execution.applyPhase(ctx, tx, true) })
	}
	return agentcontract.Envelope{}, false
}

// mutate dispatches one mutation operation to its handler. A handler answers
// with a terminal envelope when the call is refused or fails before the
// transaction (handled true), or populates the plan and lets the common
// executor run it (handled false).
func (r runtime) mutate(ctx context.Context, base agentcontract.Envelope, raw []byte, grant Authority, op agentcontract.ContractOperation) (agentcontract.Envelope, error) {
	digest := mutationDigest(r.Tool, r.Operation, r.Envelope, raw)
	plan := newMutationPlan(r.Envelope)
	var answer agentcontract.Envelope
	var err error
	var handled bool
	switch op.ID {
	case "concord_work_transition.workflow_action":
		answer, handled = r.planWorkflowAction(ctx, base, digest, plan)
	case "concord_work_define.capture":
		answer, err, handled = r.planCapture(ctx, base, raw, digest, grant, op, plan)
	case "concord_work_define.revise_intent":
		answer, err, handled = r.planReviseIntent(ctx, base, raw, digest, grant, op, plan)
	case "concord_work_transition.lifecycle":
		answer, err, handled = r.planLifecycle(ctx, base, raw, digest, grant, op, plan)
	case "concord_work_transition.remove":
		answer, err, handled = r.planWorkRemoval(ctx, base, raw, digest, grant, op, plan)
	case "concord_work_define.issue_link_record":
		answer, err, handled = r.planIssueLinkRecord(ctx, base, raw, digest, grant, op, plan)
	case "concord_work_transition.project_handoff_record":
		answer, err, handled = r.planProjectHandoffRecord(ctx, base, raw, digest, grant, op, plan)
	case "concord_work_transition.project_handoff_consume":
		answer, err, handled = r.planProjectHandoffConsume(ctx, base, raw, digest, grant, op, plan)
	case "concord_work_relate.set_memberships":
		answer, err, handled = r.planSetMemberships(ctx, base, raw, digest, grant, op, plan)
	case "concord_work_relate.resolve_overlap":
		answer, err, handled = r.planResolveOverlap(ctx, base, raw, digest, grant, op, plan)
	default:
		return coreError(base, "invalid_input", "mutation operation is not implemented", "contact_operator", false), nil
	}
	if handled {
		return answer, err
	}
	if plan.effect == nil {
		return coreError(base, "invalid_input", "mutation input is not executable", "contact_operator", false), nil
	}
	preflightProducts, preflightErr := r.deriveMutationProducts(ctx, plan.scope)
	if preflightErr != nil {
		return failureEnvelope(base, preflightErr), nil
	}
	plan.scope["product_ids"] = preflightProducts
	return r.executeMutation(ctx, base, raw, digest, plan)
}

func (r runtime) deriveMutationProducts(ctx context.Context, scope map[string]any) ([]string, error) {
	products := map[string]bool{}
	if raw, ok := scope["work_ids"].([]string); ok && len(raw) > 0 {
		byWork, err := r.Store.ProductsForWorkIDs(ctx, raw)
		if err != nil {
			return nil, err
		}
		for _, values := range byWork {
			for _, product := range values {
				products[product] = true
			}
		}
	}
	if raw, ok := scope["project_ids"].([]string); ok && len(raw) > 0 {
		byProject, err := r.Store.ProductsForProjectIDs(ctx, raw)
		if err != nil {
			return nil, err
		}
		for _, values := range byProject {
			for _, product := range values {
				products[product] = true
			}
		}
	}
	result := make([]string, 0, len(products))
	for product := range products {
		result = append(result, product)
	}
	sort.Strings(result)
	return result, nil
}

func deriveMutationProductsTx(ctx context.Context, tx *store.Transaction, scope map[string]any) ([]string, error) {
	products := map[string]bool{}
	if ids, ok := scope["work_ids"].([]string); ok {
		byWork, err := store.ProductsForWorkIDsTx(ctx, tx, ids)
		if err != nil {
			return nil, err
		}
		for _, values := range byWork {
			for _, product := range values {
				products[product] = true
			}
		}
	}
	if ids, ok := scope["project_ids"].([]string); ok {
		byProject, err := store.ProductsForProjectIDsTx(ctx, tx, ids)
		if err != nil {
			return nil, err
		}
		for _, values := range byProject {
			for _, product := range values {
				products[product] = true
			}
		}
	}
	result := make([]string, 0, len(products))
	for product := range products {
		result = append(result, product)
	}
	sort.Strings(result)
	return result, nil
}

type storeMembership struct {
	ProjectID string `json:"project_id"`
	Role      string `json:"role"`
}

func mutationDigest(tool, operation string, env CallEnvelope, raw []byte) string {
	return store.AgentMutationDigest(tool, operation, env.SelectedProductID, env.AmbientProjectID, raw)
}

func mutationPayload(changed []agentcontract.ChangedRef) json.RawMessage {
	if changed == nil {
		changed = []agentcontract.ChangedRef{}
	}
	b, _ := json.Marshal(map[string]any{"changed_refs": mutationResultChangedRefs(changed)})
	return b
}

func nextIntentsFromPin(pin store.WorkPin) []agentcontract.NextIntent {
	intents := make([]agentcontract.NextIntent, 0, len(pin.NextValidIntents))
	for _, intent := range pin.NextValidIntents {
		intents = append(intents, agentcontract.NextIntent{Tool: intent.Tool, Operation: intent.Operation, ActionID: intent.ActionID, ReasonCode: intent.ReasonCode, RequiredFields: append([]string(nil), intent.RequiredFields...), ExpectedVersion: intent.ExpectedVersion})
	}
	return intents
}

func workItemRefs(changed []agentcontract.ChangedRef) []agentcontract.ChangedRef {
	refs := make([]agentcontract.ChangedRef, 0, len(changed))
	seen := make(map[string]struct{}, len(changed))
	for _, ref := range changed {
		if ref.EntityKind != "work_item" || ref.ID == "" {
			continue
		}
		if _, ok := seen[ref.ID]; ok {
			continue
		}
		seen[ref.ID] = struct{}{}
		refs = append(refs, ref)
	}
	return refs
}

func enrichMutationPayload(payload json.RawMessage, pins []store.WorkPin) (json.RawMessage, []agentcontract.NextIntent, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(payload, &object); err != nil || object == nil {
		return nil, nil, fmt.Errorf("mutation result is not an object: %w", err)
	}
	delete(object, "next_valid_intents")
	if len(pins) == 0 {
		delete(object, "work_pins")
		enriched, err := json.Marshal(object)
		return enriched, nil, err
	}
	encodedPins, err := json.Marshal(pins)
	if err != nil {
		return nil, nil, err
	}
	object["work_pins"] = encodedPins
	enriched, err := json.Marshal(object)
	return enriched, []agentcontract.NextIntent{}, err
}

func (r runtime) enrichMutationPayloadTx(ctx context.Context, tx *store.Transaction, payload json.RawMessage, changed []agentcontract.ChangedRef, ownEventIDs ...string) (json.RawMessage, []agentcontract.NextIntent, []string, error) {
	refs := workItemRefs(changed)
	if len(refs) == 0 {
		return payload, nil, nil, nil
	}
	pins := make([]store.WorkPin, 0, len(refs))
	var pinless []string
	for _, ref := range refs {
		pin, available, err := store.ReadMutationWorkPinTx(ctx, tx, ref.ID, ownEventIDs)
		if err != nil {
			return nil, nil, nil, err
		}
		version, _ := strconv.ParseInt(ref.Version, 10, 64)
		if pin.Version != version {
			return nil, nil, nil, fmt.Errorf("work pin version %d does not match changed ref %s", pin.Version, ref.Version)
		}
		if !available {
			pinless = append(pinless, ref.ID)
			continue
		}
		// CD-0113 D1: only an operation whose oversized result travels by
		// reference carries the steps, so no other result grows with the plan.
		if !mutationProjectionSupported(r.Tool, r.Operation) {
			pin.Steps = nil
		}
		pins = append(pins, pin)
	}
	enriched, intents, err := enrichMutationPayload(payload, pins)
	return enriched, intents, pinless, err
}

func pinlessMutationWorkIDs(changed []agentcontract.ChangedRef, pins []store.WorkPin) []string {
	missing := []string{}
	for _, ref := range workItemRefs(changed) {
		found := false
		for _, pin := range pins {
			found = found || pin.WorkID == ref.ID
		}
		if !found {
			missing = append(missing, ref.ID)
		}
	}
	return missing
}

func mutationPinOmissions(pinless []string) []agentcontract.Notice {
	if len(pinless) == 0 {
		return nil
	}
	ids := map[string]struct{}{}
	for _, id := range pinless {
		ids[id] = struct{}{}
	}
	return []agentcontract.Notice{{Kind: "work_pin_unavailable", Count: int64(len(ids))}}
}

func validateMutationPins(changed []agentcontract.ChangedRef, pins []store.WorkPin, allowedPinless []string, omissions []agentcontract.Notice) error {
	allowed := map[string]bool{}
	for _, id := range allowedPinless {
		allowed[id] = true
	}
	missing := pinlessMutationWorkIDs(changed, pins)
	if len(missing) != len(allowed) {
		return fmt.Errorf("work pin omissions do not match the allowed pinless work items")
	}
	for _, id := range missing {
		if !allowed[id] {
			return fmt.Errorf("work pin is missing for changed ref %s", id)
		}
	}
	noticeCount := 0
	for _, notice := range omissions {
		if notice.Kind == "work_pin_unavailable" {
			noticeCount++
			if notice.Count != int64(len(missing)) || notice.SourceID != "" || len(notice.Details) != 0 {
				return fmt.Errorf("work pin omission does not match the pinless work items")
			}
		}
	}
	if (len(missing) == 0 && noticeCount != 0) || (len(missing) > 0 && noticeCount != 1) {
		return fmt.Errorf("work pin omissions require one notice per pinless result")
	}
	for _, ref := range changed {
		if ref.EntityKind != "work_item" {
			continue
		}
		want, err := strconv.ParseInt(ref.Version, 10, 64)
		present, matching := false, false
		for _, pin := range pins {
			if pin.WorkID == ref.ID {
				present = true
				matching = matching || (err == nil && pin.Version == want)
			}
		}
		if !present {
			continue
		}
		if !matching {
			return fmt.Errorf("work pin does not match changed ref %s at version %s", ref.ID, ref.Version)
		}
	}
	return nil
}

type mutationResultChangedRef struct {
	EntityKind string `json:"entity_kind"`
	ID         string `json:"id"`
	Version    int64  `json:"version"`
}

func mutationResultChangedRefs(changed []agentcontract.ChangedRef) []mutationResultChangedRef {
	result := make([]mutationResultChangedRef, 0, len(changed))
	for _, ref := range changed {
		version, _ := strconv.ParseInt(ref.Version, 10, 64)
		result = append(result, mutationResultChangedRef{EntityKind: ref.EntityKind, ID: ref.ID, Version: version})
	}
	return result
}

type mutationResultIntent struct {
	Tool            string   `json:"tool"`
	Operation       string   `json:"operation"`
	ReasonCode      string   `json:"reason_code"`
	ActionID        string   `json:"action_id,omitempty"`
	RequiredFields  []string `json:"required_fields,omitempty"`
	ExpectedVersion int64    `json:"expected_version,omitempty"`
}

func mutationResultIntents(intents []agentcontract.NextIntent) []mutationResultIntent {
	result := make([]mutationResultIntent, 0, len(intents))
	for _, intent := range intents {
		result = append(result, mutationResultIntent{Tool: intent.Tool, Operation: intent.Operation, ReasonCode: intent.ReasonCode, ActionID: intent.ActionID, RequiredFields: intent.RequiredFields, ExpectedVersion: intent.ExpectedVersion})
	}
	return result
}
func evidenceLocators(refs []agentcontract.EvidenceRef) []string {
	out := make([]string, len(refs))
	for i, ref := range refs {
		out[i] = ref.Locator
	}
	return out
}

// evidenceKinds extracts each entry's evidence kind in submission order, so
// the store can bind one durable event per (locator, kind) pair instead of
// reading a single kind out of the payload fields. An entry without a kind
// stays empty and takes the payload's evidence_kind default in the store.
func evidenceKinds(refs []agentcontract.EvidenceRef) []string {
	out := make([]string, len(refs))
	for i, ref := range refs {
		out[i] = ref.Kind
	}
	return out
}

func membershipIDs(values []mutationMembership) []string {
	out := make([]string, len(values))
	for i, value := range values {
		out[i] = value.ProjectID
	}
	return out
}

func currentLifecycle(ctx context.Context, tx *store.Transaction, id string) (string, error) {
	return store.WorkLifecycleTx(ctx, tx, id)
}

// mutationResult is the sole producer for inline and replayed mutation success.
// It validates the exact tool/operation result before the envelope can cross the
// agent boundary, including the canonical envelope cap.
func (r runtime) mutationResult(base agentcontract.Envelope, payload json.RawMessage, changed []agentcontract.ChangedRef, intents []agentcontract.NextIntent, allowedPinless ...string) agentcontract.Envelope {
	_, err := r.validateMutationDocument(payload, changed, allowedPinless, base.Omissions)
	if err != nil {
		return coreError(base, "malformed_response", fmt.Sprintf("mutation result failed closed-schema validation: %v", err), "contact_operator", false)
	}
	response := agentcontract.NewOKMutation(base, payload, changed, intents)
	if err := response.Validate(); err != nil {
		return coreError(base, "malformed_response", fmt.Sprintf("mutation result envelope is invalid: %v", err), "contact_operator", false)
	}
	type envelopeWire agentcontract.Envelope
	encoded, err := json.Marshal(envelopeWire(response))
	if err != nil {
		return coreError(base, "malformed_response", fmt.Sprintf("mutation result envelope cannot be encoded: %v", err), "contact_operator", false)
	}
	if len(encoded) > agentcontract.MaxResultEnvelopeBytes {
		if mutationProjectionSupported(r.Tool, r.Operation) && r.mutationIdempotencyKey != "" {
			return r.projectMutationResult(base, payload, changed)
		}
		return coreError(base, "limit_exceeded", fmt.Sprintf("mutation result envelope exceeds %d bytes; this operation has no result limit to reduce; contact the operator for producer repair", agentcontract.MaxResultEnvelopeBytes), "contact_operator", false)
	}
	return response
}

var errMutationDurabilityRequired = errors.New("mutation requires a durable transaction")

func (r runtime) executeAdmittedMutation(ctx *context.Context, durable *bool, mutation func(*store.Transaction) error) error {
	transact := r.Store.Transact
	if *durable {
		transact = r.Store.TransactDurable
	}
	err := transact(*ctx, mutation)
	if err == errMutationDurabilityRequired {
		*durable = true
		transact = r.Store.TransactDurable
		err = transact(*ctx, mutation)
	}
	return err
}

func (r runtime) executeMutation(ctx context.Context, base agentcontract.Envelope, raw []byte, digest string, plan *mutationPlan) (agentcontract.Envelope, error) {
	// Durability resolves before any effect: the operation's declaration is
	// the baseline, a planner fact replaces it, and a missing or unknown
	// declaration is an invariant failure, never an ordinary write.
	contractOp, registered := agentcontract.ValidateContractOperation(r.Tool, r.Operation)
	if !registered {
		return agentcontract.Envelope{}, newRuntimeFailure("invariant_violation", fmt.Sprintf("mutation dispatch reached unregistered operation %s.%s", r.Tool, r.Operation), "contact_operator", false)
	}
	declaredDurability, durabilityErr := mutationDurabilityFor(contractOp)
	if durabilityErr != nil {
		return agentcontract.Envelope{}, newRuntimeFailure("invariant_violation", durabilityErr.Error(), "contact_operator", false)
	}
	durable := declaredDurability.initial
	if plan.plannedInitialDurability != nil {
		durable = *plan.plannedInitialDurability
	}
	// The host probes before this mutation's transaction opens;
	// the authorization inside matches the probed host with SQL only.
	host, hostErr := r.probeInvocationHost(ctx)
	if hostErr != nil {
		return agentcontract.Envelope{}, hostErr
	}
	// Read current law before opening the transaction. Consumers
	// requiring verified law reject a missing proof; other mutations need none.
	// A handler that verified its own proof supplies it instead.
	if plan.proofCtx != nil {
		ctx = plan.proofCtx
	} else {
		for _, workID := range mutationScopeWorkIDs(plan.scope) {
			verified, err := r.Store.PrepareWorkLawProof(ctx, workID)
			if err == nil {
				ctx = verified
			}
		}
	}
	execution := mutationExecution{runtime: r, base: base, raw: raw, digest: digest, scope: plan.scope, intents: plan.intents, effect: plan.effect, host: host, contractOp: contractOp, dispatchGrant: r.Reader, capability: plan.capability, operationID: plan.operationID}
	var err error
	if plan.runner != nil {
		err = plan.runner(ctx, &execution)
	} else {
		mutation := func(tx *store.Transaction) error {
			return execution.executeTx(ctx, tx, durable)
		}
		err = r.executeAdmittedMutation(&ctx, &durable, mutation)
	}
	base, response := execution.base, execution.response
	resultRejected := execution.resultRejected
	if err != nil {
		if resultRejected {
			return response, nil
		}
		var failure *store.Failure
		if errors.As(err, &failure) && failure.HoldingWorkID != "" && containsCapability(r.Reader.Capabilities, agentcontract.Capability("product_read")) {
			// Disclosure follows the caller's read authority (CD-0146): product_read
			// and a holder Product inside the grant's Product scope. The store
			// carries the ID without publishing it.
			products, readErr := r.Store.ProductsForWorkIDs(ctx, []string{failure.HoldingWorkID})
			if readErr == nil && scopeIntersects(products[failure.HoldingWorkID], r.Reader.ProductScope) {
				disclosed := *failure
				disclosed.Detail += ": " + failure.HoldingWorkID
				return failureEnvelope(base, &disclosed), nil
			}
		}
		return failureEnvelope(base, err), nil
	}
	if execution.fresh && r.workflowAdmission != nil && r.workflowAdmission.in.ActionID == "record_plan" && response.Outcome == agentcontract.OutcomeOK {
		response = r.planOverlapWarnings(ctx, response, execution.grant, execution.operationID)
	}
	return response, nil
}

// planOverlapWarnings reads disclosure authority from the grant the committed
// transaction issued, which already matched the probed host and current client
// policy, so the advisory spends its budget on the comparison, not on another
// Git probe.
func (r runtime) planOverlapWarnings(ctx context.Context, response agentcontract.Envelope, grant Authority, operationID string) agentcontract.Envelope {
	ctx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	if !containsCapability(grant.Capabilities, agentcontract.Capability("product_read")) || !slices.Contains(grant.ProjectScope, r.Envelope.AmbientProjectID) {
		return response
	}
	if project, ok := grant.ScopeSnapshot["project_id"].(string); !ok || project != r.Envelope.AmbientProjectID {
		return response
	}
	if err := validateRuntimeScope(ctx, r.Store, r.Envelope, grant, agentcontract.OperationRead); err != nil {
		return response
	}
	result, err := r.Store.PlanPathOverlaps(ctx, r.Envelope.AmbientProjectID, r.workflowAdmission.in.WorkID, operationID)
	if err != nil {
		return response
	}
	var notices []agentcontract.Notice
	for _, match := range result.Matches {
		notices = append(notices, agentcontract.Notice{Kind: "planned_path_overlap", SourceID: match.WorkID, Details: map[string]any{"path": match.Path}})
	}
	if result.Incomplete {
		notices = append(notices, agentcontract.Notice{Kind: "planned_path_overlap_incomplete", SourceID: r.Envelope.AmbientProjectID})
	}
	if len(response.Warnings)+len(notices) > agentcontract.MaxNotices {
		return response
	}
	candidate := response
	candidate.Warnings = append(slices.Clone(response.Warnings), notices...)
	if _, err := json.Marshal(candidate); err != nil || ctx.Err() != nil {
		return response
	}
	return candidate
}

type mutationExecution struct {
	runtime
	base           agentcontract.Envelope
	raw            []byte
	digest         string
	scope          map[string]any
	intents        []agentcontract.NextIntent
	effect         mutationEffect
	host           store.ResolvedProjectHost
	contractOp     agentcontract.ContractOperation
	response       agentcontract.Envelope
	resultRejected bool
	dispatchGrant  Authority
	grant          Authority
	capability     agentcontract.Capability
	operationID    string
	stateReplay    bool
	fresh          bool
}

func (m *mutationExecution) executeTx(ctx context.Context, tx *store.Transaction, durable bool) error {
	handled, err := m.replayPhase(ctx, tx, durable)
	if err != nil || handled {
		return err
	}
	if err := m.admitPhase(ctx, tx, durable); err != nil {
		return err
	}
	return m.applyPhase(ctx, tx, durable)
}

func (m *mutationExecution) replayPhase(ctx context.Context, tx *store.Transaction, durable bool) (bool, error) {
	r := m.runtime
	m.stateReplay = false
	key := idempotencyKey(m.raw)
	identity := store.MutationIdempotencyKey{PrincipalRef: m.dispatchGrant.PrincipalRef, Tool: r.Tool, OperationKind: r.Operation, IdempotencyKey: key}
	prior, found, err := store.LookupMutationIdempotencyTx(ctx, tx, identity)
	if err != nil || !found {
		return false, err
	}
	if prior.CanonicalDigest != m.digest {
		return false, storeIdempotencyConflict(r.Operation, key)
	}
	// project_handoff_consume replays state-driven: the cached payload is
	// stale when the consume bind names another receiving session or the
	// active contract moved on, so the effect re-reads the recorded state and
	// resolves or refuses from it. The key stays recorded, so the apply phase
	// touches it instead of inserting.
	if m.contractOp.ID == "concord_work_transition.project_handoff_consume" {
		m.stateReplay = true
		return false, nil
	}
	scope, err := authorizedScopeFromSnapshot(prior.AuthorizedScopeSnapshot)
	if err != nil {
		return false, newRuntimeFailure("unauthorized", "stored mutation scope is unreadable and cannot be re-authorized", "contact_operator", false)
	}
	if !scopeWithinAuthority(scope, m.dispatchGrant) {
		return false, newRuntimeFailure("unauthorized", "original mutation scope is no longer authorized by the current grant", "contact_operator", false)
	}
	declared, err := mutationDurabilityFor(m.contractOp)
	if err != nil {
		return false, err
	}
	needsDurable, err := mutationReplayDurability(declared.replay, scope, r.Envelope.SelectedProductID)
	if err != nil {
		return false, newRuntimeFailure("invariant_violation", err.Error(), "contact_operator", false)
	}
	if needsDurable && !durable {
		return false, errMutationDurabilityRequired
	}
	m.response, m.resultRejected, err = r.replayCachedMutationTx(ctx, tx, m.base, prior, scope, identity)
	return true, err
}

func (m *mutationExecution) admitPhase(ctx context.Context, tx *store.Transaction, durable bool) error {
	r := m.runtime
	capability := m.contractOp.Capability
	if m.capability != "" {
		capability = m.capability
	}
	inv := envelopeInvocation(r.Envelope, capability, r.Operation)
	if inv.HostAssertionDigest == "" {
		inv.HostAssertionDigest = m.digest
	}
	grant, err := r.Authority.AuthorizeTx(ctx, tx, m.host, inv)
	if err != nil {
		return err
	}
	crossProduct, err := r.deriveAuthorizedProductsTx(ctx, tx, m.scope, grant)
	if err != nil {
		return err
	}
	if crossProduct && !durable {
		// SQL-only scope discovery runs before any effect. Reopen under
		// FULL and revalidate scope before issuing authority.
		return errMutationDurabilityRequired
	}
	m.grant = grant
	return m.admitTx(grant)
}

func (m *mutationExecution) applyPhase(ctx context.Context, tx *store.Transaction, durable bool) error {
	err := m.applyTx(ctx, tx, m.grant, idempotencyKey(m.raw), m.stateReplay, durable)
	m.fresh = err == nil && !m.stateReplay
	return err
}

func (m *mutationExecution) admitTx(grant Authority) error {
	r, base := m.runtime, m.base
	if grant.MainWorktree && m.contractOp.ID == "concord_work_transition.remove" {
		if grant.ScopeVersion != r.Envelope.ScopeVersion {
			return newRuntimeFailure("stale_context", "shelving scope changed after planning", "refresh_context", false)
		}
	}
	// The seconds ceiling is admitted after the in-transaction replay
	// lookup: a retry matching the recorded digest returns its original
	// result whatever the ceiling, and a refused request records no
	// idempotency effect, so the same key may be reused with a lower budget.
	if r.Budget.CeilingRefused {
		m.response = r.budgetRefusal(base, fmt.Sprintf("requested_budget_seconds %d exceeds supported %d", r.Budget.RequestedSeconds, r.Budget.SupportedSeconds))
		m.resultRejected = true
		return errors.New("budget admission refused")
	}
	return nil
}

func (m *mutationExecution) applyTx(ctx context.Context, tx *store.Transaction, grant Authority, key string, replay, durable bool) error {
	r, scope, base := m.runtime, m.scope, m.base
	payload, eventIDs, changed, err := m.effect(ctx, tx, grant)
	if err != nil {
		return err
	}
	payload, derivedIntents, pinless, err := r.enrichMutationPayloadTx(ctx, tx, payload, changed, eventIDs...)
	if err != nil {
		return err
	}
	if derivedIntents != nil {
		m.intents = derivedIntents
	}
	base.Omissions = append(base.Omissions, mutationPinOmissions(pinless)...)
	resolved := scopeFromMap(scope)
	if resolved == nil {
		resolved = &agentcontract.Scope{ProductID: r.Envelope.SelectedProductID, ProjectIDs: []string{r.Envelope.AmbientProjectID}, ScopeVersion: r.Envelope.ScopeVersion}
	}
	m.base = base
	m.response = r.mutationResult(base, payload, changed, m.intents, pinless...)
	if m.response.Outcome == agentcontract.OutcomeError {
		m.resultRejected = true
		return errors.New("mutation result rejected")
	}
	if replay {
		return store.TouchMutationIdempotencyTx(ctx, tx, store.MutationIdempotencyKey{PrincipalRef: grant.PrincipalRef, Tool: r.Tool, OperationKind: r.Operation, IdempotencyKey: key}, r.Authority.now())
	}
	// Retain the list the response reported: an effect that changed no
	// auxiliary reference commits an explicit empty list, never null.
	changedJSON, _ := json.Marshal(*m.response.ChangedRefs)
	authorizedSnapshot := mutationResponseScope(scope, resolved, agentcontract.NewOKMutation(base, payload, changed, m.intents), pinless)
	authorizedSnapshot["durable_commit"] = durable
	authorizedScope, _ := json.Marshal(authorizedSnapshot)
	operationID := m.operationID
	if operationID == "" {
		operationID = "mutation-" + m.digest[7:31]
	}
	insert := store.MutationIdempotencyInsert{Key: store.MutationIdempotencyKey{PrincipalRef: grant.PrincipalRef, Tool: r.Tool, OperationKind: r.Operation, IdempotencyKey: key}, CanonicalDigest: m.digest, OperationID: operationID, ResultEventIDs: marshalEventIDs(eventIDs), ResultPayload: string(payload), ChangedRefs: string(changedJSON), AuthorizedScopeSnapshot: string(authorizedScope), ObservedAt: r.Authority.now()}
	return store.InsertMutationIdempotencyTx(ctx, tx, insert)
}

// deriveAuthorizedProductsTx derives the mutation's Product scope inside the
// open transaction, refuses a scope the grant does not cover, and reports
// whether the mutation crosses Products and requires a durable transaction.
func (r runtime) deriveAuthorizedProductsTx(ctx context.Context, tx *store.Transaction, scope map[string]any, grant Authority) (bool, error) {
	derivedProducts, err := deriveMutationProductsTx(ctx, tx, scope)
	if err != nil {
		return false, err
	}
	if expected, ok := scope["product_ids"].([]string); ok && !slices.Equal(expected, derivedProducts) {
		return false, newRuntimeFailure("version_conflict", "derived Product scope changed after authorization preflight", "reread_entities", false)
	}
	crossProduct := false
	for _, product := range derivedProducts {
		if !slices.Contains(grant.ProductScope, product) {
			return false, newRuntimeFailure("unauthorized", fmt.Sprintf("mutation work Product %s is outside grant Product scope %v", product, grant.ProductScope), "contact_operator", false)
		}
		if r.Envelope.SelectedProductID != "" && product != r.Envelope.SelectedProductID {
			crossProduct = true
			if !containsCapability(grant.Capabilities, agentcontract.Capability("cross_scope")) {
				return false, newRuntimeFailure("unauthorized", "cross-Product mutation requires cross_scope capability", "contact_operator", false)
			}
		}
	}
	scope["product_ids"] = derivedProducts
	return crossProduct, nil
}

// replayCachedMutationTx answers a same-key, same-digest retry from the
// recorded result without applying the effect again. The caller has already
// re-authorized the stored scope. The bool reports that the replayed result is
// an error envelope the caller must return as the response.
func (r runtime) replayCachedMutationTx(ctx context.Context, tx *store.Transaction, base agentcontract.Envelope, prior store.MutationIdempotencyRecord, scope map[string]any, key store.MutationIdempotencyKey) (agentcontract.Envelope, bool, error) {
	response, err := r.recordedMutationResultTx(ctx, tx, base, prior, scope)
	if err != nil {
		return agentcontract.Envelope{}, false, err
	}
	if response.Outcome == agentcontract.OutcomeError {
		return response, true, errors.New("mutation result rejected")
	}
	return response, false, store.TouchMutationIdempotencyTx(ctx, tx, key, r.Authority.now())
}

func mutationScopeWorkIDs(scope map[string]any) []string {
	values, _ := scope["work_ids"].([]string)
	out := make([]string, 0, len(values))
	for _, value := range normalizeScopeList(values) {
		if value != "" {
			out = append(out, value)
		}
	}
	return out
}

// probeInvocationHost resolves the invoking git identity with no transaction
// open. Every mutation that opens a transaction runs it before
// the transaction opens, and each authorization inside matches the probed
// host against Project locators with SQL only.
func (r runtime) probeInvocationHost(ctx context.Context) (store.ResolvedProjectHost, error) {
	return r.Authority.ProbeProjectHost(ctx, r.Envelope.Directory, r.Envelope.Worktree)
}

func boundedMutationScope(scope map[string]any) map[string]any {
	out := make(map[string]any, len(scope))
	for key, value := range scope {
		if key != "governing_requirements" && key != "product_id" && key != "product_ids" && key != "project_ids" && key != "work_ids" && key != "failed_attempt_id" && key != "held_attempt_holder" && key != "scope_version" && key != "project_id" && key != "role" && key != "client_ref" && key != "policy_version" && key != "capabilities" && key != "product_scope" && key != "project_scope" && key != "agent_scope" && key != "release_tag" && key != "pull_requests" {
			continue
		}
		switch typed := value.(type) {
		case string:
			if typed != "" {
				out[key] = typed
			}
		case []string:
			if len(typed) > 0 {
				out[key] = typed
			}
		default:
			out[key] = value
		}
	}
	return out
}

func idempotencyKey(raw []byte) string {
	var value struct {
		IdempotencyKey string `json:"idempotency_key"`
	}
	_ = json.Unmarshal(raw, &value)
	return value.IdempotencyKey
}
func marshalEventIDs(ids []string) string { b, _ := json.Marshal(ids); return string(b) }
func storeIdempotencyConflict(operation, key string) error {
	return store.IdempotencyConflict(operation, key)
}
