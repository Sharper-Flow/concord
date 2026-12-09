package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sharper-flow/concord/internal/agentcontract"
	"github.com/sharper-flow/concord/internal/pm1fixture"
	"github.com/sharper-flow/concord/internal/store"
)

func seedAgentWorkflow(t *testing.T, s *store.Store, grant Authority) int64 {
	t.Helper()
	return seedAgentWorkflowAt(t, s, grant, store.WorkflowStepPlanChange, "plan")
}

// seedAgentWorkflowAt opens intake and installs a type's requested frontier.
func seedAgentWorkflowAt(t *testing.T, s *store.Store, grant Authority, planType store.WorkflowStepPlanType, step string) int64 {
	t.Helper()
	ctx := context.Background()
	if _, err := pm1fixture.SeedCommittedProductDomain(ctx, s, "product-1", "project-1", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	ctx, err := s.EstablishKnowledgeSourceSetProof(ctx, "work-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Transact(ctx, func(tx *store.Transaction) error {
		return store.InitializeWorkflowTx(ctx, tx, store.WorkflowInitializationRequest{WorkID: "work-1", Actor: store.WorkflowActor{PrincipalRef: grant.PrincipalRef, ClientRef: grant.ClientRef, AgentRef: grant.AgentRef, SessionRef: grant.SessionRef, ActorClass: store.ActorAgent}, Now: fixedTime()})
	}); err != nil {
		t.Fatal(err)
	}
	seedAgentPlanFrontier(t, s, "work-1", planType, step)
	version, err := workVersionForWorkflow(t, s)
	if err != nil {
		t.Fatal(err)
	}
	return version
}

func workVersionForWorkflow(t *testing.T, s *store.Store) (int64, error) {
	t.Helper()
	var version int64
	err := s.DatabaseForTesting().QueryRow(`SELECT version FROM work_items WHERE id='work-1'`).Scan(&version)
	return version, err
}

func TestWorkflowInsertBeforeRetry(t *testing.T) {
	ctx := context.Background()
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_transition"})
	version := seedAgentWorkflow(t, s, grant)
	scopeVersion, _, err := s.ScopeVersion(ctx, "project-1")
	if err != nil {
		t.Fatal(err)
	}
	env := mutationEnvelope(grant, scopeVersion)
	input := retryJSON(map[string]any{
		"work_id": "work-1", "expected_version": version, "action_id": "insert_step",
		"fields":          map[string]any{"id": "plan-review", "after": []string{"clarify"}, "before": []string{"implement"}, "helper": "concord-review", "reviewed": true, "reason": "review plan"},
		"idempotency_key": "insert-before-retry",
	})
	request := InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: input}
	first, err := Dispatch(ctx, s, service, request, env)
	if err != nil || first.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("initial insert response=%+v error=%+v err=%v", first, first.Error, err)
	}
	var firstVersion int64
	var firstPlan string
	if err := s.DatabaseForTesting().QueryRow(`SELECT w.version,i.step_plan FROM work_items w JOIN workflow_instances i ON i.work_id=w.id WHERE w.id='work-1'`).Scan(&firstVersion, &firstPlan); err != nil {
		t.Fatal(err)
	}
	replay, err := Dispatch(ctx, s, service, request, env)
	if err != nil || replay.Outcome != agentcontract.OutcomeOK || string(replay.Result) != string(first.Result) {
		t.Fatalf("replay=%+v err=%v; want original result=%s", replay, err, first.Result)
	}
	var secondVersion int64
	var secondPlan string
	if err := s.DatabaseForTesting().QueryRow(`SELECT w.version,i.step_plan FROM work_items w JOIN workflow_instances i ON i.work_id=w.id WHERE w.id='work-1'`).Scan(&secondVersion, &secondPlan); err != nil {
		t.Fatal(err)
	}
	var plan store.WorkflowStepPlan
	if err := json.Unmarshal([]byte(secondPlan), &plan); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, step := range plan.Steps {
		if step.ID == "plan-review" {
			count++
		}
	}
	if firstVersion != secondVersion || firstPlan != secondPlan || count != 1 {
		t.Fatalf("replay changed plan or version, or inserted %d review steps", count)
	}
}

func TestWorkflowReplaySurvivesAmbientScopeDrift(t *testing.T) {
	r, _, raw, first := committedWorkflowReplay(t)
	before := workflowReplayEffectCounts(t, r.Store)
	r.Envelope.ScopeVersion = "drifted-scope-version"
	r.Envelope.RequestID = "replay-after-drift"
	replay, err := Dispatch(context.Background(), r.Store, r.Authority, InvokeRequest{Tool: r.Tool, Operation: r.Operation, Input: raw}, r.Envelope)
	if err != nil || replay.Outcome != agentcontract.OutcomeOK || string(replay.Result) != string(first.Result) {
		t.Fatalf("replay=%+v error=%+v err=%v; want original result", replay, replay.Error, err)
	}
	if workflowReplayEffectCounts(t, r.Store) != before {
		t.Fatal("replay changed durable progress")
	}
}

func TestWorkflowReplayTransactionUsesCommittedResponse(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_transition"})
	version := seedAgentWorkflow(t, s, grant)
	scopeVersion, _, err := s.ScopeVersion(ctx, "project-1")
	if err != nil {
		t.Fatal(err)
	}
	env := mutationEnvelope(grant, scopeVersion)
	input := retryJSON(map[string]any{"work_id": "work-1", "expected_version": version, "action_id": "record_plan", "fields": agentPlanFields(), "idempotency_key": "tx-replay-owner"})
	first, err := Dispatch(ctx, s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: input}, env)
	if err != nil || first.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("initial workflow response=%+v err=%v", first, err)
	}
	// Exercise the transaction-bound replay window, including its durable
	// metadata write, without reapplying the already committed action.
	before := workflowReplayEffectCounts(t, s)
	commits := s.DurableCommits()
	var in actionMutationInput
	if err := json.Unmarshal(input, &in); err != nil {
		t.Fatal(err)
	}
	r := runtime{Store: s, Authority: service, Envelope: env, Tool: "concord_work_transition", Operation: "workflow_action"}
	var response agentcontract.Envelope
	var rejected, mutated bool
	err = store.AuthorizeWorkflowActionAtBoundaryWithPreflightTx(ctx, s, store.WorkflowActionPreflightRequest{WorkID: in.WorkID, ExpectedVersion: in.ExpectedVersion, ActionID: in.ActionID}, r.workflowActionReplayPreflight(ctx, agentcontract.NewBase(r.Tool, r.Operation), mutationDigest(r.Tool, r.Operation, env, input), grant, in, &response, &rejected), nil, func(*store.Transaction) error {
		mutated = true
		return nil
	})
	if mutated || workflowReplayEffectCounts(t, s) != before {
		t.Fatalf("STOP: transaction replay repeated an effect: mutated=%t before=%+v after=%+v", mutated, before, workflowReplayEffectCounts(t, s))
	}
	if rejected {
		t.Fatalf("transaction replay refused its committed response: response=%+v err=%v", response.Error, err)
	}
	if err != nil || response.Outcome != agentcontract.OutcomeOK || string(response.Result) != string(first.Result) {
		t.Fatalf("transaction replay response=%+v err=%v, want original result=%s", response, err, first.Result)
	}
	if err := response.Validate(); err != nil {
		t.Fatalf("replay envelope: %v", err)
	}
	requireReplayCommit(t, s, "tx-replay-owner", commits, 0, true)
}

func TestWorkflowReplaySurvivesMissingSessionWorktree(t *testing.T) {
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_transition"})
	version := seedAgentWorkflow(t, s, grant)
	scope, _, err := s.ScopeVersion(t.Context(), "project-1")
	if err != nil {
		t.Fatal(err)
	}
	env := mutationEnvelope(grant, scope)
	env.Worktree = t.TempDir()
	env.Directory = env.Worktree
	raw := retryJSON(map[string]any{"work_id": "work-1", "expected_version": version, "action_id": "record_plan", "idempotency_key": "replay-missing-worktree", "fields": agentPlanFields()})
	first := dispatchMutation(t, s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: raw}, env)
	if first.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("initial workflow action: %+v", first.Error)
	}
	before := workflowReplayEffectCounts(t, s)
	missing, moved := env.Worktree, env.Worktree+"-moved"
	if err := os.Rename(missing, moved); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Rename(moved, missing); err != nil {
			t.Error(err)
		}
	})
	replay := dispatchMutation(t, s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: raw}, env)
	if replay.Outcome != agentcontract.OutcomeOK || string(replay.Result) != string(first.Result) {
		t.Fatalf("stored workflow replay depended on the live worktree: %+v", replay.Error)
	}
	if workflowReplayEffectCounts(t, s) != before {
		t.Fatal("stored workflow replay changed durable progress")
	}
}

type workflowReplayEffects struct {
	Events, Operations int
	Version            int64
	CurrentRows        string
}

func workflowReplayEffectCounts(t *testing.T, s *store.Store) workflowReplayEffects {
	t.Helper()
	var counts workflowReplayEffects
	for table, target := range map[string]*int{"effect_receipts": &counts.Events, "durable_operations": &counts.Operations} {
		if err := s.DatabaseForTesting().QueryRow(`SELECT count(*) FROM ` + table).Scan(target); err != nil {
			t.Fatal(err)
		}
	}
	counts.Version = workOneVersion(t, s)
	counts.CurrentRows = agentCurrentEffects(t, s)
	return counts
}

func TestWorkflowReplayStoresCommittedResponse(t *testing.T) {
	t.Parallel()
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_transition"})
	version := seedAgentWorkflow(t, s, grant)
	scopeVersion, _, err := s.ScopeVersion(context.Background(), "project-1")
	if err != nil {
		t.Fatal(err)
	}
	env := mutationEnvelope(grant, scopeVersion)
	input := retryJSON(map[string]any{"work_id": "work-1", "expected_version": version, "action_id": "record_plan", "fields": agentPlanFields(), "idempotency_key": "no-response-copy"})
	response, err := Dispatch(context.Background(), s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: input}, env)
	if err != nil || response.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("workflow response=%+v err=%v", response, err)
	}
	var payload, refs, events string
	if err := s.DatabaseForTesting().QueryRow(`SELECT result_payload,changed_refs,result_event_ids FROM idempotency_records WHERE idempotency_key='no-response-copy'`).Scan(&payload, &refs, &events); err != nil {
		t.Fatal(err)
	}
	if payload != string(response.Result) {
		t.Fatalf("committed workflow response not retained: payload=%s response=%s", payload, response.Result)
	}
	var changed []agentcontract.ChangedRef
	if err := json.Unmarshal([]byte(refs), &changed); err != nil || response.ChangedRefs == nil || !reflect.DeepEqual(changed, *response.ChangedRefs) {
		t.Fatalf("committed changed references lost: refs=%s response=%+v err=%v", refs, response.ChangedRefs, err)
	}
	if events == "[]" {
		t.Fatal("result identity references were discarded")
	}
	digest := mutationDigest("concord_work_transition", "workflow_action", env, input)
	owner, err := readOperationResult(context.Background(), s, "workflow-"+digest[7:31])
	if err != nil || owner.ResultKind != "completed" || len(owner.ResultPayload) == 0 || len(owner.ChangedRefs) != 1 {
		t.Fatalf("durable owner=%+v err=%v", owner, err)
	}
	prior, found, err := s.LookupMutationIdempotency(context.Background(), store.MutationIdempotencyKey{PrincipalRef: grant.PrincipalRef, Tool: "concord_work_transition", OperationKind: "workflow_action", IdempotencyKey: "no-response-copy"})
	if err != nil || !found {
		t.Fatalf("completed response record found=%t err=%v", found, err)
	}
	snapshot, err := retainedMutationResponse(prior.AuthorizedScopeSnapshot)
	wantScope := &agentcontract.Scope{ProductID: "product-1", ProjectIDs: []string{"project-1"}, WorkIDs: []string{"work-1"}, ScopeVersion: scopeVersion}
	if err != nil || !reflect.DeepEqual(snapshot.ResolvedScope, wantScope) || response.NextValidIntents == nil || !reflect.DeepEqual(snapshot.NextValidIntents, *response.NextValidIntents) || !reflect.DeepEqual(snapshot.Omissions, response.Omissions) {
		t.Fatalf("committed response metadata differs: snapshot=%+v response=%+v err=%v", snapshot, response, err)
	}
}

func TestWorkflowReplayOwnerClassifications(t *testing.T) {
	t.Parallel()
	for _, vector := range []struct {
		name, kind, ownerPayload, ownerDigest, scope string
		missing                                      bool
		missingPayload                               bool
		want                                         agentcontract.Outcome
	}{
		{name: "completed", kind: "completed", want: agentcontract.OutcomeOK},
		{name: "unsupported result kind", kind: "future_result", want: agentcontract.OutcomeError},
		{name: "malformed result", kind: "completed", ownerPayload: "{}", want: agentcontract.OutcomeError},
		{name: "different producer manifest", kind: "completed", ownerDigest: "sha256:" + strings.Repeat("0", 64), want: agentcontract.OutcomeOK},
		{name: "incompatible result from different producer manifest", kind: "completed", ownerDigest: "sha256:" + strings.Repeat("0", 64), ownerPayload: "{}", want: agentcontract.OutcomeError},
		{name: "missing owner", kind: "completed", missing: true, want: agentcontract.OutcomeError},
		{name: "missing response payload", kind: "completed", missingPayload: true, want: agentcontract.OutcomeError},
		{name: "missing response metadata", kind: "completed", scope: `{"product_id":"product-1","project_ids":["project-1"]}`, want: agentcontract.OutcomeOK},
		{name: "unreadable scope", kind: "completed", scope: "not JSON", want: agentcontract.OutcomeError},
		{name: "unauthorized original scope", kind: "completed", scope: `{"product_id":"another-product","project_ids":["project-1"]}`, want: agentcontract.OutcomeError},
	} {
		t.Run(vector.name, func(t *testing.T) {
			s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_transition"})
			version := seedAgentWorkflow(t, s, grant)
			scopeVersion, _, err := s.ScopeVersion(context.Background(), "project-1")
			if err != nil {
				t.Fatal(err)
			}
			env := mutationEnvelope(grant, scopeVersion)
			raw := retryJSON(map[string]any{"work_id": "work-1", "expected_version": version, "action_id": "record_plan", "fields": agentPlanFields(), "idempotency_key": "owner-classification"})
			opID := seedCurrentWorkflowActionReplay(t, s, env, raw, vector.kind)
			changed := agentcontract.ChangedRef{EntityKind: "work_item", ID: "work-1", Version: strconv.FormatInt(version, 10)}
			refs, _ := json.Marshal([]string{`{"entity_kind":"work_item","id":"work-1","version":` + strconv.FormatInt(version, 10) + `}`})
			payload, _ := json.Marshal(map[string]any{"changed_refs": mutationResultChangedRefs([]agentcontract.ChangedRef{changed}), "next_valid_intents": []any{}, "operation_id": opID})
			if vector.ownerPayload != "" {
				payload = []byte(vector.ownerPayload)
			}
			if _, err := s.DatabaseForTesting().Exec(`UPDATE durable_operations SET result_payload=?,changed_refs=? WHERE op_id=?`, string(payload), string(refs), opID); err != nil {
				t.Fatal(err)
			}
			if vector.ownerDigest != "" {
				if _, err := s.DatabaseForTesting().Exec(`UPDATE durable_operations SET contract_digest=? WHERE op_id=?`, vector.ownerDigest, opID); err != nil {
					t.Fatal(err)
				}
			}
			if vector.missing {
				if _, err := s.DatabaseForTesting().Exec(`DELETE FROM durable_operations WHERE op_id=?`, opID); err != nil {
					t.Fatal(err)
				}
			}
			if vector.missingPayload {
				if _, err := s.DatabaseForTesting().Exec(`UPDATE idempotency_records SET result_payload='{}',changed_refs='[]' WHERE op_id=?`, opID); err != nil {
					t.Fatal(err)
				}
			}
			if vector.scope != "" {
				if vector.name == "missing response metadata" {
					var retained string
					if err := s.DatabaseForTesting().QueryRow(`SELECT result_payload FROM idempotency_records WHERE op_id=?`, opID).Scan(&retained); err != nil {
						t.Fatal(err)
					}
					if _, err := s.DatabaseForTesting().Exec(`UPDATE idempotency_records SET result_payload=? WHERE op_id=?`, string(legacyResultPayload(t, json.RawMessage(retained))), opID); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := s.DatabaseForTesting().Exec(`UPDATE idempotency_records SET authorized_scope_snapshot=? WHERE op_id=?`, vector.scope, opID); err != nil {
					t.Fatal(err)
				}
			}
			before := workflowReplayEffectCounts(t, s)
			beforeCommits := s.DurableCommits()
			public, err := Dispatch(context.Background(), s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: raw}, env)
			if err != nil {
				t.Fatal(err)
			}
			r := runtime{Store: s, Authority: service, Envelope: env, Tool: "concord_work_transition", Operation: "workflow_action"}
			transaction := workflowTransactionReplay(t, r, grant, raw)
			if transaction.Outcome != vector.want || transaction.Outcome != public.Outcome {
				t.Fatalf("transaction=%+v public=%+v want=%s", transaction, public, vector.want)
			}
			if vector.want == agentcontract.OutcomeOK && string(transaction.Result) != string(public.Result) {
				t.Fatalf("transaction result=%s public=%s", transaction.Result, public.Result)
			}
			if !sameWorkflowReplayError(transaction.Error, public.Error) {
				t.Fatalf("classification mismatch: transaction=%+v public=%+v", transaction, public)
			}
			if err := transaction.Validate(); err != nil {
				t.Fatalf("transaction envelope: %v", err)
			}
			if workflowReplayEffectCounts(t, s) != before {
				t.Fatal("replay changed events, operations, attempts, dispatches or work version")
			}
			if vector.want == agentcontract.OutcomeError && (replayMetadataCount(t, s, "owner-classification") != 0 || s.DurableCommits() != beforeCommits) {
				t.Fatal("refused replay committed metadata or a durable write")
			}
			if vector.missingPayload {
				if transaction.Error == nil || transaction.Error.EffectState != agentcontract.EffectPossible || transaction.Error.RetrySafe {
					t.Fatalf("incomplete committed response lost effect truth: %+v", transaction.Error)
				}
			}
		})
	}
}

func sameWorkflowReplayError(left, right *agentcontract.TypedError) bool {
	if left == nil || right == nil {
		return left == right
	}
	return left.Kind == right.Kind && left.RetrySafe == right.RetrySafe && left.EffectState == right.EffectState && reflect.DeepEqual(left.RecoveryAction, right.RecoveryAction)
}

func workflowTransactionReplay(t *testing.T, r runtime, grant Authority, raw json.RawMessage) agentcontract.Envelope {
	t.Helper()
	var in actionMutationInput
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	base := agentcontract.NewBase(r.Tool, r.Operation)
	var response agentcontract.Envelope
	var rejected, mutated bool
	err := store.AuthorizeWorkflowActionAtBoundaryWithPreflightTx(context.Background(), r.Store, store.WorkflowActionPreflightRequest{WorkID: in.WorkID, ExpectedVersion: in.ExpectedVersion, ActionID: in.ActionID}, r.workflowActionReplayPreflight(context.Background(), base, mutationDigest(r.Tool, r.Operation, r.Envelope, raw), grant, in, &response, &rejected), nil, func(*store.Transaction) error {
		mutated = true
		return nil
	})
	if mutated {
		t.Fatal("transaction replay reached the business mutation")
	}
	if err != nil && !rejected {
		return failureEnvelope(base, err)
	}
	return response
}

func TestIdempotencyAuthorityLifetimeReplay(t *testing.T) {
	t.Parallel()
	for _, age := range []time.Duration{time.Hour, 30 * 24 * time.Hour, 10 * 365 * 24 * time.Hour} {
		t.Run(age.String(), func(t *testing.T) {
			r, grant, raw, first := committedWorkflowReplay(t)
			stamp := fixedTime().Add(-age).Format(time.RFC3339Nano)
			if _, err := r.Store.DatabaseForTesting().Exec(`UPDATE idempotency_records SET first_observed_at=?,last_observed_at=? WHERE idempotency_key='retained-replay'`, stamp, stamp); err != nil {
				t.Fatal(err)
			}
			assertWorkflowReplayIdentity(t, r, grant, raw, first)
			path := r.Store.Path()
			if err := r.Store.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := store.Open(context.Background(), path)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			service := NewService(reopened)
			service.Now = fixedTime
			service.ProjectHostProber = r.Authority.ProjectHostProber
			service.ProjectHostMatcher = r.Authority.ProjectHostMatcher
			r.Store, r.Authority = reopened, service
			assertWorkflowReplayIdentity(t, r, grant, raw, first)
		})
	}
}

func TestIdempotencyDeduplicationBackupRestore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	r, grant, raw, first := committedWorkflowReplay(t)
	ownerID := "workflow-" + mutationDigest(r.Tool, r.Operation, r.Envelope, raw)[7:31]
	ownerBefore, err := readOperationResult(ctx, r.Store, ownerID)
	if err != nil {
		t.Fatal(err)
	}
	indexBefore := workflowReplayIndex(t, r.Store)
	var watermark int64
	if err := r.Store.DatabaseForTesting().QueryRow(`SELECT revision FROM store_revision WHERE id=1`).Scan(&watermark); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "backup.db")
	if _, err := store.Backup(ctx, r.Store, backup); err != nil {
		t.Fatal(err)
	}
	restoredPath := filepath.Join(t.TempDir(), "restored.db")
	restoreReport, err := store.RestoreBackup(ctx, backup, restoredPath)
	if err != nil {
		t.Fatal(err)
	}
	if restoreReport.SourceSnapshot.EventWatermark != watermark || restoreReport.RestoredDatabase.EventWatermark != watermark || restoreReport.RestoredDatabase.SchemaVersion != store.CurrentSchemaVersion() {
		t.Fatalf("restore inventories do not preserve the store revision: %+v", restoreReport)
	}
	restored, err := store.Open(ctx, restoredPath)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	service := NewService(restored)
	service.Now = fixedTime
	service.ProjectHostProber = r.Authority.ProjectHostProber
	service.ProjectHostMatcher = r.Authority.ProjectHostMatcher
	r.Store, r.Authority = restored, service
	if workflowReplayIndex(t, restored) != indexBefore {
		t.Fatal("backup or restore changed idempotency index")
	}
	ownerAfter, err := readOperationResult(ctx, restored, ownerID)
	if err != nil || !reflect.DeepEqual(ownerBefore, ownerAfter) {
		t.Fatalf("durable owner changed: before=%+v after=%+v err=%v", ownerBefore, ownerAfter, err)
	}
	assertWorkflowReplayIdentity(t, r, grant, raw, first)
}

func committedWorkflowReplay(t *testing.T) (runtime, Authority, json.RawMessage, agentcontract.Envelope) {
	t.Helper()
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_transition"})
	ctx := context.Background()
	if _, err := pm1fixture.SeedCommittedProductDomain(ctx, s, "product-1", "project-1", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	ctx = agentWorkflowSourceProof(t, ctx, s, "work-1")
	if err := s.Transact(ctx, func(tx *store.Transaction) error {
		return store.InitializeWorkflowTx(ctx, tx, store.WorkflowInitializationRequest{WorkID: "work-1", Actor: store.WorkflowActor{PrincipalRef: grant.PrincipalRef, ClientRef: grant.ClientRef, AgentRef: grant.AgentRef, SessionRef: grant.SessionRef, ActorClass: store.ActorAgent}, Now: fixedTime()})
	}); err != nil {
		t.Fatal(err)
	}
	version := workOneVersion(t, s)
	scopeVersion, _, err := s.ScopeVersion(context.Background(), "project-1")
	if err != nil {
		t.Fatal(err)
	}
	env := mutationEnvelope(grant, scopeVersion)
	raw := json.RawMessage(`{"work_id":"work-1","expected_version":` + strconv.FormatInt(version, 10) + `,"action_id":"record_intake","fields":{"outcome":"proceed"},"idempotency_key":"retained-replay"}`)
	first, err := Dispatch(context.Background(), s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: raw}, env)
	if err != nil || first.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("initial committed action=%+v err=%v", first, err)
	}
	return runtime{Store: s, Authority: service, Envelope: env, Tool: "concord_work_transition", Operation: "workflow_action"}, grant, raw, first
}

func assertWorkflowReplayIdentity(t *testing.T, r runtime, grant Authority, raw json.RawMessage, first agentcontract.Envelope) {
	t.Helper()
	before := workflowReplayEffectCounts(t, r.Store)
	replay, err := Dispatch(context.Background(), r.Store, r.Authority, InvokeRequest{Tool: r.Tool, Operation: r.Operation, Input: raw}, r.Envelope)
	if err != nil || replay.Outcome != agentcontract.OutcomeOK || string(replay.Result) != string(first.Result) {
		t.Fatalf("read replay=%+v err=%v", replay, err)
	}
	transaction := workflowTransactionReplay(t, r, grant, raw)
	if transaction.Outcome != agentcontract.OutcomeOK || string(transaction.Result) != string(first.Result) {
		t.Fatalf("transaction replay=%+v", transaction)
	}
	conflicting := json.RawMessage(strings.Replace(string(raw), `"outcome":"proceed"`, `"outcome":"decline"`, 1))
	conflict := workflowTransactionReplay(t, r, grant, conflicting)
	publicConflict, err := Dispatch(context.Background(), r.Store, r.Authority, InvokeRequest{Tool: r.Tool, Operation: r.Operation, Input: conflicting}, r.Envelope)
	if err != nil || conflict.Error == nil || conflict.Error.Kind != "idempotency_conflict" || publicConflict.Error == nil || publicConflict.Error.Kind != "idempotency_conflict" {
		t.Fatalf("digest conflict: transaction=%+v public=%+v err=%v", conflict, publicConflict, err)
	}
	if workflowReplayEffectCounts(t, r.Store) != before {
		t.Fatal("replay or conflicting digest produced another effect")
	}
}

func workflowReplayIndex(t *testing.T, s *store.Store) string {
	t.Helper()
	var row string
	if err := s.DatabaseForTesting().QueryRow(`SELECT json_array(principal_ref,tool,operation_kind,idempotency_key,canonical_digest,op_id,result_event_ids,result_payload,changed_refs,authorized_scope_snapshot,first_observed_at,last_observed_at,replayed_count) FROM idempotency_records WHERE idempotency_key='retained-replay'`).Scan(&row); err != nil {
		t.Fatal(err)
	}
	return row
}

func TestWorkflowActionDispatchUsesStrictPreflightAuthApprovalAndReplayPath(t *testing.T) {
	t.Parallel()
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_transition"})
	version := seedAgentWorkflow(t, s, grant)
	scopeVersion, _, err := s.ScopeVersion(context.Background(), "project-1")
	if err != nil {
		t.Fatal(err)
	}
	env := mutationEnvelope(grant, scopeVersion)

	unknown := InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: json.RawMessage(`{"work_id":"work-1","expected_version":4,"action_id":"unknown-action","idempotency_key":"wf-unknown"}`)}
	refused, err := Dispatch(context.Background(), s, service, unknown, env)
	// Unknown actions are refused at the boundary before any authority read.
	if err != nil || refused.Outcome != agentcontract.OutcomeError || refused.Error == nil || refused.Error.Kind != "invalid_input" || !strings.Contains(refused.Error.Message, "action_id") {
		t.Fatalf("unknown workflow action response=%+v err=%v", refused, err)
	}
	var completed int
	if err := s.DatabaseForTesting().QueryRow(`SELECT count(*) FROM effect_receipts WHERE kind=?`, store.WorkflowActionCompleted).Scan(&completed); err != nil {
		t.Fatal(err)
	}
	if completed != 0 {
		t.Fatalf("malformed/unknown request reached authority: completed=%d", completed)
	}
	duplicate := InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: json.RawMessage(`{"work_id":"work-1","expected_version":4,"action_id":"record_proposal","action_id":"unknown-action","idempotency_key":"wf-duplicate"}`)}
	duplicateResponse, err := Dispatch(context.Background(), s, service, duplicate, env)
	if err != nil || duplicateResponse.Outcome != agentcontract.OutcomeError || duplicateResponse.Error == nil || duplicateResponse.Error.Kind != "invalid_input" {
		t.Fatalf("duplicate JSON response=%+v err=%v", duplicateResponse, err)
	}

	request := InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: retryJSON(map[string]any{"work_id": "work-1", "expected_version": version, "action_id": "record_plan", "fields": agentPlanFields(), "idempotency_key": "wf-record-plan"})}
	first, err := Dispatch(context.Background(), s, service, request, env)
	if err != nil || first.Outcome != agentcontract.OutcomeOK || first.Error != nil || len(*first.ChangedRefs) != 1 {
		t.Fatalf("workflow action response=%+v err=%v", first, err)
	}
	after := workVersion(t, s, "work-1")
	if after <= version || (*first.ChangedRefs)[0].Version != strconv.FormatInt(after, 10) {
		t.Fatalf("workflow action changed version=%s, actual=%d initial=%d", (*first.ChangedRefs)[0].Version, after, version)
	}
	var mutationPayload struct {
		WorkPins []store.WorkPin `json:"work_pins"`
	}
	if err := json.Unmarshal(first.Result, &mutationPayload); err != nil {
		t.Fatal(err)
	}
	if len(mutationPayload.WorkPins) != 1 || mutationPayload.WorkPins[0].Version != after || mutationPayload.WorkPins[0].WorkID != "work-1" {
		t.Fatalf("mutation work pins=%+v, want post-state pin", mutationPayload.WorkPins)
	}
	intents := mutationPayload.WorkPins[0].NextValidIntents
	if len(intents) == 0 || intents[0].ActionID == "" || intents[0].ExpectedVersion != after {
		t.Fatalf("mutation intents=%+v, want derived action intents", intents)
	}
	var operations, records int
	if err := s.DatabaseForTesting().QueryRow(`SELECT count(*) FROM durable_operations WHERE op_id LIKE 'workflow-%'`).Scan(&operations); err != nil {
		t.Fatal(err)
	}
	if err := s.DatabaseForTesting().QueryRow(`SELECT count(*) FROM idempotency_records WHERE operation_kind='workflow_action'`).Scan(&records); err != nil {
		t.Fatal(err)
	}
	if operations != 1 || records != 1 {
		t.Fatalf("workflow durable state operations=%d idempotency=%d", operations, records)
	}
	var contractVersion string
	if err := s.DatabaseForTesting().QueryRow(`SELECT contract_digest FROM durable_operations WHERE op_id LIKE 'workflow-%'`).Scan(&contractVersion); err != nil {
		t.Fatal(err)
	}
	if contractVersion != agentcontract.ManifestDigest {
		t.Fatalf("workflow durable contract digest=%s, want %s", contractVersion, agentcontract.ManifestDigest)
	}

	replay, err := Dispatch(context.Background(), s, service, request, env)
	if err != nil || replay.Outcome != agentcontract.OutcomeOK || replay.ChangedRefs == nil || len(*replay.ChangedRefs) != 1 {
		if replay.Error != nil {
			t.Fatalf("workflow replay response=%+v error=%+v err=%v", replay, *replay.Error, err)
		}
		t.Fatalf("workflow replay response=%+v err=%v", replay, err)
	}
	if err := s.DatabaseForTesting().QueryRow(`SELECT count(*) FROM effect_receipts WHERE kind=?`, store.WorkflowActionCompleted).Scan(&completed); err != nil {
		t.Fatal(err)
	}
	if completed != 1 {
		t.Fatalf("replay emitted duplicate action events=%d", completed)
	}
}

func TestWorkflowActionAvailabilityPrecedesPayloadAndAuthorityValidation(t *testing.T) {
	t.Parallel()
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_transition"})
	scopeVersion, _, err := s.ScopeVersion(context.Background(), "project-1")
	if err != nil {
		t.Fatal(err)
	}
	env := mutationEnvelope(grant, scopeVersion)
	request := InvokeRequest{
		Tool:      "concord_work_transition",
		Operation: "workflow_action",
		// The payload is intentionally incomplete. Strict boundary validation
		// must be reported before pinned-instance or grant validation.
		Input: json.RawMessage(`{"work_id":"missing-work","fields":{}}`),
	}
	response, dispatchErr := Dispatch(context.Background(), s, service, request, env)
	if dispatchErr != nil || response.Outcome != agentcontract.OutcomeError || response.Error == nil || response.Error.Kind != "invalid_input" {
		t.Fatalf("malformed workflow request response=%+v err=%v", response, dispatchErr)
	}
}

func TestWorkflowActionReplayVectorsUseInvokeAndAuthoritativeDurableResults(t *testing.T) {
	t.Parallel()
	for _, vector := range []struct {
		name       string
		resultKind string
		want       agentcontract.Outcome
	}{
		{name: "current success", resultKind: "completed", want: agentcontract.OutcomeOK},
	} {
		t.Run(vector.name, func(t *testing.T) {
			s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_transition"})
			version := seedAgentWorkflow(t, s, grant)
			scopeVersion, _, err := s.ScopeVersion(context.Background(), "project-1")
			if err != nil {
				t.Fatal(err)
			}
			env := mutationEnvelope(grant, scopeVersion)
			input := retryJSON(map[string]any{"work_id": "work-1", "expected_version": version, "action_id": "record_plan", "fields": agentPlanFields(), "idempotency_key": "legacy-replay-" + strings.ReplaceAll(vector.name, " ", "-")})
			opID := seedCurrentWorkflowActionReplay(t, s, env, input, vector.resultKind)
			beforeEvents := countWorkflowEvents(t, s)
			beforeVersion := workOneVersion(t, s)

			data, marshalErr := json.Marshal(struct {
				CallEnvelope CallEnvelope    `json:"call_envelope"`
				Tool         string          `json:"tool"`
				Operation    string          `json:"operation"`
				Input        json.RawMessage `json:"input"`
			}{CallEnvelope: env, Tool: "concord_work_transition", Operation: "workflow_action", Input: input})
			if marshalErr != nil {
				t.Fatal(marshalErr)
			}
			response, invokeErr := Invoke(context.Background(), s, service, data)
			if invokeErr != nil {
				t.Fatal(invokeErr)
			}
			if response.Outcome != vector.want {
				if response.Error != nil {
					t.Fatalf("%s replay outcome=%s error=%s message=%s", vector.name, response.Outcome, response.Error.Kind, response.Error.Message)
				}
				t.Fatalf("%s replay response=%+v", vector.name, response)
			}
			if vector.want == agentcontract.OutcomeOK && response.Error != nil {
				t.Fatalf("successful replay returned error=%+v", response.Error)
			}
			if err := response.Validate(); err != nil {
				t.Fatalf("replay envelope validation: %v", err)
			}
			var durableResultKind string
			if err := s.DatabaseForTesting().QueryRow(`SELECT result_kind FROM durable_operations WHERE op_id=?`, opID).Scan(&durableResultKind); err != nil {
				t.Fatal(err)
			}
			if durableResultKind != vector.resultKind {
				t.Fatalf("replay changed durable result classification from %q to %q", vector.resultKind, durableResultKind)
			}
			if got := countWorkflowEvents(t, s); got != beforeEvents {
				t.Fatalf("replay changed event count from %d to %d (op=%s)", beforeEvents, got, opID)
			}
			if got := workOneVersion(t, s); got != beforeVersion {
				t.Fatalf("replay changed work version from %d to %d", beforeVersion, got)
			}
		})
	}

}

func TestWorkflowActionRejectsLegacyEventReplay(t *testing.T) {
	t.Parallel()
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_transition"})
	version := seedAgentWorkflow(t, s, grant)
	scopeVersion, _, err := s.ScopeVersion(context.Background(), "project-1")
	if err != nil {
		t.Fatal(err)
	}
	response, err := Dispatch(context.Background(), s, service, InvokeRequest{
		Tool: "concord_work_transition", Operation: "workflow_action",
		Input: retryJSON(map[string]any{"work_id": "work-1", "expected_version": version, "action_id": "replay", "fields": map[string]any{}, "idempotency_key": "legacy-event-replay"}),
	}, mutationEnvelope(grant, scopeVersion))
	if err != nil {
		t.Fatal(err)
	}
	// Removed actions are refused by the boundary schema, not the store.
	if response.Outcome != agentcontract.OutcomeError || response.Error == nil || response.Error.Kind != "invalid_input" || !strings.Contains(response.Error.Message, "action_id") {
		t.Fatalf("legacy event replay response=%+v", response)
	}
}

func TestWorkflowActionReplayRejectsOldSurfaceResultShapeAndDigest(t *testing.T) {
	t.Parallel()
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_transition"})
	version := seedAgentWorkflow(t, s, grant)
	scopeVersion, _, err := s.ScopeVersion(context.Background(), "project-1")
	if err != nil {
		t.Fatal(err)
	}
	env := mutationEnvelope(grant, scopeVersion)
	input := retryJSON(map[string]any{"work_id": "work-1", "expected_version": version, "action_id": "record_plan", "fields": agentPlanFields(), "idempotency_key": "current-replay-shape"})
	opID := seedCurrentWorkflowActionReplay(t, s, env, input, "completed")
	if _, err := s.DatabaseForTesting().Exec(`UPDATE durable_operations SET result_payload=? WHERE op_id=?`, `{"changed_refs":["work-1"],"next_valid_intents":[],"operation_id":"`+opID+`"}`, opID); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(struct {
		CallEnvelope CallEnvelope    `json:"call_envelope"`
		Tool         string          `json:"tool"`
		Operation    string          `json:"operation"`
		Input        json.RawMessage `json:"input"`
	}{CallEnvelope: env, Tool: "concord_work_transition", Operation: "workflow_action", Input: input})
	if err != nil {
		t.Fatal(err)
	}
	response, err := Invoke(context.Background(), s, service, data)
	if err != nil {
		t.Fatal(err)
	}
	if response.Outcome != agentcontract.OutcomeError || response.Error == nil || response.Error.Kind != "malformed_response" {
		t.Fatalf("old result shape replay response=%+v", response)
	}
}

func seedCurrentWorkflowActionReplay(t *testing.T, s *store.Store, env CallEnvelope, input json.RawMessage, resultKind string) string {
	t.Helper()
	digest := mutationDigest("concord_work_transition", "workflow_action", env, input)
	opID := "workflow-" + digest[7:31]
	version := workOneVersion(t, s)
	changedRef := `{"entity_kind":"work_item","id":"work-1","version":` + strconv.FormatInt(version, 10) + `}`
	resultPayload := `{"changed_refs":[` + changedRef + `],"next_valid_intents":[],"operation_id":"` + opID + `"}`
	changedRefs := `[` + strconv.Quote(changedRef) + `]`
	scope := `{"product_id":"product-1","project_ids":["project-1"],"work_ids":["work-1"],"scope_version":"` + env.ScopeVersion + `"}`
	_, err := s.DatabaseForTesting().Exec(`INSERT INTO durable_operations(op_id,attempt_epoch,work_id,workflow_type_ref,workflow_type_digest,step_id,step_kind,accepted_inputs_digest,accepted_scope_snapshot,result_kind,result_payload,evidence_refs,changed_refs,principal_ref,request_id,observed_at,completed_at,contract_digest) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, opID, 1, "work-1", "change", "", "plan", "internal_sqlite", "sha256:legacy-input", scope, "completed", resultPayload, "[]", changedRefs, env.PrincipalRef, env.RequestID, fixedTime().Format(time.RFC3339Nano), fixedTime().Format(time.RFC3339Nano), agentcontract.ManifestDigest)
	if err != nil {
		t.Fatal(err)
	}
	if resultKind != "completed" {
		if _, err := s.DatabaseForTesting().Exec(`UPDATE durable_operations SET result_kind=? WHERE op_id=?`, resultKind, opID); err != nil {
			if resultKind == "future_result" {
				if _, pragmaErr := s.DatabaseForTesting().Exec(`PRAGMA ignore_check_constraints=ON`); pragmaErr != nil {
					t.Fatal(pragmaErr)
				}
				if _, updateErr := s.DatabaseForTesting().Exec(`UPDATE durable_operations SET result_kind=? WHERE op_id=?`, resultKind, opID); updateErr != nil {
					t.Fatal(updateErr)
				}
			} else {
				t.Fatal(err)
			}
		}
	}
	err = s.Transact(context.Background(), func(tx *store.Transaction) error {
		record := store.MutationIdempotencyInsert{Key: store.MutationIdempotencyKey{PrincipalRef: env.PrincipalRef, Tool: "concord_work_transition", OperationKind: "workflow_action", IdempotencyKey: idempotencyKey(input)}, CanonicalDigest: digest, OperationID: opID, ResultEventIDs: "[]", ResultPayload: "{}", ChangedRefs: "[]", AuthorizedScopeSnapshot: scope, ObservedAt: fixedTime()}
		if resultKind == "completed" {
			r := runtime{Store: s, Tool: "concord_work_transition", Operation: "workflow_action"}
			changed := []agentcontract.ChangedRef{{EntityKind: "work_item", ID: "work-1", Version: strconv.FormatInt(version, 10)}}
			payload, intents, pinless, err := r.enrichMutationPayloadTx(context.Background(), tx, json.RawMessage(resultPayload), changed)
			if err != nil {
				return err
			}
			var originalScope map[string]any
			if err := json.Unmarshal([]byte(scope), &originalScope); err != nil {
				return err
			}
			base := agentcontract.NewBase(r.Tool, r.Operation)
			base.Omissions = append(base.Omissions, mutationPinOmissions(pinless)...)
			response := r.mutationResult(base, payload, changed, intents, pinless...)
			if response.Outcome != agentcontract.OutcomeOK {
				t.Fatalf("completed response fixture: %+v", response.Error)
			}
			metadata, err := json.Marshal(mutationResponseScope(originalScope, scopeFromMap(originalScope), response, pinless))
			if err != nil {
				return err
			}
			refs, err := json.Marshal(changed)
			if err != nil {
				return err
			}
			record.ResultPayload, record.ChangedRefs, record.AuthorizedScopeSnapshot = string(payload), string(refs), string(metadata)
		}
		return store.InsertMutationIdempotencyTx(context.Background(), tx, record)
	})
	if err != nil {
		t.Fatal(err)
	}
	return opID
}

func readOperationResult(ctx context.Context, s *store.Store, opID string) (store.OperationResult, error) {
	var result store.OperationResult
	err := s.Transact(ctx, func(tx *store.Transaction) error {
		var err error
		result, err = store.OperationResultTx(ctx, tx, opID)
		return err
	})
	return result, err
}

func countWorkflowEvents(t *testing.T, s *store.Store) int {
	t.Helper()
	var count int
	if err := s.DatabaseForTesting().QueryRow(`SELECT last FROM store_sequences WHERE name='effect'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestWorkflowActionDispatchPersistsDefinitionContract(t *testing.T) {
	t.Parallel()
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_transition"})
	version := seedAgentWorkflow(t, s, grant)
	scopeVersion, _, err := s.ScopeVersion(context.Background(), "project-1")
	if err != nil {
		t.Fatal(err)
	}
	env := mutationEnvelope(grant, scopeVersion)
	fields := workflowContractFieldsFixture()
	fields["architecture_binding"] = workflowArchitectureBindingForSeededRegistry(t, s)
	input := retryJSON(map[string]any{"work_id": "work-1", "expected_version": version, "action_id": "approve_contract", "fields": fields, "idempotency_key": "wf-approve-contract"})
	approved, err := Dispatch(context.Background(), s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: input}, env)
	if err != nil || approved.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("approved workflow action response=%+v err=%v", approved.Error, err)
	}
	resume, err := store.ReadWorkflowResume(context.Background(), s, "work-1")
	if err != nil {
		t.Fatal(err)
	}
	if resume.Type != store.WorkflowStepPlanChange || len(resume.NextSteps) != 1 || resume.NextSteps[0] != "plan" {
		t.Fatalf("unexpected plan frontier: %+v", resume)
	}
	wantBinding := workflowArchitectureBindingForSeededRegistry(t, s)
	var homeDomain string
	if err := s.DatabaseForTesting().QueryRow(`SELECT b.home_domain_id FROM workflow_architecture_bindings b JOIN workflow_contracts c ON c.work_id=b.work_id AND c.contract_version=b.contract_version WHERE b.work_id='work-1' AND c.superseded_by IS NULL`).Scan(&homeDomain); err != nil {
		t.Fatal(err)
	}
	if homeDomain != wantBinding["home_domain_id"] {
		t.Fatalf("agent approval did not persist readable architecture binding: %s", homeDomain)
	}
}
