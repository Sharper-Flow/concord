package store

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
)

func TestQ8RelationPageBound(t *testing.T) {
	s := seedQueryFixture(t)
	ctx := context.Background()
	for i := 0; i < 201; i++ {
		id := fmt.Sprintf("dep-%03d", i)
		if err := ApplyOperation(ctx, s, Operation{Events: []Event{workCreatedEvent(id, "p-create-"+id), operationEvent("p-project-"+id, "work_project.added", SubjectWorkItem, id, map[string]any{"work_id": id, "project_id": "proj", "role": "primary", "reason": "fixture", "expected_version": 1, "resulting_version": 2})}, ExpectedVersions: map[SubjectRef]int64{VersionRef(SubjectWorkItem, id): 0}}); err != nil {
			t.Fatal(err)
		}
		if err := ApplyOperation(ctx, s, Operation{Events: []Event{relationAddedEvent("p-rel-"+id, "depends_on", "blocked", id, int64(2+i), int64(3+i))}}); err != nil {
			t.Fatal(err)
		}
	}
	req := Q8Request{Work: "blocked", RelationKinds: []string{"depends_on"}, Direction: "outgoing"}
	got, err := s.QueryQ8(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Edges) != 200 || got.ResultMeta.NextCursor == nil {
		t.Fatalf("relation read returned %d edges with next_cursor %v; want 200 and a continuation", len(got.Edges), got.ResultMeta.NextCursor)
	}
	for i, edge := range got.Edges {
		if edge.Target != fmt.Sprintf("dep-%03d", i) {
			t.Fatalf("edge %d target = %q", i, edge.Target)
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
	if err != nil || len(last.Edges) != 1 || last.Edges[0].Target != "dep-200" || last.NextCursor != nil {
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
