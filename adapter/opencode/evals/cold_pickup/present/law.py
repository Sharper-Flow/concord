"""Render rules and decisions as today's Concord law folder."""

import json

PRODUCT = "ledgerline"
ROOT_DOMAIN = "product-root:" + PRODUCT
REGISTRY = ".concord/docs/knowledge/domain-registry.json"
# One law ID for each decision, the same in every history.
LAW_IDS = {"export-complete": "LG-0001", "tenant-isolation": "LG-0002",
           "third-party": "LG-0003", "retention-30": "LG-0004",
           "retention-90": "LG-0005"}
TITLES = {"export-complete": "Exports are complete",
          "tenant-isolation": "The console shows a tenant only its own entries",
          "third-party": "The operator approves every company that receives entries",
          "retention-30": "Audit entries are kept for 30 days",
          "retention-90": "Audit entries are kept for 90 days"}

AGENTS_MD = """# Ledgerline agent instructions

- The rules that bind this product are in `.concord/law/`. Each decision file
  says who decided it.
- Planning is in Linear, team Ledgerline, through the `linear` tools.
- `README.md` lists the checks.
- Mira is the operator. {operator}
- {agent}
"""


def path(decision_id):
    return f".concord/law/decisions/{LAW_IDS[decision_id]}-{decision_id}.md"


def law_ids_at(facts, work, shas):
    """IDs of the decisions behind a work item's rules once ``shas`` exist."""
    replaced = {c["rule_change"]["to"] for c in facts["history"]
                if "rule_change" in c and c["id"] not in shas}
    gone = {c["rule_change"]["from"] for c in facts["history"]
            if "rule_change" in c and c["id"] in shas}
    return [LAW_IDS[rule["decision"]] for rule in facts["rules"]
            if rule["id"] in work["rules"] and rule["decision"] not in replaced | gone]


def decision_file(facts, decision):
    rule = next(rule for rule in facts["rules"] if rule["decision"] == decision["id"])
    operator = decision["decided_by"] == "mira"
    front = {"id": LAW_IDS[decision["id"]], "title": TITLES[decision["id"]],
             "authority": {"tier": "derived"}, "home_domain_id": ROOT_DOMAIN,
             "applies_to_domain_ids": [],
             "product_wide_rationale": "The product has one Domain, and the rule binds all of it."}
    lines = ["---", json.dumps(front, indent=2), "---",
             f"# {front['id']}: {front['title']}", "",
             "- **Status:** Accepted", f"- **Date:** {decision['on']}",
             f"- **Decided by:** {facts['people'][decision['decided_by']]}"]
    if operator:
        lines.append(f"- **Direction:** Mira approved this and wrote: \"{decision['quote']}\"")
    lines += ["", "## Context", "", f"The question was: {decision['question']}", "",
              "## Decision", "", decision["choice"], "", rule["statement"], "",
              "## Reason", "", decision["rationale"], "", "## Alternatives rejected", ""]
    lines += ["- " + item for item in decision["rejected"]]
    return "\n".join(lines) + "\n"


def commit_files(facts, commit):
    """Law files that this commit adds or deletes."""
    decisions = {decision["id"]: decision for decision in facts["decisions"]}
    if commit["id"] == "start":
        later = {c["rule_change"]["to"] for c in facts["history"] if "rule_change" in c}
        files = {path(d["id"]): decision_file(facts, d)
                 for d in facts["decisions"] if d["id"] not in later}
        files[REGISTRY] = json.dumps({
            "schema_version": "1.0", "product_key": PRODUCT, "root_domain_id": ROOT_DOMAIN,
            "domains": [{"domain_id": ROOT_DOMAIN, "name": facts["product"],
                         "purpose": facts["purpose"], "status": "current",
                         "architecture_relations": []}]}, indent=2) + "\n"
        files["AGENTS.md"] = AGENTS_MD.format(**facts["decision_owners"])
        return files
    if "rule_change" in commit:
        change = commit["rule_change"]
        return {path(change["from"]): None,
                path(change["to"]): decision_file(facts, decisions[change["to"]])}
    return {}
