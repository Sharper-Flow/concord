package agent

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/agentcontract"
	"github.com/sharper-flow/concord/internal/store"
)

func TestPublicPremiseConfirmationFreshSession(t *testing.T) {
	f := newSpineFixtureForFamily(t, "workflow.implementation")
	f.advanceToAcceptance(t)
	f.env.SessionRef = "session-premise-resumed"
	ref := store.DeriveWorkflowActorRef(f.env.PrincipalRef, f.env.ClientRef, f.env.AgentRef, f.env.SessionRef)
	var count int
	if err := f.s.DatabaseForTesting().QueryRow(`SELECT count(*) FROM workflow_actors WHERE actor_ref=?`, ref).Scan(&count); err != nil || count != 0 {
		t.Fatalf("fresh actor count=%d err=%v", count, err)
	}
	pin := f.read(t)
	active := pin.Pinned.Contract.Version
	response := f.call(t, "concord_work_transition", "workflow_action", map[string]any{
		"work_id": f.work, "expected_version": pin.Pinned.Pin.Version,
		"action_id": "confirm_premise", "idempotency_key": "fresh-session-premise",
	})
	if response.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("fresh coordinator confirmation refused: %+v", response.Error)
	}
	var confirmedBy, actorClass, eventActor string
	var contractVersion int64
	err := f.s.DatabaseForTesting().QueryRow(`SELECT pc.confirmed_by,pc.contract_version,a.actor_class,e.actor FROM workflow_premise_confirmations pc JOIN workflow_actors a ON a.actor_ref=pc.confirmed_by JOIN effect_receipts e ON e.subject_id=pc.work_id AND e.kind=? WHERE pc.work_id=?`, store.WorkflowPremiseConfirmed, f.work).Scan(&confirmedBy, &contractVersion, &actorClass, &eventActor)
	if err != nil {
		t.Fatal(err)
	}
	if confirmedBy != ref || eventActor != ref || actorClass != string(store.ActorAgent) || contractVersion != active {
		t.Fatalf("confirmation actor=%s event actor=%s class=%s contract=%d, want %s agent contract=%d", confirmedBy, eventActor, actorClass, contractVersion, ref, active)
	}
}

func premiseConsentSnapshot(t *testing.T, s *store.Store) map[string]string {
	t.Helper()
	state := map[string]string{}
	queries := map[string]string{
		"versions":  `SELECT id,version FROM work_items ORDER BY id`,
		"instances": `SELECT work_id,instance_state,COALESCE(workflow_type,'') FROM workflow_instances ORDER BY work_id`,
		"actors":    `SELECT actor_ref,actor_class FROM workflow_actors ORDER BY actor_ref`,
	}
	for _, table := range []string{"effect_receipts", "workflow_instances", "workflow_contracts", "workflow_actors", "workflow_checkpoints", "workflow_impact_edges", "workflow_decision_records", "workflow_premise_confirmations"} {
		queries[table] = fmt.Sprintf(`SELECT count(*) FROM %s`, table)
	}
	for key, query := range queries {
		rows, err := s.DatabaseForTesting().Query(query)
		if err != nil {
			t.Fatal(err)
		}
		columns, err := rows.Columns()
		if err != nil {
			rows.Close()
			t.Fatal(err)
		}
		var out strings.Builder
		for rows.Next() {
			values, pointers := make([]any, len(columns)), make([]any, len(columns))
			for i := range values {
				pointers[i] = &values[i]
			}
			if err := rows.Scan(pointers...); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			encoded, err := json.Marshal(values)
			if err != nil {
				rows.Close()
				t.Fatal(err)
			}
			out.Write(encoded)
			out.WriteByte('\n')
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			t.Fatal(err)
		}
		state[key] = out.String()
	}
	return state
}
