package store

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"sort"
	"strings"

	"github.com/sharper-flow/concord/internal/agentcontract"
)

// Bounded Product → Domain reads navigate current Domains, their current law,
// and typed architecture relations. Every read resolves the Product's
// designated git home and reads the independent Domain registry and the law
// folder at one explicit commit into an immutable snapshot before answering;
// a Product without a readable committed registry refuses rather than
// returning an empty page.

const (
	domainListDefaultLimit = 20
	domainListMaxLimit     = 100
)

// DomainRegistryView is the authority watermark every Domain read carries: it
// names the committed registry the answer came from, so callers can distinguish
// authoritative-empty (registry present, no matching rows) from absent
// (no registry at all, a typed refusal).
type DomainRegistryView struct {
	ProductID     string `json:"product_id"`
	ProductKey    string `json:"product_key"`
	RootDomainID  string `json:"root_domain_id"`
	ContentHash   string `json:"content_hash"`
	ScannedCommit string `json:"scanned_commit_oid"`
}

type DomainSummary struct {
	DomainID   string `json:"domain_id"`
	Name       string `json:"name"`
	Purpose    string `json:"purpose"`
	ParentID   string `json:"parent_domain_id,omitempty"`
	Status     string `json:"status"`
	HomeDomain bool   `json:"home_domain"`
}

type DomainListRequest struct {
	Product string
	Limit   int
	Cursor  string
}

type DomainListResult struct {
	ResultMeta
	Registry *DomainRegistryView `json:"registry"`
	Domains  []DomainSummary     `json:"domains"`
}

type DomainLawRecord struct {
	LawID         string   `json:"law_id"`
	Kind          string   `json:"kind"`
	Title         string   `json:"title"`
	Path          string   `json:"path"`
	ContentHash   string   `json:"content_hash"`
	AppliesTo     []string `json:"applies_to,omitempty"`
	ScannedCommit string   `json:"scanned_commit_oid"`
}

type DomainRelationView struct {
	Kind          string   `json:"kind"`
	SourceDomain  string   `json:"source_domain_id"`
	TargetDomain  string   `json:"target_domain_id"`
	State         string   `json:"state"`
	GoverningLaws []string `json:"governing_law_ids"`
}

type DomainDetailRequest struct {
	Product string
	Domain  string
}

type DomainDetailResult struct {
	ResultMeta
	Registry     *DomainRegistryView  `json:"registry"`
	Domain       DomainSummary        `json:"domain"`
	CurrentLaw   []DomainLawRecord    `json:"current_law"`
	Relations    []DomainRelationView `json:"relations"`
	Observations []DomainObservation  `json:"observations"`
	RuleOmission *DomainRuleOmission  `json:"-"`
}

// DomainRuleOmission describes the omitted suffix of a docs-layout rule list.
type DomainRuleOmission struct {
	Returned int
	Total    int
	Readme   string
}

// DomainListPayload excludes ResultMeta's envelope fields from the closed payload.
type DomainListPayload struct {
	Registry *DomainRegistryView `json:"registry"`
	Domains  []DomainSummary     `json:"domains"`
}

func NewDomainListPayload(result DomainListResult) DomainListPayload {
	return DomainListPayload{Registry: result.Registry, Domains: sliceOrEmpty(result.Domains)}
}

type DomainDetailPayload struct {
	Registry     *DomainRegistryView  `json:"registry"`
	Domain       DomainSummary        `json:"domain"`
	CurrentLaw   []DomainLawRecord    `json:"current_law"`
	Relations    []DomainRelationView `json:"relations"`
	Observations []DomainObservation  `json:"observations"`
}

func NewDomainDetailPayload(result DomainDetailResult) DomainDetailPayload {
	return DomainDetailPayload{Registry: result.Registry, Domain: result.Domain, CurrentLaw: sliceOrEmpty(result.CurrentLaw), Relations: sliceOrEmpty(result.Relations), Observations: sliceOrEmpty(result.Observations)}
}

// sliceOrEmpty renders an absent collection as an empty JSON array. Every
// Domain read schema requires its collections, so a nil slice would marshal to
// null and be refused.
func sliceOrEmpty[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}

// loadDomainSnapshot resolves the Product's designated git home and reads the
// committed law folder and Domain registry at its explicit head commit. It
// runs on the pool, never inside a transaction: the reads are git
// subprocesses the pool lock must never hold.
func (s *Store) loadDomainSnapshot(ctx context.Context, productID, op string) (*lawFolderSnapshot, KnowledgeDomainRegistry, error) {
	home, err := resolveKnowledgeQueryHome(ctx, s.db, productID, op)
	if err != nil {
		return nil, KnowledgeDomainRegistry{}, err
	}
	snapshot, err := loadLawFolderSnapshotAtHome(ctx, home)
	if err != nil {
		return nil, KnowledgeDomainRegistry{}, err
	}
	registry, err := snapshot.Registry()
	if err != nil {
		return nil, KnowledgeDomainRegistry{}, err
	}
	return snapshot, registry, nil
}

// domainRegistryView projects the snapshot's committed registry into the
// authority watermark the Domain reads carry.
func domainRegistryView(snapshot *lawFolderSnapshot, registry KnowledgeDomainRegistry, productID string) *DomainRegistryView {
	return &DomainRegistryView{
		ProductID:     productID,
		ProductKey:    registry.ProductKey,
		RootDomainID:  registry.RootDomainID,
		ContentHash:   domainRegistryContentHash(registry),
		ScannedCommit: snapshot.CommitOID(),
	}
}

// domainRegistryStatus applies the registry's status default: a registry
// entry without an authored status is current.
func domainRegistryStatus(status string) string {
	if status == "" {
		return "current"
	}
	return status
}

// domainRegistryRelationState applies the registry's state default: a
// relation without an authored state is active.
func domainRegistryRelationState(state string) string {
	if state == "" {
		return "active"
	}
	return state
}

// QueryDomainList returns every current Domain for a Product in the bounded
// page order (name, domain_id). Deprecated Domains stay out of the
// default view; they remain reachable through registry history.
func (s *Store) QueryDomainList(ctx context.Context, req DomainListRequest) (DomainListResult, error) {
	var out DomainListResult
	if s == nil || s.db == nil {
		return out, newFailure(KindUnavailable, "C22.DomainList", "store is not open", false, "open a store before reading Domains")
	}
	// Read the watermark before the home resolves, so a write between the two
	// leaves the continuation cursor stale rather than vouching for unseen state.
	watermark, err := storeRevision(ctx, s.db)
	if err != nil {
		return out, err
	}
	snapshot, committed, err := s.loadDomainSnapshot(ctx, req.Product, "C22.DomainList")
	if err != nil {
		return out, err
	}
	out, err = queryDomainList(req, snapshot, committed)
	if err != nil {
		return out, err
	}
	out.SourceVersionWatermark = watermark
	return out, nil
}

func queryDomainList(req DomainListRequest, snapshot *lawFolderSnapshot, committed KnowledgeDomainRegistry) (DomainListResult, error) {
	var out DomainListResult
	registry := domainRegistryView(snapshot, committed, req.Product)
	limit := req.Limit
	if limit == 0 {
		limit = domainListDefaultLimit
	}
	if limit < 1 || limit > domainListMaxLimit {
		return out, newFailure(KindInvalidFilter, "C22.DomainList", "Domain list limit is out of bounds", false, "use a limit between 1 and 100")
	}
	cursorName, cursorID, cursorCommit, err := decodeDomainCursor(req.Cursor)
	if err != nil {
		return out, err
	}
	if req.Cursor != "" && cursorCommit != snapshot.CommitOID() {
		return out, newFailure(KindInvalidCursor, "C22.DomainList", "Domain registry commit changed since the first page", false, "restart_query")
	}
	current := currentSnapshotDomains(committed)
	sort.Slice(current, func(i, j int) bool {
		if current[i].Name != current[j].Name {
			return current[i].Name < current[j].Name
		}
		return current[i].DomainID < current[j].DomainID
	})
	out.Domains = []DomainSummary{}
	for _, domain := range current {
		if cursorName != "" && !(domain.Name > cursorName || domain.Name == cursorName && domain.DomainID > cursorID) {
			continue
		}
		domain.HomeDomain = domain.DomainID == registry.RootDomainID
		out.Domains = append(out.Domains, domain)
		if len(out.Domains) > limit {
			break
		}
	}
	if len(out.Domains) > limit {
		out.Domains = out.Domains[:limit]
		last := out.Domains[len(out.Domains)-1]
		next := encodeDomainCursor(last.Name, last.DomainID, snapshot.CommitOID())
		out.NextCursor = &next
	}
	out.Registry = registry
	return out, nil
}

// currentSnapshotDomains lists the committed registry's current Domains in
// registry order with the status default applied.
func currentSnapshotDomains(registry KnowledgeDomainRegistry) []DomainSummary {
	out := make([]DomainSummary, 0, len(registry.Domains))
	for _, domain := range registry.Domains {
		status := domainRegistryStatus(domain.Status)
		if status != "current" {
			continue
		}
		out = append(out, DomainSummary{DomainID: domain.DomainID, Name: domain.Name, Purpose: domain.Purpose, ParentID: domain.ParentDomainID, Status: status})
	}
	return out
}

func decodeDomainCursor(cursor string) (string, string, string, error) {
	if cursor == "" {
		return "", "", "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(cursor)
	if err != nil {
		return "", "", "", newFailure(KindInvalidFilter, "C22", "Domain cursor is malformed", false, "continue from the previous page cursor")
	}
	parts := strings.Split(string(raw), "\x1f")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return "", "", "", newFailure(KindInvalidFilter, "C22", "Domain cursor is malformed", false, "continue from the previous page cursor")
	}
	return parts[0], parts[1], parts[2], nil
}

func encodeDomainCursor(name, id, commit string) string {
	return base64.StdEncoding.EncodeToString([]byte(name + "\x1f" + id + "\x1f" + commit))
}

// QueryDomainDetail returns one Domain with its current law page and typed
// architecture relations. Superseded law is absent from the default view; the
// applicability fan-out names the other Domains each current law reaches.
func (s *Store) QueryDomainDetail(ctx context.Context, req DomainDetailRequest) (DomainDetailResult, error) {
	var out DomainDetailResult
	if s == nil || s.db == nil {
		return out, newFailure(KindUnavailable, "C22.DomainDetail", "store is not open", false, "open a store before reading Domains")
	}
	snapshot, committed, err := s.loadDomainSnapshot(ctx, req.Product, "C22.DomainDetail")
	if err != nil {
		return out, err
	}
	return queryDomainDetail(ctx, s.db, req, snapshot, committed)
}

func queryDomainDetail(ctx context.Context, q queryer, req DomainDetailRequest, snapshot *lawFolderSnapshot, committed KnowledgeDomainRegistry) (DomainDetailResult, error) {
	var out DomainDetailResult
	registry := domainRegistryView(snapshot, committed, req.Product)
	summary, err := domainExistsCurrent(committed, req.Domain)
	if err != nil {
		return out, err
	}
	summary.HomeDomain = summary.DomainID == registry.RootDomainID
	out.Domain = summary
	out.Registry = registry
	out.CurrentLaw = []DomainLawRecord{}
	out.Relations = []DomainRelationView{}

	for _, record := range snapshotOrderedList(snapshot) {
		if record.HomeDomainID != req.Domain {
			continue
		}
		out.CurrentLaw = append(out.CurrentLaw, DomainLawRecord{
			LawID:         record.ID,
			Kind:          record.Kind,
			Title:         record.Title,
			Path:          record.Path,
			ContentHash:   record.SHA256,
			AppliesTo:     orderedStrings(record.AppliesToDomainIDs),
			ScannedCommit: snapshot.CommitOID(),
		})
	}

	seenRelation := map[string]bool{}
	for _, domain := range committed.Domains {
		for _, relation := range domain.ArchitectureRelations {
			if domain.DomainID != req.Domain && relation.TargetDomainID != req.Domain {
				continue
			}
			key := domain.DomainID + "\x00" + relation.Kind + "\x00" + relation.TargetDomainID
			if seenRelation[key] {
				continue
			}
			seenRelation[key] = true
			out.Relations = append(out.Relations, DomainRelationView{
				Kind:         relation.Kind,
				SourceDomain: domain.DomainID,
				TargetDomain: relation.TargetDomainID,
				State:        domainRegistryRelationState(relation.State),
				// The detail contract renders a law-free relation as an empty
				// array, never null.
				GoverningLaws: append([]string{}, orderedStrings(relation.GoverningLawIDs)...),
			})
		}
	}
	sort.Slice(out.Relations, func(i, j int) bool {
		left, right := out.Relations[i], out.Relations[j]
		if left.Kind != right.Kind {
			return left.Kind < right.Kind
		}
		if left.SourceDomain != right.SourceDomain {
			return left.SourceDomain < right.SourceDomain
		}
		return left.TargetDomain < right.TargetDomain
	})

	// The open observations join the existing Domain surface, so
	// the operator meets them where the next decision about the Domain is
	// made. They are not authority — the result stays authoritative on law and
	// relations, and an observation satisfies nothing.
	observations, err := observationsForDomain(ctx, q, req.Product, req.Domain, DomainObservationOpenWindow)
	if err != nil {
		return out, err
	}
	out.Observations = observations
	if snapshot.layout == docsRuleLayout {
		if err := boundDomainDetailRules(&out); err != nil {
			return out, err
		}
	}
	return out, nil
}

// Leave space for the envelope and the omission notice. The exact bytes of
// the registry, Domain, relations and observations come out of the remaining
// payload budget before allocating any of it to the rules.
const domainDetailPayloadBudget = agentcontract.MaxResultEnvelopeBytes - 4096

func boundDomainDetailRules(out *DomainDetailResult) error {
	payload := NewDomainDetailPayload(*out)
	rules := payload.CurrentLaw
	payload.CurrentLaw = []DomainLawRecord{}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	remaining := domainDetailPayloadBudget - len(raw)
	for i, rule := range rules {
		raw, err := json.Marshal(rule)
		if err != nil {
			return err
		}
		remaining -= len(raw)
		if i > 0 {
			remaining-- // separator in current_law
		}
		if remaining < 0 {
			out.CurrentLaw = rules[:i]
			out.RuleOmission = &DomainRuleOmission{
				Returned: i, Total: len(rules),
				Readme: docsRulesRoot + docsRuleDomainFolder(out.Domain.DomainID, out.Registry.RootDomainID) + "/README.md",
			}
			break
		}
	}
	return nil
}

// snapshotOrderedList lists the snapshot's laws in the stable (kind, law_id)
// order the detail page projects.
func snapshotOrderedList(snapshot *lawFolderSnapshot) []KnowledgeRecord {
	records := make([]KnowledgeRecord, 0, len(snapshot.LawIDs()))
	for _, id := range snapshot.LawIDs() {
		record, _ := snapshot.Law(id)
		records = append(records, record)
	}
	sort.Slice(records, func(i, j int) bool {
		if records[i].Kind != records[j].Kind {
			return records[i].Kind < records[j].Kind
		}
		return records[i].ID < records[j].ID
	})
	return records
}

// domainExistsCurrent resolves one current Domain from the committed
// registry. A deprecated or unknown Domain returns a typed refusal.
func domainExistsCurrent(registry KnowledgeDomainRegistry, domain string) (DomainSummary, error) {
	var summary DomainSummary
	for _, entry := range registry.Domains {
		if entry.DomainID != domain {
			continue
		}
		summary = DomainSummary{DomainID: entry.DomainID, Name: entry.Name, Purpose: entry.Purpose, ParentID: entry.ParentDomainID, Status: domainRegistryStatus(entry.Status)}
		break
	}
	if summary.DomainID == "" {
		return summary, newFailure(KindUnknownDomain, "domain_read", "Domain does not exist in the Product registry", false, "read the Domain list for the current registry before requesting detail")
	}
	if summary.Status != "current" {
		return summary, newFailure(KindUnknownDomain, "domain_read", "Domain is deprecated in the current registry", false, "read current Domains only; deprecated Domains remain historical")
	}
	return summary, nil
}
