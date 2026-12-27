package agent

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/agentcontract"
	"github.com/sharper-flow/concord/internal/gittest"
)

// An unreadable docs listing blocks law-dependent reads and writes, including
// in partial clones. Concord leaves the store and omitted objects untouched;
// the operator must fetch the trees before retrying.
func TestOldLayoutUnlistableDocsRefusal(t *testing.T) {
	for _, tc := range []struct {
		name, filter, folder string
		mirror               bool
	}{
		{name: "tree:1 clone", filter: "--filter=tree:1", folder: "docs/", mirror: true},
		{name: "tree:2 clone", filter: "--filter=tree:2", folder: "docs/rules/"},
		{name: "deleted tree", folder: "docs/"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// An unapproved save and Domain list read law without a contract;
			// the full work list and history need an approved one.
			save, read := newHeadMoveSave(t, "product_read"), newHeadMoveRead(t)
			saveHome := breakDocsListing(t, save.repo, tc.filter, tc.folder)
			readHome := breakDocsListing(t, read.repo, tc.filter, tc.folder)
			homes := []*unlistableDocsHome{&saveHome, &readHome}
			if tc.mirror {
				for _, home := range homes {
					addFilteredMirror(t, home.repo)
				}
			}
			domains := InvokeRequest{Tool: "concord_domain", Operation: "list", Input: retryJSON(map[string]any{"product_id": "product-1"})}
			detail := InvokeRequest{Tool: "concord_domain", Operation: "detail", Input: retryJSON(map[string]any{"product_id": "product-1", "domain_id": "any"})}
			history := InvokeRequest{Tool: "concord_work_trace", Operation: "history", Input: retryJSON(map[string]any{"work_id": "work-1"})}
			call := func(f headMoveSave, request InvokeRequest) agentcontract.Envelope {
				t.Helper()
				response, err := Dispatch(context.Background(), f.s, f.service, request, f.env)
				if err != nil {
					t.Fatal(err)
				}
				return response
			}
			refused := func(f headMoveSave, before map[string][]string, response agentcontract.Envelope, originFiltered bool) {
				t.Helper()
				requireUnlistableDocsRefusal(t, f, before, response, tc.folder, originFiltered)
			}
			assertOmitted := func() {
				t.Helper()
				saveHome.requireOmitted(t, "save fixture")
				readHome.requireOmitted(t, "read fixture")
			}

			saveBefore, readBefore := storeRows(t, save.s), storeRows(t, read.s)
			saveReplies := []agentcontract.Envelope{save.save(t, nil), call(save, domains), call(save, detail)}
			readReplies := []agentcontract.Envelope{read.read(t), call(read.headMoveSave, history)}
			if tc.filter != "" {
				assertOmitted()
			}
			for _, reply := range saveReplies {
				refused(save, saveBefore, reply, tc.filter != "")
			}
			for _, reply := range readReplies {
				refused(read.headMoveSave, readBefore, reply, tc.filter != "")
			}

			for _, home := range homes {
				home.shortRepair()
			}
			save.requireSavedOnce(t, saveBefore, save.save(t, nil))
			read.requireBaseline(t, readBefore, read.read(t))
			if tc.filter == "" {
				return
			}

			// Use a fresh read on the save fixture: repeating the saved approval
			// would replay it without checking the new law head.
			saveAfter := storeRows(t, save.s)
			refuseFreshReads := func(originFiltered bool) {
				t.Helper()
				domainReply, listReply := call(save, domains), read.read(t)
				assertOmitted()
				refused(save, saveAfter, domainReply, originFiltered)
				refused(read.headMoveSave, readBefore, listReply, originFiltered)
			}
			requireFreshReads := func() {
				t.Helper()
				if reply := call(save, domains); reply.Outcome != agentcontract.OutcomeOK {
					t.Fatalf("Domain list after repair = %+v, want success", reply.Error)
				}
				requireSameRows(t, saveAfter, storeRows(t, save.s))
				read.requireBaseline(t, readBefore, read.read(t))
			}

			for _, home := range homes {
				home.fetchChange(t, tc.folder)
			}
			refuseFreshReads(true)

			for _, home := range homes {
				runRuntimeGit(t, home.repo, "config", "--unset", "remote.origin.partialclonefilter")
			}
			if tc.mirror {
				// A filtered mirror alone must not trigger instructions to unset
				// an origin filter that is already absent.
				refuseFreshReads(false)
			}
			for _, home := range homes {
				runRuntimeGit(t, home.repo, "fetch", "--quiet", "--refetch", "origin")
			}
			requireFreshReads()

			for _, home := range homes {
				home.fetchChange(t, tc.folder)
			}
			requireFreshReads()
		})
	}
}

func requireUnlistableDocsRefusal(t *testing.T, f headMoveSave, before map[string][]string, response agentcontract.Envelope, folder string, originFiltered bool) {
	t.Helper()
	head := headOrOrigin(t, f.repo)
	f.requireRefused(t, before, response, "Git's listing of "+folder+" at commit "+head+" is missing or unreadable, so Concord cannot tell whether the law layouts are mixed")
	recovery, _ := response.Error.Details["recovery_detail"].(string)
	fetch := "run `git ls-tree -r -d " + head + " -- docs`"
	lasting := strings.Contains(recovery, "`git config --unset remote.origin.partialclonefilter` and `git fetch --refetch origin`")
	recurrence := strings.Contains(recovery, "A later fetch can omit them again")
	if response.Error.Kind != "unreachable" || !response.Error.RetrySafe || !strings.Contains(recovery, fetch) ||
		lasting != originFiltered || recurrence != originFiltered || strings.Contains(recovery, "mirror") {
		t.Fatalf("refusal = %s retry=%v %q, want %q and lasting commands and warning %v", response.Error.Kind, response.Error.RetrySafe, recovery, fetch, originFiltered)
	}
}

func addFilteredMirror(t *testing.T, repo string) {
	t.Helper()
	url := strings.TrimSpace(runRuntimeGit(t, repo, "remote", "get-url", "origin"))
	runRuntimeGit(t, repo, "remote", "add", "mirror", url)
	runRuntimeGit(t, repo, "config", "remote.mirror.promisor", "true")
	runRuntimeGit(t, repo, "config", "remote.mirror.partialclonefilter", "tree:1")
}

// headOrOrigin is the commit a law read of the home resolves.
func headOrOrigin(t *testing.T, repo string) string {
	t.Helper()
	ref := "HEAD"
	if strings.TrimSpace(runRuntimeGit(t, repo, "remote")) != "" {
		ref = "origin/main"
	}
	return strings.TrimSpace(runRuntimeGit(t, repo, "rev-parse", ref))
}

type unlistableDocsHome struct {
	repo, source, omitted string
	shortRepair           func()
}

func (h *unlistableDocsHome) fetchChange(t *testing.T, folder string) {
	t.Helper()
	writeAndCommitLawHome(t, h.source, "docs/rules/foreign.yaml", "changed\n")
	h.omitted = strings.TrimSpace(runRuntimeGit(t, h.source, "rev-parse", "HEAD:"+strings.TrimSuffix(folder, "/")))
	runRuntimeGit(t, h.repo, "fetch", "--quiet", "origin")
}

func (h unlistableDocsHome) requireOmitted(t *testing.T, fixture string) {
	t.Helper()
	cmd, err := gittest.Command(h.repo, "cat-file", "-e", h.omitted)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Env = append(cmd.Environ(), "GIT_NO_LAZY_FETCH=1")
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	switch {
	case err == nil:
		t.Errorf("%s: omitted tree %s is present after Concord's requests", fixture, h.omitted)
	case !errors.As(err, &exit) || exit.ExitCode() != 1:
		t.Errorf("%s: cannot prove tree %s is absent: %v\n%s", fixture, h.omitted, err, out)
	}
}

// breakDocsListing commits docs/ and docs/rules/, then leaves a docs tree that
// Git cannot list: by cloning the home with filter and fetching a change to it,
// or by deleting the tree.
func breakDocsListing(t *testing.T, repo, filter, folder string) unlistableDocsHome {
	t.Helper()
	writeAndCommitLawHome(t, repo, "docs/rules/foreign.yaml", "foreign\n")
	h := unlistableDocsHome{repo: repo}
	if filter == "" {
		oid := strings.TrimSpace(runRuntimeGit(t, repo, "rev-parse", "HEAD:docs"))
		object := filepath.Join(repo, ".git", "objects", oid[:2], oid[2:])
		content, err := os.ReadFile(object)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(object); err != nil {
			t.Fatal(err)
		}
		h.shortRepair = func() {
			if err := os.WriteFile(object, content, 0o444); err != nil {
				t.Fatal(err)
			}
		}
		return h
	}
	h.source = filepath.Join(t.TempDir(), "source")
	if err := os.Rename(repo, h.source); err != nil {
		t.Fatal(err)
	}
	runRuntimeGit(t, h.source, "config", "uploadpack.allowFilter", "true")
	runRuntimeGit(t, h.source, "config", "uploadpack.allowAnySHA1InWant", "true")
	runRuntimeGit(t, h.source, "clone", "--quiet", filter, "file://"+h.source, repo)
	h.fetchChange(t, folder)
	h.shortRepair = func() {
		runRuntimeGit(t, repo, "ls-tree", "-r", "-d", headOrOrigin(t, repo), "--", "docs")
	}
	return h
}
