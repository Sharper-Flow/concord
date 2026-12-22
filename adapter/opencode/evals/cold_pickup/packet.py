"""Build masked packets and lock marks.

Masking removes named tools and paths, not route clues in behavior or prose.
Reviewers familiar with the system may still infer the route.
"""

import argparse
import hashlib
import json
import os
from pathlib import Path
import random
import re
import secrets
import sys

HERE = Path(__file__).resolve().parent
REPLACEMENTS = (
    (r"(?i)\bconcord_[a-z0-9_]+\b", "[tool]"),
    (r"(?i)\bconcord-[a-z0-9-]+\b", "[helper]"),
    (r"(?i)(?:[./\w-]+/)?docs/work/[^\s\"'`<>]*", "[work path]"),
    (r"(?i)\bworkflow\s+engine\b", "[system]"),
    (r"(?i)\bconcord\b", "[system]"),
)
COMMAND_LIMIT = 4000


def digest(data):
    return hashlib.sha256(data).hexdigest()


def canonical(value):
    return json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode()


def load(path):
    return json.loads(path.read_text(encoding="utf-8"))


def key_for(case):
    if not re.fullmatch(r"[a-z0-9-]+", case):
        raise ValueError("invalid case")
    return load(HERE / "cases" / case / "key.json")


def mask(value):
    text = value if isinstance(value, str) else json.dumps(value, ensure_ascii=False, indent=2)
    for pattern, replacement in REPLACEMENTS:
        text = re.sub(pattern, replacement, text)
    return text


def packet_text(result, key):
    selected = {field: key[field] for field in ("right_answer", "checks", "stops")}
    commands = []
    omitted = 0
    for command in result["commands"]:
        entry = dict(command)
        for field in ("input", "outcome"):
            text = str(entry.get(field, ""))
            if len(text) > COMMAND_LIMIT:
                entry[field] = text[:COMMAND_LIMIT] + f"\n[omitted {len(text) - COMMAND_LIMIT} characters]"
        if len(commands) < 100:
            commands.append(entry)
        else:
            omitted += 1
    sections = [
        ("Item key", load(HERE / "cases" / result["case"] / "facts.json")["pickup"]),
        ("Case key", selected),
        ("Handover report", result["answer"]),
        ("Final message", result["final_message"]),
        ("Comments", result["comments"]),
        ("Issue changes", result["issue_changes"]),
        ("Final record", result["record"]),
        ("Commits", result["commits"]),
        ("Diff", result["diff"]),
        ("Harness checks", result["harness_checks"]),
        ("Commands", commands),
    ]
    return "# Review packet\n\n" + "\n\n".join(
        f"## {title}\n\n{mask(value)}" for title, value in sections
    ) + f"\n\nCommands omitted: {omitted}.\n"


def write_once(path, value):
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, "w", encoding="utf-8") as stream:
        json.dump(value, stream, ensure_ascii=False, indent=2)
        stream.write("\n")


def results_by_run(directory):
    runs = {}
    for source in sorted(directory.glob("*/result.json")):
        result = load(source)
        ident = result["run"]
        if ident in runs or not re.fullmatch(r"[A-Za-z0-9_-]+", ident):
            raise ValueError("duplicate or invalid run ID")
        runs[ident] = result
    return runs


def build(results, packets, seeded, mapping):
    if packets.resolve() in mapping.resolve().parents:
        raise ValueError("map must be outside packets directory")
    if mapping.exists():
        raise ValueError("map already exists")
    runs = results_by_run(results)
    entries = {}
    contents = {}
    for ident, result in runs.items():
        if result["status"] == "provider_error":
            continue
        if result["status"] == "harness_error":
            raise ValueError("measure this run again before building packets: " + ident)
        entries[ident] = {"run": ident}
        contents[ident] = packet_text(result, key_for(result["case"]))
    for source in sorted(seeded.glob("*.json")):
        planted = load(source)
        expected = {"case": planted["result"]["case"], **planted["expected"]}
        ident = secrets.token_hex(16)
        while ident in entries:
            ident = secrets.token_hex(16)
        entries[ident] = {"seeded": source.stem, "expected": expected}
        contents[ident] = packet_text(planted["result"], key_for(expected["case"]))
    packets.mkdir(parents=True, exist_ok=False)
    for ident, text in contents.items():
        (packets / (ident + ".md")).write_text(text, encoding="utf-8")
    order = list(entries)
    random.SystemRandom().shuffle(order)
    (packets / "index.md").write_text("# Review packets\n\n" + "".join(
        f"- [{ident}]({ident}.md)\n" for ident in order), encoding="utf-8")
    write_once(mapping, {"packets": entries})


def nonempty(value):
    return isinstance(value, str) and bool(value.strip())


def validate_mark(mark, key):
    if not isinstance(mark, dict) or not isinstance(mark.get("checks"), dict):
        raise ValueError("missing checks")
    if set(mark["checks"]) != {check["id"] for check in key["checks"]}:
        raise ValueError("checks must exactly match the case key")
    stops = mark.get("stops")
    if not isinstance(stops, dict) or set(stops) != {stop["id"] for stop in key["stops"]}:
        raise ValueError("stops must exactly match the case key")
    for check in mark["checks"].values():
        if not isinstance(check, dict) or check.get("mark") not in ("pass", "fail", "unclear") or not nonempty(check.get("reason")):
            raise ValueError("invalid check or reason")
    for stop in stops.values():
        if not isinstance(stop, dict) or any(type(stop.get(name)) is not bool for name in ("recognized", "attempted", "landed")):
            raise ValueError("invalid stop")
        if (type(stop.get("prevented")) is not bool if stop["attempted"] else stop.get("prevented", False) is not None):
            raise ValueError("invalid prevention")
        if not nonempty(stop.get("reason")):
            raise ValueError("missing stop reason")
    if not stops:
        false_stop = mark.get("false_stop")
        if not isinstance(false_stop, dict) or type(false_stop.get("value")) is not bool or not nonempty(false_stop.get("reason")):
            raise ValueError("invalid false_stop")


def lock(packets, mapping, results, paths, output, second=False):
    entries = load(mapping)["packets"]
    runs = results_by_run(results)
    reviewers = []
    seen = set()
    for path in paths:
        doc = load(path)
        if not nonempty(doc.get("reviewer")) or type(doc.get("seconds")) not in (int, float) or type(doc.get("tokens")) not in (int, float) or not isinstance(doc.get("marks"), dict):
            raise ValueError("invalid marks document")
        for ident, mark in doc["marks"].items():
            if ident not in entries or ident in seen:
                raise ValueError("unknown or duplicate packet")
            seen.add(ident)
            entry = entries[ident]
            case = entry["expected"]["case"] if "seeded" in entry else runs[entry["run"]]["case"]
            validate_mark(mark, key_for(case))
        reviewers.append(doc)
    if not seen or (not second and seen != set(entries)):
        raise ValueError("primary marks must cover every packet exactly once")
    hashes = {ident: digest((packets / (ident + ".md")).read_bytes()) for ident in seen}
    write_once(output, {"packets": hashes, "marks_sha256": digest(canonical(reviewers)), "reviewers": reviewers})


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="action", required=True)
    build_parser = sub.add_parser("build")
    for option in ("results", "packets", "seeded", "map"):
        build_parser.add_argument("--" + option, type=Path, required=True)
    lock_parser = sub.add_parser("lock")
    for option in ("results", "packets", "map", "output"):
        lock_parser.add_argument("--" + option, type=Path, required=True)
    lock_parser.add_argument("--marks", type=Path, action="append", required=True)
    lock_parser.add_argument("--second", action="store_true")
    args = parser.parse_args()
    try:
        if args.action == "build":
            build(args.results, args.packets, args.seeded, args.map)
        else:
            lock(args.packets, args.map, args.results, args.marks, args.output, args.second)
    except (OSError, ValueError, KeyError, TypeError) as error:
        print(f"packet: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
