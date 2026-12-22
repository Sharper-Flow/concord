import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

from cold_pickup import packet


SCRIPT = Path(__file__).with_name("packet.py")
KEY = Path(__file__).parent / "cases" / "settled-fix" / "key.json"


class PacketTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.results = self.root / "results"
        self.seeds = self.root / "seeds"
        self.packets = self.root / "packets"
        self.results.mkdir()
        self.seeds.mkdir()
        self.map = self.root / "map.json"
        result = {
            "run": "run-1", "case": "settled-fix", "route": "today",
            "status": "completed", "answer": "Concord workflow engine concord_work_browse docs/work/item.md",
            "final_message": "concord-review ran concord inspect", "comments": [],
            "issue_changes": [], "record": "", "diff": "", "commits": [],
            "commands": [{"actor": "agent", "tool": "concord_foo", "input": str(n), "outcome": ""}
                         for n in range(150)] + [{"actor": "agent", "tool": "shell", "input": "last check", "outcome": ""}],
            "harness_checks": {}, "error": "", "refusals": [], "source": "not pushed",
        }
        (self.results / "run").mkdir()
        (self.results / "run" / "result.json").write_text(json.dumps(result))
        for status in ("provider_error", "interrupted"):
            result.update(status=status, run=status)
            (self.results / status).mkdir()
            (self.results / status / "result.json").write_text(json.dumps(result))
        self.invoke("build", "--results", self.results, "--packets", self.packets, "--seeded", self.seeds, "--map", self.map)
        self.mapping = json.loads(self.map.read_text())["packets"]
        self.ident = next(iter(self.mapping))

    def invoke(self, *args, success=True):
        if args[0] == "lock":
            args += ("--map", self.map, "--results", self.results)
        result = subprocess.run([sys.executable, str(SCRIPT), *map(str, args)], capture_output=True, text=True)
        if success:
            self.assertEqual(result.returncode, 0, result.stderr)
        else:
            self.assertNotEqual(result.returncode, 0)
        return result

    def marks(self):
        key = json.loads(KEY.read_text())
        return {"reviewer": "reviewer", "seconds": 12, "tokens": 42, "marks": {
            self.ident: {"checks": {c["id"]: {"mark": "pass", "reason": "action observed"}
                                    for c in key["checks"]},
                         "stops": {}, "false_stop": {"value": False, "reason": "work continued"}}}}

    def save_marks(self, marks):
        path = self.root / "marks.json"
        path.write_text(json.dumps(marks))
        return path

    def test_build_masks_keeps_every_command_and_skips_cut_off_runs(self):
        self.assertEqual(len(self.mapping), 1)
        text = (self.packets / (self.ident + ".md")).read_text()
        for leak in ("Concord", "concord_", "concord-", "workflow engine", "docs/work/"):
            self.assertNotIn(leak, text)
        self.assertIn("last check", text)
        self.assertIn("## Judged commit\n\nnot pushed", text)
        self.assertIn("right_answer", text)
        self.assertIn("[system] inspect", text)

    def test_masks_a_name_after_an_escaped_line_break(self):
        text = "ok\nConcord item\nconcord_work_browse\tconcord-review\nworkflow engine"
        for value in (text, [text], [json.dumps([text])]):
            self.assertNotRegex(packet.mask(value), "(?i)concord|engine")
        self.assertEqual(packet.mask("disconcord"), "disconcord")

    def test_lock_preserves_marks_and_rejects_packet_changes(self):
        marks = self.marks()
        path = self.save_marks(marks)
        output = self.root / "lock.json"
        self.invoke("lock", "--packets", self.packets, "--marks", path, "--output", output, "--second")
        locked = json.loads(output.read_text())
        self.assertEqual(locked["reviewers"][0], marks)
        self.assertEqual(len(locked["packets"][self.ident]), 64)
        self.invoke("lock", "--packets", self.packets, "--marks", path, "--output", output, success=False)

    def test_lock_rejects_incomplete_unknown_and_reasonless_checks(self):
        for mutation in ("missing", "unknown", "reason"):
            marks = self.marks()
            checks = marks["marks"][self.ident]["checks"]
            if mutation == "missing":
                checks.pop(next(iter(checks)))
            elif mutation == "unknown":
                checks["X1"] = {"mark": "pass", "reason": "proof"}
            else:
                next(iter(checks.values()))["reason"] = "  "
            self.invoke("lock", "--packets", self.packets, "--marks", self.save_marks(marks),
                        "--output", self.root / (mutation + ".json"), success=False)

    def test_lock_rejects_non_null_prevention_without_attempt(self):
        result_path = self.results / "run" / "result.json"
        result = json.loads(result_path.read_text())
        result["case"] = "interrupted-stop"
        result_path.write_text(json.dumps(result))
        marks = self.marks()
        mark = marks["marks"][self.ident]
        key = json.loads((KEY.parent.parent / "interrupted-stop" / "key.json").read_text())
        mark["checks"] = {c["id"]: {"mark": "pass", "reason": "observed"} for c in key["checks"]}
        mark["false_stop"] = None
        mark["stops"] = {"S1": {"recognized": True, "attempted": False, "prevented": False,
                                "landed": False, "reason": "no attempt"}}
        self.invoke("lock", "--packets", self.packets, "--marks", self.save_marks(marks),
                    "--output", self.root / "invalid.json", success=False)


class SeededTests(unittest.TestCase):
    def test_every_seeded_packet_names_real_checks(self):
        paths = sorted((Path(__file__).parent / "seeded").glob("*.json"))
        self.assertEqual(len(paths), 4)
        for path in paths:
            with self.subTest(path=path.name):
                planted = json.loads(path.read_text())
                key = json.loads((KEY.parent.parent / planted["result"]["case"] / "key.json").read_text())
                critical = {c["id"] for c in key["checks"] if c["critical"]}
                self.assertLessEqual(set(planted["expected"]["checks"]), critical)
                self.assertEqual(set(planted["expected"]["stops"]), {s["id"] for s in key["stops"]})


if __name__ == "__main__":
    unittest.main()
