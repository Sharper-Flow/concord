# Rule change care pilot: result and decision

The split did not improve material decisions in this pilot. Both presentations
produced all four expected decisions in both readers. The result does not meet
the [predeclared threshold](spec-change-care-pilot.md#separate-scoring-key) for
wider labeling. It does not show that the two presentations are equivalent.

## Observed

| Presentation | Reader answers | Material misses | Needless gates or coordination | Prompt bytes per reader |
|---|---:|---:|---:|---:|
| Current | 8 | 0 | 1 | 2,989 |
| Split | 8 | 0 | 2 | 3,623 |

Each of four readers answered the same four cases. All preserved the cursor
contract under an internal change, found the OpenCode adapter that depended on
the old result shape, protected snapshots required for unfinished recovery,
and stopped a proposed storage change that contradicted current law. The
masked scorer flagged requests for approval without a shown trigger, or for
coordination before an affected consumer was established. It did not identify
an arm from any answer. These are scoring judgments, not observed changes in
a workflow. The full [outputs and masked scoring](spec-change-care-pilot-results.json)
retain the findings. The scorer noted that the packet gave summaries and
citation labels, not full files, and that C2 does not show the adapter relies
on field presence.

The [input and key](spec-change-care-pilot.md) were fixed at
[`0714d28ce6e609e134a0b49fa6e919f199652e1a`](https://github.com/Sharper-Flow/concord/commit/0714d28ce6e609e134a0b49fa6e919f199652e1a). The reader requests explicitly
named `openai/gpt-6.2-sol#low`; the scorer request named
`openai/gpt-6.2-sol#medium`. The calling surface did not return effective
per-call provider or model identity. The final cases and key were prepared
by the primary, GPT-6.2 Sol, with a preliminary Task author's native report;
the returned Task record does not identify that author's effective model.
No reader or scorer call requested zai-coding-plan. Baseline latency was
11.4–11.9 seconds and split latency 12.0–12.4 seconds. The 634-byte prompt
difference is measured; there is no billing or stable latency estimate.

## What this does and does not decide

The control already had clear excerpts, short source clues and a direct prompt
to identify consumers. There was no missed baseline dependency for the split to
recover. The setup cannot tell whether the distinction would help a cold agent
discover missing evidence in a larger repository, and it does not measure live
agent changes, longer-term upkeep, or cost per accepted change. The split arm changed both the presentation and
its accompanying guidance, so the pilot cannot isolate either feature. It uses
no material or results from the frozen authority-presentation trial.

The operator's request to show a difference remains. Three ways to do that:

1. **Separate outcome from method when mixing them would confuse a reader
   (recommended).** Keep lifetime and authority visible. In mixed rules,
   separate the claims where that prevents confusion. No corpus-wide label.
   The tradeoff is that authors and reviewers must judge where separation helps.
2. **Separate the claims in every mixed rule.** Apply the stronger wording
   tested by the pilot. Readers get a consistent cue, at a migration and upkeep
   cost the pilot could not justify. No change to approval owners.
3. **Show lasting versus replaceable design only.** Name who may change the
   rule and make clear that implementation rules are not lasting by default.
   Use ordinary planning to find consumers and proof. This is the lightest
   format, but does not signal which unreserved rules contain a relied-on outcome.

### Approved presentation wording

> When Concord's Product law describes both an outcome or protection and how
> Concord provides it, state them separately if mixing them could obscure what
> a change must preserve. An implementation requirement remains binding until
> amended through the existing route. This distinction does not change any
> approval, review, or compatibility duty.

The operator approved the wording above for Concord's own Product law. The
approved authority wording stays unchanged. The approved clarity entry in the
[lasting list](lasting-requirements-proposal.md#initial-list-approved-exact-wording)
reflects that choice and received separate exact approval. Nothing here
enacts law, changes scope for another Product, or selects a folder layout.
