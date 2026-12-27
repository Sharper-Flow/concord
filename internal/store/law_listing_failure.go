package store

import (
	"context"
	"fmt"
	"strings"
)

// lawListingFailure is the refusal for a failed Git listing of the committed
// law entries. When only docs/ or docs/rules/ cannot be listed, it names that
// folder and the repair; every other failure keeps the caller's wording. Its
// extra Git calls run only after a listing has already failed.
func lawListingFailure(ctx context.Context, repo, commitOID, op, detail string, cause error) error {
	recovery := "confirm the git home and commit are reachable"
	if folder := unlistableDocsFolder(ctx, repo, commitOID); folder != "" {
		detail = "Git's listing of " + folder + " at commit " + commitOID + " is missing or unreadable, so Concord cannot tell whether the law layouts are mixed"
		recovery = docsListingRecovery(ctx, repo, commitOID)
	}
	return wrapFailure(KindGitUnreachable, op, detail, true, recovery, cause)
}

// unlistableDocsFolder names the docs folder whose tree stops the listing, or
// nothing when the cause lies elsewhere.
func unlistableDocsFolder(ctx context.Context, repo, commitOID string) string {
	list := func(treeish, path string) ([]byte, error) {
		return (lawFolderGitRunner{}).Run(ctx, repo, "ls-tree", "-z", treeish, "--", path)
	}
	// These entries lie outside docs/, so listing them shows that the commit,
	// the root tree and the .concord trees are readable.
	for _, path := range []string{strings.TrimSuffix(lawFolderRoot, "/"), knowledgeRegistryPath} {
		if _, err := list(commitOID, path); err != nil {
			return ""
		}
	}
	// Naming docs/rules reads the docs/ tree but not the docs/rules/ tree.
	out, err := list(commitOID, strings.TrimSuffix(docsRulesRoot, "/"))
	if err != nil {
		return "docs/"
	}
	entries, err := parseTreeEntries(out)
	if err != nil || len(entries) != 1 || entries[0].kind != "tree" {
		return ""
	}
	if _, err := list(entries[0].oid, strings.TrimPrefix(docsRuleRegistryPath, docsRulesRoot)); err != nil {
		return docsRulesRoot
	}
	return ""
}

// docsListingRecovery reads one config value to tell a partial clone, where
// Git can fetch the omitted trees, from a repository that lost an object.
func docsListingRecovery(ctx context.Context, repo, commitOID string) string {
	const suffix = ".partialclonefilter"
	out, err := (lawFolderGitRunner{}).Run(ctx, repo, "config", "--name-only", "--get-regexp", `^remote\..*\.partialclonefilter$`)
	key, _, _ := strings.Cut(string(out), "\n")
	if err != nil || key == "" {
		return fmt.Sprintf("in %s, restore the missing or corrupt Git object, for example from another clone or a backup, check with `git fsck`, then retry", repo)
	}
	remote := strings.TrimSuffix(strings.TrimPrefix(key, "remote."), suffix)
	return fmt.Sprintf("in %s, run `git ls-tree -r -d %s -- docs` to fetch the omitted trees, then retry. A later fetch can omit them again; to stop that, run `git config --unset %s` and `git fetch --refetch %s`. If a tree stays unreadable, check with `git fsck`",
		repo, commitOID, key, remote)
}
