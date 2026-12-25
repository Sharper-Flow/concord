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
		result := spineOK(t, f.action(t, action.id, action.fields))
		var mutation struct {
			Pins []struct {
				Version int64            `json:"version"`
				Steps   []map[string]any `json:"steps"`
			} `json:"work_pins"`
		}
		if err := json.Unmarshal(result.Result, &mutation); err != nil || len(mutation.Pins) != 1 {
			t.Fatalf("%s result=%s err=%v", action.id, result.Result, err)
		}
		pin := mutation.Pins[0]

		response := spineOK(t, f.call(t, "concord_work_trace", "resume", map[string]any{"work_id": f.work}))
		var resume struct {
			Version int64            `json:"version"`
			Steps   []map[string]any `json:"steps"`
		}
		if err := json.Unmarshal(response.Result, &resume); err != nil || resume.Version != pin.Version {
			t.Fatalf("%s resume=%s err=%v, want version %d", action.id, response.Result, err, pin.Version)
		}
		if !reflect.DeepEqual(pin.Steps, resume.Steps) {
			t.Fatalf("%s pin steps=%v, resume steps=%v", action.id, pin.Steps, resume.Steps)
		}
		for _, step := range pin.Steps {
			completed = completed || step["completed"] == true
		}
	}
	if !completed {
		t.Fatal("no pin carried a completed step; the comparison is vacuous")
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
