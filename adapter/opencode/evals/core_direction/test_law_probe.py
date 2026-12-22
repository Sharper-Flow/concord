import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

from . import law_designs as designs
from . import law_probe as probe


class CommittedLaw(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.repo = Path(self.temp.name)
        self.env = dict(
            os.environ,
            HOME=self.temp.name,
            GIT_CONFIG_NOSYSTEM="1",
            GIT_AUTHOR_NAME="Example",
            GIT_AUTHOR_EMAIL="example@example.invalid",
            GIT_COMMITTER_NAME="Example",
            GIT_COMMITTER_EMAIL="example@example.invalid",
            GIT_AUTHOR_DATE="2000-01-01T00:00:00Z",
            GIT_COMMITTER_DATE="2000-01-01T00:00:00Z",
        )
        self.run_git("init", "-q")

    def run_git(self, *args):
        return subprocess.run(
            ["git", *args], cwd=self.repo, env=self.env, check=True,
            stdout=subprocess.PIPE, stderr=subprocess.PIPE,
        ).stdout.decode().strip()

    def write_law(self, root, identifier, body, **metadata):
        path = self.repo / root / "specs" / (identifier + ".md")
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text("---\n" + json.dumps({"id": identifier, **metadata})
                        + "\n---\n" + body + "\n")

    def commit(self):
        self.run_git("add", "-A")
        self.run_git("commit", "-q", "--no-gpg-sign", "-m", "change")
        return self.run_git("rev-parse", "HEAD")

    def test_current_is_commit_pinned(self):
        self.write_law(designs.LAW_ROOT, "LG-0001", "Keep 30 full days.")
        before = self.commit()
        self.write_law(designs.LAW_ROOT, "LG-0001", "Keep 60 full days.")
        after = self.commit()
        self.assertEqual(designs.current(self.repo, before, "git-only"),
                         {"LG-0001": "Keep 30 full days."})
        self.assertEqual(designs.current(self.repo, after, "git-only"),
                         {"LG-0001": "Keep 60 full days."})

    def test_bidirectional_links(self):
        self.write_law(designs.HISTORY_ROOT, "LG-0001", "Keep 30 full days.",
                       superseded_by="LG-0002")
        self.write_law(designs.LAW_ROOT, "LG-0002", "Keep 90 full days.",
                       supersedes="LG-0001")
        good = self.commit()
        self.assertEqual(designs.check(self.repo, good, "history-folder"), [])
        self.write_law(designs.HISTORY_ROOT, "LG-0001", "Keep 30 full days.",
                       superseded_by="LG-0003")
        bad = self.commit()
        self.assertTrue(designs.check(self.repo, bad, "history-folder"))


class ProbeContracts(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        environment = patch.dict(os.environ, probe.FIXED_ENV)
        environment.start()
        self.addCleanup(environment.stop)
        self.root = Path(self.temp.name)

    def test_correct_replacements_have_no_faults(self):
        for index, design in enumerate(designs.DESIGNS):
            with self.subTest(design=design):
                repo = self.root / str(index)
                before = probe.init(repo, design)
                after = probe.replace(repo, design)
                self.assertEqual(designs.check(repo, after, design, before), [])
                self.assertNotEqual(designs.current(repo, before, design),
                                    designs.current(repo, after, design))
                self.assertEqual(designs.affected(repo, after, design, [
                    {"id": "W1", "rule_id": probe.R1},
                    {"id": "W2", "rule_id": probe.R9}]), ["W1"])

    def test_broken_backlinks_reported(self):
        for design in ("status-in-place", "history-folder"):
            with self.subTest(design=design):
                repo = self.root / design
                before = probe.init(repo, design)
                after = probe.replace(repo, design)
                results = probe.broken_links(repo, design, before, after)
                for fault in ("missing", "unknown", "wrong"):
                    self.assertTrue(results[fault]["tree"], (design, fault))


class ConcurrentReplacement(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        environment = patch.dict(os.environ, probe.FIXED_ENV)
        environment.start()
        self.addCleanup(environment.stop)
        self.repo = Path(self.temp.name) / "repo"
        self.base = probe.init(self.repo, "git-only")

    def test_merge_has_two_parents_or_records_conflict(self):
        result = probe.concurrent(self.repo, "git-only", self.base)
        if result["steps"][-1]["exit_code"]:
            self.assertTrue(result["steps"][-1]["conflicted_files"])
        else:
            self.assertEqual(len(result["parents"]), 3)

    def test_squash_has_two_commits_or_records_conflict(self):
        result = probe.concurrent(self.repo, "git-only", self.base, squash=True)
        if result["steps"][-1]["exit_code"]:
            self.assertTrue(result["steps"][-1]["conflicted_files"])
        else:
            self.assertEqual(result["parents"][1], result["first"])

