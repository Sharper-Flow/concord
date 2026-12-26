package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/agentcontract"
	"github.com/sharper-flow/concord/internal/pm1fixture"
	"github.com/sharper-flow/concord/internal/store"
)

type lawPreparationFixture struct {
	s       *store.Store
	service *Service
	env     CallEnvelope
	repo    string
}

// newLawPreparationFixture leaves work-1 on its plan frontier, ready to
// approve a contract that mandates committed law.
func newLawPreparationFixture(t *testing.T) (lawPreparationFixture, map[string]any) {
	t.Helper()
	ctx := t.Context()
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_define", "work_transition"})
	setWorkflowFixtureHomeOn(t, s)
	home, err := pm1fixture.SeedCommittedProductDomain(ctx, s, "product-1", "project-1", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	verified := agentWorkflowSourceProof(t, ctx, s, "work-1")
	actor := store.WorkflowActor{PrincipalRef: grant.PrincipalRef, ClientRef: grant.ClientRef, AgentRef: grant.AgentRef, SessionRef: grant.SessionRef, ActorClass: store.ActorAgent}
	if err := s.Transact(verified, func(tx *store.Transaction) error {
		return store.InitializeWorkflowTx(verified, tx, store.WorkflowInitializationRequest{WorkID: "work-1", Actor: actor, Now: fixedTime()})
	}); err != nil {
		t.Fatal(err)
	}
	f := lawPreparationFixture{s: s, service: service, env: mutationEnvelope(grant, scopeVersionForProject(t, s, "project-1")), repo: home.RepoPath}
	advanceCapturedWorkToContract(t, s, service, f.env, "work-1", "preparation-prelude")
	contract := workflowContractFieldsForSeededRegistry(t, s)
	contract["spec_mandate"] = []string{"CD-0001"}
	return f, contract
}

func (f lawPreparationFixture) action(t *testing.T, actionID string, fields map[string]any) InvokeRequest {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"work_id": "work-1", "expected_version": workVersion(t, f.s, "work-1"), "action_id": actionID, "fields": fields, "idempotency_key": "preparation-" + actionID})
	if err != nil {
		t.Fatal(err)
	}
	return InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: raw}
}

func (f lawPreparationFixture) revision(t *testing.T, contract map[string]any) InvokeRequest {
	t.Helper()
	contract["contract_version"] = 2
	raw := contractRevisionInput(t, f.s, "work-1", workVersion(t, f.s, "work-1"), contract, "preparation-revise")
	return InvokeRequest{Tool: "concord_work_define", Operation: "revise_intent", Input: raw}
}

func (f lawPreparationFixture) dispatch(t *testing.T, request InvokeRequest) agentcontract.Envelope {
	t.Helper()
	response, err := Dispatch(t.Context(), f.s, f.service, request, f.env)
	if err != nil {
		t.Fatal(err)
	}
	return response
}

// lawFolderScans dispatches the request and counts the recursive tree listings
// git reports for it, one per load of a committed law folder.
func (f lawPreparationFixture) lawFolderScans(t *testing.T, request InvokeRequest) int {
	t.Helper()
	trace := t.TempDir()
	t.Setenv("GIT_TRACE2_EVENT", trace)
	response := f.dispatch(t, request)
	t.Setenv("GIT_TRACE2_EVENT", "0")
	if response.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("%s: %+v", request.Operation, response.Error)
	}
	entries, err := os.ReadDir(trace)
	if err != nil {
		t.Fatal(err)
	}
	scans := 0
	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join(trace, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(string(data)) {
			var event struct {
				Event string   `json:"event"`
				Argv  []string `json:"argv"`
			}
			if err := json.Unmarshal([]byte(line), &event); err != nil {
				t.Fatal(err)
			}
			if event.Event == "start" && slices.Contains(event.Argv, "ls-tree") && slices.Contains(event.Argv, "-r") {
				scans++
			}
		}
	}
	return scans
}

func TestLawDependentWriteLoadsTheLawFolderOnce(t *testing.T) {
	f, contract := newLawPreparationFixture(t)
	check := func(name string, request InvokeRequest) {
		t.Helper()
		if scans := f.lawFolderScans(t, request); scans != 1 {
			t.Errorf("%s loaded the law folder %d times, want 1", name, scans)
		}
	}
	check("approve_contract", f.action(t, "approve_contract", contract))
	check("complete_step", f.action(t, "complete_step", map[string]any{"step_id": "plan", "note": "Plan is complete."}))
	check("revise_intent", f.revision(t, contract))
}

func TestUnavailableLawHomeRefusesContractWritesAndKeepsReplay(t *testing.T) {
	f, contract := newLawPreparationFixture(t)
	gitDir, offline := filepath.Join(f.repo, ".git"), filepath.Join(f.repo, "unavailable-git")
	move := func(from, to string) {
		t.Helper()
		if err := os.Rename(from, to); err != nil {
			t.Fatal(err)
		}
	}
	refused := func(request InvokeRequest) {
		t.Helper()
		before := workVersion(t, f.s, "work-1")
		move(gitDir, offline)
		response := f.dispatch(t, request)
		move(offline, gitDir)
		if response.Error == nil || response.Error.Kind != "unreachable" {
			t.Fatalf("%s accepted an unavailable law home: %+v", request.Operation, response)
		}
		if got := workVersion(t, f.s, "work-1"); got != before {
			t.Fatalf("%s refusal advanced the work: version %d, want %d", request.Operation, got, before)
		}
	}
	replayed := func(request InvokeRequest) {
		t.Helper()
		before := workVersion(t, f.s, "work-1")
		move(gitDir, offline)
		response := f.dispatch(t, request)
		move(offline, gitDir)
		if response.Outcome != agentcontract.OutcomeOK || workVersion(t, f.s, "work-1") != before {
			t.Fatalf("%s exact replay needed the law home: %+v", request.Operation, response.Error)
		}
	}
	approval := f.action(t, "approve_contract", contract)
	refused(approval)
	if response := f.dispatch(t, approval); response.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("approve_contract: %+v", response.Error)
	}
	replayed(approval)
	revision := f.revision(t, contract)
	refused(revision)
	if response := f.dispatch(t, revision); response.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("revise_intent: %+v", response.Error)
	}
	replayed(revision)
}
