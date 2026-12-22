package agent

import (
	"testing"

	"github.com/sharper-flow/concord/internal/store"
)

func seedInitializedWorkflow(t *testing.T, s *store.Store, workID string) {
	t.Helper()
	actor := store.WorkflowActor{PrincipalRef: "human-1", ClientRef: "client-1", AgentRef: "agent-1", SessionRef: "session-1", ActorClass: store.ActorAgent}
	ctx, err := s.EstablishKnowledgeSourceSetProof(t.Context(), workID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Transact(ctx, func(tx *store.Transaction) error {
		return store.InitializeWorkflowTx(ctx, tx, store.WorkflowInitializationRequest{WorkID: workID, Actor: actor, Now: fixedTime()})
	}); err != nil {
		t.Fatal(err)
	}
}
