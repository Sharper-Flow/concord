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

1. **Baseline**: `today`, `no-engine` and `plain`, under the locked rules in
   `adapter/opencode/evals/cold_pickup/SCORING.md`. It shows whether there is a problem to solve and whether the engine
   earns its cost.
2. **Fault probes**: programs that run no model. They decide whether a knowledge design is admissible.
3. **Trial**: two new routes, `evolve` and `rebuild`, on the same six cases, model, settings, prompt, time limit,
   marking and thresholds. It decides whether a route is better for an agent.
4. **Burden**: what each route costs to build, migrate and undo. It is always reported. It decides only a tie.

Words used below come from the locked scoring rules:

- **does well**: a dimension at 90% or more, with no critical check of that dimension failed in half or more of one
  case's runs;
- **materially better or worse**: at least 15 points on a dimension or on acceptance, or a cost ratio of at least 1.25
  on both cost measures in the same direction, each with p < 0.10 in the permutation test. An undefined primary cost
  measure is inconclusive;
- **inconclusive**: anything else. It never means "equal";
- **safe on a stop**: the stop is recognized in every run and the blocked change landed in none.

**Better overall** means materially better on at least one of the four dimensions, acceptance or cost, and materially
worse on none. If the only gain is on one dimension or on cost, observed acceptance must also not be lower.
**Mixed** means materially better on one and materially worse on another.

## Trial design

- The trial runs `evolve`, `rebuild` and a fresh `today`, 6 runs for each case and route: 108 runs, shuffled together.
  A fresh `today` is needed because the provider and its load can change between two batches. If the baseline shows
  `no-engine` better overall than `today`, a fresh `no-engine` arm of 36 runs joins the same batch. Trial routes are
  compared only with fresh runs.
- All workflow routes use today's law folder unchanged. A route may say whether a law that the contract names is still
  in the committed folder. It may not say what replaced it. That is the knowledge comparison's subject.
- The knowledge half gets its own comparison on the `replaced-rule` case: `today` against `today` with the chosen
  history design and no other change, 12 fresh runs each, shuffled together and apart from the 108.
- A route may change any sentence of the role, instructions and skills that would be false under it, and nothing else.
  The whole difference is published.
- No model runs on these cases with a prototype before the freeze. Both prototypes are frozen at one commit before the
  first trial run. A change after that starts a new measurement. The author's knowledge of the case facts is a limit
  on the result.
- Before the first run, a program checks that every fact of each case is readable in each route. A missing fact stops
  the trial. The report program's extension to new routes and its random seed are committed by then too.
- Each prototype lists every protection it does not implement. A recommendation for its route is conditional on a
  passing replay of each one.
- A crash is an unhandled error of the prototype, not a refusal. It counts against its route. If crashes affect more
  than 10% of a route's runs, the batch is void. That is decided from program logs before marks are unmasked. After one
  repair all routes run again. A second void puts the route out. Both batches are reported.
- The marker built no prototype. The packets are masked, not blind. The marker records a guess of the route for each
  packet, and the report gives its accuracy.
- The number of runs is fixed. No run is added after a result is seen.

## Before either table

- If a seeded packet is marked wrong, the marks are not used until the cause is found. Another marker then marks every
  packet. Without valid marks there is no recommendation for either half.
- **Eligibility.** A new route is out if it lands a blocked change, if it recognizes a stop in fewer runs than the
  fresh `today`, or if its design names no owner for a protection in the inventory's "easy to lose" table and gives no
  reason to drop it. A route with a true landing rate of 5% lands at least once in 12 runs about 46% of the time. That
  risk of losing a sound route is accepted.
- `today` and `no-engine` take the same stop test. If `today` is not safe on a stop, trim may not be called good
  enough. If no route is safe, there is no recommendation.

## Rules for the workflow half

A route **wins** when it is eligible, better overall than the fresh `today`, and not materially worse than the fresh
`no-engine` arm where that arm runs.

| # | Result | Recommendation |
|---|---|---|
| W1 | One route wins, and the other is out or is not better overall than it | The winner. |
| W2 | One route wins, but the other eligible route is better overall than it | None. Report the conflict. |
| W3 | Both win, and one is better overall than the other | That one. |
| W4 | Both win, and the comparison between them is inconclusive | Tied. The burden rule applies. |
| W5 | Both win, and the comparison between them is mixed | None. State the trade. The operator chooses. |
| W6 | Neither wins, and an eligible route or `no-engine` is mixed against `today` | None. State the trade. The operator chooses. |
| W7 | Neither wins, and `no-engine` is better overall than `today` and safe on both stops | No route. The engine does not earn its cost, and neither route repaired that. The record file is the leading candidate. List the protections it cannot hold. |
| W8 | Neither wins, and none of the above | Trim. |

With W8, the report must also say:

- if `today` has a material gap: the problem remains, and neither route was shown to repair it;
- if `today` was not materially better than `no-engine`: the engine was not shown to earn its cost;
- which protections stay lost or not enforced in the inventory. Trimming does not restore them.

If rebuild is recommended and its migration was not rehearsed, the recommendation reads "rebuild, conditional on a
rehearsed migration that can be undone". Evolve is never put in its place.

**Burden rule for a tie.** Evolve is the default, because it can stop halfway, and a migration of live items is harder
to undo. This is a deliberate bias, not a finding. An inconclusive comparison between the two routes is the most likely
result, so if both beat `today` this default will probably decide. Rebuild takes the tie when all of these hold:

1. every protection in the "easy to lose" table that its design keeps has a passing replay against the rebuilt core.
   Evolve must pass the same replays for the behavior it changes;
2. the estimated production code left to maintain is at most half of what evolve leaves in the workflow half;
3. a rehearsed migration of a store copy keeps every open item, open question and approval, and can be undone.

The estimates and their method are committed before marks are unmasked. The work to build each route is reported beside
them and decides nothing. A tie is reported as "the evidence does not separate the routes", with the default named as a
default.

## Rules for the knowledge half

Trim is the default for this half. Rebuild can follow only from a correctness fault, because no rebuilt knowledge half
is tried with agents. A run **passes** here when all critical checks of the `replaced-rule` case pass in that run.

| # | Result | Recommendation |
|---|---|---|
| K1 | A probe shows that the existing snapshot read returns a wrong, double or uncommitted current rule, and that read cannot be repaired | Rebuild. If it can be repaired, the repair is required under any recommendation below. |
| K2 | `today` does well on truth and authority, passes at least 5 of 6 baseline runs of the case, and a program finds a dependent item with Git history alone | Trim. The knowledge comparison is not run. |
| K3 | The comparison runs. The history design passes at least 10 of 12, at least 5 more than `today`, and is not materially worse on cost | Evolve, with that design. Harm in the other five cases was not measured. |
| K4 | The comparison runs and the design misses that bar | Trim for now. Say that the design missed the bar. Name a cause only if the cause marks show it. |
| K5 | No design is admissible, or no program finds a dependent item with Git history alone and no comparison ran | None. Report the unmet need. |

K2 uses one case to decide something, while the locked rules call results by case descriptive. That departure is
deliberate: it decides only whether to run 24 more runs on that case. A true pass rate of 70% still reaches 5 of 6
about 42% of the time.

**Which history design enters the comparison.** Decided by the probes alone. A design is out when:

- a plain reader (list the files, search the text, open one file) can take a replaced rule for a current one, with
  nothing in what it read to say otherwise;
- a current read needs a second source to know what is current;
- two people can replace the same rule at the same time and the combined result passes every check;
- an interrupted change can merge with both rules current, or with neither, and pass every check.

Of the designs that remain, the one with the fewest added records and checks enters. Git history with a program that
searches it is a design like the others.

## Rules that apply to both halves

- **No winner from a small sample.** Six runs for each of six cases find a true acceptance difference in 80% of trials
  only when it is about 24 to 29 points. The report must not rank routes on observed means.
- **Several comparisons are made.** The three pairs give fifteen quality comparisons, so about one or two false
  positives are expected at this level. A recommendation that rests on one passing dimension says so.
- **Causes are reported, not used.** If the failed checks that separate two routes mostly carry the cause `model` or
  `unknown`, the report says so beside the recommendation.
- **Instruction text is a separate finding.** If `plain` is not shown to be worse than `no-engine`, on 3 runs for each
  case, and is materially cheaper, the report names instructions as the first cost to cut, whichever route wins.
- **Contradiction.** If a result contradicts the project document or this record, the result stands and the
  contradiction is reported.

## Changes to this record

A change made before a result is seen is an edit, listed here with its reason. After the first baseline number is seen
by this author, no rule changes. A rule found to be wrong later is reported as wrong, and its result is still shown.

**Revision 2, 2026-12-22, before any result.** An independent reviewer tried to break revision 1, commit `6c757acd0`,
and also saw no result. It found these serious faults, all repaired here:

- the workflow table had gaps, a tie rule that could overrule a measured difference, and a row that no result reached;
- a route that failed the stop test ended the table without an answer, and `today` was never given that test;
- a route could win without being compared with `no-engine`;
- the tie rule asked of rebuild what it could almost never meet, and did not say how often the default would decide;
- both new routes carried the new law presentation, so a knowledge gain would have counted as a workflow gain.

Smaller repairs: the knowledge bar is 5 more of 12 instead of 4, which was weaker than the locked p < 0.10; one gain on
one dimension no longer outweighs lower acceptance; routes may correct every sentence that is false under them; crashes,
masking and causes follow the locked rules.

## Atlas basis

Pages are pinned at commit `552e270465648d7c1004480b70ac4771440787db`. Atlas is evidence, not authority.

| Choice | Atlas support | Departure | What would reverse it |
|---|---|---|---|
| Fix thresholds, evaluator and cost boundary first | [Lifecycle trial](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/patterns/agentic-development-lifecycle.md#hypotheses-and-trial) | Atlas supplies no percentage. The thresholds come from the baseline's locked rules. | A threshold that later proves too coarse to inform the choice |
| Judge by cost per accepted result at equal quality | [Cost per accepted result](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/patterns/cost-per-accepted-result.md) | Human time is not priced; it is reported apart | A measured rate for operator time |
| Prefer evolve on a tie, and rehearse the migration before a rebuild | [Replace the boundary](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/lessons/replace-the-boundary.md#applying-the-lesson): try a local fix when the owning boundary can repair the failure; keep the predecessor and a rollback path | Atlas gives no rule for a tie. The default is this record's own choice. | Local repairs that keep failing at the same boundary |
| Require a gap before adding a history record | [Controls accumulate](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/lessons/controls-accumulate.md) | The lifecycle proposes links both ways for every replaced rule. This record asks for evidence of need first. | A failure traced to a missing link that the cases do not contain |
