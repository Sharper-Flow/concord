package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Shared committed-git-home test fixtures. Every test that reads law through
// the committed law folder builds its synthetic home through these helpers:
// the repo explicitly designates main as its local origin default.

func initKnowledgeRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	runKnowledgeGit(t, repo, "init", "--initial-branch=main")
	runKnowledgeGit(t, repo, "symbolic-ref", "refs/remotes/origin/main", "refs/heads/main")
	runKnowledgeGit(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	runKnowledgeGit(t, repo, "config", "user.email", "test@example.invalid")
	runKnowledgeGit(t, repo, "config", "user.name", "Concord Test")
	return repo
}

func writeKnowledgeFile(t *testing.T, repo, path, content string) {
	t.Helper()
	full := filepath.Join(repo, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func commitKnowledgeRepo(t *testing.T, repo, message string) string {
	t.Helper()
	runKnowledgeGit(t, repo, "add", "--", ".")
	runKnowledgeGit(t, repo, "commit", "--quiet", "--date", "2026-08-07T00:00:00Z", "-m", message, "--author", "Concord Test <test@example.invalid>")
	return strings.TrimSpace(runKnowledgeGit(t, repo, "rev-parse", "HEAD"))
}

func runKnowledgeGit(t *testing.T, repo string, args ...string) string {
	t.Helper()
	cmd, err := newTestGitCommand(repo, args...)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Env = append(cmd.Env, "GIT_AUTHOR_DATE=2026-08-07T00:00:00Z", "GIT_COMMITTER_DATE=2026-08-07T00:00:00Z")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// fixtureLawFolderRegistry is the minimal valid Domain registry a synthetic
// home commits: the Product root, the law fixture's home Domain, and the
// root/child/child-alpha Domain identities the workflow binding fixtures
// name.
const fixtureLawFolderRegistry = `{"schema_version":"1.0","product_key":"product","root_domain_id":"product-root:product","domains":[{"domain_id":"product-root:product","name":"Product","purpose":"Governs the synthetic fixture Product.","status":"current","architecture_relations":[]},{"domain_id":"product-root:fixture","name":"Law fixture home","purpose":"The committed spec fixture's home Domain.","status":"current","parent_domain_id":"product-root:product","architecture_relations":[]},{"domain_id":"root","name":"Root","purpose":"Fixture root child Domain.","status":"current","parent_domain_id":"product-root:product","architecture_relations":[]},{"domain_id":"child","name":"Child","purpose":"Fixture child Domain.","status":"current","parent_domain_id":"product-root:product","architecture_relations":[]},{"domain_id":"child-alpha","name":"Affected child","purpose":"The approved affected child.","status":"current","parent_domain_id":"product-root:product","architecture_relations":[]}]}` + "\n"

// fixtureLawFolderLaw is one minimal committed law homed at the fixture
// registry's root child Domain — the Domain every workflow binding fixture
// affects. A child-homed law states no product-wide rationale; only root-homed
// law does.
func fixtureLawFolderLaw(id string) string {
	return "---\n" +
		`{"id":"` + id + `","title":"Fixture folder law ` + id + `","authority":{"tier":"derived"},"home_domain_id":"root","applies_to_domain_ids":[]}` + "\n" +
		"---\n\nSynthetic fixture law body.\n"
}

// writeFixtureLawSource commits a minimal valid law folder and Domain registry
// into a synthetic home, so a later pre-transaction verification reads a
// real committed snapshot from it. Laws land under decisions/.
func writeFixtureLawSource(t *testing.T, home KnowledgeHome, lawIDs ...string) {
	t.Helper()
	writeFixtureTierLawSource(t, home, "decisions", lawIDs...)
}

// writeFixtureSpecLawSource commits the fixture laws under the specs tier.
func writeFixtureSpecLawSource(t *testing.T, home KnowledgeHome, lawIDs ...string) {
	t.Helper()
	writeFixtureTierLawSource(t, home, "specs", lawIDs...)
}

func writeFixtureTierLawSource(t *testing.T, home KnowledgeHome, tier string, lawIDs ...string) {
	t.Helper()
	writeKnowledgeFile(t, home.RepoPath, ".concord/docs/knowledge/domain-registry.json", fixtureLawFolderRegistry)
	for _, lawID := range lawIDs {
		writeKnowledgeFile(t, home.RepoPath, ".concord/law/"+tier+"/"+strings.ReplaceAll(strings.ReplaceAll(lawID, ":", "-"), "/", "-")+"-fixture.md", fixtureLawFolderLaw(lawID))
	}
	commitKnowledgeRepo(t, home.RepoPath, "fixture law folder source")
}

func authorizeKnowledgeLocator(t *testing.T, s *Store, home KnowledgeHome) {
	t.Helper()
	if _, err := s.DatabaseForTesting().Exec(`INSERT INTO write_guard(active) VALUES(1)`); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := s.DatabaseForTesting().Exec(`DELETE FROM write_guard`); err != nil {
			t.Errorf("remove write guard: %v", err)
		}
	}()
	if _, err := s.DatabaseForTesting().Exec(`INSERT OR IGNORE INTO projects(id,display_name,version,created_at,updated_at) VALUES(?, ?, 1, 'now', 'now')`, home.HomeProjectID, home.HomeProjectID); err != nil {
		t.Fatal(err)
	}
	anchorProductID := "anchor-product-" + home.HomeProjectID
	if _, err := s.DatabaseForTesting().Exec(`INSERT OR IGNORE INTO products(id,display_name,stage_maturity,stage_audience_commitment,version,created_at,updated_at) VALUES(?, ?, 'prototype', 'operator_only', 1, 'now', 'now')`, anchorProductID, anchorProductID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DatabaseForTesting().Exec(`INSERT OR IGNORE INTO product_projects(product_id,project_id,role) VALUES(?,?,'secondary')`, anchorProductID, home.HomeProjectID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DatabaseForTesting().Exec(`INSERT OR IGNORE INTO project_locators(locator_id,project_id,kind,locator_value,normalized_value,created_at,updated_at) VALUES(?, ?, 'canonical_path', ?, ?, 'now', 'now')`, home.HomeLocatorID, home.HomeProjectID, home.RepoPath, home.RepoPath); err != nil {
		t.Fatal(err)
	}
}

func authorizeKnowledgeProductHome(t *testing.T, s *Store, productID string, home KnowledgeHome, membershipProjects ...string) {
	t.Helper()
	authorizeKnowledgeLocator(t, s, home)
	if _, err := s.DatabaseForTesting().Exec(`INSERT INTO write_guard(active) VALUES(1)`); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := s.DatabaseForTesting().Exec(`DELETE FROM write_guard`); err != nil {
			t.Errorf("remove write guard: %v", err)
		}
	}()
	if _, err := s.DatabaseForTesting().Exec(`INSERT OR IGNORE INTO products(id,display_name,stage_maturity,stage_audience_commitment,version,created_at,updated_at) VALUES(?, ?, 'prototype', 'operator_only', 1, 'now', 'now')`, productID, productID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DatabaseForTesting().Exec(`INSERT OR IGNORE INTO product_knowledge_homes(product_id,project_id,locator_id) VALUES(?, ?, ?)`, productID, home.HomeProjectID, home.HomeLocatorID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DatabaseForTesting().Exec(`DELETE FROM write_guard`); err != nil {
		t.Fatal(err)
	}
	for _, projectID := range membershipProjects {
		if _, err := s.DatabaseForTesting().Exec(`INSERT INTO write_guard(active) VALUES(1)`); err != nil {
			t.Fatal(err)
		}
		if _, err := s.DatabaseForTesting().Exec(`INSERT OR IGNORE INTO projects(id,display_name,version,created_at,updated_at) VALUES(?, ?, 1, 'now', 'now')`, projectID, projectID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.DatabaseForTesting().Exec(`INSERT OR IGNORE INTO product_projects(product_id,project_id,role) VALUES(?, ?, 'secondary')`, productID, projectID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.DatabaseForTesting().Exec(`DELETE FROM write_guard`); err != nil {
			t.Fatal(err)
		}
	}
}

func requireFailureKind(t *testing.T, err error, want FailureKind, label string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: expected a refusal, got success", label)
	}
	var failure *Failure
	if !errors.As(err, &failure) {
		t.Fatalf("%s: error is not a typed Failure: %v", label, err)
	}
	if failure.Kind != want {
		t.Fatalf("%s: failure kind = %v, want %v (err=%v)", label, failure.Kind, want, err)
	}
}

func canonicalWorkNote(id string) string {
	return canonicalWorkNoteForProject(id, "proj-web")
}

// canonicalWorkNoteForProject renders the canonical fixture work note whose
// metadata seedArchivedWorkNote records for a historical locator.
func canonicalWorkNoteForProject(id, projectID string) string {
	return "---\n" +
		"concord_work_id: " + id + "\n" +
		"work_type: implementation\n" +
		"title: Auth release\n" +
		"completed_at: 2026-08-07T00:00:00Z\n" +
		"outcome_tag: shipped\n" +
		"lesson_tags: [sqlite, state-authority]\n" +
		"terminal_state: completed\n" +
		"priority: 2\n" +
		"summary: Bounded summary\n" +
		"product_ids: [prod-alpha]\n" +
		"project_ids: [" + projectID + "]\n" +
		"domain_ids: [auth]\n" +
		"tag_ids: [auth, release]\n" +
		"---\n\nDurable note.\n"
}

// seedQueryFixture seeds one Product, Project, membership, two work items, and
// a blocks relation, the shared read-projection fixture.
func seedQueryFixture(t *testing.T) *Store {
	t.Helper()
	s := openTemp(t)
	ctx := context.Background()
	if err := ApplyOperation(ctx, s, Operation{
		Events: []Event{
			operationEvent("q-product", "product.created", SubjectProduct, "prod", map[string]any{
				"display_name": "Product", "stage_maturity": "prototype", "stage_audience_commitment": "operator_only",
			}),
			operationEvent("q-project", "project.created", SubjectProject, "proj", map[string]any{"display_name": "Project"}),
			operationEvent("q-membership", "product_project.added", SubjectProduct, "prod", map[string]any{
				"product_id": "prod", "project_id": "proj", "role": "primary", "reason": "fixture", "expected_version": 1, "resulting_version": 2,
			}),
		},
		ExpectedVersions: map[SubjectRef]int64{VersionRef(SubjectProduct, "prod"): 0, VersionRef(SubjectProject, "proj"): 0},
	}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"blocker", "blocked"} {
		if err := ApplyOperation(ctx, s, Operation{
			Events: []Event{
				workCreatedEvent(id, "q-create-"+id),
				operationEvent("q-project-"+id, "work_project.added", SubjectWorkItem, id, map[string]any{
					"work_id": id, "project_id": "proj", "role": "primary", "reason": "fixture", "expected_version": 1, "resulting_version": 2,
				}),
			},
			ExpectedVersions: map[SubjectRef]int64{VersionRef(SubjectWorkItem, id): 0},
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := ApplyOperation(ctx, s, Operation{Events: []Event{
		relationAddedEvent("q-blocks", "blocks", "blocker", "blocked", 2, 3),
	}}); err != nil {
		t.Fatal(err)
	}
	return s
}

// seedArchivedWorkNote seeds the historical locator for the committed
// canonicalWorkNoteForProject(workID, projectID) note at notePath and returns
// the note's content hash.
func seedArchivedWorkNote(t *testing.T, s *Store, home KnowledgeHome, commitOID, notePath, workID, projectID string) string {
	t.Helper()
	sum := sha256.Sum256([]byte(canonicalWorkNoteForProject(workID, projectID)))
	hash := "sha256:" + hex.EncodeToString(sum[:])
	db := s.DatabaseForTesting()
	memberMigrationExec(t, db, `INSERT INTO write_guard(active) VALUES(1)`)
	defer memberMigrationExec(t, db, `DELETE FROM write_guard`)
	memberMigrationExec(t, db, `INSERT OR REPLACE INTO archived_work(id,type,title,completed_at,outcome_tag,lesson_tags,terminal_state,priority,summary,successor_work_id,home_project_id,home_locator_id,note_path,commit_oid,content_hash,scope_mode,manifest_schema_version) VALUES (?,'work_note','Auth release','2026-08-07T00:00:00Z','shipped',?,'completed',2,'Bounded summary',NULL,?,?,?,?,?,'explicit','')`,
		workID, marshalStrings([]string{"sqlite", "state-authority"}), home.HomeProjectID, home.HomeLocatorID, notePath, commitOID, hash)
	for table, values := range map[string][]string{"archived_work_products": {"prod-alpha"}, "archived_work_projects": {projectID}, "archived_work_domains": {"auth"}, "archived_work_tags": {"auth", "release"}} {
		column := map[string]string{"archived_work_products": "product_id", "archived_work_projects": "project_id", "archived_work_domains": "domain_id", "archived_work_tags": "tag_id"}[table]
		for _, value := range values {
			memberMigrationExec(t, db, "INSERT INTO "+table+" (home_project_id, home_locator_id, work_id, "+column+") VALUES (?, ?, ?, ?)", home.HomeProjectID, home.HomeLocatorID, workID, value) //nolint:gosec // table and column come from the closed scope maps and all values stay parameter-bound.
		}
	}
	return hash
}
