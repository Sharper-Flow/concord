package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
)

func TestQ8RelationNodes(t *testing.T) {
	s := seedQueryFixture(t)
	ctx := context.Background()
	if _, err := s.CreateProductWithProject(ctx, ProductCreation{ProductID: "other-product", DisplayName: "Other", StageMaturity: "prototype", StageAudienceCommitment: "operator_only", ProjectID: "other-project", ProjectDisplayName: "Other", Role: "primary"}); err != nil {
		t.Fatal(err)
	}
	if err := ApplyOperation(ctx, s, Operation{Events: []Event{workCreatedEvent("node-a", "node-create"), operationEvent("node-project", "work_project.added", SubjectWorkItem, "node-a", map[string]any{"work_id": "node-a", "project_id": "other-project", "role": "primary", "reason": "fixture", "expected_version": 1, "resulting_version": 2})}, ExpectedVersions: map[SubjectRef]int64{VersionRef(SubjectWorkItem, "node-a"): 0}}); err != nil {
		t.Fatal(err)
	}
	if err := ApplyOperation(ctx, s, Operation{Events: []Event{relationAddedEvent("node-relation", "depends_on", "blocked", "node-a", 2, 3)}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Transact(ctx, func(tx *Transaction) error {
		_, err := RecordLinearIssueLinkTx(ctx, tx, LinearIssueLink{WorkID: "node-a", RemoteIssueUUID: "issue-node", HumanKey: "SYN-1", URL: "https://example.invalid/issues/SYN-1"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	got, err := s.QueryQ8(ctx, Q8Request{Work: "blocked", RelationKinds: []string{"depends_on"}})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var page struct {
		Nodes []WorkItem `json:"nodes"`
	}
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Nodes) != 2 || page.Nodes[0].ID != "blocked" || page.Nodes[1].ID != "node-a" {
		t.Fatalf("relation nodes = %+v; want endpoints blocked and node-a", page.Nodes)
	}
	if !page.Nodes[0].Blocked || page.Nodes[0].Ready || !page.Nodes[1].Ready || page.Nodes[1].LinearIssueKey != "SYN-1" || len(page.Nodes[1].Projects) != 1 || page.Nodes[1].Projects[0].ID != "other-project" {
		t.Fatalf("relation node summaries = %+v", page.Nodes)
	}
}

func TestQ8RelationPageBound(t *testing.T) {
	s := seedQueryFixture(t)
	ctx := context.Background()
	for i := 0; i < 67; i++ {
		id := fmt.Sprintf("dep-%03d", i)
		if err := ApplyOperation(ctx, s, Operation{Events: []Event{workCreatedEvent(id, "p-create-"+id), operationEvent("p-project-"+id, "work_project.added", SubjectWorkItem, id, map[string]any{"work_id": id, "project_id": "proj", "role": "primary", "reason": "fixture", "expected_version": 1, "resulting_version": 2})}, ExpectedVersions: map[SubjectRef]int64{VersionRef(SubjectWorkItem, id): 0}}); err != nil {
			t.Fatal(err)
		}
	}
	kinds := []string{"blocks", "depends_on", "implements"}
	for i := 0; i < 201; i++ {
		id, kind := fmt.Sprintf("dep-%03d", i%67), kinds[i/67]
		if err := ApplyOperation(ctx, s, Operation{Events: []Event{relationAddedEvent(fmt.Sprintf("p-rel-%03d", i), kind, "blocked", id, int64(2+i), int64(3+i))}}); err != nil {
			t.Fatal(err)
		}
	}
	req := Q8Request{Work: "blocked", RelationKinds: kinds, Direction: "outgoing"}
	got, err := s.QueryQ8(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Edges) != 200 || got.ResultMeta.NextCursor == nil {
		t.Fatalf("relation read returned %d edges with next_cursor %v; want 200 and a continuation", len(got.Edges), got.ResultMeta.NextCursor)
	}
	if len(got.Nodes) != 68 {
		t.Fatalf("relation read returned %d nodes; want the 68 distinct endpoints", len(got.Nodes))
	}
	for i, edge := range got.Edges {
		if edge.Target != fmt.Sprintf("dep-%03d", i%67) || edge.Kind != kinds[i/67] {
			t.Fatalf("edge %d = %s -> %q", i, edge.Kind, edge.Target)
		}
	}
	short, err := got.LimitPage(req, 2)
	if err != nil || len(short.Edges) != 2 || short.NextCursor == nil || !reflect.DeepEqual(short.Result.Edges, short.Edges) {
		t.Fatalf("LimitPage = %+v, %v", short, err)
	}
	req.Cursor = *short.NextCursor
	continued, err := s.QueryQ8(ctx, req)
	if err != nil || len(continued.Edges) != 199 || continued.Edges[0].Target != "dep-002" || continued.NextCursor != nil {
		t.Fatalf("short page continuation = %+v, %v", continued, err)
	}
	req.Cursor = *got.NextCursor
	last, err := s.QueryQ8(ctx, req)
	if err != nil || len(last.Edges) != 1 || last.Edges[0].Target != "dep-066" || last.Edges[0].Kind != "implements" || last.NextCursor != nil {
		t.Fatalf("last page = %+v, %v", last, err)
	}
	req.Cursor = "not-base64!"
	_, err = s.QueryQ8(ctx, req)
	var failure *Failure
	if !errors.As(err, &failure) || failure.Kind != KindInvalidCursor {
		t.Fatalf("invalid cursor error = %v", err)
	}
	req.Cursor = ""
	req.Limit = 999
	clamped, err := s.QueryQ8(ctx, req)
	if err != nil || len(clamped.Edges) != 200 || clamped.NextCursor == nil {
		t.Fatalf("clamped page = %d edges, %v", len(clamped.Edges), err)
	}
	req.RelationKinds = []string{"depends_on", "depends_on"}
	_, err = s.QueryQ8(ctx, req)
	if !errors.As(err, &failure) || failure.Kind != KindInvalidFilter {
		t.Fatalf("repeated relation kind error = %v", err)
	}
}

func TestQ8RelationNodeBound(t *testing.T) {
	s := seedQueryFixture(t)
	ctx := context.Background()
	for i := 0; i < 101; i++ {
		id := fmt.Sprintf("node-%03d", i)
		if err := ApplyOperation(ctx, s, Operation{Events: []Event{workCreatedEvent(id, "create-"+id), operationEvent("project-"+id, "work_project.added", SubjectWorkItem, id, map[string]any{"work_id": id, "project_id": "proj", "role": "primary", "reason": "fixture", "expected_version": 1, "resulting_version": 2})}, ExpectedVersions: map[SubjectRef]int64{VersionRef(SubjectWorkItem, id): 0}}); err != nil {
			t.Fatal(err)
		}
		if err := ApplyOperation(ctx, s, Operation{Events: []Event{relationAddedEvent("rel-"+id, "depends_on", "blocked", id, int64(2+i), int64(3+i))}}); err != nil {
			t.Fatal(err)
		}
	}
	req := Q8Request{Work: "blocked", RelationKinds: []string{"depends_on"}}
	first, err := s.QueryQ8(ctx, req)
	if err != nil || len(first.Edges) != 99 || len(first.Nodes) != 100 || first.NextCursor == nil {
		t.Fatalf("first page: edges %d nodes %d cursor %v error %v", len(first.Edges), len(first.Nodes), first.NextCursor, err)
	}
	short, err := first.LimitPage(req, 2)
	if err != nil || len(short.Edges) != 2 || len(short.Nodes) != 3 || short.NextCursor == nil || !reflect.DeepEqual(short.Nodes, short.Result.Nodes) {
		t.Fatalf("short page: %+v, %v", short, err)
	}
	if short.Nodes[0].ID != "blocked" || short.Nodes[1].ID != "node-000" || short.Nodes[2].ID != "node-001" {
		t.Fatalf("short page nodes = %+v; want blocked, node-000, node-001", short.Nodes)
	}
	req.Cursor = *short.NextCursor
	resumed, err := s.QueryQ8(ctx, req)
	if err != nil || len(resumed.Edges) != 99 || resumed.Edges[0].Target != "node-002" || resumed.NextCursor != nil {
		t.Fatalf("short continuation: %+v, %v", resumed, err)
	}
	req.Cursor = *first.NextCursor
	last, err := s.QueryQ8(ctx, req)
	if err != nil || len(last.Edges) != 2 || len(last.Nodes) != 3 || last.Edges[0].Target != "node-099" || last.NextCursor != nil {
		t.Fatalf("last page: %+v, %v", last, err)
	}
}

func TestQ8RelationDepthPages(t *testing.T) {
	s := seedQueryFixture(t)
	ctx := context.Background()
	for i, id := range []string{"chain-a", "chain-b", "chain-c"} {
		if err := ApplyOperation(ctx, s, Operation{Events: []Event{workCreatedEvent(id, "create-"+id), operationEvent("project-"+id, "work_project.added", SubjectWorkItem, id, map[string]any{"work_id": id, "project_id": "proj", "role": "primary", "reason": "fixture", "expected_version": 1, "resulting_version": 2})}, ExpectedVersions: map[SubjectRef]int64{VersionRef(SubjectWorkItem, id): 0}}); err != nil {
			t.Fatal(err)
		}
		from := "blocked"
		if i > 0 {
			from = []string{"chain-a", "chain-b"}[i-1]
		}
		if err := ApplyOperation(ctx, s, Operation{Events: []Event{relationAddedEvent("rel-"+id, "depends_on", from, id, 2, 3)}}); err != nil {
			t.Fatal(err)
		}
	}
	req := Q8Request{Work: "blocked", RelationKinds: []string{"depends_on"}, Depth: 3, Limit: 2}
	first, err := s.QueryQ8(ctx, req)
	if err != nil || len(first.Edges) != 2 || first.NextCursor == nil {
		t.Fatalf("first depth page = %+v, %v", first, err)
	}
	req.Cursor = *first.NextCursor
	last, err := s.QueryQ8(ctx, req)
	if err != nil || len(last.Edges) != 1 || last.NextCursor != nil {
		t.Fatalf("last depth page = %+v, %v", last, err)
	}
	edges := slices.Concat(first.Edges, last.Edges)
	for i, want := range []struct {
		source, target string
		depth          int
	}{
		{"blocked", "chain-a", 1}, {"chain-a", "chain-b", 2}, {"chain-b", "chain-c", 3},
	} {
		if edges[i].Source != want.source || edges[i].Target != want.target || edges[i].Depth != want.depth {
			t.Fatalf("edge %d = %+v, want %+v", i, edges[i], want)
		}
	}
}
