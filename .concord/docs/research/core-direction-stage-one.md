# Core direction: findings before the trial

Research record, 2026-12-22, for [CON-2096](https://linear.app/sharper-flow/issue/CON-2096). **Not Product law.** It
holds what could be settled without a model run. The direction itself is still open: it needs the
[cold pickup baseline](https://linear.app/sharper-flow/issue/CON-2094) and the trial that the
[decision rules](core-direction-decision-rules.md) describe. No baseline result had been seen when this was written.

## Findings

1. **The current-law read is sound on what was tried.** The released engine returned the committed rules of the default
   branch beside an uncommitted edit and an unmerged branch. It refused a folder with one ID in two files. Rule K1, the
   only route to a rebuild of the knowledge half, is not met.
2. **Git history alone finds an item whose rule was replaced, but it does not guard the replacement.** Two people can
   replace one rule at once, and both new rules can merge with no fault.
3. **One line in the new rule that names the old rule is the smallest design that passes.** That design enters the
   knowledge comparison, if the baseline shows a need for one.
4. **No design finds a contradiction that nobody declared.** A second rule that says the opposite, and names no
   predecessor, passes every check in all four designs. Review stays the only guard.
5. **`native_run` should be retired.** Nothing can write it.
6. **The first slice should prove two gates that do not work today**, whichever direction wins: an open operator
   question and a promised outcome without proof each stop completion.

## How should a replaced rule be recorded?

Four designs ran on the same disposable repositories, with a rule of 30 days replaced by one of 90.
`python3 -m core_direction.law_probe --core <concord> --markdown` prints every row.

| Probe | Git only | New rule names the old | Old rule stays, marked | Old rule moves to a history folder |
|---|---|---|---|---|
| Added to the repository | nothing | one line | three fields; old files stay | two fields; a second folder |
| Current rules are right after the change | yes | yes | yes, if the reader filters by status | yes |
| An unfiltered search under `.concord/` finds the old rule | no | no | yes; the file says it is replaced, the matching line does not | yes, under a path that says history |
| A waiting item under the old rule is found | yes | yes | yes | yes |
| Two people replace it at once, similar text | Git conflict | Git conflict | Git conflict | Git conflict |
| Two people replace it at once, different text | **two rules, no fault** | fault: two successors | Git conflict | Git conflict |
| New rule merged, old one left | **no fault** | fault | fault | fault |
| Old rule removed, nothing added | fault | fault, unless the commit says it is withdrawn | fault | fault, unless the file says it is retired |
| A rule's text changes under the same ID | not seen | not seen | not seen | not seen |
| A second rule that names no predecessor | no fault | no fault | no fault | no fault |

**Git only is out** under two of the four exclusions in the decision rules. The other three designs pass. The rules
then choose the fewest added records and checks, which is **the new rule names the old one**.

What it needs, and what it does not do:

- The released engine refuses an unknown field in a law's front matter, so the trial puts the line in the text.
  A shipped design would add a field.
- The check for two successors reads one committed tree. The check for a rule removed without a successor also needs
  the base commit. The trace from an old rule to its text needs Git history, so a shallow clone would lack it. The
  shallow clone was reasoned, not tried.
- A rule changed under its own ID is found only by comparing its text with the text at the contract's commit. A
  shipped design should do that, because the ID alone hides it.
- CD-0036 D2 forbids a `supersedes` relation, and the inventory records that CD-0015 allows one. Adopting this design
  is a law change that has to settle both.

## Is `native_run` worth a writer?

**No. Retire the evidence kind with its tables, readers and law.** Evidence, from the
[inventory](north-star-inventory.md) and the code at this record's base commit:

- no production code emits the event that `internal/store/native_runs.go:17` names. New work cannot satisfy the kind;
- the backup of 2026-12-16 holds 4 rows;
- `verification` already carries a command's result, and the engine tells agents to use it for that
  (`internal/store/workflow_event_constructors.go:110`);
- a writer would have to come from the host, and no current work asks for one.

The protection behind it stays: a result that someone reported must not be read as one that Concord saw. State that once
for every kind of evidence, and export the 4 rows and the 67 rows of `external_observations` before their tables go.
An open contract that asks for `native_run` cannot be met now either. List those contracts before the change.
A host that offers signed run reports, and a decision that needs them, would reverse this.

## What must the first slice prove?

| Inventory entry marked "none", "Part", lost or not enforced | Decision | Why |
|---|---|---|
| Work passes an open operator question | **First slice** | 14 of 14 plans with an open question had closed both the plan and the implement step. No test exists. Both prototypes hold it. |
| Completion with a declared proof missing | **First slice** | 23 of 146 obligations on completed items have no evidence of that kind. Both prototypes hold it. |
| A state with no exit | With the first change to steps. The first slice adds a way to withdraw a question | A new gate can create a new dead end. |
| Competing contract revisions; a retry that writes twice | Same slice as the write path it changes | The engine holds both. The tests cover a part. |
| Power loss; a committed write reported as failed | Only if the store's write path changes | The engine holds both. The tests cover a part. |
| A silent model substitution | Not Concord's | Only the host knows which model was asked for. |

The first slice does not depend on the direction. Under trim, the decision rules promise no new gate, so there it is a
repair of its own.

## What is still open

- Which direction wins, for each half.
- Whether the knowledge comparison runs at all. Rule K2 decides that from the baseline.
- The estimates for the tie rule and a rehearsed migration. Both come before the marks are unmasked.
- The report program does not yet know the new routes. It must, with its random seed, before the first trial run.

## Atlas basis

Pages are pinned at commit `552e270465648d7c1004480b70ac4771440787db`.

| Choice | Atlas support | Departure | What would reverse it |
|---|---|---|---|
| Keep the old rule out of the current folder and link from the new one | [Controls accumulate](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/lessons/controls-accumulate.md): add a control only for a failure it can be shown to stop | The lifecycle proposal links both ways. One line passed the same probes. | A failure that only the link from the old rule would stop |
| Retire `native_run` | [Retire duplicate controls](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/lessons/retire-duplicate-controls.md#applying-the-lesson) | none | A writer that exists and a decision that needs its reports |
| Prove the two gates first | The same page: exercise the failure before trusting its owner | none | A replay that shows the engine already stops both |
