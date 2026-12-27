package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestDocsRulesPackedSaveExperiment measures the present refusal at the
// workflow save boundary. The measurement starts after write admission and
// ends after settlement, so it excludes lock wait and includes rollback.
func TestDocsRulesPackedSaveExperiment(t *testing.T) {
	const workID = "docs-parity-experiment"
	s := openTemp(t)
	seedLawContextFixture(t, s, workID)
	seedWorkflowPlanFrontier(t, s, workID, WorkflowStepPlanChange, "plan")
	home := lawChangeFixtureHome(t, s)
	repo := home.RepoPath
	ctx, err := s.EstablishKnowledgeSourceSetProof(t.Context(), workID)
	if err != nil {
		t.Fatal(err)
	}
	actor := WorkflowActor{PrincipalRef: "principal:law-context", ClientRef: "client:law-context", AgentRef: "agent:law-context", SessionRef: "session:law-context", ActorClass: ActorAgent}
	payload := []byte(`{
		"spec_mandate":["spec:one"], "law_modifies":[], "legislative_subjects":[],
		"architecture_binding":{"home_domain_id":"root","affected_domain_ids":["root","product-root:product"],
		"domain_additions":[],"domain_modifies":[],"domain_relation_modifies":[],"law_additions":[],"verification_obligations":[]}
	}`)
	version := readWorkVersion(t, s, workID)
	preflight := WorkflowActionPreflightRequest{WorkID: workID, ExpectedVersion: version, ActionID: "approve_contract", Payload: payload, Actor: actor}
	request := WorkflowActionExecutionRequest{WorkID: workID, ExpectedVersion: version, ActionID: "approve_contract", Payload: payload, Actor: actor,
		AcceptedInputsDigest: "sha256:parity-test", IdempotencyIdentity: "parity", OperationID: "parity",
		PrincipalRef: actor.PrincipalRef, Tool: "concord_work_transition", IdempotencyKey: "parity", RequestID: "request:parity", ContractDigest: testManifestDigest,
		Now: time.Unix(9, 0).UTC()}
	base := strings.TrimSpace(runKnowledgeGit(t, repo, "rev-parse", "HEAD"))
	baseOID := strings.TrimSpace(runKnowledgeGit(t, repo, "rev-parse", base+":.concord"))
	blob := strings.TrimSpace(runKnowledgeGit(t, repo, "rev-parse", base+":"+workflowFixtureLawPaths["spec:one"]))
	stop := errors.New("experiment: roll back successful attempt")
	for _, tc := range []struct {
		name    string
		size    int
		packed  bool
		missing bool
	}{
		{"loose-small", 1024, false, false},
		{"loose-near-64KiB", 64*1024 - 32, false, false},
		{"loose-1MiB", 1024 * 1024, false, false},
		{"loose-5MiB", 5 * 1024 * 1024, false, false},
		{"packed-small", 1024, true, false},
		{"packed-near-64KiB", 64*1024 - 32, true, false},
		{"packed-1MiB", 1024 * 1024, true, false},
		{"packed-5MiB", 5 * 1024 * 1024, true, false},
		{"missing", 2304, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree, bytes := experimentDocsTree(t, repo, blob, tc.size)
			root := mktreeRaw(t, repo, "040000 tree "+baseOID+"\t.concord", "040000 tree "+tree+"\tdocs")
			current := strings.TrimSpace(runBlobFixtureGit(t, repo, "commit-tree", root, "-p", base, "-m", tc.name))
			runKnowledgeGit(t, repo, "update-ref", "refs/heads/main", current)
			if tc.packed {
				runKnowledgeGit(t, repo, "-c", "pack.window=0", "repack", "-a")
				if err := os.Remove(filepath.Join(repo, ".git", "objects", tree[:2], tree[2:])); err != nil {
					t.Fatal(err)
				}
			}
			if tc.missing {
				if err := os.Remove(filepath.Join(repo, ".git", "objects", tree[:2], tree[2:])); err != nil {
					t.Fatal(err)
				}
				if _, err := (lawFolderGitRunner{}).Run(ctx, repo, "cat-file", "tree", tree); err == nil {
					t.Fatal("Git could still read the missing tree")
				}
				median, worst := measureExperimentSave(t, s, func() context.Context { return ctx }, preflight, request, stop, false)
				if _, err := experimentRecheckBeforeSave(ctx, current); err == nil {
					t.Fatal("outside check admitted missing tree")
				}
				t.Logf("docs=%d bytes expected; missing by cat-file; present median=%v max=%v; outside check refused before write lock", bytes, median, worst)
				return
			}
			body := runKnowledgeGit(t, repo, "cat-file", "tree", tree)
			if len(body) != bytes {
				t.Fatalf("cat-file returned %d bytes, want %d", len(body), bytes)
			}
			admit := !tc.packed && bytes < 64*1024
			median, worst := measureExperimentSave(t, s, func() context.Context { return ctx }, preflight, request, stop, admit)
			recheckedMedian, recheckedWorst := measureExperimentSave(t, s, func() context.Context {
				checked, err := experimentRecheckBeforeSave(ctx, current)
				if err != nil {
					t.Fatal(err)
				}
				return checked
			}, preflight, request, stop, true)
			t.Logf("docs=%d bytes; present admitted=%v median=%v max=%v; prechecked admitted=true median=%v max=%v (20 warm samples each)",
				bytes, admit, median, worst, recheckedMedian, recheckedWorst)
		})
	}
	if got := readWorkVersion(t, s, workID); got != version {
		t.Fatalf("experiment changed work version to %d, want %d", got, version)
	}
}

func experimentDocsTree(t *testing.T, repo, blob string, size int) (string, int) {
	t.Helper()
	const nameBytes = 53
	entryBytes := len("100644 ") + nameBytes + 1 + len(blob)/2
	records := make([]string, size/entryBytes)
	for i := range records {
		name := fmt.Sprintf("%06d-%s", i, strings.Repeat("x", nameBytes-7))
		records[i] = "100644 blob " + blob + "\t" + name
	}
	return mktreeRaw(t, repo, records...), len(records) * entryBytes
}

func measureExperimentSave(t *testing.T, s *Store, proofContext func() context.Context, preflight WorkflowActionPreflightRequest, request WorkflowActionExecutionRequest, stop error, admit bool) (time.Duration, time.Duration) {
	t.Helper()
	var timings [20]time.Duration
	for i := -2; i < len(timings); i++ {
		var started time.Time
		ctx := proofContext()
		err := AuthorizeWorkflowActionAtBoundaryWithPreflightTx(ctx, s, preflight,
			func(*Transaction) (bool, error) {
				started = time.Now()
				return false, nil
			},
			nil,
			func(tx *Transaction) error {
				if _, err := ApplyWorkflowActionTx(ctx, tx, request); err != nil {
					return err
				}
				return stop
			})
		elapsed := time.Since(started)
		if started.IsZero() {
			t.Fatalf("did not reach save: %v", err)
		}
		if admit && !errors.Is(err, stop) {
			t.Fatalf("expected action to reach post-write rollback: %v", err)
		}
		if !admit && (err == nil || !strings.Contains(err.Error(), "cannot be re-validated inside the transaction")) {
			t.Fatalf("expected transaction revalidation refusal: %v", err)
		}
		if i >= 0 {
			timings[i] = elapsed
		}
	}
	slices.Sort(timings[:])
	return (timings[9] + timings[10]) / 2, timings[19]
}

// experimentRecheckBeforeSave models O3 for a fixed fixture head. It
// compares each source with the original before updating the proof token.
func experimentRecheckBeforeSave(ctx context.Context, current string) (context.Context, error) {
	proof := knowledgeSourceSetProofFrom(ctx)
	refreshed := *proof
	refreshed.revisions = make(map[string]knowledgeSourceVerifiedRevision, len(proof.revisions))
	for _, source := range proof.sources {
		key := knowledgeSourceProofKey(source)
		old := proof.revisions[key]
		head, err := resolveCurrentLawHead(ctx, source)
		if err != nil || head != current {
			return ctx, fmt.Errorf("fixture head changed before recheck: %s, %v", head, err)
		}
		currentRevision, err := experimentalLegacyEntries(ctx, source.RepoPath, head)
		if err != nil || !old.sameLawContent(currentRevision) {
			return ctx, fmt.Errorf("outside recheck failed: original %+v current %+v error %v", old, currentRevision, err)
		}
		refreshed.revisions[key] = currentRevision
	}
	return withKnowledgeSourceSetProof(ctx, &refreshed), nil
}

// Do not pass "docs" and its descendant in the same ls-tree call: that
// combination enumerates the directory when descending to the marker.
func experimentalLegacyEntries(ctx context.Context, repo, current string) (knowledgeSourceVerifiedRevision, error) {
	revision := knowledgeSourceVerifiedRevision{head: current}
	runner := lawFolderGitRunner{}
	legacyRoot := strings.TrimSuffix(lawFolderRoot, "/")
	raw, err := runner.Run(ctx, repo, "ls-tree", "-t", "-z", current, "--", legacyRoot, knowledgeRegistryPath, docsRuleRegistryPath)
	if err != nil {
		return revision, err
	}
	entries, err := parseTreeEntries(raw)
	if err != nil {
		return revision, err
	}
	for _, entry := range entries {
		switch entry.path {
		case legacyRoot:
			revision.lawTreeOID = lawContentEntryIdentity(entry)
		case knowledgeRegistryPath:
			revision.registryOID = lawContentEntryIdentity(entry)
		case "docs":
			revision.docsRootOID = lawContentEntryIdentity(entry)
		case docsRuleRegistryPath:
			revision.hasRuleRegistry = true
		}
	}
	return revision, nil
}

// TestDocsRulesPackedAfterRevert shows that ordinary GC followed by three
// ordinary commits can leave only docs packed in the current proof walk.
func TestDocsRulesPackedAfterRevert(t *testing.T) {
	repo := initKnowledgeRepo(t)
	writeKnowledgeFile(t, repo, "docs/guide.md", "original docs")
	commitKnowledgeRepo(t, repo, "original docs")
	runKnowledgeGit(t, repo, "gc")

	writeKnowledgeFile(t, repo, knowledgeRegistryPath, lawSnapshotRegistryJSON)
	writeKnowledgeFile(t, repo, ".concord/law/specs/old.md", lawSnapshotTierLawContent("old-id", "Old law", ""))
	commitKnowledgeRepo(t, repo, "start the legacy law home after GC")
	writeKnowledgeFile(t, repo, "docs/guide.md", "changed docs")
	verifiedHead := commitKnowledgeRepo(t, repo, "edit docs")
	verified, err := lawSourceOIDs(t.Context(), repo, verifiedHead, legacyLawLayout)
	if err != nil {
		t.Fatal(err)
	}
	runKnowledgeGit(t, repo, "revert", "--no-edit", "HEAD")
	for _, suffix := range []string{"", "^{tree}", ":.concord", ":.concord/docs", ":.concord/docs/knowledge"} {
		oid := strings.TrimSpace(runKnowledgeGit(t, repo, "rev-parse", "HEAD"+suffix))
		if _, err := os.Stat(filepath.Join(repo, ".git", "objects", oid[:2], oid[2:])); err != nil {
			t.Fatalf("proof object %q not loose after revert: %v", suffix, err)
		}
	}
	docs := strings.TrimSpace(runKnowledgeGit(t, repo, "rev-parse", "HEAD:docs"))
	if _, err := os.Stat(filepath.Join(repo, ".git", "objects", docs[:2], docs[2:])); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("reused docs object should not be loose: %v", err)
	}
	if _, err := (lawFolderGitRunner{}).Run(t.Context(), repo, "cat-file", "tree", docs); err != nil {
		t.Fatalf("Git cannot read reused docs tree: %v", err)
	}
	_, err = resolveLawSourceOIDsCheap(repo, "refs/remotes/origin/main", legacyLawLayout, verified)
	if err == nil || !strings.Contains(err.Error(), "not available as a loose object") {
		t.Fatalf("current cheap walk should refuse reused packed docs: %v", err)
	}
}
