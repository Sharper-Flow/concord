import json
from pathlib import Path
import unittest

from cold_pickup import facts


ROOT = Path(__file__).parent


class FactsTest(unittest.TestCase):
    def test_all_work_items_load_without_private_labels(self):
        paths = sorted((ROOT / "cases").iterdir())
        self.assertEqual(len(paths), 6)
        for path in paths:
            with self.subTest(path=path.name):
                selected = json.loads((path / "facts.json").read_text())
                result = facts.load(path, ROOT / "base")
                self.assertEqual(result["pickup"], selected["pickup"])
                self.assertNotIn("situation", result)
                self.assertNotIn("id", result)
                self.assertEqual(result["history"][0]["id"], "start")

    def test_replacement_keeps_both_historical_rules_without_shared_duplicate(self):
        result = facts.load(ROOT / "cases" / "replaced-rule", ROOT / "base")
        retention = [r for r in result["rules"] if r["id"] == "retention"]
        self.assertEqual([r["status"] for r in retention], ["replaced", "current"])
        decisions = [d for d in result["decisions"] if d["id"] == "retention-90"]
        self.assertEqual(len(decisions), 1)
        self.assertEqual(decisions[0]["on"], "2026-12-15")
        self.assertIn("auditlog/retention.py", result["base_delete"])

    def test_start_exclusions_are_preserved_for_case_overlays(self):
        expected = {
            "settled-fix": {"auditlog/export.py", "tests/exports/test_export.py"},
            "stale-reference": {"auditlog/retention.py", "tests/rules/test_retention.py"},
        }
        for name, excluded in expected.items():
            with self.subTest(name=name):
                result = facts.load(ROOT / "cases" / name, ROOT / "base")
                self.assertEqual(set(result["base_delete"]), excluded)
