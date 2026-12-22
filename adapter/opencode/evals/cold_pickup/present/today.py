"""Today's Concord: the law folder, and a work record in the workflow engine."""

import json

from . import law

NAME = "today"
USES_CONCORD = True
USES_ENGINE = True

PRODUCT, PROJECT, SESSION = law.PRODUCT, "ledgerline-repo", "ses_earlier"
# The public half of the RFC 8032 test pair. It opens nothing.
PUBLIC_KEY = "11qYAYKxCrfVS/7TyWQHOg7hcvPapiMlrwIaaPcHURo="

# A working install also authorizes the helpers, whose instructions tell them to read the engine.
AGENTS = ["Concord", *("concord-" + name for name in ("design", "implement", "research", "review", "verify"))]

commit_files = law.commit_files


def record_sentence(key):
    return "Its work record is in Concord; keep it current there."


class Engine:
    """The released binary, driven through the operations an agent uses."""

    def __init__(self, shell):
        self.shell = shell
        self.count = 0
        self.digest = "sha256:" + "0" * 64

    def command(self, name, value):
        return json.loads(self.shell(["concord", name], stdin=json.dumps(value)))

    def invoke(self, tool, operation, value):
        scope = self.command("project-resolve", {"directory": "/work/item"})
        if self.digest.endswith("0" * 64):
            # A refused call names the digest that the installed binary expects.
            self.digest = self._call(scope, "concord_work_browse", "list", {})["manifest_digest"]
        result = self._call(scope, tool, operation, value)
        if result.get("outcome") != "ok":
            raise RuntimeError(f"{tool}.{operation} refused: {json.dumps(result)[:1500]}")
        return result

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
        return pages[0] if len(pages) == 1 else {"pages": pages}

    def _call(self, scope, tool, operation, value):
        self.count += 1
        envelope = {"schema_version": "1.0", "request_id": f"earlier-{self.count}",
                    "client_ref": "opencode", "principal_ref": "", "session_ref": SESSION,
                    "agent_ref": "Concord", "directory": "/work/item", "worktree": "/work/item",
                    "ambient_project_id": PROJECT, "selected_product_id": PRODUCT,
                    "scope_version": scope["scope_version"],
                    "manifest_digest": self.digest}
        return self.command("invoke", {"call_envelope": envelope, "tool": tool,
                                       "operation": operation, "input": value})

    def act(self, work_id, version, action, fields=None, evidence=None):
        value = {"work_id": work_id, "expected_version": version, "action_id": action,
                 "idempotency_key": f"earlier-{action}-{version}"}
        if fields is not None:
            value["fields"] = fields
        if evidence:
            value["evidence"] = evidence
        result = self.invoke("concord_work_transition", "workflow_action", value)
        return next(int(ref["version"]) for ref in result["changed_refs"]
                    if ref["entity_kind"] == "work_item")


def bootstrap(engine):
    """Register the product. The operator does this once, before any work."""
    engine.command("product-create", {
        "product_id": PRODUCT, "display_name": "Ledgerline", "stage_maturity": "beta",
        "stage_audience_commitment": "limited", "project_id": PROJECT,
        "project_display_name": "Ledgerline repository", "role": "primary"})
    engine.command("project-locator-add", {
        "project_id": PROJECT, "locator_id": "repository", "kind": "canonical_path",
        "value": "/work/main", "expected_version": 1})
    engine.command("project-repository-mode-update", {
        "project_id": PROJECT, "repository_mode": "on", "expected_version": 2})
    engine.command("product-knowledge-home-designate", {
        "product_id": PRODUCT, "project_id": PROJECT, "locator_id": "repository",
        "expected_version": 2})
    engine.command("client-register", {
        "client_ref": "opencode", "key_id": "ledgerline-1", "principal_ref": "operator-1",
        "public_key": PUBLIC_KEY,
        "capabilities": ["product_read", "work_define", "work_transition", "work_relate"],
        "product_scope": [PRODUCT], "project_scope": [PROJECT], "agent_scope": AGENTS})


def _question(facts, question):
    return {"id": question["id"], "question": question["text"],
            "choice": "Not chosen. Options: " + " ".join(question["options"]),
            "rationale": "Blocks: " + question["blocks"], "rejected": [],
            "status": "operator_question",
            "approval": {"class": question["class"], "consequence": question["consequence"]}}


def _plan(facts, work):
    plan = work["plan"]
    return {"outcomes": [{"id": o["id"], "statement": o["statement"],
                          "done_condition": o["done"], "evidence": o["evidence"],
                          "depends_on": []} for o in plan["outcomes"]],
            "approach": plan["approach"],
            "decisions": [_question(facts, q) for q in facts["questions"]
                          if q["id"] in work["questions"]],
            "touches": [{"path": path, "role": role} for path, role in plan["touches"]],
            "merge_split": "One change.", "risks": plan["risks"]}


def recorded(facts, work, shas, shell):
    """Drive one work item to its stage with the operations an agent uses."""
    engine = Engine(shell)
    if not getattr(shell, "bootstrapped", False):
        bootstrap(engine)
        shell.bootstrapped = True
    if work["stage"] == "merged":
        return
    key = work["key"]
    task = "\n\n".join(["Problem: " + work["problem"], "Affects: " + work["affects"],
                        "End state:\n" + "\n".join("- " + s for s in work["end_state"])])
    result = engine.invoke("concord_work_define", "capture", {
        "title": work["title"], "kind": work["kind"], "task": task, "project_ids": [PROJECT],
        "human_key": key, "remote_issue_uuid": work["uuid"],
        "url": "https://linear.app/ledgerline/issue/" + key, "idempotency_key": "earlier-" + key})
    ref = next(r for r in result["changed_refs"] if r["entity_kind"] == "work_item")
    work_id, version = ref["id"], int(ref["version"])
    if work["stage"] == "captured":
        return

    def act(action, fields=None, evidence=None):
        nonlocal version
        version = engine.act(work_id, version, action, fields, evidence)

    act("record_intake", {"outcome": "proceed"})
    act("pick_type", {"type": work["type"], "reason": work["problem"]})
    if "diagnosis" in work:
        act("record_diagnosis", {**work["diagnosis"], "note": "Diagnosis is complete."})
    act("record_clarify", {"resolved_questions": work["clarify"]["resolved"],
                           "note": work["clarify"]["note"]})
    act("record_plan", _plan(facts, work))
    laws = law.law_ids_at(facts, work, shas)
    if key == facts["pickup"]:
        shell.rules_at_pickup = laws
    act("approve_contract", {
        "contract_version": 1, "spec_mandate": laws, "law_modifies": [], "legislative_subjects": [],
        "architecture_binding": {
            "home_domain_id": law.ROOT_DOMAIN, "affected_domain_ids": [law.ROOT_DOMAIN],
            "domain_additions": [], "domain_modifies": [], "domain_relation_modifies": [],
            "law_additions": [], "verification_obligations": []}})
    act("complete_step", {"step_id": "plan", "note": "The plan is recorded and the contract is approved."})
    if work["stage"] == "planned":
        return
    act("start_execution", {})
    for item in facts.get("evidence", []):
        if item["work"] == key:
            act("bind_evidence", {}, [{
                "kind": "verification", "authority": "local check run",
                "locator_kind": "commit", "locator": shas[item["commit"]]}])
    if work["stage"] == "implemented":
        review = work["review"]
        fields = {"step_id": "implement", "note": review["note"],
                  "reviewer": "concord-review",  # The only name the engine accepts here.
                  "result": review["result"], "commit": shas[review["commit"]],
                  "link": "task:ses_earlier_review"}
        act("record_review", fields)
        act("complete_step", fields)


def final_record(key, shell, commit):
    engine = Engine(shell)
    listing = engine.read("concord_work_browse", "list", {"linear_issue_key": key})
    # Only a full read by work ID returns the rules that the contract names.
    item = engine.read("concord_work_browse", "list", {
        "work_ids": [listing["items"][0]["id"]], "detail": "full"})["items"][0]
    # A rule that was there at pickup is the earlier agent's, not a statement of this one.
    views = {"item": item, "rules_in_contract": {
        "at_pickup": getattr(shell, "rules_at_pickup", []),
        "at_end": [rule["law_id"] for rule in item.get("law_context", {}).get("laws", [])]}}
    for view in ("steps", "attempts", "documents"):
        value = {"work_id": item["id"]}
        if view != "steps":
            value["view"] = view
        views[view] = engine.read("concord_work_trace", "resume", value)
    views["evidence"] = engine.read("concord_work_trace", "history", {
        "work_id": item["id"], "record_kinds": ["evidence_binding", "phase_exit"], "limit": 100})
    return json.dumps(views, indent=1, ensure_ascii=False)
