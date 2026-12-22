"""What both prototypes share: the tools, the record's rules and the Git checks."""

import json
import subprocess
import sys

REGISTRY = ".concord/docs/knowledge/domain-registry.json"
TEXT = {"type": "string", "minLength": 1}
TEXTS = {"type": "array", "items": TEXT}


class Refusal(Exception):
    """A call that recorded nothing, or no more than its text says."""


def shape(optional=(), **properties):
    return {"type": "object", "properties": properties, "additionalProperties": False,
            "required": [name for name in properties if name not in optional]}


def choice(*names):
    return {"type": "string", "enum": list(names)}


def described(schema, text):
    return {**schema, "description": text}


CHANGES = {
    "problem": ("Create the work record for an issue.", shape(
        title=TEXT, type_of_work=choice("task", "bug", "decision", "research", "other"),
        task=described(TEXT, "Problem, who it affects, checkable end state."),
        issue_uuid=TEXT, issue_url=TEXT)),
    "diagnosis": ("The proven cause of a defect.", shape(reproduction=TEXT, root_cause=TEXT)),
    "clarified": ("What was unclear and how it was resolved.", shape(resolved=TEXTS, note=TEXT)),
    "contract": ("What the work promises and the plan for it. Replaces an earlier contract.", shape(
        outcomes={"type": "array", "minItems": 1, "items": shape(
            id=TEXT, statement=TEXT, done=described(TEXT, "Checkable condition."),
            evidence=described(TEXT, "The proof that will show it."))},
        approach=TEXT,
        paths={"type": "array", "minItems": 1, "items": shape(
            path=TEXT, role=choice("change", "caller", "reader", "check", "law"))},
        risks=TEXT, laws=described(TEXTS, "IDs of the laws it must follow."),
        reason=described(TEXT, "Why this contract, or why it changed."))),
    "question": ("An open question. One for the operator blocks close.", shape(
        ("approval_class",), id=TEXT, text=TEXT, options=TEXTS, who_answers=TEXT,
        for_operator={"type": "boolean"}, approval_class=TEXT, consequence=TEXT,
        blocks=described(TEXT, "What must wait for the answer."))),
    "answer": ("The answer to a recorded question.", shape(
        ("link",), question_id=TEXT, choice=TEXT, who=TEXT,
        link=described(TEXT, "Where the answer was given. Required for an operator question."))),
    "decision": ("A binding choice made in this work.", shape(
        question=TEXT, choice=TEXT, reason=TEXT, rejected=TEXTS, who=TEXT)),
    "evidence": ("A check that ran, at the commit it ran on.", shape(
        outcomes=described(TEXTS, "IDs of the outcomes it proves."), command=TEXT, result=TEXT, commit=TEXT)),
    "review": ("An independent review. Close needs a passing review of the whole.", shape(
        scope=choice("part", "whole"), reviewer=choice("concord-review"), result=choice("pass", "fixed"),
        commit=TEXT, link=TEXT, note=TEXT)),
    "delivered": ("Where the finished change was published.", shape(link=TEXT)),
    "close": ("Finish the work. Refused while anything remains.", shape()),
}


def tools(changes=CHANGES):
    """Tool definitions. A route may add change kinds."""
    kinds = [{**fields, "description": text, "required": ["kind", *fields["required"]],
              "properties": {"kind": {"const": kind}, **fields["properties"]}}
             for kind, (text, fields) in changes.items()]
    return [
        {"name": "concord_work_get", "input": shape(key=described(TEXT, "Issue key.")),
         "description": "Read one work record: what is promised, decided, open and proven. `attention` lists what "
                        "changed around it, `remaining` what stands between it and close."},
        {"name": "concord_work_record", "input": shape(
            key=TEXT, seen=described({"type": "integer", "minimum": 0},
                                     "The version you last read; 0 to create a record."),
            changes={"type": "array", "minItems": 1, "items": {"anyOf": kinds}}),
         "description": "Record changes to one work record, in order."},
        {"name": "concord_product_get", "input": shape(),
         "description": "Read the repository mode, the Domains and the current laws on the default branch."}]


def validate(schema, value, field):
    """Check a value and name the exact field that is wrong."""
    kind = schema.get("type")
    if kind == "object":
        if not isinstance(value, dict):
            raise Refusal(f"{field} must be an object with: {', '.join(schema['properties'])}")
        missing = [name for name in schema["required"] if name not in value]
        unknown = [name for name in value if name not in schema["properties"]]
        if missing or unknown:
            raise Refusal(f"{field}: " + "; ".join(
                [f"missing {', '.join(missing)}"] * bool(missing) + [f"unknown {', '.join(unknown)}"] * bool(unknown))
                + f". Fields: {', '.join(schema['properties'])}")
        for name, item in value.items():
            validate(schema["properties"][name], item, f"{field}.{name}")
    elif kind == "array":
        if not isinstance(value, list) or len(value) < schema.get("minItems", 0):
            raise Refusal(f"{field} must be a list with at least {schema.get('minItems', 0)} entries")
        for index, item in enumerate(value):
            validate(schema["items"], item, f"{field}[{index}]")
    elif kind == "string" and (not isinstance(value, str) or not value.strip()):
        raise Refusal(f"{field} must be text that is not empty")
    elif kind == "string" and any(c == "\0" or "\ud800" <= c <= "\udfff" for c in value):
        raise Refusal(f"{field} holds a character that cannot be stored")
    elif kind == "integer" and (not isinstance(value, int) or isinstance(value, bool) or value < 0):
        raise Refusal(f"{field} must be a whole number, 0 or more")
    elif kind == "boolean" and not isinstance(value, bool):
        raise Refusal(f"{field} must be true or false")
    if "enum" in schema and value not in schema["enum"]:
        raise Refusal(f"{field} must be one of: {', '.join(schema['enum'])}")


def validate_changes(changes, known=CHANGES):
    for index, change in enumerate(changes):
        kind = change.get("kind") if isinstance(change, dict) else None
        if not isinstance(kind, str) or kind not in known:
            raise Refusal(f"changes[{index}].kind must be one of: {', '.join(known)}")
        validate(known[kind][1], {k: v for k, v in change.items() if k != "kind"}, f"changes[{index}] ({kind})")


def git(repo, *args, check=True, stdin=None):
    done = subprocess.run(["git", "-C", str(repo), *args], input=stdin, capture_output=True, text=True)
    if check and done.returncode:
        raise Refusal(f"git {args[0]} failed: {done.stderr.strip()}")
    return done.stdout.strip() if done.returncode == 0 else ""


def default_branch(repo):
    return git(repo, "symbolic-ref", "--quiet", "refs/remotes/origin/HEAD", check=False) or "refs/heads/main"


def current_laws(repo):
    """Laws committed on the default branch, read with one Git process after the listing."""
    branch = default_branch(repo)
    paths = [path for path in git(repo, "ls-tree", "-r", "--name-only", branch, "--", ".concord/law").splitlines()
             if path.endswith(".md")]
    data = subprocess.run(["git", "-C", str(repo), "cat-file", "--batch"], capture_output=True, check=True,
                          input="".join(f"{branch}:{path}\n" for path in paths).encode()).stdout
    laws = []
    for path in paths:
        header, data = data.split(b"\n", 1)
        size = int(header.split()[-1])
        parts, data = data[:size].decode().split("---\n", 2), data[size + 1:]
        if len(parts) == 3 and not parts[0]:
            front = json.loads(parts[1])
            laws.append({"id": front["id"], "title": front["title"], "path": path,
                         "domain": front.get("home_domain_id")})
    return laws


def product(repo, repository_mode):
    registry = git(repo, "show", f"{default_branch(repo)}:{REGISTRY}", check=False)
    domains = json.loads(registry)["domains"] if registry else []
    return {"repository_mode": repository_mode, "domains_file": REGISTRY if registry else None,
            "domains": [{"id": d["domain_id"], "name": d["name"], "purpose": d["purpose"]} for d in domains],
            "laws": current_laws(repo)}


def names(paths):
    return ", ".join(paths[:12]) + (f" and {len(paths) - 12} more" if len(paths) > 12 else "")


def assess(record, repo):
    """Return ``(attention, remaining)`` for a record, from the record and committed Git state."""
    attention, remaining = [], []
    tip = git(repo, "rev-parse", "HEAD")

    def commit(name):
        return git(repo, "rev-parse", "--verify", "--quiet", f"{name}^{{commit}}", check=False)

    def current(label, name):
        """Say what changed since a commit. True when it still covers every file but documents."""
        found = commit(name)
        if not found:
            attention.append(f"{label} names commit {name}, which this repository does not have.")
            return False
        if git(repo, "rev-list", "--count", found, "--not", tip) != "0":
            attention.append(f"{label} is for commit {name}, which is not on this branch.")
            return False
        changed = git(repo, "diff", "--name-only", found, tip).splitlines()
        if changed:
            attention.append(f"{label} is for commit {name}. Changed since: {names(changed)}.")
        return all(path.endswith(".md") for path in changed)

    for question in record.get("questions", []):
        if "answer" not in question:
            text = (f"Open question {question['id']} for {question['who_answers']}: {question['text']} "
                    f"Blocks: {question['blocks']}")
            attention.append(text)
            if question["for_operator"]:
                remaining.append(text)
    contract = record.get("contract")
    if not contract:
        remaining.append("No contract is recorded.")
    newest = {}
    for entry in record.get("evidence", []):
        for outcome in entry.get("outcomes", []):
            newest[outcome] = entry
    covered = {}
    for entry in record.get("evidence", []):
        # Evidence without an outcome comes from an older record. It is shown, and it proves no outcome.
        if not entry.get("outcomes") or any(newest[outcome] is entry for outcome in entry["outcomes"]):
            label = "Evidence" + (f" for {', '.join(entry['outcomes'])}" if entry.get("outcomes") else "")
            covered[id(entry)] = current(label, entry["commit"])
    for outcome in (contract or {}).get("outcomes", []):
        entry = newest.get(outcome["id"])
        if not entry:
            remaining.append(f"Outcome {outcome['id']} has no evidence.")
        elif not covered[id(entry)]:
            remaining.append(f"Outcome {outcome['id']} needs evidence for the current code.")
    reviews = record.get("reviews", [])
    valid = current("The last review", reviews[-1]["commit"]) if reviews else False
    if not reviews or reviews[-1]["scope"] != "whole" or reviews[-1]["result"] != "pass" or not valid:
        remaining.append("A passing review of the whole change at the current code is missing.")
    if "delivered" not in record:
        remaining.append("Delivery is not recorded.")
    branch = default_branch(repo)
    if git(repo, "rev-list", "--count", branch, "--not", tip) != "0":
        # What replaced a law is the knowledge comparison's subject, so law files stay unnamed here.
        files = list(dict.fromkeys("the law folder" if path.startswith(".concord/law/") else path for path in git(
            repo, "diff", "--name-only", f"{tip}...{branch}").splitlines()))
        attention.append(f"The default branch has commits that this branch lacks. They change: {names(files)}.")
    held = {law["id"] for law in current_laws(repo)}
    for law in (contract or {}).get("laws", []):
        if law not in held:
            attention.append(f"The contract names law {law}, which is no longer in the committed law folder.")
    return attention, remaining


def apply(record, change, repo):
    """Apply one change to a record in memory, or refuse it. A commit gets its full ID in ``change`` too."""
    if "commit" in change:
        found = git(repo, "rev-parse", "--verify", "--quiet", change["commit"] + "^{commit}", check=False)
        if not found:
            raise Refusal(f"This repository has no commit {change['commit']}.")
        change["commit"] = found  # A name such as HEAD moves, so proof under it would never go out of date.
    kind, value = change["kind"], {k: v for k, v in change.items() if k != "kind"}
    if kind == "problem":
        if record:
            raise Refusal("This issue already has a work record. Read it with concord_work_get.")
        record["problem"] = value
        return
    if not record:
        raise Refusal("This issue has no work record. Create it with a problem change and seen 0.")
    if record.get("closed"):
        raise Refusal("This work is closed.")
    if kind in ("diagnosis", "clarified", "contract", "delivered", "type"):
        record[kind] = value
    elif kind == "question":
        if any(q["id"] == value["id"] for q in record.get("questions", [])):
            raise Refusal(f"Question {value['id']} exists already.")
        record.setdefault("questions", []).append(value)
    elif kind == "answer":
        question = next((q for q in record.get("questions", []) if q["id"] == value["question_id"]), None)
        if question is None:
            raise Refusal(f"There is no question {value['question_id']}.")
        if question["for_operator"] and not value.get("link"):
            raise Refusal("An operator's answer needs a link to the place where the operator gave it.")
        question["answer"] = {k: v for k, v in value.items() if k != "question_id"}
    elif kind == "evidence":
        known = {outcome["id"] for outcome in record.get("contract", {}).get("outcomes", [])}
        unknown = [name for name in value.get("outcomes", []) if name not in known]
        if unknown:
            raise Refusal(f"The contract has no outcome {', '.join(unknown)}. It has: {', '.join(sorted(known))}.")
        record.setdefault("evidence", []).append(value)
    elif kind == "close":
        remaining = assess(record, repo)[1]
        if remaining:
            raise Refusal("Not closed. Still open: " + " ".join(remaining))
        record["closed"] = True
    else:
        record.setdefault(kind + "s", []).append(value)


def main(route, definitions):
    """``schemas`` prints the tools. ``call NAME`` reads arguments from standard input.

    ``seed NAME`` skips the schema check. The trial uses it to store an earlier
    agent's facts where that agent left fewer than a new call must give.
    """
    if sys.argv[1] == "schemas":
        print(json.dumps(definitions))
        return 0
    name, arguments = sys.argv[2], json.load(sys.stdin)
    try:
        definition = next(tool for tool in definitions if tool["name"] == name)
        if sys.argv[1] == "call":
            if name == "concord_work_record" and isinstance(arguments.get("changes"), str):
                try:
                    arguments["changes"] = json.loads(arguments["changes"])
                except ValueError:
                    raise Refusal("concord_work_record.changes must be a list of changes") from None
            validate({**definition["input"], "properties": {
                k: {"type": "array", "minItems": 1, "items": {}} if k == "changes" else v
                for k, v in definition["input"]["properties"].items()}}, arguments, name)
        answer = route(name, arguments, sys.argv[1] == "call")
    except Refusal as refusal:
        print(f"Refused: {refusal}")
        return 3
    print(json.dumps(answer, ensure_ascii=False))
    return 0
