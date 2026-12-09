package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/sharper-flow/concord/internal/agentcontract"
	"github.com/sharper-flow/concord/internal/pm1fixture"
	"github.com/sharper-flow/concord/internal/store"
)

func TestRelationPagination(t *testing.T) {
	s, service, grant, _ := agentJobsPM1Fixture(t)
	ctx := context.Background()
	const root = "relation-page-root"
	seedWork := func(id string) {
		t.Helper()
		if err := pm1fixture.SeedWorkItem(ctx, s, "proj-web", id, id, 2); err != nil {
			t.Fatal(err)
		}
	}
	seedWork(root)
	addEdge := func(i int) {
		t.Helper()
		id := fmt.Sprintf("relation-page-%03d", i)
		seedWork(id)
		_, fromVersion := readWorkFromStore(t, s, root)
		_, toVersion := readWorkFromStore(t, s, id)
		payload, err := json.Marshal(map[string]any{
			"from": root, "to": id, "kind": "depends_on", "reason": "fixture",
			"expected_version": fromVersion, "resulting_version": fromVersion + 1,
			"to_expected_version": toVersion, "to_resulting_version": toVersion + 1,
		})
		if err != nil {
			t.Fatal(err)
		}
		err = store.ApplyOperation(ctx, s, store.Operation{
			Events:           []store.Event{{EventID: "edge-" + id, Kind: "relation.added", SubjectType: store.SubjectWorkItem, SubjectID: root, Actor: "operator", OccurredAt: fixedTime(), PayloadVersion: 1, Payload: payload}},
			ExpectedVersions: map[store.SubjectRef]int64{store.VersionRef(store.SubjectWorkItem, root): fromVersion, store.VersionRef(store.SubjectWorkItem, id): toVersion},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 25; i++ {
		addEdge(i)
	}
	env := agentJobsEnvelope(grant, "proj-web", "prod-alpha")
	read := func(extra map[string]any) agentcontract.Envelope {
		t.Helper()
		input := map[string]any{"work_id": root, "direction": "outgoing", "relation_kinds": []string{"depends_on"}}
		for k, v := range extra {
			input[k] = v
		}
		raw, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		return dispatchRead(t, s, service, InvokeRequest{Tool: "concord_work_trace", Operation: "relations", Input: raw}, env)
	}
	targets := func(t *testing.T, resp agentcontract.Envelope) []string {
		t.Helper()
		if resp.Outcome != agentcontract.OutcomeOK {
			t.Fatalf("relations outcome=%s error=%+v", resp.Outcome, resp.Error)
		}
		var result struct {
			Edges []struct {
				To string `json:"to"`
			} `json:"edges"`
		}
		if err := json.Unmarshal(resp.Result, &result); err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, edge := range result.Edges {
			ids = append(ids, edge.To)
		}
		return ids
	}
	want := make([]string, 25)
	for i := range want {
		want[i] = fmt.Sprintf("relation-page-%03d", i)
	}
	t.Run("default", func(t *testing.T) {
		resp := read(nil)
		if got := targets(t, resp); !reflect.DeepEqual(got, want) || resp.NextCursor != nil {
			t.Fatalf("default edges=%v cursor=%v; want all 25 edges and no cursor", got, resp.NextCursor)
		}
	})
	t.Run("continuation and refusals", func(t *testing.T) {
		first := read(map[string]any{"limit": 2})
		if got := targets(t, first); !reflect.DeepEqual(got, want[:2]) {
			t.Fatalf("first edges=%v, want %v", got, want[:2])
		}
		if first.NextCursor == nil || *first.NextCursor == "" {
			t.Fatal("first page has no continuation")
		}
		cursor := *first.NextCursor
		var remaining []string
		pageCursor := cursor
		for {
			next := read(map[string]any{"limit": 2, "page": map[string]any{"cursor": pageCursor}})
			remaining = append(remaining, targets(t, next)...)
			if len(remaining) > len(want)-2 {
				t.Fatalf("continuations returned too many edges: %v", remaining)
			}
			if next.NextCursor == nil {
				break
			}
			pageCursor = *next.NextCursor
		}
		if !reflect.DeepEqual(remaining, want[2:]) {
			t.Fatalf("remaining edges=%v; want %v", remaining, want[2:])
		}
		assertInvalid := func(label string, resp agentcontract.Envelope) {
			t.Helper()
			if resp.Outcome != agentcontract.OutcomeError || resp.Error == nil || resp.Error.Kind != "invalid_cursor" {
				t.Errorf("%s outcome=%s error=%+v, want invalid_cursor", label, resp.Outcome, resp.Error)
			}
		}
		assertInvalid("tampered cursor", read(map[string]any{"limit": 2, "page": map[string]any{"cursor": cursor + "!"}}))
		assertInvalid("changed filter", read(map[string]any{"limit": 2, "direction": "both", "page": map[string]any{"cursor": cursor}}))
		addEdge(25)
		assertInvalid("stale cursor", read(map[string]any{"limit": 2, "page": map[string]any{"cursor": cursor}}))
	})
}
