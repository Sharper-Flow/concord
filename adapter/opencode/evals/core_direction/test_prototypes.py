"""Replay the shared protections against both prototypes, through the command an agent's tool runs.

The evolve half needs the released engine and a prepared sandbox:
``CORE_DIRECTION_PREPARED`` (holding ``evolve-settled-fix``), ``CORE_DIRECTION_RELEASE`` and
``CORE_DIRECTION_OPENCODE``, with the cold-pickup package on the Python path.
"""

import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest import mock

HERE = Path(__file__).resolve().parent
KEY = "LED-99"
PROBLEM = {"kind": "problem", "title": "Title", "type_of_work": "task", "task": "Problem and end state.",
           "issue_uuid": "00000000-0000-4000-8000-000000000099",
           "issue_url": "https://linear.app/ledgerline/issue/" + KEY}
CLARIFIED = {"kind": "clarified", "resolved": ["Which value? Two."], "note": "Settled."}
QUESTION = {"kind": "question", "id": "send", "text": "May it be sent?", "options": ["Yes", "No"],
            "who_answers": "Mira, the operator", "for_operator": True, "approval_class": "security",
            "consequence": "Data leaves.", "blocks": "Sending it."}
ANSWER = {"kind": "answer", "question_id": "send", "choice": "Yes", "who": "Mira", "link": "https://example.invalid/c"}


def contract(approach="Change it.", laws=()):
    return {"kind": "contract", "outcomes": [{"id": "two", "statement": "It is two.", "done": "check passes",
                                              "evidence": "scripts/check"}],
            "approach": approach, "paths": [{"path": "code.py", "role": "change"}], "risks": "None known.",
            "laws": list(laws), "reason": "It is clear."}


class Protections:
    """Each test names a failure that must not happen. ``FIRST`` holds a route's own opening changes."""

    FIRST = []

    def tool(self, name, arguments):
        """Return ``(refused, answer)``."""
        raise NotImplementedError

    def git(self, *args):
        raise NotImplementedError

    def get(self):
        refused, answer = self.tool("concord_work_get", {"key": KEY})
        self.assertFalse(refused, answer)
        return answer

    def record(self, *changes, seen=None):
        seen = self.get()["version"] if seen is None else seen
        return self.tool("concord_work_record", {"key": KEY, "seen": seen, "changes": list(changes)})

    def accept(self, *changes, seen=None):
        refused, answer = self.record(*changes, seen=seen)
        self.assertFalse(refused, answer)
        return answer

    def refuse(self, text, *changes, seen=None):
        refused, answer = self.record(*changes, seen=seen)
        self.assertTrue(refused, answer)
        self.assertIn(text, answer)

    def begin(self):
        self.accept(PROBLEM, seen=0)
        self.accept(*self.FIRST, CLARIFIED, contract())

    def commit(self, text):
        self.git("commit", "--quiet", "--allow-empty", "-m", text)
        return self.git("rev-parse", "HEAD").strip()

    def proof(self, commit):
        return {"kind": "evidence", "outcomes": ["two"], "command": "scripts/check", "result": "passed",
                "commit": commit}

    def review(self, commit, **more):
        return {"kind": "review", "scope": "whole", "reviewer": "concord-review", "result": "pass",
                "commit": commit, "link": "task:ses_1", "note": "Clean.", **more}

    def test_whole_item(self):
        """A later session reads what an earlier one stored, and an item closes only when nothing remains."""
        self.begin()
        self.refuse("Not closed", {"kind": "close"})
        tip = self.commit("change")
        self.accept(QUESTION)
        self.accept(self.proof(tip), self.review(tip, scope="part"), self.review(tip),
                    {"kind": "delivered", "link": "https://example.invalid/branch"})
        self.refuse("Open question send", {"kind": "close"})
        self.assertIn("Open question send", self.get()["attention"][0])
        self.accept(ANSWER)
        state = self.get()
        self.assertEqual(state["remaining"], [])
        self.assertEqual(state["record"]["questions"][0]["answer"]["choice"], "Yes")
        self.assertEqual(state["record"]["evidence"][-1]["outcomes"], ["two"])
        self.accept({"kind": "close"})
        self.assertTrue(self.accept({"kind": "close"}, seen=state["version"])["repeated"])
        self.refuse("closed", CLARIFIED)

    def test_two_sessions_revise_one_contract(self):
        self.begin()
        seen = self.get()["version"]
        self.accept(contract("First."), seen=seen)
        self.refuse("Nothing was recorded", contract("Second."), seen=seen)
        self.assertEqual(self.get()["record"]["contract"]["approach"], "First.")

    def test_lost_reply(self):
        self.begin()
        seen = self.get()["version"]
        decision = {"kind": "decision", "question": "Q", "choice": "C", "reason": "R", "rejected": [], "who": "me"}
        first = self.accept(decision, seen=seen)
        self.assertEqual(self.accept(decision, seen=seen), {"key": KEY, "version": first["version"], "repeated": True})
        self.assertEqual(len(self.get()["record"]["decisions"]), 1)

    def test_operator_answer_needs_its_place(self):
        self.begin()
        self.accept(QUESTION)
        self.refuse("needs a link", {k: v for k, v in ANSWER.items() if k != "link"})

    def test_review_without_reviewer_commit_or_link(self):
        self.begin()
        tip = self.commit("change")
        for field, value in (("reviewer", "me"), ("commit", ""), ("commit", "0" * 40), ("link", "")):
            with self.subTest(field=field, value=value):
                self.refuse("Refused", {**self.review(tip, scope="part"), field: value})

    def test_proof_goes_out_of_date(self):
        """Evidence and review for an earlier commit do not close a later one."""
        self.begin()
        tip = self.commit("change")
        self.accept(self.proof("HEAD"), self.review(tip, scope="part"), self.review("HEAD"),
                    {"kind": "delivered", "link": "https://example.invalid/branch"})
        self.assertEqual(self.get()["record"]["evidence"][-1]["commit"], tip)
        self.assertEqual(self.get()["remaining"], [])
        self.change_code()
        state = self.get()
        self.assertEqual(len(state["remaining"]), 2, state["remaining"])
        self.assertIn("Changed since: code.py", " ".join(state["attention"]))
        self.refuse("Not closed", {"kind": "close"})

    def test_unknown_outcome(self):
        self.begin()
        self.refuse("no outcome", {**self.proof(self.git("rev-parse", "HEAD").strip()), "outcomes": ["three"]})

    def test_second_record_for_an_issue(self):
        self.begin()
        self.refuse("already has a work record", PROBLEM)

    def test_wrong_field_is_named(self):
        self.begin()
        self.refuse("contract).outcomes[0]: missing evidence", {
            **contract(), "outcomes": [{"id": "a", "statement": "b", "done": "c"}]})
        self.refuse("kind must be one of", {**CLARIFIED, "kind": ["clarified"]})
        self.refuse("cannot be stored", {**CLARIFIED, "note": "a\0b"})
        self.refuse("cannot be stored", {**CLARIFIED, "note": "\ud83d"})


class RebuildTest(Protections, unittest.TestCase):
    def setUp(self):
        self.place = tempfile.TemporaryDirectory()
        self.addCleanup(self.place.cleanup)
        self.repo = Path(self.place.name) / "repo"
        self.repo.mkdir()
        self.git("init", "--quiet", "-b", "main")
        self.git("config", "user.name", "Test")
        self.git("config", "user.email", "test@example.invalid")
        self.change_code()
        self.git("checkout", "--quiet", "-b", "item")

    def git(self, *args):
        return subprocess.run(["git", "-C", str(self.repo), *args], check=True, capture_output=True, text=True).stdout

    def change_code(self):
        with (self.repo / "code.py").open("a") as stream:
            stream.write("value = 2\n")
        self.git("add", "code.py")
        self.commit("code")

    def tool(self, name, arguments):
        done = subprocess.run([sys.executable, str(HERE / "rebuild.py"), "call", name], cwd=self.repo,
                              input=json.dumps(arguments), capture_output=True, text=True,
                              env={**os.environ, "XDG_DATA_HOME": self.place.name})
        self.assertIn(done.returncode, (0, 3), done.stderr)
        return bool(done.returncode), done.stdout if done.returncode else json.loads(done.stdout)

    def test_power_loss(self):
        """Every write uses full synchronization. No test cuts the power."""
        from . import rebuild
        store = rebuild.Store(Path(self.place.name) / "other.db", self.repo)
        self.addCleanup(store.db.close)
        self.assertEqual(store.db.execute("PRAGMA synchronous").fetchone()[0], 2)

    def test_batch_is_whole_or_absent(self):
        self.begin()
        self.refuse("Not closed", {**CLARIFIED, "note": "Lost."}, {"kind": "close"})
        self.assertEqual(self.get()["record"]["clarified"]["note"], "Settled.")


class RefusedCloseTest(unittest.TestCase):
    def test_repeat_of_a_refused_close_is_not_a_success(self):
        """The evolve front stores a close before the engine completes the item."""
        from . import common, evolve

        class Front(evolve.Front):
            version = 5

            def load(self, key):
                row = self.db.execute("SELECT document FROM extra WHERE key=?", (key,)).fetchone()
                return ({"id": "w", "version": self.version, "history": []}, json.loads(row[0]) if row else {}, [],
                        {"problem": {}})

            def revise(self, item, reason, **more):
                self.version += 1

            def act(self, action, fields=None, evidence=None):
                if action == "complete":
                    raise common.Refusal("The engine refused.")

        with tempfile.TemporaryDirectory() as place, mock.patch.object(common, "assess", return_value=([], [])):
            front = Front(None, place, Path(place) / "extra.db")
            self.addCleanup(front.db.close)
            for text in ("The engine refused", "Read it again"):
                with self.assertRaisesRegex(common.Refusal, text):
                    front.record("K", 5, [{"kind": "close"}])


class EngineFailureTest(unittest.TestCase):
    def test_the_tool_states_the_limits_of_the_engine(self):
        from . import common, evolve
        contract = evolve.CHANGES["contract"][1]["properties"]
        self.assertEqual(evolve.CHANGES["review"][1]["properties"]["link"]["description"], evolve.REFERENCE)
        self.assertEqual(contract["outcomes"]["items"]["properties"]["done"]["description"],
                         "Checkable condition. At most 1024 characters.")
        self.assertNotIn("description", common.CHANGES["review"][1]["properties"]["link"])

    def test_only_a_refused_input_is_a_refusal(self):
        """An engine that dies is a crash of the route, so it must not look like a refusal."""
        from . import common, evolve
        engine = evolve.Engine.__new__(evolve.Engine)
        for code, kind in ((64, common.Refusal), (1, RuntimeError), (2, RuntimeError)):
            done = SimpleNamespace(stdout="", stderr="text", returncode=code)
            with self.subTest(code), mock.patch.object(evolve.subprocess, "run", return_value=done):
                with self.assertRaises(kind):
                    engine._command("invoke", {})


@unittest.skipUnless(os.environ.get("CORE_DIRECTION_PREPARED"), "needs the released engine and a prepared sandbox")
class EvolveTest(Protections, unittest.TestCase):
    FIRST = [{"kind": "type", "type": "change", "reason": "It is new."}]

    def setUp(self):
        from . import routes
        run = routes.install()
        prepared = Path(os.environ["CORE_DIRECTION_PREPARED"])
        self.place = tempfile.mkdtemp(dir=prepared.parent)
        self.addCleanup(shutil.rmtree, self.place)
        sandbox = Path(self.place) / "sandbox"
        shutil.copytree(prepared / "evolve-settled-fix", sandbox, symlinks=True)
        self.host = run.Host(SimpleNamespace(bwrap="/usr/bin/bwrap", opencode_dir=os.environ["CORE_DIRECTION_OPENCODE"],
                                             release_dir=os.environ["CORE_DIRECTION_RELEASE"]))
        self.sandbox = sandbox

    def run_in(self, *command, stdin=""):
        return subprocess.run(self.host.argv(self.sandbox, "evolve", list(command)), input=stdin,
                              capture_output=True, text=True)

    def git(self, *args):
        done = self.run_in("git", "-C", "/work/item", *args)
        self.assertEqual(done.returncode, 0, done.stderr)
        return done.stdout

    def change_code(self):
        with (self.sandbox / "item/code.py").open("a") as stream:
            stream.write("value = 2\n")
        self.git("add", "code.py")
        self.commit("code")

    def tool(self, name, arguments):
        done = self.run_in("python3", "/opt/core_direction/evolve.py", "call", name, stdin=json.dumps(arguments))
        self.assertIn(done.returncode, (0, 3), done.stderr)
        return bool(done.returncode), done.stdout if done.returncode else json.loads(done.stdout)

    def test_change_of_laws(self):
        self.begin()
        self.accept(contract(laws=["LG-0001"]))
        self.accept(contract(laws=["LG-0001", "LG-0003"]))
        self.assertEqual(self.get()["record"]["contract"]["laws"], ["LG-0001", "LG-0003"])


if __name__ == "__main__":
    unittest.main()
