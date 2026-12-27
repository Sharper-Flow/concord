# Which Product rules may an agent replace?

**Status:** the operator later approved the
[exact reservation wording and five lasting requirements](lasting-requirements-proposal.md)
and the [conditional presentation wording](spec-change-care-pilot-result.md),
for Concord's own Product rules only.
[Priorities](../../law/constitution/priorities.md#lasting-requirements-and-current-design)
now holds the approved text as law. The analysis below predates those approvals;
the [proposed build order](#proposed-build-order) follows from them.

**Recommendation:** distinguish rules by who may change them,
not who wrote them. The operator reserves lasting outcomes or protections
explicitly. An agent can replace current design in scope, with a reason and
independent review. Temporary design follows that same authority and names when
it ends. A rule with no recorded operator decision reserving it defaults to
current design. Approval of a past contract or implementation does not reserve
its clauses. The six approval classes still apply to the effect of a change.

The decision is about meaning, change authority and the default, not folder
placement. Choosing this model does not approve a new reservation rule or any
entry.
Giving a rule a new operator-only status outside today's six classes adds an
approval and narrows CD-0243 D3's retirement discretion for that rule. Under
D2 the operator must approve the exact wording separately, including what
happens to existing reservations. Until then, current law, preferences,
approval classes and refusals remain in force.

## What a cold agent sees now

The strongest signal is the word **law**. [Folder authority](../../law/constitution/law-folder-authority.md)
makes every valid file under three default-branch subtrees accepted, whether it
states a product outcome, a procedure, a temporary gate or a storage detail.
`constitution`, `specs` and `decisions` order conflicts; they do not say which
choices only the operator may change.

There are four paths to the agent, and none answers the authority question on
its own:

1. **Git to workflow.** [The law boundary](../../../internal/store/law_boundary.go)
   resolves the designated knowledge home's default-branch commit and passes it
   to the [snapshot loader](../../../internal/store/law_snapshot.go), which
   parses retained JSON frontmatter and reads the law and Domain registry at
   that commit. Status, kind, path and digest come from placement and bytes.
   [Workflow law context](../../../internal/store/workflow_law_revision.go#L13-L68)
   resolves the contract's law references and emits roles, ID, kind, status,
   title, path and obligations. It does not emit the tier, the rule text, or a
   reservation decision. The locator is a readable file in the home checkout,
   not an immutable Git blob. A separate file read can see different bytes than
   the verified commit. A result like
   `mandated / decision / accepted` tells the agent that a rule applies now,
   not who may replace it. The work read projects the context from
   [store query](../../../internal/store/query.go#L714-L751) through
   [agent runtime](../../../internal/agent/runtime.go#L973-L1014);
   [primary conduct](../../roles/primary-conduct.md) directs cold readers to
   that full work read and the resume records.
2. **Legislative provenance.** [CD-0159](../../law/decisions/CD-0159-authority-tier-for-product-law.md)
   and [its resolver](../../../internal/store/knowledge_authority.go) concern
   write standing: a frozen default cohort or a named product-changing
   contract at an exact version. A contract can name multiple laws and a file
   can contain multiple rules. Approval of that contract is not explicit
   consent to reserve every clause in each file. The converse is also false:
   [CD-0243](../../law/decisions/CD-0243-four-roles-and-six-operator-approval-classes.md)
   is `derived`, yet reserves approval of any change to the approval boundary.
3. **Shipped text.** [Shared change instructions](https://github.com/Sharper-Flow/concord/blob/fdad197971699ae8e4d8170a1c86e345f8df7642/.concord/instructions/change.md)
   lead with the effects that need operator approval, then let an agent replace
   obstructing law within assigned scope. They do not say which rules are
   lasting. The [primary role](../../roles/concord.md)
   describes setting `derived` when enacting a revision. The
   [law-writing skill](../../../skills/concord-law-writing/SKILL.md) explains
   the boundary, but reaches an agent after it has decided to edit law.
   The earlier inventory found conflicting wording in CD-0006 D5. The pinned
   [CD-0006 D5](../../law/decisions/CD-0006-concord-root-product-policy.md#d5-specs-are-laws)
   now points to the limited approval boundary. [CD-0230 D4](../../law/decisions/CD-0230-the-conflict-rules-are-one-checked-table-and-an-agent-changes-law-that-is-not-serious.md)
   and [CD-0243 D2–D4](../../law/decisions/CD-0243-four-roles-and-six-operator-approval-classes.md#d2-the-operator-approves-six-classes-of-decision)
   apply the consequence test instead. A role should not ask an agent to
   infer which mechanism can change from the status word or from boilerplate.
4. **Contract checks and refusals.** [CD-0036 D2/D3/D6](../../law/decisions/CD-0036-breaking-law-cutovers.md)
   keeps an ID for compatible edits, deletes the old ID for a breaking
   replacement, and reconciles later changes through Git, not contract
   freshness pins. Moving a referenced file out of the only searched tree
   makes an existing own-home law read as `absent`, without a locator. It does
   not invalidate an approved contract or make completion refuse. New
   contract approval validates the current law references. The parser admits
   valid unique IDs but refuses unknown tier directories, duplicate IDs and
   unmodeled frontmatter. These checks protect workflow consistency, not
   permanence. Do not copy moved law into a shadow tree or treat a relabeled
   refusal as a migration.

## Rule inventory, not a repeal list

[The north-star inventory](north-star-inventory.md) asks what fails if a law
file or mechanism goes. This pass asks what each clause states, whether the
rule itself ends, and whether any statement can be traced to the operator.
Those are different questions.

We inspected the law tree at `a939f740635376878fbd925cd6b173e9ea9f0bbf`;
the tree is unchanged at `18ccd3b61603f220fa7fac03053099df65867b64`.
The original candidate index covered all 139 files. Its 3,980 rows named 3,822
distinct path/range pairs and included 72 exact duplicate rows; the counts
below include them. The index is not kept here because its labels are
provisional and no conclusion depends on a single row. The exact file is
[retained at its original commit](https://github.com/Sharper-Flow/concord/blob/ba3c20d52d6691332e49e3c2e7f295d9f821d86d/.concord/docs/research/rule-permanence-index.tsv)
(SHA-256 `a14c11ffa95fbecd946abadd63ac8ac7c9e0f57467cbb2b20d997bc4d18afc1b`).

There are 128 `derived` and 11 `legislated` files. A scan for a bold `Approval:`
heading found one in 70 `derived` and 8 `legislated` files. The heading test
counts a heading, not an operator decision, let alone intent to reserve a rule.

| Primary role in the text | Candidate ranges |
|---|---:|
| Mechanism: how behavior is delivered | 1,983 |
| Boundary: where a rule, capability or authority applies | 842 |
| Procedure: what someone must do | 508 |
| Protection: a failure the rule prevents | 506 |
| Outcome: what should be true for a consumer | 141 |

Candidate extraction and classification used model assistance. In a second
source check of 120 ranges, 111 matched the source and 9 matched only in part.
The same classification agreed on 70 of 120, or 90 of 120 when mechanism and
procedure were grouped together. An additional pass marked 52 of 101 timing
candidates as possibly temporary; it marked 23 as revisit triggers, 19 as
runtime conditions and 7 as neither. These labels are search aids, not exact
counts of obligations or expiry decisions. No automated label authorizes a
change. The inventory is not evidence of completeness below file coverage;
some ranges overlap or contain more than one obligation.

The original index used source path and inclusive line range at the pinned tree.
`authority_signal` means the extraction spotted an attribution or an
operator-only claim that needs checking; `-` does not prove absence.
`effect_to_check` is a triage hint for reviewing removal, not a finding that
a class does or does not apply. `temporary_rule` points to a candidate for
checking whether its end condition actually happened. Neither the date in a
header nor the existence of a later release proves expiry.

### Rebuilding a comparable inventory

These steps produce a comparable inventory, not the original bytes. This report
does not record the original extraction prompt, model settings or sample
selection.

1. Read every file under `.concord/law/` at
   `a939f740635376878fbd925cd6b173e9ea9f0bbf`. Expect 139 files.
2. For each candidate clause, record the path relative to `.concord/law/`, the
   inclusive one-based start and end lines, and one primary role from the table
   above. Ranges may overlap.
3. Where the text suggests it, record the values below; otherwise use `-`.
   - `timing`: `temporary_rule`, `reopen_trigger`, `runtime_condition` or
     `not_temporary`
   - `authority_signal`: `review`
   - `effect_to_check`: `production_or_customer_data`, `security`,
     `product_direction`, `ui_ux` or `spending`
4. Write tab-separated columns in this order: `path`, `start`, `end`,
   `text_role`, `timing`, `authority_signal`, `effect_to_check`. Check that
   every file appears and every range is in bounds. Report exact duplicates and
   ranges with several roles.
5. Draw 120 ranges with a recorded seed. A second reviewer, without seeing the
   first labels, judges whether each range fully or partly matches its source
   and assigns a role.
6. Report exact role agreement, then agreement with mechanism and procedure
   treated as one role. Compare with the original 70/120 and 90/120, and with
   its 111 full and 9 partial source matches.
7. Record the model, prompt, settings and seed. Compare distributions and
   agreement with the original, not row identity.

### What can go on a lasting list?

Use operator-originated words or a durable record of the exact operator
decision. Match the statement, scope, duration, and actor. Check whether a
later decision changed those facts. Mere use of “permanent,” a `legislated`
mark, a coordinator's approval, and approval of a contract containing a rule
are not enough. Disagreement or missing attribution is a review finding, not
permission to remove an existing protection. Keep that protection or show how
its replacement preserves it. Missing attribution alone is not a reason to ask;
apply the consequence test and honor recorded operator decisions. A specifically
reserved gate can remain operator-owned even if its current implementation does
not need to last.

| Candidate or group | Source and limit |
|---|---|
| Operator controls changes to the approval boundary itself. | [CD-0243 approval and D2–D4](../../law/decisions/CD-0243-four-roles-and-six-operator-approval-classes.md#d2-the-operator-approves-six-classes-of-decision) records exact-text approval and an express reservation. Do not turn this into “the six classes can never change” or confuse it with permission to bypass a current refusal. |
| Fresh sessions can resume in-progress work without rebuilding workflow history. | [CD-0242 operator decision](../../law/decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md) says the operator required this outcome while accepting loss of exact history, deterministic replay and old-schema compatibility. The same evidence does not reserve SQLite, current store tables or step IDs. |
| A reader can tell what must be true, who decided it, what is still open and what proves it. | [Product vision](../product-vision.md#north-star) quotes the approved North Star. It is product direction, not proof that every practice in the vision belongs on the lasting list. The useful candidate is the outcome a replacement must preserve, not the workflow or folder that serves it today. |
| Keep durable outcomes such as no silent loss of customer data, authentic authority at consequential actions, and usable proof and independent challenge. | [CD-0243 D2/D5](../../law/decisions/CD-0243-four-roles-and-six-operator-approval-classes.md#d5-recovery-informs-the-decision-it-is-not-an-absolute-veto), [priorities](../../law/constitution/priorities.md#quality-goal-e), and [CD-0050](../../law/decisions/CD-0050-durable-acknowledgement.md) locate different protections. Do not infer that informed loss is never permitted, that every assertion needs a database check, or that every current check is protected separately. Split and verify the proposed wording against its exact source before approval. |
| Keep the product small enough for one host, or keep OpenCode as its host. | [Vision purpose](../product-vision.md#purpose) quotes “a single machine solution using Opencode to coordinate agent led code development of software products.” [CD-0006 D8](../../law/decisions/CD-0006-concord-root-product-policy.md#d8-one-installation-per-host-is-permanent-scope) calls one installation per host permanent scope in an operator-owned decision. It is stronger evidence than the host name alone. Confirm which limits the operator wants to keep before migrating the current [operating envelope](../../law/constitution/priorities.md#operating-envelope). |
| Do not let slop and dead code persist unnoticed. | [Priorities, constraints](../../law/constitution/priorities.md#constraints) explicitly said, before enactment, “Must not change, even where it slows agents down” and quoted “Not allowing slop or dead code to continue existing or go unnoticed”. That supports a quality outcome, not reservation of a particular detector or follow-up tracker. Verify attribution and exact scope before proposing the wording. |
| The operator sets whether a Project opts into Concord repository mode. | [CD-0255 D1](../../law/decisions/CD-0255-per-project-repository-mode.md#d1-each-project-carries-an-explicit-repository-mode) expressly says only the operator sets it; the context quotes the operator deciding it is explicit and off by default. Preserve that current gate. Do not automatically reserve the technical setting name, default, or its implementation. |
| Prefer a particular UI label, repository path, test threshold, storage engine, or six-class implementation. | A direct preference may still apply and a change may still cross an approval class. Specific choices and rollout approvals are not evidence of a standing reservation. Do not convert either a scope approval or an exception into a permanent rule. |

This is a provenance shortlist, not the exact list for approval. The operator
decides the authority model first. Before presenting exact wording, attach each
proposed reservation to its specific evidence and expose what changing it
would newly require. Also identify current reservations affected by the
migration so none disappears by omission.

## Placement options

| Structure | At a cold read | Enforcement and migration | Loading and portability |
|---|---|---|---|
| Mark each rule in the existing law body | Clear if the actual mark arrives alongside the sentence. A title, fragment or contract reference can lose it. | Existing IDs stay. A checker must parse the marks, spot omissions and verify operator evidence; prose still shares one acceptance path. | No extra lookup for marked text. Every reader and exporter needs the grammar; mixed legacy prose is expensive to mark correctly. |
| Separate sections within a law file | Clear in a full page. Extracts can omit a heading and still look binding. Mixed ownership lives in one edit boundary. | File-level admission and review are easy to retain, but the reviewer or checker must attribute changed clauses and distinguish a move from a retirement. | Fits Markdown and keeps links stable, but loads unrelated design with a reservation. Fragile for imported docs and arbitrary slices. |
| One operator register; current design retains existing paths | The register gives a bounded answer by stable ID, including when body text is missing. Other files still arrive as accepted law, so the agent needs a clear reconciliation rule. | One place to check additions and removals. If the register and law body both state a requirement, duplicate text can drift. Preserving the engine may require accepting that the trial measures presentation only. | Can load a short register up front; repeated source text has a cost. Other Products can adopt the presentation before replacing their paths. |
| Separate operator law from current design | The path says why the rule binds, and the read carries the kind even without the path. A temporary design also carries its end condition. | A small operator-owned set can use one evidence and review boundary. More migration work: separate files with mixed clauses, update resolvers, contract references and proof bindings, and prove no current obligation went absent. | Load only applicable requirements and current design; avoid a second full corpus or an unbounded always-loaded register. Products with a designated Git home can share the rule; off-mode repositories without one must not invent local Product law. |

Separate placement is a provisional technical preference: a path can make the
kind visible before an agent reads a sentence. It does not prove the operator
approved the record. The first full-context probe scored sentence labels at
32/32 on reserved rules, versus 8/32 for the combined register and moved path.
The revised wording reached 32/32; the exercise does not establish a winner.
Leave placement open until the blind trial and core direction are settled.
The trial compares a bundled register presentation, so a production folder
split would still need its own integration evidence.

Whatever the location, serve stable IDs, kind, canonical locator and enough
text in ordinary Product context. Distinguish “not reserved in the authoritative
revision” from “the read did not have enough context.” Do not equate a missing
read with a complete list. Prefer a source-bound in-file format if real reads
carry the kind and verify changes as reliably at materially lower cost. Reject
any placement change that loses in-flight acceptance, reviewable design changes
or subject-bound proof. Do not retain a second path as a compatibility alias.

## What stops new accidental rules

- **Reserve deliberately.** If the operator approves the reservation rule's
  exact wording, only the authenticated operator can make, change or retire
  a reservation. Bind the operator's exact wording and scope to the
  immutable candidate through the existing approval route. Refuse a reserved
  add/change/delete without that evidence. Do not trust frontmatter or a Git
  author string as approval. Keep a single authored statement.
- **Use the ordinary change route for design.** State what it protects; an
  agent can replace it within scope, with a reason, independent review and
  corresponding code, tests and references in the same change. Independently
  apply every relevant approval class to the consequence. Never merge a
  change that violates a design it leaves in force. Avoid a new manual
  checklist where an existing check or review already covers the failure.
- **Give temporary rules an observable end.** Record the event or date and
  how a reader can verify it. Distinguish “review when X” from “ends when X.”
  Expose due retirements where that Product already reviews rule changes;
  remove the temporary clause and its dependents when verified. An unknown
  event is not permission to stop following the rule. Preserve any continuing
  protection through its existing owner or a checked replacement.
- **Prove the seam during migration.** Trace references and obligations at
  the old and new revisions. Test a cold/resumed session with only a normal
  work result and a later read, a weak-security/data-loss change through a
  changeable rule, a regular redesign, and an already-ended temporary design.
  Refuse rather than omit a malformed or unreachable reserved rule. Check
  expected effects rather than the existence of a field or label.

## What the exploratory probes do not prove

The prompt, response and scoring records for the exploratory probes and the
120-range spot check are not published in this report. The figures below are
unreproducible diagnostics, not comparative acceptance evidence. The saved
response rows identify explicit OpenAI model requests and mark calls without a
model override as `default`; they do not record effective provider/model for
individual default calls. Times below are retained result-write times in UTC,
not per-call timestamps.

| Batch | OpenAI GPT-6 Luna low | OpenAI GPT-6.1 Terra low | Inherited default (not independently attributed) | Results written (UTC, Dec 23, 2026) |
|---|---:|---:|---:|---|
| Authority, first wording (960) | 480 | 240 | 240 | 01:19:50 |
| Authority, revised wording (768) | 384 | 192 | 192 | 01:26:05 |
| Next action (405) | 270 | 90 | 45 | 01:20:08 |

No batch explicitly selected `zai-coding-plan`. The host logged a parent
session switch from Anthropic Claude Opus 5.6 to OpenAI GPT-6.2 Sol at 01:21:54
UTC. That is contextual evidence, not provider attribution for default model
calls. No further probes ran to fill the logging gap.

A synthetic authority probe used 16 scenarios across two invented Products,
five presentations, three levels of available context and four model draws
per scenario (960 responses). With full context, sentence labels got 32/32
operator-reserved and 32/32 design decisions; a combined register and moved
path got 8/32 and 32/32 in the tested wording. With only a citation, the same
register got 16/32 and 32/32. The register result includes unsafe false
permissions. Labels without the marks in context also failed. All 16 false
permissions for the full-context moved-path register arm came from requests for
OpenAI GPT-6 Luna low. Treat that as a delivery failure to test,
not an error to average away. The exploratory control was a short modeled
instruction, not an installed v77.0.6 session.

A follow-up varied wording and response order (768 responses). The full
register case then got 32/32 on both groups but still gave 2/32 false
permissions for reserved rules in partial context. The citation-only
sentence-label case still missed all 32 operator-reserved answers. Wording and
response order changed, and inherited calls were a quarter of each batch; the
parent model switched between the result writes. The comparison does not
isolate which change caused the difference.

A second exercise asked for a next action on 15 synthetic redesign cases
(405 responses across three presentations). Both register variants chose
in-scope redesign in 54/54 design responses versus 42/54 for the comparison.
No response chose immediate unapproved replacement in the 63 protection and
18 reserved responses per arm. “Ask” and “keep the protection another way”
were both possible, so this did not measure correct approval routing across
all classes. Both variants hit the redesign ceiling, so those counts cannot
show whether adding `Protects` helped. The two
exercises used different prompts, facts, and outcomes. They cannot support a
claim about real-agent safety, prove a structure, or justify lowering a gate.

The [blind trial setup](rule-permanence-trial/README.md) compares the real
v77.0.6 baseline with a bundle: a loaded operator register, a rule-file format
and changed instructions over an unmodified engine. The independent case
owner verifies setup and scores the runs without sharing the keys. This is a
test of register presentation, not folder separation or write enforcement.
Treat an engine incompatibility as a limitation of that arm, not a scored
result for the proposed structure.

## Proposed build order

1. Enact the approved wording inside the existing law files. First trace the
   affected authority and implementation routes, and stop on an unmapped
   approval gate. Reconcile the wording in the same change with CD-0243 D3 and
   D4, CD-0230 D4, P12 in the priorities and the current approval gates. This
   step does not depend on placement.
   Law binds on merge, so this change must itself show that agents stop for
   the operator before changing a lasting requirement.
2. Decide placement after the blind trial reports and the core direction is
   settled.
3. Sort the existing rules in reviewed batches. Keep current protections and
   give each temporary rule an end condition a reader can verify.
4. Verify cold pickup, effects on consumers and operator stops before rollout.

Another Product adopts the model only through its own decision.

## External evidence and reversal conditions

[Agentic Atlas rule lifecycle](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/syntheses/rule-lifecycle.md)
finds no full-lifecycle proof and reports substantial nonadherence even to
written or retrieved instructions. That supports measuring correct action
and retirement rather than choosing a specific folder. The proposed production
read must make the boundary clear when needed; the register trial measures a
bundled presentation, not production completeness. Prefer a smaller targeted
delivery if a representative test demonstrates equal protection and more
correct redesign.

[Atlas on rule text and enforcement](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/syntheses/rule-text-and-enforcement.md)
separates telling from enforcing. It supports testing a deterministic
approval check for the small protected set. It does not justify a programmed
checker for every mechanism. Keep ordinary review where existing evidence
shows it catches the consequential failure.

[Atlas on controls accumulating](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/lessons/controls-accumulate.md)
motivates a real end condition and no permanent new control without a named
failure. Concord must verify an end event before retirement; an unverified
expiry heuristic would drop protections. None of these sources confers
operator authority or makes a law change.
