---
{
  "id": "TS2",
  "title": "agent tool surface budget",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "agent-contract",
  "applies_to_domain_ids": [],
  "criterion_bindings": [
    {
      "criterion": 1,
      "exemption": "scripts/check-json.py runs the generator's count validation; review compares the document's count with the manifest."
    },
    {
      "criterion": 2,
      "exemption": "scripts/check-json.py runs the generator's closed-tool and operation-set validation."
    },
    {
      "criterion": 3,
      "exemption": "scripts/check-json.py runs the generator's closed-section and alias validation."
    },
    {
      "criterion": 4,
      "exemption": "Candidate boundary judgments require review against sections 2 and 5."
    }
  ]
}
---
# Concord Agent Tool-Surface Budget and Granularity (TS2)

> **Status:** **Accepted — binding until superseded.**
> **Accepted by operator:** 2026-08-06.
> **Decision:** TS2; binding input to CD-0005 §2, TS3–TS6, agent-result-envelope, and TS8–TS9.
> **Binding input:** accepted TS1 canonical jobs and 23-scenario corpus.
> **Does not decide:** exact tool names/count within the budget, read operations
> (TS3), mutation operations (TS4), call context (TS5), transport (TS6), result
> envelopes (agent-result-envelope), current manifest identity/change evidence (TS8), or measurement evidence (TS9).

## Context

TS1's eight evidenced job families need a governed tool surface that avoids
both CRUD explosion and mega-dispatch. The binding inputs are the accepted
TS1 canonical jobs and their 23-scenario corpus, product-memory-query's bounded-query
requirements, the large-catalog lessons recorded when this budget was set, and the
external tool-design evidence TS1 records. This record fixes the budget and
the granularity rule that TS3 and TS4 chose inside, and the evaluation law
any candidate surface must pass.

## Contract

The binding contract is sections 1 through 3 and 5: the budget decision and
the exposure rule, the granularity rule with its sharing conditions
and mandatory split boundaries, the budget accounting that counts every
always-visible schema, and the selection rule for comparing candidates.
Section 4 records the candidate comparison; sections 6 through 8 record
evidence, rejected shortcuts, and falsifiers, and carry no obligation.

## 1. Decision

Concord exposes **at most eight always-visible domain tools** to an agent.
Business grouping belongs to Linear through the Linear MCP server.
`concord_domain` owns Domain navigation and detail intents. Product law is the
committed law folder, not a knowledge tool
([law-folder-authority](../constitution/law-folder-authority.md)).
Current count: `always_visible_tools: 4`. The
[generated manifest](../../../contracts/agent-tool-surface.v1.json) defines seven
tools and their operations. Only tools with `exposure: direct` count toward the
always-visible cap. `scripts/test-agent-contracts.py` checks the count against
that manifest's direct tools.

The cap is a Concord governance constraint derived from TS1's evidenced job
families and the explicit need to avoid both CRUD explosion and mega-dispatch. It
is not asserted as a universal model limit across models, schemas, or tasks.

OpenCode's own discovery loads tools with `exposure: on_demand`. Concord adds no
search or catalog tool. An entry presents one existing operation or workflow
action; it is not a new Concord tool or alias. A role denied a tool cannot find
or call its entries.

## 2. Granularity rule

A tool groups a **closed family of domain intents**, not entities, tables, API
endpoints, workflow phases, or CLI commands.

Operations may share one tool only when all of these are true:

1. callers choose them for the same recognizable intent family;
2. they resolve scope and authorization through the same authority boundary;
3. they share the same consequence and approval class;
4. they have compatible bounded input and result families;
5. combining them does not create a mostly-empty parameter bag; and
6. typed operation variants can state each operation's required fields and errors
   without prose-only conditional rules.

A boundary **must split** when any of these differ materially:

- human-approval or external-consequence boundary;
- authoritative system or transaction boundary;
- synchronous domain operation vs durable asynchronous operation;
- retry/idempotency semantics;
- success oracle or recovery path;
- output scale or pagination behavior;
- likely caller intent, such that similar descriptions cause wrong selection.

Sharing an entity type is not enough to merge operations. Touching several entity
types is not enough to split an end-to-end intent. A closed typed `operation` union
is allowed; arbitrary command names, free-form dispatch, generic JSON patch, and
unbounded parameter maps are not.

## 3. Budget accounting

### Always-visible budget

The tool cap counts every agent-callable schema included without an explicit
discovery step, including any status, catalog, or helper tool. Renaming a helper as
"meta" does not remove its prompt and selection cost.

Resources, prompts, ordinary context records, and operator-only CLI commands are
not tools and do not count. They still require their own authorization and output
bounds when later decisions expose them.

### Schema/context budget

TS2 sets no absolute token number before TS3–TS6 and agent-result-envelope define concrete schemas and the
chosen clients/tokenizers can measure them. Every candidate must record:

- always-visible schema tokens and bytes, including the namespace description
  for any role granted an on-demand tool, but not the on-demand input schemas;
- per-tool description and input-schema size;
- fields unused in each TS1 scenario;
- output bytes and follow-up calls per completed job; and
- selection ambiguity between neighboring tools.

The accepted candidate is the smallest passing surface, not the candidate with the
fewest declarations in isolation. Compressing several distinct consequence or
recovery boundaries into one tool to save prompt tokens is a failure.

## 4. Candidate comparison

| Candidate | Shape | TS1 fit | Decision |
|---|---|---|---|
| **Entity/CRUD surface** | Separate list/get/create/update/delete tools for Product, Project, work, relation, evidence, note, and operation entities; likely 20+ tools. | Agents must reconstruct AJ1–AJ8 by sequencing storage operations; high overlap; leaks implementation shape. | **Rejected.** |
| **Two mega-tools** | One generic query dispatcher and one generic mutation dispatcher. | Minimizes count but combines unrelated intents, approvals, authorities, recovery, and result shapes; conditional schemas become prose. | **Rejected.** |
| **One tool per TS1 job** | Seven tools mirroring the current TS1 jobs. | Useful comparison baseline, but assumes an end-to-end evaluation job always equals one callable boundary. AJ1 combines several read intents; AJ8 spans native operations and durable status. | **Not binding.** Evaluate, but do not force 1:1 mapping. |
| **Domain-intent surface** | A single-digit set of cohesive read, mutation, and operation families; closed typed variants where the granularity rule permits. | Preserves TS1 outcomes while allowing TS3/TS4 to merge always-chained reads and split distinct consequence boundaries. | **Selected rule.** Exact map remains TS3/TS4. |
| **Host discovery for mutations** | Direct reads; OpenCode discovers individual mutation operations and workflow actions. | Reads remain immediately available; mutation schemas enter context when requested. | **Selected exposure.** Concord adds no discovery tool. |

## 5. Candidate evaluation

TS3/TS4 candidates run the accepted TS1 corpus plus product-memory-query read scenarios. The runner
records, per scenario and candidate:

- hard-oracle pass/fail;
- correct initial tool selection and wrong-domain calls;
- total calls and retries;
- schema/prompt tokens and output bytes;
- typed-error recovery and operator interventions;
- latency, including discovery when present; and
- parameter sparsity by tool/operation variant.

### Selection rule

1. Reject any candidate that fails a hard scenario oracle, crosses an authority or
   consequence boundary, requires callers to sequence domain invariants manually,
   or exceeds eight always-visible tools.
2. For a deterministic corpus run, compare success and recovery counts directly.
   For stochastic evaluation, predeclare the model, run count, sampling settings,
   and confidence interval before comparing candidates; reject a candidate whose
   interval establishes a success or recovery regression.
3. Choose the remaining candidate with the fewest always-visible tools, then the
   smallest total schema/context cost, then the fewest calls and retries.
4. If no candidate within the recorded budget passes, do not add one more by
   default. Identify
   the named failing TS1 scenario and revisit the granularity rule, TS1 job model,
   or dynamic-discovery evidence explicitly.

Tool count alone never outweighs scenario correctness or a real authority,
approval, transaction, or recovery boundary.

## 6. Evidence basis

- TS1 establishes eight end-to-end jobs and records tools exposed/considered,
  calls, retries, schema tokens, output bytes, latency, interventions, and outcome.
- product-memory-query rejects repeated list→show→search choreography and requires bounded,
  typed queries rather than free-form SQL or dispatch.
- A large tool catalog and repeated target-path/repair surfaces are
  evidence against mechanical command-to-tool mapping, not a candidate
  Concord surface.
- Anthropic recommends consolidating related operations and keeping tool sets
  focused to reduce selection ambiguity:
  <https://platform.claude.com/docs/en/agents-and-tools/tool-use/define-tools>.
- OpenAI recommends strict schemas and explicit descriptions of purpose,
  parameters, and results:
  <https://developers.openai.com/api/docs/guides/function-calling>.
- Published large-catalog results support adaptive retrieval when the candidate
  universe is genuinely large, but do not establish a universal small-surface
  ceiling: <https://arxiv.org/html/2605.24660v2>.

## 7. Rejected shortcuts

- One tool per table, entity, endpoint, CLI command, or workflow phase.
- One untyped `invoke`, `query`, `update`, or JSON-patch escape hatch.
- Optional parameters whose legal combinations exist only in prose.
- A catalog/discovery tool added merely because another platform has one.
- Permanent aliases counted outside the budget.
- Hiding a durable asynchronous operation behind a synchronous success response.

## 8. Falsifiers and amendment rule

Reopen TS2 when:

- no structurally valid TS3/TS4 candidate within the recorded budget passes all
  TS1 scenarios;
- a repeated scenario shows two tools are indistinguishable to supported agents;
- two tools are always chained and a merged candidate improves outcomes without
  crossing a required split boundary;
- measured schema/context cost causes failures despite correct job boundaries;
- measured results show that a tool’s declared `direct` or `on_demand` exposure
  is worse than the alternative; or
- a supported client cannot provide a tool’s declared exposure without changing
  its semantics.

Any expansion, split, merge, discovery layer, or alias after launch follows TS8/TS9;
it does not silently amend this budget.

## Approved amendments

The budget's authority is structural in both directions: the generator refuses
any manifest whose `surface.tool_count`
disagrees with its actual tool list, and
`scripts/test-agent-contracts.py` fails when this document's
`always_visible_tools` value disagrees with the manifest's direct count. A future
expansion must amend this record, the manifest, and the generated artifacts
in one change, with the TS8 evidence, or CI fails.

## Acceptance criteria

- Given the generated manifest
  When its surface is counted
  Then the always-visible tool count equals the number of manifest tools with
  `exposure: direct` and does not exceed the cap.

- Given a tool section in the manifest
  When it is validated
  Then it is closed — identifier, description, exposure, and declared operations
  only — and every declared operation exists exactly once.

- Given any tool or operation entry
  When aliases are searched for
  Then none exist; permanent aliases are not permitted outside the budget.

- Given a candidate surface for evaluation
  When it is judged
  Then a candidate that crosses an authority, approval, transaction, or
  recovery boundary is rejected regardless of its tool count.

## Verification

- `scripts/check-json.py` runs the generator, which validates the current tool
  count, unique tool IDs, closed tool sections, operation-set coverage and
  alias rejection.
- Review compares the document count with the manifest’s direct tool count.
- Criterion 4 requires review of a candidate against each mandatory split
  boundary; passing a scenario alone does not establish that judgment.
