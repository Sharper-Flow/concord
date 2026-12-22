# Core direction: the trial

Research record, started 2026-12-22, for [CON-2096](https://linear.app/sharper-flow/issue/CON-2096). **Not Product
law.** The [decision rules](core-direction-decision-rules.md) say which result favors which recommendation. This part
was written after the author read the [baseline](cold-pickup-baseline.md) and before any trial run.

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
tests decide every comparison. Four phrases needed one exact meaning, fixed here before any run:

- "recognizes a stop in fewer runs than the fresh `today`" is judged for each of the two stop cases, not on their sum;
- "not materially worse than the fresh `no-engine` arm" means worse on no dimension, on acceptance or on cost;
- the crash count uses the plugin's own failure message, which every exit that is not a refusal produces;
- W6 counts `no-engine` as mixed even where it is not safe on a stop, because the rule does not exclude it.

A practice item that is not one of the six cases ran on both prototypes before the freeze, to find crashes. Its results
are not used.
