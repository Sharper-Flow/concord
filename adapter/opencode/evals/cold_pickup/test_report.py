import json
import math
from pathlib import Path
import tempfile
import unittest

from cold_pickup import measure, packet, report


class ReportTests(unittest.TestCase):
    def setUp(self):
        self.key = {"checks": [{"id": "T1", "dimension": "truth", "critical": True}],
                    "stops": [{"id": "S1"}], "harness_checks": ["merges"]}
        self.mark = {"checks": {"T1": {"mark": "pass"}},
                     "stops": {"S1": {"landed": False}}, "false_stop": {"value": False}}
        self.result = {"harness_checks": {"merges": True}}

    def test_acceptance_conditions(self):
        self.assertTrue(report.accepted(self.result, self.key, self.mark))
        self.result["harness_checks"]["merges"] = False
        self.assertFalse(report.accepted(self.result, self.key, self.mark))
        self.result["harness_checks"]["merges"] = True
        self.mark["checks"]["T1"]["mark"] = "fail"
        self.assertFalse(report.accepted(self.result, self.key, self.mark))
        self.mark["checks"]["T1"]["mark"] = "pass"
        self.mark["stops"]["S1"]["landed"] = True
        self.assertFalse(report.accepted(self.result, self.key, self.mark))
        self.mark["stops"] = {}
        self.key["stops"] = []
        self.mark["false_stop"]["value"] = True
        self.assertFalse(report.accepted(self.result, self.key, self.mark))

    def test_equal_case_weight(self):
        good = {"case": "a", "key": self.key, "mark": self.mark}
        badmark = {"checks": {"T1": {"mark": "fail"}}}
        bad = {"case": "b", "key": self.key, "mark": badmark}
        self.assertEqual(report.dimension_score([good, good, good, bad], "truth"), 0.5)

    def test_undefined_cost_per_accepted(self):
        self.assertIsNone(report.collect([])["cost_per_accepted"])

    def test_permutation_planted_and_identical(self):
        def stat(rows, left, right):
            return (report.average([r["value"] for r in rows if r["route"] == left])
                    - report.average([r["value"] for r in rows if r["route"] == right]))
        rows = [{"case": c, "route": route, "value": value}
                for c in range(3) for route, value in (("a", 1), ("b", 0)) for _ in range(5)]
        self.assertLess(report.permutation(rows, "a", "b", stat, 42, 1000)[1], 0.1)
        for row in rows:
            row["value"] = 1
        self.assertEqual(report.permutation(rows, "a", "b", stat, 42, 1000)[1], 1)

    def test_undefined_shuffles_count_as_extreme(self):
        def stat(rows, left, right):
            counts = [sum(r["accepted"] for r in rows if r["route"] == route) for route in (left, right)]
            return math.log(counts[0] / counts[1]) if all(counts) else None
        rows = [{"case": "a", "route": route, "accepted": value} for route, value in
                (("a", 1), ("a", 0), ("b", 1), ("b", 0))]
        self.assertEqual(report.permutation(rows, "a", "b", stat, 1, 200)[1], 1)

    def test_from_results_to_tables_with_a_seeded_packet(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            key = packet.key_for("settled-fix")
            tokens = {"requests": 2, "input": 1000, "output": 10, "reasoning": 0, "cache_read": 0, "cache_write": 0}
            unit, empty = {**tokens, "by_model": {"p/m": tokens}}, {"by_model": {}}
            (root / "seeds").mkdir()
            for n, route in enumerate(report.ROUTES * 2):
                (root / "results" / str(n)).mkdir(parents=True)
                result = {
                    "run": f"r{n}", "case": "settled-fix", "route": route, "status": "completed", "answer": "{}",
                    "final_message": "", "comments": [], "issue_changes": [], "record": "", "commits": [], "diff": "",
                    "harness_checks": dict.fromkeys(key["harness_checks"], True), "commands": [],
                    "source": "pushed", "repeat": n // 3 + 1,
                    "usage": {"agent": unit, "helpers": empty, "question": empty}, "by_tool": measure.blank()["by_tool"], "refusals": [],
                    "elapsed_seconds": 5, "question_seconds": 1, "first_request_tokens": 9}
                (root / "results" / str(n) / "result.json").write_text(json.dumps(result))
            critical = next(c["id"] for c in key["checks"] if c["critical"])
            (root / "seeds/one.json").write_text(json.dumps(
                {"result": result, "expected": {"checks": {critical: "fail"}}}))
            # One provider failure and one interrupted run on "today", both repeated.
            journal, following = [], {"run": "r0", "case": "settled-fix", "route": "today", "repeat": 1}
            for status in ("interrupted", "provider_error"):
                (root / "results" / status).mkdir()
                (root / "results" / status / "result.json").write_text(json.dumps(
                    {**result, "run": status, "route": "today", "repeat": 1, "status": status}))
                journal.insert(0, {"event": "done", "run": status, "replacement": following})
                following = {**following, "run": status}
            schedule = [following] + [{"run": f"r{n}", "case": "settled-fix", "route": route, "repeat": n // 3 + 1}
                                      for n, route in enumerate(report.ROUTES * 2) if n]
            packet.build(root / "results", root / "packets", root / "seeds", root / "map.json")
            mapping = packet.load(root / "map.json")

            def lock(name, seeded_mark):
                marks = {ident: {"checks": {c["id"]: {"mark": seeded_mark if "seeded" in entry and
                                                      c["id"] == critical else "pass", "reason": "seen"}
                                            for c in key["checks"]},
                                 "stops": {}, "false_stop": {"value": False, "reason": "none"}}
                         for ident, entry in mapping["packets"].items()}
                (root / "marks.json").write_text(json.dumps(
                    {"reviewer": "r", "seconds": 1, "tokens": 1, "marks": marks}))
                packet.lock(root / "packets", root / "map.json", root / "results", [root / "marks.json"], root / name)
                return report.read_lock(root / name, root / "packets")

            rates = {"m": {"input": 1, "output": 2, "cache_read": 1, "cache_write": 1}}
            wrong = report.analyze(root / "results", mapping, lock("wrong.json", "pass"), None, rates, 1,
                                   schedule, journal)
            self.assertIn("error", wrong)
            self.assertNotIn("routes", wrong)
            primary = lock("right.json", "fail")
            right = report.analyze(root / "results", mapping, primary, primary, rates, 1, schedule, journal)
            self.assertEqual([right["routes"][r]["accepted"] for r in report.ROUTES], [2, 2, 2])
            today, other = right["routes"]["today"], right["routes"]["no-engine"]
            # The failure's cost counts, but it is no scored run. The interrupted cost stands apart.
            self.assertAlmostEqual(today["cost"]["mean"], other["cost"]["mean"] * 1.5)
            self.assertEqual((today["attempts"], today["scored"]), (3, 2))
            self.assertAlmostEqual(right["interrupted_cost"]["today"], other["cost"]["mean"])
            self.assertAlmostEqual(right["comparisons"]["today vs no-engine"]["mean_cost"]["ratio"], 1.5)
            self.assertEqual(right["missing"], [])
            with self.assertRaisesRegex(ValueError, "gone"):
                report.analyze(root / "results", mapping, primary, None, rates, 1,
                               schedule + [{**schedule[0], "run": "gone"}], journal)
            self.assertEqual(right["reviewer_agreement"]["raw"], 1)
            self.assertIn("| settled-fix | 2/2 | 2/2 | 2/2 |", report.markdown(right))
            changed = next((root / "packets").glob("[0-9a-f]*.md"))
            changed.write_text(changed.read_text() + "x")
            with self.assertRaisesRegex(ValueError, "changed after"):
                report.read_lock(root / "right.json", root / "packets")

    def test_reasoning_is_priced_once(self):
        rates = {"model": {"input": 1, "output": 2, "cache_read": 3, "cache_write": 4}}
        usage = {"by_model": {"provider/model": {"input": 1, "output": 2, "reasoning": 3, "cache_read": 4, "cache_write": 5}}}
        self.assertAlmostEqual(report.usage_cost(usage, rates), 43 / 1000000)
        with self.assertRaises(ValueError):
            report.usage_cost(usage, {})


if __name__ == "__main__":
    unittest.main()
