package agent

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/gittest"
)

// The size of an old-layout home's docs/ may explain why a changed docs/ cannot
// be checked for the other layout. It never refuses a save or a read by itself.
// Every step uses one docs/ tree object.
func TestOldLayoutLargeDocs(t *testing.T) {
	for _, size := range []struct {
		name    string
		entries int
		packed  bool
		// minListed is what `git ls-tree` of docs/ must exceed.
		minListed int
	}{
		{name: "over 64 KiB", entries: 500, minListed: 64 << 10},
		{name: "over 64 KiB packed", entries: 500, packed: true, minListed: 64 << 10},
		// 4 MiB is maxGitOutput, the store's cap on one Git command's output.
		{name: "over 4 MiB", entries: 20000, minListed: 4 << 20},
	} {
		var tree string
		// commitDocs commits this size's docs/ and checks it is the one tree.
		commitDocs := func(t *testing.T, repo string) {
			t.Helper()
			commitLargeDocs(t, repo, size.entries)
			if listed := len(runRuntimeGit(t, repo, "ls-tree", "HEAD", "--", "docs/")); listed <= size.minListed {
				t.Fatalf("docs/ lists %d bytes, want over %d", listed, size.minListed)
			}
			oid := strings.TrimSpace(runRuntimeGit(t, repo, "rev-parse", "HEAD:docs"))
			if tree == "" {
				tree = oid
			}
			if oid != tree {
				t.Fatalf("docs/ tree = %s, want %s", oid, tree)
			}
			if size.packed {
				packDocsTree(t, repo)
			}
		}
		// commitMix adds the other layout's marker beside the same entries.
		commitMix := func(t *testing.T, repo string) {
			t.Helper()
			writeAndCommitMarker(t, repo)
			if size.packed {
				packDocsTree(t, repo)
			}
		}
		t.Run("save "+size.name, func(t *testing.T) {
			t.Run("committed", func(t *testing.T) {
				f := newHeadMoveSave(t)
				commitDocs(t, f.repo)
				f.requireSavedOnce(t, storeRows(t, f.s), f.save(t, nil))
			})
			t.Run("unrelated head move", func(t *testing.T) {
				f := newHeadMoveSave(t)
				commitDocs(t, f.repo)
				before := storeRows(t, f.s)
				f.requireSavedOnce(t, before, f.save(t, func() { commitUnrelated(t, f.repo) }))
			})
			t.Run("arrives mid-request", func(t *testing.T) {
				f := newHeadMoveSave(t)
				before := storeRows(t, f.s)
				f.requireRefused(t, before, f.save(t, func() { commitDocs(t, f.repo) }), unreadableDocsRefusal)
				f.requireSavedOnce(t, before, f.save(t, nil))
			})
			t.Run("layout mix", func(t *testing.T) {
				f := newHeadMoveSave(t)
				commitDocs(t, f.repo)
				before := storeRows(t, f.s)
				f.requireRefused(t, before, f.save(t, func() { commitMix(t, f.repo) }), unreadableDocsRefusal)
				f.requireRefused(t, before, f.save(t, nil), mixedLayoutRefusal)
			})
		})
		t.Run("read "+size.name, func(t *testing.T) {
			t.Run("committed", func(t *testing.T) {
				f := newHeadMoveRead(t)
				commitDocs(t, f.repo)
				f.requireBaseline(t, storeRows(t, f.s), f.read(t))
			})
			t.Run("unrelated head move", func(t *testing.T) {
				f := newHeadMoveRead(t)
				commitDocs(t, f.repo)
				old := headOID(t, f.repo)
				commitUnrelated(t, f.repo)
				fired := rewindAndMoveMidRead(t, f.repo, old)
				f.requireBaseline(t, storeRows(t, f.s), f.read(t))
				requireMoved(t, fired)
			})
			t.Run("arrives mid-request", func(t *testing.T) {
				f := newHeadMoveRead(t)
				before := storeRows(t, f.s)
				old := headOID(t, f.repo)
				commitDocs(t, f.repo)
				fired := rewindAndMoveMidRead(t, f.repo, old)
				f.requireRefused(t, before, f.read(t), unreadableDocsRefusal)
				requireMoved(t, fired)
				f.requireBaseline(t, before, f.read(t))
			})
			t.Run("layout mix", func(t *testing.T) {
				f := newHeadMoveRead(t)
				commitDocs(t, f.repo)
				before := storeRows(t, f.s)
				old := headOID(t, f.repo)
				commitMix(t, f.repo)
				fired := rewindAndMoveMidRead(t, f.repo, old)
				f.requireRefused(t, before, f.read(t), unreadableDocsRefusal)
				requireMoved(t, fired)
				f.requireRefused(t, before, f.read(t), mixedLayoutRefusal)
			})
		})
	}
}

func mktreeLines(t *testing.T, repo string, lines []string) string {
	t.Helper()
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

// treeLines lists one committed tree, leaving out the named entry.
func treeLines(t *testing.T, repo, treeish, without string) []string {
	t.Helper()
	var lines []string
	for _, line := range strings.Split(strings.TrimSpace(runRuntimeGit(t, repo, "ls-tree", treeish)), "\n") {
		if !strings.HasSuffix(line, "\t"+without) {
			lines = append(lines, line)
		}
	}
	return lines
}

func commitTree(t *testing.T, repo, tree, message string) {
	t.Helper()
	commit := strings.TrimSpace(runRuntimeGit(t, repo, "commit-tree", tree, "-p", "HEAD", "-m", message))
	runRuntimeGit(t, repo, "update-ref", "refs/heads/main", commit)
}

func lawBlob(t *testing.T, repo string) string {
	t.Helper()
	return strings.TrimSpace(runRuntimeGit(t, repo, "rev-parse", "HEAD:.concord/law/decisions/CD-0001-fixture-law.md"))
}

// commitLargeDocs commits a docs/ of many names for one blob, without files.
func commitLargeDocs(t *testing.T, repo string, entries int) {
	t.Helper()
	blob := lawBlob(t, repo)
	docs := make([]string, entries)
	for i := range docs {
		docs[i] = fmt.Sprintf("100644 blob %s\t%06d-%s.md", blob, i, strings.Repeat("g", 200))
	}
	root := append(treeLines(t, repo, "HEAD", "docs"), "040000 tree "+mktreeLines(t, repo, docs)+"\tdocs")
	commitTree(t, repo, mktreeLines(t, repo, root), "large docs")
}

// writeAndCommitMarker adds docs/rules/subjects.json to the committed docs/.
func writeAndCommitMarker(t *testing.T, repo string) {
	t.Helper()
	rules := mktreeLines(t, repo, []string{"100644 blob " + lawBlob(t, repo) + "\tsubjects.json"})
	docs := append(treeLines(t, repo, "HEAD:docs", "rules"), "040000 tree "+rules+"\trules")
	root := append(treeLines(t, repo, "HEAD", "docs"), "040000 tree "+mktreeLines(t, repo, docs)+"\tdocs")
	commitTree(t, repo, mktreeLines(t, repo, root), "layout mix")
}

// commitUnrelated moves main by one new root file and leaves docs/ as it was.
func commitUnrelated(t *testing.T, repo string) {
	t.Helper()
	root := append(treeLines(t, repo, "HEAD", "unrelated.txt"), "100644 blob "+lawBlob(t, repo)+"\tunrelated.txt")
	commitTree(t, repo, mktreeLines(t, repo, root), "unrelated")
}
