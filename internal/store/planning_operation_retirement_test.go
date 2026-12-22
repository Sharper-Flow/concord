package store

import (
	"context"
	"testing"
)

// seedOverlapGuardRelation places one pre-existing relation edge in the
// projection so the overlap resolution fold evaluates its guards against a
// real graph. It opens its own transaction and must never run inside one,
// because the store pools a single connection.
func seedOverlapGuardRelation(t *testing.T, s *Store, from, to, kind string) {
	t.Helper()
	ctx := context.Background()
	tx, err := s.DatabaseForTesting().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := enterWrite(ctx, tx); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO relations(work_id_from,work_id_to,kind,created_at) VALUES(?,?,?,'2026-08-19T00:00:00Z')`, from, to, kind); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := leaveWrite(ctx, tx); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

// TestOverlapTerminalResolutionRejectsCycle proves the overlap resolution

// TestOverlapTerminalResolutionRejectsSecondSuccessor proves the overlap

// TestOverlapBlocksRemovesWorkFromReady proves that
// the blocks row resolve_overlap writes removes the blocked item from
// ready while the blocker is needed, and a terminal blocker releases it.
func TestOverlapBlocksRemovesWorkFromReady(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, actor := seedOverlapProjection(t, "ready-blocker", "ready-blocked", false)
	if err := s.Transact(ctx, func(tx *Transaction) error {
		_, err := ResolveWorkflowDomainOverlapTx(ctx, tx, WorkflowDomainOverlapResolutionRequest{
			EventID: "ready-blocks", FromWorkID: "ready-blocker", ToWorkID: "ready-blocked",
			FromExpectedVersion: 2, ToExpectedVersion: 2, FromContractVersion: 1, ToContractVersion: 1,
			ResolutionKind: "blocks", Reason: "operator sequenced the pair",
			Actor: actor,
		})
		return err
	}); err != nil {
		t.Fatalf("blocks resolution rejected: %v", err)
	}
	var resolutionID string
	if err := s.DatabaseForTesting().QueryRow(`SELECT resolution_id FROM relations WHERE work_id_from='ready-blocker' AND work_id_to='ready-blocked' AND kind='blocks'`).Scan(&resolutionID); err != nil {
		t.Fatalf("the blocks resolution must commit its gating relation: %v", err)
	}
	if resolutionID != "ready-blocks" {
		t.Fatalf("blocks relation resolution_id = %q, want ready-blocks", resolutionID)
	}
	setWorkLifecycleForTesting(t, s, "ready-blocker", "needed")
	setWorkLifecycleForTesting(t, s, "ready-blocked", "needed")
	readyIDs := func() map[string]bool {
		t.Helper()
		return overlapReadyIDs(t, s, "ready-blocker", "ready-blocked")
	}
	if ids := readyIDs(); ids["ready-blocked"] || !ids["ready-blocker"] {
		t.Fatalf("ready IDs = %v, want ready-blocked gated out and ready-blocker ready", ids)
	}
	blocked, err := s.QueryQ8(ctx, Q8Request{Work: "ready-blocked", RelationKinds: []string{"blocked_by"}, Direction: "outgoing", Depth: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(blocked.Edges) != 1 || blocked.Edges[0].Source != "ready-blocked" || blocked.Edges[0].Target != "ready-blocker" {
		t.Fatalf("blocked = %#v, want only ready-blocked with ready-blocker as its sole leaf blocker", blocked)
	}
	setWorkTerminalForTesting(t, s, "ready-blocker")
	// The terminal blocker leaves ready itself, but its gate is released: the
	// blocked item is ready again.
	if ids := readyIDs(); !ids["ready-blocked"] {
		t.Fatalf("ready IDs after the blocker went terminal = %v, want ready-blocked released", ids)
	}
}

// TestOverlapReResolutionReleasesBlockedWork proves replacing blocks with depends_on releases the blocked item.
func TestOverlapReResolutionReleasesBlockedWork(t *testing.T) {
	t.Parallel()
	s, actor := seedOverlapProjection(t, "re-blocker", "re-blocked", false)
	setWorkLifecycleForTesting(t, s, "re-blocker", "needed")
	setWorkLifecycleForTesting(t, s, "re-blocked", "needed")

	resolve := func(eventID, kind string) {
		t.Helper()
		if err := resolveDomainOverlap(t, s, eventID, "re-blocker", "re-blocked",
			readWorkVersion(t, s, "re-blocker"), readWorkVersion(t, s, "re-blocked"),
			kind, "operator sequenced the pair", actor); err != nil {
			t.Fatalf("%s resolution rejected: %v", kind, err)
		}
	}

	resolve("re-blocks", "blocks")
	if ids := overlapReadyIDs(t, s, "re-blocker", "re-blocked"); ids["re-blocked"] || !ids["re-blocker"] {
		t.Fatalf("ready IDs = %v, want re-blocked gated and re-blocker ready", ids)
	}
	resolve("re-depends", "depends_on")
	if ids := overlapReadyIDs(t, s, "re-blocker", "re-blocked"); !ids["re-blocked"] || !ids["re-blocker"] {
		t.Fatalf("ready IDs after re-resolution = %v, want re-blocked released while re-blocker stays needed and ready", ids)
	}
	var blocks int
	if err := s.DatabaseForTesting().QueryRow(`SELECT count(*) FROM relations WHERE kind='blocks' AND ((work_id_from=? AND work_id_to=?) OR (work_id_from=? AND work_id_to=?))`, "re-blocker", "re-blocked", "re-blocked", "re-blocker").Scan(&blocks); err != nil {
		t.Fatal(err)
	}
	if blocks != 0 {
		t.Fatalf("blocks relations for pair = %d, want none", blocks)
	}
}

// overlapReadyIDs returns the IDs among workIDs that the ready query reports ready.
func overlapReadyIDs(t *testing.T, s *Store, workIDs ...string) map[string]bool {
	t.Helper()
	ready, err := s.QueryQ3(context.Background(), Q3Request{Product: "product", Project: "project", WorkIDs: workIDs, Detail: "full"})
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, item := range ready.Items {
		if item.Ready {
			ids[item.ID] = true
		}
	}
	return ids
}

func TestDependsOnDoesNotBlockReadyWork(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, _ := seedOverlapProjection(t, "dependent", "dependency", false)
	setWorkLifecycleForTesting(t, s, "dependent", "needed")
	setWorkLifecycleForTesting(t, s, "dependency", "needed")
	seedOverlapGuardRelation(t, s, "dependent", "dependency", "depends_on")

	result, err := s.QueryQ3(ctx, Q3Request{Product: "product", Project: "project", WorkIDs: []string{"dependent", "dependency"}, Detail: "full"})
	if err != nil {
		t.Fatal(err)
	}
	ready := map[string]bool{}
	for _, item := range result.Items {
		if item.Ready && !item.Blocked {
			ready[item.ID] = true
		}
	}
	if len(result.Items) != 2 || !ready["dependent"] || !ready["dependency"] {
		t.Fatalf("work = %+v, want both endpoints ready and not blocked", result.Items)
	}
}
