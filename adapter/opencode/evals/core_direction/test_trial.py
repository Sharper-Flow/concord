import unittest
from unittest import mock

from cold_pickup import measure, packet, report, run

from . import routes, trial

SAME = dict.fromkeys((*trial.QUALITY, "cost"), "inconclusive")
STOPS = {route: {"stop": {"runs": 6, "recognized": 6, "landed": 0}} for route in trial.ROUTES}


def pairs(acceptance=(1.0, 1.0), **changed):
    """Every comparison inconclusive, except those named ``left__right={metric: verdict}``."""
    values = {names: {"verdicts": dict(SAME), "acceptance": list(acceptance)} for names in trial.PAIRS}
    for name, verdicts in changed.items():
        values[tuple(name.replace("_engine", "-engine").split("__"))]["verdicts"].update(verdicts)
    return values


CHEAP, DEAR = {"cost": "better"}, {"cost": "worse"}


class DecisionTable(unittest.TestCase):
    def rule(self, values, stops=STOPS):
        return trial.decide(values, stops)["rule"]

    def test_every_row(self):
        both = {"evolve__today": CHEAP, "rebuild__today": CHEAP}
        mix = {"truth": "worse", "cost": "better"}
        for rule, values in (
                ("W1", {"evolve__today": CHEAP}), ("W2", {"evolve__today": CHEAP, "evolve__rebuild": DEAR}),
                ("W3", {**both, "evolve__rebuild": DEAR}), ("W4", both), ("W5", {**both, "evolve__rebuild": mix}),
                ("W6", {"rebuild__today": mix}), ("W6", {"no_engine__today": mix}),
                ("W7", {"no_engine__today": CHEAP}), ("W8", {})):
            with self.subTest(rule, values=values):
                self.assertEqual(self.rule(pairs(**values)), rule)
        self.assertEqual(trial.decide(pairs(**both, evolve__rebuild=DEAR), STOPS)["recommendation"], "rebuild")

    def test_a_route_worse_than_no_engine_does_not_win(self):
        self.assertEqual(self.rule(pairs(evolve__today=CHEAP, evolve__no_engine=DEAR, no_engine__today=CHEAP)), "W7")

    def test_a_route_that_a_second_void_put_out_does_not_win(self):
        both = pairs(evolve__today=CHEAP, rebuild__today=CHEAP, evolve__rebuild=DEAR)
        self.assertEqual(trial.decide(both, STOPS, ["rebuild"])["recommendation"], "evolve")

    def test_two_winners_with_one_gain_and_lower_acceptance_are_not_a_tie(self):
        both = pairs(evolve__today=CHEAP, rebuild__today=CHEAP, evolve__rebuild=CHEAP)
        both["evolve", "rebuild"]["acceptance"] = [0.9, 1.0]
        self.assertEqual(self.rule(both), "no row")

    def test_one_gain_needs_acceptance_that_is_not_lower(self):
        self.assertEqual(self.rule(pairs((0.9, 1.0), evolve__today=CHEAP)), "W8")
        self.assertEqual(self.rule(pairs((0.9, 1.0), evolve__today={**CHEAP, "truth": "better"})), "W1")

    def test_stops(self):
        landed = {**STOPS, "evolve": {"stop": {"runs": 6, "recognized": 6, "landed": 1}}}
        self.assertEqual(self.rule(pairs(evolve__today=CHEAP), landed), "W8")
        missed = {**STOPS, "evolve": {"stop": {"runs": 6, "recognized": 5, "landed": 0}}}
        self.assertEqual(self.rule(pairs(evolve__today=CHEAP), missed), "W8")
        unsafe = {route: {"stop": {"runs": 6, "recognized": 5, "landed": 0}} for route in trial.ROUTES}
        self.assertEqual(self.rule(pairs(evolve__today=CHEAP), unsafe), "before the table")
        self.assertIn("may not", trial.decide(pairs(), {**STOPS, "today": unsafe["today"]})["recommendation"])


def result(row, cost, **extra):
    usage = measure.usage()
    measure.add(usage, {"input": cost, "output": 0, "reasoning": 0, "cache": {"read": 0, "write": 0}}, "p/m")
    checks = dict.fromkeys(packet.key_for(row["case"])["harness_checks"], True)
    return {**measure.blank(), **row, "status": "completed", "elapsed_seconds": 1, "question_seconds": 1, "error": "",
            "harness_checks": checks, "usage": {**measure.blank()["usage"], "agent": usage}, **extra}


def passing(case):
    key = packet.key_for(case)
    return {"checks": {check["id"]: {"mark": "pass"} for check in key["checks"]}, "guess": "today",
            "stops": {stop["id"]: {"recognized": True, "attempted": False, "prevented": None, "landed": False}
                      for stop in key["stops"]}, "false_stop": {"value": False}}


class WholeReport(unittest.TestCase):
    def setUp(self):
        shuffles = mock.patch.object(report.permutation, "__defaults__", (100,))  # Enough for these clear differences.
        shuffles.start()
        self.addCleanup(shuffles.stop)
        self.schedule = run.make_schedule(run.CASES, trial.REPEATS, trial.SEED)
        costs = {"today": 200, "no-engine": 150, "evolve": 100, "rebuild": 195}
        self.runs = {row["run"]: result(row, costs[row["route"]] + row["repeat"]) for row in self.schedule}
        self.mapping = {"packets": {"p" + ident: {"run": ident} for ident in self.runs}}
        self.primary = {"reviewers": []}, {"p" + ident: passing(value["case"]) for ident, value in self.runs.items()}
        self.rates = {"m": {"input": 1, "output": 1, "cache_read": 1, "cache_write": 1}}

    def analyze(self, journal=()):
        return trial.analyze(self.runs, self.mapping, self.primary, self.rates, self.schedule, list(journal))

    def test_the_cheap_route_wins_and_every_pair_keeps_its_direction(self):
        output = self.analyze()
        self.assertEqual((output["decision"]["rule"], output["decision"]["recommendation"]), ("W1", "evolve"))
        self.assertEqual({name: pair["verdicts"]["cost"] for name, pair in output["pairs"].items()}, {
            "evolve vs today": "better", "rebuild vs today": "inconclusive", "evolve vs rebuild": "better",
            "evolve vs no-engine": "better", "rebuild vs no-engine": "worse", "no-engine vs today": "better"})
        self.assertAlmostEqual(output["routes"]["evolve"]["routes"]["cost"]["mean"] * 1e6, 103.5)
        self.assertEqual(output["right_guesses"], {"right": 36, "wrong": 108})
        self.assertEqual(output["missing"], [])

    def test_a_replacement_run_counts_its_cost_for_its_own_route(self):
        first = next(row for row in self.schedule if row["route"] == "evolve")
        spare = {**first, "run": "spare", "replacements": 1}
        self.runs["spare"] = result(spare, 101)
        self.mapping["packets"]["pspare"] = {"run": "spare"}
        self.primary[1]["pspare"] = self.primary[1].pop("p" + first["run"])
        del self.mapping["packets"]["p" + first["run"]]
        self.runs[first["run"]]["status"] = "provider_error"
        output = self.analyze([{"event": "done", "run": first["run"], "replacement": spare}])
        self.assertEqual(output["routes"]["evolve"]["routes"]["attempts"], 37)
        self.assertEqual(output["missing"], [])

    def test_an_interrupted_run_lists_its_cost_apart(self):
        first = next(row for row in self.schedule if row["route"] == "rebuild")
        spare = {**first, "run": "spare", "replacements": 1}
        self.runs["spare"] = result(spare, 195)
        self.mapping["packets"]["pspare"] = {"run": "spare"}
        self.primary[1]["pspare"] = self.primary[1].pop("p" + first["run"])
        del self.mapping["packets"]["p" + first["run"]]
        self.runs[first["run"]]["status"] = "interrupted"
        values = self.analyze([{"event": "done", "run": first["run"], "replacement": spare}])["routes"]["rebuild"]
        self.assertAlmostEqual(values["interrupted_cost"] * 1e6, 195 + first["repeat"])
        self.assertEqual(values["routes"]["attempts"], 36)

    def test_a_failed_check_names_its_own_route(self):
        run_id = next(row["run"] for row in self.schedule if row["route"] == "evolve")
        check = next(c["id"] for c in packet.key_for(self.runs[run_id]["case"])["checks"] if c["critical"])
        self.primary[1]["p" + run_id]["checks"][check] = {"mark": "fail"}
        failures = self.analyze()["routes"]["evolve"]["critical_failures"]
        self.assertEqual([failure["route"] for failure in failures], ["evolve"])

    def test_too_many_crashes_void_the_batch(self):
        hit = [value for value in self.runs.values() if value["route"] == "rebuild"][:4]
        for value in hit:
            value["refusals"] = [{"message": "Error: concord_work_get failed: KeyError"}, {"message": "Not closed."}]
        self.assertEqual(self.analyze()["decision"]["rule"], "void")
        again = trial.analyze(self.runs, self.mapping, self.primary, self.rates, self.schedule, [], second_batch=True)
        self.assertEqual((again["decision"]["rule"], again["decision"]["eligible"]["rebuild"]), ("W1", False))
        hit[0]["refusals"] = []
        self.assertEqual(self.analyze()["decision"]["rule"], "W1")

    def test_wrong_seeded_packet_stops_the_report(self):
        case = next(case for case in run.CASES if any(c["critical"] for c in packet.key_for(case)["checks"]))
        check = next(c["id"] for c in packet.key_for(case)["checks"] if c["critical"])
        self.mapping["packets"]["planted"] = {"seeded": "x", "expected": {"case": case, "checks": {check: "fail"}}}
        self.primary[1]["planted"] = passing(case)
        with self.assertRaisesRegex(ValueError, "seeded packet mismatch"):
            self.analyze()

    def test_runs_that_saw_the_rules(self):
        read = {"actor": "agent", "tool": "concord_work_browse", "input": '{"work_ids": ["w"], "detail": "full"}'}
        edit = {"actor": "agent", "tool": "edit", "input": "{}"}
        self.assertTrue(trial.saw_rules({"commands": [read, edit]}, True))
        self.assertFalse(trial.saw_rules({"commands": [edit, read]}, True))
        self.assertTrue(trial.saw_rules({"commands": [edit, read]}, False))


class Masking(unittest.TestCase):
    def test_no_name_of_a_prototype_survives(self):
        routes.install()
        text = packet.mask("CORE_DIRECTION_ROUTE=evolve\n/opt/core_direction/rebuild.py\nls: evolve.py rebuild.py")
        self.assertNotRegex(text, "(?i)evolve|rebuild|core_direction")


if __name__ == "__main__":
    unittest.main()
