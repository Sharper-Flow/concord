package store

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestCommittedLawBlobReadStaysBounded proves a committed law file larger than
// the package output cap fails with the bound refusal instead of draining
// unbounded into memory.
func TestCommittedLawBlobReadStaysBounded(t *testing.T) {
	repo := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		return runBlobFixtureGit(t, repo, args...)
	}
	run("init", "--initial-branch=main")
	run("config", "user.email", "t@e.invalid")
	run("config", "user.name", "t")
	// maxGitOutput is 4 MiB; the committed blob overruns it.
	if err := os.MkdirAll(filepath.Join(repo, ".concord", "law", "decisions"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".concord", "law", "decisions", "CD-9000-oversized.md"), bytes.Repeat([]byte("x"), 5*1024*1024), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".concord", "docs", "knowledge"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".concord", "docs", "knowledge", "domain-registry.json"), []byte(lawSnapshotRegistryJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "-A")
	run("commit", "-m", "oversized blob")
	head := strings.TrimSpace(run("rev-parse", "HEAD"))
	_, err := loadLawFolderSnapshot(context.Background(), repo, head)
	if err == nil {
		t.Fatal("the committed law read drained an over-cap blob: the bounded default was lost")
	}
	if !strings.Contains(err.Error(), "output exceeds") || !strings.Contains(err.Error(), "cannot read the committed blob") {
		t.Fatalf("committed law read error = %v, want the output-cap refusal naming the drained read", err)
	}
	assertFailureKind(t, err, KindInvalidNoteProof)
	if !strings.Contains(err.Error(), ".concord/law/decisions/CD-9000-oversized.md: cannot read the committed blob") {
		t.Fatalf("refusal = %v, want the oversized file named", err)
	}
}

// TestCommittedBlobBatchKeepsTheCancellationCause proves a cancellation that
// arrives while git owes a reply ends the read, names the unread entry and
// keeps the context cause the agent boundary classifies.
func TestCommittedBlobBatchKeepsTheCancellationCause(t *testing.T) {
	first := treeEntry{mode: "100644", kind: "blob", oid: strings.Repeat("a", 40), path: "first.md"}
	second := treeEntry{mode: "100644", kind: "blob", oid: strings.Repeat("b", 40), path: "second.md"}
	bin := t.TempDir()
	commit := strings.Repeat("c", 40)
	shim := "#!/bin/sh\nprintf '" + first.oid + " blob 3\\nabc\\n'\nexec sleep 30\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(shim), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var visited []string
	unread, err := readCommittedBlobs(ctx, t.TempDir(), commit, []treeEntry{first, second}, func(entry treeEntry, content []byte) error {
		visited = append(visited, entry.path+"="+string(content))
		time.AfterFunc(100*time.Millisecond, cancel)
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("mid-batch cancellation = %v, want context.Canceled in the chain", err)
	}
	assertFailureKind(t, err, KindInvalidNoteProof)
	if unread != second.path || len(visited) != 1 || visited[0] != "first.md=abc" {
		t.Fatalf("unread = %q, visited = %v; want second.md unread after first.md", unread, visited)
	}
}

func runBlobFixtureGit(t *testing.T, repo string, args ...string) string {
	t.Helper()
	cmd, err := newTestGitCommand(repo, args...)
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return string(out)
}
