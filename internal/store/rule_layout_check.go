package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
)

// RuleLayout returns the store's validated rule inventory and source bytes. An
// empty commit reads the working tree; an explicit commit reads only Git.
// A nil registry means the repository uses the old layout.
func RuleLayout(ctx context.Context, repo, commit string) (*KnowledgeDomainRegistry, map[string][]byte, error) {
	if commit != "" {
		if err := validateCommitOID(commit); err != nil {
			return nil, nil, err
		}
		if err := verifyLawFolderCommitObject(ctx, repo, commit); err != nil {
			return nil, nil, err
		}
		layout, err := selectLawLayout(ctx, repo, commit)
		if err != nil || layout != docsRuleLayout {
			return nil, nil, err
		}
		sources := make(map[string][]byte)
		snapshot, err := loadSelectedLawFolder(ctx, repo, commit, layout, func(entry treeEntry, content []byte) {
			sources[entry.path] = content
		})
		if err != nil {
			return nil, nil, err
		}
		return snapshot.registry, sources, nil
	}
	return workingRuleLayout(repo)
}

func workingRuleLayout(repo string) (*KnowledgeDomainRegistry, map[string][]byte, error) {
	root, err := os.OpenRoot(repo)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = root.Close() }()
	// Git cannot contain the marker below a file or a symlink.
	for _, parent := range []string{"docs", strings.TrimSuffix(docsRulesRoot, "/")} {
		info, err := root.Lstat(parent)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil, nil, nil
		case err != nil:
			return nil, nil, err
		case !info.IsDir():
			return nil, nil, nil
		}
	}
	if _, err := root.Lstat(docsRuleRegistryPath); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	paths := []string{docsRuleRegistryPath}
	for _, name := range []string{strings.TrimSuffix(lawFolderRoot, "/"), knowledgeRegistryPath} {
		if _, err := root.Lstat(name); err == nil {
			paths = append(paths, name)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, nil, err
		}
	}
	layout, err := lawLayoutForPaths(paths)
	if err != nil || layout != docsRuleLayout {
		return nil, nil, err
	}
	registryBytes, err := workingRuleBlob(root, docsRuleRegistryPath)
	if err != nil {
		return nil, nil, err
	}
	registry, err := decodeLawFolderRegistry(registryBytes, layout)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", docsRuleRegistryPath, err)
	}
	var entries []treeEntry
	err = fs.WalkDir(root.FS(), strings.TrimSuffix(docsRulesRoot, "/"), func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		mode, kind := "unknown", "unknown"
		switch {
		case entry.IsDir():
			mode, kind = "040000", "tree"
		case entry.Type().IsRegular():
			mode, kind = "100644", "blob"
		case entry.Type()&fs.ModeSymlink != 0:
			mode, kind = "120000", "blob"
		}
		entries = append(entries, treeEntry{path: name, mode: mode, kind: kind})
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	placements, err := placeLawTree(entries, layout, registry)
	if err != nil {
		return nil, nil, err
	}
	sources := make(map[string][]byte, len(placements))
	_, err = assembleLawSnapshot("", layout, *registry, placements, func(blobs []treeEntry, visit func(treeEntry, []byte) error) (string, error) {
		for _, blob := range blobs {
			content, err := workingRuleBlob(root, blob.path)
			if err != nil {
				return "", err
			}
			if err := visit(blob, content); err != nil {
				return "", err
			}
			sources[blob.path] = content
		}
		return "", nil
	})
	return registry, sources, err
}

func workingRuleBlob(root *os.Root, name string) ([]byte, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: use a regular file", name)
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(io.LimitReader(file, maxGitOutput+1))
	if err == nil && len(content) > maxGitOutput {
		err = fmt.Errorf("%s: shorten the file to at most %d bytes", name, maxGitOutput)
	}
	return content, err
}
