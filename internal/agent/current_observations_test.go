package agent

import (
	"encoding/json"
	"sort"
	"testing"

	"github.com/sharper-flow/concord/internal/store"
)

// agentRowsSnapshot compares row contents as well as identity and cardinality.
// Sorting the encoded rows makes the comparison independent of query order.
func agentRowsSnapshot(t *testing.T, s *store.Store, query string, args ...any) string {
	t.Helper()
	rows, err := s.DatabaseForTesting().Query(query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	encoded := []string{}
	for rows.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			t.Fatal(err)
		}
		for i, value := range values {
			if raw, ok := value.([]byte); ok {
				values[i] = string(raw)
			}
		}
		raw, err := json.Marshal(values)
		if err != nil {
			t.Fatal(err)
		}
		encoded = append(encoded, string(raw))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	sort.Strings(encoded)
	raw, err := json.Marshal(encoded)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func agentCurrentEffects(t *testing.T, s *store.Store) string {
	t.Helper()
	assertNoWorktreeOwnershipSchema(t, s)
	state := make(map[string]string)
	for _, table := range []string{
		"store_sequences", "effect_receipts", "work_items", "work_projects",
		"workflow_instances", "workflow_contracts", "workflow_phase_exits", "relations",
		"workflow_actors", "workflow_step_epochs",
		"workflow_plan_records", "workflow_evidence_bindings", "workflow_delivery_state",
		"workflow_overlap_resolutions", "domain_observations",
	} {
		state[table] = agentRowsSnapshot(t, s, `SELECT * FROM `+table)
	}
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func assertNoWorktreeOwnershipSchema(t *testing.T, s *store.Store) {
	t.Helper()
	for _, table := range []string{
		"bootstrap_operations", "worktree_claim_native_fences", "worktree_claims",
		"worktree_entries", "worktree_occupancy", "worktree_ref_outcomes",
		"session_vacate_requests", "session_claim_landings", "session_relocation_counts",
	} {
		var count int
		if err := s.DatabaseForTesting().QueryRow(`SELECT count(*) FROM sqlite_schema WHERE name=? OR tbl_name=?`, table, table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("retired ownership schema for %s: count=%d err=%v, want absent", table, count, err)
		}
	}
}
