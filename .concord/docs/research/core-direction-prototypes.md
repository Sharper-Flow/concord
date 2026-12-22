# Core direction prototypes

Research record, 2026-12-22, for [CON-2096](https://linear.app/sharper-flow/issue/CON-2096). **Not Product law, and not
a design for release.** The two workflow prototypes exist to answer one question, under the
[decision rules](core-direction-decision-rules.md): must Concord keep its sequence of workflow steps, or is a set of
typed facts enough? The programs are in `adapter/opencode/evals/core_direction/`. They are deleted when the decision is
made.

## What the two routes share

Anything that both routes could have is the same code in both, so that a difference between them comes from the
question above:

- three tools: read a work item, record something on it, and read the law list with each law's status;
- one read that returns the whole record: contract, plan, decisions, questions, evidence, review, laws;
- a list named `attention`, computed at each read from the record and the item's Git repository:
  - a question to the operator is open, and what it blocks;
  - an evidence commit or the reviewed commit is not the current commit, with the files changed since;
  - the default branch has commits that the item branch lacks, with the files they change;
  - a law that the contract names is no longer in the committed law folder. It does not say what replaced it;
- a write names the version it was based on, and a write from an older version is refused;
- a repeated call with the same content after a lost reply returns the first result and writes nothing;
- an answer to an operator's question needs a link to the place where the operator said it;
- an item cannot close while a question to the operator is open, or while a promised outcome has no evidence.

`today` has none of the list, and it does not enforce the last two rules. A gain over `today` that both routes show can
come from these shared parts. It then says nothing about steps.

## Evolve

The released engine is the store. A front program turns the shared tools into the engine's own operations and joins the
engine's reads into one. It keeps the item type, the order of steps, the contract approval, both reviews, the delivery
assertion and the engine's refusals. It stands for a core in which these joins have moved inside.

## Rebuild

A new store holds one JSON document for each item and a log of changes, in SQLite. There are no steps, types or
transitions. The document has a problem, promised outcomes, plan, laws, questions, decisions, evidence and reviews.
What remains is computed: an outcome without evidence, a missing review, an open question. `close` is refused until
nothing remains. The host's instructions, not the store, say in what order to work.

## What neither prototype shows

- Work across several Products or repositories, session handoff, overlap between items, removal of work, and backup.
- Several agents that write at the same moment. The version check is tested in sequence only.
- The cost of building either route for release. The code size of a prototype is not an estimate of it.
- What an agent does with an item that it creates itself. All six cases pick up an existing item.
