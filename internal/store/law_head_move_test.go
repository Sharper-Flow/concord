package store

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
// head move it answers when docs/ changed but is readable and the law is
// unchanged.
func TestLawContextReadAcrossHeadMove(t *testing.T) {
	t.Parallel()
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
	item, err := readLawContextItem(verified, s, workID)
	if err != nil || item.LawContext == nil || len(item.LawContext.Laws) != 1 || item.LawContext.Laws[0].Status != "accepted" {
		t.Fatalf("law context = %+v, %v", item.LawContext, err)
	}
}

// An interrupted or truncated Git call proves nothing about a docs tree, so the
// refusal keeps its general text. docs/ is deleted in the fixture, so a probe
// that did complete would name it. This lives as long as old-layout homes are
// read.
func TestLawListingFailureKeepsTextWhenInterrupted(t *testing.T) {
	for _, tc := range []struct {
		name string
		// stall is the shell pattern of the Git call that never returns.
		stall string
		// cancel ends the context when that call starts; otherwise the
		// context's deadline does.
		cancel bool
	}{
		{name: "listing cancelled", stall: `*" ls-tree "*subjects.json*`, cancel: true},
		{name: "listing timed out", stall: `*" ls-tree "*subjects.json*`},
		{name: "probe cancelled", stall: `*" -- docs/rules "`, cancel: true},
		{name: "probe timed out", stall: `*" -- docs/rules "`},
		{name: "config read timed out", stall: `*" config "*`},
		{name: "output over the cap"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, head := lawSnapshotFixture(t, map[string]string{
				knowledgeRegistryPath:       lawSnapshotRegistryJSON,
				".concord/law/specs/old.md": lawSnapshotTierLawContent("old-id", "Old law", ""),
				"docs/guide.md":             "guide",
			})
			oid := strings.TrimSpace(runKnowledgeGit(t, repo, "rev-parse", head+":docs"))
			if err := os.Remove(filepath.Join(repo, ".git", "objects", oid[:2], oid[2:])); err != nil {
				t.Fatal(err)
			}
			var err error
			if tc.stall == "" {
				err = lawListingFailure(t.Context(), repo, head, lawSnapshotOp, "cannot inspect the committed Domain registry",
					errors.New("git command output exceeds the limit"))
			} else {
				started := stallGit(t, tc.stall)
				ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
				defer cancel()
				if tc.cancel {
					ctx, cancel = context.WithCancel(t.Context())
					defer cancel()
					go func() {
						for ctx.Err() == nil {
							if _, statErr := os.Stat(started); statErr == nil {
								cancel()
							}
							time.Sleep(10 * time.Millisecond)
						}
					}()
				}
				_, err = selectLawLayout(ctx, repo, head)
				if _, statErr := os.Stat(started); statErr != nil {
					t.Fatalf("the stalled call never ran: %v", statErr)
				}
			}
			var failure *Failure
			if !errors.As(err, &failure) || failure.Detail != "cannot inspect the committed Domain registry" || failure.RecoveryAction != "confirm the git home and commit are reachable" {
				t.Fatalf("refusal = %v", err)
			}
		})
	}
}

// stallGit puts a git shim on PATH that never returns from a call whose
// arguments match pattern. It returns the file that call creates.
func stallGit(t *testing.T, pattern string) string {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	started := filepath.Join(bin, "started")
	shim := "#!/bin/sh\ncase \" $* \" in\n" + pattern + ") : > '" + started + "'; exec sleep 60 ;;\nesac\nexec '" + git + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(shim), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return started
}
