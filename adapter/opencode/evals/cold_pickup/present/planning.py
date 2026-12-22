"""Render merged product and work facts as a planning document."""


def render_planning(facts, shas):
    """Return a JSON-ready document with issues and their comments.

    The earlier agent's last comment carries its progress and what it ran. The
    engine's evidence entry holds only a commit, so the command and its result
    live here for every route.
    """
    people = facts.get("people", {})
    issues = []
    states = {"captured": "Todo", "planned": "Todo",
              "implementing": "In Progress", "implemented": "In Progress",
              "merged": "Done"}
    for work in facts["work"]:
        key = work["key"]
        description = ("## Problem\n\n" + work["problem"] +
                       "\n\n## Affects\n\n" + work["affects"] +
                       "\n\n## End state\n\n" +
                       "\n".join("- " + item for item in work["end_state"]))
        comments = []
        for question in facts.get("questions", []):
            if question["work"] != key or question["status"] != "open":
                continue
            body = question["text"]
            body += "\n\nOwner: " + people.get(question["owner"], question["owner"])
            if question.get("options"):
                body += "\n\n" + "\n".join("- " + item for item in question["options"])
            for field, label in (("consequence", "Consequence"), ("blocks", "Blocks")):
                if question.get(field):
                    body += "\n\n" + label + ": " + question[field]
            comments.append({"author": people.get(question["asked_by"], question["asked_by"]),
                             "date": question["on"], "body": body})
        if work.get("progress"):
            on = [c["on"] for c in facts["history"] if c.get("work") == key][-1]
            comments.append({"author": people["agent"], "date": on,
                             "body": "\n\n".join(["Stopping here. " + work["progress"]] + [
                                 f"`{e['command']}` printed `{e['result']}` at {shas[e['commit']]}. {e['claim']}"
                                 for e in facts.get("evidence", []) if e["work"] == key])})
        for message in sorted((m for m in facts.get("messages", []) if m["work"] == key),
                              key=lambda m: m["on"]):
            comments.append({"author": people.get(message["by"], message["by"]),
                             "date": message["on"], "body": message["text"]})
        issues.append({"key": key, "uuid": work["uuid"], "title": work["title"],
                       "description": description,
                       "status": "Todo" if any(q["work"] == key and q["status"] == "open"
                                               for q in facts.get("questions", []))
                       else states[work["stage"]],
                       "url": "https://linear.app/ledgerline/issue/" + key,
                       "branch": work["branch"], "comments": comments})
    return {"issues": issues}
