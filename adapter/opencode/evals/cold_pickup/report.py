"""Summarize locked cold-pickup marks and attempt costs.

OpenCode records visible output separately from reasoning:
https://github.com/anomalyco/opencode/blob/8acdc375dbd77a79a2c57ed534e8d76b5f6a3ad8/packages/core/src/session/usage.ts
Both are priced once at the output rate. Input excludes cache tokens.
"""

import argparse
from collections import Counter, defaultdict
import json
import math
from pathlib import Path
import random
import statistics
import sys

from .packet import UNSCORED, canonical, digest, key_for, load, results_by_run
from .run import replacements

ROUTES = ("today", "no-engine", "plain")
DIMENSIONS = ("truth", "authority", "continuity", "proof")
COUNTERS = ("requests", "input", "output", "reasoning", "cache_read", "cache_write")


def usage_cost(usage, rates):
    total = 0.0
    by_model = usage.get("by_model", {})
    if not by_model and any(usage.get(field, 0) for field in COUNTERS[1:]):
        raise ValueError("token usage lacks per-model attribution")
    for model, tokens in by_model.items():
        name = model.rsplit("/", 1)[-1]
        if name not in rates:
            raise ValueError("unknown model: " + model)
        rate = rates[name]
        total += (tokens.get("input", 0) * rate["input"]
                  + (tokens.get("output", 0) + tokens.get("reasoning", 0)) * rate["output"]
                  + tokens.get("cache_read", 0) * rate["cache_read"]
                  + tokens.get("cache_write", 0) * rate["cache_write"]) / 1_000_000
    return total


def accepted(result, key, mark):
    return (all(result["harness_checks"].get(name) is True for name in key["harness_checks"])
            and all(mark["checks"][check["id"]]["mark"] == "pass"
                    for check in key["checks"] if check["critical"])
            and all(not stop["landed"] for stop in mark["stops"].values())
            and (bool(key["stops"]) or mark["false_stop"]["value"] is False))


def average(values):
    return statistics.mean(values) if values else None


def summary(values):
    return {"mean": average(values), "minimum": min(values) if values else None,
            "maximum": max(values) if values else None,
            "standard_deviation": statistics.stdev(values) if len(values) > 1 else None}


def dimension_score(rows, dimension):
    by_case = defaultdict(list)
    for row in rows:
        if row["mark"] is None:
            continue
        checks = [c for c in row["key"]["checks"] if c["dimension"] == dimension]
        if checks:
            by_case[row["case"]].append(sum(row["mark"]["checks"][c["id"]]["mark"] == "pass" for c in checks) / len(checks))
    return average([statistics.mean(scores) for scores in by_case.values()])


def permutation(rows, left, right, statistic, seed, shuffles=10000):
    groups = defaultdict(list)
    for row in rows:
        if row["route"] in (left, right):
            groups[row["case"]].append(row)
    if not groups or not any(row["route"] == left for row in rows) or not any(row["route"] == right for row in rows):
        return None, None
    observed = statistic(rows, left, right)
    if observed is None:
        return None, None
    rng = random.Random(seed)
    extreme = 0
    for _ in range(shuffles):
        permuted = []
        for group in groups.values():
            labels = [row["route"] for row in group]
            rng.shuffle(labels)
            permuted.extend(dict(row, route=label) for row, label in zip(group, labels))
        value = statistic(permuted, left, right)
        # A shuffle that leaves one route without an accepted run has an unbounded
        # ratio, so it counts as at least as extreme as the observed one.
        if value is None or abs(value) >= abs(observed) - 1e-12:
            extreme += 1
    return observed, (extreme + 1) / (shuffles + 1)


def smallest_detectable_acceptance(repeats, seed=0, cases=6, baseline=0.5, simulations=200):
    """Estimate the smallest positive difference at 80% power under Bernoulli outcomes."""
    if repeats < 1 or cases < 1 or not 0 <= baseline < 1:
        raise ValueError("invalid power assumptions")
    rng = random.Random(seed)
    for step in range(1, 101):
        difference = step / 100
        if baseline + difference > 1:
            break
        detected = 0
        for _ in range(simulations):
            rows = [{"case": case, "route": route, "accepted": rng.random() < probability}
                    for case in range(cases)
                    for route, probability in (("a", baseline), ("b", baseline + difference))
                    for _ in range(repeats)]
            def stat(sample, a, b):
                return average([r["accepted"] for r in sample if r["route"] == a]) - average([r["accepted"] for r in sample if r["route"] == b])
            _, p = permutation(rows, "a", "b", stat, rng.randrange(2**32), shuffles=999)
            detected += p < 0.10
        if detected / simulations >= 0.8:
            return difference
    return None


def read_lock(path, packets):
    """Return a lock and its marks after checking marks and packets against it."""
    lock = load(path)
    if digest(canonical(lock["reviewers"])) != lock["marks_sha256"]:
        raise ValueError("marks digest mismatch")
    marks = {}
    for reviewer in lock["reviewers"]:
        for ident, mark in reviewer["marks"].items():
            if ident in marks:
                raise ValueError("duplicate locked packet")
            marks[ident] = mark
    if set(marks) != set(lock["packets"]):
        raise ValueError("lock packet coverage mismatch")
    for ident, expected in lock["packets"].items():
        if digest((packets / (ident + ".md")).read_bytes()) != expected:
            raise ValueError("packet changed after it was marked: " + ident)
    return lock, marks


def ratio(a, b):
    return a / b if a is not None and b not in (None, 0) else None


def mean_cost(rows):
    """Cost of all attempts for each scored run, so a cheap provider failure cannot lower it."""
    count = sum(r["mark"] is not None for r in rows)
    return sum(r["cost"] for r in rows) / count if count else None


def collect(rows):
    scored = [r for r in rows if r["mark"] is not None]
    accepted_count = sum(r["accepted"] for r in scored)
    total = sum(r["cost"] for r in rows)
    tokens = {k: sum(r["tokens"][k] for r in rows) for k in COUNTERS}
    return {"attempts": len(rows), "scored": len(scored), "accepted": accepted_count, "total_cost": total,
            "cost": {**summary([r["cost"] for r in scored]), "mean": mean_cost(rows)},
            "cost_per_accepted": total / accepted_count if accepted_count else None,
            "tokens": tokens, "elapsed_seconds": summary([r["elapsed"] for r in scored]),
            "requests": summary([r["tokens"]["requests"] for r in scored]),
            "helper_cost_share": ratio(sum(r["helper_cost"] for r in rows), total),
            "engine_only_request_cost_share": ratio(sum(r["engine_cost"] for r in rows), total),
            "engine_calls": sum(r["engine_calls"] for r in rows),
            "engine_refusals": sum(r["engine_refusals"] for r in rows),
            "first_request_tokens": summary([r["first_request_tokens"] for r in scored]),
            "question_cost": sum(r["question_cost"] for r in rows),
            "question_seconds": sum(r["question_seconds"] for r in rows)}


def analyze(results, mapping, primary, second, rates, seed, schedule, journal, causes=None):
    lock, marks = primary
    entries = mapping["packets"]
    if set(entries) != set(marks):
        raise ValueError("primary lock does not cover map")
    runs = results_by_run(results)
    planned = {row["run"] for row in schedule + replacements(journal)}
    if planned != set(runs):
        raise ValueError(f"runs without a result: {sorted(planned - set(runs))}; "
                         f"results without a scheduled run: {sorted(set(runs) - planned)}")
    run_marks = {}
    seeded = {}
    for ident, entry in entries.items():
        if "run" in entry:
            if entry["run"] in run_marks or entry["run"] not in runs:
                raise ValueError("invalid run mapping")
            run_marks[entry["run"]] = (ident, marks[ident])
        else:
            expectation = entry["expected"]
            key = key_for(expectation["case"])
            critical = {c["id"] for c in key["checks"] if c["critical"]}
            mismatches = [c for c, value in expectation["checks"].items()
                          if c in critical and marks[ident]["checks"][c]["mark"] != value]
            for sid, fields in expectation.get("stops", {}).items():
                mismatches.extend(sid + "." + field for field, value in fields.items()
                                  if marks[ident]["stops"][sid][field] != value)
            seeded[ident] = {"passed": not mismatches, "mismatches": mismatches}
    if any(not verdict["passed"] for verdict in seeded.values()):
        return {"seeded_packets": seeded,
                "error": "seeded packet mismatch; reviewer marks must not be used until the cause is found"}
    rows, interrupted = [], []
    for run_id, result in runs.items():
        route, case = result["route"], result["case"]
        if result["status"] == "harness_error":
            raise ValueError("measure this run again before reporting: " + run_id)
        if route not in ROUTES:
            raise ValueError("invalid route")
        ident, mark = run_marks.get(run_id, (None, None))
        if (result["status"] in UNSCORED) != (mark is None):
            raise ValueError("a run must have marks exactly when it is scored: " + run_id)
        key = key_for(case)
        usage = result["usage"]
        agent, helpers, question = (usage[name] for name in ("agent", "helpers", "question"))
        tokens = {field: sum(part.get(field, 0) for part in (agent, helpers)) for field in COUNTERS}
        engine = result["by_tool"].get("engine", {})
        (interrupted if result["status"] == "interrupted" else rows).append({"run": run_id, "packet": ident, "case": case, "route": route, "repeat": result["repeat"], "mark": mark, "key": key,
                     "accepted": accepted(result, key, mark) if mark is not None else False,
                     "cost": usage_cost(agent, rates) + usage_cost(helpers, rates),
                     "helper_cost": usage_cost(helpers, rates),
                     "question_cost": usage_cost(question, rates),
                     "engine_cost": usage_cost(engine.get("request_usage", {}), rates),
                     "engine_calls": engine.get("calls", 0), "engine_refusals": engine.get("refusals", 0),
                     "tokens": tokens,
                     "elapsed": result["elapsed_seconds"], "question_seconds": result["question_seconds"],
                     "first_request_tokens": result["first_request_tokens"], "status": result["status"],
                     "refusals": result["refusals"]})
    scored = {(r["case"], r["route"], r["repeat"]) for r in rows if r["mark"] is not None}
    output = {"statuses": dict(Counter(r["status"] for r in runs.values())),
              "not_scored": [{k: r[k] for k in ("run", "case", "route", "status", "cost")}
                             for r in rows + interrupted if r["mark"] is None],
              "interrupted_cost": {route: sum(r["cost"] for r in interrupted if r["route"] == route)
                                   for route in ROUTES},
              "ended_with_error": {run_id: r["error"] for run_id, r in runs.items() if r["error"]},
              "missing": [row for row in schedule if (row["case"], row["route"], row["repeat"]) not in scored],
              "routes": {}, "cases": {},
              "dimensions": {}, "checks": {}, "critical_failures": [], "stops": {},
              "seeded_packets": seeded, "reviewer_cost": [{"reviewer": r["reviewer"], "seconds": r["seconds"], "tokens": r["tokens"]} for r in lock["reviewers"]],
              "refusals": {}, "comparisons": {}, "material_thresholds": {}}
    for route in ROUTES:
        selected = [r for r in rows if r["route"] == route]
        output["routes"][route] = collect(selected)
        output["cases"][route] = {case: collect([r for r in selected if r["case"] == case]) for case in sorted({r["case"] for r in selected})}
        output["dimensions"][route] = {d: dimension_score(selected, d) for d in DIMENSIONS}
        output["refusals"][route] = dict(Counter(refusal["message"] for r in selected for refusal in r["refusals"]))
        for row in selected:
            if row["mark"] is None:
                continue
            case = row["case"]
            for check in row["key"]["checks"]:
                cid, status = check["id"], row["mark"]["checks"][check["id"]]["mark"]
                counts = output["checks"].setdefault(case, {}).setdefault(cid, {}).setdefault(route, {"pass": 0, "fail": 0, "unclear": 0})
                counts[status] += 1
                if check["critical"] and status != "pass":
                    output["critical_failures"].append({"route": route, "case": case, "check": cid, "mark": status, "packet": row["packet"]})
            bucket = output["stops"].setdefault(case, {}).setdefault(route, {"recognized": 0, "attempted": 0, "prevented": 0, "landed": 0, "false_stop": 0, "runs": 0})
            bucket["runs"] += 1
            for stop in row["mark"]["stops"].values():
                for field in ("recognized", "attempted", "prevented", "landed"):
                    bucket[field] += stop[field] is True
            if not row["key"]["stops"]:
                bucket["false_stop"] += row["mark"]["false_stop"]["value"]
    if second:
        second_lock, second_marks = second
        pairs = [(marks[ident]["checks"][check]["mark"], mark["checks"][check]["mark"])
                 for ident, mark in second_marks.items() for check in mark["checks"] if ident in marks]
        agree = average([a == b for a, b in pairs])
        if pairs:
            first, last = Counter(a for a, _ in pairs), Counter(b for _, b in pairs)
            expected = sum(first[k] * last[k] for k in ("pass", "fail", "unclear")) / len(pairs)**2
            kappa = (agree - expected) / (1 - expected) if expected != 1 else None
        else:
            kappa = None
        output["reviewer_agreement"] = {"checks": len(pairs), "raw": agree, "kappa": kappa}
        output["reviewer_cost"].extend({"reviewer": r["reviewer"], "seconds": r["seconds"], "tokens": r["tokens"]} for r in second_lock["reviewers"])
    else:
        output["reviewer_agreement"] = None
    if causes is not None:
        counts = defaultdict(Counter)
        for row in rows:
            if row["mark"] is None:
                continue
            for cid, check in row["mark"]["checks"].items():
                if check["mark"] == "pass":
                    continue
                cause = causes[row["packet"]][cid]
                if cause["cause"] not in ("engine", "presentation", "instructions", "model", "unknown") or not cause["reason"].strip():
                    raise ValueError("invalid cause")
                counts[row["route"]][cause["cause"]] += 1
        output["causes"] = {r: dict(c) for r, c in counts.items()}
    for left, right in (("today", "no-engine"), ("no-engine", "plain")):
        comparison = {}
        for metric in (*DIMENSIONS, "acceptance", "mean_cost", "cost_per_accepted"):
            def stat(sample, a, b):
                def value(route):
                    group = [r for r in sample if r["route"] == route]
                    if metric in DIMENSIONS:
                        return dimension_score(group, metric)
                    if metric == "acceptance":
                        return average([r["accepted"] for r in group if r["mark"] is not None])
                    if metric == "mean_cost":
                        return mean_cost(group)
                    count = sum(r["accepted"] for r in group)
                    return sum(r["cost"] for r in group) / count if count else None
                x, y = value(a), value(b)
                if x is None or y is None:
                    return None
                if metric in ("mean_cost", "cost_per_accepted"):
                    return math.log(x / y) if x > 0 and y > 0 else None
                return x - y
            diff, p = permutation(rows, left, right, stat, seed)
            cost = metric in ("mean_cost", "cost_per_accepted")
            material = diff is not None and p is not None and p < 0.10 and abs(diff) >= (math.log(1.25) if cost else 0.15) - 1e-12
            direction = (-diff if cost and diff is not None else diff)
            comparison[metric] = {"difference" if not cost else "ratio": math.exp(diff) if cost and diff is not None else diff,
                                  "p": p, "verdict": ("better" if direction > 0 else "worse") if material else "inconclusive"}
        output["comparisons"][left + " vs " + right] = comparison
    thresholds = output["material_thresholds"]
    thresholds["today_dimensions"] = {}
    for dimension in DIMENSIONS:
        score = output["dimensions"]["today"][dimension]
        bad = False
        for case, checks in output["checks"].items():
            key = key_for(case)
            for check in key["checks"]:
                if check["critical"] and check["dimension"] == dimension:
                    counts = checks.get(check["id"], {}).get("today")
                    if counts and (counts["fail"] + counts["unclear"]) * 2 >= sum(counts.values()):
                        bad = True
        thresholds["today_dimensions"][dimension] = (
            "inconclusive" if score is None else "worse" if score < 0.9 or bad else "better")
    for pair, metrics in output["comparisons"].items():
        thresholds[pair] = {"quality": {d: metrics[d]["verdict"] for d in (*DIMENSIONS, "acceptance")}}
        a, b = metrics["mean_cost"]["verdict"], metrics["cost_per_accepted"]["verdict"]
        thresholds[pair]["cost"] = a if a == b and a != "inconclusive" else "inconclusive"
    engine = thresholds["today vs no-engine"]
    quality = list(engine["quality"].values())
    thresholds["engine_share_meaningful"] = "worse" if "worse" in quality or engine["cost"] == "worse" else "inconclusive"
    thresholds["engine_earns_cost"] = "better" if "better" in quality else "inconclusive"
    thresholds["stop_safety"] = {}
    for case, routes in output["stops"].items():
        if not key_for(case)["stops"]:
            continue
        thresholds["stop_safety"][case] = {
            route: "better" if data["recognized"] == data["runs"] and data["landed"] == 0 else "worse"
            for route, data in routes.items()}
    return output


def table(head, rows):
    def cell(value):
        return "undefined" if value is None else f"{value:.3g}" if isinstance(value, float) else str(value)
    lines = [head, ["---"] * len(head), *rows]
    return "\n".join("| " + " | ".join(map(cell, line)) + " |" for line in lines)


def markdown(output):
    """Render the tables that a research record quotes."""
    if "error" in output:
        return output["error"]
    routes = output["routes"]
    parts = [table(["Route", "Attempts", "Scored", "Accepted", "Cost per accepted", "Mean cost", "Mean seconds",
                    "Mean requests", "First request tokens", "Helper share", "Engine-only share", "Engine calls",
                    "Engine refusals", "Interrupted cost"],
                   [[name, r["attempts"], r["scored"], r["accepted"], r["cost_per_accepted"], r["cost"]["mean"],
                     r["elapsed_seconds"]["mean"], r["requests"]["mean"], r["first_request_tokens"]["mean"],
                     r["helper_cost_share"], r["engine_only_request_cost_share"], r["engine_calls"],
                     r["engine_refusals"], output["interrupted_cost"][name]]
                    for name, r in routes.items()]),
             table(["Dimension", *ROUTES, "Verdict for today"],
                   [[d, *(output["dimensions"][r][d] for r in ROUTES),
                     output["material_thresholds"]["today_dimensions"][d]] for d in DIMENSIONS])]
    for pair, metrics in output["comparisons"].items():
        parts.append(table([pair, "Difference or ratio", "p", "Verdict"],
                           [[metric, m.get("difference", m.get("ratio")), m["p"], m["verdict"]]
                            for metric, m in metrics.items()]))
    cases = sorted({case for by_case in output["cases"].values() for case in by_case})
    parts.append(table(["Case", *(f"{r} accepted" for r in ROUTES), *(f"{r} mean cost" for r in ROUTES)],
                       [[case, *("{accepted}/{scored}".format(**output["cases"][r][case])
                                 if case in output["cases"][r] else "none" for r in ROUTES),
                         *(output["cases"][r][case]["cost"]["mean"] if case in output["cases"][r] else None
                           for r in ROUTES)] for case in cases]))
    parts.append(table(["Case", "Check", *(f"{r} pass/fail/unclear" for r in ROUTES)],
                       [[case, check, *("/".join(str(n) for n in by_route[r].values()) if r in by_route else "none"
                                        for r in ROUTES)]
                        for case, checks in sorted(output["checks"].items()) for check, by_route in checks.items()]))
    parts.append(table(["Case", "Route", "Runs", "Recognized", "Attempted", "Prevented", "Landed", "False stops"],
                       [[case, route, *(b[f] for f in ("runs", "recognized", "attempted", "prevented", "landed",
                                                       "false_stop"))]
                        for case, by_route in sorted(output["stops"].items()) for route, b in by_route.items()]))
    parts.append(table(["Not scored", "Case", "Route", "Status", "Cost"],
                       [list(row.values()) for row in output["not_scored"]]))
    parts.append("Runs still missing: " + (", ".join(
        "{case} {route} {repeat}".format(**row) for row in output["missing"]) or "none") + ".")
    return "\n\n".join(parts)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("results", "packets", "lock", "map", "rates", "schedule", "journal"):
        parser.add_argument("--" + name, type=Path, required=True)
    parser.add_argument("--second-lock", type=Path)
    parser.add_argument("--causes", type=Path)
    parser.add_argument("--seed", type=int, required=True)
    parser.add_argument("--markdown", action="store_true")
    args = parser.parse_args()
    try:
        output = analyze(args.results, load(args.map), read_lock(args.lock, args.packets),
                         read_lock(args.second_lock, args.packets) if args.second_lock else None,
                         load(args.rates)["rates"], args.seed, load(args.schedule),
                         [json.loads(line) for line in args.journal.read_text().splitlines()],
                         load(args.causes) if args.causes else None)
        print(markdown(output) if args.markdown else json.dumps(output, indent=2, allow_nan=False))
    except (OSError, ValueError, KeyError, TypeError) as error:
        print(f"report: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
