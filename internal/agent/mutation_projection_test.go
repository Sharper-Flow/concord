package agent

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sharper-flow/concord/internal/agentcontract"
	"github.com/sharper-flow/concord/internal/pm1fixture"
	"github.com/sharper-flow/concord/internal/store"
)

func TestNewWorkflowReceiptSingleIntentCopyAndReplay(t *testing.T) {
	source, grant, raw, first := committedWorkflowReplay(t)
	key := store.MutationIdempotencyKey{PrincipalRef: grant.PrincipalRef, Tool: source.Tool, OperationKind: source.Operation, IdempotencyKey: "retained-replay"}
	prior, found, err := source.Store.LookupMutationIdempotency(t.Context(), key)
	if err != nil || !found {
		t.Fatalf("receipt: found=%t err=%v", found, err)
	}
	var payload struct {
		Intents json.RawMessage `json:"next_valid_intents"`
		Pins    []store.WorkPin `json:"work_pins"`
	}
	if err := json.Unmarshal([]byte(prior.ResultPayload), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Intents != nil {
		t.Error("stored payload repeats next_valid_intents")
	}
	if len(payload.Pins) != 1 || len(payload.Pins[0].NextValidIntents) == 0 {
		t.Error("stored pin does not carry intents")
	}
	snapshot, err := retainedMutationResponse(prior.AuthorizedScopeSnapshot)
	if err != nil || len(snapshot.NextValidIntents) != 0 {
		t.Errorf("stored envelope repeats intents: %+v err=%v", snapshot.NextValidIntents, err)
	}
	replay, err := Dispatch(t.Context(), source.Store, source.Authority, InvokeRequest{Tool: source.Tool, Operation: source.Operation, Input: raw}, source.Envelope)
	firstBytes, firstErr := json.Marshal(first)
	replayBytes, replayErr := json.Marshal(replay)
	if err != nil || firstErr != nil || replayErr != nil || !bytes.Equal(firstBytes, replayBytes) {
		t.Errorf("replay differs: err=%v firstErr=%v replayErr=%v", err, firstErr, replayErr)
	}
}

func TestOldWorkflowReceiptRemainsUnchanged(t *testing.T) {
	source, grant, raw, first := committedWorkflowReplay(t)
	key := store.MutationIdempotencyKey{PrincipalRef: grant.PrincipalRef, Tool: source.Tool, OperationKind: source.Operation, IdempotencyKey: "retained-replay"}
	prior, found, err := source.Store.LookupMutationIdempotency(t.Context(), key)
	if err != nil || !found {
		t.Fatalf("receipt: found=%t err=%v", found, err)
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal([]byte(prior.ResultPayload), &payload); err != nil {
		t.Fatal(err)
	}
	var pins []store.WorkPin
	if err := json.Unmarshal(payload["work_pins"], &pins); err != nil || len(pins) != 1 {
		t.Fatalf("pins: %v", err)
	}
	intents := nextIntentsFromPin(pins[0])
	payload["next_valid_intents"] = retryJSON(mutationResultIntents(intents))
	var scope map[string]any
	if err := json.Unmarshal([]byte(prior.AuthorizedScopeSnapshot), &scope); err != nil {
		t.Fatal(err)
	}
	scope["mutation_response"].(map[string]any)["next_valid_intents"] = intents
	oldPayload := string(retryJSON(payload))
	oldScope := string(retryJSON(scope))
	if _, err := source.Store.DatabaseForTesting().Exec(`UPDATE idempotency_records SET result_payload=?, authorized_scope_snapshot=? WHERE op_id=?`, oldPayload, oldScope, prior.OperationID); err != nil {
		t.Fatal(err)
	}
	before, found, err := source.Store.LookupMutationIdempotency(t.Context(), key)
	if err != nil || !found {
		t.Fatal(err)
	}
	row := func() string {
		t.Helper()
		var value string
		if err := source.Store.DatabaseForTesting().QueryRow(`SELECT json_array(principal_ref,tool,operation_kind,idempotency_key,canonical_digest,op_id,result_event_ids,first_observed_at,result_payload,changed_refs,authorized_scope_snapshot) FROM idempotency_records WHERE op_id=?`, prior.OperationID).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	bookkeeping := func() (int, string) {
		t.Helper()
		var count int
		var observed string
		if err := source.Store.DatabaseForTesting().QueryRow(`SELECT replayed_count,last_observed_at FROM idempotency_records WHERE op_id=?`, prior.OperationID).Scan(&count, &observed); err != nil {
			t.Fatal(err)
		}
		return count, observed
	}
	beforeRow := row()
	beforeCount, _ := bookkeeping()
	replay, err := Dispatch(t.Context(), source.Store, source.Authority, InvokeRequest{Tool: source.Tool, Operation: source.Operation, Input: raw}, source.Envelope)
	if err != nil || replay.Outcome != agentcontract.OutcomeOK || string(replay.Result) != oldPayload || !reflect.DeepEqual(replay.ChangedRefs, first.ChangedRefs) || !reflect.DeepEqual(replay.Omissions, first.Omissions) || replay.NextValidIntents == nil || !reflect.DeepEqual(*replay.NextValidIntents, intents) {
		t.Fatalf("old replay changed: %+v err=%v", replay.Error, err)
	}
	first.Result = json.RawMessage(oldPayload)
	first.NextValidIntents = &intents
	first.ManifestDigest = replay.ManifestDigest
	expectedBytes, expectedErr := json.Marshal(first)
	replayBytes, replayErr := json.Marshal(replay)
	if expectedErr != nil || replayErr != nil || !bytes.Equal(expectedBytes, replayBytes) {
		t.Errorf("old envelope changed beyond its manifest digest: expectedErr=%v replayErr=%v", expectedErr, replayErr)
	}
	replayedCount, replayedAt := bookkeeping()
	if replayedCount != beforeCount+1 || replayedAt != source.Authority.now().UTC().Format(time.RFC3339Nano) {
		t.Errorf("replay bookkeeping count=%d time=%s; want count=%d and acknowledgement time", replayedCount, replayedAt, beforeCount+1)
	}
	if row() != beforeRow {
		t.Error("old row content changed after replay")
	}
	reader := runtime{Store: source.Store, Tool: "concord_work_trace", Operation: "mutation_result", Envelope: source.Envelope, Reader: grant}
	out, err := reader.readMutationResult(t.Context(), agentcontract.NewBase(reader.Tool, reader.Operation), retryJSON(map[string]any{"source_tool": key.Tool, "source_operation": key.OperationKind, "idempotency_key": key.IdempotencyKey, "digest": mutationDocumentDigest([]byte(oldPayload))}))
	var page mutationFragmentPage
	if err != nil || out.Error != nil || json.Unmarshal(out.Result, &page) != nil || !page.DocumentComplete || page.Data != oldPayload {
		t.Fatalf("old document read changed: %+v err=%v", out.Error, err)
	}
	after, found, err := source.Store.LookupMutationIdempotency(t.Context(), key)
	if err != nil || !found || !reflect.DeepEqual(before, after) {
		t.Fatalf("old row changed: found=%t err=%v", found, err)
	}
	if afterRow := row(); beforeRow != afterRow {
		t.Error("old row content changed after mutation result read")
	}
	if count, observed := bookkeeping(); count != replayedCount || observed != replayedAt {
		t.Error("mutation result read changed replay bookkeeping")
	}
}

func TestMutationResultReceiptFailureRollsBackEffect(t *testing.T) {
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_transition"})
	ctx := t.Context()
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
	scopeVersion, _, err := s.ScopeVersion(ctx, "project-1")
	if err != nil {
		t.Fatal(err)
	}
	env := mutationEnvelope(grant, scopeVersion)
	raw := json.RawMessage(`{"work_id":"work-1","expected_version":` + strconv.FormatInt(version, 10) + `,"action_id":"record_intake","fields":{"outcome":"proceed"},"idempotency_key":"receipt-rollback"}`)
	req := InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: raw}
	if _, err := s.DatabaseForTesting().Exec(`CREATE TEMP TRIGGER reject_projection_receipt BEFORE INSERT ON idempotency_records WHEN NEW.idempotency_key='receipt-rollback' BEGIN SELECT RAISE(ABORT,'synthetic projection receipt failure'); END`); err != nil {
		t.Fatal(err)
	}
	before := mutationProjectionState(t, s)
	refused, err := Dispatch(ctx, s, service, req, env)
	if err != nil || refused.Error == nil || refused.Error.EffectState != agentcontract.EffectNone || !reflect.DeepEqual(before, mutationProjectionState(t, s)) {
		t.Fatalf("receipt failure did not roll back: %+v %v", refused.Error, err)
	}
	if _, err := s.DatabaseForTesting().Exec(`DROP TRIGGER reject_projection_receipt`); err != nil {
		t.Fatal(err)
	}
	result, err := Dispatch(ctx, s, service, req, env)
	if err != nil || result.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("retry after rollback: %+v %v", result.Error, err)
	}
}

func TestMutationProjectionRequiresRetainedIdentity(t *testing.T) {
	source, _, _, first := committedWorkflowReplay(t)
	base := agentcontract.NewBase(source.Tool, source.Operation)
	if first.ChangedRefs == nil || first.NextValidIntents == nil {
		t.Fatal("fixture missing retained refs or intents")
	}
	base.Warnings = append(base.Warnings, agentcontract.Notice{Kind: "fixture", Details: map[string]any{"padding": ""}})
	type envelopeWire agentcontract.Envelope
	inline := agentcontract.NewOKMutation(base, first.Result, *first.ChangedRefs, *first.NextValidIntents)
	encoded, err := json.Marshal(envelopeWire(inline))
	if err != nil {
		t.Fatal(err)
	}
	padding := agentcontract.MaxResultEnvelopeBytes - len(encoded) + 64
	if padding < 0 {
		t.Fatalf("unpadded fixture already exceeds envelope limit: %d bytes", len(encoded))
	}
	base.Warnings[0].Details["padding"] = strings.Repeat("x", padding)
	inline = agentcontract.NewOKMutation(base, first.Result, *first.ChangedRefs, *first.NextValidIntents)
	if err := inline.Validate(); err != nil {
		t.Fatalf("inline fixture violates a field constraint: %v", err)
	}
	encoded, err = json.Marshal(envelopeWire(inline))
	if err != nil || len(encoded) <= agentcontract.MaxResultEnvelopeBytes {
		t.Fatalf("inline fixture does not exceed envelope limit: bytes=%d err=%v", len(encoded), err)
	}
	t.Logf("inline fixture: %d bytes", len(encoded))
	for _, tc := range []struct {
		name, tool, operation, key string
		projected                  bool
	}{
		{"missing identity", source.Tool, source.Operation, "", false},
		{"retained identity", source.Tool, source.Operation, "retained-replay", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := runtime{Tool: tc.tool, Operation: tc.operation, mutationIdempotencyKey: tc.key}
			out := r.mutationResult(base, first.Result, *first.ChangedRefs, *first.NextValidIntents)
			if tc.projected {
				if out.Outcome != agentcontract.OutcomeOK || len(out.Warnings) == 0 || out.Warnings[len(out.Warnings)-1].Kind != "mutation_result_projected" || out.NextValidIntents == nil || len(*out.NextValidIntents) != 0 {
					t.Fatalf("projection did not withhold intent authority: %+v", out.Error)
				}
				projected, err := json.Marshal(envelopeWire(out))
				if err != nil || len(projected) > agentcontract.MaxResultEnvelopeBytes {
					t.Fatalf("projected envelope exceeds limit: bytes=%d err=%v", len(projected), err)
				}
				t.Logf("projected envelope: %d bytes", len(projected))
			} else if out.Error == nil || out.Error.Kind != "limit_exceeded" || out.Error.EffectState != agentcontract.EffectNone {
				t.Fatalf("missing identity projected: %+v", out.Error)
			}
		})
	}
}

func TestMutationProjectionRejectsUntrustedRetainedDocuments(t *testing.T) {
	source, grant, _, _ := committedWorkflowReplay(t)
	key := store.MutationIdempotencyKey{PrincipalRef: grant.PrincipalRef, Tool: source.Tool, OperationKind: source.Operation, IdempotencyKey: "retained-replay"}
	prior, found, err := source.Store.LookupMutationIdempotency(t.Context(), key)
	if err != nil || !found {
		t.Fatalf("retained result missing: %t %v", found, err)
	}
	r := runtime{Store: source.Store, Tool: "concord_work_trace", Operation: "mutation_result", Envelope: source.Envelope, Reader: grant}
	base := agentcontract.NewBase(r.Tool, r.Operation)
	compatible := prior
	compatible.AuthorizedScopeSnapshot = strings.ReplaceAll(prior.AuthorizedScopeSnapshot, agentcontract.ManifestDigest, "sha256:"+strings.Repeat("0", 64))
	doc, err := r.retainedMutationDocument(compatible, mutationResultReadInput{SourceTool: key.Tool, SourceOperation: key.OperationKind})
	if err != nil || string(doc) != prior.ResultPayload {
		t.Fatalf("compatible retained result refused: %v", err)
	}
	for _, vector := range []struct {
		name   string
		change func(*store.MutationIdempotencyRecord)
	}{
		{"malformed original", func(p *store.MutationIdempotencyRecord) { p.ResultPayload = `{"unexpected":"field"}` }},
		{"reference is not original", func(p *store.MutationIdempotencyRecord) { p.ResultPayload = `{"projection_reference":{}}` }},
		{"changed reference version", func(p *store.MutationIdempotencyRecord) {
			p.ChangedRefs = `[{"entity_kind":"work_item","id":"work-1","version":"9999"}]`
		}},
		{"missing changed references", func(p *store.MutationIdempotencyRecord) { p.ChangedRefs = `null` }},
		{"missing snapshot", func(p *store.MutationIdempotencyRecord) {
			p.AuthorizedScopeSnapshot = `{"product_id":"product-1","project_ids":["project-1"]}`
		}},
		{"missing snapshot producer", func(p *store.MutationIdempotencyRecord) {
			p.AuthorizedScopeSnapshot = strings.ReplaceAll(p.AuthorizedScopeSnapshot, agentcontract.ManifestDigest, "")
		}},
		{"snapshot intent authority", func(p *store.MutationIdempotencyRecord) {
			var obj map[string]any
			if err := json.Unmarshal([]byte(p.AuthorizedScopeSnapshot), &obj); err != nil {
				t.Fatal(err)
			}
			obj["mutation_response"].(map[string]any)["next_valid_intents"] = []any{map[string]any{"tool": "concord_work_transition", "operation": "workflow_action", "reason_code": "invalid"}}
			p.AuthorizedScopeSnapshot = string(retryJSON(obj))
		}},
		{"document intent authority", func(p *store.MutationIdempotencyRecord) {
			var obj map[string]any
			if err := json.Unmarshal([]byte(p.ResultPayload), &obj); err != nil {
				t.Fatal(err)
			}
			obj["next_valid_intents"] = []any{}
			p.ResultPayload = string(retryJSON(obj))
		}},
	} {
		t.Run(vector.name, func(t *testing.T) {
			p := prior
			vector.change(&p)
			newKey := key
			newKey.IdempotencyKey = "invalid-" + strings.ReplaceAll(vector.name, " ", "-")
			if err := source.Store.Transact(t.Context(), func(tx *store.Transaction) error {
				return store.InsertMutationIdempotencyTx(t.Context(), tx, store.MutationIdempotencyInsert{Key: newKey, CanonicalDigest: p.CanonicalDigest, OperationID: p.OperationID, ResultPayload: p.ResultPayload, ChangedRefs: p.ChangedRefs, AuthorizedScopeSnapshot: p.AuthorizedScopeSnapshot, ResultEventIDs: p.ResultEventIDs, ObservedAt: fixedTime()})
			}); err != nil {
				t.Fatal(err)
			}
			before := premiseConsentSnapshot(t, source.Store)
			out, err := r.readMutationResult(t.Context(), base, retryJSON(map[string]any{"source_tool": key.Tool, "source_operation": key.OperationKind, "idempotency_key": newKey.IdempotencyKey, "digest": mutationDocumentDigest([]byte(p.ResultPayload))}))
			kind, recovery := "operation_conflict", "reconcile_operation"
			if vector.name == "missing snapshot" || vector.name == "missing snapshot producer" {
				kind, recovery = "malformed_response", "contact_operator"
			}
			if err != nil || out.Error == nil || out.Error.Kind != kind || out.Error.RecoveryAction.Kind != recovery || out.Error.EffectState != agentcontract.EffectNone || len(out.Result) != 0 {
				t.Fatalf("untrusted document exposed: %+v %v", out.Error, err)
			}
			if !reflect.DeepEqual(before, premiseConsentSnapshot(t, source.Store)) {
				t.Fatal("rejected read changed state")
			}
		})
	}
}

func TestMutationResultRetainedBytesScopeAndReplay(t *testing.T) {
	source, grant, raw, first := committedWorkflowReplay(t)
	key := store.MutationIdempotencyKey{PrincipalRef: grant.PrincipalRef, Tool: source.Tool, OperationKind: source.Operation, IdempotencyKey: "retained-replay"}
	prior, found, err := source.Store.LookupMutationIdempotency(t.Context(), key)
	if err != nil || !found {
		t.Fatalf("missing receipt: %t %v", found, err)
	}
	r := runtime{Store: source.Store, Tool: "concord_work_trace", Operation: "mutation_result", Envelope: source.Envelope, Reader: grant}
	base := agentcontract.NewBase(r.Tool, r.Operation)
	input := map[string]any{"source_tool": key.Tool, "source_operation": key.OperationKind, "idempotency_key": key.IdempotencyKey, "digest": mutationDocumentDigest([]byte(prior.ResultPayload))}
	read := func(reader runtime, in map[string]any) agentcontract.Envelope {
		out, err := reader.readMutationResult(t.Context(), base, retryJSON(in))
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	before := premiseConsentSnapshot(t, source.Store)
	out := read(r, input)
	var fragment mutationFragmentPage
	if err := json.Unmarshal(out.Result, &fragment); err != nil || out.Error != nil || !fragment.DocumentComplete || out.NextCursor != nil || fragment.Offset != 0 || fragment.FragmentBytes != len(fragment.Data) || fragment.TotalBytes != len(prior.ResultPayload) || fragment.Digest != input["digest"] || fragment.Data != prior.ResultPayload {
		t.Fatalf("retained bytes changed: %+v %+v %v", fragment, out.Error, err)
	}
	for _, tc := range []struct {
		name   string
		change func(*runtime, map[string]any)
		kind   string
	}{
		{"digest", func(_ *runtime, in map[string]any) { in["digest"] = "sha256:" + strings.Repeat("0", 64) }, "invalid_input"},
		{"principal", func(r *runtime, _ map[string]any) { r.Reader.PrincipalRef = "other" }, "unknown_scope"},
		{"missing principal", func(r *runtime, _ map[string]any) { r.Reader.PrincipalRef = "" }, "unauthorized"},
		{"product grant", func(r *runtime, _ map[string]any) { r.Reader.ProductScope = nil }, "unauthorized"},
		{"project grant", func(r *runtime, _ map[string]any) { r.Reader.ProjectScope = nil }, "unauthorized"},
		{"product scope", func(r *runtime, _ map[string]any) { r.Envelope.SelectedProductID = "other" }, "unauthorized"},
		{"project scope", func(r *runtime, _ map[string]any) { r.Envelope.AmbientProjectID = "other" }, "unauthorized"},
		{"source pair", func(_ *runtime, in map[string]any) { in["source_tool"] = "concord_work_browse" }, "invalid_input"},
		{"unknown field", func(_ *runtime, in map[string]any) { in["offset"] = 0 }, "invalid_input"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reader := r
			in := map[string]any{}
			for k, v := range input {
				in[k] = v
			}
			tc.change(&reader, in)
			result := read(reader, in)
			if result.Error == nil || result.Error.Kind != tc.kind || result.Error.EffectState != agentcontract.EffectNone || len(result.Result) != 0 {
				t.Fatalf("unexpected refusal: %+v", result.Error)
			}
		})
	}
	if !reflect.DeepEqual(before, premiseConsentSnapshot(t, source.Store)) {
		t.Fatal("read changed state")
	}
	largeBase := base
	largeBase.Warnings = append(largeBase.Warnings, agentcontract.Notice{Kind: "fixture", Details: map[string]any{"padding": strings.Repeat("x", 23*2048+3000)}})
	pagedInput := map[string]any{}
	for k, v := range input {
		pagedInput[k] = v
	}
	var document []byte
	pages := 0
	for {
		page, err := r.readMutationResult(t.Context(), largeBase, retryJSON(pagedInput))
		if err != nil || page.Error != nil {
			t.Fatalf("retained page: %+v %v", page.Error, err)
		}
		assertBoundedRead(t, page)
		var part mutationFragmentPage
		if err := json.Unmarshal(page.Result, &part); err != nil || part.Offset != len(document) || part.FragmentBytes != len(part.Data) || part.Digest != input["digest"] {
			t.Fatalf("bad fragment: %+v %v", part, err)
		}
		document = append(document, part.Data...)
		pages++
		if part.DocumentComplete {
			if page.NextCursor != nil {
				t.Fatal("complete document has continuation")
			}
			break
		}
		if page.NextCursor == nil {
			t.Fatal("incomplete document lacks continuation")
		}
		if pages == 1 {
			bad := map[string]any{}
			for k, v := range input {
				bad[k] = v
			}
			bad["page"] = map[string]any{"cursor": *page.NextCursor + "!"}
			refusal, err := r.readMutationResult(t.Context(), largeBase, retryJSON(bad))
			if err != nil {
				refusal = failureEnvelope(largeBase, err)
			}
			if refusal.Error == nil || refusal.Error.Kind != "invalid_cursor" || len(refusal.Result) != 0 {
				t.Fatalf("tampered continuation: %+v", refusal.Error)
			}
		}
		pagedInput["page"] = map[string]any{"cursor": *page.NextCursor}
		if pages > 100 {
			t.Fatal("projection did not finish")
		}
	}
	if pages < 2 || string(document) != prior.ResultPayload || mutationDocumentDigest(document) != input["digest"] {
		t.Fatalf("retained reconstruction differs: %d pages, %d bytes", pages, len(document))
	}
	replay, err := Dispatch(t.Context(), source.Store, source.Authority, InvokeRequest{Tool: source.Tool, Operation: source.Operation, Input: raw}, source.Envelope)
	if err != nil || replay.Outcome != agentcontract.OutcomeOK || string(replay.Result) != string(first.Result) || !reflect.DeepEqual(replay.ChangedRefs, first.ChangedRefs) {
		t.Fatalf("replay changed retained result: %+v %v", replay.Error, err)
	}
	if !reflect.DeepEqual(before, premiseConsentSnapshot(t, source.Store)) {
		t.Fatal("replay repeated the effect")
	}
}
