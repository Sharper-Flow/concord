package store

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const testSubjects = "docs/rules/subjects.json"
const testRule = "docs/rules/product:reviews/check.md"
const agentHeader = `{"id":"r-abc123","title":"Review the changes","kind":"current","change-by":"agent"}`

func TestWorkingRuleLayoutIgnoresNonDirectoryParents(t *testing.T) {
	t.Parallel()
	for _, parent := range []string{"docs", "docs/rules"} {
		for _, symlink := range []bool{false, true} {
			kind := "file"
			if symlink {
				kind = "symlink"
			}
			t.Run(parent+"/"+kind, func(t *testing.T) {
				repo := t.TempDir()
				name := filepath.Join(repo, parent)
				if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
					t.Fatal(err)
				}
				if symlink {
					target := filepath.Join(repo, "ordinary")
					marker := filepath.Join(target, strings.TrimPrefix(testSubjects, parent+"/"))
					if err := os.MkdirAll(filepath.Dir(marker), 0755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(marker, []byte(lawSnapshotRegistryJSON), 0644); err != nil {
						t.Fatal(err)
					}
					relative, err := filepath.Rel(filepath.Dir(name), target)
					if err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(relative, name); err != nil {
						t.Fatal(err)
					}
				} else if err := os.WriteFile(name, []byte("ordinary file"), 0644); err != nil {
					t.Fatal(err)
				}
				registry, sources, err := RuleLayout(t.Context(), repo, "")
				if registry != nil || sources != nil || err != nil {
					t.Fatalf("expected old layout, got registry=%v sources=%v err=%v", registry, sources, err)
				}
			})
		}
	}
}

func ruleFixtureText(header string) string {
	return "---\n" + header + "\n---\n\nSynthetic rule body.\n"
}

func TestDocsRulesSnapshot(t *testing.T) {
	t.Parallel()
	registry := strings.Replace(lawSnapshotRegistryJSON, `"architecture_relations":[]}]`, `"architecture_relations":[{"kind":"depends_on","target_domain_id":"product-root:product","governing_law_ids":["r-abc123"]}]}]`, 1)
	content := ruleFixtureText(strings.TrimSuffix(agentHeader, "}") + `,"also-binds":["product-root:product"]}`)
	rootPath := "docs/rules/whole-product/scope.md"
	repo, commit := lawSnapshotFixture(t, map[string]string{
		testSubjects: registry, testRule: content,
		rootPath:               ruleFixtureText(`{"id":"r-abc124","title":"Preserve ownership","kind":"lasting","change-by":"operator"}`),
		"docs/rules/README.md": "not rule metadata", "docs/rules/product:reviews/README.md": "not rule metadata",
	})
	snapshot := lawSnapshotMustLoad(t, repo, commit)
	if got := snapshot.LawIDs(); !slices.Equal(got, []string{"r-abc123", "r-abc124"}) {
		t.Fatalf("rule IDs = %v", got)
	}
	rule, _ := snapshot.Law("r-abc123")
	if rule.Kind != "rule" || rule.Status != "accepted" || rule.Authority.Tier != "derived" ||
		rule.Path != testRule || rule.HomeDomainID != "product:reviews" || !slices.Equal(rule.AppliesToDomainIDs, []string{"product-root:product"}) ||
		rule.SHA256 != fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(content))) {
		t.Fatalf("agent rule = %+v", rule)
	}
	rootRule, _ := snapshot.Law("r-abc124")
	if rootRule.HomeDomainID != "product-root:product" || rootRule.Authority.Tier != "operator" || rootRule.Path != rootPath {
		t.Fatalf("whole-product rule = %+v", rootRule)
	}
}

func TestDocsRulesRefuseMixedLayout(t *testing.T) {
	t.Parallel()
	for _, oldPath := range []string{".concord/law", ".concord/law/specs/old.md", ".concord/docs/knowledge/domain-registry.json"} {
		t.Run(oldPath, func(t *testing.T) {
			repo, commit := lawSnapshotFixture(t, map[string]string{testSubjects: lawSnapshotRegistryJSON, oldPath: lawSnapshotRegistryJSON})
			_, err := loadLawFolderSnapshot(t.Context(), repo, commit)
			if err == nil || !strings.Contains(err.Error(), testSubjects) || !strings.Contains(err.Error(), strings.TrimSuffix(oldPath, "/specs/old.md")) {
				t.Fatalf("mixed layout does not name both paths: %v", err)
			}
		})
	}
}

func TestDocsRulesRefuseMalformedHeader(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, content string }{
		{"no delimiter", agentHeader}, {"unclosed", "---\n" + agentHeader},
		{"null", ruleFixtureText("null")}, {"array", ruleFixtureText("[]")}, {"malformed JSON", ruleFixtureText("{")},
		{"duplicate", ruleFixtureText(strings.TrimSuffix(agentHeader, "}") + `,"id":"r-abc123"}`)},
		{"unknown", ruleFixtureText(strings.TrimSuffix(agentHeader, "}") + `,"authority":{"tier":"operator"}` + "}")},
		{"case variant", ruleFixtureText(strings.Replace(agentHeader, `"id"`, `"ID"`, 1))},
		{"missing id", ruleFixtureText(strings.Replace(agentHeader, `"id":"r-abc123",`, "", 1))},
		{"missing title", ruleFixtureText(strings.Replace(agentHeader, `"title":"Review the changes",`, "", 1))},
		{"missing kind", ruleFixtureText(strings.Replace(agentHeader, `"kind":"current",`, "", 1))},
		{"missing change-by", ruleFixtureText(strings.Replace(agentHeader, `,"change-by":"agent"`, "", 1))},
		{"bad id", ruleFixtureText(strings.Replace(agentHeader, "r-abc123", "r-ABC123", 1))},
		{"unclean title", ruleFixtureText(strings.Replace(agentHeader, "Review the changes", " Review the changes", 1))},
		{"long title", ruleFixtureText(strings.Replace(agentHeader, "Review the changes", strings.Repeat("a", 257), 1))},
		{"unknown kind", ruleFixtureText(strings.Replace(agentHeader, "current", "derived", 1))},
		{"unknown change-by", ruleFixtureText(strings.Replace(agentHeader, "agent", "legislated", 1))},
		{"lasting agent", ruleFixtureText(strings.Replace(agentHeader, "current", "lasting", 1))},
		{"null also-binds", ruleFixtureText(strings.TrimSuffix(agentHeader, "}") + `,"also-binds":null}`)},
		{"wrong also-binds type", ruleFixtureText(strings.TrimSuffix(agentHeader, "}") + `,"also-binds":"product-root:product"}`)},
		{"duplicate also-binds", ruleFixtureText(strings.TrimSuffix(agentHeader, "}") + `,"also-binds":["product-root:product","product-root:product"]}`)},
		{"also-binds home", ruleFixtureText(strings.TrimSuffix(agentHeader, "}") + `,"also-binds":["product:reviews"]}`)},
		{"also-binds missing Domain", ruleFixtureText(strings.TrimSuffix(agentHeader, "}") + `,"also-binds":["unknown"]}`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, commit := lawSnapshotFixture(t, map[string]string{testSubjects: lawSnapshotRegistryJSON, testRule: tc.content})
			_, err := loadLawFolderSnapshot(t.Context(), repo, commit)
			var failure *Failure
			if !failureAs(err, &failure) || failure.Kind != KindInvalidNoteProof || !strings.Contains(failure.Detail, testRule) || failure.RecoveryAction == "" {
				t.Fatalf("malformed rule did not name its path and fix: %v", err)
			}
		})
	}
}

func TestDocsRulesRefuseInvalidPlacement(t *testing.T) {
	t.Parallel()
	for _, path := range []string{
		"docs/rules/outside.md", "docs/rules/product:reviews/file.txt", "docs/rules/product:reviews/deeper/file.md",
		"docs/rules/unknown/README.md", "docs/rules/unknown/file.md", "docs/rules/product-root:product/file.md",
	} {
		t.Run(path, func(t *testing.T) {
			repo, commit := lawSnapshotFixture(t, map[string]string{testSubjects: lawSnapshotRegistryJSON, path: ruleFixtureText(agentHeader)})
			_, err := loadLawFolderSnapshot(t.Context(), repo, commit)
			if err == nil || !strings.Contains(err.Error(), path) {
				t.Fatalf("invalid placement did not name %s: %v", path, err)
			}
		})
	}
	t.Run("reserved Domain", func(t *testing.T) {
		registry := strings.Replace(lawSnapshotRegistryJSON, "product:reviews", "whole-product", 1)
		repo, commit := lawSnapshotFixture(t, map[string]string{testSubjects: registry})
		_, err := loadLawFolderSnapshot(t.Context(), repo, commit)
		if err == nil || !strings.Contains(err.Error(), "whole-product") {
			t.Fatalf("reserved Domain not refused: %v", err)
		}
	})
	t.Run("rule symlink", func(t *testing.T) {
		repo, _ := lawSnapshotFixture(t, map[string]string{testSubjects: lawSnapshotRegistryJSON, testRule: ruleFixtureText(agentHeader)})
		path := "docs/rules/product:reviews/alias.md"
		if err := os.Symlink("check.md", filepath.Join(repo, path)); err != nil {
			t.Fatal(err)
		}
		_, err := loadLawFolderSnapshot(t.Context(), repo, commitKnowledgeRepo(t, repo, "rule alias"))
		if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("rule symlink not refused by path: %v", err)
		}
	})
}

func TestDocsRulesRefuseAmbiguousTreePaths(t *testing.T) {
	t.Parallel()
	const name = "check.md"
	const domain = "product:reviews"
	repo, head := lawSnapshotFixture(t, map[string]string{
		testSubjects: lawSnapshotRegistryJSON, testRule: ruleFixtureText(agentHeader),
	})
	blob := func(path, name string) string {
		oid := strings.TrimSpace(runBlobFixtureGit(t, repo, "rev-parse", head+":"+path))
		return "100644 blob " + oid + "\t" + name
	}
	dir := func(name string, records ...string) string {
		return "040000 tree " + mktreeRaw(t, repo, records...) + "\t" + name
	}
	empty := strings.TrimSpace(runBlobFixtureGit(t, repo, "mktree"))
	emptyDir := func(name string) string { return "040000 tree " + empty + "\t" + name }
	rule := blob(testRule, name)
	for _, tc := range []struct {
		name, path, reason string
		entries            []string
	}{
		{"repeated rule", testRule, "ambiguous", []string{dir(domain, rule, rule)}},
		{"rule also a directory", testRule, "ambiguous", []string{dir(domain, rule, emptyDir(name))}},
		{"unknown empty Domain", "docs/rules/unknown", "placement", []string{emptyDir("unknown")}},
		{"nested empty directory", testRule, "placement", []string{dir(domain, emptyDir(name))}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entries := append([]string{blob(testSubjects, "subjects.json")}, tc.entries...)
			root := mktreeRaw(t, repo, dir("docs", dir("rules", entries...)))
			commit := strings.TrimSpace(runBlobFixtureGit(t, repo, "commit-tree", root, "-m", "malformed tree"))
			_, err := loadLawFolderSnapshot(t.Context(), repo, commit)
			requireFailureKind(t, err, KindInvalidNoteProof, "malformed rules tree")
			if !strings.Contains(err.Error(), tc.path) || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("invalid tree did not name %s and %s: %v", tc.path, tc.reason, err)
			}
		})
	}
}
func TestDocsRulesIgnoreForeignDirectory(t *testing.T) {
	t.Parallel()
	repo, commit := lawSnapshotFixture(t, map[string]string{
		knowledgeRegistryPath: lawSnapshotRegistryJSON, ".concord/law/specs/old.md": lawSnapshotTierLawContent("old-id", "Old law", ""),
		"docs/rules/foreign.yaml": "not Concord law",
	})
	snapshot := lawSnapshotMustLoad(t, repo, commit)
	if got := snapshot.LawIDs(); !slices.Equal(got, []string{"old-id"}) {
		t.Fatalf("unrelated docs changed old law: %v", got)
	}
}

func manyDocsRules(count int) map[string]string {
	files := map[string]string{testSubjects: lawSnapshotRegistryJSON}
	for i := range count {
		id := fmt.Sprintf("r-%06d", i)
		files["docs/rules/product:reviews/"+id+".md"] = ruleFixtureText(strings.Replace(agentHeader, "r-abc123", id, 1))
	}
	return files
}

func TestDocsRulesRepositorySize(t *testing.T) {
	t.Parallel()
	t.Run("1500", func(t *testing.T) {
		repo, commit := lawSnapshotFixture(t, manyDocsRules(1500))
		if got := len(lawSnapshotMustLoad(t, repo, commit).LawIDs()); got != 1500 {
			t.Fatalf("loaded %d rules, want 1500", got)
		}
	})
}

func TestLawFolderPlacementLimitsByLayout(t *testing.T) {
	t.Parallel()
	registry := KnowledgeDomainRegistry{
		RootDomainID: "product-root:product",
		Domains:      []KnowledgeDomain{{DomainID: "product:reviews"}},
	}
	for _, tc := range []struct {
		name, folder, detail string
		layout               lawLayout
		limit                int
	}{
		{"legacy", ".concord/law/specs/", "committed law folder exceeds the bounded file count", legacyLawLayout, 1000},
		{"docs", "docs/rules/product:reviews/", "docs/rules/: committed law folder exceeds the bounded file count", docsRuleLayout, 3000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entries := make([]treeEntry, tc.limit+1)
			for i := range entries {
				entries[i] = treeEntry{mode: "100644", kind: "blob", path: fmt.Sprintf("%s%04d.md", tc.folder, i)}
			}
			placements, err := placeLawTree(entries[:tc.limit], tc.layout, &registry)
			if err != nil || len(placements) != tc.limit {
				t.Fatalf("at limit: placed %d of %d, error %v", len(placements), tc.limit, err)
			}
			_, err = placeLawTree(entries, tc.layout, &registry)
			var failure *Failure
			if !failureAs(err, &failure) || failure.Kind != KindLawFolderIncomplete || failure.Detail != tc.detail ||
				!failure.RetrySafe || failure.RecoveryAction != "retire superseded law so the folder stays bounded" {
				t.Fatalf("over limit %d: refusal = %v, want %q and original recovery", tc.limit, err, tc.detail)
			}
		})
	}
}

func TestDocsRulesHeadMove(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, from, change string
		moved              bool
	}{
		{"old foreign rules, unrelated docs change", "old-with-foreign-rules", "foreign", false},
		{"old foreign rules edited", "old-with-foreign-rules", "foreign-rule-edit", false},
		{"old to docs", "old", "switch", true},
		{"empty to docs", "empty", "switch", true},
		{"docs to old", "docs", "switch", true},
		{"docs gains old law", "docs", "legacy", true},
		{"docs gains old registry", "docs", "legacy-registry", true},
		{"docs unrelated change", "docs", "foreign", false},
		{"docs rule edited", "docs", "rule-edit", true},
		{"docs subjects edited", "docs", "subjects-edit", true},
		{"old unchanged packed docs", "old", "packed-docs", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{"docs/guides/external.md": "unrelated"}
			switch tc.from {
			case "old", "old-with-foreign-rules":
				if tc.from == "old-with-foreign-rules" {
					files["docs/rules/foreign.yaml"] = "unrelated rule"
				}
				files[knowledgeRegistryPath] = lawSnapshotRegistryJSON
				files[".concord/law/specs/old.md"] = lawSnapshotTierLawContent("old-id", "Old law", "")
			case "docs":
				files[testSubjects] = lawSnapshotRegistryJSON
				files[testRule] = ruleFixtureText(agentHeader)
			}
			repo, head := lawSnapshotFixture(t, files)
			home := KnowledgeHome{HomeProjectID: "project", HomeLocatorID: "locator", RepoPath: repo, HeadRef: "refs/remotes/origin/main"}
			s := openTemp(t)
			snapshot, verified, err := s.verifyLawSourceSnapshot(t.Context(), home)
			if err != nil || snapshot.CommitOID() != head {
				t.Fatalf("verify initial %s commit: %v", tc.from, err)
			}
			proof := &knowledgeSourceSetProof{
				snapshots: map[string]*lawFolderSnapshot{knowledgeSourceProofKey(home): snapshot},
				revisions: map[string]knowledgeSourceVerifiedRevision{knowledgeSourceProofKey(home): verified},
			}
			switch tc.change {
			case "switch":
				if tc.from == "docs" {
					runKnowledgeGit(t, repo, "rm", "-r", "docs/rules")
					writeKnowledgeFile(t, repo, knowledgeRegistryPath, lawSnapshotRegistryJSON)
				} else {
					if tc.from == "old" {
						runKnowledgeGit(t, repo, "rm", "-r", ".concord")
					}
					writeKnowledgeFile(t, repo, testSubjects, lawSnapshotRegistryJSON)
				}
			case "legacy":
				writeKnowledgeFile(t, repo, ".concord/law/specs/old.md", lawSnapshotTierLawContent("old-id", "Old law", ""))
			case "legacy-registry":
				writeKnowledgeFile(t, repo, knowledgeRegistryPath, lawSnapshotRegistryJSON)
			case "foreign":
				writeKnowledgeFile(t, repo, "docs/guides/external.md", "changed")
			case "foreign-rule-edit":
				writeKnowledgeFile(t, repo, "docs/rules/foreign.yaml", "changed foreign rule")
			case "rule-edit":
				writeKnowledgeFile(t, repo, testRule, ruleFixtureText(agentHeader)+"Changed rule.\n")
			case "subjects-edit":
				writeKnowledgeFile(t, repo, testSubjects, lawSnapshotRegistryExtendedJSON)
			case "packed-docs":
				packFixtureDocsTree(t, repo)
				writeKnowledgeFile(t, repo, "unrelated.txt", "changed")
			}
			current := commitKnowledgeRepo(t, repo, "advance fixture head")
			checked, err := lawSourceOIDs(t.Context(), repo, head, snapshot.layout)
			if err != nil || !verified.sameLawContent(checked) || checked.docsRootOID == "" {
				t.Fatalf("slow identity at fixture head: %+v, %v; verified %+v", checked, err, verified)
			}
			err = proof.revalidateSource(home, "test")
			switch {
			case tc.moved:
				requireFailureKind(t, err, KindInvalidOperation, "stale layout proof")
				if !strings.Contains(err.Error(), "moved its committed law content") {
					t.Fatalf("layout move refusal: %v", err)
				}
			case err != nil:
				t.Fatalf("unchanged law content refused: %v (verified %+v)", err, verified)
			}
			checked, err = lawSourceOIDs(t.Context(), repo, current, snapshot.layout)
			if err != nil {
				t.Fatal(err)
			}
			if verified.sameLawContent(checked) == tc.moved {
				t.Fatalf("subprocess identity disagrees with expected movement %v: old %+v, current %+v", tc.moved, verified, checked)
			}
		})
	}
}

// Pack the docs tree without removing any other loose object needed by the proof.
func packFixtureDocsTree(t *testing.T, repo string) {
	t.Helper()
	oid := strings.TrimSpace(runKnowledgeGit(t, repo, "rev-parse", "HEAD:docs"))
	runKnowledgeGit(t, repo, "repack", "-a")
	if err := os.Remove(filepath.Join(repo, ".git", "objects", oid[:2], oid[2:])); err != nil {
		t.Fatal(err)
	}
}

func switchFixtureToDocsRules(t *testing.T, repo string, headers ...string) {
	t.Helper()
	runKnowledgeGit(t, repo, "rm", "-r", ".concord")
	writeKnowledgeFile(t, repo, testSubjects, fixtureLawFolderRegistry)
	for i, header := range headers {
		writeKnowledgeFile(t, repo, fmt.Sprintf("docs/rules/root/rule-%d.md", i), ruleFixtureText(header))
	}
	commitKnowledgeRepo(t, repo, "switch fixture to rules")
}

func TestDocsRulesResearchModification(t *testing.T) {
	t.Parallel()
	for _, mark := range []string{"operator", "agent"} {
		t.Run(mark, func(t *testing.T) {
			s := openTemp(t)
			workID := "research-rule-" + mark
			seedWork(t, s, workID)
			seedWorkflowLaw(t, s)
			switchFixtureToDocsRules(t, workflowLawFixtureRepo(t, s), strings.Replace(agentHeader, `"agent"`, `"`+mark+`"`, 1))
			actor := WorkflowActor{PrincipalRef: "principal:derived-revision", ClientRef: "client:derived-revision", AgentRef: "agent:derived-revision", SessionRef: "session:derived-revision", ActorClass: ActorAgent}
			version := seedDerivedRevisionWorkflow(t, s, workID, actor)
			err := runDerivedLawApproval(t, s, workID, version, actor, []byte(`{"spec_mandate":["r-abc123"],"law_modifies":["r-abc123"],"legislative_subjects":[]}`))
			if mark == "agent" {
				if err != nil {
					t.Fatalf("research could not modify agent rule: %v", err)
				}
				return
			}
			requireFailureKind(t, err, KindInvalidPayload, "research cannot modify operator rule")
			if !strings.Contains(err.Error(), "change-by operator") || !strings.Contains(err.Error(), "r-abc123") {
				t.Fatalf("operator rule refusal does not name the mark and rule: %v", err)
			}
		})
	}
}

func TestDocsRulesContractCutoverAndRollback(t *testing.T) {
	t.Parallel()
	const workID = "rules-layout-round-trip"
	s, actor := seedLawRevisionContract(t, workID, "review")
	if err := runVerdictActionAs(t, s, workID, "confirm_premise", []byte(`{}`), 0, actor); err != nil {
		t.Fatal(err)
	}
	repo := workflowLawFixtureRepo(t, s)
	switchFixtureToDocsRules(t, repo, agentHeader)

	assertRead := func(id, status, registryPath string) {
		t.Helper()
		if pin, err := ReadWorkPin(t.Context(), s, workID); err != nil || pin.Lifecycle != "in_progress" {
			t.Fatalf("work pin at %s/%s: %+v, %v", id, status, pin, err)
		}
		if _, err := ReadWorkflowResume(t.Context(), s, workID); err != nil {
			t.Fatalf("workflow resume at %s/%s: %v", id, status, err)
		}
		item, err := readLawContextItem(t.Context(), s, workID)
		if err != nil {
			t.Fatal(err)
		}
		ctx := item.LawContext
		if ctx == nil || ctx.RegistryPath != filepath.Join(repo, registryPath) || len(ctx.Laws) != 1 ||
			ctx.Laws[0].LawID != id || ctx.Laws[0].Status != status {
			t.Fatalf("list law context at %s/%s: %+v", id, status, ctx)
		}
	}
	recontract := func(version int64, id string) {
		t.Helper()
		binding, err := readWorkflowArchitectureBinding(t.Context(), s.db, workID, 1)
		if err != nil {
			t.Fatal(err)
		}
		fields := map[string]any{
			"contract_version": version, "legislative_subjects": []string{}, "spec_mandate": []string{id},
			"law_modifies": []string{}, "architecture_binding": binding,
		}
		if err := reviseContractRecord(t, s, workID, actor, fields, readWorkVersion(t, s, workID)); err != nil {
			t.Fatalf("revise contract to %s: %v", id, err)
		}
	}
	assertRead("spec:one", "absent", testSubjects)
	recontract(2, "r-abc123")
	assertRead("r-abc123", "accepted", testSubjects)

	runKnowledgeGit(t, repo, "revert", "--no-edit", "HEAD")
	assertRead("r-abc123", "absent", knowledgeRegistryPath)
	recontract(3, "spec:one")
	assertRead("spec:one", "accepted", knowledgeRegistryPath)
}
