package store

import (
	"fmt"
	"strings"

	"github.com/sharper-flow/concord/internal/rulefile"
)

func docsRuleDomainFolder(domainID, rootDomainID string) string {
	if domainID == rootDomainID {
		return wholeProductFolder
	}
	return domainID
}

func docsRuleHome(registry KnowledgeDomainRegistry, folder string) (string, bool) {
	if folder == wholeProductFolder {
		return registry.RootDomainID, true
	}
	return folder, folder != registry.RootDomainID && domainRegistryHas(registry, folder)
}

func badDocsRulePlacement(path string) error {
	return newFailure(KindInvalidNoteProof, lawSnapshotOp, "invalid rule placement: "+path, false,
		"place one Markdown rule in docs/rules/<Domain ID>/<name>.md, using whole-product for the root Domain")
}

func docsRuleEntryPlacement(registry KnowledgeDomainRegistry, entry treeEntry) (lawFolderPlacement, error) {
	folder, name, nested := strings.Cut(strings.TrimPrefix(entry.path, docsRulesRoot), "/")
	if !nested && (entry.path == docsRuleRegistryPath || folder == "README.md") {
		return lawFolderPlacement{}, nil
	}
	home, known := docsRuleHome(registry, folder)
	if !nested || !known || !lawFolderRelPathClean([]string{folder, name}) || strings.Contains(name, "/") {
		return lawFolderPlacement{}, badDocsRulePlacement(entry.path)
	}
	if name == "README.md" {
		return lawFolderPlacement{}, nil
	}
	if len(name) <= len(".md") || !strings.HasSuffix(name, ".md") {
		return lawFolderPlacement{}, badDocsRulePlacement(entry.path)
	}
	return lawFolderPlacement{entry: entry, kind: "rule", homeDomainID: home}, nil
}

// Directories with no blobs, or README/registry-shaped directories, must
// obey the layout too. A regular rule can only be a blob one Domain deep.
func validateDocsRuleTree(registry KnowledgeDomainRegistry, entry treeEntry) error {
	if entry.path == strings.TrimSuffix(docsRulesRoot, "/") {
		return nil
	}
	folder := strings.TrimPrefix(entry.path, docsRulesRoot)
	if _, ok := docsRuleHome(registry, folder); !ok || strings.Contains(folder, "/") ||
		!lawFolderRelPathClean([]string{folder}) || folder == "README.md" || entry.path == docsRuleRegistryPath {
		return badDocsRulePlacement(entry.path)
	}
	return nil
}

func loadDocsRuleRecord(registry KnowledgeDomainRegistry, placement lawFolderPlacement, content []byte) (KnowledgeRecord, error) {
	header, err := rulefile.Parse(content)
	if err != nil {
		return KnowledgeRecord{}, wrapFailure(KindInvalidNoteProof, lawSnapshotOp,
			"invalid rule header in "+placement.entry.path+": "+err.Error(), false,
			"correct the rule header in "+placement.entry.path, err)
	}
	tier := "derived"
	if header.ChangeBy == "operator" {
		tier = "operator"
	}
	record := KnowledgeRecord{
		ID: header.ID, Kind: placement.kind, Title: header.Title,
		HomeDomainID: placement.homeDomainID, AppliesToDomainIDs: header.AlsoBinds,
		Authority: KnowledgeAuthority{Tier: tier},
	}
	setCommittedLawFields(&record, placement, content)
	if err := validateLawHome(record, registry); err != nil {
		return KnowledgeRecord{}, lawFileFailure(record.Path, err)
	}
	for _, domainID := range record.AppliesToDomainIDs {
		if !domainRegistryHas(registry, domainID) {
			return KnowledgeRecord{}, newFailure(KindInvalidNoteProof, lawSnapshotOp,
				fmt.Sprintf("rule also-binds names unknown Domain %q: %s", domainID, record.Path),
				false, "name only Domains declared in "+docsRuleRegistryPath)
		}
	}
	return record, nil
}
