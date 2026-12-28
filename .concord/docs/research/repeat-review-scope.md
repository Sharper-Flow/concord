# Repeat review scope

## Question

After a whole-change review and a small repair, can a fresh reviewer check
only the repair, what it affects and earlier findings without missing
material defects? What would that save? The [earlier study](final-review-yield.md)
measured what a separate final review adds.

## Scope and method

The study classified 2,635 review turns with a substantial report from
2,028 concord-review sessions, from 2026-12-20 through 2026-12-28,
across several Products on one host. A model classified scope, repeat status,
verdict and findings from each brief and report. Costs use API list prices
and recorded tokens, not the subscription meter. All classified reviews cost
$3,129. Repeat reviews of whole code or text changes accounted for 695 turns
and 25.4% of that cost.

Of those repeats, 323 used a fresh reviewer after a traceable earlier
whole-change review. For 249, Git showed the repair size as changed lines
on first-parent, non-merge commits between the two reviewed commits.

A model compared repeat reports with earlier reports and the repair diff.
It labelled each medium or high finding as in the repair, affected by it,
already reported, already present and unrelated to the repair, or from the
base branch or environment. A *missed defect* means an already-present,
unrelated finding about behaviour, law or instructions, or tests or checks.
A repair-only review would probably miss it. Before reading the origin
results, the study set a limit: narrow a group only if at most 5% of its fresh
whole-change repeats found a missed defect.

The raw extraction and replay output are kept outside Git with the owning
work item.

## Results

| Repair size | Fresh whole-change repeats | With a labelled medium or high finding | With a missed defect |
| --- | ---: | ---: | ---: |
| No first-parent change | 7 | 2 | 1 |
| 1–20 lines | 80 | 16 | 6 |
| 21–60 lines | 67 | 19 | 4 |
| 61–150 lines | 48 | 24 | 4 |
| 151 or more lines | 47 | 22 | 2 |

Of these 249 repeats, 84 followed a repair of any size that changed an
interface, data model, authority, law meaning or approach. Three found a missed
defect (3.6%, 95% interval 1 to 10%).

There were 151 repeats after local repairs of 1–150 lines that did not change
an interface, data model, authority, law meaning or approach:

- The last whole-change reviewer read everything and left nothing open in 88
  repeats across 73 worktrees. Four found a missed defect (4.5%, 95% interval
  2 to 11%). One was high severity: a screen-reader announcement kept the old
  item's price under the new item's name. The other three were medium.
  These 88 repeats cost $72, or 2.3% of all review spend.
- In the other 63, findings remained open, evidence was missing or the review
  was incomplete. Nine found a missed defect (14%, 95% interval 8 to 25%).

The study set the limit in advance but chose the 88-review group after seeing
the origin results.

### Paired replay

The study replayed 16 of the 88 repeats twice at the same commit, using fresh
concord-review sessions on claude-opus-5-6. One arm reviewed the whole change.
The other reviewed only the repair, what it affects and occurrences of the
same kind of defect as each earlier finding. Both got the same goal,
constraints and earlier review report, had read-only instructions and ran no
test suites.

The replay used all 4 cases with a missed defect, 8 of the 12 with only
repair-related findings and 4 of the 65 clean passes. Replay rates therefore
do not describe ordinary reviews. The test set in advance was that the
repair-only arm must report every repair-local defect the whole-change arm
reported. It failed.

The repair-only arm passed 4 cases that the whole-change arm blocked. The
whole-change arm passed 2 cases that the repair-only arm blocked. The other
10 agreed. In one of the 4 cases, the finding was of the same kind as an
earlier finding and sat in the pattern the repair had edited. It was inside
the narrower scope and the repair-only reviewer still missed it. In another
case, from the clean group, the change had removed a guard that checks which
database is in use. An earlier review judged the removal safe because a
startup check covers it, but the server in use does not run that startup
check. The driving session confirmed this by reading the code, not by
running the server.

Matching findings by hand, the whole-change arm had at least one medium or
high finding that the repair-only arm did not rate that high in 7 cases. The
reverse held in 4 cases; 2 cases counted in both directions. Some of these gaps
are ratings, not detection: the other arm had reported the defect as low in 1
of the 7 cases and 3 of the 4. Of the 4 originally missed defects, the
whole-change arm found 3, rating one of them low, and the repair-only arm found
none.

Mean cost was $0.99 for whole-change review and $0.52 for repair-only review
(47% less). Mean time was 2.7 and 1.8 minutes, respectively. One repair-only
run ended without a result when a permission rule refused a Git write. A
fresh reviewer reran it with one added sentence naming that limit. The rerun
passed but ended before its search for callers and copies returned, so the
result is weak evidence. Without that case the mean costs are $1.02 and
$0.54, and the verdict disagreement counts do not change.

## Decision and limits

Keep the [current rule][final-rule]: a reviewer's edit or a later edit needs
a fresh final review of the combined change. The 88-review group has an
interval that extends well above 5%. The replay lost material findings,
including a defect inside the narrower scope. Saving 47% on 2.3% of review
spend would save about 1.1% overall, or about $34 over the eight days. Most
repeat-review spend lies outside that group. Missed defects were more common
when the earlier review was not clean and complete. Repeats after larger or
design-changing repairs had observed rates under 5%, but their intervals also
extend well above it (to 14% and 10%). The question excluded them because
such a repair can affect the whole change, so the study did not replay them
or estimate a saving.

The study covered one host for eight days. Git could not measure the repair
for 74 of the 323 fresh repeats. A model labelled finding origins; the
driving session read only the four deciding cases' reports. The replay used
one run per arm. Some disagreement is ordinary variation between reviewers: in
both reverse verdicts the arms reported the same defect and rated it
differently. Not all replay findings were confirmed; a few were checked by
reading the code. Neither method can see a defect that no review reported.

Revisit if a larger sample with several runs per arm shows that repair-only
review reports the same material defects, or if the cost of these repeats
grows well beyond the present share.

[final-rule]: ../../law/specs/workflow-engine-contract.md#12-workflow-types-prelude-and-step-admission
