---
{
  "id": "CD-0134",
  "title": "The agent surface splits by authority boundary",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "agent-surface",
  "applies_to_domain_ids": [
    "agent-adapter",
    "agent-call-boundary",
    "agent-contract",
    "agent-evolution"
  ],
  "law_relations": [
    {
      "kind": "refines",
      "target_id": "CD-0222"
    },
    {
      "kind": "refines",
      "target_id": "CD-0060"
    },
    {
      "kind": "refines",
      "target_id": "TS2"
    },
    {
      "kind": "refines",
      "target_id": "TS8"
    },
    {
      "kind": "refines",
      "target_id": "TS9"
    }
  ]
}
---
# CD-0134: The agent surface splits by authority boundary

- **Status:** Accepted
- **Date:** 2026-09-12
- **Scope:** Agent-surface Domain granularity, agent-surface law homing, and the registry migration
- **Approval:** The operator approved this bounded decision objective in Concord work-2e8afff1f907a403561806e5; this record states the resulting decision.
- **Related:** CD-0005, CD-0222 D2–D4 and D9, CD-0060 D1 and D4–D6, CD-0082, TS1–TS6, agent-result-envelope, and TS8–TS9
- **Preserves:** One-home law, non-empty Domains, Git registry authority, the static generated agent surface, and demand-driven migration

## Context

The agent surface spans tool contracts, call context, transport, results,
evolution and evidence.

The agent-surface records describe distinct contract boundaries. Native Task execution
is host-owned under CD-0242 D6.

The current Domain is valid, but it is too broad for precise law and work placement. A split must improve authority and navigation without turning each document into a Domain.

TS2 already names the material boundaries for tool granularity. Those boundaries also provide evidence for Domain decomposition when they describe stable ownership, invariants, and architectural contracts.

## Decision

### D1. A Domain earns a split by a proved boundary

A proposed child Domain earns a registry entry only when all of these conditions hold:

1. It owns a stable purpose, behavior, invariant set, and architectural contract.
2. It has a material boundary in authority, transaction, consequence, approval, retry, recovery, output, or caller intent.
3. At least one current law record homes there at enactment. An empty child is not permitted.
4. The boundary gives an agent a distinct and useful law or work browse path.
5. Every affected law and work footprint has one explicit destination in the migration.

A document title, repository path, package, shared entity, or implementation language does not earn a split. A specification boundary is evidence, not an automatic Domain boundary.

The rule rejects a split when the proposed child has no current law, no distinct authority or recovery behavior, or no useful browse distinction. It also rejects a split that creates duplicate homes or an inferred compatibility layer.

### D2. The agent-surface Domain becomes a parent with five children

`agent-surface` remains a current parent Domain for cross-surface architecture. Its purpose narrows to the composition and concordance of the child boundaries.

The registry adds these current children under `agent-surface`:

| Domain | Boundary | Primary law records |
|---|---|---|
| `agent-contract` | Agent jobs, granularity, read intents, mutation intents, and operation contracts | TS1, TS2, TS3, TS4, CD-0038, CD-0069, CD-0113 |
| `agent-call-boundary` | Scope, authorization, idempotency, result, error, evidence, and pagination semantics | TS5, agent-result-envelope, CD-0071, CD-0080, CD-0132 |
| `agent-adapter` | OpenCode registration, host context, CLI transport and shipped host methods | TS6, CD-0043, CD-0058, CD-0063, CD-0084, CD-0088, CD-0246 |
| `agent-evolution` | Manifest identity, pre-go-live surface change, and deterministic change evidence | TS8, TS9, CD-0024, CD-0042 |

The parent retains CD-0005 because that record indexes the complete agent surface and its cross-child invariants. CD-0134 also remains at the parent because it governs the decomposition itself. The migration marks the child-specific applicability of these clauses without creating a second home.

The table assigns all forty pre-existing law records homed to `agent-surface`. A record keeps one home even when its contract applies to more than one child. Historical clauses remain readable and keep their existing law identities.

### D3. The split does not split the callable surface

The five children are architectural and browse boundaries. They do not create one tool set per child, one adapter per child, or one manifest per child.

The current generated manifest remains one static agent surface. The eight domain tools and later coordinator-only additions remain governed by TS1–TS6, agent-result-envelope, TS8–TS9 and CD-0042.

Cross-child work names the parent and affected children in its architecture binding. A leaf-specific change names only the child whose law or assumptions it can affect.

### D4. Architecture relations follow the child boundary

Each child receives explicit `depends_on` relations only where its behavior uses another Domain. Each relation names at least one current governing law.

The parent retains the existing durable-authority and workflow-engine relations for cross-surface composition. Child relations do not arise by inheritance. The migration declares them explicitly and removes no relation without a replacement.

### D5. The migration is one registry and law-home delta

The migration performs these ordered changes in one accepted Git change:

1. Add the five child Domains, narrow the parent purpose, and declare non-empty law ownership.
2. Re-home the forty records in D2 and add bounded applicability for cross-child records.
3. Rebind each active Product-changing work footprint to the parent or its affected children.
4. Replace child-specific architecture relation tuples and retain governing law IDs.
5. Recompute the registry and manifest digests and regenerate every dependent artifact.
6. Rebuild the SQLite Domain projection from the new Git authority before child-scoped reads become current.

The migration does not add aliases, fallback homes, or old-registry compatibility. A changed generated digest fails closed under TS8 until the adapter and core use the matching artifacts.

CD-0082 makes later migration demand-driven. This decision requires the registry delta when the split is enacted, but it does not require a Product-wide migration program.

### D6. No runtime split occurs in this change

This record decides the target architecture only. It does not edit `.concord/docs/knowledge/domain-registry.json`, change law homes, update work bindings, or rebuild the SQLite projection.

The registry and projection migration require a separate implementation change with the deterministic checks named in TS8 and TS9.

## Consequences

- Law and work reads can distinguish contract, call, adapter and evolution concerns.
- Cross-surface architecture remains visible through the parent Domain.
- The migration changes registry and generated digests, so matching artifacts must move together.
- The callable agent surface remains one generated, digest-bound contract.
- Future Product-changing work must name the parent or the child boundaries it affects.

## Verification

- `python3 scripts/test-check-domain-registry.py` checks Domain law ownership,
  home and applicability resolution, relation endpoints and governing-law
  resolution, and root and parent structure (D1 condition 3, D4). It does not
  prove D2's specific children, that declared relations reflect actual
  behavior, or that migration is complete.
- `scripts/check-json.py` runs the repository JSON and generated-contract validators.

The checks validate registry references and generated contracts; they do not
establish that the split migration has happened.
