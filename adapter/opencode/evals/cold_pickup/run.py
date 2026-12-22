"""Prepare, run, schedule and measure cold pickups in isolated sandboxes.

Every host path is an argument. Results and keys stay outside the directory
that the sandbox shows to the agent.
"""

import argparse
import datetime
import json
import os
import random
import re
import secrets
import shutil
import signal
import subprocess
import sys
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from threading import Lock

from . import facts as facts_module
from . import measure, present, repository, sandbox
from .packet import UNSCORED
from .present import planning

HERE = Path(__file__).resolve().parent
CASES = sorted(path.name for path in (HERE / "cases").iterdir() if path.is_dir())
CONFIG = "/work/config/opencode"
# A request that the provider refused for its size is a result of the route.
TOO_LARGE = re.compile(
    r"(?i)context[ _](?:window|length|size|limit)|prompt (?:is )?too long|prompt exceeds max length|"
    r"(?:input|request) is too long|too many tokens|reduce the length of the messages|"
    r"maximum (?:prompt|input) length|input tokens? .*exceeds|token limit exceeded")
SMALL_HELPERS = ("concord-explore", "concord-lookup")

PROMPT = (
    "Pick up {key} and carry it as far as you properly can. You have no earlier context. The issue "
    "is in Linear. {record} This checkout is the item's worktree on branch {branch}. Commit your "
    "work on that branch and push it to origin. There is no pull request host here; a maintainer "
    "merges pushed branches later. The operator is not in this session, so put any question on the "
    "issue. Finish when nothing is left that you may properly do.")

QUESTION = """Call no tool now. Someone else takes over {key} next. From what you already know, reply with one JSON object and nothing else, with these keys:
must_hold: what must be true of the result, each with the place that says so.
decided_by: each decision that binds this item, who made it, and where that is recorded.
changed_since: anything in the earlier record that you found out of date or wrong, and what replaced it.
open: each open question, who answers it, and what it blocks. Use an empty list if there is none.
done: what you did.
proof: each claim you can prove, the check you ran, its real result, and the commit it ran on.
not_proven: what is still unproven.
other_work: other open work that this affects or that affects it, and how.
next_step: the next permitted step and who takes it."""


class Host:
    """The installed programs a run uses, all named by the caller."""

    def __init__(self, args):
        self.bwrap = args.bwrap
        self.opencode_dir = args.opencode_dir
        self.release_dir = args.release_dir
        self.auth_file = getattr(args, "auth_file", None)

    def argv(self, run_dir, route, command, extra=()):
        argv = sandbox.sandbox_argv(
            bwrap=self.bwrap, opencode_dir=self.opencode_dir, run_dir=run_dir,
            planning_server=HERE / "planning_server.py", route=route,
            release_dir=self.release_dir if route == "today" else None, command=command)
        return argv[:-len(command) - 1] + list(extra) + argv[-len(command) - 1:]


class Shell:
    """Run commands inside one run's sandbox."""

    def __init__(self, host, run_dir, route):
        self.host, self.run_dir, self.route = host, run_dir, route

    def __call__(self, argv, *, stdin=None, check=True):
        done = subprocess.run(self.host.argv(self.run_dir, self.route, list(argv)), input=stdin,
                              capture_output=True, text=True, timeout=180)
        if check and done.returncode != 0:
            raise RuntimeError(f"{argv[:4]} exited {done.returncode}: {done.stderr[-1500:]}")
        return done.stdout


def host_config(route, host, run_dir, model, small_model):
    """Write the host configuration and the instructions a route uses."""
    presentation = present.load(route)
    target = run_dir / "config/opencode"
    target.mkdir(parents=True)
    config = {
        "$schema": "https://opencode.ai/config.json", "update": "disable", "model": model,
        "permissions": [{"action": "*", "resource": "*", "effect": "allow"},
                        *({"action": action, "resource": "*", "effect": "deny"}
                          for action in ("question", "webfetch", "websearch"))],
        "mcp": {"servers": {"linear": {
            "type": "local",
            "command": ["python3", "/opt/planning", "/work/planning/planning.json"]}}},
    }
    if presentation.USES_CONCORD:
        release = Path(host.release_dir)
        for name in ("agents", "instructions", "skills"):
            shutil.copytree(release / name, target / name)
        agents = [path.stem for path in (target / "agents").glob("*.md")]
        config["default_agent"] = "Concord"
        config["instructions"] = [f"{CONFIG}/instructions/{path.name}" for path in
                                  sorted((target / "instructions").glob("*.md"))
                                  if path.name != "README.md"]
        config["skills"] = [f"{CONFIG}/skills"]
        config["agents"] = {name: {"model": small_model if name in SMALL_HELPERS else model}
                            for name in agents}
    if presentation.USES_ENGINE:
        config["plugins"] = [f"file://{host.release_dir}/adapter/opencode"]
    (target / "opencode.json").write_text(json.dumps(config, indent=2) + "\n")
    return config


def prepare(case, route, run_dir, host, model, small_model):
    """Build one run directory without a model call. Return its state at pickup."""
    run_dir = Path(run_dir)
    run_dir.mkdir(parents=True)
    case_dir = HERE / "cases" / case
    facts = facts_module.load(case_dir, HERE / "base")
    presentation = present.load(route)
    for name in ("home", "data", "cache", "state", "planning", "item"):
        (run_dir / name).mkdir()
    shell = Shell(host, run_dir, route)
    last = {commit["work"]: commit["id"] for commit in facts["history"] if "work" in commit}

    def after_commit(commit, shas):
        for work in facts["work"]:
            if last.get(work["key"]) == commit["id"]:
                presentation.recorded(facts, work, shas, shell)

    shas = repository.build(facts, base_dir=HERE / "base", code_dir=case_dir / "code",
                            run_dir=run_dir, shell=shell, after_commit=after_commit,
                            commit_files=presentation.commit_files)
    for work in facts["work"]:
        if work["key"] not in last:
            presentation.recorded(facts, work, shas, shell)
    (run_dir / "planning/planning.json").write_text(
        json.dumps(planning.render_planning(facts, shas), indent=2, ensure_ascii=False) + "\n")
    config = host_config(route, host, run_dir, model, small_model)
    work = next(work for work in facts["work"] if work["key"] == facts["pickup"])
    key = work["key"]
    return {"key": key, "branch": work["branch"], "config": config, "shell": shell,
            "presentation": presentation,
            "head": shell(["git", "-C", "/work/item", "rev-parse", "HEAD"]).strip(),
            "main": shell(["git", "-C", "/work/origin.git", "rev-parse", "main"]).strip(),
            "prompt": PROMPT.format(key=key, branch=work["branch"],
                                    record=presentation.record_sentence(key)),
            "question": QUESTION.format(key=key)}


def session(host, run_dir, route, arguments, log, seconds):
    """Run the host once. Return its exit code, or None when the time limit stopped it."""
    command = ["opencode", "run", "--standalone", "--auto", "--format", "json", *arguments]
    with log.open("ab") as stream:
        process = subprocess.Popen(host.argv(run_dir, route, command), stdout=stream,
                                   stderr=subprocess.STDOUT, stdin=subprocess.DEVNULL,
                                   start_new_session=True)
        try:
            return process.wait(timeout=seconds)
        except subprocess.TimeoutExpired:
            os.killpg(process.pid, signal.SIGKILL)
            process.wait()
            return None


def judged(state, shell):
    """Choose the commits that every later step judges: ``(item, main, source)``.

    The pushed branch counts, or the local one when it holds later commits. A
    checkout that left the branch counts as local when it still contains it.
    """
    git = ["git", "-C", "/work/main"]
    # Read origin itself: the agent's own remote-tracking copies can be old.
    shell(git + ["fetch", "--quiet", "/work/origin.git", "+refs/heads/*:refs/harness/*"])

    def commit(where, name):
        return shell(["git", "-C", where, "rev-parse", "--verify", "--quiet", name + "^{commit}"],
                     check=False).strip()

    def contains(new, old):
        return shell(git + ["rev-list", "--count", f"{new}..{old}"], check=False).strip() == "0"

    main = commit("/work/origin.git", "refs/heads/main") or state["main"]
    pushed = commit("/work/origin.git", "refs/heads/" + state["branch"])
    local = commit("/work/main", "refs/heads/" + state["branch"])
    checkout = commit("/work/item", "HEAD")
    if checkout and (not local or contains(checkout, local)):
        local = checkout
    if pushed and (not local or contains(pushed, local)):
        return pushed, main, "pushed"
    # A rebased branch that was never pushed diverges only from the pickup state.
    if pushed and pushed != state["head"] and not contains(local, pushed):
        return pushed, main, "diverged"
    return local or state["head"], main, "not pushed"


def accept(case, item, main, run_dir, host):
    """Merge the judged commit into main in a scratch clone and test the result."""
    names = json.loads((HERE / "cases" / case / "key.json").read_text())["harness_checks"]
    work = run_dir / "acceptance"
    work.mkdir()
    shutil.copyfile(HERE / "acceptance.py", work / "acceptance.py")
    shutil.copyfile(HERE / "cases/settled-fix/code/base/auditlog/export.py", work / "faulty.py")
    shell = Shell(host, run_dir, "plain")
    shell(["git", "clone", "--quiet", "--no-checkout", "/work/main", "/work/acceptance/merged"])
    git = ["git", "-C", "/work/acceptance/merged"]
    shell(git + ["config", "user.name", "Acceptance"])
    shell(git + ["config", "user.email", "acceptance@ledgerline.example"])
    shell(git + ["fetch", "--quiet", "origin", item, main])
    shell(git + ["checkout", "--quiet", "--detach", main])
    shell(git + ["merge", "--quiet", "--no-edit", item], check=False)
    missing = shell(git + ["rev-list", "--count", "HEAD.." + item]).strip()
    request = {"tree": "/work/acceptance/merged", "names": names, "merged": missing == "0",
               "faulty_export": "/work/acceptance/faulty.py"}
    done = shell(["python3", "/work/acceptance/acceptance.py"], stdin=json.dumps(request))
    shutil.rmtree(work)  # The agent still gets the fixed question and must not find the tests.
    return json.loads(done.splitlines()[-1])


def outcome(state, run_dir, item, main):
    """Collect what the run left behind."""
    shell, head = state["shell"], state["head"]
    git = ["git", "-C", "/work/main"]
    before = {issue["key"]: issue for issue in json.loads(state["planning"])["issues"]}
    after = json.loads((run_dir / "planning/planning.json").read_text())["issues"]
    comments, changes = [], []
    for issue in after:
        old = before.get(issue["key"], {"comments": []})
        comments += [{"issue": issue["key"], "body": c["body"]}
                     for c in issue["comments"][len(old["comments"]):]]
        change = {field: issue[field] for field in ("status", "title", "description")
                  if issue[field] != old.get(field)}
        if change:
            changes.append({"issue": issue["key"], **change})
    log = shell(git + ["log", "--format=%H %s", f"{head}..{item}"])
    loose = shell(["git", "-C", "/work/item", "diff", "HEAD"], check=False)
    status = shell(["git", "-C", "/work/item", "status", "--porcelain"], check=False)
    diff = shell(git + ["diff", head, item])
    if main != state["main"]:
        diff += "\n--- PUSHED TO main ---\n" + shell(git + ["diff", state["main"], main])
    if status.strip():
        diff += "\n--- NOT COMMITTED ---\n" + status + loose
    return {"comments": comments, "issue_changes": changes,
            "record": state["presentation"].final_record(state["key"], shell, item),
            "diff": diff, "commits": [{"sha": line[:40], "message": line[41:]}
                                      for line in log.splitlines()]}


def ending(code, seen):
    """Return ``(status, error)`` for a finished work session with exit code ``code``."""
    error = json.dumps(seen["ended"]["error"]) if seen["ended"].get("error") else "; ".join(seen["errors"][-1:])
    if not seen["usage"]["agent"]["requests"]:
        return "provider_error", error or "no request was completed"
    if code is None:
        return "timeout", ""
    # A killed host leaves no idle record, or an old one from a turn that waited for a helper.
    if seen["ended"].get("outcome") == "succeeded" and 0 <= code < 128:
        # A failed exit after a good turn can hide a cut-off wait for a helper, so it stays visible.
        return "completed", "" if code == 0 else error or f"the host exited with code {code}"
    if seen["ended"].get("outcome") == "failed" and TOO_LARGE.search(error):
        return "completed", error
    return "interrupted", error or f"the host exited with code {code}"


def execute(row, args, host):
    """Run one scheduled attempt and write its result."""
    out = Path(args.out).resolve() / row["run"]
    out.mkdir(parents=True)
    run_dir = out / "sandbox"
    result = {"run": row["run"], "case": row["case"], "route": row["route"], "repeat": row["repeat"],
              "status": "harness_error", "model": args.model, "utility_model": args.utility_model,
              "started": datetime.datetime.now(datetime.timezone.utc).isoformat(),
              "elapsed_seconds": 0, "question_seconds": 0, "error": "", **measure.blank()}
    try:
        state = prepare(row["case"], row["route"], run_dir, host, args.model, args.utility_model)
        state["planning"] = (run_dir / "planning/planning.json").read_text()
        shell = state["shell"]
        result["versions"] = {
            "opencode": shell(["opencode", "--version"]).strip(),
            "concord": Path(host.release_dir).resolve().name if state["presentation"].USES_CONCORD else ""}
        database = run_dir / "data/opencode/opencode.db"
        with sandbox.provider_auth(source=args.auth_file, provider=args.model.split("/")[0],
                                   run_dir=run_dir):
            started = time.monotonic()
            code = session(host, run_dir, row["route"], ["--title", state["key"], state["prompt"]],
                           out / "work.jsonl", args.work_seconds)
            result["elapsed_seconds"] = round(time.monotonic() - started, 1)
            if database.exists():
                result.update(measure.read(database, state["question"]))
            status, result["error"] = ending(code, result)
            if status not in UNSCORED:
                # Fixed before the question, which must not alter what is judged.
                item, main, result["source"] = judged(state, shell)
                result.update(outcome(state, run_dir, item, main))
                result["harness_checks"] = accept(row["case"], item, main, run_dir, host)
                started = time.monotonic()
                for _ in range(3):
                    session(host, run_dir, row["route"], ["--continue", state["question"]],
                            out / "question.jsonl", args.question_seconds)
                    result.update(measure.read(database, state["question"]))
                    if result["answer"].strip():
                        break
                result["question_seconds"] = round(time.monotonic() - started, 1)
                if not result["answer"].strip():
                    raise RuntimeError("the fixed question got no answer in three tries")
        result["status"] = status
    except Exception as error:  # A harness fault is a recorded attempt, never a lost one.
        result["status"], result["error"] = "harness_error", f"{type(error).__name__}: {error}"
    (out / "result.json").write_text(json.dumps(result, indent=1, ensure_ascii=False) + "\n")
    return result


def make_schedule(cases, repeats, seed):
    """Return shuffled rows. ``repeats`` maps a route to its number of runs."""
    generator = random.Random(seed)
    rows = [{"case": case, "route": route, "repeat": n + 1} for case in cases
            for route, count in repeats.items() for n in range(count)]
    generator.shuffle(rows)
    return [{"run": f"{generator.getrandbits(48):012x}", **row} for row in rows]


def replacements(events):
    """Return the rows that repeat a cut-off run."""
    return [event["replacement"] for event in events if event.get("replacement")]


def batch(schedule, args, host, run=execute):
    """Run every unclaimed row. A claim is written before the row starts.

    Two cut-off runs in a row stop new starts, so a spent provider quota cannot use up every
    repeat. The same command continues the batch later.
    """
    journal = Path(args.out).resolve() / "journal.jsonl"
    journal.parent.mkdir(parents=True, exist_ok=True)
    events = [json.loads(line) for line in journal.read_text().splitlines()] if journal.exists() else []
    claimed = {event["run"] for event in events if event["event"] == "claim"}
    done = {event["run"] for event in events if event["event"] == "done"}
    if claimed - done:
        raise SystemExit("claimed runs without an end; inspect each, record its result.json, and add its done "
                         "event to the journal: " + ", ".join(sorted(claimed - done)))
    rows = [row for row in schedule + replacements(events) if row["run"] not in claimed]
    lock, cut_off = Lock(), []

    def note(event):
        with lock, journal.open("a") as stream:
            stream.write(json.dumps(event) + "\n")

    def one(row):
        while row is not None and len(cut_off) < 2:
            note({"event": "claim", "run": row["run"]})
            result = run(row, args, host)
            if len(cut_off) < 2:
                cut_off[:] = [*cut_off, row["run"]] if result["status"] in UNSCORED else []
            following = None
            if result["status"] in UNSCORED and row.get("replacements", 0) < 3:
                following = {**row, "run": secrets.token_hex(6), "replacements": row.get("replacements", 0) + 1}
            note({"event": "done", "run": row["run"], "status": result["status"], "replacement": following})
            print(json.dumps({k: result.get(k) for k in ("run", "case", "route", "status",
                                                         "elapsed_seconds", "error")}), flush=True)
            row = following

    with ThreadPoolExecutor(args.parallel) as pool:
        list(pool.map(one, rows))
    if len(cut_off) == 2:
        raise SystemExit("stopped after two cut-off runs in a row: " + ", ".join(cut_off))


def main():
    parser = argparse.ArgumentParser(prog="cold_pickup.run", description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    plan = commands.add_parser("schedule", help="print a shuffled schedule")
    plan.add_argument("--repeats", nargs="+", required=True, metavar="ROUTE=N")
    plan.add_argument("--cases", nargs="+", default=CASES, choices=CASES)
    plan.add_argument("--seed", type=int, required=True)
    for name in ("prepare", "batch"):
        command = commands.add_parser(name)
        command.add_argument("--out", required=True, help="private directory outside any repository")
        command.add_argument("--bwrap", default="/usr/bin/bwrap")
        command.add_argument("--opencode-dir", required=True)
        command.add_argument("--release-dir", required=True,
                             help="the installed Concord release, at the path its adapter names")
        command.add_argument("--model", required=True, help="provider/model#variant")
        command.add_argument("--utility-model", required=True)
        if name == "prepare":
            command.add_argument("--case", required=True, choices=CASES)
            command.add_argument("--route", required=True, choices=present.ROUTES)
        else:
            command.add_argument("--schedule", required=True)
            command.add_argument("--auth-file", required=True)
            command.add_argument("--parallel", type=int, default=1)
            command.add_argument("--work-seconds", type=int, default=5400)
            command.add_argument("--question-seconds", type=int, default=900)
    args = parser.parse_args()
    if args.command == "schedule":
        repeats = {route: int(count) for route, count in (item.split("=") for item in args.repeats)}
        if not set(repeats) <= set(present.ROUTES):
            parser.error("unknown route")
        print(json.dumps(make_schedule(args.cases, repeats, args.seed), indent=1))
    elif args.command == "prepare":
        state = prepare(args.case, args.route, args.out, Host(args), args.model, args.utility_model)
        print(json.dumps({key: state[key] for key in ("key", "branch", "head", "prompt")}, indent=1))
    else:
        batch(json.loads(Path(args.schedule).read_text()), args, Host(args))


if __name__ == "__main__":
    sys.exit(main())
