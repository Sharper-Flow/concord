package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/agentcontract"
	"github.com/sharper-flow/concord/internal/pm1fixture"
	"github.com/sharper-flow/concord/internal/store"
)

func TestWorkListLawCapacity(t *testing.T) {
	for _, shape := range []struct {
		name   string
		prefix string
		revise bool
	}{
		{name: "short-ids", prefix: "CD-0"},
		// The mandate counts code points; the nested obligation also caps IDs at 256 UTF-8 bytes.
		{name: "128-code-point-ids", prefix: strings.Repeat("é", 124), revise: true},
	} {
		t.Run(shape.name, func(t *testing.T) {
			ctx := t.Context()
			s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"product_read", "work_define", "work_transition"})
			setWorkflowFixtureHomeOn(t, s)
			home, err := pm1fixture.SeedCommittedProductDomain(ctx, s, "product-1", "project-1", t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			rootDomain := committedProductRegistry(t, s).RootDomainID
			mandate, want := seedLawCapacityDecisions(t, home.RepoPath, rootDomain, shape.prefix)
			t.Logf("fixture law entries: %d serialized bytes", len(retryJSON(want)))

			ctx = agentWorkflowSourceProof(t, ctx, s, "work-1")
			actor := store.WorkflowActor{PrincipalRef: grant.PrincipalRef, ClientRef: grant.ClientRef, AgentRef: grant.AgentRef, SessionRef: grant.SessionRef, ActorClass: store.ActorAgent}
			if err := s.Transact(ctx, func(tx *store.Transaction) error {
				return store.InitializeWorkflowTx(ctx, tx, store.WorkflowInitializationRequest{WorkID: "work-1", Actor: actor, Now: fixedTime()})
			}); err != nil {
				t.Fatal(err)
			}
			env := mutationEnvelope(grant, scopeVersionForProject(t, s, "project-1"))
			version := advanceCapturedWorkToContract(t, s, service, env, "work-1", "law-capacity")
			fields := workflowContractFieldsForSeededRegistry(t, s)
			bindMandate := func() {
				fields["spec_mandate"] = mandate
				fields["architecture_binding"].(map[string]any)["verification_obligations"] = []map[string]string{
					{"law_id": mandate[0], "obligation_id": "artifact"},
				}
			}
			if !shape.revise {
				t.Run("reject-129-before-approval", func(t *testing.T) {
					fields := workflowContractFieldsForSeededRegistry(t, s)
					fields["spec_mandate"] = append(append([]string(nil), mandate...), "CD-0001")
					requireLawCapacityRefusal(t, s, service, env, InvokeRequest{
						Tool: "concord_work_transition", Operation: "workflow_action", Input: retryJSON(map[string]any{
							"work_id": "work-1", "expected_version": version, "action_id": "approve_contract", "fields": fields, "idempotency_key": "law-capacity-reject",
						}),
					}, version, "$.fields.spec_mandate")
				})
				bindMandate()
			}
			approved := invokeWorkflowBoundary(t, s, service, env, map[string]any{
				"work_id": "work-1", "expected_version": version, "action_id": "approve_contract", "fields": fields, "idempotency_key": "law-capacity-approve",
			})
			if approved.Outcome != agentcontract.OutcomeOK {
				t.Fatalf("approve_contract: %+v", approved.Error)
			}
			if shape.revise {
				version := workVersion(t, s, "work-1")
				var title, kind string
				if err := s.DatabaseForTesting().QueryRowContext(t.Context(), `SELECT title,kind FROM work_items WHERE id='work-1'`).Scan(&title, &kind); err != nil {
					t.Fatal(err)
				}
				fields["contract_version"] = 2
				revision := func(key string) InvokeRequest {
					return InvokeRequest{Tool: "concord_work_define", Operation: "revise_intent", Input: retryJSON(map[string]any{
						"work_id": "work-1", "expected_version": version, "title": title, "kind": kind,
						"reason": "Update the recorded plan", "contract": fields, "idempotency_key": key,
					})}
				}
				t.Run("reject-129-before-revision", func(t *testing.T) {
					fields["spec_mandate"] = append(append([]string(nil), mandate...), "CD-0001")
					requireLawCapacityRefusal(t, s, service, env, revision("law-capacity-reject-revise"), version, "$.contract.spec_mandate")
				})
				bindMandate()
				revised := dispatchMutation(t, s, service, revision("law-capacity-revise"), env)
				if revised.Outcome != agentcontract.OutcomeOK {
					t.Fatalf("revise_intent: %+v", revised.Error)
				}
			}

			r := runtime{Store: s, Tool: "concord_work_browse", Operation: "list", Envelope: env}
			items, fragments := readFullListDocuments(t, t.Context(), r, map[string]any{
				"product_id": "product-1", "detail": "full", "work_ids": []string{"work-1"},
			})
			if len(items) != 1 || items[0].ID != "work-1" || items[0].LawContext == nil {
				t.Fatalf("full read did not return one work-1 with law context (items=%d)", len(items))
			}
			got := items[0].LawContext.Laws
			t.Logf("returned law entries: %d serialized bytes; full work item: %d serialized bytes; %d fragments", len(retryJSON(got)), len(retryJSON(items[0])), fragments)
			if len(got) != len(want) {
				t.Fatalf("full read returned %d laws, want %d", len(got), len(want))
			}
			for i, law := range got {
				if !reflect.DeepEqual(law, want[i]) {
					t.Fatalf("law %d: got %+v, want %+v", i, law, want[i])
				}
			}
		})
	}
}

func requireLawCapacityRefusal(t *testing.T, s *store.Store, service *Service, env CallEnvelope, request InvokeRequest, version int64, fieldPath string) {
	t.Helper()
	const contracts = `SELECT * FROM workflow_contracts WHERE work_id='work-1' ORDER BY contract_version`
	const operations = `SELECT * FROM durable_operations WHERE work_id='work-1' ORDER BY op_id`
	before := agentRowsSnapshot(t, s, contracts)
	beforeOperations := agentRowsSnapshot(t, s, operations)
	response := dispatchMutation(t, s, service, request, env)
	refusal := response.Error
	if response.Outcome != agentcontract.OutcomeError || refusal == nil || refusal.Kind != "invalid_input" ||
		refusal.EffectState != agentcontract.EffectNone || !strings.Contains(refusal.Message, fieldPath+": carries 129 item(s) against a limit of 128") {
		t.Errorf("%s did not name the 128-item bound with no effect: %+v", request.Operation, refusal)
	}
	if got := workVersion(t, s, "work-1"); got != version {
		t.Errorf("refused %s changed work version from %d to %d", request.Operation, version, got)
	}
	if got := agentRowsSnapshot(t, s, contracts); got != before {
		t.Errorf("refused %s changed retained contracts", request.Operation)
	}
	if got := agentRowsSnapshot(t, s, operations); got != beforeOperations {
		t.Errorf("refused %s changed durable operations", request.Operation)
	}
}

func seedLawCapacityDecisions(t *testing.T, repo, rootDomain, prefix string) ([]string, []store.WorkflowLawContextLaw) {
	t.Helper()
	const count = 128
	const directory = ".concord/law/decisions"
	if err := os.MkdirAll(filepath.Join(repo, directory), 0o755); err != nil {
		t.Fatal(err)
	}
	mandate := make([]string, 0, count)
	want := make([]store.WorkflowLawContextLaw, 0, count)
	for i := range count {
		id := fmt.Sprintf("%s%04d", prefix, i)
		title := fmt.Sprintf("Verification rule %04d for preserving work history and the provenance of implementation evidence across repository and project handoffs", i)
		path := filepath.Join(repo, directory, fmt.Sprintf("CD-0%04d-preserve-work-history-and-implementation-evidence-provenance-across-repository-and-project-handoffs.md", i))
		header := strings.Replace(agentFixtureLawFrontmatter(id, rootDomain, "The rule applies across the fixture Product."), `"Fixture law"`, string(retryJSON(title)), 1)
		if err := os.WriteFile(path, []byte("---\n"+header+"\n---\n\nDurable fixture law.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		law := store.WorkflowLawContextLaw{LawID: id, Kind: "decision", Status: "accepted", Title: title, Path: path, Roles: []string{"mandated"}}
		if i == 0 {
			law.Roles = append(law.Roles, "obligation")
			law.ObligationIDs = []string{"artifact"}
		}
		mandate = append(mandate, id)
		want = append(want, law)
	}
	gitRun(t, repo, "add", "--", directory)
	gitRun(t, repo, "commit", "--quiet", "-m", "Add law capacity fixtures")
	return mandate, want
}
