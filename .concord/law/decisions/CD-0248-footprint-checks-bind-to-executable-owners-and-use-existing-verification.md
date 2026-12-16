---
{
  "id": "CD-0248",
  "title": "Footprint checks bind to executable owners and use existing verification",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "repository-verification",
  "applies_to_domain_ids": [],
  "law_relations": [
    {
      "kind": "refines",
      "target_id": "CD-0074"
    }
  ]
}
---
# CD-0248: Footprint checks bind to executable owners and use existing verification

- **Status:** Accepted
- **Date:** 2026-10-27
- **Approval:** The operator approved the exact replacement policy on 2026-10-27 in
  [Concord issue 1219](https://linear.app/sharper-flow/issue/CON-1219/declare-and-validate-tooling-coverage-for-footprint-checks-and),
  policy comment `489ae093-a7b4-4358-b7e9-fdfa4ab4399e`,
  approval comment `24c4c120-8f17-4398-a38d-0a47bca05807`.

## Context

Scope: Declared-tool and scenario bindings; applicable-check evidence in existing verification and Review.

This decision refines CD-0074. Evidence binding follows the workflow engine
contract and CD-0242 D8.

## Decision

1. Each applicable typed footprint check names a declared command and an existing executable owner. Existing repository validators check that relation. A missing, conflicting, deferred or nonexistent owner fails validation. Source structure establishes a binding, not successful execution or semantic adequacy.
2. A scenario binding names its exact corpus entry and the test or harness that consumes that id. Review checks that its assertions uphold the scenario. Required scenario witnesses must be observed executing and passing; a missing, skipped, failed or incomplete witness remains unproved.
3. Applicable checks are selected from approved scope and the final change. Local verification and required CI supply execution evidence. Evidence identifies its subject and result; binding is an attributed claim, not execution attestation. A selected test result is not a whole-package result.
4. The linked independent Review result accounts for applicable checks, evidence inspected and remaining obligations. Review must not declare the change ready while required checks lack adequate evidence. A Project without required CI supplies the applicable local execution evidence; the absence of CI waives no check.
5. Proof applies to the subject it names; no native-provenance, live-Git freshness or exact-declared-command gate is required. This adds no automatic footprint refusal at delivery or completion. No worker-job binding supplies proof under CD-0242 D8.
6. Coverage becomes satisfied only after checked bindings, observed passing execution and independent Review establish their assertions. A local delivery record is not evidence of passing required CI, merge or release.

## Alternatives considered

This choice relies on Review to catch omitted applicable checks and weakened assertions.

## Consequences

It does not automatically prove every footprint obligation for an arbitrary local candidate. No coverage claim may imply that stronger guarantee.

## Enforcement and limits

Existing tooling and evidence-anchor validators uphold structural bindings. Focused tests exercise invalid bindings and the consuming assertions. Existing result readers check the expected witness population. Required CI and recorded Review uphold applicable-check execution and adequacy. Existing workflow refusals uphold their current narrower guarantees.

## Verification

- `scripts/test-project-tooling.py` exercises structural bindings: its coverage
  fixtures reject missing, unrelated and conflicting owners, deferred or
  duplicate scenarios, and invocations that do not reach the owner. The
  selected-Go-test case distinguishes a test result from a package result.
- `scripts/test-adapter-acceptance.py` exercises clause 2's witness-result
  reader: missing, ambiguous, skipped and failed expected cases refuse; an
  exact passing case is accepted.
- Independent Review and the applicable local or CI execution establish
  scenario assertion adequacy and witness results for the change (clause 4).

## Related law

[CD-0074](CD-0074-project-tooling-declaration.md) ·
[CD-0229](CD-0229-plain-workflow-definitions-without-work-item-size-classification.md) ·
[CD-0242](CD-0242-knowledge-first-workflows-keep-current-state-not-history.md) ·
