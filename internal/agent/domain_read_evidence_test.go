package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/agentcontract"
	"github.com/sharper-flow/concord/internal/pm1fixture"
	"github.com/sharper-flow/concord/internal/store"
)

// singleDomainRootID mirrors the accepted registry shape: Concord is a
// single-Domain Product whose one root Domain has no children, so the
// architecture relation set is legitimately empty.
const singleDomainRootID = pm1fixture.SingleDomainRootID

// domainEvidenceFixture seeds a store carrying the real single-Domain registry
// shape: one root Domain in a committed Domain registry, one accepted decision
// homed to it, and two nonterminal contracts bound to it. The registry and law
// are committed in the Product's designated knowledge home, so the reads under
// test resolve them the way production does.
func domainEvidenceFixture(t *testing.T) (*store.Store, *Service, CallEnvelope) {
	t.Helper()
	ctx := context.Background()
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"product_read"})

	if err := pm1fixture.SeedWorkItem(ctx, s, "project-1", "work-2", "Second work", 2); err != nil {
		t.Fatal(err)
	}
	options := pm1fixture.DomainEvidenceOptions{Dir: t.TempDir(), ProductID: "product-1", ProjectID: "project-1", LocatorID: "domain-evidence-locator", WorkIDs: []string{"work-1", "work-2"}}
	if err := pm1fixture.SeedDomainEvidence(ctx, s, options); err != nil {
		t.Fatal(err)
	}

	return s, service, mutationEnvelope(grant, scopeVersionForProject(t, s, "project-1"))
}

// domainRegistryAbsentFixture seeds the same in-scope Product without a
// committed Domain registry, which is the state the read surface must keep
// distinguishable from an authoritative empty answer.
func domainRegistryAbsentFixture(t *testing.T) (*store.Store, *Service, CallEnvelope) {
	t.Helper()
	s, service, grant, _ := mutationDispatchFixture(t, []agentcontract.Capability{"product_read"})
	return s, service, mutationEnvelope(grant, scopeVersionForProject(t, s, "project-1"))
}

// domainRead dispatches one concord_domain read across the agent plane and
// requires it to succeed, so every caller asserts against a real envelope.
func domainRead(t *testing.T, s *store.Store, service *Service, env CallEnvelope, operation, input string) agentcontract.Envelope {
	t.Helper()
	response, err := Dispatch(context.Background(), s, service, InvokeRequest{Tool: "concord_domain", Operation: operation, Input: json.RawMessage(input)}, env)
	if err != nil {
		t.Fatalf("concord_domain.%s dispatch: %v", operation, err)
	}
	if response.Outcome != agentcontract.OutcomeOK {
		t.Fatalf("concord_domain.%s outcome=%s error=%#v", operation, response.Outcome, response.Error)
	}
	return response
}

// assertAuthoritativeCoverage checks the registry commit the answer covers.
func assertAuthoritativeCoverage(t *testing.T, response agentcontract.Envelope, operation string) store.DomainRegistryView {
	t.Helper()
	var payload struct {
		Registry *store.DomainRegistryView `json:"registry"`
	}
	if err := json.Unmarshal(response.Result, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Registry == nil {
		t.Fatalf("concord_domain.%s omitted the registry coverage watermark: %s", operation, response.Result)
	}
	if payload.Registry.RootDomainID != singleDomainRootID || payload.Registry.ProductKey != "concord" {
		t.Fatalf("concord_domain.%s registry identity = %#v", operation, payload.Registry)
	}
	if !strings.HasPrefix(payload.Registry.ContentHash, "sha256:") || payload.Registry.ScannedCommit == "" {
		t.Fatalf("concord_domain.%s coverage watermark is not Git-anchored: %#v", operation, payload.Registry)
	}
	return *payload.Registry
}

// Element 1: bounded Domain identity. The list read names the Product's current
// Domains, flags the architectural home, and carries authority plus coverage.
func TestAgentDomainListReturnsBoundedIdentityWithAuthorityAndCoverage(t *testing.T) {
	t.Parallel()
	s, service, env := domainEvidenceFixture(t)
	response := domainRead(t, s, service, env, "list", `{"product_id":"product-1","page":{"cursor":null,"limit":20}}`)
	assertAuthoritativeCoverage(t, response, "list")

	var payload struct {
		Domains []store.DomainSummary `json:"domains"`
	}
	if err := json.Unmarshal(response.Result, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Domains) != 1 {
		t.Fatalf("single-Domain Product listed %d Domains: %#v", len(payload.Domains), payload.Domains)
	}
	only := payload.Domains[0]
	if only.DomainID != singleDomainRootID || only.Name != "Concord" || only.Purpose != "Product law" {
		t.Fatalf("Domain identity is not the seeded root: %#v", only)
	}
	if !only.HomeDomain || only.Status != "current" || only.ParentID != "" {
		t.Fatalf("root Domain is not reported as the current parentless home: %#v", only)
	}
}

func TestAgentDomainListFollowsCursor(t *testing.T) {
	t.Parallel()
	s, service, env := domainEvidenceFixture(t)
	var repo string
	if err := s.DatabaseForTesting().QueryRow(`SELECT locator_value FROM project_locators WHERE locator_id = 'domain-evidence-locator'`).Scan(&repo); err != nil {
		t.Fatal(err)
	}
	const childID = "child-domain"
	registry := store.KnowledgeDomainRegistry{
		SchemaVersion: "1.0", ProductKey: "concord", RootDomainID: singleDomainRootID,
		Domains: []store.KnowledgeDomain{
			{DomainID: singleDomainRootID, Name: "Concord", Purpose: "Product law", Status: "current", ArchitectureRelations: []store.KnowledgeArchitectureRelation{}},
			{DomainID: childID, Name: "Child", Purpose: "Child work", Status: "current", ParentDomainID: singleDomainRootID, ArchitectureRelations: []store.KnowledgeArchitectureRelation{}},
		},
	}
	if err := pm1fixture.WriteDomainRegistry(repo, registry); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, "add", "--", ".")
	gitRun(t, repo, "commit", "--quiet", "-m", "add child Domain")

	seen := map[string]int{}
	var cursor *string
	for page := 0; page < 3; page++ {
		input, err := json.Marshal(map[string]any{"product_id": "product-1", "page": map[string]any{"limit": 1, "cursor": cursor}})
		if err != nil {
			t.Fatal(err)
		}
		response := domainRead(t, s, service, env, "list", string(input))
		var payload struct {
			Domains []store.DomainSummary `json:"domains"`
		}
		if err := json.Unmarshal(response.Result, &payload); err != nil {
			t.Fatal(err)
		}
		if len(payload.Domains) != 1 {
			t.Fatalf("page %d contains %d Domains, want 1", page+1, len(payload.Domains))
		}
		seen[payload.Domains[0].DomainID]++
		cursor = response.NextCursor
		if cursor == nil {
			if len(seen) != 2 || seen[singleDomainRootID] != 1 || seen[childID] != 1 {
				t.Fatalf("Domain counts = %v, want each seeded Domain once", seen)
			}
			return
		}
	}
	t.Fatalf("Domain walk did not end: counts=%v cursor=%q", seen, *cursor)
}

// Elements 2, 5 and 6: current law, its Git evidence, and decision records.
// Only law committed in the current law folder is returned.
func TestAgentDomainDetailReturnsCurrentLawDecisionsAndGitEvidence(t *testing.T) {
	t.Parallel()
	s, service, env := domainEvidenceFixture(t)
	response := domainRead(t, s, service, env, "detail", `{"product_id":"product-1","domain_id":"`+singleDomainRootID+`"}`)
	registry := assertAuthoritativeCoverage(t, response, "detail")

	var payload struct {
		Domain     store.DomainSummary     `json:"domain"`
		CurrentLaw []store.DomainLawRecord `json:"current_law"`
	}
	if err := json.Unmarshal(response.Result, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Domain.DomainID != singleDomainRootID || !payload.Domain.HomeDomain {
		t.Fatalf("detail identity is not the seeded home Domain: %#v", payload.Domain)
	}
	if len(payload.CurrentLaw) != 1 {
		t.Fatalf("current law = %d records, want the one accepted decision: %#v", len(payload.CurrentLaw), payload.CurrentLaw)
	}
	law := payload.CurrentLaw[0]
	if law.LawID != "CD-0041" {
		t.Fatalf("current law is not the accepted seeded decision: %#v", law)
	}
	if law.Kind != "decision" || law.Title != "Domain authority" {
		t.Fatalf("decision record is not typed as a decision: %#v", law)
	}
	if law.Path != ".concord/law/decisions/CD-0041.md" {
		t.Fatalf("law path = %q", law.Path)
	}
	if law.ContentHash != pm1fixture.ContentDigest(pm1fixture.DomainEvidenceLawBody) {
		t.Fatalf("law evidence hash does not match the committed blob: %#v", law)
	}
	if law.ScannedCommit == "" || law.ScannedCommit != registry.ScannedCommit {
		t.Fatalf("law evidence commit %q is not the registry's scanned commit %q", law.ScannedCommit, registry.ScannedCommit)
	}
	// Law record validation refuses a law whose applicability repeats its own
	// home, so a single-Domain Product has no fan-out beyond the home Domain
	// that carries the law. The read reports that as an empty set, not as a
	// missing answer.
	if len(law.AppliesTo) != 0 {
		t.Fatalf("single-Domain law reported applicability beyond its home: %#v", law.AppliesTo)
	}
}

func TestAgentDomainDetailFitsLargestRulePrefix(t *testing.T) {
	t.Parallel()
	s, service, env := domainEvidenceFixture(t)
	var repo string
	if err := s.DatabaseForTesting().QueryRow(`SELECT normalized_value FROM project_locators WHERE locator_id='domain-evidence-locator'`).Scan(&repo); err != nil {
		t.Fatal(err)
	}
	const rulesPath = "docs/rules/whole-product"
	const total = 300
	if err := os.MkdirAll(filepath.Join(repo, rulesPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(repo, ".concord/docs/knowledge/domain-registry.json"), filepath.Join(repo, "docs/rules/subjects.json")); err != nil {
		t.Fatal(err)
	}
	runRuntimeGit(t, repo, "rm", "-r", ".concord/law")
	ruleBody := func(i int) string {
		return fmt.Sprintf("---\n{\"id\":\"r-%06d\",\"title\":\"Example rule\",\"kind\":\"current\",\"change-by\":\"agent\"}\n---\n\nSynthetic rule.\n", i)
	}
	for i := range total {
		path := filepath.Join(repo, rulesPath, fmt.Sprintf("r-%06d.md", i))
		if err := os.WriteFile(path, []byte(ruleBody(i)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runRuntimeGit(t, repo, "add", "-A")
	runRuntimeGit(t, repo, "commit", "-m", "synthetic rule layout")

	response := domainRead(t, s, service, env, "detail", `{"product_id":"product-1","domain_id":"`+singleDomainRootID+`"}`)
	raw, err := json.Marshal(response)
	if err != nil || len(raw) > agentcontract.MaxResultEnvelopeBytes {
		t.Fatalf("Domain detail envelope size = %d, error = %v", len(raw), err)
	}
	var payload store.DomainDetailPayload
	if err := json.Unmarshal(response.Result, &payload); err != nil {
		t.Fatal(err)
	}
	count := len(payload.CurrentLaw)
	if count == 0 || count >= total {
		t.Fatalf("Domain detail returned %d rules, want a nonempty proper prefix of %d", count, total)
	}
	for i, rule := range payload.CurrentLaw {
		if rule.Kind != "rule" || rule.LawID != fmt.Sprintf("r-%06d", i) {
			t.Fatalf("unexpected rule at position %d: %+v", i, rule)
		}
	}
	if len(response.Omissions) != 1 || response.Omissions[0].Kind != "domain_rules_truncated" {
		t.Fatalf("omissions = %+v", response.Omissions)
	}
	notice := &response.Omissions[0]
	if notice.Details["returned"] != count || notice.Details["total"] != total || notice.Details["readme"] != rulesPath+"/README.md" {
		t.Fatalf("omission = %+v, returned %d rules", notice, count)
	}
	nextID := fmt.Sprintf("r-%06d", count)
	payload.CurrentLaw = append(payload.CurrentLaw, store.DomainLawRecord{
		LawID: nextID, Kind: "rule", Title: "Example rule", Path: rulesPath + "/" + nextID + ".md",
		ContentHash: pm1fixture.ContentDigest(ruleBody(count)), ScannedCommit: payload.Registry.ScannedCommit,
	})
	response.Result, err = json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	notice.Details["returned"] = count + 1
	size, err := readEnvelopeSize(response)
	if err != nil || size <= agentcontract.MaxResultEnvelopeBytes {
		t.Fatalf("one more rule produces %d bytes (error %v); returned prefix is not maximal", size, err)
	}
}

// Element 3, and the defect this row exists for. A single-Domain Product has no
// architecture relations because a self-edge is refused by schema, so the read
// must report an authoritative empty set. The contrast case proves the surface
// distinguishes that from a Product with no committed registry, which is a
// typed error carrying no authority and no coverage at all.
func TestAgentDomainRelationsAreAuthoritativeEmptyNotUnavailable(t *testing.T) {
	t.Parallel()
	s, service, env := domainEvidenceFixture(t)
	response := domainRead(t, s, service, env, "detail", `{"product_id":"product-1","domain_id":"`+singleDomainRootID+`"}`)
	registry := assertAuthoritativeCoverage(t, response, "detail")

	var payload struct {
		CurrentLaw []store.DomainLawRecord     `json:"current_law"`
		Relations  *[]store.DomainRelationView `json:"relations"`
	}
	if err := json.Unmarshal(response.Result, &payload); err != nil {
		t.Fatal(err)
	}
	// Non-vacuity: the same envelope carries seeded law and a Git-anchored
	// registry, so the empty relation set is a read of populated state.
	if len(payload.CurrentLaw) != 1 || registry.ContentHash == "" {
		t.Fatalf("relation emptiness was read from an unpopulated registry: law=%#v registry=%#v", payload.CurrentLaw, registry)
	}
	if payload.Relations == nil {
		t.Fatalf("relations key is absent; an authoritative empty set must be an explicit empty array: %s", response.Result)
	}
	if len(*payload.Relations) != 0 {
		t.Fatalf("single-Domain Product reported %d architecture relations: %#v", len(*payload.Relations), *payload.Relations)
	}
	if response.Error != nil {
		t.Fatalf("empty relation set surfaced as an error: %#v", response.Error)
	}

	// The contrast: the same in-scope Product, with no committed registry,
	// cannot answer at all. Reusing the Product keeps grant scope satisfied, so
	// the difference measured here is registry coverage and nothing else.
	absentStore, absentService, absentEnv := domainRegistryAbsentFixture(t)
	absent, err := Dispatch(context.Background(), absentStore, absentService, InvokeRequest{Tool: "concord_domain", Operation: "detail", Input: json.RawMessage(`{"product_id":"product-1","domain_id":"` + singleDomainRootID + `"}`)}, absentEnv)
	if err != nil {
		t.Fatal(err)
	}
	if absent.Outcome == agentcontract.OutcomeOK {
		t.Fatalf("absent registry answered as if authoritative: %s", absent.Result)
	}
	if absent.Error == nil || absent.Error.Kind != "unknown_scope" {
		t.Fatalf("absent registry was not typed as an unresolvable scope: %#v", absent.Error)
	}
	if len(absent.Result) != 0 {
		t.Fatalf("absent registry returned a result body: %s", absent.Result)
	}
	// Both answers are authoritative statements about the Product; a typed
	// "no registry" is as authoritative as an empty relation set. Coverage is
	// what separates them: only a committed registry yields a watermark, so
	// an empty relation set can never be mistaken for an unreadable one.
	if response.Outcome == absent.Outcome {
		t.Fatalf("authoritative-empty and absent-registry share outcome %q", response.Outcome)
	}
	var absentPayload struct {
		Registry *store.DomainRegistryView `json:"registry"`
	}
	_ = json.Unmarshal(absent.Result, &absentPayload)
	if absentPayload.Registry != nil {
		t.Fatalf("absent registry reported coverage: %#v", absentPayload.Registry)
	}
	if registry.ContentHash == "" {
		t.Fatal("the authoritative-empty answer carried no coverage watermark to contrast against")
	}

	// The list read takes no Domain argument, so it cannot fail for any reason
	// except missing registry coverage. If an absent registry degraded to
	// an empty view it would answer OK here with an empty Domain set, which is
	// byte-for-byte the shape a genuinely empty registry would produce. Refusing
	// that answer is what keeps authoritative-empty and unreadable distinct.
	absentList, err := Dispatch(context.Background(), absentStore, absentService, InvokeRequest{Tool: "concord_domain", Operation: "list", Input: json.RawMessage(`{"product_id":"product-1","page":{"cursor":null,"limit":20}}`)}, absentEnv)
	if err != nil {
		t.Fatal(err)
	}
	if absentList.Outcome == agentcontract.OutcomeOK {
		t.Fatalf("absent registry answered the Domain list as if it were an authoritative empty Product: %s", absentList.Result)
	}
	if absentList.Error == nil || absentList.Error.Kind != "unknown_scope" {
		t.Fatalf("absent registry was not typed at the Domain list: %#v", absentList.Error)
	}
	if len(absentList.Result) != 0 {
		t.Fatalf("absent registry returned a Domain list body: %s", absentList.Result)
	}
}
