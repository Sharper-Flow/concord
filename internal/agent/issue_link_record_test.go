package agent

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/agentcontract"
	"github.com/sharper-flow/concord/internal/store"
	storetest "github.com/sharper-flow/concord/internal/store/storetest"
)

// issueLinkRecordFixture opens a store with one Product, one primary Project,
// and the named work items, plus a work_define and product_read grant.
func issueLinkRecordFixture(t *testing.T, workIDs ...string) (*store.Store, *Service, CallEnvelope) {
	t.Helper()
	s, err := storetest.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ctx := context.Background()
	events := []store.Event{
		{EventID: "link-product", Kind: "product.created", SubjectType: store.SubjectProduct, SubjectID: "product-1", Actor: "operator", OccurredAt: fixedTime(), PayloadVersion: 1, Payload: json.RawMessage(`{"display_name":"Product","stage_maturity":"prototype","stage_audience_commitment":"operator_only"}`)},
		{EventID: "link-project", Kind: "project.created", SubjectType: store.SubjectProject, SubjectID: "project-1", Actor: "operator", OccurredAt: fixedTime(), PayloadVersion: 2, Payload: json.RawMessage(`{"display_name":"Project"}`)},
		{EventID: "link-membership", Kind: "product_project.added", SubjectType: store.SubjectProduct, SubjectID: "product-1", Actor: "operator", OccurredAt: fixedTime(), PayloadVersion: 1, Payload: json.RawMessage(`{"product_id":"product-1","project_id":"project-1","role":"primary","reason":"test","expected_version":1,"resulting_version":2}`)},
	}
	if err := store.ApplyOperation(ctx, s, store.Operation{Events: events, ExpectedVersions: map[store.SubjectRef]int64{store.VersionRef(store.SubjectProduct, "product-1"): 0, store.VersionRef(store.SubjectProject, "project-1"): 0}}); err != nil {
		t.Fatal(err)
	}
	for _, workID := range workIDs {
		seedLinkWorkItem(t, s, workID, "project-1")
	}
	service, _, grant := newAuthorizedService(t, s, "client-1", "human-1", []agentcontract.Capability{"work_define", "product_read"}, []string{"product-1"}, []string{"project-1"}, store.ProjectResolution{ProjectID: "project-1"})
	scopeVersion, _, err := s.ScopeVersion(ctx, "project-1")
	if err != nil {
		t.Fatal(err)
	}
	env := CallEnvelope{SchemaVersion: "1.0", ClientRef: grant.ClientRef, PrincipalRef: grant.PrincipalRef, SessionRef: grant.SessionRef, AgentRef: grant.AgentRef, Directory: grant.Directory, Worktree: grant.Worktree, AmbientProjectID: "project-1", SelectedProductID: "product-1", ScopeVersion: scopeVersion, ManifestDigest: grant.ManifestDigest}
	return s, service, env
}

// A retitled issue keeps its key, UUID and canonical address; recording its new
// title slug advances only the link revision, and an original-key replay
// returns the retained result without rolling back a newer slug (CD-0213 D3).
func TestDispatchIssueLinkRecordRefreshesTitleSlug(t *testing.T) {
	ctx := context.Background()
	s, service, env := issueLinkRecordFixture(t, "link-refresh-work")
	record := func(id, slug string, version string) agentcontract.Envelope {
		t.Helper()
		input, err := json.Marshal(map[string]string{
			"work_id": "link-refresh-work", "human_key": "EX-3",
			"remote_issue_uuid": "cccccccc-0000-0000-0000-000000000003",
			"url":               "https://linear.app/example/issue/EX-3/" + slug, "idempotency_key": id,
		})
		if err != nil {
			t.Fatal(err)
		}
		env.RequestID = id
		response, err := Dispatch(ctx, s, service, InvokeRequest{Tool: "concord_work_define", Operation: "issue_link_record", Input: input}, env)
		if err != nil || response.Outcome != agentcontract.OutcomeOK {
			t.Fatalf("record %s: response error=%+v err=%v", slug, response.Error, err)
		}
		if response.ChangedRefs == nil || len(*response.ChangedRefs) != 1 || (*response.ChangedRefs)[0].Version != version {
			t.Fatalf("record %s: changed refs=%+v, want version %s", slug, response.ChangedRefs, version)
		}
		return response
	}
	record("initial", "original-title", "1")
	first := record("refresh", "new-title", "2")
	record("second", "latest-title", "3")
	record("noop", "latest-title", "3")
	var changesBefore, changesAfter int64
	if err := s.DatabaseForTesting().QueryRowContext(ctx, `SELECT total_changes()`).Scan(&changesBefore); err != nil {
		t.Fatal(err)
	}
	replay := record("refresh", "new-title", "2")
	if err := s.DatabaseForTesting().QueryRowContext(ctx, `SELECT total_changes()`).Scan(&changesAfter); err != nil || changesAfter != changesBefore {
		t.Fatalf("replay wrote changes: before=%d after=%d err=%v", changesBefore, changesAfter, err)
	}
	if string(first.Result) != string(replay.Result) {
		t.Fatalf("replay result=%s, want %s", replay.Result, first.Result)
	}
	var url string
	var version, workVersion int
	if err := s.DatabaseForTesting().QueryRowContext(ctx, `SELECT l.url, l.version, w.version FROM linear_issue_links l JOIN work_items w ON w.id=l.work_id WHERE l.work_id=?`, "link-refresh-work").Scan(&url, &version, &workVersion); err != nil || url != "https://linear.app/example/issue/EX-3/latest-title" || version != 3 || workVersion != 1 {
		t.Fatalf("stored URL=%q link version=%d work version=%d err=%v", url, version, workVersion, err)
	}
	record("fresh-old", "original-title", "4")
	if err := s.DatabaseForTesting().QueryRowContext(ctx, `SELECT url FROM linear_issue_links WHERE work_id=?`, "link-refresh-work").Scan(&url); err != nil || url != "https://linear.app/example/issue/EX-3/original-title" {
		t.Fatalf("stored URL=%q err=%v", url, err)
	}
	unauthorized := env
	unauthorized.PrincipalRef = "other-principal"
	unauthorized.RequestID = "unauthorized-refresh"
	request := InvokeRequest{Tool: "concord_work_define", Operation: "issue_link_record", Input: json.RawMessage(`{"work_id":"link-refresh-work","human_key":"EX-3","remote_issue_uuid":"cccccccc-0000-0000-0000-000000000003","url":"https://linear.app/example/issue/EX-3/unauthorized-title","idempotency_key":"unauthorized-refresh"}`)}
	refused, err := Dispatch(ctx, s, service, request, unauthorized)
	if err != nil || refused.Error == nil || refused.Error.Kind != "unauthorized" {
		t.Fatalf("unauthorized refresh=%+v err=%v", refused.Error, err)
	}
	if err := s.DatabaseForTesting().QueryRowContext(ctx, `SELECT url, version FROM linear_issue_links WHERE work_id=?`, "link-refresh-work").Scan(&url, &version); err != nil || url != "https://linear.app/example/issue/EX-3/original-title" || version != 4 {
		t.Fatalf("unauthorized refresh wrote url=%q version=%d err=%v", url, version, err)
	}
}

// issue_link_record records the Linear issue identity the agent read from the
// Linear MCP server. Concord makes no Linear call, queues nothing, and the
// stored row is exactly the reported key, UUID, and URL (CD-0213 D3, D7).
func TestDispatchIssueLinkRecordStoresReportedIdentity(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, service, env := issueLinkRecordFixture(t, "link-agent-work")

	request := InvokeRequest{Tool: "concord_work_define", Operation: "issue_link_record", Input: json.RawMessage(`{"work_id":"link-agent-work","human_key":"EX-3","remote_issue_uuid":"cccccccc-0000-0000-0000-000000000003","url":"https://linear.app/example/issue/EX-3","idempotency_key":"link-idem-1"}`)}
	env.RequestID = "link-request-1"
	response, err := Dispatch(ctx, s, service, request, env)
	if err != nil || response.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("issue_link_record response error=%+v err=%v", response.Error, err)
	}
	if len(*response.ChangedRefs) != 1 || (*response.ChangedRefs)[0].EntityKind != "linear_issue_link" || (*response.ChangedRefs)[0].ID != "link-agent-work" {
		t.Fatalf("changed refs=%#v", response.ChangedRefs)
	}
	var link store.LinearIssueLink
	if err := s.DatabaseForTesting().QueryRowContext(ctx, `SELECT work_id, remote_issue_uuid, human_key, url FROM linear_issue_links WHERE work_id=?`, "link-agent-work").Scan(&link.WorkID, &link.RemoteIssueUUID, &link.HumanKey, &link.URL); err != nil {
		t.Fatal(err)
	}
	want := store.LinearIssueLink{WorkID: "link-agent-work", RemoteIssueUUID: "cccccccc-0000-0000-0000-000000000003", HumanKey: "EX-3", URL: "https://linear.app/example/issue/EX-3"}
	if link != want {
		t.Fatalf("recorded link = %+v, want %+v", link, want)
	}

	// The same request replays; a different request under the same key
	// refuses as an idempotency conflict.
	env.RequestID = "link-request-2"
	replay, err := Dispatch(ctx, s, service, request, env)
	if err != nil || replay.Outcome != agentcontract.OutcomeOK || string(replay.Result) != string(response.Result) {
		t.Fatalf("link replay=%+v err=%v", replay, err)
	}
	request.Input = json.RawMessage(`{"work_id":"link-agent-work","human_key":"EX-4","remote_issue_uuid":"dddddddd-0000-0000-0000-000000000004","url":"https://linear.app/example/issue/EX-4","idempotency_key":"link-idem-1"}`)
	env.RequestID = "link-request-3"
	conflict, err := Dispatch(ctx, s, service, request, env)
	if err != nil || conflict.Error == nil || conflict.Error.Kind != "idempotency_conflict" {
		t.Fatalf("link digest conflict=%+v err=%v", conflict, err)
	}
}

// A work item holds at most one identity, and one issue belongs to at most
// one work item. A malformed key refuses before any write.
func TestDispatchIssueLinkRecordRefusesSecondAndForeignIdentity(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, service, env := issueLinkRecordFixture(t, "link-held-work", "link-probe-work")
	if err := s.Transact(ctx, func(tx *store.Transaction) error {
		_, err := store.RecordLinearIssueLinkTx(ctx, tx, store.LinearIssueLink{WorkID: "link-held-work", RemoteIssueUUID: "aaaaaaaa-0000-0000-0000-000000000001", HumanKey: "EX-1", URL: "https://linear.app/example/issue/EX-1"})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name, input, want string
	}{
		{"second identity", `{"work_id":"link-held-work","human_key":"EX-3","remote_issue_uuid":"cccccccc-0000-0000-0000-000000000003","url":"https://linear.app/example/issue/EX-3","idempotency_key":"link-second-1"}`, "already records a different Linear issue identity"},
		{"different uuid", `{"work_id":"link-held-work","human_key":"EX-1","remote_issue_uuid":"cccccccc-0000-0000-0000-000000000003","url":"https://linear.app/example/issue/EX-1/new-title","idempotency_key":"link-second-uuid"}`, "already records a different Linear issue identity"},
		{"foreign issue", `{"work_id":"link-probe-work","human_key":"EX-1","remote_issue_uuid":"aaaaaaaa-0000-0000-0000-000000000001","url":"https://linear.app/example/issue/EX-1","idempotency_key":"link-foreign-1"}`, "already holds that Linear issue UUID"},
		{"malformed key", `{"work_id":"link-probe-work","human_key":"not a key","remote_issue_uuid":"eeeeeeee-0000-0000-0000-000000000005","url":"https://linear.app/example/issue/EX-5","idempotency_key":"link-malformed-1"}`, "pattern at $.human_key"},
	}
	for _, tc := range cases {
		env.RequestID = "link-" + strings.ReplaceAll(tc.name, " ", "-")
		response, err := Dispatch(ctx, s, service, InvokeRequest{Tool: "concord_work_define", Operation: "issue_link_record", Input: json.RawMessage(tc.input)}, env)
		if tc.name == "malformed key" {
			assertInputCorrection(t, response, err, tc.want)
			continue
		}
		if err != nil || response.Error == nil || !strings.Contains(response.Error.Message, tc.want) {
			t.Fatalf("%s: response error=%+v err=%v", tc.name, response.Error, err)
		}
		if tc.name == "second identity" {
			if response.Error.Kind != "invalid_input" || response.Error.EffectState != "none" || response.Error.RecoveryAction.Kind != "reread_entities" {
				t.Errorf("second identity refusal=%+v", response.Error)
			}
			detail, _ := response.Error.Details["recovery_detail"].(string)
			for _, phrase := range []string{"cancel", "reason", "capture", "correct issue identity", "afresh"} {
				if !strings.Contains(detail, phrase) {
					t.Errorf("recovery detail=%q, missing %q", detail, phrase)
				}
			}
		}
		if tc.name == "foreign issue" && (response.Error.Kind != "invalid_relation" || response.Error.EffectState != "none" || !strings.Contains(response.Error.Message, "link-held-work")) {
			t.Fatalf("foreign issue must name the readable holder: %+v", response.Error)
		}
	}
	var key, url string
	var version int
	if err := s.DatabaseForTesting().QueryRowContext(ctx, `SELECT human_key, url, version FROM linear_issue_links WHERE work_id=?`, "link-held-work").Scan(&key, &url, &version); err != nil || key != "EX-1" || url != "https://linear.app/example/issue/EX-1" || version != 1 {
		t.Fatalf("held link key=%q url=%q version=%d err=%v", key, url, version, err)
	}
	if err := s.DatabaseForTesting().QueryRowContext(ctx, `SELECT human_key FROM linear_issue_links WHERE work_id=?`, "link-probe-work").Scan(&key); err != sql.ErrNoRows {
		t.Fatalf("probe work recorded a refused identity: key=%q err=%v", key, err)
	}
}

func seedLinkWorkItem(t *testing.T, s *store.Store, workID, projectID string) {
	t.Helper()
	ctx := context.Background()
	tx, err := s.DatabaseForTesting().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO write_guard(active) VALUES(1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO work_items(id, kind, title, lifecycle, version, intent_json, created_at, updated_at) VALUES(?, 'task', 'Link agent title', 'needed', 1, '{"title":"Link agent title","kind":"task"}', '2026-09-16T00:00:00Z', '2026-09-16T00:00:00Z')`, workID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO work_projects(work_id, project_id, role) VALUES(?, ?, 'primary')`, workID, projectID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`DELETE FROM write_guard`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}
