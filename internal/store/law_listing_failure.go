package store

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// lawListingFailure is the refusal for a failed Git listing of the committed
// law entries. When only docs/ or docs/rules/ cannot be listed, it names that
// folder and the repair. An interrupted or truncated Git call proves nothing
// about a tree, so it keeps the caller's wording. The follow-up calls run only
// after a listing has failed, under one time budget.
func lawListingFailure(ctx context.Context, repo, commitOID, op, detail string, cause error) error {
	recovery := "confirm the git home and commit are reachable"
	if gitRejected(cause) {
		probes, cancel := context.WithTimeout(ctx, gitCommandTimeout)
		defer cancel()
		if folder := unlistableDocsFolder(probes, repo, commitOID); folder != "" {
			repair := docsListingRecovery(probes, repo, commitOID)
			if probes.Err() == nil {
				detail = "Git's listing of " + folder + " at commit " + commitOID + " is missing or unreadable, so Concord cannot tell whether the law layouts are mixed"
				recovery = repair
			}
		}
	}
	return wrapFailure(KindGitUnreachable, op, detail, true, recovery, cause)
}

// gitRejected reports that Git exited with its own failure. A cancelled or
// timed-out call is killed by a signal or never starts, and output over the cap
// fails without an exit status.
func gitRejected(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() > 0
}

// unlistableDocsFolder names the docs folder whose tree stops the listing, or
// nothing when the cause lies elsewhere.
func unlistableDocsFolder(ctx context.Context, repo, commitOID string) string {
	list := func(treeish string, paths ...string) ([]byte, error) {
		return (lawFolderGitRunner{}).Run(ctx, repo, append([]string{"ls-tree", "-z", treeish, "--"}, paths...)...)
	}
	// These entries lie outside docs/, so listing them shows that the commit,
	// the root tree and the .concord trees are readable.
	if _, err := list(commitOID, strings.TrimSuffix(lawFolderRoot, "/"), knowledgeRegistryPath); err != nil {
		return ""
	}
	// Naming docs/rules reads the docs/ tree but not the docs/rules/ tree.
	out, err := list(commitOID, strings.TrimSuffix(docsRulesRoot, "/"))
	if gitRejected(err) {
		return "docs/"
	}
	entries, parseErr := parseTreeEntries(out)
	if err != nil || parseErr != nil || len(entries) != 1 || entries[0].kind != "tree" {
		return ""
	}
	if _, err := list(entries[0].oid, strings.TrimPrefix(docsRuleRegistryPath, docsRulesRoot)); gitRejected(err) {
		return docsRulesRoot
	}
	return ""
}

// docsListingRecovery offers the fetch of omitted trees in every case, because
// any promisor remote can supply them. The lasting commands name origin, which
// carries the law ref, and only when origin itself filters.
func docsListingRecovery(ctx context.Context, repo, commitOID string) string {
	fetch := fmt.Sprintf("`git ls-tree -r -d %s -- docs`", commitOID)
	filter, err := (lawFolderGitRunner{}).Run(ctx, repo, "config", "--get", "remote.origin.partialclonefilter")
	if err != nil || strings.TrimSpace(string(filter)) == "" {
		return fmt.Sprintf("in %s, if this is a partial clone, run %s to fetch the omitted trees; otherwise restore the missing or corrupt Git object, for example from another clone or a backup, and check with `git fsck`; then retry", repo, fetch)
	}
	return fmt.Sprintf("in %s, run %s to fetch the omitted trees, then retry. A later fetch can omit them again; to stop that, run `git config --unset remote.origin.partialclonefilter` and `git fetch --refetch origin`. If a tree stays unreadable, check with `git fsck`", repo, fetch)
}
