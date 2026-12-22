"""The trial routes, added to the cold-pickup runner without a change to it.

``CORE_DIRECTION_RELEASE_COPY`` may name a copy of the installed release. A run then mounts that copy at
the installed path, so an upgrade of the host during a batch does not change the later runs.
"""

import json
import os
import re
import sys
import types
from pathlib import Path

from . import texts

HERE = Path(__file__).resolve().parent
MOUNT = "/opt/core_direction"
ROUTES = ("evolve", "rebuild")
HISTORY = "named-predecessor"  # Today, plus one line in a law that says which law it replaced.


def contract(facts, work, law):
    plan = work["plan"]
    return {"kind": "contract", "outcomes": [{k: o[k] for k in ("id", "statement", "done", "evidence")}
                                             for o in plan["outcomes"]],
            "approach": plan["approach"], "paths": [{"path": path, "role": role} for path, role in plan["touches"]],
            "risks": plan["risks"], "laws": law, "reason": "The plan is clear and nothing blocks it."}


def changes(route, facts, work, shas, laws):
    """The facts that today's presentation stores for a work item, as batches of changes."""
    issue = "https://linear.app/ledgerline/issue/" + work["key"]
    yield [{"kind": "problem", "title": work["title"], "type_of_work": work["kind"],
            "task": "\n\n".join(["Problem: " + work["problem"], "Affects: " + work["affects"],
                                 "End state:\n" + "\n".join("- " + s for s in work["end_state"])]),
            "issue_uuid": work["uuid"], "issue_url": issue}]
    if work["stage"] == "captured":
        return
    batch = [{"kind": "type", "type": work["type"], "reason": work["problem"]}] if route == "evolve" else []
    if "diagnosis" in work:
        batch.append({"kind": "diagnosis", **work["diagnosis"]})
    batch += [{"kind": "clarified", **work["clarify"]}, contract(facts, work, laws)]
    batch += [{"kind": "question", "id": q["id"], "text": q["text"], "options": q["options"],
               "who_answers": facts["people"][q["owner"]], "for_operator": q["owner"] == "mira",
               "approval_class": q["class"], "consequence": q["consequence"], "blocks": q["blocks"]}
              for q in facts["questions"] if q["id"] in work["questions"]]
    yield batch
    if work["stage"] == "planned":
        return
    # Today's evidence entry holds a commit and nothing about what was proven.
    yield from ([{"kind": "evidence", "commit": shas[e["commit"]]}]
                for e in facts.get("evidence", []) if e["work"] == work["key"])
    if work["stage"] == "implemented":
        review = work["review"]
        yield [{"kind": "review", "scope": "part", "reviewer": "concord-review", "result": review["result"],
                "commit": shas[review["commit"]], "link": "task:ses_earlier_review", "note": review["note"]}]


def presentation(route):
    from cold_pickup.present import law, today
    module = types.ModuleType("cold_pickup.present." + route)
    module.NAME, module.USES_CONCORD, module.USES_ENGINE = route, True, False
    module.commit_files, module.record_sentence = law.commit_files, today.record_sentence

    def call(shell, mode, name, arguments):
        output = shell(["python3", f"{MOUNT}/{route}.py", mode, name], stdin=json.dumps(arguments))
        return json.loads(output)

    def recorded(facts, work, shas, shell):
        if not getattr(shell, "bootstrapped", False):
            if route == "evolve":
                today.bootstrap(today.Engine(shell))
            else:
                shell(["python3", f"{MOUNT}/rebuild.py", "mode", "on"])
            shell.bootstrapped = True
        if work["stage"] == "merged":
            return
        seen = 0
        laws = law.law_ids_at(facts, work, shas)
        if work["key"] == facts["pickup"] and work["stage"] != "captured":
            shell.rules_at_pickup = laws
        for batch in changes(route, facts, work, shas, laws):
            seen = call(shell, "seed", "concord_work_record",
                        {"key": work["key"], "seen": seen, "changes": batch})["version"]

    def final_record(key, shell, commit):
        answer = call(shell, "call", "concord_work_get", {"key": key})
        # As in today's presentation: a rule that was there at pickup is the earlier agent's statement.
        answer["rules_in_contract"] = {"at_pickup": getattr(shell, "rules_at_pickup", []),
                                       "at_end": answer["record"].get("contract", {}).get("laws", [])}
        return json.dumps(answer, indent=1, ensure_ascii=False)

    module.recorded, module.final_record = recorded, final_record
    return module


def with_all_facts(render):
    """Add two facts that the baseline's record file left out: the kind of work and the contract's rules."""
    from cold_pickup.present import law

    def rendered(facts, work, shas):
        text = render(facts, work, shas).replace("\n- Type: ", f"\n- Kind: {work['kind']}\n- Type: ", 1)
        if work["stage"] == "captured":
            return text
        return text + "\n## Rules that the contract names\n\n" + "".join(
            f"- {identifier}\n" for identifier in law.law_ids_at(facts, work, shas))

    return rendered


def with_refusals(refusal):
    """Count a refusal of a prototype, which is plain text, like one of the engine."""
    def found(name, state, output):
        message = refusal(name, state, output)
        if message is None and name.startswith("concord_") and output.startswith("Refused: "):
            return output.removeprefix("Refused: ")
        return message

    return found


def history_presentation():
    from cold_pickup.present import law, today
    module = types.ModuleType("cold_pickup.present." + HISTORY)
    module.__dict__.update({k: v for k, v in vars(today).items() if not k.startswith("__")})
    module.NAME = HISTORY

    def commit_files(facts, commit):
        files = law.commit_files(facts, commit)
        if "rule_change" in commit:
            path, old = law.path(commit["rule_change"]["to"]), law.LAW_IDS[commit["rule_change"]["from"]]
            status = "- **Status:** Accepted\n"
            if files[path].count(status) != 1:
                raise ValueError(f"{path} has no status line")
            files[path] = files[path].replace(status, f"{status}- **Replaces:** {old}\n")
        return files

    module.commit_files = commit_files
    return module


def install():
    """Teach the runner the routes. Return the runner module."""
    from cold_pickup import measure, packet, present, run
    from cold_pickup.present import record_file
    if ROUTES[0] in present.ROUTES:
        return run
    for route in ROUTES:
        present.ROUTES[route] = route
        sys.modules["cold_pickup.present." + route] = presentation(route)
    present.ROUTES[HISTORY] = HISTORY
    sys.modules["cold_pickup.present." + HISTORY] = history_presentation()
    record_file.render = with_all_facts(record_file.render)
    measure.refusal = with_refusals(measure.refusal)
    packet.REPLACEMENTS = ((re.escape(MOUNT) + r"[^\s\"'`<>]*", "[system path]"),
                           (r"(?i)core_direction\w*(?:=[\w-]*)?|\b(?:evolve|rebuild)\.py\b", "[system name]"),
                           *packet.REPLACEMENTS)
    host_config, base_argv = run.host_config, run.Host.argv
    copy = os.environ.get("CORE_DIRECTION_RELEASE_COPY")

    def argv(self, run_dir, route, command, extra=()):
        return pinned(routed(self, run_dir, route, command, extra), self.release_dir)

    def pinned(argv, release):
        mount = ["--ro-bind", str(release), str(release)]
        at = next((n for n in range(len(argv) - 2) if argv[n:n + 3] == mount), None)
        if copy and at is not None:
            argv[at + 1] = copy
        return argv

    def routed(self, run_dir, route, command, extra):
        if route not in ROUTES:
            return base_argv(self, run_dir, "today" if route == HISTORY else route, command, extra)
        mounts = ("--ro-bind", str(HERE), MOUNT, "--setenv", "CORE_DIRECTION_ROUTE", route,
                  "--setenv", "PYTHONDONTWRITEBYTECODE", "1")
        # The engine's own route brings its binary. The rebuilt store needs none of the release.
        return base_argv(self, run_dir, "today" if route == "evolve" else "plain", command, (*mounts, *extra))

    def configured(route, host, run_dir, model, small_model):
        source = types.SimpleNamespace(release_dir=copy or host.release_dir)
        config = host_config(route, source, run_dir, model, small_model)
        target = run_dir / "config/opencode"
        if "plugins" in config:
            config["plugins"] = [f"file://{host.release_dir}/adapter/opencode"]
            (target / "opencode.json").write_text(json.dumps(config, indent=2) + "\n")
        if route in ROUTES:
            texts.apply(route, target)
            config["plugins"] = [f"file://{MOUNT}/plugin"]
            (target / "opencode.json").write_text(json.dumps(config, indent=2) + "\n")
        return config

    run.Host.argv, run.host_config = argv, configured
    return run


if __name__ == "__main__":
    sys.exit(install().main())
