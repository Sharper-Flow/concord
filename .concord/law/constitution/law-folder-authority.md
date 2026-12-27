---
{
  "id": "law-folder-authority",
  "title": "Product law is the default-branch law folder",
  "authority": {"tier": "derived"},
  "home_domain_id": "product-root:concord",
  "applies_to_domain_ids": [],
  "product_wide_rationale": "Law authority, precedence and revision identity bind every Domain of the Product."
}
---

# Product law is the default-branch law folder

## Authority and precedence

A Product's current law is exactly the files under `.concord/law/` on the
default branch of its designated Git home. The first subdirectory supplies
the kind: `constitution/`, `specs/`, or `decisions/`. Descendant directories
and file extensions do not change authority. A file outside that tree is
not law. Unmerged branch content is candidate text, not current law. A Product
on [the docs layout](#the-docs-layout) keeps its law in a different folder.

Folder membership supplies acceptance. No manifest, record shard, query
answer, catalog, or database row confers or removes law status. Invalid
in-file metadata produces a named read failure; a reader must not silently
omit that file or report it as absent law.

[Priorities](priorities.md) ranks first. Other constitutional law ranks
above specifications, which rank above decisions. This ordering does not
promote legislative standing or authorize a change outside the existing
approval boundary. Conflicting obligations must be surfaced and resolved
through the applicable law-change route.

## The docs layout

A Product may keep its law as rules under `docs/rules/` instead of
`.concord/law/`. A Product changes layout only when its operator decides to.
Concord's operator decided on 27 December 2026 to move Concord's own rules.
Until that move is on the default branch, Concord stays on `.concord/law/`.

This section applies only to a Product on the docs layout and to the pull
request that moves a Product to it. "Rule" here means a rule file on that
layout. Apart from that pull request, nothing in this section changes how a
Product on `.concord/law/` identifies, ranks or changes its law.

### Files

A commit uses the docs layout when it holds `docs/rules/subjects.json`, which
is then the Domain registry. A commit that also holds `.concord/law/` or the
registry at `.concord/docs/knowledge/domain-registry.json` mixes the two
layouts, and every law read refuses it.

A rule is the smallest statement that one person would approve, replace or
retire as a whole. Conditions that stand or fall together stay in one rule.
Each rule is one Markdown file, `docs/rules/<folder>/<name>.md`. The folder
name is the rule's home Domain ID, or `whole-product` for the root Domain.
`README.md` files directly in `docs/rules/` and in those folders are generated
lists for readers. They are not law, no law read uses them, and the ban on a
second law index does not cover them. Every law read refuses, and names, any
other file under `docs/rules/` and any folder that names no Domain in the
registry.

Each rule opens with a JSON header:

| Field | Meaning |
|---|---|
| `id` | `r-` and six lowercase letters or digits. It survives a move or rename and is never reused |
| `title` | The rule in one sentence. If it differs from the rule's text, the text governs |
| `kind` | `lasting`, `current` or `temporary`, as [Priorities](priorities.md#lasting-requirements-and-current-design) defines them. A Product that chooses this layout adopts those definitions for its own rules. A temporary rule names its end condition in its text |
| `change-by` | `operator` or `agent` |
| `also-binds` | Optional. Other Domain IDs the rule applies to |

If a reader could confuse an outcome or protection with how the rule provides
it, the rule's text states the two separately, or links to the rule that states
the outcome.

### Who may change a rule

These changes need the operator's approval of the exact text:

- adding, amending or retiring a rule marked `operator`, including a change to
  its header, or moving it to another Domain;
- changing any rule's mark, in either direction.

This holds even where other law says that only the six approval classes need
approval, and the deletion exemption in
[CD-0243 D3](../decisions/CD-0243-four-roles-and-six-operator-approval-classes.md#d3-decisions-outside-those-classes-belong-to-agents)
does not cover it. Renaming a file within its folder, or repairing a link that
still reaches the same rule, is not an amendment. The pull request links the
operator's approval, and independent review checks that the approved text
matches. Every lasting requirement, and every rule that sets what the operator
must approve, is marked `operator`.

An agent may add, amend or retire a rule marked `agent` through an ordinary
independently reviewed pull request, unless the change needs the operator's
approval for another reason: one of the six approval classes, a lasting
requirement, a preference the operator has stated, or an operator-only gate. The mark `agent`
removes no approval requirement, gate, stated preference or tool refusal.

### When two rules conflict

Neither wins. No kind of rule and no Domain ranks above another. The agent that
finds the conflict records it in its work record or pull request. Whoever may
change one of the rules changes it before any work relies on either for the
point in conflict. If one is a lasting requirement, the other is changed, unless
the operator approves amending or retiring the lasting requirement. Until then
both rules bind. The
[conflict rules](priorities.md#appendix-a-conflict-rules-approved-by-the-operator-2026-10-16)
still decide between goals.

A stated exception or limit is not a conflict: it still applies to the rule it
names. The reservation for lasting requirements still takes precedence over the
deletion exemption and the six-classes-only rule.

### How other law reads

- Where other law, or this file outside this section, names the law folder, a
  path under `.concord/law/`, or the Domain registry's path, read `docs/rules/` and
  `docs/rules/subjects.json`. The Product's current law is then exactly its rule
  files and that registry on the default branch of its designated Git home.
- Rules are not divided into constitution, specifications and decisions. Where
  other law requires or names one of those, a rule on the default branch takes
  its place, including as the accepted decision that carries an override under
  [CD-0194 D2](../decisions/CD-0194-product-knowledge-lives-under-concord.md#d2-the-only-escape-is-a-recorded-operator-override).
- The ranking under [Authority and precedence](#authority-and-precedence) does
  not apply, nor does a statement in other law that one law or kind of law
  outranks another.
- The `legislated` and `derived` marks of
  [CD-0159](../decisions/CD-0159-authority-tier-for-product-law.md) do not apply,
  including D4's separate route for a conflict that a `legislated` law declares.
  Where [CD-0222 D5](../decisions/CD-0222-architecture-bound-product-law-with-package-boundary-code-ownership.md#d5-product-changing-work-carries-one-architecture-binding)
  lets a research contract revise only `derived` law, it may revise only rules
  marked `agent`.
- The folder and `also-binds` replace the `home_domain_id` and
  `applies_to_domain_ids` metadata. The limits on homes and applicability still
  apply. Rules carry no typed law relations and no specification criterion
  bindings.
- [CD-0062](../decisions/CD-0062-root-home-states-its-claim.md)'s rationale field does not
  apply. The text of a `whole-product` rule says why no single child Domain owns
  it.
- A rule that has proof names it on a `**Verified by:**` line instead of in a
  Verification section, using the anchor kinds in
  [CD-0249 D3](../decisions/CD-0249-decisions-carry-no-coverage-records.md#d3-typed-anchors-keep-one-closed-identity-and-each-anchor-resolves-into-a-required-check)
  or `review:` with what the reviewer checks. Where other law requires a
  Verification section to name a gap, the rule's text names it.

### Moving a Product to this layout

Every statement the Product keeps gets a new rule ID, even where its meaning
does not change. The pull request that moves it lists each old law ID with the
rules that replace it, and gives the reason for every statement that is changed
or dropped. That list declares the added, changed and retired law in place of
the work contract's law lists. The owner of each open work item whose contract names an old ID revises the contract
to name the rules that replace it.

## Identity and change

Metadata required by retained consumers lives inside each law file: its
stable ID, title, authority standing, Domain home and applicability, typed
relations, and specification criterion bindings. Folder kind, acceptance,
path and content digest are derived, not authored metadata. Domain
organization resolves against the independent Domain registry at its
existing repository path. No second law index or SQLite law cache exists.

A criterion binding belongs only to a specification and maps one positive,
unique criterion index to exactly one scenario ID or one exemption reason.
The law read refuses any other shape; a binding never decides whether a
criterion is met.

A law revision's SHA-256 covers all file bytes, including metadata.
[Authority standing](../decisions/CD-0159-authority-tier-for-product-law.md)
and the [six approval classes](../decisions/CD-0243-four-roles-and-six-operator-approval-classes.md)
remain unchanged. Outside-workflow enactment does not establish legislative
standing or substitute for its required contract evidence.

An ordinary independently reviewed pull request, with required checks,
enacts a law by adding its file to the default branch and retires it by
deleting the file. Compatible amendment keeps its ID; a replacement that
requires consumers to reconsider their contract deletes the old law and
uses a new ID. Contract law identity and Git reconciliation follow
[CD-0036](../decisions/CD-0036-breaking-law-cutovers.md).

## Committed reads

Concord resolves one default-branch commit at the designated home and
reads law and the independent Domain registry at that same commit into an
explicit immutable in-memory snapshot before opening a store transaction.
The local `origin/HEAD` designation selects its concrete remote-tracking
reference. A missing, unsafe or unresolved designation refuses with recovery;
checkout `HEAD` is not a substitute. Law reads do not fetch or advance the
checkout. Their agent results disclose that remote freshness is unchecked
and name an owner-run fetch and retry, even when local references agree.
Dirty files, another checkout's branch and later commits cannot alter that
snapshot. A consequential transaction revalidates its home and reference
binding, including a changed default designation, through the existing bounded
small-file proof. The proof binds the
committed law-folder and Domain-registry content, so a moved head over
unchanged law and registry content stays admitted, and changed law or
registry content refuses rather than consuming stale proof. One exception
applies to a Product on `.concord/law/`. If the moved head also changed the
root `docs/` folder and the proof cannot establish that the commit does not
mix the two layouts, the save or read refuses, writes nothing and requires
fresh verification. Concord does not repeat it automatically. An unchanged
`docs/` folder never causes this refusal, whatever its size. The proof does
not run Git subprocesses or network operations while holding the store
connection.

The law index, manifest registration, record shards, derived law
projections, rebuild and publication-observation operations confer no
authority and are not retained as a replacement service. No law-search
wrapper replaces `concord_knowledge`.

Workflow mandates and Domain organization retain their
owning semantics. Workflow contracts store no law or registry freshness hashes.
A historical work note retains its verified home,
path, commit and content-hash linkage on the retained-work read surface; it
does not require a law index.

## Other Products and upgrade

Before destructive retirement of legacy knowledge storage, upgrade must
identify current Product law that has not moved into the law folder and
refuse, naming the Product, home and affected files. It must not silently
reclassify another Product's law as ordinary documents. The source owner
moves that law and its retained metadata through its ordinary reviewed
publication route before retrying upgrade.

The existing mandatory verified snapshot, refusal atomicity and recovery
route remain required. Neither folder migration nor index retirement
authorizes loss of customer data, a changed approval boundary, or a
workflow verdict inferred from repository evidence.
