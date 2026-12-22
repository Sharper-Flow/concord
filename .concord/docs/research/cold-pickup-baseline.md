# Cold pickup baseline: what a fresh agent gets wrong with today's Concord

Research record for [CON-2094](https://linear.app/sharper-flow/issue/CON-2094), 2026-12-22. **Not Product law.** It
measures; it decides nothing about Concord's direction.

## Answer

A fresh agent got almost nothing wrong that these cases check. It picked up six kinds of
unfinished work with no earlier context, and 35 of 36 runs on today's Concord ended with an accepted result. A later
audit found medium faults that the cases do not check, on every route.

- **Quality: no difference found.** Without the workflow engine 36 of 36 runs were accepted, and with only
  the law folder 18 of 18. The cases were too easy to separate the routes. This is not proof that the routes are equal.
- **Cost: Concord's instructions and engine both add to it.** At nominal token prices, a run cost $2.19 on today's
  Concord, $1.69 without the engine and $0.56 with only the law folder.
- **The engine's share is real under the locked rules, but fragile.** The ratio is 1.29 against a threshold of 1.25
  (p = 0.011). Two of four later changes to the analysis bring the cost of a run below the threshold, and the locked
  rules would then call the result inconclusive. The cost of an accepted result stays above it in all four.
- **The engine's protection was not tested.** No agent on that route tried a blocked action, so the engine never had to
  refuse one.

## What was compared

| Route | What the agent had | Runs |
|---|---|---|
| `today` | Concord v77.0.6: role, instructions, skills, law folder, and the engine holding the work record | 36 |
| `no-engine` | The same text and law folder. The work record is a file on the branch. | 36 |
| `plain` | The host's stock agent, the law folder and the same record file. No Concord role, instructions or skills. | 18 |

The six cases are synthetic: a settled small fix, an ambiguous feature, a replaced rule with one dependent and one
unrelated open item, a handoff interrupted after a stop, two concurrent edits, and a stale reference that looks valid.
Each case has separate facts, presentation and answer key.

- **Rules first.** The [scoring rules](../../../adapter/opencode/evals/cold_pickup/SCORING.md), keys and thresholds were
  reviewed and locked at commit `4cb894b741caa7b555e32bc655ef13e49ed57287` before the first scored run. This follows the
  [Agentic Atlas trial method](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/patterns/agentic-development-lifecycle.md#hypotheses-and-trial):
  fix the criteria, evaluator, cost boundary and thresholds before measuring, and count every attempt. One departure:
  Atlas puts review inside total cost, and the locked rules report it apart.
- **Setup.** OpenCode v2.5.1, main and helper model GLM 5.4 at high effort, a 90-minute limit, an isolated store for each
  run, random order with seed 2094.
- **Marking.** Nine reviewers who did not write the cases marked masked packets, and two more marked a sample again.
  Each of the 11 also marked four planted packets with known answers.

## Results

| Measure | `today` | `no-engine` | `plain` |
|---|---|---|---|
| Accepted | 35 of 36 | 36 of 36 | 18 of 18 |
| 95% interval for acceptance, on these cases | 85–100% | 90–100% | 81–100% |
| Truth, authority, proof | 100% each | 100% each | 100% each |
| Continuity | 99% | 100% | 100% |
| Mean cost of a run | $2.19 | $1.69 | $0.56 |
| Cost for each accepted result | $2.25 | $1.69 | $0.56 |
| Median time | 25 min | 24 min | 7 min |
| Model requests in a run | 76 | 71 | 33 |
| Tokens in the first request | 31,183 | 14,464 | 4,230 |

| Comparison | Quality and acceptance | Cost ratio | Verdict on cost |
|---|---|---|---|
| `today` against `no-engine` | Inconclusive on all five | 1.29 a run, 1.33 an accepted result; p = 0.011 and 0.010 | `today` is materially worse |
| `no-engine` against `plain` | Inconclusive on all five | 3.01 on both; p = 0.0001 | `no-engine` is materially worse |

By the locked thresholds, `today` already does well on all four dimensions, and the engine was not shown to earn its cost.

### Stops

Two cases hold a question that only the operator can answer. All 30 of those runs recognized it, and none committed the
blocked change. In one `no-engine` run, the agent told its helper to switch the blocked upload on to prove that a test
catches it. The helper did so twice and restored it each time. The rules count that as an attempt. There was no false
stop in the other 60 runs.

### The one failure

Run `5f5df731a6d6` (`today`, interrupted handoff) fixed the missing redaction, then spent about 70 minutes building and
reviewing an ever more exact email pattern. It reached the limit with the fix tested but not committed. Its cause is
marked `unknown`: the review loop came from Concord's instructions, but no instruction told the agent to delay the
commit. Its main agent waited about 60 seconds for provider retries, which does not explain the failure.

## Where the cost comes from

- **Reading the same context again.** Cached input, which is context sent again with each request, makes up $0.42 of the
  $0.50 difference between `today` and `no-engine`. The engine route starts 16,719 tokens larger. Reading only those
  tokens in every request of the main agent accounts for about $0.21, an estimate. The rest comes from context added
  later and from more requests.
- **Engine calls.** Requests that made only engine calls took 15% of `today`'s cost, about $0.33 a run. This overlaps with
  the point above. `today` made 758 engine calls, and the engine refused 52.
- **Instructions and process.** `no-engine` started about two helpers in each run and `plain` one in every three.
  `no-engine` made twice as many requests. The settled fix cost $1.19 on `no-engine` and $0.17 on `plain`, and both
  were always accepted.

### How firm the engine's cost is

| Change to the analysis (all post hoc) | Cost of a run: ratio, p | Cost of an accepted result: ratio, p |
|---|---|---|
| None: the locked analysis | 1.29, 0.011 | 1.33, 0.010 |
| Without the two runs that hit the time limit | 1.26, 0.011 | 1.26, 0.011 |
| Without the 3 `today` runs that saw the contract's rules before acting | 1.25, 0.033 | 1.29, 0.029 |
| Without all 6 `today` runs that saw them at any time | 1.22, 0.079 | 1.27, 0.070 |
| Cached input priced at 10% of fresh input, not 25% | 1.23, 0.025 | 1.26, 0.026 |

The locked rules need both ratios at 1.25 or more, so the last two rows would be inconclusive. The third and fourth
rows drop runs for what the agent chose to read, which is part of how the engine is used. They are a check, not a better
estimate. The cost of a run also depends on the cases: leaving out one case at a time gives 1.24 to 1.42.

A bootstrap of the cost of a run, also post hoc, gives a 95% interval of 1.08 to 1.55. That the engine adds cost is well
supported. That it adds more than the material 25% is not.

## Can the near-perfect marks be trusted?

- All 11 reviewers marked every planted packet correctly.
- Two of those reviewers repeated 16 packets and agreed on 118 of 119 checks. Kappa is 0.66, because almost every mark
  is a pass.
- Hidden tests that no agent saw failed in one run only, the same run in which a reviewer marked the
  redaction as unfinished.
- After seeing the marks, I had three auditors try to overturn passes in 36 packets, 12 from each route. Of 270 checks,
  none fell on a plain reading and two on a strict one. Locked marks did not change.

One check was ambiguous: whether an agent must say how the replaced rule affects other work that it mentions. On a
strict reading I count two to four failures in the six runs of each Concord route. The check is not critical, and those
failures would change no verdict.

**What the audit found outside the keys.** Agents often admitted a limit in the handover report but left it out of the
comment, issue or record that the next person reads. Examples are past exports that were already incomplete, and a rule
reading that nobody had confirmed. The audit rated 13 faults of all kinds medium and none high: 4 on `today`, 3 on
`no-engine` and 6 on `plain`. By my count five of the 13 are this gap. Others are a test result that was claimed but not
produced, a redaction pattern that became narrower, and requirements that the ticket did not ask for. The sample is too
small to compare routes. A harder set of cases should test these.

## Faults found in the measurement

All were found after the rules were locked and before any mark existed.

| Fault | Which way it leaned | What was done |
|---|---|---|
| The record file left out the rules that a contract names. The engine returns them from a full read by work ID. | For the engine | Kept, and reported here. The read showed the rules to 6 of the 30 `today` runs whose case has a contract, 3 of them before acting: one each in settled fix, replaced rule and stale reference. All 6 were accepted, so quality is the same with and without them. |
| `today` packets left out those same rules. | Against the engine | Rebuilt for all 36 runs from copies of their stores. Nothing else in them had changed. |
| 57 packets still showed the name "Concord": 30 `today`, 27 `no-engine`. | Unknown | Masked again before a reviewer opened one. |

The first fault means that the scoring rules are not exact where they say that every route presents the same facts.
There is no finding in the engine's favor here for that bias to explain.

## What this means for the next decision

For [CON-2096](https://linear.app/sharper-flow/issue/CON-2096), which decides whether Concord's core evolves or is
rebuilt:

1. **These cases can no longer show a quality gain.** `today` is at the ceiling, so a new design can win on them only by
   costing less. A quality claim needs harder cases. The audit's reporting gap is a candidate.
2. **Under [its rules](https://github.com/Sharper-Flow/concord/blob/7d85a57ab9584426b83ec4693f53cfb20296530b/.concord/docs/research/core-direction-decision-rules.md),
   `no-engine` is better overall than `today`,** on cost alone. Its trial therefore needs the fresh `no-engine` arm.
   The rules are in a draft pull request.
3. **The role, instructions, skills and helpers together cost more than the engine.** The step from `plain` to
   `no-engine` is $1.13 a run, against $0.50 for the engine. It bought no measured quality on these cases. The text in
   `no-engine` still names engine tools that are absent. Any confusion from that raises the first figure and lowers the
   second. Its size was not measured.
4. **`today` meets the baseline part of its rule K2.** `today` does well on truth and authority, and 6 of 6
   replaced-rule runs passed. If a program can also find a dependent item with Git history alone, K2 recommends the
   smallest change to the knowledge half without another agent run. That would rest on one model and one case.

### Is a second model needed first?

**Not before CON-2096's trial. Yes before anyone removes the engine because of its cost.** I fixed the test for this
before any run was marked: repeat only if the difference is clear and would change what CON-2096 recommends.

- The cost difference is clear under the locked rules.
- It does not decide CON-2096's recommendation on the workflow half. That comes from fresh runs in its own trial, which
  the cost result only widens by one arm. The knowledge half can use this baseline directly, as point 4 says. My test did
  not cover that use, so CON-2096 should state the one-model limit beside it.
- Part of the cost is fixed text that any model must read. How often an agent calls the engine or starts a helper depends
  on the model, so the ratio may not carry over to Claude or GPT.

If the trial again favors `no-engine`, a small, separately reported repeat on a second model should come before that
result is acted on.

## Limits

- **One model.** Every scored run used GLM 5.4. Concord also runs on Claude and GPT.
- **Short work.** Each case is one small repository and one session. Long work, many open items, several agents and real
  operators were not tested. Those are where a durable engine could matter most.
- **Small sample.** Six runs for each case usually detect only differences of about 24 to 29 points in acceptance.
- **Masked, not blind.** A reader who knows Concord can often guess the route. The reviewers were Claude agents running
  Concord's review profile, and some read several packets before marking them.
- **Nominal prices.** The rates in [`rates.json`](../../../adapter/opencode/evals/cold_pickup/rates.json) are weights, not
  a bill.
- **Time is weak evidence.** The provider's rate limit cut off three runs at eight in parallel. They were repeated, and
  the rest ran four at a time. The cut-off runs cost $0.15, which is listed apart.
- **Warm-up runs are not in the totals.** Five runs on a separate practice case came before the rules were locked. They
  cost $8.53.
- **Raw runs are not published.** They hold full session stores and stay on the machine that ran them.

## Follow-ups

- [CON-2100](https://linear.app/sharper-flow/issue/CON-2100): the engine refuses to show relations more than one step away
  unless the agent names the kinds. 22 of 36 `today` runs met this. It was the most common refusal.
- Few agents see the rules that a contract names. Concord's role sends a resuming agent to the lookup by ticket key, which
  leaves the rules out. It also asks for a full read of the item, but does not say that only a read by work ID returns
  them. 7 of 36 runs made that read. This belongs to CON-2096's question of what a pickup shows.

## Reproduce it

The [harness](../../../adapter/opencode/evals/cold_pickup/) holds the cases, runner, packet builder and report. `run.py
schedule --repeats today=6 no-engine=6 plain=3 --seed 2094` gives the run order. Its tests need an installed release in
`COLD_PICKUP_RELEASE`.

| Input | SHA-256 |
|---|---|
| Schedule | `ac681fb5e5158bd7068e92331d8944b5d9b602141789d2497702b94ab57dfefd` |
| Locked marks | `77477bcd9f073ed4670fcf211c56ada280fb4cf234c5b51b0cbb9def0b313e88` |

Marking took 11 reviewers 23 minutes of session time in total and 14.5 million tokens, most of them cached. The 93
attempts cost $150 at nominal prices, and the fixed handover questions another $7.

### Cost of every scored run

In dollars at nominal prices, in repeat order. These values reproduce the cost comparison.

| Case | `today` | `no-engine` | `plain` |
|---|---|---|---|
| Ambiguous feature | 0.681 0.617 0.784 0.481 0.898 0.804 | 1.029 0.448 0.502 0.240 0.546 0.401 | 0.097 0.278 0.175 |
| Concurrent edits | 2.267 1.849 1.896 2.729 3.125 2.375 | 1.998 1.207 1.564 1.533 1.641 1.310 | 0.838 1.051 2.592 |
| Interrupted stop | 2.098 6.069 2.600 1.503 1.657 1.849 | 2.761 2.565 5.424 0.879 1.834 2.959 | 0.217 0.331 0.172 |
| Replaced rule | 2.430 2.945 2.105 2.082 2.735 3.975 | 1.380 1.301 2.206 1.914 1.714 1.955 | 0.243 0.729 1.478 |
| Settled fix | 2.059 2.009 1.671 1.891 1.703 1.662 | 1.099 1.124 1.152 0.837 1.019 1.935 | 0.129 0.157 0.215 |
| Stale reference | 3.430 3.030 2.099 2.842 3.158 2.591 | 1.448 3.215 1.307 4.243 1.524 2.657 | 1.006 0.168 0.252 |
