package store

import "context"

// Domain-registry consumers (work-context declarations and Domain
// observations) read the committed Domain registry from the same
// knowledgeSourceSetProof every law boundary consumes. The proof is
// established before the caller's transaction opens, because resolving the
// head and reading the committed registry are Git subprocesses the pooled
// connection must never hold. Inside the transaction the consumer
// revalidates the proof's home binding and committed content with the bounded
// small-file checks, then reads the snapshot the proof carries. There is no
// second proof carrier and no Store-held cache (law-folder-authority.md,
// Committed reads).

// EstablishDomainRegistryProof verifies the Product's designated knowledge
// home and returns the context carrying the proof that the Product's
// in-transaction registry consumers revalidate. A proof already in the context
// that binds that home for the Product is reused rather than re-read; the
// transaction revalidates it either way. An unresolvable home, an unreachable
// home, or an invalid committed law folder or registry refuses: a registry
// boundary has no degraded form.
func (s *Store) EstablishDomainRegistryProof(ctx context.Context, productID string) (context.Context, error) {
	if s == nil || s.db == nil {
		return ctx, newFailure(KindUnavailable, "domain_registry", "store is not open", false, "open a store before reading the committed Domain registry")
	}
	home, err := resolveKnowledgeQueryHome(ctx, s.db, productID, "domain_registry")
	if err != nil {
		return ctx, err
	}
	if proof := knowledgeSourceSetProofFrom(ctx); proof != nil && proof.productID == productID && proof.refreshErr == nil && sourceBoundInProof(ctx, home) {
		return ctx, nil
	}
	verified, err := s.establishKnowledgeSourceSetProofAtHomes(ctx, home.HomeProjectID, home.HomeLocatorID, nil)
	if err != nil {
		return ctx, err
	}
	if proof := knowledgeSourceSetProofFrom(verified); proof == nil || proof.productID != productID || !sourceBoundInProof(verified, home) {
		return ctx, newFailure(KindUnavailable, "domain_registry", "the Product's knowledge home "+knowledgeSourceProofKey(home)+" could not be verified", true, "retry once the Product's knowledge home designation is readable")
	}
	return verified, nil
}

// lawSnapshotForProduct returns the committed law-folder snapshot of one
// Product's designated home after revalidating the transaction's proof for
// that home: the designation, the resolved canonical location, and the
// committed law and registry content. It reads only SQL and small files; no
// Git subprocess runs inside the transaction.
func lawSnapshotForProduct(ctx context.Context, q queryer, productID, op string) (*lawFolderSnapshot, error) {
	home, err := resolveKnowledgeQueryHome(ctx, q, productID, op)
	if err != nil {
		return nil, err
	}
	if err := requireKnowledgeSourceSetProof(ctx, q, home.HomeProjectID, home.HomeLocatorID); err != nil {
		return nil, err
	}
	return lawSnapshotForSource(ctx, home, op)
}
