"""Committed-tree operations for the synthetic law replacement experiment."""

import json
import subprocess


DESIGNS = ("git-only", "named-predecessor", "status-in-place", "history-folder")
LAW_ROOT = ".concord/law/"
HISTORY_ROOT = ".concord/law-history/"
STATS = {"processes": 0, "bytes": 0}


def git(repo, *args, data=None, allow_failure=False):
    STATS["processes"] += 1
    result = subprocess.run(
        ["git", *args], cwd=repo, input=data, stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
    )
    STATS["bytes"] += len(result.stdout) + len(result.stderr)
    if allow_failure:
        return result
    result.check_returncode()
    return result.stdout


def records(repo, commit, history=False):
    roots = [LAW_ROOT]
    if history:
        roots.append(HISTORY_ROOT)
    paths = git(repo, "ls-tree", "-r", "-z", commit, "--", *roots)
    result = []
    for entry in paths.decode().split("\0"):
        if not entry:
            continue
        path = entry.split("\t", 1)[1]
        content = git(repo, "show", f"{commit}:{path}").decode()
        parts = content.split("---\n", 2)
        metadata = json.loads(parts[1])
        result.append({"path": path, "metadata": metadata, "body": parts[2]})
    return result


def current(repo, commit, design):
    result = {}
    for record in records(repo, commit):
        if design == "status-in-place" and record["metadata"].get("status") != "current":
            continue
        result[record["metadata"]["id"]] = record["body"].strip()
    return result


def affected(repo, commit, design, items):
    ids = current(repo, commit, design)
    return [item["id"] for item in items if item["rule_id"] not in ids]


def check(repo, commit, design, base=None):
    all_records = records(repo, commit, history=design == "history-folder")
    faults = []
    by_id = {}
    for record in all_records:
        identifier = record["metadata"]["id"]
        if identifier in by_id:
            faults.append(f"duplicate ID: {identifier}")
        by_id[identifier] = record
    if design == "named-predecessor":
        replacements = {}
        for identifier, record in by_id.items():
            predecessor = record["metadata"].get("replaces")
            if not predecessor:
                continue
            replacements.setdefault(predecessor, []).append(identifier)
            if predecessor in by_id:
                faults.append(f"{identifier}: predecessor {predecessor} remains current")
            history = git(repo, "log", "--format=%H", commit, "--",
                          f".concord/law/specs/{predecessor}.md",
                          f".concord/law/decisions/{predecessor}.md")
            if not history:
                faults.append(f"{identifier}: predecessor {predecessor} never existed")
        for predecessor, successors in replacements.items():
            if len(successors) > 1:
                faults.append(f"{predecessor}: multiple successors")
    if design in ("git-only", "named-predecessor"):
        if base:
            old = current(repo, base, design)
            new = current(repo, commit, design)
            removed = set(old) - set(new)
            added = set(new) - set(old)
            message = git(repo, "log", "-1", "--format=%B", commit).decode()
            for identifier in removed:
                withdrawn = f"Withdraws: {identifier}" in message.splitlines()
                if design == "git-only" and not added:
                    faults.append(f"{identifier}: removed with no addition")
                if (design == "named-predecessor" and
                        not replacements.get(identifier) and not withdrawn):
                    faults.append(f"{identifier}: removed without successor or withdrawal")
        return sorted(faults)

    forward = {}
    for identifier, record in by_id.items():
        meta = record["metadata"]
        successor = meta.get("superseded_by")
        predecessor = meta.get("supersedes")
        if successor:
            forward[identifier] = successor
            if successor not in by_id:
                faults.append(f"{identifier}: successor {successor} missing")
            elif by_id[successor]["metadata"].get("supersedes") != identifier:
                faults.append(f"{identifier}: successor backlink disagrees")
        if predecessor:
            if predecessor not in by_id:
                faults.append(f"{identifier}: predecessor {predecessor} missing")
            elif by_id[predecessor]["metadata"].get("superseded_by") != identifier:
                faults.append(f"{identifier}: predecessor backlink disagrees")
        if design == "status-in-place":
            if meta.get("status") not in ("current", "superseded"):
                faults.append(f"{identifier}: invalid status")
            if meta.get("status") == "superseded" and not successor:
                faults.append(f"{identifier}: superseded without successor")
            if meta.get("status") == "current" and successor:
                faults.append(f"{identifier}: current with successor")
        elif record["path"].startswith(HISTORY_ROOT):
            if not successor and not (meta.get("retired") and meta.get("reason")):
                faults.append(f"{identifier}: history without successor or retirement")
        elif successor:
            faults.append(f"{identifier}: current with successor")
    for identifier in forward:
        seen = set()
        node = identifier
        while node in forward:
            if node in seen:
                faults.append(f"{identifier}: successor cycle")
                break
            seen.add(node)
            node = forward[node]
    if base:
        removed = set(current(repo, base, design)) - set(current(repo, commit, design))
        for identifier in removed:
            meta = by_id.get(identifier, {}).get("metadata", {})
            if not meta.get("superseded_by") and not (meta.get("retired") and meta.get("reason")):
                faults.append(f"{identifier}: removed without successor or retirement")
    return sorted(set(faults))


def trace(repo, commit, design, identifier):
    before = STATS.copy()
    current_records = records(repo, commit, history=design == "history-folder")
    by_id = {r["metadata"]["id"]: r for r in current_records}
    result = {"id": identifier, "old_text": None, "replaced_by": None,
              "replaces": None, "when": None, "why": None, "added": []}
    if design in ("status-in-place", "history-folder"):
        record = by_id.get(identifier)
        if record:
            meta = record["metadata"]
            result["replaced_by"] = meta.get("superseded_by")
            result["replaces"] = meta.get("supersedes")
            old = by_id.get(result["replaces"], record)
            result["old_text"] = old["body"].strip()
            source = by_id.get(result["replaced_by"], record)
            for line in source["body"].splitlines():
                if line.startswith("Reason: "):
                    result["why"] = line.removeprefix("Reason: ")
                if line.startswith("Date: "):
                    result["when"] = line.removeprefix("Date: ")
    else:
        record = by_id.get(identifier)
        predecessor = (record or {}).get("metadata", {}).get("replaces")
        if predecessor:
            result["replaces"] = predecessor
        old_id = predecessor or identifier
        paths = [f".concord/law/specs/{old_id}.md",
                 f".concord/law/decisions/{old_id}.md"]
        reverse = bool(design == "git-only" and record)
        if reverse:
            paths = [record["path"]]
        logs = git(repo, "log", "--diff-filter=" + ("A" if reverse else "D"),
                   "--format=%H", commit, "--", *paths).decode().splitlines()
        if logs:
            change = logs[0]
            parents = git(repo, "rev-list", "--parents", "-n", "1", change).decode().split()
            if len(parents) < 2:
                result["cost"] = {key: STATS[key] - before[key] for key in STATS}
                return result
            parent = parents[1]
            old_records = {r["metadata"]["id"]: r for r in records(repo, parent)}
            after_records = {r["metadata"]["id"]: r for r in records(repo, change)}
            additions = sorted(set(after_records) - set(old_records))
            removals = sorted(set(old_records) - set(after_records))
            if reverse:
                tier = record["path"].split("/")[2]
                matches = [key for key in removals
                           if old_records[key]["path"].split("/")[2] == tier]
                result["replaces"] = matches
                if len(matches) == 1:
                    old_id = matches[0]
            if old_id in old_records:
                result["old_text"] = old_records[old_id]["body"].strip()
            result["added"] = additions
            result["replaced_by"] = additions if not predecessor and not reverse else None
            result["why"] = git(repo, "log", "-1", "--format=%B", change).decode().strip()
            result["when"] = git(repo, "log", "-1", "--format=%aI", change).decode().strip()
    result["cost"] = {key: STATS[key] - before[key] for key in STATS}
    return result
