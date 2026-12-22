"""Exercise replacement designs on deterministic, disposable Git repositories."""

import argparse
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile

from . import law_designs as law


ROOT = "product-root:ledgerline"
R1, R2, R9 = "LG-0002", "LG-0004", "LG-0010"
FIXED_ENV = {
    "GIT_AUTHOR_NAME": "Actor", "GIT_AUTHOR_EMAIL": "law@invalid.test",
    "GIT_COMMITTER_NAME": "Actor", "GIT_COMMITTER_EMAIL": "law@invalid.test",
    "GIT_AUTHOR_DATE": "2000-01-01T00:00:00Z",
    "GIT_COMMITTER_DATE": "2000-01-01T00:00:00Z",
    "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": "/dev/null",
}


def write(path, content):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content, encoding="utf-8")


def law_path(repo, identifier, history=False, filename=None):
    tier = "decisions" if identifier in ("LG-0001", "LG-0003", "LG-0009", "LG-0005") else "specs"
    root = law.HISTORY_ROOT if history else law.LAW_ROOT
    return repo / root / tier / (filename or identifier + ".md")


def document(identifier, statement, **extra):
    metadata = {
        "id": identifier, "title": "Synthetic law " + identifier,
        "authority": {"tier": "derived"}, "home_domain_id": ROOT,
        "applies_to_domain_ids": [], "product_wide_rationale": "Applies to the product.",
        **extra,
    }
    body = (f"# {identifier}\n\n{statement}\n\nDecided by: Ledgerline operator\n"
            "Date: 2000-01-01\nReason: Improve audit coverage.\n"
            "Rejected alternative: Keep the shorter period.\n")
    return "---\n" + json.dumps(metadata, sort_keys=True, indent=2) + "\n---\n" + body


def put(repo, identifier, statement, history=False, filename=None, **extra):
    write(law_path(repo, identifier, history, filename), document(identifier, statement, **extra))


def commit(repo, message="change"):
    law.git(repo, "add", "-A")
    law.git(repo, "commit", "-q", "--no-gpg-sign", "-m", message)
    return law.git(repo, "rev-parse", "HEAD").decode().strip()


def init(repo, design):
    repo.mkdir(parents=True)
    law.git(repo, "init", "-q", "-b", "main")
    registry = {"schema_version": "1.0", "product_key": "ledgerline",
                "root_domain_id": ROOT,
                "domains": [{"domain_id": ROOT, "name": "Ledgerline",
                             "purpose": "Maintain the ledger.", "status": "current",
                             "architecture_relations": []}]}
    write(repo / ".concord/docs/knowledge/domain-registry.json", json.dumps(registry))
    extra = {"status": "current"} if design == "status-in-place" else {}
    put(repo, "LG-0001", "Decision: retain audit entries for 30 full days.", **extra)
    put(repo, R1, "Audit entries are kept for 30 full days.", **extra)
    put(repo, "LG-0009", "Decision: exports are complete.", **extra)
    put(repo, R9, "Exports are complete.", **extra)
    return commit(repo, "initial law")


def replace(repo, design, days=90, decision="LG-0003", rule=R2, filename=None, reworded=""):
    for old, new, statement in (
        ("LG-0001", decision, f"Decision: retain audit entries for {days} full days."),
        (R1, rule, f"Audit entries are kept for {days} full days."),
    ):
        old_path = law_path(repo, old)
        if design == "status-in-place":
            text = old_path.read_text().replace('"status": "current"', '"status": "superseded",\n  "superseded_by": "' + new + '"')
            write(old_path, text)
            extra = {"status": "current", "supersedes": old}
        elif design == "history-folder":
            text = old_path.read_text().replace('  "title":', '  "superseded_by": "' + new + '",\n  "title":')
            old_path.unlink()
            write(law_path(repo, old, history=True), text)
            extra = {"supersedes": old}
        else:
            old_path.unlink()
            extra = {"replaces": old} if design == "named-predecessor" else {}
        put(repo, new, statement + reworded, filename=filename if old == R1 else None, **extra)
    return commit(repo, "change\n\nReason: Better audit coverage.")


def reset(repo, commit_id):
    law.git(repo, "reset", "--hard", "-q", commit_id)


def faults(repo, commit_id, design, base):
    tree = law.check(repo, commit_id, design)
    with_base = law.check(repo, commit_id, design, base)
    old = set(law.current(repo, base, design))
    now = set(law.current(repo, commit_id, design))
    return {"tree": tree, "additional_with_base": sorted(set(with_base) - set(tree)),
            "removed_ids": sorted(old - now)}


def reader(repo, commit_id):
    rows = []
    for item in law.records(repo, commit_id):
        text = law.git(repo, "show", f"{commit_id}:{item['path']}").decode()
        for line in text.splitlines():
            if "full days" in line:
                rows.append({"path": item["path"], "line": line, "opened": text})
    hit = rows[0] if rows else None
    def marked(value):
        return any(word in value.lower() for word in ("superseded", "replaced", "replaces"))
    return {"raw": {"hits": rows, "opened": hit},
            "derived": {"line_shows_replacement": bool(hit and marked(hit["line"])),
                        "path_shows_replacement": bool(hit and marked(hit["path"])),
                        "opened_shows_replacement": bool(hit and marked(hit["opened"]))}}


def unrelated(repo, base):
    commands = []
    parent = base
    for number in range(1, 401):
        commands.append(f"commit refs/heads/main\nmark :{number}\n"
                        "committer Actor <law@invalid.test> 946684800 +0000\n"
                        f"data 1\nx\nfrom {parent}\n"
                        f"M 100644 inline noise.txt\ndata {len(str(number))}\n{number}\n\n")
        parent = f":{number}"
    law.git(repo, "fast-import", "--quiet", data="".join(commands).encode())
    result = law.git(repo, "rev-parse", "refs/heads/main").decode().strip()
    reset(repo, result)
    return result


def changes(repo, design, base):
    original = law_path(repo, R1).read_text()
    write(law_path(repo, R1), original.replace("Audit entries", "Audit entrys"))
    typo = commit(repo, "typo")
    typo_result = {"affected": law.affected(repo, typo, design, [{"id": "W1", "rule_id": R1}]),
                   "trace": law.trace(repo, typo, design, R1),
                   "check": faults(repo, typo, design, base)}
    write(law_path(repo, R1), original.replace("30 full days", "60 full days"))
    changed = commit(repo, "change")
    approved = law.current(repo, base, design)[R1]
    now = law.current(repo, changed, design)[R1]
    return {"typo": typo_result, "changed_meaning": {
        "affected": law.affected(repo, changed, design, [{"id": "W1", "rule_id": R1}]),
        "trace": law.trace(repo, changed, design, R1),
        "check": faults(repo, changed, design, base),
        "approval_text": approved, "current_text": now,
        "text_changed": approved != now}}


def rewrite_metadata(path, update):
    _, front, body = path.read_text().split("---\n", 2)
    metadata = json.loads(front)
    update(metadata)
    write(path, "---\n" + json.dumps(metadata, sort_keys=True, indent=2) + "\n---\n" + body)


def broken_links(repo, design, base, replacement):
    if design not in ("status-in-place", "history-folder"):
        return "not applicable"
    path = law_path(repo, R1, history=design == "history-folder")
    result = {}
    for name, value in (("missing", None), ("unknown", "LG-0999"), ("wrong", R9)):
        reset(repo, replacement)
        def update(meta):
            meta.pop("superseded_by", None)
            if value:
                meta["superseded_by"] = value
        rewrite_metadata(path, update)
        at = commit(repo, "fault")
        result[name] = faults(repo, at, design, base)
    reset(repo, replacement)
    return result


def interrupted(repo, design, base):
    reset(repo, base)
    extra = {"status": "current"} if design == "status-in-place" else {}
    if design == "named-predecessor":
        extra["replaces"] = R1
    if design in ("status-in-place", "history-folder"):
        extra["supersedes"] = R1
    put(repo, R2, "Audit entries are kept for 90 full days.", **extra)
    added = commit(repo, "addition")
    a = faults(repo, added, design, base)
    reset(repo, base)
    law_path(repo, R1).unlink()
    removed = commit(repo, "removal")
    b = faults(repo, removed, design, base)
    reset(repo, base)
    old = law_path(repo, R1)
    if design == "history-folder":
        text = old.read_text()
        old.unlink()
        write(law_path(repo, R1, history=True), text)
        rewrite_metadata(law_path(repo, R1, history=True),
                         lambda m: m.update(retired=True, reason="No longer needed."))
    else:
        old.unlink()
    withdrawal = commit(repo, f"removal\n\nWithdraws: {R1}")
    return {"new_only": a, "old_removed": b,
            "withdrawal": faults(repo, withdrawal, design, base),
            "same_tree": law.git(repo, "rev-parse", removed + "^{tree}") ==
                         law.git(repo, "rev-parse", withdrawal + "^{tree}")}


def forgotten_filter(repo, commit_id):
    entries = law.git(repo, "ls-tree", "-r", "-z", commit_id, "--", ".concord")
    hits = []
    for entry in entries.decode().split("\0"):
        if not entry:
            continue
        path = entry.split("\t", 1)[1]
        text = law.git(repo, "show", f"{commit_id}:{path}").decode()
        for value in re.findall(r"(\d+) full days", text):
            hits.append({"path": path, "days": int(value)})
    return hits


def duplicate_id(repo, design, base, replacement):
    reset(repo, base)
    law.git(repo, "checkout", "-q", "-b", "side-b")
    other = replace(repo, design, days=60, filename="other.md")
    content = law.git(repo, "show", "side-b:.concord/law/specs/other.md").decode()
    law.git(repo, "checkout", "-q", "main")
    reset(repo, replacement)
    write(law_path(repo, R2, filename="other.md"), content)
    combined = commit(repo, "two files")
    return {"raw": {"branch_a": replacement, "branch_b": other,
                    "combination": "manually combined file additions; no merge"},
            "derived": {"check": faults(repo, combined, design, base)}}


def cycle(repo, design, base, replacement):
    reset(repo, replacement)
    if design in ("git-only", "named-predecessor"):
        law_path(repo, R2).unlink()
        extra = {"replaces": R2} if design == "named-predecessor" else {}
        put(repo, R1, "Audit entries are kept for 30 full days.", **extra)
    else:
        old = law_path(repo, R1, history=design == "history-folder")
        new = law_path(repo, R2)
        rewrite_metadata(old, lambda m: m.update(supersedes=R2, superseded_by=R2))
        rewrite_metadata(new, lambda m: m.update(supersedes=R1, superseded_by=R1))
        if design == "status-in-place":
            rewrite_metadata(new, lambda m: m.update(status="superseded"))
        else:
            target = law_path(repo, R2, history=True)
            write(target, new.read_text())
            new.unlink()
    at = commit(repo, "cycle")
    return {"current": law.current(repo, at, design), "check": faults(repo, at, design, base)}


def isolation(repo, design, base, replacement):
    reset(repo, base)
    law.git(repo, "checkout", "-q", "-b", "unseen")
    law_path(repo, R1).unlink()
    branch = commit(repo, "side")
    law.git(repo, "checkout", "-q", "main")
    reset(repo, replacement)
    target = law_path(repo, R2)
    write(target, target.read_text().replace("90 full days", "17 full days"))
    at_main = law.current(repo, replacement, design)
    reset(repo, replacement)
    return {"raw": {"branch_commit": branch, "main_commit": replacement,
                    "current_at_main": at_main},
            "derived": {"uncommitted_edit_visible": any("17 full days" in text for text in at_main.values()),
                        "unmerged_branch_visible": R1 not in at_main and R2 not in at_main}}


def conflict_files(repo):
    raw = law.git(repo, "diff", "--diff-filter=U", "--raw", "-z").decode()
    fields = raw.split("\0")
    return sorted({fields[i + 1] for i in range(0, len(fields) - 1, 2) if fields[i].startswith(":")})


def merge_step(repo, *args):
    result = law.git(repo, "merge", *args, allow_failure=True)
    return {"exit_code": result.returncode,
            "conflicted_files": conflict_files(repo),
            "stdout": result.stdout.decode(), "stderr": result.stderr.decode()}


def concurrent(repo, design, base, squash=False, reworded=False):
    """Replace one rule on two branches. ``reworded`` makes each new file differ so much from the
    old one that Git's rename detection no longer pairs them."""
    own = {name: "".join(f"\n\n{name} paragraph {n}: {name * 12}." for n in range(12)) if reworded else ""
           for name in ("alpha", "beta")}
    reset(repo, base)
    law.git(repo, "checkout", "-q", "-b", "branch-a")
    a = replace(repo, design, reworded=own["alpha"])
    law.git(repo, "checkout", "-q", "main")
    law.git(repo, "checkout", "-q", "-b", "branch-b")
    b = replace(repo, design, days=60, decision="LG-0005", rule="LG-0006", reworded=own["beta"])
    law.git(repo, "checkout", "-q", "main")
    steps = []
    if squash:
        steps.append(merge_step(repo, "--squash", "--no-edit", "branch-a"))
        if steps[-1]["exit_code"]:
            return {"branch_a": a, "branch_b": b, "steps": steps}
        first = commit(repo, "first")
        law.git(repo, "checkout", "-q", "branch-b")
        steps.append(merge_step(repo, "--no-edit", "--no-gpg-sign", "main"))
        if steps[-1]["exit_code"]:
            return {"branch_a": a, "branch_b": b, "first": first, "steps": steps}
        law.git(repo, "checkout", "-q", "main")
        steps.append(merge_step(repo, "--squash", "--no-edit", "branch-b"))
        if steps[-1]["exit_code"]:
            return {"branch_a": a, "branch_b": b, "first": first, "steps": steps}
        end = commit(repo, "second")
    else:
        law.git(repo, "reset", "--hard", "-q", a)
        steps.append(merge_step(repo, "--no-ff", "--no-edit", "--no-gpg-sign", "branch-b"))
        if steps[-1]["exit_code"]:
            return {"branch_a": a, "branch_b": b, "steps": steps}
        end = law.git(repo, "rev-parse", "HEAD").decode().strip()
        first = a
    rules = {key: value for key, value in law.current(repo, end, design).items()
             if "Audit entries are kept" in value}
    return {"branch_a": a, "branch_b": b, "first": first, "end": end,
            "parents": law.git(repo, "rev-list", "--parents", "-n", "1", end).decode().split(),
            "steps": steps, "retention_rules": rules,
            "check": faults(repo, end, design, base)}


def core_read(sandbox, core, home):
    (sandbox / home).mkdir(parents=True, exist_ok=True)
    write(sandbox / "null", "")
    mount = ["/usr/bin/bwrap", "--die-with-parent", "--unshare-net",
             "--ro-bind", "/usr", "/usr", "--ro-bind", "/etc", "/etc",
             "--symlink", "usr/lib", "/lib", "--symlink", "usr/lib64", "/lib64",
             "--bind", str(sandbox), "/sandbox", "--ro-bind", str(core), "/concord",
             "--dir", "/dev", "--symlink", "/sandbox/null", "/dev/null",
             "--clearenv", "--setenv", "PATH", "/usr/bin",
             "--setenv", "HOME", "/sandbox/" + home]
    for suffix in ("DATA", "CONFIG", "CACHE", "STATE"):
        mount += ["--setenv", "XDG_" + suffix + "_HOME", "/sandbox/" + home + "/" + suffix.lower()]
    (sandbox / home / "runtime").mkdir(exist_ok=True)
    mount += ["--setenv", "XDG_RUNTIME_DIR", "/sandbox/" + home + "/runtime"]
    mount += ["--chdir", "/sandbox/repo", "/concord"]

    def invoke(command, payload):
        result = subprocess.run(mount + [command], input=json.dumps(payload).encode(),
                                stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        return {"exit_code": result.returncode,
                "stdout": result.stdout.decode().replace("/sandbox", "<sandbox>").replace("/concord", "<core>"),
                "stderr": result.stderr.decode().replace("/sandbox", "<sandbox>").replace("/concord", "<core>")}

    setup = [
        ("product-create", {"product_id": "ledgerline", "display_name": "Ledgerline",
                            "stage_maturity": "prototype", "stage_audience_commitment": "operator_only",
                            "project_id": "ledger", "project_display_name": "Ledger", "role": "primary"}),
        ("project-locator-add", {"project_id": "ledger", "locator_id": "local", "kind": "canonical_path",
                                 "value": "/sandbox/repo", "expected_version": 1}),
        ("project-repository-mode-update", {"project_id": "ledger", "repository_mode": "on", "expected_version": 2}),
        ("product-knowledge-home-designate", {"product_id": "ledgerline", "project_id": "ledger",
                                               "locator_id": "local", "expected_version": 2}),
        ("client-register", {"client_ref": "client-1", "key_id": "key-1", "principal_ref": "operator-1",
                             "public_key": "AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE=",
                             "capabilities": ["product_read"], "product_scope": ["ledgerline"],
                             "project_scope": ["ledger"], "agent_scope": ["agent-1"]}),
        ("project-resolve", {"directory": "/sandbox/repo", "worktree": "/sandbox/repo"}),
    ]
    for command, payload in setup:
        output = invoke(command, payload)
        if output["exit_code"]:
            return {"stage": command, "response": output}
    try:
        scope = json.loads(output["stdout"])["scope_version"]
    except (ValueError, KeyError):
        return {"stage": "project-resolve", "response": output}
    envelope = {"schema_version": "1.0", "request_id": "request-1", "client_ref": "client-1",
                "principal_ref": "operator-1", "session_ref": "session-1", "agent_ref": "agent-1",
                "directory": "/sandbox/repo", "worktree": "/sandbox/repo",
                "ambient_project_id": "ledger", "selected_product_id": "ledgerline",
                "scope_version": scope, "manifest_digest": "sha256:" + "0" * 64}
    call = {"call_envelope": envelope, "tool": "concord_domain", "operation": "detail",
            "input": {"product_id": "ledgerline", "domain_id": ROOT}}
    discovery = invoke("invoke", call)
    try:
        digest = json.loads(discovery["stdout"])["manifest_digest"]
    except (ValueError, KeyError):
        return {"stage": "manifest discovery", "response": discovery}
    envelope["manifest_digest"] = digest
    result = invoke("invoke", call)
    return {"stage": "domain detail", "response": result}


def core_probe(repo, core, design):
    if core is None:
        return "not run"
    sandbox = repo.parent
    law.git(repo, "clone", "--bare", ".", "../origin")
    law.git(repo, "remote", "add", "origin", "../origin")
    law.git(repo, "fetch", "-q", "origin")
    law.git(repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
    law.git(repo, "remote", "set-url", "origin", "https://git.ledgerline.example/law.git")
    result = {"front_matter": core_read(sandbox, core, "home1")}
    if design == "git-only":
        return result
    for record in law.records(repo, "HEAD"):
        path = repo / record["path"]
        def move(meta):
            for key in ("replaces", "supersedes", "superseded_by", "status"):
                value = meta.pop(key, None)
                if value is not None:
                    label = {"replaces": "Replaces", "supersedes": "Replaces",
                             "superseded_by": "Superseded by", "status": "Status"}[key]
                    record.setdefault("moved", []).append(f"{label}: {value}")
        rewrite_metadata(path, move)
        if record.get("moved"):
            write(path, path.read_text() + "\n" + "\n".join(record["moved"]) + "\n")
    commit(repo, "body links")
    law.git(repo, "update-ref", "refs/remotes/origin/main", "main")
    result["body_links"] = core_read(sandbox, core, "home2")
    return result


def undeclared(repo, design, base):
    """Add a rule that contradicts a current one, and name no predecessor."""
    reset(repo, base)
    extra = {"status": "current"} if design == "status-in-place" else {}
    put(repo, R2, "Audit entries are kept for 90 full days.", **extra)
    return faults(repo, commit(repo, "second rule"), design, base)


def core_isolation(repo, core, base):
    """What the released read calls current beside an uncommitted edit, a branch, and a double ID."""
    result = {}

    def read(name):
        answer = json.loads(core_read(repo.parent, core, "home-" + name)["response"]["stdout"])
        result[name] = [f'{entry["law_id"]} {entry["path"]} {entry["content_hash"][:15]}'
                        for entry in answer["result"]["current_law"]] if answer["outcome"] == "ok" else answer["error"]["message"]

    def main_at(where):
        law.git(repo, "update-ref", "refs/remotes/origin/main", where)

    law.git(repo, "checkout", "-q", "-B", "main", base)
    main_at("main")
    read("committed")
    law_path(repo, R1).write_text(law_path(repo, R1).read_text().replace("30 full", "17 full"))
    put(repo, R2, "Audit entries are kept for 90 full days.")
    read("uncommitted")
    law.git(repo, "checkout", "-q", "-B", "side")
    commit(repo, "side")
    read("unmerged_branch")
    law.git(repo, "checkout", "-q", "-f", "-B", "main", base)
    put(repo, R1, "Audit entries are kept for 90 full days.", filename="other.md")
    commit(repo, "double")
    main_at("main")
    read("double_id")
    return result


def scenario(design, core, without_merge):
    with tempfile.TemporaryDirectory() as temporary:
        sandbox = Path(temporary)
        repo = sandbox / "repo"
        base = init(repo, design)
        items = [{"id": "W1", "rule_id": R1, "approved_at": base},
                 {"id": "W2", "rule_id": R9, "approved_at": base}]
        write(sandbox / "items.json", json.dumps(items))
        items = json.loads((sandbox / "items.json").read_text())
        before = law.current(repo, base, design)
        replacement = replace(repo, design)
        after = law.current(repo, replacement, design)
        output = {
            "1_current": {"before": before, "after": after},
            "2_reader": reader(repo, replacement),
            "3_trace": {"old_to_new": law.trace(repo, replacement, design, R1),
                        "new_to_old": law.trace(repo, replacement, design, R2)},
            "4_affected": {"raw": {"items": items},
                           "derived": law.affected(repo, replacement, design, items)},
        }
        reset(repo, base)
        many = unrelated(repo, base)
        far = replace(repo, design)
        output["3_trace"]["after_400_unrelated"] = {
            "old_to_new": law.trace(repo, far, design, R1),
            "new_to_old": law.trace(repo, far, design, R2)}
        reset(repo, base)
        output["5_same_id"] = changes(repo, design, base)
        if without_merge:
            output["6_concurrent"] = "not run"
        else:
            output["6_concurrent"] = {}
            for name, options in (("merge", {}), ("squash", {"squash": True}),
                                  ("merge_reworded", {"reworded": True}),
                                  ("squash_reworded", {"squash": True, "reworded": True})):
                reset(repo, base)
                law.git(repo, "checkout", "-q", "-B", "main", base)
                output["6_concurrent"][name] = concurrent(repo, design, base, **options)
                law.git(repo, "reset", "--hard", "-q")
                law.git(repo, "checkout", "-q", "main")
                law.git(repo, "branch", "-D", "branch-a", "branch-b")
        reset(repo, replacement)
        output["7_duplicate_id"] = duplicate_id(repo, design, base, replacement)
        output["8_broken_links"] = broken_links(repo, design, base, replacement)
        output["9_interrupted"] = interrupted(repo, design, base)
        output["10_cycle"] = cycle(repo, design, base, replacement)
        output["11_isolation"] = isolation(repo, design, base, replacement)
        output["12_unfiltered"] = forgotten_filter(repo, replacement)
        reset(repo, replacement)
        output["13_real_loader"] = core_probe(repo, core, design)
        output["14_real_isolation"] = core_isolation(repo, core, base) if core and design == "git-only" else "not run"
        output["15_undeclared"] = undeclared(repo, design, base)
        return output


def summary(row, value):
    if row == "1_current":
        return " → ".join(",".join(sorted(value[k])) for k in ("before", "after"))
    if row == "2_reader":
        d = value["derived"]
        return "line/path/open: " + "/".join("yes" if d[k] else "no" for k in
            ("line_shows_replacement", "path_shows_replacement", "opened_shows_replacement"))
    if row == "3_trace":
        def cost(trace):
            return f'{trace["cost"]["processes"]} git, {trace["cost"]["bytes"]} B'
        return "old/new: " + cost(value["old_to_new"]) + "; " + cost(value["new_to_old"]) + \
               "; +400: " + cost(value["after_400_unrelated"]["old_to_new"]) + "; " + \
               cost(value["after_400_unrelated"]["new_to_old"])
    if row == "4_affected":
        return ", ".join(value["derived"])
    if row == "5_same_id":
        v = value["changed_meaning"]
        return "check: " + str(bool(v["check"]["tree"] or v["check"]["additional_with_base"])) + \
               "; approval text changed: " + str(v["text_changed"])
    if row == "6_concurrent":
        if isinstance(value, str):
            return value
        cells = []
        for name, run in value.items():
            if run["steps"][-1]["exit_code"]:
                cells.append(name + ": Git conflict")
            else:
                found = run["check"]["tree"] + run["check"]["additional_with_base"]
                cells.append(f'{name}: {len(run["retention_rules"])} rules, ' + (", ".join(found) or "NO FAULT"))
        return "; ".join(cells)
    if row == "7_duplicate_id":
        return "; ".join(value["derived"]["check"]["tree"]) or "no fault"
    if row == "8_broken_links":
        return value if isinstance(value, str) else ", ".join(
            key + ": " + str(bool(fault["tree"])) for key, fault in value.items())
    if row == "9_interrupted":
        return ", ".join(key + ": " + str(bool(value[key]["tree"] or value[key]["additional_with_base"]))
                         for key in ("new_only", "old_removed", "withdrawal"))
    if row == "10_cycle":
        check = value["check"]
        return "; ".join(check["tree"] + check["additional_with_base"]) or "no fault"
    if row == "11_isolation":
        return json.dumps(value["derived"], sort_keys=True)
    if row == "12_unfiltered":
        return ", ".join(str(hit["days"]) for hit in value)
    if row == "15_undeclared":
        return ", ".join(value["tree"] + value["additional_with_base"]) or "NO FAULT"
    if row == "13_real_loader":
        if isinstance(value, str):
            return value
        return "; ".join(key + ": " + result["stage"] + " " +
                         result["response"]["stdout"].strip()[:200] +
                         result["response"]["stderr"].strip()[:200]
                         for key, result in value.items())
    return json.dumps(value, sort_keys=True)


def markdown(results):
    designs = list(results)
    rows = list(results[designs[0]])
    def cell(row, value):
        return summary(row, value).replace("|", "\\|").replace("\n", " ")
    lines = ["| Probe | " + " | ".join(designs) + " |",
             "| --- | " + " | ".join("---" for _ in designs) + " |"]
    for row in rows:
        lines.append("| " + row + " | " + " | ".join(cell(row, results[name][row]) for name in designs) + " |")
    return "\n".join(lines)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--core", type=Path)
    parser.add_argument("--without-merge", action="store_true")
    parser.add_argument("--markdown", action="store_true")
    args = parser.parse_args()
    os.environ.update(FIXED_ENV)
    results = {design: scenario(design, args.core.resolve() if args.core else None,
                                args.without_merge) for design in law.DESIGNS}
    print(markdown(results) if args.markdown else json.dumps(results, sort_keys=True))


if __name__ == "__main__":
    main()
