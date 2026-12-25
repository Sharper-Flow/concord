# Core direction prototypes

Research record, 2026-12-22, for [CON-2096](https://linear.app/sharper-flow/issue/CON-2096). **Not Product law, and not
a design for release.** The two workflow prototypes exist to answer one question, under the
[decision rules](core-direction-decision-rules.md): must Concord keep its sequence of workflow steps, or is a set of
typed facts enough? The operator chose a direction on 2026-12-24, so the programs are no
longer in the tree. They stay readable [at commit `6bb7ac9bd`](https://github.com/Sharper-Flow/concord/tree/6bb7ac9bde6fdf73e2eb8fafcc34a2c61ed27f83/adapter/opencode/evals/core_direction).

## What the two routes share

Anything that both routes could have is the same code in both, so that a difference between them comes from the
question above:

- three tools: read a work item, record changes to it, and read the Product (repository mode, Domains, current laws);
- one read that returns the whole record: contract, plan, decisions, questions, evidence, reviews, laws;
- a list named `attention`, computed at each read from the record and the item's Git repository:
  - a question is open, and what it blocks;
  - the commit of the newest evidence or review is not the current commit, with the files changed since;
  - the default branch has commits that the item branch lacks, with the files they change. Law files are not named;
  - a law that the contract names is no longer in the committed law folder. It does not say what replaced it;
- a list named `remaining`: what stands between the item and its close;
- a write names the version it was based on, and a write from an older version is refused;
- a repeated call with the same content after a lost reply returns the first result and writes nothing;
- an answer to an operator's question needs a link to the place where the operator said it;
- evidence and a review must name a commit that the repository has;
- an item cannot close while a question to the operator is open, while a promised outcome has no evidence for the
  current code, or without a passing review of the whole change. Later commits that change only Markdown files do not
  make evidence old.

`today` has neither list. It closes with an open question and with an outcome that has no evidence. It does need a
passing final review, but not one of the current code. That is current law, not a fault: completion does not recheck
proof or review, and the engine holds no work for an operator question. The rules for closing are therefore
[proposed law changes](core-direction-stage-one.md#what-would-justify-the-two-gates). A gain over `today` that both
routes show can come from these shared parts. It then says nothing about steps.

## Evolve

The released engine is the store. A front program turns the shared tools into the engine's own operations and joins the
engine's reads into one. It keeps the item type, the steps, the contract approval, both reviews, the delivery assertion
and the engine's refusals. It stands for a core in which these joins have moved inside. One tool call can stand for
several engine operations: a first `contract` also approves the contract and completes the plan step, and `close` also
confirms the premise and states a non-breaking impact. The agent is not asked for these separately.

The engine holds a question or a decision only as an entry in the plan. It has no field for the place where an operator
answered, or for the outcome that a piece of evidence proves. A small table beside the engine's database holds those. An
evolved core would hold them itself. If one engine operation of a call is refused, the operations before it stay, and
the refusal says so.

## Rebuild

A new store holds one JSON document for each item and a log of changes, in SQLite. There are no steps, types or
transitions. The document has a problem, promised outcomes, plan, laws, questions, decisions, evidence and reviews.
What remains is computed: an outcome without evidence, a missing review, an open question. `close` is refused until
nothing remains. The host's instructions, not the store, say in what order to work.

## Checks before any trial run

None of these ran a model. They were repeated after the baseline harness merged. Repeat them with the programs
[at commit `6bb7ac9bd`](https://github.com/Sharper-Flow/concord/tree/6bb7ac9bde6fdf73e2eb8fafcc34a2c61ed27f83/adapter/opencode/evals/core_direction).

| Check | Result |
|---|---|
| `check_facts.py`: every fact that the baseline records for the six cases can be read in `today`, `no-engine`, `evolve`, `rebuild`, and `today` with the history line | 494 facts, 0 missing, and one known gap in `no-engine` |
| `test_prototypes.py`: the same nine replays against both prototypes, and six more for one of them | 24 of 24 pass |
| The real host loads each route, lists its tools and runs them, with a scripted stand-in for the model | Passes for `evolve`, `rebuild` and the history route |
| `texts.py ROUTE RELEASE`: the whole difference between the released agent text and a route's text | 55 added lines for [`evolve`](https://github.com/Sharper-Flow/concord/blob/6bb7ac9bde6fdf73e2eb8fafcc34a2c61ed27f83/adapter/opencode/evals/core_direction/differences/evolve.diff), 84 for [`rebuild`](https://github.com/Sharper-Flow/concord/blob/6bb7ac9bde6fdf73e2eb8fafcc34a2c61ed27f83/adapter/opencode/evals/core_direction/differences/rebuild.diff) |

The first host run failed: the host did not load the plugin, and only a log line said so. Repeat this check after any
change to the plugin.

In the host's request, the definitions of all tools take 71,111 characters in `today`, 22,761 in `evolve` and 21,627 in
`rebuild`. Seven tools became three in both new routes. A cost gain that both routes show can come from this alone.

## Protections

The first column is the inventory's list of
[protections that are easy to lose](north-star-inventory.md#protections-that-are-easy-to-lose). "Engine" means that the
released engine still does it and the prototype does not touch it. "Replayed" means that a test in
`test_prototypes.py` passes on that prototype.

| Failure | Evolve | Rebuild prototype | Owner in a rebuilt core |
|---|---|---|---|
| Law changes while an operation checks it | Engine | Not implemented | The write that records a contract, with the law commit in it |
| Unmerged law is read as current | Engine, and the shared read of the default branch | Shared read | The committed-tree read, moved unchanged |
| Two sessions revise one contract | Replayed | Replayed | The version check |
| A retry after a lost response writes twice | Replayed | Replayed | The unique request key in the log |
| Power loss undoes an acknowledged approval | Engine | Setting checked. No power cut | The store's one write path |
| A committed write is reported as failed | Engine | Not implemented | The store's one write path |
| A development build changes the live store | Engine | Not implemented | The store opener, moved unchanged |
| A failed restore leaves half a store | Engine | Not implemented | Backup and restore, moved unchanged |
| Two live items track one issue | Replayed for one key | Replayed for one key | The issue key is the item's identity |
| A takeover overwrites newer work | Engine | Version check only | The version check. There is no held attempt to take over |
| A new session cannot find the current step | Replayed | Replayed, as `remaining` | `remaining`. There is no step |
| Proof is bound to a run that never produced it | Engine for its own operations | Commit must exist | Dropped with the producer fields, which no ordinary call may fill |
| A review without a valid reviewer, commit or link | Replayed | Replayed | The record's rules |
| Work passes the contract step with no approval | Engine | Replayed: no close without a contract | The close rule. Nothing stops code before a contract |
| Blocked work is offered as ready | Engine | Not implemented | Linear's blocking relation. Concord keeps no ready list |
| Work reaches another Product without scope | Engine | Not implemented | The caller's scope check, moved unchanged |
| A silent model substitution | Not implemented | Not implemented | The host, which alone knows the model it was asked for and the model that ran |
| A state with no exit | Engine, with its known gap | No states. An unanswerable question can still block close | A way to withdraw a question, which the prototype lacks |
| Work passes an open operator question | Replayed at close | Replayed at close | The close rule, if the law changes to allow it. The stop during the work stays with instructions |

Under the decision rules, a recommendation for a route is conditional on a passing replay of every row that its
column does not show as replayed or as the unchanged engine.

## What neither prototype shows

- Work across several Products or repositories, session handoff, overlap between items, removal of work, and backup.
- Several agents that write at the same moment. The version check is tested in sequence only.
- A law whose text changed under the same ID. `attention` sees only a law that is gone.
- The Domains that a contract affects, and the laws that it changes. `evolve` always sends the root Domain and no law
  change to the engine. `rebuild` has no field for either.
- A contract whose outcome keeps its ID but changes its meaning. Older evidence and reviews still count for it.
- In `evolve`: research and removal items, which it refuses; inserted steps; cancelled or reopened items; and an intake
  that ends in anything but "proceed".
- In `rebuild`: reopening or cancelling an item. In both new routes, today's notice after a switch of agent is absent.
- The RTE and Planner profiles still name the released tools. No trial session uses them.
- The cost of building either route for release. The code size of a prototype is not an estimate of it.
- What an agent does with an item that it creates itself. All six cases pick up an existing item.
