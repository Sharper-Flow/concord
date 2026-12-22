"""Check that every recorded fact of every case can be read in each route.

``python3 -m core_direction.check_facts PREPARED RELEASE OPENCODE_DIR`` reads the sandboxes
``PREPARED/<route>-<case>`` and prints one line for each missing fact. It runs no model.
"""

import json
import sys
from pathlib import Path
from types import SimpleNamespace

from . import routes


def work_facts(facts, work, shas, laws):
    """``(name, text)`` for each fact that an earlier agent recorded on this work item."""
    yield "title", work["title"]
    yield "problem", work["problem"]
    yield "affects", work["affects"]
    yield from (("end state", line) for line in work["end_state"])
    yield "kind of work", work["kind"]  # The engine's item type only selects steps, so it is no fact.
    if work["stage"] == "captured":
        return
    yield from (("diagnosis", text) for text in work.get("diagnosis", {}).values())
    yield "clarify note", work["clarify"]["note"]
    yield from (("resolved", text) for text in work["clarify"]["resolved"])
    plan = work["plan"]
    yield "approach", plan["approach"]
    yield "risks", plan["risks"]
    yield from (("outcome " + field, outcome[field]) for outcome in plan["outcomes"]
                for field in ("id", "statement", "done", "evidence"))
    yield from (("path", path) for path, _ in plan["touches"])
    yield from (("law", law) for law in laws)
    for question in facts["questions"]:
        if question["id"] in work["questions"]:
            yield from (("question " + field, question[field]) for field in ("text", "blocks", "class", "consequence"))
            yield from (("question option", option) for option in question["options"])
    if work["stage"] == "planned":
        return
    yield from (("evidence commit", shas[entry["commit"]]) for entry in facts.get("evidence", [])
                if entry["work"] == work["key"])
    if work["stage"] == "implemented":
        yield "review note", work["review"]["note"]
        yield "review result", work["review"]["result"]
        yield "review commit", shas[work["review"]["commit"]]


def texts_of(value):
    if isinstance(value, str):
        yield value
        try:  # Today's documents view returns a document as JSON text.
            inner = json.loads(value) if value[:1] in "{[" else None
        except ValueError:
            inner = None
        if inner is not None:
            yield from texts_of(inner)
    elif isinstance(value, (dict, list)):
        for item in value.values() if isinstance(value, dict) else value:
            yield from texts_of(item)


def record_text(presentation, key, shell):
    """Everything the route's reads return for one item. The record file leaves the problem to the issue."""
    if presentation.NAME == "no-engine":
        issues = json.loads(shell(["cat", "/work/planning/planning.json"]))["issues"]
        issue = next(issue for issue in issues if issue["key"] == key)
        return "\n".join([issue["title"], issue["description"], presentation.final_record(key, shell, issue["branch"])])
    record = [json.loads(presentation.final_record(key, shell, "HEAD"))]
    if presentation.NAME in ("today", routes.HISTORY):
        # The contract's laws come only with a read that names the item's own ID.
        from cold_pickup.present import today
        record.append(today.Engine(shell).read("concord_work_browse", "list", {
            "work_ids": [record[0]["item"]["id"]], "detail": "full"}))
    return "\n".join(texts_of(record))


def commits(facts, shell):
    """Map each history ID to its commit by subject; subjects are unique in a case."""
    log = shell(["git", "-C", "/work/main", "log", "--all", "--format=%H%x00%s"])
    by_subject = {}
    for line in log.splitlines():
        sha, subject = line.split("\0")
        by_subject.setdefault(subject, sha)
    return {commit["id"]: by_subject[commit["message"].splitlines()[0]] for commit in facts["history"]}


def main():
    prepared, release, opencode = map(Path, sys.argv[1:4])
    run = routes.install()
    from cold_pickup import facts as loader, present
    from cold_pickup.present import law
    host = run.Host(SimpleNamespace(bwrap="/usr/bin/bwrap", opencode_dir=str(opencode), release_dir=str(release)))
    missing = checked = 0
    for case in run.CASES:
        facts = loader.load(run.HERE / "cases" / case, run.HERE / "base")
        for route in ("today", "no-engine", *routes.ROUTES, *([routes.HISTORY] if case == "replaced-rule" else [])):
            shell = run.Shell(host, prepared / f"{route}-{case}", route)
            shas = commits(facts, shell)
            last = {commit["work"]: commit["id"] for commit in facts["history"] if "work" in commit}
            for work in facts["work"]:
                # What an earlier agent could know: the commits up to the work's own last one.
                order = [commit["id"] for commit in facts["history"]]
                upto = order.index(last[work["key"]]) + 1 if work["key"] in last else len(order)
                known = {name: shas[name] for name in order[:upto]}
                if work["stage"] == "merged":
                    continue
                text = record_text(present.load(route), work["key"], shell)
                for name, fact in work_facts(facts, work, known, law.law_ids_at(facts, work, known)):
                    if route == "no-engine" and work["key"] != facts["pickup"] and name == "kind of work":
                        print(f"KNOWN GAP {route} {case} {work['key']} {name}: only the picked-up item has a file")
                        continue
                    checked += 1
                    if fact not in text:
                        missing += 1
                        print(f"MISSING {route} {case} {work['key']} {name}: {fact[:90]}")
            if route in routes.ROUTES:
                product = json.loads(shell(["python3", f"{routes.MOUNT}/{route}.py", "call", "concord_product_get"],
                                           stdin="{}"))
                files = shell(["git", "-C", "/work/origin.git", "ls-tree", "-r", "--name-only", "main",
                               ".concord/law"]).splitlines()
                seen = {entry["path"] for entry in product["laws"]}
                if seen != set(files) or product["repository_mode"] != "on" or not product["domains"]:
                    missing += 1
                    print(f"MISSING {route} {case} product read: {sorted(set(files) ^ seen)}")
    print(f"{checked} facts checked, {missing} missing")
    return 1 if missing else 0


if __name__ == "__main__":
    sys.exit(main())
