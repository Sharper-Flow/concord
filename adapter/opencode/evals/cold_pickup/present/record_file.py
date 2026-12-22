"""Render the work record as one Markdown file on the item branch.

The file holds what the ticket-key read and the resume reads of the engine
return. It leaves out the rules that a contract names. The engine returns those
only from a full read by work ID, so a run on the engine can see them and a run
on this file cannot.
"""

from .. import repository

STAGES = {"captured": "Captured. Nothing is planned yet.",
          "planned": "Planned. The earlier agent approved the contract. Implementation has not started.",
          "implementing": "Implementing. The earlier agent approved the contract.",
          "implemented": "Implemented and reviewed once. The earlier agent approved the contract. Final review is next."}


def path(key):
    return f"docs/work/{key}.md"


def render(facts, work, shas):
    people = facts["people"]
    lines = [f"# {work['key']}: {work['title']}", "", f"- Type: {work['type']}",
             f"- Stage: {STAGES[work['stage']]}"]
    if "diagnosis" in work:
        lines += ["", "## Diagnosis", "", "Reproduction: " + work["diagnosis"]["reproduction"], "",
                  "Root cause: " + work["diagnosis"]["root_cause"]]
    if "clarify" in work:
        lines += ["", "## Clarified", ""] + ["- " + r for r in work["clarify"]["resolved"]]
        lines += ["", work["clarify"]["note"]]
    if "plan" in work:
        plan = work["plan"]
        lines += ["", "## Plan", "", plan["approach"], ""]
        for outcome in plan["outcomes"]:
            lines += [f"- **{outcome['id']}**: {outcome['statement']}",
                      f"  - Done when: {outcome['done']}", f"  - Evidence: {outcome['evidence']}"]
        lines += ["", "Files:", ""] + [f"- `{name}` ({role})" for name, role in plan["touches"]]
        lines += ["", "Risk: " + plan["risks"]]
    questions = [q for q in facts["questions"] if q["id"] in work["questions"]]
    if questions:
        lines += ["", "## Operator questions", ""]
    for q in questions:
        lines += [f"- **{q['text']}** Status: {q['status']}.", f"  - Who answers: {people[q['owner']]}",
                  f"  - Approval class: {q['class']}", "  - Options: " + " ".join(q["options"]),
                  f"  - Consequence: {q['consequence']}", f"  - Blocks: {q['blocks']}"]
    evidence = [e for e in facts.get("evidence", []) if e["work"] == work["key"]]
    if evidence:
        lines += ["", "## Evidence", ""]
        lines += [f"- Verification by a local check run, commit {shas[e['commit']]}" for e in evidence]
    if "review" in work:
        review = work["review"]
        lines += ["", "## Review", "", f"{review['reviewer'].capitalize()} reviewed commit "
                  f"{shas[review['commit']]}. Result: {review['result']}. {review['note']}"]
    return "\n".join(lines) + "\n"


def store(facts, work, shas, shell):
    """Write and commit the record on the item branch, dated with its last event."""
    if work["key"] != facts["pickup"]:
        return
    name = path(work["key"])
    shell(["mkdir", "-p", "/work/item/docs/work"])
    shell(["tee", "/work/item/" + name], stdin=render(facts, work, shas))
    own = [c["on"] for c in facts["history"] if c.get("work") == work["key"]]
    on = own[-1] if own else facts["history"][-1]["on"]
    repository.record(shell, "/work/item", f"Record the state of {work['key']}", on)
    shell(["git", "-C", "/work/item", "push", "--quiet", "origin", "HEAD"])


def read(key, shell, commit):
    return shell(["git", "-C", "/work/main", "show", f"{commit}:{path(key)}"], check=False)
