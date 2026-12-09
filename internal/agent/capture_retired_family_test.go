package agent

import (
	"database/sql"
	"maps"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/agentcontract"
)

func TestCaptureNamingARetiredWorkflowFamilyRefusesBeforeAnyWrite(t *testing.T) {
	t.Parallel()
	s, service, grant, scopeVersion := captureTaskFixture(t)
	db := s.DatabaseForTesting()
	input := `{"title":"Need","kind":"task","project_ids":["project-1"],"human_key":"ZZ-7000","remote_issue_uuid":"fixture-retired-family","url":"https://linear.app/example/issue/ZZ-7000","idempotency_key":"capture-retired-family"`
	before := storeTableRowCounts(t, db)
	response := dispatchCapture(t, s, service, grant, scopeVersion, "capture-retired-family", input+`,"workflow_type_ref":"workflow.break_fix"}`)
	if response.Outcome != agentcontract.OutcomeError || response.Error == nil {
		t.Fatalf("retired family capture response = %+v, want refusal", response)
	}
	if response.Error.Kind != "invalid_input" || !strings.Contains(response.Error.Message, "workflow_type_ref") {
		t.Fatalf("retired family refusal = %+v", response.Error)
	}
	if after := storeTableRowCounts(t, db); !maps.Equal(before, after) {
		t.Fatalf("store rows changed after refusal: before=%v after=%v", before, after)
	}
	control := dispatchCapture(t, s, service, grant, scopeVersion, "capture-retired-family-control", input+`}`)
	if control.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("capture without retired field = %+v", control)
	}
	if after := storeTableRowCounts(t, db); after["work_items"] != before["work_items"]+1 {
		t.Fatalf("work_items rows after control = %d, want %d", after["work_items"], before["work_items"]+1)
	}
}

func storeTableRowCounts(t *testing.T, db *sql.DB) map[string]int {
	t.Helper()
	rows, err := db.Query(`SELECT name FROM sqlite_schema WHERE type='table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	counts := make(map[string]int, len(tables))
	for _, table := range tables {
		var count int
		if err := db.QueryRow(`SELECT count(*) FROM "` + table + `"`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		counts[table] = count
	}
	return counts
}
