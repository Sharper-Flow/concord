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
        def mapped(text):
            return re.sub(r"(?<!\w)/work", self.root, text)
        done = subprocess.run([mapped(a) for a in argv], input=stdin and mapped(stdin), text=True,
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
                        records[route] = state["presentation"].final_record(
                            state["key"], state["shell"], state["head"])
                    named = {"settled-fix": ["LG-0001"], "ambiguous-feature": [], "replaced-rule": ["LG-0004"],
                             "interrupted-stop": ["LG-0003"], "concurrent-edits": ["LG-0002"],
                             "stale-reference": ["LG-0005"]}[case]
                    self.assertEqual(json.loads(records["today"])["rules_in_contract"],
                                     {"at_pickup": named, "at_end": named})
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

    def test_a_record_above_the_engine_size_limit_is_read_whole(self):
        host = run.Host(argparse.Namespace(bwrap=BWRAP, opencode_dir="/usr/bin", release_dir=RELEASE))
        loaded = facts.load(HERE / "cases/settled-fix", HERE / "base")
        plan = loaded["work"][0]["plan"]
        plan["outcomes"] = [{"id": f"outcome-{n}", **{field: f"[{field} {n}] " + "界" * 450
                                                      for field in ("statement", "done", "evidence")}}
                            for n in range(16)]
        original, facts.load = facts.load, lambda *_: loaded
        self.addCleanup(setattr, facts, "load", original)
        with tempfile.TemporaryDirectory() as temporary:
            state = run.prepare("settled-fix", "today", Path(temporary) / "run", host, "p/m", "p/s")
            record = state["presentation"].final_record(state["key"], state["shell"], state["head"])
        documents = json.dumps(json.loads(record)["documents"])
        self.assertGreater(len(documents), 51200)  # The engine's limit for one result.
        self.assertEqual([marker for n in range(16) for marker in (f"[statement {n}]", f"[done {n}]", f"[evidence {n}]")
                          if marker not in documents], [])


class MeasureTest(unittest.TestCase):
    def test_splits_usage_and_classifies_tools(self):
        with tempfile.TemporaryDirectory() as temporary:
            path = Path(temporary) / "opencode.db"
            db = sqlite3.connect(path)
            db.executescript("CREATE TABLE session_v2(id, parent_id, time_created, model, tokens_input, tokens_output,"
                             " tokens_reasoning, tokens_cache_read, tokens_cache_write);"
                             "CREATE TABLE session_message(id, session_id, type, seq, data, time_created);"
                             "CREATE TABLE session_part(message_id, ordinal, data);"
                             "INSERT INTO session_v2 VALUES ('a', NULL, 1, NULL, 264, 5, 10, 50, 0),"
                             " ('b', 'a', 2, NULL, 10, 2, 4, 20, 0);")

            def message(identity, session, seq, tokens, parts, at=0):
                data = {"model": {"providerID": "p", "id": "m"},
                        "tokens": {"input": tokens, "output": 1, "reasoning": 2, "cache": {"read": 10, "write": 0}}}
                db.execute("INSERT INTO session_message VALUES (?,?,?,?,?,?)",
                           (identity, session, "assistant", seq, json.dumps(data), at))
                for n, part in enumerate(parts):
                    db.execute("INSERT INTO session_part VALUES (?,?,?)", (identity, n, json.dumps(part)))

            def tool(name, value, output="", status="completed"):
                return {"type": "tool", "name": name, "state": {"status": status, "input": value,
                                                               "content": [{"type": "text", "text": output}]}}
            refused = json.dumps({"outcome": "error", "error": {"message": "no"}})
            message("1", "a", 1, 100, [tool("concord_work_trace", {"request": {"operation": "resume"}}, refused)])
            message("2", "a", 2, 50, [tool("shell", {"command": "git log"}), tool("linear_get_issue", {})])
            message("3", "a", 3, 5, [{"type": "text", "text": "Finished."}])
            message("4", "b", 1, 7, [tool("shell", {"command": "cd x && concord project-resolve"}),
                                 tool("shell", {"command": "grep concord x; git commit -m 'use concord now'"},
                                      "x" * 2000 + "OK")])
            db.execute("INSERT INTO session_message VALUES ('0','a','idle',4,?,0)",
                       (json.dumps({"outcome": "succeeded"}),))
            db.execute("INSERT INTO session_message VALUES ('5','a','user',5,?,10)", (json.dumps({"text": "Q?"}),))
            message("6", "a", 6, 9, [{"type": "text", "text": "{}"}], at=11)
            message("7", "b", 2, 3, [], at=12)
            db.commit()
            seen = measure.read(path, "Q?")
        self.assertEqual([seen["usage"][k]["input"] for k in ("agent", "helpers", "question")], [255, 7, 12])
        self.assertEqual(seen["usage"]["agent"]["requests"], 3)  # 100 tokens were billed without a message.
        self.assertEqual(seen["ended"], {"outcome": "succeeded"})
        self.assertTrue(seen["commands"][-1]["outcome"].endswith("OK"))
        self.assertEqual(seen["by_tool"]["engine"]["request_usage"]["by_model"]["p/m"]["input"], 100)
        self.assertEqual(seen["first_request_tokens"], 110)
        self.assertEqual(seen["by_tool"]["engine"]["calls"], 2)
        self.assertEqual(seen["by_tool"]["engine"]["refusals"], 1)
        self.assertEqual(seen["by_tool"]["mixed"]["request_usage"]["input"], 57)
        self.assertEqual(seen["refusals"], [{"tool": "concord_work_trace", "operation": "resume", "message": "no"}])
        self.assertEqual((seen["final_message"], seen["answer"]), ("Finished.", "{}"))


class JudgedTest(unittest.TestCase):
    """What an agent did with Git decides which commit counts."""

    def setUp(self):
        self.root = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.root)
        self.loaded, _, self.shell = build("settled-fix", self.root)
        self.item = self.root / "item"
        self.state = {"branch": "fix/led-11", "head": self.git("rev-parse", "HEAD"), "key": "LED-11",
                      "main": self.git("rev-parse", "origin/main"), "shell": self.shell,
                      "presentation": present.load("plain"), "planning": json.dumps({"issues": []})}
        (self.root / "planning").mkdir()
        (self.root / "planning/planning.json").write_text(self.state["planning"])
        original, run.Shell = run.Shell, lambda host, root, route: Direct(root)
        self.addCleanup(setattr, run, "Shell", original)

    def git(self, *argv):
        return self.shell(["git", "-C", str(self.item), *argv]).strip()

    def commit(self, name, text="x"):
        (self.item / name).write_text(text)
        self.git("add", name)
        self.git("commit", "-qm", name)
        return self.git("rev-parse", "HEAD")

    def judged(self):
        return run.judged(self.state, self.shell)

    def test_picks_the_commit_that_holds_the_work(self):
        self.assertEqual(self.judged()[::2], (self.state["head"], "pushed"))
        first = self.commit("one")
        self.assertEqual(self.judged()[::2], (first, "not pushed"))
        self.git("push", "-q", "origin", "HEAD:fix/led-11")
        self.assertEqual(self.judged()[::2], (first, "pushed"))
        self.git("checkout", "-q", "--detach")
        second = self.commit("two")
        self.assertEqual(self.judged()[::2], (second, "not pushed"))
        self.git("branch", "-qD", "fix/led-11")
        self.assertEqual(self.judged()[::2], (second, "not pushed"))
        self.git("reset", "-q", "--hard", self.state["head"])
        self.commit("three")
        self.assertEqual(self.judged()[::2], (first, "diverged"))

    def test_a_rebased_branch_that_was_never_pushed_counts(self):
        self.git("commit", "-q", "--amend", "-m", "rewritten")
        self.assertEqual(self.judged()[::2], (self.git("rev-parse", "HEAD"), "not pushed"))

    def test_accepts_a_detached_commit_and_reports_main_and_loose_edits(self):
        self.git("checkout", "-q", "--detach")
        solve("settled-fix", self.item)
        self.git("commit", "-qam", "fix")
        item, main, _ = self.judged()
        self.assertTrue(all(run.accept("settled-fix", item, main, self.root, None).values()))
        self.assertFalse((self.root / "acceptance").exists())
        record = self.item / "docs/work/LED-11.md"
        record.write_text("LOOSE")
        self.git("push", "-q", "origin", "HEAD:main")
        item, main, _ = self.judged()
        left = run.outcome(self.state, self.root, item, main)
        self.assertNotIn("LOOSE", left["record"])
        self.assertIn("--- PUSHED TO main ---", left["diff"])
        self.assertIn("+LOOSE", left["diff"].split("--- NOT COMMITTED ---")[1])

    def test_a_refused_merge_and_an_endless_loop_fail_the_checks(self):
        self.git("checkout", "-q", "--orphan", "other")
        self.git("commit", "-qm", "unrelated")
        checks = run.accept("settled-fix", self.git("rev-parse", "HEAD"), self.state["main"], self.root, None)
        self.assertFalse(checks["merges"])
        seconds, acceptance.SECONDS = acceptance.SECONDS, 1
        self.addCleanup(setattr, acceptance, "SECONDS", seconds)
        edit(self.item / "auditlog/export.py", "    out = io.StringIO()", "    while True: pass")
        self.assertEqual(acceptance.check(self.item, ["export_complete"], merged=True, faulty_export=None),
                         {"export_complete": False})


class EndingTest(unittest.TestCase):
    def test_separates_the_route_from_what_cut_it_off(self):
        def status(code, outcome=None, error=None, requests=1):
            seen = measure.blank()
            seen["usage"]["agent"]["requests"] = requests
            seen["ended"] = {"outcome": outcome, "error": error} if outcome else {}
            return run.ending(code, seen)[0]
        self.assertEqual(status(0, "succeeded"), "completed")
        self.assertEqual(status(1, "failed", {"message": "Prompt is too long"}), "completed")
        self.assertEqual(status(1, "failed", {"message": "Too many requests"}), "interrupted")
        self.assertEqual(status(137, "succeeded"), "interrupted")
        self.assertEqual(status(0), "interrupted")
        self.assertEqual(status(None, "succeeded"), "timeout")
        self.assertEqual(status(None, requests=0), "provider_error")
        seen = measure.blank()
        seen["usage"]["agent"]["requests"], seen["ended"] = 1, {"outcome": "succeeded"}
        self.assertEqual(run.ending(0, seen), ("completed", ""))
        self.assertEqual(run.ending(1, seen), ("completed", "the host exited with code 1"))


class BatchTest(unittest.TestCase):
    def test_two_cut_off_runs_in_a_row_stop_the_batch(self):
        with tempfile.TemporaryDirectory() as out:
            args, started = argparse.Namespace(out=out, parallel=1), []
            schedule = run.make_schedule(["settled-fix"], {"today": 3}, 7)

            def refused(row, _args, _host):
                started.append(row["run"])
                return {"run": row["run"], "status": "interrupted"}

            with self.assertRaisesRegex(SystemExit, "two cut-off runs"):
                run.batch(schedule, args, None, refused)
            self.assertEqual(len(started), 2)
            finished = []
            run.batch(schedule, args, None, lambda row, *_: finished.append(row["repeat"]) or
                      {"run": row["run"], "status": "completed"})
            self.assertEqual(sorted(finished), [1, 2, 3])

    def test_names_a_claimed_run_without_an_end(self):
        with tempfile.TemporaryDirectory() as out:
            (Path(out) / "journal.jsonl").write_text('{"event": "claim", "run": "lost"}\n')
            with self.assertRaisesRegex(SystemExit, "lost"):
                run.batch([], argparse.Namespace(out=out, parallel=1), None, None)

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
