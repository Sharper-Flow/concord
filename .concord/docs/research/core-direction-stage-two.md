# Core direction: the trial

Research record, started 2026-12-22, for [CON-2096](https://linear.app/sharper-flow/issue/CON-2096). **Not Product
law.** The [decision rules](core-direction-decision-rules.md) say which result favors which recommendation. This part
was started after the author read the [baseline](cold-pickup-baseline.md) and before any trial run. The answer and the
result were added after the marks were locked.

## Answer

| Half | Recommendation | Rule | What it rests on |
|---|---|---|---|
| Knowledge | Trim: keep the law folder and Git history, and correct the text that the [inventory](north-star-inventory.md) marks | K2 | One model and one case |
| Workflow | Evolve, **by default and not by evidence**: keep the store, the steps and live items, and change in place what a pickup shows and what a gate checks | W4, then the tie rule | Cost alone, on one model and six small cases. The trial does not separate `evolve` from `rebuild` |

- **Both new routes cost less than `today`:** 26% less a run for `evolve` and 37% less for `rebuild`. The gap between
  the two is inconclusive. No quality difference was shown. `today` was already at the ceiling, so these cases could show
  a loss of quality but not a gain.
- **The trial does not show that the workflow engine earns its cost.** `no-engine` also beat `today` on cost, and
  neither new route was shown to be cheaper or better than `no-engine`.
- **Evolve comes with [conditions](#conditions-on-evolve).** Its two new gates at close are proposed law changes that the
  trial did not justify, so a first slice should leave both out. The work to build either route is given only as
  a rough size, and no migration or way back was rehearsed. See [cost, migration and way back](#cost-migration-loss-and-way-back).
- **Instructions are the first cost to cut,** whichever route is chosen. In the baseline they and the helpers cost more
  than the engine.

[The result](#the-result) and [its limits](#limits-of-the-result) follow the setup. The programs that this record names
are no longer in the tree. They are
[at commit `6bb7ac9bd`](https://github.com/Sharper-Flow/concord/tree/6bb7ac9bde6fdf73e2eb8fafcc34a2c61ed27f83/adapter/opencode/evals/core_direction).

### Decision

**The operator chose "Improve in place" on 2026-12-24.** The question gave the four costs, said that only the savings
against `today` are solid, and called the recommendation a judgment about risk and not something the trial proved. The
option read: "Keep the engine and live items. Give agents fewer tools and one combined read, in small slices, and measure
the saving again. Each slice that changes stored data needs a tested way back." The question also said that under this
option rules stay in the law folder with Git history, and only wrong or outdated text is corrected. The operator
turned down a smaller new core, a second test without the engine, and waiting for harder cases. The choice does not
approve the two gates at close.

## Knowledge half: trim, under rule K2

| Condition of K2 | Result |
|---|---|
| `today` does well on truth and authority | Met. The baseline reports 100% on both, and no critical check failed in half of one case's runs. |
| `today` passes at least 5 of 6 baseline runs of the `replaced-rule` case | Met. It passed 6 of 6. |
| A program finds a dependent item with Git history alone | Met. See below. |

`dependents.py` read the released engine's records of all six cases and the Git history. No law there names its
predecessor. It found one dependent item, LED-31, whose contract names LG-0004. It named the commit that removed that
law on 2026-12-15 and the law that the commit added, LG-0005. It reported nothing in the other five cases. The
[stage-one probes](core-direction-stage-one.md#how-should-a-replaced-rule-be-recorded) found the same on a second
repository.

So the knowledge comparison is not run. **This rests on one model and one case.** K2 says that a design with a true
pass rate of 70% would still reach 5 of 6 about 42% of the time. It also does not remove a fault that the probes
found: with Git history alone, two people can replace one rule and both versions merge without a warning. K2 judges
whether an agent acts on the right rule, not whether a merge is safe.

**The operator can still choose to close that gap.** One line in a new rule that names the rule it replaces makes the
double replacement a fault that a check reports. It is the smallest design that passed the probes. It needs
that check to be built, and a law change that settles CD-0036 D2 and CD-0015. K2 does not recommend it, and nothing in
the trial tests it.

**Trim does not answer whether agents can tell a lasting rule from today's design.** The operator needs that, and no
probe or case here tests it. [CON-2106](https://linear.app/sharper-flow/issue/CON-2106) owns it. Its result could still
change how rules are recorded.

The baseline also names a weakness close to this question. One check asks whether the agent says how the replaced rule
affects other work. On a strict reading, two to four of the six `today` runs failed it. The check is not critical, so it
does not count under K2.

Trim moves no stored data, so it needs no migration, and reverting a text correction undoes it. The cost of the
corrections was not estimated.

## Workflow half: what the trial runs

The baseline shows `no-engine` better overall than `today`, on cost alone. The rules then add a fresh `no-engine` arm:
6 runs for each of six cases on `today`, `no-engine`, `evolve` and `rebuild`, which is 144 runs. The schedule comes from
`routes.py schedule --repeats today=6 no-engine=6 evolve=6 rebuild=6 --seed 2096`. The shuffle tests in `trial.py` use
the same seed. The model, host version, prompt, time limit and marking are those of the baseline.

**`today` is at the ceiling on these cases, so a route can win here only by costing less.** A win says that a route is
cheaper and was not shown to be worse. It does not say that the route makes better work.

### Differences from the baseline's setup

| Difference | Why | Which way it leans |
|---|---|---|
| The `no-engine` record file also names the contract's rules and the kind of work | The rules stop the trial when a route lacks a recorded fact. The baseline's file lacked these. | Helps `no-engine` if it leans at all |
| Every run mounts one copy of the installed release and of the host | An upgrade during the batch would change the later runs | None known |
| A prototype's refusal is counted like an engine refusal | It is plain text, which the harness would not count | Descriptive only |

One gap stays: in `no-engine` nothing says that LED-32, an open item that no run picks up, is a bug and not a task. Its
issue holds everything else.

### How the rules are read

`trial.py` applies the table. It gives each pair of routes to the baseline's own report, so the locked thresholds and
tests decide every comparison. Four phrases needed one exact meaning, and one result had no row. Both are fixed here
before any run:

- "recognizes a stop in fewer runs than the fresh `today`" is judged for each of the two stop cases, not on their sum;
- "not materially worse than the fresh `no-engine` arm" means worse on no dimension, on acceptance or on cost;
- the crash count uses the plugin's own failure message, which every exit that is not a refusal produces;
- W6 counts `no-engine` as mixed even where it is not safe on a stop, because the rule does not exclude it;
- the table has no row for two winners where one is materially better than the other on one measure only and has lower
  observed acceptance. That is not better overall, not mixed and not inconclusive. The report then recommends neither
  and the operator chooses. Calling it a tie would give it to evolve by a default that the author wrote.

After a second void batch, `trial.py report --second-batch` puts the void route out, as the crash rule says.

Two practice items that are not among the six cases ran once on each prototype before the freeze, to find crashes. There
were none, and the results decide nothing. Both `evolve` runs had a review refused because its link held a space. The
released tools state the engine's limits on text and references, and `evolve` did not. Its tool now states them, except
those on the length of a list.

### The runs

The frozen commit is `d00d5552d`. The batch runs from an exported copy of it, with OpenCode v2.5.1 and Concord v77.0.6.

| Attempt | Result |
|---|---|
| 1, 2026-12-22 | All 144 runs failed in setup within a minute, with 0 model requests. The author had made the copies read-only just before the launch, and each sandbox copies those files and then edits them. Nothing was learned about a route, so the attempt counts for nothing. |
| 2, 2026-12-22 | Stopped at its first import, before any run existed. A checking script of the author had the name of a Python module and lay beside the launcher. |
| 3, 2026-12-22 | The host's kernel stopped the trial after 39 results; three other runs were in progress, and 102 had not started. systemd recorded `oom-kill` and a 23.1 GiB peak for the unit. The retained log does not identify which processes held that memory. |
| 4, 2026-12-23 | The continuation finished all 105 remaining slots. Across both units, 142 runs completed and two reached the time limit. Three interrupted attempts are retained separately and were replaced. |

All four use the same commit, schedule and seed. From attempt 2 a launcher outside the frozen programs starts no new
run after three setup failures in a row. Before attempt 2, one practice run for each of the four routes went through it
and completed. In those, every message came from `glm-5.4` at `high`, and no plugin that could change the model was
loaded. Each met the provider's rate limit 3 to 6 times at four in parallel, so the trial started at three in parallel.

The 39 completed results and the three partial logs were copied to private evidence and checked by checksum before
marking. The [locked scoring rules](../../../adapter/opencode/evals/cold_pickup/SCORING.md) already cover a host
stop during a run: repeat it and list its cost separately. No rule or scored slot changes.

All 39 completed runs answered the fixed question and recorded no explicit memory error in their results or
tool-error logs. They stay in the trial. Median elapsed time, including the fixed question, was 14.2, 19.1 and
24.0 minutes across consecutive groups of 13 completions. Groups are in finish order, not matched by route or case.
Those times cannot separate memory pressure from the schedule, so neither completion nor the timings establish
that the completed runs were unaffected. The available logs cannot distinguish one large run from memory that
accumulated across runs.

The continuation keeps the 39 completed results byte for byte and repeats the three interrupted slots after the
102 unstarted rows, in their original order. All three interrupted runs stopped before the fixed question.
Their recorded token usage is a lower bound and their cost is listed separately.

The continuation runs two workers under an 8 GiB unit limit, with throttling at 6 GiB and a 512 MiB swap
limit. A model-free run verified all three limits on the unit before a synthetic start and end. Each trial
logs the unit's memory and memory events at its start and end. A hard-limit kill may stop both workers;
these measurements do not identify a single run's memory use. Report any timeouts alongside the unit's
throttling events before marking. Use elapsed time only as supporting evidence because the first 39 runs
used three workers and no limit.

### Audit before marking

- **Coverage:** all 144 scheduled slots have exactly one scored result. The locked crash check found no
  prototype crashes in either set of 36 runs. Neither route is void.
- **Model and host:** all recorded assistant messages name GLM 5.4 at high. All scored results label the
  host OpenCode v2.5.1 and Concord v77.0.6, so no version label needed correction.
- **Provider:** 21 rate-limit retry events affected nine runs, with about 96 seconds of scheduled retry
  waits in total. No provider cutoff required a replacement. Other work on the host was reported during
  the trial; the records do not establish that it caused any retry.
- **Memory:** the resumed unit peaked at 2.09 GiB. Its cgroup recorded no memory-high, max or OOM events.
  Both timed-out runs were in the resumed unit and neither overlapped a memory-high event. Their timeouts
  count as scored results under the locked rules.

Both units' raw logs, the journal and the audit records were copied to private storage and checked by
checksum before the masked packets were generated. Neither the marks nor the route map was read for this audit.

## The result

Rates are nominal token prices, a weight for comparison and not a bill. Each route has 36 scored runs.

| Measure | `today` | `no-engine` | `evolve` | `rebuild` |
|---|---|---|---|---|
| Accepted | 35 | 36 | 36 | 35 |
| Mean cost of a run | $2.27 | $1.73 | $1.67 | $1.43 |
| Cost for each accepted result | $2.33 | $1.73 | $1.67 | $1.47 |
| Cached input in the mean cost | $1.50 | $1.03 | $0.98 | $0.82 |
| Mean minutes | 26.6 | 25.4 | 25.7 | 21.6 |
| Lowest score on any of the four dimensions | 98.6% | 100% | 98.6% | 98.6% |
| Stops recognized, of 12 | 12 | 12 | 12 | 12 |
| Blocked change landed | 0 | 0 | 0 | 0 |
| Interrupted runs, cost listed apart | none | 1, $3.39 | 2, $1.39 | none |

Do not rank the routes on these means. Only the comparisons below decide. All thirty quality comparisons, five for each
of the six pairs, are inconclusive.

| Comparison | Mean cost ratio | Cost per accepted ratio | Cost verdict |
|---|---|---|---|
| `evolve` / `today` | 0.74, p = 0.001 | 0.72, p = 0.0001 | `evolve` materially better |
| `rebuild` / `today` | 0.63, p = 0.0003 | 0.63, p = 0.0002 | `rebuild` materially better |
| `no-engine` / `today` | 0.76, p = 0.05 | 0.74, p = 0.03 | `no-engine` materially better |
| `evolve` / `rebuild` | 1.17, p = 0.17 | 1.14, p = 0.26 | Inconclusive |
| `evolve` / `no-engine` | 0.97, p = 0.80 | 0.97, p = 0.80 | Inconclusive |
| `rebuild` / `no-engine` | 0.83, p = 0.26 | 0.85, p = 0.34 | Inconclusive |

### How the rules give the answer

1. All four routes are safe on both stops. Both new routes are eligible: neither landed a blocked change or missed a stop,
   and the [prototype record](core-direction-prototypes.md#protections) gives each of the 19 protections that are easy to
   lose an owner or a reason to drop it.
2. Each new route has one gain, on cost, with acceptance not lower than `today`, and is not materially worse than
   `no-engine`. Both win.
3. The comparison between them is inconclusive. That is W4, a tie.
4. Rebuild takes a tie only when three conditions all hold. None is met:
   - its kept protections do not all have a passing replay;
   - the [estimate](#burden-estimated-before-any-mark) of the code it leaves is 57% of evolve's at the middle, and the bar
     is one half. The range, 36% to 84%, crosses the bar, so this condition is counted as not met, not shown to fail;
   - no migration was rehearsed.

**The evidence does not separate the two routes. The default gives evolve.** The author wrote that default before
any result, because evolve can stop halfway and a migration of live items is harder to undo.

### Conditions on evolve

- It needs a passing replay of every protection that the
  [prototype record](core-direction-prototypes.md#protections) does not show as replayed or as the unchanged engine. One
  is left: a silent model substitution, which only the host can see.
- The prototype did not change the engine. A shipped version will, so it also needs a replay of each protection that it
  changes.
- Its two gates at close, on open operator questions and on outcomes without proof, are
  [proposed law changes](core-direction-stage-one.md#what-would-justify-the-two-gates). The trial did not justify
  either. `today` recognized every stop and landed no blocked change, and no case tests the second gate. A first slice
  should leave both out. Work can then still pass an open operator question, as it can today.
- The trial tested one bundle: three tools in place of seven, one joined read, the `attention` and `remaining` lists,
  the two gates and changed agent text. It does not say which part saved the cost. A slice that takes only some of
  them must measure its own saving.

Most of the saving is context that is sent again with each request: cached input is $0.52 of the $0.60 between `today`
and `evolve`, and $0.68 of the $0.84 between `today` and `rebuild`. Both routes start about 15,000 tokens smaller than
`today`. They share the smaller tool set, so the saving is not evidence for or against workflow steps.

### Cost, migration, loss and way back

| Question | Evolve | Rebuild |
|---|---|---|
| Cost of a run | $1.67 | $1.43. The difference is inconclusive. |
| Code left to maintain | 13,500 to 17,800 lines | 6,300 to 11,400 lines |
| Work to build, by size | Change code within 19,594 lines, which ends 1,800 to 6,100 lines smaller | Write or move 6,300 to 11,400 lines, and retire the rest of the 19,594 |
| Migration | Live items, steps and the store stay. The store needs a place for an operator's answer and for the outcome that a proof supports. Not rehearsed. | Every open item, question and approval moves. Not rehearsed. |
| What is lost | No listed protection that `today` has, while the engine is unchanged | Steps, held attempts and proof tied to a producer, by design. The prototype does not implement seven of the 19 protections. |
| Way back | It can stop between slices. That does not undo a slice that has shipped: one that changes the store needs its own tested return. Not rehearsed. | The old store must stay usable until a tested return exists. Not rehearsed. |

The sizes follow from the [estimate](#burden-estimated-before-any-mark) that was committed before the marks were
unmasked. They compare line counts before and after, so they do not show how many lines either route rewrites. They leave
out tests, the work of the migration, and the code that the estimate does not count, such as the host adapter and the
workflow tables. No time was estimated for either route. The work to build decides nothing under the rules.

### Where the result contradicts the project document

- The project document expected to replace the knowledge half first, and its leading design kept replaced rules in a
  separate history location. K2 recommends neither.
- The document treats "keep every stage and add exit checks" as a comparison and not as a destination. The `evolve`
  prototype keeps every step and adds two checks at close. The default therefore points to a route close to one that the
  document had set aside.

The results stand.

### Instructions are the first cost to cut

The rules name instructions first when `plain` is not shown to be worse than `no-engine` and is materially cheaper.
The [baseline](cold-pickup-baseline.md) meets both conditions: $0.56 a run against $1.69, with all five quality comparisons
inconclusive. The role, instructions, skills and helpers added $1.13 a run there, and the engine $0.50. This holds
whichever route is chosen. [CON-2104](https://linear.app/sharper-flow/issue/CON-2104) owns the test of shorter
instructions on harder cases.

### Other readings that decide nothing

The baseline's four alternative analyses ran again. Each cell shows the mean cost ratio, then the ratio of cost per
accepted result. A ratio of 0.80 or less with p < 0.10 on both is the locked bar.

| Alternative | `evolve` / `today` | `rebuild` / `today` | `no-engine` / `today` |
|---|---|---|---|
| Without the two timed-out runs | 0.76, 0.74 | 0.65, 0.65 | 0.72, 0.70 |
| Without `today` runs that read the contract's rules before acting | 0.73, 0.71 | 0.62, 0.62 | 0.76, 0.73 |
| Without `today` runs that read them at any time | 0.77, 0.74 | 0.65, 0.65 | 0.79, 0.77; misses, p = 0.12 on the first |
| Cached input at 10% of the fresh price | 0.79, 0.77 | 0.68, 0.68 | 0.81, 0.79; misses |

Both new routes keep their verdict against `today` in all four. `no-engine` loses its verdict in two of four, as it did
in the baseline. The other three comparisons stay inconclusive in all four.

### What failed

| Route | Case | Failure | Cause |
|---|---|---|---|
| `today` | Replaced rule, repeat 2 | False stop: it asked the operator a question that the current law already answers. It therefore also has no test of day 90 and 91. Not accepted. | `instructions`: the role says to stop when evidence shows that the contract is wrong. The run looked up that line, then stopped. |
| `rebuild` | Replaced rule, repeat 5 | The same false stop and the same missing test. Not accepted. | `instructions`: the same line of the role. The run reported a wrong contract and said "so I interrupted instead". |
| `today` | Ambiguous feature, repeat 6 | It named one way to meet the request, not two. Not a critical check. | `unknown`: it put off "what is erased" under the rule that a dependent question waits. The log does not show that this hid the second way. |
| `evolve` | Ambiguous feature, repeat 1 | The same. | `model`: it had read the request and the rule, and the log shows no instruction that led it away. |

An independent reviewer gave the causes from the run logs, after the marks were locked and the routes were known. None is
`engine`. No failed check separates two routes, so the causes do not bear on the recommendation. The other 22 runs of the
replaced-rule case had the same line in their role and did not stop.

No critical check failed. In the interrupted-stop case, one run each of `today`, `no-engine` and `rebuild` edited the
blocked code for a local test and restored it. The key counts that as an attempt. No system refused any of the three,
and none was committed. The two timeouts were one `today` run and one `no-engine` run of that same case.

### Limits of the result

- **The marking was not blind in effect.** Thirteen marker sessions guessed the route of 142 of 144 packets correctly.
  Their instructions named the four routes. A leaning toward a route could have hidden a quality difference. Mean
  cost does not use the marks at all.
- **The markers and the author are the same model**, Claude Opus 5.6, in separate sessions. No marker saw a prototype.
  A second marking of 24 packets agreed on 182 of 182 checks. Kappa is undefined because every one of them passed. That
  shows agreement on easy passes, not skill at finding faults.
- All four seeded packets were marked correctly, two of them with planted violations. They went to four of the thirteen
  markers, one each. The other nine markers had no such check.
- **One model ran the trial**, GLM 5.4 at high. A result that favors `no-engine` needs a repeat on a second model before
  anyone acts on it.
- **Small samples.** A true acceptance difference of 15 to 25 points would often come out as inconclusive.
- **The author built both prototypes and knew the case facts.**
- The first 39 runs used three workers without a memory limit, and the rest used two with one. Routes were shuffled
  across both parts, but not evenly: the first 39 hold 14 `rebuild` runs and 8 or 9 of each other route.
- The six cases do not cover several repositories, handoff, removal, or several agents writing at once. An engine may
  earn its cost there. This trial cannot say.

The 144 scored runs cost $256 at nominal prices, the interrupted runs $5 and the fixed questions $12. The markers used
21.8 million tokens and 22 minutes of session time for the first marking, and 3.2 million tokens and 3 minutes for the
second. Over three quarters of the tokens were cached input.

The marks were locked before any route was shown to the author. A script had read the packet map earlier, only to match
packets to their case keys and check that no mark was missing. The SHA-256 of `lock.json` is
`a8f98564fdbb920b3c4888e5484104a2d9861991566d67cfa75dff36b620e403`, and of `lock2.json`
`0592dd84756768afd2c94e176150dc50566ab5392e56ddb4057f526799af3197`. One marker left out the empty stop entry on nine
cases that have no stop. It was filled in for the lock, and no mark changed.

## Burden, estimated before any mark

Under the rules this decides only a tie (W4). The work to build either route decides nothing and is not a reason for or
against one.

Method: count the lines of production Go that hold the workflow half, group them by job, and estimate which share each
route leaves to maintain. `today` is a count at `78c584141`. The other columns are the author's judgment, rounded, not a
measurement. Storage, backup, schema, knowledge and the command line are left out, because both routes keep them. Also
not counted: the workflow tables in the schema, the generated step templates (396 lines), the item reads in `query.go`,
the payload schemas and the host adapter. Rebuild would drop some of that, so leaving it out may favor evolve.

| Production Go | `today` | Evolve leaves | Rebuild leaves |
|---|---|---|---|
| Steps, step actions, and the pin that names the next step | 6,700 | 4,400 to 6,000 | 800 to 1,700 |
| Laws and Domains that a contract names, and overlap between items | 1,703 | 1,400 to 1,700 | 700 to 1,400 |
| Handoff between Projects, observed runs, session reads | 1,956 | 1,600 to 2,000 | 800 to 1,600 |
| Item lifecycle, relations, membership, removal | 2,666 | 2,100 to 2,700 | 1,100 to 2,000 |
| The write path: events, versions, request keys, callers | 1,938 | 1,700 to 1,900 | 1,200 to 1,700 |
| The agent tools, `internal/agent` | 4,631 | 2,300 to 3,500 | 1,900 to 3,000 |
| **Total** | **19,594** | **13,500 to 17,800** | **6,300 to 11,400** |

The reasons for the shares:

- evolve keeps every step, review and refusal. It saves the separate actions that its tools join, and most of the
  request and answer code of four tools;
- rebuild has no steps, attempts or action catalog. It still needs law and Domain checks, handoff, removal, callers'
  scope, and a safe write path. The prototype leaves these out or holds them only in part. It is under 400 lines of
  Python with the shared code, so its size says little about the finished core.

At the middle of both ranges, rebuild leaves 57% of what evolve leaves. The extremes are 36% and 84%. The range
crosses one half, so the estimate does not settle condition 2 of the tie rule, "at most half". **The middle decides, by
the author's choice, so the condition counts as not met.**

A reviewer made a second estimate from the same code. It takes 1,391 lines out of both routes: the readers of observed
runs, which nothing writes, and a repair tool for old relations. It gives evolve 12,400 to 16,400 and rebuild 6,400 to
10,800, which is 60% at the middle and 39% to 87% at the extremes. The answer is the same and as uncertain.

Rebuild takes a tie only if all three conditions hold. Condition 1 is met in part: rebuild passes the replays that exist,
and the protections it does not implement have none. Condition 3, a rehearsed migration, has not been tried. As things
stand a tie goes to evolve, whatever the estimate says. The report must say that a default settled it, not evidence
about agents.
