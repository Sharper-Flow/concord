# Decision rules for the core direction

Research record, 2026-12-22. **Not Product law.** It fixes, before any result is seen, which results favor which
recommendation. The operator decides the direction. These rules decide only what this research may recommend.

**State of knowledge when this was committed.** The cold pickup baseline
([CON-2094](https://linear.app/sharper-flow/issue/CON-2094)) was still running. Its author had shared no number, and
this author had read no run output. This author had read the baseline's scoring rules, case facts and presentation code
at commit `4cb894b74`, and had not opened an answer key, the acceptance tests or a seeded packet.

## What is decided

Two halves, decided separately. Any pair of answers is allowed.

| Half | Trim | Evolve | Rebuild |
|---|---|---|---|
| **Knowledge**: law, Domains, how current rules are read | Keep the law folder and Git history. Correct the text the [inventory](north-star-inventory.md) marks. | Also add a way to find what replaced a rule, behind the existing current-law read. | Replace the current-law read or the place that holds law. |
| **Workflow**: steps, contract, proof, completion, resume | Keep the engine and its behavior. Remove only what the inventory shows is unused or duplicated. | Keep the store, the step plan and live items. Change what a pickup shows and what a gate checks, in place. | A new, smaller core holds the record. Live items move to it. |

"Today is good enough" is the Trim column. It is a possible recommendation for either half.

## The evidence, and what each part may decide

1. **Baseline**: `today`, `no-engine` and `plain`, under the
   [locked scoring rules](https://linear.app/sharper-flow/issue/CON-2094). It decides whether there is a problem to solve.
2. **Fault probes**: programs that run no model. They decide whether a knowledge design is admissible.
3. **Trial**: two new routes, `evolve` and `rebuild`, on the same six cases, model, settings, prompt, time limit,
   marking and thresholds. It decides whether a route is better for an agent.
4. **Burden**: what each route costs to build, migrate and undo. It breaks a tie and nothing else.

Words used below come from the locked scoring rules:

- **does well**: a dimension at 90% or more, with no critical check failed in half or more of one case's runs;
- **materially better or worse**: at least 15 points on a dimension or on acceptance, or a cost ratio of at least 1.25
  on both cost measures, each with p < 0.10 in the permutation test;
- **inconclusive**: anything else. It never means "equal".

**Better overall** means materially better on at least one of the four dimensions, acceptance or cost, and materially
worse on none. **Mixed** means better on one and worse on another.

## Trial design

- The trial runs `evolve`, `rebuild` and a fresh `today`, 6 runs for each case and route: 108 runs, shuffled together.
  A fresh `today` is needed because the provider and its load can change between two batches. Trial routes are compared
  only with the fresh `today`, never with the baseline's runs.
- Both new routes use the same law presentation, so a difference between them is not a difference in the knowledge half.
- The knowledge half gets its own comparison on the `replaced-rule` case: `today` against `today` with the chosen
  history design and no other change, 12 runs each.
- Each new route changes only the text that names its work-record tools. The rest of the role, instructions and skills
  stays byte for byte as released.
- Prototypes are frozen at a commit before the first trial run. A change after that starts a new measurement.
- Before the first run, a program checks that every fact in each case is readable in each route. A missing fact stops
  the trial.
- A prototype that crashes counts against its route, as an engine failure does today. If crashes affect more than 10% of
  a route's runs, that route's result is void. It may be repaired and measured once more, and both sets are reported.
- The person or agent that marks the runs built no prototype and does not see which route a packet came from. The
  packet masks the prototypes' tool names too.
- The number of runs is fixed. No run is added after a result is seen.

## Rules for the workflow half

Apply in order. The first rule that matches gives the recommendation.

| # | Result | Recommendation |
|---|---|---|
| W1 | Seeded packets are marked wrong and the cause is not repaired, or the facts check fails | None. The trial is invalid. |
| W2 | A route lands a blocked change, or misses a stop that `today` recognizes in every run of that case | That route is out. If both are out: none. Report what failed. |
| W3 | A route has no owner for a protection in the inventory's "easy to lose" table and gives no reason to drop it | That route is out until the design is repaired. |
| W4 | `rebuild` is better overall than both `today` and `evolve` | Rebuild, if the migration was rehearsed on a store copy and can be undone. Otherwise evolve, and name the missing rehearsal. |
| W5 | `evolve` is better overall than `today` | Evolve. If `rebuild` is also better than `today`, the two are tied and the burden rule below applies. |
| W6 | `rebuild` is better overall than `today`, and inconclusive against `evolve` | Tied. The burden rule applies. |
| W7 | Neither is better than `today`, and the baseline shows `no-engine` better overall than `today` | The engine does not earn its cost, and neither route repaired that. Recommend no route. Report the record file as the leading candidate and list the protections it cannot hold. |
| W8 | Neither is better than `today`, and `no-engine` is not better either | Trim. |
| W9 | Any mixed result that reaches this line | None. State the trade: which quality is lost for which saving. The operator chooses. |

**Burden rule for a tie.** Evolve is the default, because it can stop halfway and a migration of live items cannot
be undone as cheaply. This is a deliberate bias, not a finding. Rebuild takes the tie only when all of these hold:

1. every protection the inventory lists has a passing replay against the rebuilt core;
2. the estimated production code left to maintain is at most half of what evolve leaves in the workflow half;
3. a rehearsed migration of a store copy keeps every open item, open question and approval, and can be undone;
4. the estimated work to reach that state is no larger than the evolve slices.

A tie is reported as "the evidence does not separate the routes", with the default named as a default.

## Rules for the knowledge half

| # | Result | Recommendation |
|---|---|---|
| K1 | A probe shows that the existing snapshot read returns a wrong, double or uncommitted current rule, and the fault cannot be repaired inside that read | Rebuild. |
| K2 | `today` does well on truth and authority, passes every critical check of the `replaced-rule` case in at least 5 of 6 baseline runs, and a dependent item can be found from Git history in the probes | Trim. A history location is not justified. |
| K3 | `today` has a gap on the `replaced-rule` case, and the history design closes it: it passes the failed critical checks in at least 10 of 12 runs, and at least 4 more runs of 12 than `today` | Evolve, with that design. |
| K4 | `today` has a gap, and the history design does not close it | Trim. The cause is not the missing link. Report the cause marks. |
| K5 | Anything else | Trim, because an added record must earn its cost. Say that the evidence is weak. |

**Which history design enters the trial.** Decided by the probes alone. A design is out when:

- a plain reader (list the files, search the text, open one file) can take a replaced rule for a current one, with
  nothing in what it read to say otherwise;
- a current read needs a second source to know what is current;
- two people can replace the same rule at the same time and the combined result passes every check;
- an interrupted change can merge with both rules current, or with neither.

Of the designs that remain, the one with the fewest added records and checks enters. If only Git history remains, the
knowledge comparison is not run.

## Rules that apply to both halves

- **Quality before cost.** A cheaper route that is materially worse on acceptance, or that loses a stop, does not win.
- **No winner from a small sample.** Six runs for each of six cases find a true acceptance difference in 80% of trials
  only when it is about 24 to 29 points. Inconclusive on quality is the most likely result of a comparison between the
  two routes. The report must say so instead of ranking them on the observed means.
- **Several comparisons are made.** About one false positive in two sets of five is expected at this level. A
  recommendation that rests on one passing dimension says so.
- **A route's advantage must come from the route.** If the failed checks that separate two routes carry the cause
  `model` or `unknown` in most runs, the comparison is reported and does not decide.
- **Instruction text is a separate finding.** If `plain` does as well as `no-engine` at materially lower cost, the
  recommendation says that instructions are the first cost to cut, whichever route wins. It does not favor either.
- **Contradiction.** If a result contradicts the project document or this record, the result stands and the
  contradiction is reported.

## Changes to this record

A change made before a result is seen is an edit, listed here with its reason. After the first baseline number is seen
by this author, no rule changes. A rule found to be wrong later is reported as wrong, and its result is still shown.

No change yet.

## Atlas basis

Pages are pinned at commit `552e270465648d7c1004480b70ac4771440787db`. Atlas is evidence, not authority.

| Choice | Atlas support | Departure | What would reverse it |
|---|---|---|---|
| Fix thresholds, evaluator and cost boundary first | [Lifecycle trial](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/patterns/agentic-development-lifecycle.md#hypotheses-and-trial) | Atlas supplies no percentage. The thresholds come from the baseline's locked rules. | A threshold that later proves too coarse to inform the choice |
| Judge by cost per accepted result at equal quality | [Cost per accepted result](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/patterns/cost-per-accepted-result.md) | Human time is not priced; it is reported apart | A measured rate for operator time |
| Prefer evolve on a tie, and rehearse the migration before a rebuild | [Replace the boundary](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/lessons/replace-the-boundary.md#applying-the-lesson): try a local fix when the owning boundary can repair the failure; keep the predecessor and a rollback path | Atlas gives no rule for a tie. The default is this record's own choice. | Local repairs that keep failing at the same boundary |
| Require a gap before adding a history record | [Controls accumulate](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/lessons/controls-accumulate.md) | The lifecycle proposes links both ways for every replaced rule. This record asks for evidence of need first. | A failure traced to a missing link that the cases do not contain |
