package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Shared committed-fixture helpers for workflow law tests write the law folder
// and independent Domain registry read by the pre-transaction proof
// (law-folder-authority.md, Committed reads).

// workflowFixtureLawPaths maps the fixture law IDs a workflow home commits to
// their committed law-folder paths.
var workflowFixtureLawPaths = map[string]string{
	"spec:one":  ".concord/law/specs/spec-one-fixture.md",
	"const:one": ".concord/law/constitution/const-one-fixture.md",
	"spec:pre":  ".concord/law/specs/spec-pre-fixture.md",
	"law:new":   ".concord/law/specs/law-new-fixture.md",
	"spec:two":  ".concord/law/specs/spec-two-fixture.md",
}

// workflowArchitectureFixtureRegistry is the committed Domain registry the
// architecture-binding fixtures read: the Product root plus the root/child
// Domains and the canonical child depends_on root relation their binding
// tuples name, governed by the committed spec:one fixture law.
const workflowArchitectureFixtureRegistry = `{"schema_version":"1.0","product_key":"product","root_domain_id":"product-root:product","domains":[{"domain_id":"product-root:product","name":"Product","purpose":"Governs the synthetic fixture Product.","status":"current","architecture_relations":[]},{"domain_id":"root","name":"Root","purpose":"Fixture root child Domain.","status":"current","parent_domain_id":"product-root:product","architecture_relations":[]},{"domain_id":"child","name":"Child","purpose":"Fixture child Domain.","status":"current","parent_domain_id":"product-root:product","architecture_relations":[{"kind":"depends_on","target_domain_id":"root","governing_law_ids":["spec:one"]}]},{"domain_id":"child-alpha","name":"Affected child","purpose":"The approved affected child.","status":"current","parent_domain_id":"product-root:product","architecture_relations":[]}]}` + "\n"

// commitWorkflowFixtureRegistry re-commits one registry revision into the
// fixture home. A registry read changes when the committed registry changes.
func commitWorkflowFixtureRegistry(t *testing.T, home KnowledgeHome, registryJSON string) {
	t.Helper()
	writeKnowledgeFile(t, home.RepoPath, knowledgeRegistryPath, registryJSON)
	commitKnowledgeRepo(t, home.RepoPath, "fixture registry revision")
}

// commitFixtureLawFile commits one law file into the home under the fixture
// path of its ID. The law exists when its file is on the default branch.
func commitFixtureLawFile(t *testing.T, home KnowledgeHome, lawID, content string) {
	t.Helper()
	path, ok := workflowFixtureLawPaths[lawID]
	if !ok {
		t.Fatalf("fixture law %s has no committed path in the workflow home", lawID)
	}
	writeKnowledgeFile(t, home.RepoPath, path, content)
	commitKnowledgeRepo(t, home.RepoPath, "commit fixture law "+lawID)
}

// workflowFixtureDecisionsLawPath is the committed decisions-tier path of one
// fixture law ID, derived the same way writeFixtureTierLawSource derives
// paths, so a test can pin the bytes it committed through
// commitWorkflowFixtureLaw without extending workflowFixtureLawPaths.
func workflowFixtureDecisionsLawPath(lawID string) string {
	return ".concord/law/decisions/" + strings.ReplaceAll(strings.ReplaceAll(lawID, ":", "-"), "/", "-") + "-fixture.md"
}

// commitWorkflowFixtureLaw commits one decisions-tier fixture law with
// caller-authored front matter and body. Its revision, tier, and Domain homes
// come from the committed file.
func commitWorkflowFixtureLaw(t *testing.T, home KnowledgeHome, lawID, content string) {
	t.Helper()
	writeKnowledgeFile(t, home.RepoPath, workflowFixtureDecisionsLawPath(lawID), content)
	commitKnowledgeRepo(t, home.RepoPath, "commit fixture law "+lawID)
}

// removeCommittedFixtureLaw retires the fixture law spec:one by deleting its
// file and committing, the ordinary pull-request route a law retires through.
func removeCommittedFixtureLaw(t *testing.T, home KnowledgeHome) {
	t.Helper()
	const lawID = "spec:one"
	path, ok := workflowFixtureLawPaths[lawID]
	if !ok {
		t.Fatalf("fixture law %s has no committed path in the workflow home", lawID)
	}
	if err := os.Remove(filepath.Join(home.RepoPath, filepath.FromSlash(path))); err != nil {
		t.Fatal(err)
	}
	commitKnowledgeRepo(t, home.RepoPath, "retire fixture law "+lawID)
}

// fixtureLawFolderLawWithCriteria renders one fixture spec whose front matter
// carries authored criterion bindings, the committed form the law context
// resolves this work's chaining from. Like fixtureLawFolderLaw it homes at
// the root child Domain and states no product-wide rationale.
func fixtureLawFolderLawWithCriteria(id, bindings string) string {
	return "---\n" +
		`{"id":"` + id + `","title":"Fixture folder law ` + id + `","authority":{"tier":"derived"},"home_domain_id":"root","applies_to_domain_ids":[],"criterion_bindings":` + bindings + `}` + "\n" +
		"---\n\nSynthetic fixture law body.\n"
}
