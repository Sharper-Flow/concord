"""Evolve prototype: the shared tools in front of the released engine, which stays the store.

The engine keeps a question or a decision only inside the plan, and has no field for the place of an
answer or for what a piece of evidence proves. An evolved core would add them. Here a small table
beside the engine's database holds them. It is written only while the engine accepts a new version
of the same item.
"""

import hashlib
import json
import os
import sqlite3
import subprocess
import sys
from pathlib import Path

try:
    from . import common
except ImportError:
    import common

# The engine never removes the steps of a type once picked, and this front has no change that completes
# the steps of a research or removal item. To offer those types would offer an item that cannot close.
CHANGES = {"problem": common.CHANGES["problem"], "type": (
    "The kind of change. It fixes the steps. Needed before all others. Research and removal are not supported.",
    common.shape(type=common.choice("change", "fix"), reason=common.TEXT)),
    **common.CHANGES}

# The engine refuses longer text and references with a space. The released tools state these limits, so this one does.
# They are descriptions, so the host checks the arguments of both prototypes in the same way.
REFERENCE = "No spaces, at most 128 characters."
LIMITS = {
    "problem": {"title": 256, "task": 8192},
    "type": {"reason": 2048},
    "diagnosis": {"reproduction": 4096, "root_cause": 4096},
    "clarified": {"resolved": 2048, "note": 4096},
    "contract": {"outcomes.id": REFERENCE, "outcomes.statement": 512, "outcomes.done": 1024, "outcomes.evidence": 1024,
                 "approach": 4096, "paths.path": REFERENCE, "risks": 4096, "laws": REFERENCE, "reason": 2048},
    "review": {"link": REFERENCE, "note": 4096},
    "delivered": {"link": REFERENCE},
}


def limited(changes):
    """The same changes with the engine's limits in their descriptions."""
    changes = json.loads(json.dumps(changes))  # Not deepcopy: fields share one schema object, and it would keep that.
    for kind, fields in LIMITS.items():
        for path, limit in fields.items():
            schema = changes[kind][1]
            for name in path.split("."):
                schema = schema.get("items", schema)["properties"][name]
            text = limit if isinstance(limit, str) else f"At most {limit} characters."
            schema["description"] = f"{schema.get('description', '')} {text}".strip()
    return changes


CHANGES = limited(CHANGES)


class Engine:
    """The installed binary, called the way the released adapter calls it."""

    def __init__(self, repo, session="", agent="Concord"):
        self.repo, self.session, self.agent = str(repo), session or "ses_prototype", agent
        self.scope = self._command("project-resolve", {"directory": self.repo})
        self.digest, self.count = "sha256:" + "0" * 64, 0

    def _command(self, name, value):
        done = subprocess.run(["concord", name], input=json.dumps(value), capture_output=True, text=True)
        try:
            return json.loads(done.stdout)
        except ValueError:
            text = f"The engine gave no answer to {name}: {done.stderr.strip()[-500:]}"
            # 64 refuses the input, and project-resolve refuses an unknown directory. All else is a failure.
            raise (common.Refusal if done.returncode == 64 or name == "project-resolve" else RuntimeError)(text) from None

    def _call(self, tool, operation, value):
        self.count += 1
        return self._command("invoke", {"tool": tool, "operation": operation, "input": value, "call_envelope": {
            "schema_version": "1.0", "request_id": f"{os.getpid()}-{self.count}", "client_ref": "opencode",
            "principal_ref": "", "session_ref": self.session, "agent_ref": self.agent, "directory": self.repo,
            "worktree": self.repo, "ambient_project_id": self.scope["project_id"],
            "selected_product_id": self.scope["product_ids"][0], "scope_version": self.scope["scope_version"],
            "manifest_digest": self.digest}})

    def invoke(self, tool, operation, value):
        if self.digest.endswith("0" * 64):
            # A refused call names the digest that the installed binary expects.
            self.digest = self._call("concord_work_browse", "list", {})["manifest_digest"]
        answer = self._call(tool, operation, value)
        if answer.get("outcome") != "ok":
            error = answer.get("error", {})
            raise common.Refusal(f"{error.get('message')} {error.get('details', {}).get('recovery_detail', '')}".strip())
        return answer

    def read(self, tool, operation, value):
        """Return a whole result. The engine cuts one above its size limit into pages."""
        pages, page = [], {}
        while True:
            answer = self.invoke(tool, operation, {**value, **page})
            pages.append(answer["result"])
            if not answer.get("next_cursor"):
                break
            page = {"page": {"cursor": answer["next_cursor"]}}
        if pages[0].get("encoding") == "json-fragment":
            return json.loads("".join(part["data"] for part in pages))
        for more in pages[1:]:
            pages[0]["entries"] += more["entries"]
        return pages[0]


def version_of(answer):
    return next(int(ref["version"]) for ref in answer["changed_refs"] if ref["entity_kind"] == "work_item")


class Front:
    def __init__(self, engine, repo, database):
        self.engine, self.repo = engine, repo
        self.db = sqlite3.connect(database, isolation_level=None, timeout=30)
        self.db.execute("PRAGMA synchronous=FULL")
        self.db.execute("CREATE TABLE IF NOT EXISTS extra(key TEXT PRIMARY KEY, document TEXT NOT NULL)")

    def load(self, key):
        """Join the engine's reads. Return ``(item, extra, steps, record)``, all empty for an unknown key."""
        read = self.engine.read
        found = read("concord_work_browse", "list", {"linear_issue_key": key})["items"]
        if not found:
            return {}, {}, [], {}
        work = {"work_id": found[0]["id"]}
        item = read("concord_work_browse", "list", {"work_ids": [found[0]["id"]], "detail": "full"})["items"][0]
        steps = read("concord_work_trace", "resume", work)
        attempts = read("concord_work_trace", "resume", {**work, "view": "attempts"}).get("steps", [])
        documents = {name: json.loads(entry["document"]) for name, entry in
                     read("concord_work_trace", "resume", {**work, "view": "documents"}).get("documents", {}).items()}
        history = read("concord_work_trace", "history", {**work, "limit": 100})["entries"]
        row = self.db.execute("SELECT document FROM extra WHERE key=?", (key,)).fetchone()
        extra = json.loads(row[0]) if row else {}
        record = {"problem": {"title": item["title"], "type_of_work": item["kind"], "task": item["task"]}}
        if steps.get("type"):
            record["type"] = {"type": steps["type"]}
        if "diagnosis" in documents:
            record["diagnosis"] = {k: documents["diagnosis"][k] for k in ("reproduction", "root_cause")}
        if "clarify" in documents:
            record["clarified"] = {"resolved": documents["clarify"]["resolved_questions"],
                                   "note": documents["clarify"]["note"]}
        if "plan" in documents:
            plan = documents["plan"]
            record["contract"] = {
                "outcomes": [{"id": o["id"], "statement": o["statement"], "done": o["done_condition"],
                              "evidence": o["evidence"]} for o in plan["outcomes"]],
                "approach": plan["approach"], "paths": plan["touches"], "risks": plan["risks"],
                "laws": [law["law_id"] for law in item.get("law_context", {}).get("laws", [])]}
        for name in ("questions", "decisions", "delivered"):
            if extra.get(name):
                record[name] = extra[name]
        proven = [proof["commit"] for proof in extra.get("proofs", [])]
        evidence = [{"commit": entry["immutable_subject_ref"], "kind": entry["evidence_kind"]}
                    for entry in history if entry["entry_kind"] == "evidence_binding"
                    and entry["immutable_subject_ref"] not in proven] + extra.get("proofs", [])
        if evidence:
            record["evidence"] = evidence
        reviews = []
        for step in attempts:
            for attempt in step.get("attempts", []) if step["id"] in ("implement", "review") else []:
                entry = {"scope": "part" if step["id"] == "implement" else "whole",
                         **{k: attempt.get(k) for k in ("reviewer", "result", "commit", "link", "note")}}
                # Completing a reviewed step repeats the review that it rests on.
                if entry["reviewer"] and entry not in reviews[-1:]:
                    reviews.append(entry)
        if reviews:
            record["reviews"] = reviews
        if item["lifecycle"] in ("completed", "cancelled"):
            record["closed"] = True
        item["history"] = history
        item["status"] = steps.get("status")
        return item, extra, steps.get("steps", []), json.loads(json.dumps(record))

    @staticmethod
    def open_steps(steps, remaining):
        return remaining + [f"Step {step['id']} is not complete." for step in steps if not step["completed"]]

    def get(self, key):
        item, _, steps, record = self.load(key)
        if not record:
            raise common.Refusal(f"There is no work record for {key}.")
        attention, remaining = ([], []) if record.get("closed") else common.assess(record, self.repo)
        return {"key": key, "version": int(item["version"]), "status": item["status"],
                "steps": [{k: step[k] for k in ("id", "completed", "skill", "helper") if k in step} for step in steps],
                "attention": attention, "remaining": self.open_steps(steps, remaining), "record": record}

    def record(self, key, seen, changes, validated=True):
        if validated:
            common.validate_changes(changes, CHANGES)
        self.db.execute("BEGIN IMMEDIATE")  # One writer at a time, across the engine's calls too.
        try:
            return self.write(key, seen, changes)
        finally:
            self.db.execute("COMMIT")

    def write(self, key, seen, changes):
        request = hashlib.sha256(json.dumps([key, seen, changes], sort_keys=True).encode()).hexdigest()[:24]
        item, extra, steps, record = self.load(key)
        # Close stores its request before the engine completes the item, so only a closed item proves it whole.
        whole = record.get("closed") or changes[-1]["kind"] != "close"
        if request in extra.get("calls", []) and whole:
            return {"key": key, "version": int(item["version"]), "repeated": True}
        if item and int(item["version"]) != seen:
            kinds = sorted({entry["action_id"] for entry in item["history"]
                            if entry["version"] > seen and "action_id" in entry})
            raise common.Refusal(f"{key} is at version {item['version']}, and you read {seen}. Changed since: "
                                 f"{', '.join(kinds) or 'the record'}. Read it again. Nothing was recorded.")
        # Every rule that needs no engine is checked on a copy first, so few batches stop halfway.
        trial = json.loads(json.dumps(record))
        for change in changes:
            common.apply(trial, change, self.repo)
        self.key, self.version, self.request, self.index = key, seen, request, 0
        self.work_id = item.get("id")
        for number, change in enumerate(changes):
            try:
                self.store(change, item, extra, steps, record)
                common.apply(record, change, self.repo)
                if change["kind"] == "problem":
                    item, extra, steps, _ = self.load(key)
            except common.Refusal as refusal:
                if self.version == seen:
                    raise common.Refusal(f"changes[{number}] ({change['kind']}): {refusal} Nothing was recorded.") from None
                self.keep(item, extra)
                stored = f"The {number} changes before it were recorded, and it may be recorded in part"
                raise common.Refusal(f"changes[{number}] ({change['kind']}): {refusal} {stored}. Read {key} again.") from None
            if change["kind"] != "problem":
                steps = self.engine.read("concord_work_trace", "resume", {"work_id": self.work_id}).get("steps", [])
        if not record.get("closed"):
            self.keep(item, extra, request)
        _, remaining = ([], []) if record.get("closed") else common.assess(record, self.repo)
        return {"key": key, "version": self.version, "remaining": self.open_steps(steps, remaining)}

    def _key(self):
        self.index += 1
        return f"{self.request}-{self.index}"

    def act(self, action, fields=None, evidence=None):
        value = {"work_id": self.work_id, "expected_version": self.version, "action_id": action,
                 "idempotency_key": self._key()}
        if fields is not None:
            value["fields"] = fields
        if evidence:
            value["evidence"] = evidence
        self.version = version_of(self.engine.invoke("concord_work_transition", "workflow_action", value))

    def revise(self, item, reason, **more):
        self.version = version_of(self.engine.invoke("concord_work_define", "revise_intent", {
            "work_id": self.work_id, "expected_version": self.version, "title": item["title"], "kind": item["kind"],
            "reason": reason[:256], "task": item["task"], "idempotency_key": self._key(), **more}))

    def keep(self, item, extra, request=None):
        """Store the fields that the engine lacks, under a new engine version.

        ``request`` names a call that is whole, so that its repeat is recognized.
        """
        if request:
            extra["calls"] = [*extra.get("calls", []), request][-8:]
        self.revise(item, "Update the record.")
        self.db.execute("INSERT INTO extra VALUES(?,?) ON CONFLICT(key) DO UPDATE SET document=excluded.document",
                        (self.key, json.dumps(extra, ensure_ascii=False)))

    def store(self, change, item, extra, steps, record):
        """Turn one change into the engine's operations."""
        kind = change["kind"]
        value = {k: v for k, v in change.items() if k != "kind"}
        done = {step["id"] for step in steps if step["completed"]}
        if kind == "problem":
            answer = self.engine.invoke("concord_work_define", "capture", {
                "title": value["title"], "kind": value["type_of_work"], "task": value["task"],
                "project_ids": [self.engine.scope["project_id"]], "human_key": self.key,
                "remote_issue_uuid": value["issue_uuid"], "url": value["issue_url"], "idempotency_key": self._key()})
            self.work_id = next(ref["id"] for ref in answer["changed_refs"] if ref["entity_kind"] == "work_item")
            self.version = version_of(answer)
        elif kind == "type":
            if not any(entry.get("action_id") == "record_intake" for entry in item["history"]):
                self.act("record_intake", {"outcome": "proceed"})
            self.act("pick_type", value)
        elif kind == "diagnosis":
            self.act("record_diagnosis", {**value, "note": "The cause is proven."})
        elif kind == "clarified":
            self.act("record_clarify", {"resolved_questions": value["resolved"], "note": value["note"]})
        elif kind == "contract":
            self.contract(value, item, record, "plan" in done)
        elif kind == "evidence":
            self.act("bind_evidence", {}, [{"kind": "verification", "authority": value.get("command", "local check run")[:256],
                                            "locator_kind": "commit", "locator": value["commit"]}])
            if value.get("outcomes"):
                extra.setdefault("proofs", []).append(value)
        elif kind == "review":
            self.review(value, record, done)
        elif kind == "delivered":
            self.act("record_delivery", {"delivery_artifact": value["link"], "delivery_state": "asserted"})
            extra["delivered"] = value
        elif kind == "close":
            waiting = [step["id"] for step in steps if not step["completed"]]
            if waiting:
                raise common.Refusal(f"Not closed. Steps not complete: {', '.join(waiting)}.")
            self.keep(item, extra, self.request)
            self.act("confirm_premise")
            self.act("complete", {"impact_verdict": "non-breaking"})
        elif kind == "answer":
            question = next(q for q in extra["questions"] if q["id"] == value["question_id"])
            question["answer"] = {k: v for k, v in value.items() if k != "question_id"}
        else:
            extra.setdefault(kind + "s", []).append(value)

    def contract(self, value, item, record, planned):
        plan = {"outcomes": [{"id": o["id"], "statement": o["statement"], "done_condition": o["done"],
                              "evidence": o["evidence"], "depends_on": []} for o in value["outcomes"]],
                "approach": value["approach"], "decisions": [], "touches": value["paths"],
                "merge_split": "One change.", "risks": value["risks"]}
        root = json.loads(common.git(self.repo, "show", f"{common.default_branch(self.repo)}:{common.REGISTRY}"))
        approved = {"spec_mandate": value["laws"], "law_modifies": [], "legislative_subjects": [],
                    "architecture_binding": {
                        "home_domain_id": root["root_domain_id"], "affected_domain_ids": [root["root_domain_id"]],
                        "domain_additions": [], "domain_modifies": [], "domain_relation_modifies": [],
                        "law_additions": [], "verification_obligations": []}}
        if not planned:
            self.act("record_plan", plan)
            self.act("approve_contract", {"contract_version": 1, **approved})
            self.act("complete_step", {"step_id": "plan", "note": "The plan is recorded and the contract is approved."})
            return
        self.act("record_plan", {**plan, "reason": value["reason"]})
        if value["laws"] != record.get("contract", {}).get("laws"):
            # The engine names no active contract version, so a later one is found by asking.
            for version in range(2, 20):
                try:
                    return self.revise(item, value["reason"], contract={"contract_version": version, **approved})
                except common.Refusal as refusal:
                    if "version" not in str(refusal) or version == 19:
                        raise

    def review(self, value, record, done):
        fields = {k: value[k] for k in ("reviewer", "result", "commit", "link", "note")}
        if value["scope"] == "part":
            return self.act("record_review", {"step_id": "implement", **fields})
        if "implement" not in done:
            parts = [review for review in record.get("reviews", []) if review["scope"] == "part"]
            if not parts:
                raise common.Refusal("The implement step needs a review of a part before the final review.")
            self.act("complete_step", {"step_id": "implement", **{k: parts[-1][k] for k in fields}})
        self.act("complete_step" if value["result"] == "pass" and "review" not in done else "record_review",
                 {"step_id": "review", **fields})

    def route(self, name, arguments, validated=True):
        if name == "concord_work_get":
            return self.get(arguments["key"])
        if name == "concord_work_record":
            return self.record(**arguments, validated=validated)
        return common.product(self.repo, self.engine.scope["repository_mode"])


if __name__ == "__main__":
    if sys.argv[1] == "schemas":
        sys.exit(common.main(None, common.tools(CHANGES)))
    try:
        front = Front(Engine(os.getcwd(), os.environ.get("CONCORD_SESSION", "")), os.getcwd(),
                      Path(os.environ["XDG_DATA_HOME"]) / "concord/extra.db")
    except common.Refusal as refusal:
        print(f"Refused: {refusal}")
        sys.exit(3)
    sys.exit(common.main(front.route, common.tools(CHANGES)))
