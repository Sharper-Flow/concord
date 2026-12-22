package store

import (
	"encoding/json"
	"testing"
)

// Domain identities of the committed fixture registry. The contract approves
// the Product root and child-alpha; child-unaffected is current but outside
// the approved affected scope; deprecated-domain is not current. Registry and
// Domain staleness are structurally impossible beside the one same-commit
// snapshot.
const (
	workContextTestRoot       = "product-root:product"
	workContextTestChild      = "child-alpha"
	workContextTestUnaffected = "child-unaffected"
	workContextTestDeprecated = "deprecated-domain"
)

// seedWorkContextDomainRegistry commits the Domain registry fixture into the
// workflow law home's repo: the Product root, the affected child, a current
// child outside the approved affected scope, a deprecated child, and the
// committed spec fixture's home Domain. The validator reads the committed
// registry.
func seedWorkContextDomainRegistry(t *testing.T, s *Store) {
	t.Helper()
	registry := KnowledgeDomainRegistry{
		SchemaVersion: "1.0", ProductKey: "product", RootDomainID: "product-root:product",
		Domains: []KnowledgeDomain{
			{DomainID: "product-root:product", Name: "Root", Purpose: "Governs the synthetic Product.", Status: "current", ArchitectureRelations: []KnowledgeArchitectureRelation{}},
			{DomainID: "root", Name: "Root", Purpose: "Fixture root child Domain.", Status: "current", ParentDomainID: "product-root:product", ArchitectureRelations: []KnowledgeArchitectureRelation{}},
			{DomainID: "child", Name: "Child", Purpose: "Fixture child Domain.", Status: "current", ParentDomainID: "product-root:product", ArchitectureRelations: []KnowledgeArchitectureRelation{}},
			{DomainID: workContextTestChild, Name: "Affected child", Purpose: "The approved affected child.", Status: "current", ParentDomainID: "product-root:product", ArchitectureRelations: []KnowledgeArchitectureRelation{}},
			{DomainID: workContextTestUnaffected, Name: "Unaffected", Purpose: "Current outside the approved affected scope.", Status: "current", ParentDomainID: "product-root:product", ArchitectureRelations: []KnowledgeArchitectureRelation{}},
			{DomainID: workContextTestDeprecated, Name: "Deprecated", Purpose: "Retired scope.", Status: "deprecated", ParentDomainID: "product-root:product", ArchitectureRelations: []KnowledgeArchitectureRelation{}},
			{DomainID: "product-root:fixture", Name: "Law fixture home", Purpose: "The committed spec fixture's home Domain.", Status: "current", ParentDomainID: "product-root:product", ArchitectureRelations: []KnowledgeArchitectureRelation{}},
		},
	}
	encoded, err := json.Marshal(registry)
	if err != nil {
		t.Fatal(err)
	}
	var lawRepo string
	if err := s.DatabaseForTesting().QueryRow(`SELECT locator_value FROM project_locators WHERE project_id='project' AND locator_id='workflow-law-locator'`).Scan(&lawRepo); err != nil {
		t.Fatal(err)
	}
	writeKnowledgeFile(t, lawRepo, knowledgeRegistryPath, string(encoded)+"\n")
	commitKnowledgeRepo(t, lawRepo, "work context registry fixture")
}

// workContextFixture is one seeded workflow at a plan frontier with an
// approved Product-changing contract and a committed Domain registry.
type workContextFixture struct {
	store    *Store
	workID   string
	owner    WorkflowActor
	operator WorkflowActor
}
