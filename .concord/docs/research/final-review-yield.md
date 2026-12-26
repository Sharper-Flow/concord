# Final review yield

## Question

How often does the final whole-change review find a defect that no earlier
review of the same item reported, and in which cases?

## Scope and method

The study covered 286 change, fix and removal items completed from 2026-12-11
through 2026-12-25 with a recorded final review, across several Products on one
host. Of 756 linked review sessions, 754 were readable. The linked reviews ran
on claude-opus-5-5 (463), claude-opus-5-6 (281) and gpt-6.2-sol (10). A
further 189 unrecorded concord-review sessions were matched to items by parent
session and time. For 19 items no review transcript was readable, so the study
relied on recorded notes. The raw extraction is kept outside Git with the
owning work item.

The recorded results show that 34 of 394 final reviews (9%) made a fix. Those
records do not isolate what a separate final review adds. For 82 of 286 items,
one session was linked to both the implementation and final steps. In 34 of
those items, one clean review of one slice at one commit served both steps.
The records omitted 62 of 540 final review turns.

The study rebuilt each item's reviews in time order from transcript assignments
and reports. A model extracted each final-turn finding, its severity, kind and
origin, and whether an earlier turn had reported it. A material new finding is
one of medium severity or higher about behaviour, law or instructions, or
tests and checks. Five concord-research helpers reread the retained
transcripts and notes of all 61 items in the deciding case and 19 comparison
items. They knew the question but not the classification or the decision it
would inform.

The decision limit was set before reading the results: narrow a case only if
final reviews found behaviour defects, including wrong law, in at most 5% of
its items and the sample was large enough to support that conclusion. The
study set no numerical minimum sample size.

## Results

| Case before the final review | Items | Material new finding |
| --- | ---: | ---: |
| Any item with a separate final review | 237 | 47 (20%) |
| Several slices | 72 | 28 (39%, 95% interval 28 to 50%) |
| One slice, earlier reviewer made repairs | 90 | 16 (18%, 11 to 27%) |
| One slice, earlier review passed, commit unchanged | 56 | 2 (4%, 1 to 12%) |

The 14 one-slice items in other states were too few to judge. The helpers
confirmed 56 of the 61 items in the deciding case. The other five had several
slices or could not be settled. One of those five had a medium finding: browser
evidence was missing. The missing test then passed without a code change.

The case is set by the last review before the final one. In six of the 56
items, an earlier implementation review had blocked or repaired the change. Both
items with a material new finding are among those six. The other 50 had none.

The helpers judged that a new finding should have blocked delivery in six of
the 19 comparison items. The earlier reviewer had made repairs in all six.
Fisher's exact test, one-sided, comparing 2 of 56 with 16 of 90: p = 0.008.

In one of the two cases, the final reviewer found an architecture reference
page that contradicted the amended law. Checking that page is a duty only a
review briefed as final carries. An earlier reviewer had repaired that change,
so the narrowed rule would still require a later review briefed as final. In the other case,
the material finding was a medium test-fixture failure caused by a commit made
after the final review first passed. The narrowed rule would send that edited
change to a fresh reviewer. The final reviews of that item also found defects
in the original change and rated them low. The helper judged that two of those
should have blocked delivery: a command that fails on older releases during a
rollout, and three test fixtures that fail on a reused database.

The decision limit counts wrong law or instructions as behaviour and sets no
minimum severity. On that definition, the same two of the 56 items had a new
defect (4%, interval 1 to 12%). Only one had such a defect rated medium or
higher (2%, interval 0.3 to 9%). None had a runtime defect that its reviewer
rated medium or higher (interval up to 6%). Two further items had medium
findings about a pull request body and a planned verification step. The
material count excludes those kinds.

Final reviews caught these defects elsewhere:

- A security exception guard whose cache-age check could never fail (one slice, repaired).
- A duplicate-merge guard that treated malformed flags as empty, introduced by an earlier repair (several slices).

## Decision and limits

Keep a separate final review for changes with several slices and for any
change the reviewer repaired. For a one-slice change, one review briefed as
the final review of the whole change may serve both steps if it passes without
edits and nobody edits the change afterwards. A final review in this case took
a median of 0.8 minutes, so the saving is small.

The observed rate, 4% both on the limit's definition and for all material
findings, is under the 5% limit. The interval reaches 12%, so the sample is too
small to show that the true rate is under it, and that half of the decision
limit is not met. Narrowing the rule is therefore a judgement call, not a
result the study proves. Its grounds are that few final reviews in this case
found anything material, that the narrowing is easy to reverse, and that every
change still gets one independent review. The decision relies on briefing that
review with the final duties. The study did not measure that arrangement. The
56 items were reviewed at an unchanged commit, so the study did not measure
updates from the default branch after review separately.

Only the deciding case was reread in full. The other rows rely on model
extraction with a 19-item check. The method cannot see defects that no review
found. The study covered one host for two weeks.

Revisit the decision if a later sample shows material misses in one-slice
changes delivered on a single review.
