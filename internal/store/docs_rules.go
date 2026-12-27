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
	relative, inside := strings.CutPrefix(entry.path, docsRulesRoot)
	folder, name, nested := strings.Cut(relative, "/")
	if entry.kind == "tree" {
		if !inside {
			return lawFolderPlacement{}, nil // ls-tree also emits the root and its ancestors.
		}
		if _, known := docsRuleHome(registry, folder); !known || nested ||
			!lawFolderRelPathClean([]string{folder}) || folder == "README.md" || entry.path == docsRuleRegistryPath {
			return lawFolderPlacement{}, badDocsRulePlacement(entry.path)
		}
		return lawFolderPlacement{}, nil
	}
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
