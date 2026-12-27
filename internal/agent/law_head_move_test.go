package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/agentcontract"
	"github.com/sharper-flow/concord/internal/gittest"
	"github.com/sharper-flow/concord/internal/store"
)

const (
	unreadableDocsRefusal = "cannot be re-validated inside the transaction"
	movedLawRefusal       = "moved its committed law content"
	mixedLayoutRefusal    = "commit mixes law layouts"
)

// An old-layout home's law is verified for one save, and the default branch
// moves before the save's transaction opens. The transaction admits the save
// only when it can prove the law still holds. Unreadable docs/ is never proof:
// the save refuses with no effect, and the same request verifies afresh.
func TestOldLayoutSaveAcrossHeadMove(t *testing.T) {
	t.Parallel()
	const marker = "docs/rules/subjects.json"
	for _, tc := range []struct {
		name string
		// largeDocs starts from a docs/ whose listing exceeds Git output caps.
		largeDocs bool
		// changed is the file the move commits; packed leaves docs/ packed-only.
		changed string
		packed  bool
		// atSave is the refusal at the save; empty admits it. afresh is the
		// refusal of the same request verified again; empty admits it once.
		atSave, afresh string
	}{
		{name: "packed docs change", changed: "docs/guide.md", packed: true, atSave: unreadableDocsRefusal},
		{name: "packed layout mix", changed: marker, packed: true, atSave: unreadableDocsRefusal, afresh: mixedLayoutRefusal},
		{name: "readable layout mix", changed: marker, atSave: movedLawRefusal, afresh: mixedLayoutRefusal},
		{name: "loose docs change", changed: "docs/guide.md"},
		{name: "law change", changed: ".concord/law/decisions/CD-0001-fixture-law.md", atSave: movedLawRefusal},
		{name: "docs listing over the Git output cap", largeDocs: true, atSave: unreadableDocsRefusal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newHeadMoveSave(t)
			move := func() {
				writeAndCommitLawHome(t, f.repo, tc.changed, "moved\n")
				if tc.packed {
					packDocsTree(t, f.repo)
				}
			}
			if tc.largeDocs {
				commitLargeDocs(t, f.repo, 20000)
				move = func() { commitLargeDocs(t, f.repo, 20001) }
			} else {
				writeAndCommitLawHome(t, f.repo, "docs/guide.md", "guide\n")
			}

			before := storeRows(t, f.s)
			first := f.save(t, move)
			if tc.atSave == "" {
				f.requireSavedOnce(t, before, first)
				return
			}
			f.requireRefused(t, before, first, tc.atSave)
			again := f.save(t, nil)
			if tc.afresh != "" {
				f.requireRefused(t, before, again, tc.afresh)
				return
			}
			f.requireSavedOnce(t, before, again)
		})
	}
}

// headMoveSave is one contract approval against an old-layout law home. Every
// save sends the same request: key, expected version and inputs.
type headMoveSave struct {
	s       *store.Store
	service *Service
	env     CallEnvelope
	repo    string
	request InvokeRequest
}

func newHeadMoveSave(t *testing.T) headMoveSave {
	t.Helper()
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"work_transition"})
	version := seedAgentWorkflow(t, s, grant)
	scopeVersion, _, err := s.ScopeVersion(context.Background(), "project-1")
	if err != nil {
		t.Fatal(err)
	}
	f := headMoveSave{s: s, service: service, env: mutationEnvelope(grant, scopeVersion)}
	if err := s.DatabaseForTesting().QueryRow(`SELECT normalized_value FROM project_locators WHERE locator_id='domain-locator-product-1'`).Scan(&f.repo); err != nil {
		t.Fatal(err)
	}
	fields := workflowContractFieldsForSeededRegistry(t, s)
	fields["spec_mandate"] = []string{"CD-0001"}
	f.request = InvokeRequest{Tool: "concord_work_transition", Operation: "workflow_action", Input: retryJSON(map[string]any{
		"work_id": "work-1", "expected_version": version, "action_id": "approve_contract", "fields": fields, "idempotency_key": "head-move-approve",
	})}
	return f
}

// save sends the request. A non-nil move runs at the last host probe, which
// follows law verification and precedes the save's transaction.
func (f headMoveSave) save(t *testing.T, move func()) agentcontract.Envelope {
	t.Helper()
	probe := f.service.ProjectHostProber
	defer func() { f.service.ProjectHostProber = probe }()
	probes := 0
	f.service.ProjectHostProber = func(ctx context.Context, directory, worktree string) (store.ResolvedProjectHost, error) {
		if probes++; probes == 3 && move != nil {
			move()
		}
		return probe(ctx, directory, worktree)
	}
	response, err := Dispatch(context.Background(), f.s, f.service, f.request, f.env)
	if err != nil {
		t.Fatal(err)
	}
	if move != nil && probes != 3 {
		t.Fatalf("save probed the host %d times, want the move at the third and last probe: %+v", probes, response.Error)
	}
	return response
}

func (f headMoveSave) requireRefused(t *testing.T, before map[string][]string, response agentcontract.Envelope, reason string) {
	t.Helper()
	if response.Outcome != agentcontract.OutcomeError || response.Error == nil || !strings.Contains(response.Error.Message, reason) {
		t.Fatalf("save = %s %+v, want refusal containing %q", response.Outcome, response.Error, reason)
	}
	if response.Error.EffectState != agentcontract.EffectNone {
		t.Fatalf("refusal effect state = %q, want none", response.Error.EffectState)
	}
	if reason == unreadableDocsRefusal {
		const recovery = "verify the Product's knowledge home again before the consequential transaction opens"
		if got := response.Error.Details["recovery_detail"]; got != recovery || response.Error.RecoveryAction.Kind != "reread_entities" {
			t.Fatalf("recovery = %q %v, want %q", response.Error.RecoveryAction.Kind, got, recovery)
		}
	}
	requireSameRows(t, before, storeRows(t, f.s))
}

// requireSavedOnce checks that the save committed one approval and that the
// same request then replays it.
func (f headMoveSave) requireSavedOnce(t *testing.T, before map[string][]string, response agentcontract.Envelope) {
	t.Helper()
	if response.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("save = %+v, want success", response.Error)
	}
	after := storeRows(t, f.s)
	for table, want := range map[string]int{"effect_receipts": 2, "workflow_contracts": 1, "idempotency_records": 1, "durable_operations": 1} {
		if got := len(after[table]) - len(before[table]); got != want {
			t.Fatalf("save added %d %s rows, want %d", got, table, want)
		}
	}
	// One approval is one contract event and its action completion.
	var kinds []string
	for _, row := range after["effect_receipts"] {
		if !slices.Contains(before["effect_receipts"], row) {
			_, rest, _ := strings.Cut(row, ";kind=")
			kind, _, _ := strings.Cut(rest, ";")
			kinds = append(kinds, kind)
		}
	}
	slices.Sort(kinds)
	if want := []string{"workflow.action_completed", "workflow.contract_approved"}; !slices.Equal(kinds, want) {
		t.Fatalf("save recorded %v, want %v", kinds, want)
	}
	var expected struct {
		Version int64 `json:"expected_version"`
	}
	if err := json.Unmarshal(f.request.Input, &expected); err != nil {
		t.Fatal(err)
	}
	if got := workVersion(t, f.s, "work-1"); got != expected.Version+2 {
		t.Fatalf("work version = %d, want one approval from %d", got, expected.Version)
	}
	replay := f.save(t, nil)
	if replay.Outcome != agentcontract.OutcomeOK || string(replay.Result) != string(response.Result) {
		t.Fatalf("replay = %s %+v, want the first result", replay.Outcome, replay.Error)
	}
	replayed := storeRows(t, f.s)
	// A durable replay commits only its own acknowledgement: the record's
	// replay columns, the store revision and the durable commit marker.
	for _, table := range []string{"store_revision", "durability_commits"} {
		delete(after, table)
		delete(replayed, table)
	}
	requireSameRows(t, after, replayed)
}

// storeRows renders every row of every table, leaving out only the two
// idempotency columns a replay advances.
func storeRows(t *testing.T, s *store.Store) map[string][]string {
	t.Helper()
	db := s.DatabaseForTesting()
	tables, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table'`)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for tables.Next() {
		var name string
		if err := tables.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	if err := tables.Err(); err != nil {
		t.Fatal(err)
	}
	if err := tables.Close(); err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, name := range names {
		rows, err := db.Query(`SELECT * FROM "` + name + `"`) //nolint:gosec // table names come from the test database schema.
		if err != nil {
			t.Fatal(err)
		}
		columns, err := rows.Columns()
		if err != nil {
			t.Fatal(err)
		}
		out[name] = []string{}
		for rows.Next() {
			values := make([]any, len(columns))
			targets := make([]any, len(columns))
			for i := range values {
				targets[i] = &values[i]
			}
			if err := rows.Scan(targets...); err != nil {
				t.Fatal(err)
			}
			var row strings.Builder
			for i, column := range columns {
				if name == "idempotency_records" && (column == "replayed_count" || column == "last_observed_at") {
					continue
				}
				fmt.Fprintf(&row, "%s=%v;", column, values[i])
			}
			out[name] = append(out[name], row.String())
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if err := rows.Close(); err != nil {
			t.Fatal(err)
		}
		slices.Sort(out[name])
	}
	return out
}

func requireSameRows(t *testing.T, before, after map[string][]string) {
	t.Helper()
	for name := range before {
		if !reflect.DeepEqual(before[name], after[name]) {
			t.Errorf("table %s changed:\nbefore %v\nafter  %v", name, before[name], after[name])
		}
	}
	if t.Failed() {
		t.FailNow()
	}
}

func writeAndCommitLawHome(t *testing.T, repo, path, appended string) {
	t.Helper()
	full := filepath.Join(repo, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(full)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, append(content, appended...), 0o644); err != nil {
		t.Fatal(err)
	}
	runRuntimeGit(t, repo, "add", "--", path)
	runRuntimeGit(t, repo, "commit", "--quiet", "-m", "change "+path)
}

// packDocsTree leaves the committed docs/ tree readable by Git only from a pack.
func packDocsTree(t *testing.T, repo string) {
	t.Helper()
	oid := strings.TrimSpace(runRuntimeGit(t, repo, "rev-parse", "HEAD:docs"))
	runRuntimeGit(t, repo, "repack", "-a", "-q")
	if err := os.Remove(filepath.Join(repo, ".git", "objects", oid[:2], oid[2:])); err != nil {
		t.Fatal(err)
	}
}

// commitLargeDocs commits a docs/ of many names for one blob, without files.
func commitLargeDocs(t *testing.T, repo string, entries int) {
	t.Helper()
	mktree := func(lines []string) string {
		cmd, err := gittest.Command(repo, "mktree")
		if err != nil {
			t.Fatal(err)
		}
		cmd.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("git mktree: %v", err)
		}
		return strings.TrimSpace(string(out))
	}
	blob := strings.TrimSpace(runRuntimeGit(t, repo, "rev-parse", "HEAD:.concord/law/decisions/CD-0001-fixture-law.md"))
	docs := make([]string, entries)
	for i := range docs {
		docs[i] = fmt.Sprintf("100644 blob %s\t%06d-%s.md", blob, i, strings.Repeat("g", 200))
	}
	root := []string{"040000 tree " + mktree(docs) + "\tdocs"}
	for _, line := range strings.Split(strings.TrimSpace(runRuntimeGit(t, repo, "ls-tree", "HEAD")), "\n") {
		if !strings.HasSuffix(line, "\tdocs") {
			root = append(root, line)
		}
	}
	commit := strings.TrimSpace(runRuntimeGit(t, repo, "commit-tree", mktree(root), "-p", "HEAD", "-m", "large docs"))
	runRuntimeGit(t, repo, "update-ref", "refs/heads/main", commit)
}
