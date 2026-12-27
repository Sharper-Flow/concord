package store

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// commitTreeFixture moves main to a commit of the current root with docs/
// replaced by the given mktree record, or removed when it is empty.
func commitTreeFixture(t *testing.T, repo, docs string) string {
	t.Helper()
	var root []string
	for _, line := range strings.Split(strings.TrimSpace(runKnowledgeGit(t, repo, "ls-tree", "HEAD")), "\n") {
		if !strings.HasSuffix(line, "\tdocs") {
			root = append(root, line)
		}
	}
	if docs != "" {
		root = append(root, docs)
	}
	commit := strings.TrimSpace(runBlobFixtureGit(t, repo, "commit-tree", mktreeRaw(t, repo, root...), "-p", "HEAD", "-m", "docs shape"))
	runKnowledgeGit(t, repo, "update-ref", "refs/heads/main", commit)
	return commit
}

// A valid old-layout home verifies however large its unrelated docs/ is.
func TestLawVerificationIgnoresDocsListingSize(t *testing.T) {
	t.Parallel()
	repo, head := lawSnapshotFixture(t, map[string]string{
		knowledgeRegistryPath:       lawSnapshotRegistryJSON,
		".concord/law/specs/old.md": lawSnapshotTierLawContent("old-id", "Old law", ""),
	})
	blob := strings.TrimSpace(runKnowledgeGit(t, repo, "rev-parse", head+":.concord/law/specs/old.md"))
	entries := make([]string, 20000)
	for i := range entries {
		entries[i] = fmt.Sprintf("100644 blob %s\t%06d-%s.md", blob, i, strings.Repeat("g", 200))
	}
	commit := commitTreeFixture(t, repo, "040000 tree "+mktreeRaw(t, repo, entries...)+"\tdocs")
	if size := len(runKnowledgeGit(t, repo, "ls-tree", "-z", commit, "--", "docs/")); size <= maxGitOutput {
		t.Fatalf("docs/ listing is %d bytes, want over the %d-byte output cap", size, maxGitOutput)
	}
	home := KnowledgeHome{HomeProjectID: "project", HomeLocatorID: "locator", RepoPath: repo, HeadRef: "refs/remotes/origin/main"}
	snapshot, _, err := openTemp(t).verifyLawSourceSnapshot(t.Context(), home)
	if err != nil || snapshot.CommitOID() != commit {
		t.Fatalf("verify old-layout home with a large docs/: %v", err)
	}
}

// The subprocess identity and the in-transaction walk name the same root docs
// tree and the same law content for every shape docs/ can take.
func TestLawIdentityAgreesAcrossDocsShapes(t *testing.T) {
	t.Parallel()
	for _, shape := range []string{"absent", "without rules", "rules without marker", "file", "symlink", "submodule", "docs layout"} {
		t.Run(shape, func(t *testing.T) {
			files := map[string]string{
				knowledgeRegistryPath:       lawSnapshotRegistryJSON,
				".concord/law/specs/old.md": lawSnapshotTierLawContent("old-id", "Old law", ""),
			}
			layout := legacyLawLayout
			switch shape {
			case "without rules":
				files["docs/guide.md"] = "guide"
			case "rules without marker":
				files["docs/rules/foreign.yaml"] = "foreign"
			case "docs layout":
				layout = docsRuleLayout
				files = map[string]string{testSubjects: lawSnapshotRegistryJSON, testRule: ruleFixtureText(agentHeader)}
			}
			repo, head := lawSnapshotFixture(t, files)
			switch shape {
			case "file", "symlink":
				blob := strings.TrimSpace(runKnowledgeGit(t, repo, "rev-parse", head+":"+knowledgeRegistryPath))
				mode := map[string]string{"file": "100644", "symlink": "120000"}[shape]
				head = commitTreeFixture(t, repo, mode+" blob "+blob+"\tdocs")
			case "submodule":
				head = commitTreeFixture(t, repo, "160000 commit "+head+"\tdocs")
			}
			slow, err := lawSourceOIDs(context.Background(), repo, head, layout)
			if err != nil {
				t.Fatal(err)
			}
			// A stale docs identity makes the walk read docs rather than skip it.
			stale := slow
			stale.docsRootOID = "stale"
			walked, err := resolveLawSourceOIDsCheap(repo, "refs/remotes/origin/main", layout, stale)
			if err != nil {
				t.Fatal(err)
			}
			if walked.docsRootOID != slow.docsRootOID || !slow.sameLawContent(walked) {
				t.Fatalf("walk %+v disagrees with subprocess identity %+v", walked, slow)
			}
			hasTree := shape == "without rules" || shape == "rules without marker" || shape == "docs layout"
			if strings.HasPrefix(slow.docsRootOID, "tree:") != hasTree {
				t.Fatalf("docs identity = %q, want a tree identity only for a docs/ directory", slow.docsRootOID)
			}
		})
	}
}

// A law-context read revalidates its verified law like a save does: across a
// head move it answers from an unchanged readable docs/ change and refuses when
// docs/ cannot be read, and a fresh read then answers.
func TestLawContextReadAcrossHeadMove(t *testing.T) {
	t.Parallel()
	for _, packed := range []bool{false, true} {
		t.Run(fmt.Sprintf("packed_%v", packed), func(t *testing.T) {
			s := openTemp(t)
			const workID = "law-context-head-move"
			seedLawContextFixture(t, s, workID)
			binding := WorkflowArchitectureBinding{HomeDomainID: "root", AffectedDomainIDs: []string{"root"}, DomainAdditions: []string{}, DomainModifies: []string{}, DomainRelationModifies: []WorkflowDomainRelationModification{}, LawAdditions: []WorkflowLawAddition{}, VerificationObligations: []WorkflowVerificationObligation{}}
			approveLawContextContract(t, s, workID, []string{"spec:one"}, []string{}, binding)
			repo := workflowLawFixtureRepo(t, s)
			writeKnowledgeFile(t, repo, "docs/guide.md", "guide")
			commitKnowledgeRepo(t, repo, "add docs")
			verified, err := s.PrepareWorkLawProof(t.Context(), workID)
			if err != nil {
				t.Fatal(err)
			}
			writeKnowledgeFile(t, repo, "docs/guide.md", "changed")
			commitKnowledgeRepo(t, repo, "change docs")
			if packed {
				packFixtureDocsTree(t, repo)
			}
			item, err := readLawContextItem(verified, s, workID)
			if packed {
				requireFailureKind(t, err, KindInvalidOperation, "read across an unreadable docs change")
				if !strings.Contains(err.Error(), "cannot be re-validated inside the transaction") {
					t.Fatalf("read refusal: %v", err)
				}
				item, err = readLawContextItem(t.Context(), s, workID)
			}
			if err != nil || item.LawContext == nil || len(item.LawContext.Laws) != 1 || item.LawContext.Laws[0].Status != "accepted" {
				t.Fatalf("law context = %+v, %v", item.LawContext, err)
			}
		})
	}
}
