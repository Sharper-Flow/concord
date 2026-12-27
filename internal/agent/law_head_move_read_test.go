package agent

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/agentcontract"
)

// A full-detail work list verifies bound law before its read transaction. When
// the default branch moves between the two and a changed docs/ cannot be read
// cheaply, the whole read refuses and writes nothing. An unchanged docs/ is
// never read there, so its size and storage refuse nothing.
func TestOldLayoutWorkListAcrossHeadMove(t *testing.T) {
	for _, tc := range []struct {
		name string
		// changed is the file the move commits, leaving docs/ packed-only.
		changed, atRead, afresh string
	}{
		{name: "packed docs change", changed: "docs/guide.md", atRead: unreadableDocsRefusal},
		{name: "packed layout mix", changed: "docs/rules/subjects.json", atRead: unreadableDocsRefusal, afresh: mixedLayoutRefusal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newHeadMoveRead(t)
			before := storeRows(t, f.s)
			old := headOID(t, f.repo)
			writeAndCommitLawHome(t, f.repo, tc.changed, "moved\n")
			packDocsTree(t, f.repo)
			fired := rewindAndMoveMidRead(t, f.repo, old)

			f.requireRefused(t, before, f.read(t), tc.atRead)
			requireMoved(t, fired)
			again := f.read(t)
			if tc.afresh != "" {
				f.requireRefused(t, before, again, tc.afresh)
				return
			}
			f.requireBaseline(t, before, again)
		})
	}
}

// headMoveRead is one full-detail work list over an approved contract in an
// old-layout home, with the answer it gave before any head moved.
type headMoveRead struct {
	headMoveSave
	list     InvokeRequest
	baseline agentcontract.Envelope
}

func newHeadMoveRead(t *testing.T) headMoveRead {
	t.Helper()
	f := headMoveRead{headMoveSave: newHeadMoveSave(t, "product_read")}
	if approved := f.save(t, nil); approved.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("approve: %+v", approved.Error)
	}
	f.list = InvokeRequest{Tool: "concord_work_browse", Operation: "list", Input: retryJSON(map[string]any{
		"product_id": "product-1", "work_ids": []string{"work-1"}, "detail": "full",
	})}
	f.baseline = f.read(t)
	if f.baseline.Outcome != agentcontract.OutcomeOK || !strings.Contains(string(f.baseline.Result), `"law_context"`) {
		t.Fatalf("read with no head move = %+v %s", f.baseline.Error, f.baseline.Result)
	}
	return f
}

func (f headMoveRead) read(t *testing.T) agentcontract.Envelope {
	t.Helper()
	response, err := Dispatch(context.Background(), f.s, f.service, f.list, f.env)
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func (f headMoveRead) requireBaseline(t *testing.T, before map[string][]string, response agentcontract.Envelope) {
	t.Helper()
	if response.Outcome != agentcontract.OutcomeOK || string(response.Result) != string(f.baseline.Result) {
		t.Fatalf("read = %+v\n%s\nwant\n%s", response.Error, response.Result, f.baseline.Result)
	}
	requireSameRows(t, before, storeRows(t, f.s))
}

func headOID(t *testing.T, repo string) string {
	t.Helper()
	return strings.TrimSpace(runRuntimeGit(t, repo, "rev-parse", "HEAD"))
}

// rewindAndMoveMidRead puts main back on old and moves it to the commit just
// made once the next read has verified law. It returns the file the move makes.
func rewindAndMoveMidRead(t *testing.T, repo, old string) string {
	t.Helper()
	moved := headOID(t, repo)
	runRuntimeGit(t, repo, "update-ref", "refs/heads/main", old)
	return moveHeadAfterLawVerification(t, repo, moved)
}

func requireMoved(t *testing.T, fired string) {
	t.Helper()
	if _, err := os.Stat(fired); err != nil {
		t.Fatalf("the head never moved: %v", err)
	}
}

// History verifies bound law before its read transaction and revalidates
// nothing inside it, so a head move refuses only a fresh request that finds a
// layout mix.
func TestOldLayoutHistoryAcrossHeadMove(t *testing.T) {
	f := newHeadMoveRead(t)
	f.list = InvokeRequest{Tool: "concord_work_trace", Operation: "history", Input: retryJSON(map[string]any{"work_id": "work-1"})}
	f.baseline = f.read(t)
	if f.baseline.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("history with no head move = %+v", f.baseline.Error)
	}
	before := storeRows(t, f.s)
	old := headOID(t, f.repo)
	writeAndCommitLawHome(t, f.repo, "docs/rules/subjects.json", "moved\n")
	packDocsTree(t, f.repo)
	fired := rewindAndMoveMidRead(t, f.repo, old)

	f.requireBaseline(t, before, f.read(t))
	requireMoved(t, fired)
	f.requireRefused(t, before, f.read(t), mixedLayoutRefusal)
	f.list = InvokeRequest{Tool: "concord_domain", Operation: "list", Input: retryJSON(map[string]any{"product_id": "product-1"})}
	f.requireRefused(t, before, f.read(t), mixedLayoutRefusal)
}

// moveHeadAfterLawVerification puts a git shim on PATH that moves main once,
// after the head recheck that ends a law verification. It returns the file the
// move creates.
func moveHeadAfterLawVerification(t *testing.T, repo, commit string) string {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	identified, fired := filepath.Join(bin, "identified"), filepath.Join(bin, "fired")
	shim := `#!/bin/sh
'` + git + `' "$@"
status=$?
case " $* " in
*" ls-tree -t "*) : > '` + identified + `' ;;
*" rev-parse "*)
	if [ -e '` + identified + `' ] && [ ! -e '` + fired + `' ]; then
		'` + git + `' -C '` + repo + `' update-ref refs/heads/main ` + commit + ` && : > '` + fired + `'
	fi ;;
esac
exit $status
`
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(shim), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return fired
}
