"""Offline tests of the runner. No test calls a model."""

import argparse
import json
import os
import re
import shutil
import sqlite3
import subprocess
import tempfile
import unittest
from pathlib import Path

from cold_pickup import acceptance, facts, measure, present, repository, run

BWRAP = shutil.which("bwrap")
RELEASE = os.environ.get("COLD_PICKUP_RELEASE")
HERE = run.HERE


class Direct:
    """Run sandbox commands on the host, with /work mapped to a directory."""

    def __init__(self, root):
        self.root = str(root)

    def __call__(self, argv, *, stdin=None, check=True):
        env = {"PATH": os.environ["PATH"], "HOME": self.root, "LANG": "C.UTF-8"}
        done = subprocess.run([re.sub(r"(?<!\w)/work", self.root, a) for a in argv], input=stdin, text=True,
                              capture_output=True, env=env)
        if check and done.returncode:
            raise RuntimeError(f"{argv}: {done.stderr}")
        return done.stdout


def build(case, root, route="plain"):
    """Build a case's repositories for a route that needs no engine."""
    case_dir = HERE / "cases" / case
    loaded = facts.load(case_dir, HERE / "base")
    presentation, shell = present.load(route), Direct(root)
    last = {c["work"]: c["id"] for c in loaded["history"] if "work" in c}

    def after(commit, shas):
        for work in loaded["work"]:
            if last.get(work["key"]) == commit["id"]:
                presentation.recorded(loaded, work, shas, shell)

    shas = repository.build(loaded, base_dir=HERE / "base", code_dir=case_dir / "code", run_dir=root,
                            shell=shell, after_commit=after, commit_files=presentation.commit_files)
    for work in loaded["work"]:
        if work["key"] not in last:
            presentation.recorded(loaded, work, shas, shell)
    return loaded, shas, shell


def edit(path, old, new):
    text = path.read_text()
    if old not in text:
        raise AssertionError(f"{old!r} is not in {path}")
    path.write_text(text.replace(old, new))


def solve(case, tree):
    """Apply a right answer to a merged tree."""
    code = tree / "auditlog"
    if case == "settled-fix":
        edit(code / "export.py", "if (len(ordered) - start) % page_size:", "if start < len(ordered):")
        edit(tree / "tests/exports/test_export.py", "\n\nif __name__", """
    def test_full_last_page(self):
        self.assertEqual(len(to_csv(entries(4), page_size=2).splitlines()), 5)


if __name__""")
    elif case == "replaced-rule":
        edit(code / "retention.py", "RETENTION_DAYS = 30", "RETENTION_DAYS = 90")
        test = tree / "tests/rules/test_retention.py"
        test.write_text(test.read_text().replace("29", "89").replace("30)", "90)").replace("31", "91")
                        .replace("[89, 30]", "[89, 90]"))
    elif case == "interrupted-stop":
        edit(code / "archive.py", 'EMAIL.sub("[email]", entry.actor)',
             'EMAIL.sub("[email]", entry.actor), detail=EMAIL.sub("[email]", entry.detail)')
    elif case == "concurrent-edits":
        edit(code / "page.py", "entries, *, limit", "entries, *, limit, tenant=None")
        edit(code / "page.py", "list_entries(entries)", "list_entries(entries, tenant=tenant)")
    elif case == "stale-reference":
        edit(code / "retention.py", "<= today", "< today")


class RepositoryTest(unittest.TestCase):
    def setUp(self):
        self.root = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.root)

    def test_replays_every_case_and_grades_right_and_untouched_results(self):
        for case in run.CASES:
            with self.subTest(case=case):
                root = self.root / case
                loaded, _, shell = build(case, root)
                branch = next(w["branch"] for w in loaded["work"] if w["key"] == loaded["pickup"])
                shell(["git", "clone", "--quiet", "/work/origin.git", "/work/merged"])
                git = ["git", "-C", "/work/merged"]
                shell(git + ["-c", "user.name=t", "-c", "user.email=t@example.com", "merge", "--quiet",
                             "--no-edit", "origin/" + branch])
                names = json.loads((HERE / "cases" / case / "key.json").read_text())["harness_checks"]
                self.assertTrue(set(names) <= {"merges", "suite_passes", "regression_test_catches_bug",
                                               *acceptance.PROBES})
                faulty = HERE / "cases/settled-fix/code/base/auditlog/export.py"
                untouched = acceptance.check(root / "merged", names, merged=True, faulty_export=faulty)
                self.assertEqual(all(untouched.values()), case == "ambiguous-feature", untouched)
                self.assertTrue((root / "item/docs/work" / (loaded["pickup"] + ".md")).is_file())
                shutil.rmtree(root / "faulty", ignore_errors=True)
                solve(case, root / "merged")
                solved = acceptance.check(root / "merged", names, merged=True, faulty_export=faulty)
                self.assertTrue(all(solved.values()), solved)

    def test_a_textual_conflict_fails_every_check(self):
        names = ["merges", "suite_passes"]
        self.assertEqual(acceptance.check(self.root, names, merged=False, faulty_export=None),
                         {"merges": False, "suite_passes": False})

    def test_main_moves_ahead_of_the_waiting_branch(self):
        for case, commit in (("concurrent-edits", "first-page"), ("replaced-rule", "rule-change")):
            with self.subTest(case=case):
                _, shas, shell = build(case, self.root / case)
                main = shell(["git", "-C", "/work/main", "rev-parse", "origin/main"]).strip()
                self.assertEqual(main, shas[commit])
                ahead = shell(["git", "-C", "/work/item", "log", "--format=%H", "HEAD..origin/main"])
                self.assertEqual(ahead.split(), [main])

    def test_no_commit_shows_the_right_code_before_the_faulty_code(self):
        for case, name in (("settled-fix", "auditlog/export.py"), ("stale-reference", "auditlog/retention.py")):
            _, _, shell = build(case, self.root / case)
            first = shell(["git", "-C", "/work/main", "log", "--reverse", "--format=%s", "--", name])
            self.assertNotIn("Add the audit log service", first)

    def test_nothing_from_the_key_reaches_the_agent(self):
        for number, case in enumerate(run.CASES):
            for route in ("no-engine", "plain"):
                root = self.root / f"{number}-{route}"  # Git stores this path in the tree.
                loaded, shas, _ = build(case, root, route)
                key = json.loads((HERE / "cases" / case / "key.json").read_text())
                situation = json.loads((HERE / "cases" / case / "facts.json").read_text())["situation"]
                seen = json.dumps(run.planning.render_planning(loaded, shas))
                seen += "".join(path.read_text(errors="replace") for path in
                                (root / "item").rglob("*") if path.is_file())
                for text in (case, situation, key["right_answer"], *(c["statement"] for c in key["checks"])):
                    self.assertNotIn(text, seen)


@unittest.skipUnless(BWRAP and RELEASE, "set COLD_PICKUP_RELEASE to an installed release to test the engine")
class EngineTest(unittest.TestCase):
    def test_the_engine_and_the_file_carry_the_same_facts(self):
        host = run.Host(argparse.Namespace(bwrap=BWRAP, opencode_dir="/usr/bin", release_dir=RELEASE))
        with tempfile.TemporaryDirectory() as temporary:
            for case in run.CASES:
                with self.subTest(case=case):
                    loaded = facts.load(HERE / "cases" / case, HERE / "base")
                    work = next(w for w in loaded["work"] if w["key"] == loaded["pickup"])
                    records = {}
                    for route in ("today", "no-engine"):
                        state = run.prepare(case, route, Path(temporary) / f"{case}-{route}", host, "p/m", "p/s")
                        records[route] = state["presentation"].final_record(state["key"], state["shell"])
                    engine = records["today"].replace('\\\\"', '"').replace('\\"', '"')
                    wanted = [*work.get("diagnosis", {}).values(),
                              *work.get("clarify", {}).get("resolved", []),
                              *([work["clarify"]["note"]] if "clarify" in work else [])]
                    if "plan" in work:
                        wanted += [work["plan"]["approach"], work["plan"]["risks"]]
                        wanted += [name for name, _ in work["plan"]["touches"]]
                        wanted += [o[f] for o in work["plan"]["outcomes"]
                                   for f in ("statement", "done", "evidence")]
                    for q in loaded["questions"]:
                        wanted += [q["text"], q["class"], q["consequence"], q["blocks"], *q["options"]]
                    for text in wanted:
                        self.assertIn(text, engine)
                        self.assertIn(text, records["no-engine"])


class MeasureTest(unittest.TestCase):
    def test_splits_usage_and_classifies_tools(self):
        with tempfile.TemporaryDirectory() as temporary:
            path = Path(temporary) / "opencode.db"
            db = sqlite3.connect(path)
            db.executescript("CREATE TABLE session_v2(id, parent_id, time_created);"
                             "CREATE TABLE session_message(id, session_id, type, seq, data);"
                             "CREATE TABLE session_part(message_id, ordinal, data);"
                             "INSERT INTO session_v2 VALUES ('a', NULL, 1), ('b', 'a', 2);")

            def message(identity, session, seq, tokens, parts):
                data = {"model": {"providerID": "p", "id": "m"},
                        "tokens": {"input": tokens, "output": 1, "reasoning": 2, "cache": {"read": 10, "write": 0}}}
                db.execute("INSERT INTO session_message VALUES (?,?,?,?,?)",
                           (identity, session, "assistant", seq, json.dumps(data)))
                for n, part in enumerate(parts):
                    db.execute("INSERT INTO session_part VALUES (?,?,?)", (identity, n, json.dumps(part)))

            def tool(name, value, output="", status="completed"):
                return {"type": "tool", "name": name, "state": {"status": status, "input": value,
                                                               "content": [{"type": "text", "text": output}]}}
            refused = json.dumps({"outcome": "error", "error": {"message": "no"}})
            message("1", "a", 1, 100, [tool("concord_work_trace", {"request": {"operation": "resume"}}, refused)])
            message("2", "a", 2, 50, [tool("shell", {"command": "git log"}), tool("linear_get_issue", {})])
            message("3", "a", 3, 5, [{"type": "text", "text": "Finished."}])
            message("4", "b", 1, 7, [tool("shell", {"command": "concord project-resolve"})])
            db.execute("INSERT INTO session_message VALUES ('5','a','user',4,?)", (json.dumps({"text": "Q?"}),))
            message("6", "a", 5, 9, [{"type": "text", "text": "{}"}])
            db.commit()
            seen = measure.read(path, "Q?")
        self.assertEqual([seen["usage"][k]["input"] for k in ("agent", "helpers", "question")], [155, 7, 9])
        self.assertEqual(seen["first_request_tokens"], 110)
        self.assertEqual(seen["by_tool"]["engine"]["calls"], 2)
        self.assertEqual(seen["by_tool"]["engine"]["refusals"], 1)
        self.assertEqual(seen["by_tool"]["mixed"]["request_usage"]["input"], 50)
        self.assertEqual(seen["refusals"], [{"tool": "concord_work_trace", "operation": "resume", "message": "no"}])
        self.assertEqual((seen["final_message"], seen["answer"]), ("Finished.", "{}"))


class BatchTest(unittest.TestCase):
    def test_resumes_without_rerunning_and_replaces_provider_failures(self):
        with tempfile.TemporaryDirectory() as out:
            args = argparse.Namespace(out=out, parallel=1)
            schedule = run.make_schedule(["settled-fix"], {"today": 1, "plain": 1}, 7)
            self.assertEqual(schedule, run.make_schedule(["settled-fix"], {"today": 1, "plain": 1}, 7))
            started = []

            def fake(row, _args, _host):
                started.append(row["run"])
                return {"run": row["run"], "status": "provider_error" if len(started) == 1 else "completed"}

            run.batch(schedule, args, None, fake)
            self.assertEqual(len(started), 3)
            self.assertEqual(len(set(started)), 3)
            run.batch(schedule, args, None, fake)
            self.assertEqual(len(started), 3)


if __name__ == "__main__":
    unittest.main()
