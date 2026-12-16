package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/hostlease"
	"github.com/sharper-flow/concord/internal/store"
)

const bridgeReleaseTag = "v67.0.0"
const bridgeReleaseSchema = 199

func assertAppliedMigrationTail(t *testing.T, applied []int, baseline int) {
	t.Helper()
	s, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "manifest.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	rows, err := s.DatabaseForTesting().Query(`SELECT version FROM schema_migrations WHERE version>? ORDER BY version`, baseline)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var want []int
	for rows.Next() {
		var version int
		if err := rows.Scan(&version); err != nil {
			t.Fatal(err)
		}
		want = append(want, version)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(applied, want) || len(want) == 0 {
		t.Fatalf("applied migration tail = %v, want exact manifest tail %v", applied, want)
	}
}

// extractReleasedSource checks out a release tag into a
// private directory. The bytes come from this repository's object store, so
// the built core is the released source, not a relabel of the working tree.
func extractReleasedSource(t *testing.T, tag string) string {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skipf("git is unavailable: %v", err)
	}
	working, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	toplevel, err := exec.Command(git, "-C", working, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Skipf("the test source is not inside a git repository: %v", err)
	}
	root := strings.TrimSpace(string(toplevel))
	if err := exec.Command(git, "-C", root, "rev-parse", "--verify", "--quiet", tag+"^{commit}").Run(); err != nil {
		fetchRef := "+refs/tags/" + tag + ":refs/tags/" + tag
		t.Fatalf("the released source %s is absent from this clone; fetch it with: git fetch --no-tags --depth=1 origin %s", tag, fetchRef)
	}
	scratch := t.TempDir()
	tarball := filepath.Join(scratch, "source.tar")
	if out, err := exec.Command(git, "-C", root, "archive", "--output", tarball, tag).CombinedOutput(); err != nil {
		t.Fatalf("git archive %s failed: %v: %s", tag, err, out)
	}
	destination := filepath.Join(scratch, "source")
	if err := os.MkdirAll(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("tar", "-x", "-f", tarball, "-C", destination).CombinedOutput(); err != nil {
		t.Fatalf("cannot extract %s: %v: %s", tag, err, out)
	}
	return destination
}

// buildCoreFrom builds one core binary from the source at directory,
// stamped as its release identity, and returns the binary path.
func buildCoreFrom(t *testing.T, directory, release string) string {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skipf("the Go toolchain is unavailable in this environment: %v", err)
	}
	binary := filepath.Join(t.TempDir(), "concord")
	build := exec.Command("go", "build", "-o", binary,
		"-ldflags=-X github.com/sharper-flow/concord/internal/version.Value="+release,
		"./cmd/concord")
	build.Dir = directory
	var buildOut bytes.Buffer
	build.Stdout = &buildOut
	build.Stderr = &buildOut
	if err := build.Run(); err != nil {
		t.Fatalf("cannot build the %s core from %s: %v: %s", release, directory, err, buildOut.String())
	}
	return binary
}

// installReleaseTree lays a built core out as an installed release tree
// under dataRoot, the shape the installer stages (bin/concord inside a
// release root).
func installReleaseTree(t *testing.T, dataRoot, release, binary string) string {
	t.Helper()
	tree := filepath.Join(dataRoot, release)
	if err := os.MkdirAll(filepath.Join(tree, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "bin", "concord"), raw, 0o755); err != nil {
		t.Fatal(err)
	}
	return tree
}

// runRelease runs one verb of a built release against the store at dbPath.
func runRelease(t *testing.T, binary, dbPath, verb, stdin string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	command := exec.Command(binary, verb)
	command.Stdin = strings.NewReader(stdin)
	command.Stdout = &out
	command.Stderr = &errOut
	command.Env = append(os.Environ(), dbOverrideEnv+"="+dbPath)
	err := command.Run()
	code := 0
	if exit, ok := err.(*exec.ExitError); ok {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatalf("cannot run %s: %v", binary, err)
	}
	return code, out.String(), errOut.String()
}

// buildBridgeRelease builds the released bridge core into a release tree.
func buildBridgeRelease(t *testing.T, dataRoot string) (source, root, binary string) {
	t.Helper()
	source = extractReleasedSource(t, bridgeReleaseTag)
	root = installReleaseTree(t, dataRoot, bridgeReleaseTag, buildCoreFrom(t, source, bridgeReleaseTag))
	binary = filepath.Join(root, "bin", "concord")
	return source, root, binary
}

// releaseMigrationSnapshot reads logical schema and manifest state without
// opening through either core's migration path. Refusal must change neither
// schema objects nor migration rows, including pending additive steps.
func releaseMigrationSnapshot(t *testing.T, path string) string {
	t.Helper()
	db, err := sql.Open("sqlite", store.SQLiteFileURI(path)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`
SELECT json_array('schema',type,name,tbl_name,sql) FROM sqlite_schema
UNION ALL
SELECT json_array('migration',version,name,checksum,applied_at,breaking) FROM schema_migrations
ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var snapshot strings.Builder
	for rows.Next() {
		var row string
		if err := rows.Scan(&row); err != nil {
			t.Fatal(err)
		}
		snapshot.WriteString(row)
		snapshot.WriteByte('\n')
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	// Fingerprint every actual table at either schema. This is one
	// schema-independent no-write observer, not an old/new query fallback.
	tables, err := db.Query(`SELECT name FROM sqlite_schema WHERE type='table' ORDER BY name`)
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
	for _, name := range names {
		quoted := `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
		probe, err := db.Query(`SELECT * FROM ` + quoted + ` LIMIT 0`)
		if err != nil {
			t.Fatal(err)
		}
		columns, err := probe.Columns()
		if err != nil {
			t.Fatal(err)
		}
		if err := probe.Close(); err != nil {
			t.Fatal(err)
		}
		if err := probe.Err(); err != nil {
			t.Fatal(err)
		}
		for i, column := range columns {
			columns[i] = `quote("` + strings.ReplaceAll(column, `"`, `""`) + `")`
		}
		data, err := db.Query(`SELECT json_array(` + strings.Join(columns, ",") + `) FROM ` + quoted + ` ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		for data.Next() {
			var row string
			if err := data.Scan(&row); err != nil {
				t.Fatal(err)
			}
			snapshot.WriteString(name + ":" + row + "\n")
		}
		if err := data.Err(); err != nil {
			t.Fatal(err)
		}
		if err := data.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return snapshot.String()
}

type cutoverEvidenceQuery struct {
	name  string
	query string
}

// cutoverEvidenceQueries fingerprints the living evidence an upgrade must carry
// across the migration tail. Every query names only columns that exist
// identically at the baseline and candidate schemas.
var cutoverEvidenceQueries = []cutoverEvidenceQuery{
	{"products", `SELECT id,display_name,stage_maturity,stage_audience_commitment,version,created_at,updated_at FROM products ORDER BY id`},
	{"projects", `SELECT id,display_name,version,repository_mode FROM projects ORDER BY id`},
	{"product_projects", `SELECT product_id,project_id,role FROM product_projects ORDER BY product_id,project_id`},
	{"project_locators", `SELECT locator_id,project_id,kind,locator_value,normalized_value FROM project_locators ORDER BY locator_id`},
	{"product_knowledge_homes", `SELECT product_id,project_id,locator_id FROM product_knowledge_homes ORDER BY product_id`},
	{"durable_knowledge", `SELECT id,type,title,completed_at,outcome_tag,lesson_tags,terminal_state,priority,summary,home_project_id,home_locator_id,note_path,commit_oid,content_hash,scope_mode,manifest_schema_version FROM archived_work ORDER BY home_project_id,home_locator_id,id`},
	{"durable_knowledge_products", `SELECT home_project_id,home_locator_id,work_id,product_id FROM archived_work_products ORDER BY home_project_id,home_locator_id,work_id,product_id`},
	{"durable_knowledge_projects", `SELECT home_project_id,home_locator_id,work_id,project_id FROM archived_work_projects ORDER BY home_project_id,home_locator_id,work_id,project_id`},
	{"effect_receipts", `SELECT effect_seq,event_id,kind,subject_type,subject_id,actor,payload_version,payload_digest FROM effect_receipts ORDER BY effect_seq`},
}

// retiredCutoverQueries fingerprints baseline state the migration tail
// retires; only the pre-migration snapshot keeps it.
var retiredCutoverQueries = []cutoverEvidenceQuery{
	{"runtime_state_writers", `SELECT surface,definition_ref,knowledge_projection_version,digest,binary_version FROM runtime_state_writers ORDER BY surface,definition_ref,knowledge_projection_version,digest`},
}

// mustOpenCutoverStore opens the store file directly, without either core's
// migration path, so the witness reads and seeds the exact rows on disk.
func mustOpenCutoverStore(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", store.SQLiteFileURI(path))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// captureCutoverEvidence reads every evidence population as opaque row
// strings, fixed by each query's ORDER BY, so equal stores produce equal
// fingerprints.
func captureCutoverEvidence(t *testing.T, db *sql.DB, queries []cutoverEvidenceQuery) map[string][]string {
	t.Helper()
	captured := map[string][]string{}
	for _, evidence := range queries {
		rows, err := db.Query(evidence.query)
		if err != nil {
			t.Fatal(err)
		}
		columns, err := rows.Columns()
		if err != nil {
			t.Fatal(err)
		}
		var population []string
		for rows.Next() {
			scanned := make([]sql.RawBytes, len(columns))
			values := make([]any, len(columns))
			for i := range scanned {
				values[i] = &scanned[i]
			}
			if err := rows.Scan(values...); err != nil {
				t.Fatal(err)
			}
			row := make([]string, len(columns))
			for i, raw := range scanned {
				row[i] = string(raw)
			}
			population = append(population, strings.Join(row, "\x1f"))
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		_ = rows.Close()
		captured[evidence.name] = population
	}
	return captured
}

// seedCutoverLivingEvidence writes the baseline's Product, Project, locator and
// knowledge home through the baseline core's own verbs. The durable lesson
// index and the runtime writer row have no CLI writer, so they enter the store
// directly, the lesson under the store's write guard.
func seedCutoverLivingEvidence(t *testing.T, baselineBinary, path, knowledgeRoot string) {
	t.Helper()
	for _, step := range []struct {
		verb  string
		input map[string]any
	}{
		{"product-create", map[string]any{"product_id": "cutover-product", "display_name": "Cutover product", "stage_maturity": "prototype", "stage_audience_commitment": "operator_only", "project_id": "project", "project_display_name": "Cutover project", "role": "primary"}},
		{"project-locator-add", map[string]any{"project_id": "project", "locator_id": "cutover-knowledge", "kind": "canonical_path", "value": knowledgeRoot, "expected_version": 1}},
		{"project-repository-mode-update", map[string]any{"project_id": "project", "repository_mode": "on", "expected_version": 2}},
		{"product-knowledge-home-designate", map[string]any{"product_id": "cutover-product", "project_id": "project", "locator_id": "cutover-knowledge", "expected_version": 2}},
	} {
		if code, out, errText := runRelease(t, baselineBinary, path, step.verb, mustJSON(t, step.input)); code != 0 {
			t.Fatalf("baseline %s: %d %s %s", step.verb, code, out, errText)
		}
	}
	db := mustOpenCutoverStore(t, path)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`
INSERT INTO write_guard(active) VALUES(1);
INSERT INTO archived_work(id,type,title,completed_at,outcome_tag,lesson_tags,terminal_state,priority,summary,home_project_id,home_locator_id,note_path,commit_oid,content_hash,scope_mode,manifest_schema_version)
VALUES('lesson-cutover','lesson','Preserve required research pins','2026-10-12T00:00:00Z','published','["cutover"]','completed',0,'A new research revision must not move an existing required consumer pin.','project','cutover-knowledge','.concord/docs/lessons/cutover.md','1f2e3d4c5b6a79887766554433221100ffeeddccb','sha256:` + strings.Repeat("a", 64) + `','explicit','1.0');
INSERT INTO archived_work_products(home_project_id,home_locator_id,work_id,product_id)
VALUES('project','cutover-knowledge','lesson-cutover','cutover-product');
INSERT INTO archived_work_projects(home_project_id,home_locator_id,work_id,project_id)
VALUES('project','cutover-knowledge','lesson-cutover','project');
DELETE FROM write_guard;
INSERT INTO runtime_state_writers(surface,definition_ref,knowledge_projection_version,digest,binary_version)
VALUES('workflow','change',0,'sha256:` + strings.Repeat("b", 64) + `','v0.0.0-cutover-baseline');`); err != nil {
		t.Fatalf("seed baseline durable Product knowledge and runtime writer state: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

// cutoverTablesAbsent reports whether none of the named tables remains
// in the migrated schema.
func cutoverTablesAbsent(t *testing.T, path string, tables ...string) bool {
	t.Helper()
	db := mustOpenCutoverStore(t, path)
	rows, err := db.Query(`SELECT name FROM sqlite_schema WHERE type='table' AND name IN (`+strings.TrimSuffix(strings.Repeat("?,", len(tables)), ",")+`)`, toAnySlice(tables)...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	remaining := 0
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		remaining++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return remaining == 0
}

func toAnySlice(values []string) []any {
	out := make([]any, len(values))
	for i, value := range values {
		out[i] = value
	}
	return out
}

func TestUpgradePreservesLivingEvidence(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the released baseline and checked-out candidate cores")
	}
	dataRoot := filepath.Join(t.TempDir(), "data", "concord")
	if err := os.MkdirAll(dataRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dataRoot, "concord.db")
	_, _, baselineBinary := buildBridgeRelease(t, dataRoot)
	candidateVersion := "v0.0.0-cutover-candidate"
	candidate := buildCoreFrom(t, repoSourceDir(t), candidateVersion)
	candidateRoot := installReleaseTree(t, dataRoot, candidateVersion, candidate)
	candidateBinary := filepath.Join(candidateRoot, "bin", "concord")
	code, out, errText := runRelease(t, baselineBinary, path, "upgrade", `{}`)
	if code != 0 {
		t.Fatalf("baseline initialization: %d %s %s", code, out, errText)
	}
	var initialized struct {
		SchemaVersion int `json:"schema_version"`
	}
	if err := json.Unmarshal([]byte(out), &initialized); err != nil || initialized.SchemaVersion != bridgeReleaseSchema {
		t.Fatalf("baseline schema: %+v %v", initialized, err)
	}
	seedCutoverLivingEvidence(t, baselineBinary, path, t.TempDir())
	allQueries := append(append([]cutoverEvidenceQuery{}, cutoverEvidenceQueries...), retiredCutoverQueries...)
	want := captureCutoverEvidence(t, mustOpenCutoverStore(t, path), allQueries)
	for _, name := range []string{"products", "projects", "product_projects", "project_locators", "product_knowledge_homes", "durable_knowledge", "durable_knowledge_products", "durable_knowledge_projects", "runtime_state_writers"} {
		if len(want[name]) != 1 {
			t.Fatalf("baseline %s = %v, want one seeded row", name, want[name])
		}
	}
	if len(want["effect_receipts"]) == 0 {
		t.Fatal("baseline writes must leave effect receipts")
	}
	postCutoverWant := make(map[string][]string, len(cutoverEvidenceQueries))
	for _, evidence := range cutoverEvidenceQueries {
		postCutoverWant[evidence.name] = want[evidence.name]
	}
	assertPreserved := func(t *testing.T, got, expectedEvidence map[string][]string) {
		t.Helper()
		for name, expected := range expectedEvidence {
			if !reflect.DeepEqual(got[name], expected) {
				t.Fatalf("%s evidence = %v, want %v", name, got[name], expected)
			}
		}
	}
	var baselineRevision int64
	if err := mustOpenCutoverStore(t, path).QueryRow(`SELECT revision FROM store_revision WHERE id=1`).Scan(&baselineRevision); err != nil {
		t.Fatal(err)
	}
	code, out, errText = runRelease(t, candidateBinary, path, "upgrade", `{}`)
	if code != 0 {
		t.Fatalf("candidate upgrade: %d %s %s", code, out, errText)
	}
	var report struct {
		SchemaVersion int    `json:"schema_version"`
		Applied       []int  `json:"applied"`
		Backup        string `json:"backup"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("upgrade report: %v: %s", err, out)
	}
	if report.SchemaVersion != store.CurrentSchemaVersion() {
		t.Fatalf("upgrade schema: %+v", report)
	}
	assertAppliedMigrationTail(t, report.Applied, bridgeReleaseSchema)
	if report.Backup == "" || !strings.HasPrefix(report.Backup, dataRoot+string(os.PathSeparator)) {
		t.Fatalf("snapshot path: %q", report.Backup)
	}
	if _, err := os.Stat(report.Backup); err != nil {
		t.Fatalf("snapshot missing: %v", err)
	}
	verified, err := store.VerifyBackup(context.Background(), report.Backup, bridgeReleaseSchema)
	if err != nil {
		t.Fatalf("verify snapshot: %v", err)
	}
	if verified.SchemaVersion != bridgeReleaseSchema || verified.EventWatermark != baselineRevision {
		t.Fatalf("snapshot = %+v, want schema %d revision %d", verified, bridgeReleaseSchema, baselineRevision)
	}
	assertPreserved(t, captureCutoverEvidence(t, mustOpenCutoverStore(t, report.Backup), allQueries), want)
	pending, err := store.PendingMigrations(context.Background(), path)
	if err != nil || pending {
		t.Fatalf("pending migrations = %v: %v", pending, err)
	}
	fence, err := hostlease.ReadFence(dataRoot)
	if err != nil || fence != nil {
		t.Fatalf("successful upgrade must close fence: %+v %v", fence, err)
	}
	if !cutoverTablesAbsent(t, path, "workflow_contract_law_modifications", "runtime_state_writers") {
		t.Fatal("retired state remains after migration")
	}
	assertPreserved(t, captureCutoverEvidence(t, mustOpenCutoverStore(t, path), cutoverEvidenceQueries), postCutoverWant)
	code, out, errText = runRelease(t, candidateBinary, path, "upgrade", `{}`)
	var noop struct {
		SchemaVersion int    `json:"schema_version"`
		Applied       []int  `json:"applied"`
		Backup        string `json:"backup"`
	}
	if code != 0 || json.Unmarshal([]byte(out), &noop) != nil || noop.SchemaVersion != store.CurrentSchemaVersion() || len(noop.Applied) != 0 || noop.Backup != "" {
		t.Fatalf("the candidate must operate the migrated store with no further migration: %d %s %s", code, out, errText)
	}
	migrated := releaseMigrationSnapshot(t, path)
	code, out, errText = runRelease(t, baselineBinary, path, "upgrade", `{}`)
	if code != 1 || out != "" || !strings.Contains(errText, "schema_unsupported") || !strings.Contains(errText, fmt.Sprintf("this binary defines %d", bridgeReleaseSchema)) {
		t.Fatalf("the baseline core must refuse the migrated store: %d %s %s", code, out, errText)
	}
	if releaseMigrationSnapshot(t, path) != migrated {
		t.Fatal("the baseline core's refusal changed the migrated store")
	}
	assertPreserved(t, captureCutoverEvidence(t, mustOpenCutoverStore(t, path), cutoverEvidenceQueries), postCutoverWant)
	for range 2 {
		current, err := store.Open(context.Background(), path)
		if err != nil {
			t.Fatal(err)
		}
		after := captureCutoverEvidence(t, current.DatabaseForTesting(), cutoverEvidenceQueries)
		if err := current.Close(); err != nil {
			t.Fatal(err)
		}
		assertPreserved(t, after, postCutoverWant)
	}
}

// repoSourceDir names this repository's source root for building the current core.
func repoSourceDir(t *testing.T) string {
	t.Helper()
	working, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.Abs(filepath.Join(working, "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("cannot locate the repository source at %s: %v", root, err)
	}
	return root
}
