package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/agentcontract"
)

// A law read that cannot list docs/ or docs/rules/ says so, names a repair and
// writes nothing; the repair admits the same request. This holds whether or not
// a partial clone stays an accepted law home, so the test lives as long as
// old-layout homes are read.
func TestOldLayoutUnlistableDocsRefusal(t *testing.T) {
	for _, tc := range []struct {
		name string
		// filter clones the home; empty deletes its docs/ tree instead.
		filter, folder string
		// mirror adds a second filtered remote; unfiltered removes origin's
		// filter; lasting repairs with the commands that stop a recurrence.
		mirror, unfiltered, lasting bool
	}{
		{name: "tree:1 clone", filter: "--filter=tree:1", folder: "docs/"},
		{name: "tree:2 clone", filter: "--filter=tree:2", folder: "docs/rules/"},
		{name: "deleted tree", folder: "docs/"},
		{name: "two filtered remotes", filter: "--filter=tree:1", folder: "docs/", mirror: true, lasting: true},
		{name: "only another remote filtered", filter: "--filter=tree:1", folder: "docs/", mirror: true, unfiltered: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// An unapproved save and Domain list read law without a contract;
			// the full work list and history need an approved one.
			save, read := newHeadMoveSave(t, "product_read"), newHeadMoveRead(t)
			var repairs []func()
			for _, repo := range []string{save.repo, read.repo} {
				repair := breakDocsListing(t, repo, tc.filter)
				if tc.mirror {
					addFilteredMirror(t, repo, tc.unfiltered)
				}
				if tc.lasting {
					repair = func() {
						runRuntimeGit(t, repo, "config", "--unset", "remote.origin.partialclonefilter")
						runRuntimeGit(t, repo, "fetch", "--quiet", "--refetch", "origin")
					}
				}
				repairs = append(repairs, repair)
			}
			domains := InvokeRequest{Tool: "concord_domain", Operation: "list", Input: retryJSON(map[string]any{"product_id": "product-1"})}
			history := InvokeRequest{Tool: "concord_work_trace", Operation: "history", Input: retryJSON(map[string]any{"work_id": "work-1"})}
			call := func(f headMoveSave, request InvokeRequest) agentcontract.Envelope {
				t.Helper()
				response, err := Dispatch(context.Background(), f.s, f.service, request, f.env)
				if err != nil {
					t.Fatal(err)
				}
				return response
			}
			requireUnlistable := func(f headMoveSave, before map[string][]string, response agentcontract.Envelope) {
				t.Helper()
				f.requireRefused(t, before, response, "Git's listing of "+tc.folder+" at commit "+headOrOrigin(t, f.repo)+" is missing or unreadable, so Concord cannot tell whether the law layouts are mixed")
				recovery, _ := response.Error.Details["recovery_detail"].(string)
				fetch := "run `git ls-tree -r -d " + headOrOrigin(t, f.repo) + " -- docs`"
				originFiltered := tc.filter != "" && !tc.unfiltered
				lasting := strings.Contains(recovery, "`git config --unset remote.origin.partialclonefilter` and `git fetch --refetch origin`")
				if response.Error.Kind != "unreachable" || !response.Error.RetrySafe || !strings.Contains(recovery, fetch) ||
					lasting != originFiltered || strings.Contains(recovery, "mirror") {
					t.Fatalf("refusal = %s retry=%v %q, want %q and lasting commands %v", response.Error.Kind, response.Error.RetrySafe, recovery, fetch, originFiltered)
				}
			}

			saveBefore, readBefore := storeRows(t, save.s), storeRows(t, read.s)
			requireUnlistable(save, saveBefore, save.save(t, nil))
			requireUnlistable(save, saveBefore, call(save, domains))
			requireUnlistable(save, saveBefore, call(save, InvokeRequest{Tool: "concord_domain", Operation: "detail", Input: retryJSON(map[string]any{"product_id": "product-1", "domain_id": "any"})}))
			requireUnlistable(read.headMoveSave, readBefore, read.read(t))
			requireUnlistable(read.headMoveSave, readBefore, call(read.headMoveSave, history))

			for _, repair := range repairs {
				repair()
			}
			save.requireSavedOnce(t, saveBefore, save.save(t, nil))
			read.requireBaseline(t, readBefore, read.read(t))
		})
	}
}

// addFilteredMirror adds a second promisor remote for origin's source and can
// leave it as the only filtered one.
func addFilteredMirror(t *testing.T, repo string, alone bool) {
	t.Helper()
	url := strings.TrimSpace(runRuntimeGit(t, repo, "remote", "get-url", "origin"))
	runRuntimeGit(t, repo, "remote", "add", "mirror", url)
	runRuntimeGit(t, repo, "config", "remote.mirror.promisor", "true")
	runRuntimeGit(t, repo, "config", "remote.mirror.partialclonefilter", "tree:1")
	if alone {
		runRuntimeGit(t, repo, "config", "--unset", "remote.origin.partialclonefilter")
		runRuntimeGit(t, repo, "config", "--unset", "remote.origin.promisor")
	}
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

// breakDocsListing commits docs/ and docs/rules/, then leaves a docs tree that
// Git cannot list: by cloning the home with filter and fetching a change to it,
// or by deleting the tree. It returns the repair the refusal names.
func breakDocsListing(t *testing.T, repo, filter string) func() {
	t.Helper()
	writeAndCommitLawHome(t, repo, "docs/rules/foreign.yaml", "foreign\n")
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
		return func() {
			if err := os.WriteFile(object, content, 0o444); err != nil {
				t.Fatal(err)
			}
		}
	}
	source := filepath.Join(t.TempDir(), "source")
	if err := os.Rename(repo, source); err != nil {
		t.Fatal(err)
	}
	runRuntimeGit(t, source, "config", "uploadpack.allowFilter", "true")
	runRuntimeGit(t, source, "config", "uploadpack.allowAnySHA1InWant", "true")
	runRuntimeGit(t, source, "clone", "--quiet", filter, "file://"+source, repo)
	writeAndCommitLawHome(t, source, "docs/rules/foreign.yaml", "changed\n")
	runRuntimeGit(t, repo, "fetch", "--quiet", "origin")
	return func() {
		runRuntimeGit(t, repo, "ls-tree", "-r", "-d", headOrOrigin(t, repo), "--", "docs")
	}
}
