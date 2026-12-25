package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/agentcontract"
	"github.com/sharper-flow/concord/internal/store"
)

func TestMutationIntentsHaveSingleCarrier(t *testing.T) {
	s, _, _, _ := captureTaskFixture(t)
	service, _, grant := newAuthorizedService(t, s, "single-client", "single-human", []agentcontract.Capability{"work_define", "work_transition", "product_read"}, []string{"product-1"}, []string{"project-1"}, store.ProjectResolution{ProjectID: "project-1"})
	scope, _, err := s.ScopeVersion(t.Context(), "project-1")
	if err != nil {
		t.Fatal(err)
	}
	captured := dispatchCapture(t, s, service, grant, scope, "single-capture", `{"title":"Intake","kind":"task","project_ids":["project-1"],"human_key":"ZZ-7101","remote_issue_uuid":"uuid-single","url":"https://example.com/issue/ZZ-7101","idempotency_key":"single-capture"}`)
	check := func(name string, result agentcontract.Envelope) {
		t.Helper()
		if result.Outcome != agentcontract.OutcomeOK {
			t.Errorf("%s: outcome=%s error=%+v", name, result.Outcome, result.Error)
			return
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal(result.Result, &body); err != nil {
			t.Fatal(err)
		}
		var pins []store.WorkPin
		if err := json.Unmarshal(body["work_pins"], &pins); err != nil || len(pins) != 1 || len(pins[0].NextValidIntents) == 0 {
			t.Errorf("%s: expected one pin with intents: %s", name, result.Result)
		}
		if _, ok := body["next_valid_intents"]; ok {
			t.Errorf("%s: result repeats next_valid_intents", name)
		}
		if result.NextValidIntents == nil || len(*result.NextValidIntents) != 0 {
			t.Errorf("%s: envelope repeats next_valid_intents", name)
		}
	}
	check("capture", captured)
	if captured.Outcome != agentcontract.OutcomeOK {
		return
	}
	id := (*captured.ChangedRefs)[0].ID
	env := mutationEnvelope(grant, scope)
	env.RequestID = "single-intake"
	input := fmt.Sprintf(`{"work_id":%q,"expected_version":3,"action_id":"record_intake","idempotency_key":"single-intake","fields":{"outcome":"decline"}}`, id)
	result, err := Dispatch(t.Context(), s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: json.RawMessage(input)}, env)
	if err != nil {
		t.Fatal(err)
	}
	check("workflow_action", result)
}

func TestPinLifecycleIntentProjection(t *testing.T) {
	pin := store.WorkPin{NextValidIntents: []store.WorkPinIntent{{
		Tool: "concord_work_transition", Operation: "lifecycle", ReasonCode: "intake_cancellation",
		RequiredFields: []string{"target", "reason"}, ExpectedVersion: 7,
	}}}
	raw, err := json.Marshal(mutationResultIntents(nextIntentsFromPin(pin)))
	if err != nil {
		t.Fatal(err)
	}
	var intents []map[string]any
	if err := json.Unmarshal(raw, &intents); err != nil {
		t.Fatal(err)
	}
	if len(intents) != 1 || intents[0]["reason_code"] != "intake_cancellation" || intents[0]["operation"] != "lifecycle" {
		t.Fatalf("projected intents: %s", raw)
	}
	if _, ok := intents[0]["action_id"]; ok {
		t.Fatalf("lifecycle intent has action_id: %s", raw)
	}
	for _, outcome := range []string{"decline", "split_or_merge"} {
		t.Run(outcome, func(t *testing.T) {
			s, _, _, _ := captureTaskFixture(t)
			service, _, grant := newAuthorizedService(t, s, "progress-client", "progress-human", []agentcontract.Capability{"work_define", "work_transition", "product_read"}, []string{"product-1"}, []string{"project-1"}, store.ProjectResolution{ProjectID: "project-1"})
			scope, _, err := s.ScopeVersion(t.Context(), "project-1")
			if err != nil {
				t.Fatal(err)
			}
			captured := dispatchCapture(t, s, service, grant, scope, "progress-capture", `{"title":"Intake","kind":"task","project_ids":["project-1"],"human_key":"ZZ-7101","remote_issue_uuid":"uuid-progress","url":"https://example.com/issue/ZZ-7101","idempotency_key":"progress-capture"}`)
			if captured.Outcome != agentcontract.OutcomeOK {
				t.Fatalf("capture: %+v", captured.Error)
			}
			id := (*captured.ChangedRefs)[0].ID
			env := mutationEnvelope(grant, scope)
			env.RequestID = "progress-intake"
			input := fmt.Sprintf(`{"work_id":%q,"expected_version":3,"action_id":"record_intake","idempotency_key":"progress-intake","fields":{"outcome":%q}}`, id, outcome)
			result, err := Dispatch(t.Context(), s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: json.RawMessage(input)}, env)
			if err != nil || result.Outcome != agentcontract.OutcomeOK {
				t.Fatalf("intake: %+v err=%v", result.Error, err)
			}
			var body struct {
				Pins []struct {
					Intents []map[string]any `json:"next_valid_intents"`
				} `json:"work_pins"`
			}
			if err := json.Unmarshal(result.Result, &body); err != nil || len(body.Pins) != 1 || len(body.Pins[0].Intents) != 1 {
				t.Fatalf("intake result=%s err=%v", result.Result, err)
			}
			intent := body.Pins[0].Intents[0]
			if intent["operation"] != "lifecycle" || intent["reason_code"] != "intake_cancellation" {
				t.Fatalf("intake intent=%v", intent)
			}
			if _, ok := intent["action_id"]; ok {
				t.Fatalf("lifecycle action_id: %v", intent)
			}
			cancel := fmt.Sprintf(`{"work_id":%q,"expected_version":%d,"target":"cancelled","reason":"intake decision","idempotency_key":"progress-cancel"}`, id, int64(intent["expected_version"].(float64)))
			env.RequestID = "progress-cancel"
			result, err = Dispatch(t.Context(), s, service, InvokeRequest{Tool: "concord_work_transition", Operation: "lifecycle", Input: json.RawMessage(cancel)}, env)
			if err != nil || result.Outcome != agentcontract.OutcomeOK {
				t.Fatalf("cancel: %+v err=%v", result.Error, err)
			}
			terminal, err := store.ReadWorkPin(t.Context(), s, id)
			if err != nil || terminal.Lifecycle != "cancelled" {
				t.Fatalf("terminal pin=%+v err=%v", terminal, err)
			}
		})
	}
}

// CD-0113 D1: the pin carries the plan's steps as the default resume read
// reports them at the pin's version, so a caller need not read them again.
func TestMutationPinStepsMatchTheDefaultResumeRead(t *testing.T) {
	t.Run("opening actions and plan", func(t *testing.T) {
		f := capturedTypePickFixture(t, "task")
		completed := false
		for _, action := range []struct {
			id     string
			fields map[string]any
		}{
			{"record_intake", map[string]any{"outcome": "proceed"}},
			{"pick_type", map[string]any{"type": "change", "reason": "The work changes behavior."}},
			{"record_clarify", map[string]any{"resolved_questions": []string{}, "note": "No operator questions remain."}},
			{"record_plan", agentPlanFields()},
		} {
			for _, step := range pinStepsMatchingResume(t, f, f.action(t, action.id, action.fields)) {
				completed = completed || step["completed"] == true
			}
		}
		if !completed {
			t.Fatal("no pin carried a completed step; the comparison is vacuous")
		}
	})
	t.Run("reviewed steps", func(t *testing.T) {
		f := newSpineFixture(t)
		for _, want := range []struct {
			step               string
			implementCompleted bool
		}{{"implement", false}, {"review", true}} {
			if step := f.read(t).Pinned.Step; step != want.step {
				t.Fatalf("current step=%q, want %q", step, want.step)
			}
			for _, step := range pinStepsMatchingResume(t, f, f.review(t, "pass")) {
				if step["id"] == "implement" && (step["reviewed"] != true || step["completed"] != want.implementCompleted) {
					t.Fatalf("after the %s review implement=%v, want completed=%t", want.step, step, want.implementCompleted)
				}
			}
		}
	})
	t.Run("stored null prerequisites", func(t *testing.T) {
		f := capturedTypePickFixture(t, "task")
		spineOK(t, f.action(t, "record_intake", map[string]any{"outcome": "proceed"}))
		spineOK(t, f.action(t, "pick_type", map[string]any{"type": "change", "reason": "The work changes behavior."}))
		plan, err := store.WorkflowStepPlanTemplate(store.WorkflowStepPlanChange)
		if err != nil {
			t.Fatal(err)
		}
		plan.Steps[0].After = nil
		storeFixturePlan(t, f, plan)
		steps := pinStepsMatchingResume(t, f, f.action(t, "record_clarify", map[string]any{"resolved_questions": []string{}, "note": "No operator questions remain."}))
		if after, ok := steps[0]["after"].([]any); !ok || len(after) != 0 {
			t.Fatalf("first step after=%v, want an empty array", steps[0]["after"])
		}
	})
}

// pinStepsMatchingResume returns the steps of the one pin a mutation result
// carries, after comparing them with the default resume read at its version.
func pinStepsMatchingResume(t *testing.T, f *spineFixture, mutation agentcontract.Envelope) []map[string]any {
	t.Helper()
	type steps struct {
		Version int64            `json:"version"`
		Steps   []map[string]any `json:"steps"`
	}
	var result struct {
		Pins []steps `json:"work_pins"`
	}
	raw := spineOK(t, mutation).Result
	if err := json.Unmarshal(raw, &result); err != nil || len(result.Pins) != 1 {
		t.Fatalf("mutation result=%s err=%v", raw, err)
	}
	var resume steps
	raw, _ = readResumeToolDocument(t, f)
	if err := json.Unmarshal(raw, &resume); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.Pins[0], resume) {
		t.Fatalf("pin=%v, resume=%v", result.Pins[0], resume)
	}
	return resume.Steps
}

// readResumeToolDocument dispatches the default resume view and returns its
// whole document with the number of reads, joining the fragments of an
// oversized one.
func readResumeToolDocument(t *testing.T, f *spineFixture) (json.RawMessage, int) {
	t.Helper()
	input := map[string]any{"work_id": f.work}
	var document []byte
	for reads := 1; ; reads++ {
		response := spineOK(t, f.call(t, "concord_work_trace", "resume", input))
		assertBoundedRead(t, response)
		var page mutationFragmentPage
		if err := json.Unmarshal(response.Result, &page); err != nil {
			t.Fatal(err)
		}
		if page.Encoding == "" {
			return response.Result, reads
		}
		if page.Offset != len(document) || page.FragmentBytes == 0 {
			t.Fatalf("resume page offset=%d bytes=%d, want offset %d", page.Offset, page.FragmentBytes, len(document))
		}
		document = append(document, page.Data...)
		if page.DocumentComplete {
			if len(document) != page.TotalBytes || mutationDocumentDigest(document) != page.Digest {
				t.Fatal("reconstructed resume document differs from its digest or length")
			}
			return document, reads
		}
		if response.NextCursor == nil {
			t.Fatal("incomplete resume document lacks a continuation")
		}
		input["page"] = map[string]any{"cursor": *response.NextCursor}
	}
}

// requirePinMatchesResumeTool compares a pin's steps and version with the
// default resume view as the agent tool serves it.
func requirePinMatchesResumeTool(t *testing.T, f *spineFixture, pin store.WorkPin) {
	t.Helper()
	raw, _ := readResumeToolDocument(t, f)
	var resume store.WorkflowResumeRead
	if err := json.Unmarshal(raw, &resume); err != nil {
		t.Fatal(err)
	}
	if pin.Version != resume.Version {
		t.Fatalf("pin version=%d, resume tool version=%d", pin.Version, resume.Version)
	}
	if !reflect.DeepEqual(pin.Steps, resume.Steps) {
		t.Fatalf("pin carries %d steps, resume tool %d; want them equal", len(pin.Steps), len(resume.Steps))
	}
}

func storeFixturePlan(t *testing.T, f *spineFixture, plan store.WorkflowStepPlan) {
	t.Helper()
	if _, err := f.s.DatabaseForTesting().Exec(`INSERT INTO write_guard(active) VALUES(1); UPDATE workflow_instances SET step_plan=? WHERE work_id=?; DELETE FROM write_guard`, string(retryJSON(plan)), f.work); err != nil {
		t.Fatal(err)
	}
}

// setFullPlan stores a plan at the 64-step limit whose added steps each carry
// the given reason.
func setFullPlan(t *testing.T, f *spineFixture, reason string) {
	t.Helper()
	plan, err := store.WorkflowStepPlanTemplate(store.WorkflowStepPlanChange)
	if err != nil {
		t.Fatal(err)
	}
	last := plan.Steps[len(plan.Steps)-1].ID
	for i := len(plan.Steps); i < 64; i++ {
		plan.Steps = append(plan.Steps, store.WorkflowPlanStep{ID: fmt.Sprintf("extra-%02d", i), After: []string{last}, Reason: reason})
	}
	storeFixturePlan(t, f, plan)
}

// Agent result envelope section 8.2: a pin at the 64-step limit reaches the
// caller whole, inline when the envelope fits and through the projection
// reference when it does not.
func TestMutationPinCarriesEveryStepOfAFullPlan(t *testing.T) {
	for _, tc := range []struct {
		name, reason string
		projected    bool
	}{
		{"short reasons stay inline", "additional work", false},
		{"longest reasons are projected", strings.Repeat("x", 2048), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := capturedTypePickFixture(t, "task")
			spineOK(t, f.action(t, "record_intake", map[string]any{"outcome": "proceed"}))
			spineOK(t, f.action(t, "pick_type", map[string]any{"type": "change", "reason": "The work changes behavior."}))
			setFullPlan(t, f, tc.reason)

			response := spineOK(t, f.action(t, "record_clarify", map[string]any{"resolved_questions": []string{}, "note": "No operator questions remain."}))
			assertBoundedRead(t, response)
			document := response.Result
			var projection struct {
				Reference *struct {
					ReadPointer struct {
						Input map[string]any `json:"input"`
					} `json:"read_pointer"`
				} `json:"projection_reference"`
			}
			if err := json.Unmarshal(response.Result, &projection); err != nil || (projection.Reference != nil) != tc.projected {
				t.Fatalf("projected=%t err=%v, want projected=%t", projection.Reference != nil, err, tc.projected)
			}
			if tc.projected {
				document = readMutationDocument(t, f, projection.Reference.ReadPointer.Input)
			}
			var result struct {
				Pins []store.WorkPin `json:"work_pins"`
			}
			if err := json.Unmarshal(document, &result); err != nil || len(result.Pins) != 1 {
				t.Fatalf("pins=%d err=%v", len(result.Pins), err)
			}
			want, err := store.ReadWorkflowResume(t.Context(), f.s, f.work)
			if err != nil {
				t.Fatal(err)
			}
			if result.Pins[0].Version != want.Version {
				t.Fatalf("pin version=%d, resume read version=%d", result.Pins[0].Version, want.Version)
			}
			if len(want.Steps) != 64 || !reflect.DeepEqual(result.Pins[0].Steps, want.Steps) {
				t.Fatalf("pin carries %d steps, resume read %d; want the same 64", len(result.Pins[0].Steps), len(want.Steps))
			}
			requirePinMatchesResumeTool(t, f, result.Pins[0])
		})
	}
}

// CD-0113 D1: the largest plan the admitted actions can build still fits the
// retained mutation result, so the action commits and its pin is rebuilt whole.
// '<' is the widest character: JSON retains each of its bytes as six.
func TestMaximalPlanPinEnvelopeIsRetainedAndRebuilt(t *testing.T) {
	f := capturedTypePickFixtureTitled(t, "task", strings.Repeat("<", 256))
	spineOK(t, f.action(t, "record_intake", map[string]any{"outcome": "proceed"}))
	spineOK(t, f.action(t, "pick_type", map[string]any{"type": "change", "reason": "The work changes behavior."}))

	// order is a topological order of the plan. Each insertion takes up to 16
	// prerequisites before its position and 16 dependants after it. clarify
	// stays first, so record_clarify remains admitted on the full plan.
	order := []string{"clarify", "plan", "implement", "review"}
	for i := 0; len(order) < 64; i++ {
		id := fmt.Sprintf("s%02d%s", i, strings.Repeat("x", 61))
		at := len(order) / 2
		spineOK(t, f.action(t, "insert_step", map[string]any{
			"id": id, "after": order[max(0, at-16):at], "before": order[at:min(len(order), at+16)],
			"skill": strings.Repeat("<", 128), "helper": strings.Repeat("<", 128), "reason": strings.Repeat("<", 2048),
		}))
		order = slices.Insert(order, at, id)
	}

	response := spineOK(t, f.action(t, "record_clarify", map[string]any{"resolved_questions": []string{}, "note": "No operator questions remain."}))
	assertBoundedRead(t, response)
	var projection struct {
		Reference *struct {
			ReadPointer struct {
				Input map[string]any `json:"input"`
			} `json:"read_pointer"`
		} `json:"projection_reference"`
	}
	if err := json.Unmarshal(response.Result, &projection); err != nil || projection.Reference == nil {
		t.Fatalf("result=%s err=%v, want a projection reference", response.Result, err)
	}
	input := projection.Reference.ReadPointer.Input
	key := input["idempotency_key"]
	before := f.request
	document := readMutationDocument(t, f, input)
	fragments := f.request - before

	var result struct {
		Pins []store.WorkPin `json:"work_pins"`
	}
	if err := json.Unmarshal(document, &result); err != nil || len(result.Pins) != 1 || len(result.Pins[0].Steps) != 64 {
		t.Fatalf("pins=%d err=%v, want one pin with 64 steps", len(result.Pins), err)
	}
	edges := 0
	for _, step := range result.Pins[0].Steps {
		edges += len(step.After)
	}
	// Three template edges, then min(32, n) for each insertion into n=4..63 steps.
	if edges != 1517 {
		t.Fatalf("plan holds %d after edges, want the maximum 1517", edges)
	}
	requirePinMatchesResumeTool(t, f, result.Pins[0])

	var retained, snapshot string
	if err := f.s.DatabaseForTesting().QueryRow(`SELECT result_payload,authorized_scope_snapshot FROM idempotency_records WHERE tool='concord_work_transition' AND operation_kind='workflow_action' AND idempotency_key=?`, key).Scan(&retained, &snapshot); err != nil {
		t.Fatal(err)
	}
	if retained != string(document) {
		t.Fatalf("retained payload is %d bytes, rebuilt document %d; want the same bytes", len(retained), len(document))
	}
	_, resumeReads := readResumeToolDocument(t, f)
	t.Logf("retained result_payload=%d bytes, authorized_scope_snapshot=%d bytes, fragment reads=%d, resume reads=%d", len(retained), len(snapshot), fragments, resumeReads)
}

// CD-0113 D1: only workflow_action can return an oversized result by
// reference, so a lifecycle pin omits the steps and a plan of any size does not
// refuse the call.
func TestLifecycleMutationOnAFullPlanReturnsAPinWithoutSteps(t *testing.T) {
	f := capturedTypePickFixture(t, "task")
	spineOK(t, f.action(t, "record_intake", map[string]any{"outcome": "proceed"}))
	spineOK(t, f.action(t, "pick_type", map[string]any{"type": "change", "reason": "The work changes behavior."}))
	setFullPlan(t, f, strings.Repeat("x", 2048))
	current, err := store.ReadWorkPin(t.Context(), f.s, f.work)
	if err != nil {
		t.Fatal(err)
	}

	response := spineOK(t, f.call(t, "concord_work_transition", "lifecycle", map[string]any{"work_id": f.work, "expected_version": current.Version, "target": "cancelled", "reason": "The work is not needed.", "idempotency_key": "full-plan-cancel"}))
	assertBoundedRead(t, response)
	var result struct {
		Pins []map[string]json.RawMessage `json:"work_pins"`
	}
	if err := json.Unmarshal(response.Result, &result); err != nil || len(result.Pins) != 1 {
		t.Fatalf("result=%s err=%v", response.Result, err)
	}
	if _, ok := result.Pins[0]["steps"]; ok {
		t.Fatal("lifecycle pin carries steps")
	}
}

// CD-0113 D1: the plan's steps ride only on a workflow_action result. Every
// other pin-carrying mutation omits them.
func TestOnlyWorkflowActionResultsCarryPinSteps(t *testing.T) {
	f := capturedTypePickFixture(t, "task")
	spineOK(t, f.action(t, "record_intake", map[string]any{"outcome": "proceed"}))
	spineOK(t, f.action(t, "pick_type", map[string]any{"type": "change", "reason": "The work changes behavior."}))
	current, err := store.ReadWorkPin(t.Context(), f.s, f.work)
	if err != nil || len(current.Steps) == 0 {
		t.Fatalf("fixture pin steps=%d err=%v, want a planned item", len(current.Steps), err)
	}
	withSteps := 0
	for _, op := range agentcontract.ContractOperations {
		if op.Kind != agentcontract.OperationMutation {
			continue
		}
		changed := enrichmentChangedRefs(f.work, current.Version, op.ID)
		if changed[0].EntityKind != "work_item" {
			continue
		}
		t.Run(op.ID, func(t *testing.T) {
			var enriched json.RawMessage
			if err := f.s.Transact(t.Context(), func(tx *store.Transaction) error {
				var txErr error
				enriched, _, _, txErr = (runtime{Tool: op.Tool, Operation: op.Operation}).enrichMutationPayloadTx(t.Context(), tx, mutationPayload(changed), changed)
				return txErr
			}); err != nil {
				t.Fatal(err)
			}
			var result struct {
				Pins []map[string]json.RawMessage `json:"work_pins"`
			}
			if err := json.Unmarshal(enriched, &result); err != nil || len(result.Pins) != 1 {
				t.Fatalf("result=%s err=%v", enriched, err)
			}
			_, carried := result.Pins[0]["steps"]
			if want := op.ID == "concord_work_transition.workflow_action"; carried != want {
				t.Fatalf("pin carries steps=%t, want %t", carried, want)
			}
			if carried {
				withSteps++
			}
		})
	}
	if withSteps != 1 {
		t.Fatalf("%d operations carried steps, want only workflow_action", withSteps)
	}
}

// readMutationDocument reconstructs a projected mutation result from its pages.
func readMutationDocument(t *testing.T, f *spineFixture, input map[string]any) json.RawMessage {
	t.Helper()
	var document []byte
	for {
		response := spineOK(t, f.call(t, "concord_work_trace", "mutation_result", input))
		assertBoundedRead(t, response)
		var page mutationFragmentPage
		if err := json.Unmarshal(response.Result, &page); err != nil || page.Offset != len(document) || page.FragmentBytes == 0 {
			t.Fatalf("page offset=%d bytes=%d err=%v, want offset %d", page.Offset, page.FragmentBytes, err, len(document))
		}
		document = append(document, page.Data...)
		if page.DocumentComplete {
			if len(document) != page.TotalBytes || mutationDocumentDigest(document) != input["digest"] {
				t.Fatal("reconstructed mutation result differs from its digest or length")
			}
			return document
		}
		if response.NextCursor == nil {
			t.Fatal("incomplete mutation result lacks a continuation")
		}
		input["page"] = map[string]any{"cursor": *response.NextCursor}
	}
}

// CD-0113 D2: a mutation result's pin is the post-state of its own
// transaction, so it cannot disagree with the committed changed ref. The
// enrichment refuses a pin whose version differs from the ref it pins, in
// either direction, instead of stamping a pin that contradicts the result.
func TestMutationEnrichmentRefusesAPinThatDisagreesWithItsChangedRef(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, workID, pin := enrichmentPinFixture(t)
	enrich := func(version int64) (json.RawMessage, error) {
		changed := []agentcontract.ChangedRef{{EntityKind: "work_item", ID: workID, Version: strconv.FormatInt(version, 10)}}
		var enriched json.RawMessage
		err := s.Transact(ctx, func(tx *store.Transaction) error {
			var txErr error
			enriched, _, _, txErr = (runtime{}).enrichMutationPayloadTx(ctx, tx, mutationPayload(changed), changed)
			return txErr
		})
		return enriched, err
	}

	enriched, err := enrich(pin.Version)
	if err != nil {
		t.Fatalf("enrich at the pin version: %v", err)
	}
	var result struct {
		WorkPins []store.WorkPin `json:"work_pins"`
	}
	if err := json.Unmarshal(enriched, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.WorkPins) != 1 || result.WorkPins[0].WorkID != workID || result.WorkPins[0].Version != pin.Version {
		t.Fatalf("work pins=%+v, want one pin for %s at version %d", result.WorkPins, workID, pin.Version)
	}

	for _, version := range []int64{pin.Version - 1, pin.Version + 1} {
		enriched, err := enrich(version)
		if err == nil || !strings.Contains(err.Error(), "does not match changed ref") {
			t.Fatalf("changed ref version %d against pin version %d: enriched=%s err=%v, want the version mismatch refusal", version, pin.Version, enriched, err)
		}
	}
}

// CD-0113 D3: a result that carries a pin takes its next_valid_intents from the
// pin and the workflow admission. A hand-written intent reaches only a result
// without a pin, so it may name a read that verifies a write, or a
// research-pack mutation, whose result names no work item. Only the derivation
// may name a work mutation.
func TestHandWrittenIntentsNeverNameAWorkMutation(t *testing.T) {
	t.Parallel()
	operations := map[string]agentcontract.ContractOperation{}
	for _, op := range agentcontract.ContractOperations {
		operations[op.Tool+"."+op.Operation] = op
	}
	derivations := map[string]bool{"nextIntentsFromPin": true}

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package directory: %v", err)
	}
	fset := token.NewFileSet()
	literals := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || filepath.Ext(name) != ".go" || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, parseErr := parser.ParseFile(fset, name, nil, 0)
		if parseErr != nil {
			t.Fatalf("parse %s: %v", name, parseErr)
		}
		for _, decl := range file.Decls {
			function := ""
			if fn, ok := decl.(*ast.FuncDecl); ok {
				function = fn.Name.Name
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				lit, ok := n.(*ast.CompositeLit)
				if !ok {
					return true
				}
				for _, intent := range nextIntentLiterals(lit) {
					tool, operation, literal := intentTarget(intent)
					position := fset.Position(intent.Pos())
					switch {
					case !literal && derivations[function]:
					case !literal:
						t.Errorf("%s: %s builds an intent from non-literal fields; only the pin derivation may", position, function)
					default:
						literals++
						op, known := operations[tool+"."+operation]
						if !known {
							t.Errorf("%s: hand-written intent names %s.%s, which the manifest does not declare", position, tool, operation)
						} else if op.Kind == agentcontract.OperationMutation {
							t.Errorf("%s: hand-written intent names work mutation %s; derive it from the work pin", position, op.ID)
						}
					}
				}
				return true
			})
		}
	}
	if literals == 0 {
		t.Fatal("found no hand-written intent literals; the scan is vacuous")
	}
}

func TestNextIntentLiteralScanner(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, source string
		want         int
	}{
		{"qualified value", `agentcontract.NextIntent{Tool: "concord_work_browse", Operation: "list"}`, 1},
		{"qualified slice", `[]agentcontract.NextIntent{{Tool: "concord_work_browse", Operation: "list"}}`, 1},
		{"explicit slice element", `[]agentcontract.NextIntent{agentcontract.NextIntent{Tool: "concord_work_browse", Operation: "list"}}`, 1},
		{"unrelated value", `other.NextIntent{Tool: "concord_work_browse", Operation: "list"}`, 0},
		{"unrelated slice", `[]other.NextIntent{{Tool: "concord_work_browse", Operation: "list"}}`, 0},
		{"unqualified value", `NextIntent{Tool: "concord_work_browse", Operation: "list"}`, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			expr, err := parser.ParseExpr(tt.source)
			if err != nil {
				t.Fatal(err)
			}
			found := 0
			ast.Inspect(expr, func(n ast.Node) bool {
				if lit, ok := n.(*ast.CompositeLit); ok {
					for _, intent := range nextIntentLiterals(lit) {
						found++
						tool, operation, literal := intentTarget(intent)
						if !literal || tool != "concord_work_browse" || operation != "list" {
							t.Errorf("intent target = %q.%q, literal=%v", tool, operation, literal)
						}
					}
				}
				return true
			})
			if found != tt.want {
				t.Errorf("found %d intent literals, want %d", found, tt.want)
			}
		})
	}
}

// nextIntentLiterals returns the NextIntent literals lit builds directly:
// agentcontract.NextIntent{...}, or elided []agentcontract.NextIntent elements.
func nextIntentLiterals(lit *ast.CompositeLit) []*ast.CompositeLit {
	isIntent := func(expr ast.Expr) bool {
		selector, ok := expr.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "NextIntent" {
			return false
		}
		pkg, ok := selector.X.(*ast.Ident)
		return ok && pkg.Name == "agentcontract"
	}
	if isIntent(lit.Type) {
		return []*ast.CompositeLit{lit}
	}
	typ, ok := lit.Type.(*ast.ArrayType)
	if !ok || !isIntent(typ.Elt) {
		return nil
	}
	var out []*ast.CompositeLit
	for _, element := range lit.Elts {
		if inner, ok := element.(*ast.CompositeLit); ok && inner.Type == nil {
			out = append(out, inner)
		}
	}
	return out
}

// intentTarget reads the Tool and Operation fields of an intent literal. It
// reports literal=false unless both are string literals.
func intentTarget(lit *ast.CompositeLit) (tool, operation string, literal bool) {
	for _, element := range lit.Elts {
		kv, ok := element.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok || (key.Name != "Tool" && key.Name != "Operation") {
			continue
		}
		value, ok := kv.Value.(*ast.BasicLit)
		if !ok || value.Kind != token.STRING {
			return "", "", false
		}
		text, err := strconv.Unquote(value.Value)
		if err != nil {
			return "", "", false
		}
		if key.Name == "Tool" {
			tool = text
		} else {
			operation = text
		}
	}
	return tool, operation, tool != "" && operation != ""
}
