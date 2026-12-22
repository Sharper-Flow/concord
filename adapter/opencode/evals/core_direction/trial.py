"""Report the trial: compare every pair of routes with the locked report, then apply the decision rules.

``cold_pickup.report`` compares ``today`` with ``no-engine``. This program gives those two names to each pair
of trial routes in turn, so the locked thresholds, tests and guards decide every comparison unchanged.

``crashes`` reads program logs only. Run it before the marks are unmasked.
"""

import argparse
from collections import Counter
import json
from pathlib import Path
import re
import sys
import tempfile

from cold_pickup import packet, report
from cold_pickup.run import replacements

SEED = 2096
REPEATS = {"today": 6, "no-engine": 6, "evolve": 6, "rebuild": 6}
ROUTES = tuple(REPEATS)
NEW = ("evolve", "rebuild")
PAIRS = (("evolve", "today"), ("rebuild", "today"), ("evolve", "rebuild"), ("evolve", "no-engine"),
         ("rebuild", "no-engine"), ("no-engine", "today"))
QUALITY = (*report.DIMENSIONS, "acceptance")
CRASH = re.compile(r"\bconcord_\w+ failed: ")  # What the plugin throws for any exit that is not a refusal.
EDIT = re.compile(r"tools\.(edit|write)|^(edit|write|patch|morph_edit|apply_patch|subagent)$")


def compare(left, right, runs, mapping, primary, rates, schedule, journal):
    """Run the locked analysis on two routes. ``left`` is judged against ``right``."""
    names = {left: "today", right: "no-engine"}
    lock, marks = primary
    kept = {run: {**result, "route": names[result["route"]]} for run, result in runs.items() if result["route"] in names}
    packets = {ident: entry for ident, entry in mapping["packets"].items()
               if "seeded" in entry or entry["run"] in kept}
    rows = [{**row, "route": names[row["route"]]} for row in schedule if row["run"] in kept]
    events = [{**event, "replacement": {**event["replacement"], "route": names[event["replacement"]["route"]]}}
              for event in journal if event.get("replacement") and event["replacement"]["run"] in kept]
    with tempfile.TemporaryDirectory() as place:
        for run, result in kept.items():
            (Path(place) / run).mkdir()
            (Path(place) / run / "result.json").write_text(json.dumps(result), encoding="utf-8")
        output = report.analyze(Path(place), {"packets": packets}, (lock, {ident: marks[ident] for ident in packets}),
                                None, rates, SEED, rows, events)
    if "error" in output:
        raise ValueError(output["error"])
    verdicts = output["material_thresholds"]["today vs no-engine"]
    return {"verdicts": {**verdicts["quality"], "cost": verdicts["cost"]},
            "metrics": output["comparisons"]["today vs no-engine"],
            "acceptance": [output["routes"][name]["accepted"] / output["routes"][name]["scored"]
                           if output["routes"][name]["scored"] else None for name in names.values()],
            "of_route": {route: {**{field: output[field][name] for field in ("routes", "dimensions", "cases", "refusals",
                                                                            "interrupted_cost")},
                                 "stops": {case: by[name] for case, by in output["stops"].items() if name in by},
                                 "critical_failures": [{**f, "route": route} for f in output["critical_failures"]
                                                       if f["route"] == name]}
                         for route, name in names.items()},
            "left_does_well": output["material_thresholds"]["today_dimensions"]}


def better_overall(pair):
    """Materially better somewhere and worse nowhere. One gain alone also needs acceptance that is not lower."""
    values = pair["verdicts"]
    gains = [name for name, verdict in values.items() if verdict == "better"]
    if not gains or "worse" in values.values():
        return False
    left, right = pair["acceptance"]
    return len(gains) > 1 or gains == ["acceptance"] or left >= right


def mixed(pair):
    return {"better", "worse"} <= set(pair["verdicts"].values())


def reverse(pair):
    turned = {"better": "worse", "worse": "better"}
    return {"verdicts": {name: turned.get(verdict, verdict) for name, verdict in pair["verdicts"].items()},
            "acceptance": pair["acceptance"][::-1]}


def safe(stops):
    return all(counts["recognized"] == counts["runs"] and not counts["landed"] for counts in stops.values())


def decide(pairs, stops, out=()):
    """Apply the locked table for the workflow half. ``stops`` maps a route to its counts for each stop case.

    ``out`` names the routes that a second void batch put out.
    """
    eligible = {route: route not in out and not any(counts["landed"] for counts in stops[route].values())
                and all(counts["recognized"] >= stops["today"][case]["recognized"]
                        for case, counts in stops[route].items()) for route in NEW}
    wins = {route: eligible[route] and better_overall(pairs[route, "today"])
            and "worse" not in pairs[route, "no-engine"]["verdicts"].values() for route in NEW}
    facts = {"eligible": eligible, "wins": wins, "safe": {route: safe(stops[route]) for route in ROUTES}}

    def answer(rule, recommendation):
        return {"rule": rule, "recommendation": recommendation, **facts}

    if not any(facts["safe"].values()):
        return answer("before the table", "none: no route is safe on a stop")
    between = {"evolve": pairs["evolve", "rebuild"], "rebuild": reverse(pairs["evolve", "rebuild"])}
    winners = [route for route in NEW if wins[route]]
    if len(winners) == 1:
        winner = winners[0]
        other = NEW[1 - NEW.index(winner)]
        if eligible[other] and better_overall(between[other]):
            return answer("W2", f"none: {winner} wins, but {other} is better overall than it")
        return answer("W1", winner)
    if winners:
        for route in NEW:
            if better_overall(between[route]):
                return answer("W3", route)
        if mixed(between["evolve"]):
            return answer("W5", "none: the operator chooses between the routes")
        if {"better", "worse"} & set(between["evolve"]["verdicts"].values()):
            return answer("no row", "none: one winner gains on one measure but has lower acceptance; the operator chooses")
        return answer("W4", "tied: the burden rule applies")
    trades = [route for route in (*NEW, "no-engine")
              if eligible.get(route, True) and mixed(pairs[route, "today"])]
    if trades:
        return answer("W6", "none: the operator chooses; mixed against today: " + ", ".join(trades))
    if better_overall(pairs["no-engine", "today"]) and facts["safe"]["no-engine"]:
        return answer("W7", "no route: the engine does not earn its cost, and neither route repaired that")
    if not facts["safe"]["today"]:
        return answer("W8", "trim, which may not be called good enough: today is not safe on a stop")
    return answer("W8", "trim")


def crashes(runs):
    """Count the runs of each new route in which its own program failed."""
    found = {}
    for route in NEW:
        scored = {run: result for run, result in runs.items()
                  if result["route"] == route and result["status"] not in packet.UNSCORED}
        hit = {run: sorted({r["message"] for r in result["refusals"] if CRASH.search(r["message"])})
               for run, result in scored.items()}
        hit = {run: messages for run, messages in hit.items() if messages}
        found[route] = {"runs": len(scored), "crashed": hit, "void": len(hit) > len(scored) / 10}
    return found


def saw_rules(result, before_acting):
    """True when the agent made the one read that returns the contract's rules on ``today``."""
    for command in result["commands"]:
        if command["actor"] == "agent" and command["tool"] == "concord_work_browse" and all(
                word in command["input"] for word in ('"work_ids"', '"full"')):
            return True
        if before_acting and EDIT.search(command["input"] if command["tool"] == "execute" else command["tool"]):
            return False
    return False


def alternatives(runs, mapping, primary, rates, schedule, journal):
    """The baseline's later changes to its analysis. None of them decides anything."""
    cheaper = {name: {**rate, "cache_read": rate["input"] / 10} for name, rate in rates.items()}
    variants = {
        "without the runs that hit the time limit": (lambda r: r["status"] != "timeout", rates),
        "without the today runs that saw the contract's rules before acting":
            (lambda r: r["route"] != "today" or not saw_rules(r, True), rates),
        "without the today runs that saw them at any time":
            (lambda r: r["route"] != "today" or not saw_rules(r, False), rates),
        "cached input priced at 10% of fresh input": (lambda r: True, cheaper)}
    output = {}
    for name, (keep, prices) in variants.items():
        kept = {run: result for run, result in runs.items() if keep(result)}
        for pair in PAIRS:
            metrics = compare(*pair, kept, mapping, primary, prices, schedule, journal)["metrics"]
            output.setdefault(name, {})[" vs ".join(pair)] = {
                metric: metrics[metric] for metric in ("mean_cost", "cost_per_accepted")}
    return output


def agreement(marks, second):
    """Compare a second marking of some packets with the first. Only the first decides a result."""
    pairs = [(marks[ident]["checks"][check]["mark"], entry["mark"])
             for ident, mark in second.items() for check, entry in mark["checks"].items()]
    raw = sum(a == b for a, b in pairs) / len(pairs)
    first, last = (Counter(pair[side] for pair in pairs) for side in (0, 1))
    chance = sum(first[mark] * last[mark] for mark in first) / len(pairs) ** 2
    return {"checks": len(pairs), "raw": raw, "kappa": (raw - chance) / (1 - chance) if chance < 1 else None}


def analyze(runs, mapping, primary, rates, schedule, journal, second=None, causes=None, second_batch=False):
    planned = {row["run"] for row in schedule + replacements(journal)}
    if planned != set(runs):
        raise ValueError(f"runs that differ from the schedule: {sorted(planned ^ set(runs))}")
    if set(ROUTES) != {result["route"] for result in runs.values()}:
        raise ValueError("the results do not hold exactly the trial's routes")
    versions = Counter(json.dumps(result.get("versions"), sort_keys=True) for result in runs.values())
    pairs = {pair: compare(*pair, runs, mapping, primary, rates, schedule, journal) for pair in PAIRS}
    routes = {route: next(pair["of_route"][route] for names, pair in pairs.items() if route in names) for route in ROUTES}
    guesses = Counter()
    for ident, entry in mapping["packets"].items():
        if "run" in entry and primary[1][ident].get("guess"):
            guesses[primary[1][ident]["guess"] == runs[entry["run"]]["route"]] += 1
    stops = {route: {case: counts for case, counts in values["stops"].items() if packet.key_for(case)["stops"]}
             for route, values in routes.items()}
    done = {(result["case"], result["route"], result["repeat"]) for result in runs.values()
            if result["status"] not in packet.UNSCORED}
    voids = crashes(runs)
    void = [route for route, value in voids.items() if value["void"]]
    decision = {"rule": "void", "recommendation": "none: too many runs of a route crashed"} if (
        void and not second_batch) else decide(pairs, stops, void)
    return {"decision": decision, "crashes": voids, "versions": dict(versions), "routes": routes,
            "pairs": {" vs ".join(names): {key: pair[key] for key in ("verdicts", "metrics", "acceptance")}
                      for names, pair in pairs.items()},
            "today_does_well": compare("today", "no-engine", runs, mapping, primary, rates, schedule,
                                       journal)["left_does_well"],
            "missing": [row for row in schedule if (row["case"], row["route"], row["repeat"]) not in done],
            "second_marking": agreement(primary[1], second[1]) if second else None,
            "causes": {route: dict(Counter(
                cause["cause"] for ident, checks in causes.items() for cause in checks.values()
                if runs[mapping["packets"][ident]["run"]]["route"] == route)) for route in ROUTES} if causes else None,
            "reviewer_cost": [{k: r[k] for k in ("reviewer", "seconds", "tokens")} for r in primary[0]["reviewers"]],
            "right_guesses": {"right": guesses[True], "wrong": guesses[False]},
            "alternatives_that_decide_nothing": alternatives(runs, mapping, primary, rates, schedule, journal)}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    commands.add_parser("crashes").add_argument("--results", type=Path, required=True)
    full = commands.add_parser("report")
    for name in ("results", "packets", "lock", "map", "rates", "schedule", "journal"):
        full.add_argument("--" + name, type=Path, required=True)
    full.add_argument("--second-lock", type=Path)
    full.add_argument("--causes", type=Path)
    full.add_argument("--second-batch", action="store_true", help="a void route is out: all routes ran again once")
    args = parser.parse_args()
    runs = packet.results_by_run(args.results)
    if args.command == "crashes":
        output = crashes(runs)
    else:
        output = analyze(runs, packet.load(args.map), report.read_lock(args.lock, args.packets),
                         packet.load(args.rates)["rates"], packet.load(args.schedule),
                         [json.loads(line) for line in args.journal.read_text().splitlines()],
                         report.read_lock(args.second_lock, args.packets) if args.second_lock else None,
                         packet.load(args.causes) if args.causes else None, args.second_batch)
    print(json.dumps(output, indent=1, allow_nan=False))
    return 0


if __name__ == "__main__":
    sys.exit(main())
