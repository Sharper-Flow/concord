"""Read what a run did and used from the host's own database."""

import json
import re
import sqlite3
from pathlib import Path

COUNTERS = ("requests", "input", "output", "reasoning", "cache_read", "cache_write")
CATEGORIES = ("engine", "planning", "helper", "skill", "code", "none", "mixed")
ENGINE_COMMAND = re.compile(r"(?:^|[;&|(\s/])concord\s+(?:-|[a-z])")


def usage():
    return dict.fromkeys(COUNTERS, 0)


def add(total, tokens, model=None):
    values = {"requests": 1, "input": tokens["input"], "output": tokens["output"],
              "reasoning": tokens["reasoning"], "cache_read": tokens["cache"]["read"],
              "cache_write": tokens["cache"]["write"]}
    for name, value in values.items():
        total[name] += value
    if model is not None:
        by_model = total.setdefault("by_model", {}).setdefault(model, usage())
        for name, value in values.items():
            by_model[name] += value


def text_of(content):
    return "\n".join(c.get("text", "") for c in content or [] if c.get("type") == "text")


def categories(name, value):
    """Return the categories one tool call belongs to."""
    if name.startswith("concord_"):
        return {"engine"}
    if name.startswith("linear"):
        return {"planning"}
    if name == "subagent":
        return {"helper"}
    if name == "skill":
        return {"skill"}
    if name == "execute":
        code = value.get("code", "")
        found = {category for category, word in (("planning", "tools.linear"),
                                                 ("engine", "tools.concord"),
                                                 ("helper", "tools.subagent")) if word in code}
        return found or {"code"}
    if name == "shell" and ENGINE_COMMAND.search(value.get("command", "")):
        return {"engine"}
    return {"code"}


def refusal(name, state, output):
    """Return the message of a failed call, or None."""
    if name.startswith("concord_"):
        try:
            answer = json.loads(output.split("\n")[0])
        except ValueError:
            answer = {}
        if answer.get("outcome") == "error":
            return (answer.get("error") or {}).get("message") or json.dumps(answer)[:600]
    if state.get("status") == "error":
        error = state.get("error")
        return (error.get("message") if isinstance(error, dict) else error) or output[:600]
    return None


def read(database, question_text):
    """Return usage, tool categories, commands, the final message and the answer."""
    connection = sqlite3.connect(f"file:{Path(database)}?mode=ro", uri=True)
    sessions = list(connection.execute("SELECT id, parent_id FROM session_v2 ORDER BY time_created"))
    roots = [identity for identity, parent in sessions if parent is None]
    if len(roots) != 1:
        raise ValueError(f"expected one primary session, found {len(roots)}")
    result = {"usage": {"agent": {**usage(), "by_model": {}}, "helpers": {**usage(), "by_model": {}},
                        "question": {**usage(), "by_model": {}}},
              "first_request_tokens": 0, "refusals": [], "commands": [], "helpers_started": len(sessions) - 1,
              "by_tool": {c: {"calls": 0, "refusals": 0, "request_usage": usage()} for c in CATEGORIES},
              "answer": "", "final_message": "", "errors": []}
    for identity, _ in sessions:
        root = identity == roots[0]
        asked = False
        rows = connection.execute("SELECT id, type, data FROM session_message WHERE session_id = ? "
                                  "ORDER BY seq", (identity,)).fetchall()
        for message, kind, data in rows:
            data = json.loads(data)
            if root and kind == "user" and data.get("text", "").strip() == question_text.strip():
                asked = True
            if kind != "assistant":
                continue
            parts = [json.loads(p) for (p,) in connection.execute(
                "SELECT data FROM session_part WHERE message_id = ? ORDER BY ordinal", (message,))]
            text = "\n".join(p["text"] for p in parts if p["type"] == "text" and p.get("text"))
            if data.get("error"):
                result["errors"].append(json.dumps(data["error"])[:600])
            tokens = data.get("tokens")
            model = "{providerID}/{id}".format(**data["model"])
            if asked:
                if text:
                    result["answer"] = text
                if tokens:
                    add(result["usage"]["question"], tokens, model)
                continue
            if root and text:
                result["final_message"] = text
            if tokens:
                add(result["usage"]["agent" if root else "helpers"], tokens, model)
                if root and not result["first_request_tokens"]:
                    result["first_request_tokens"] = tokens["input"] + tokens["cache"]["read"] + tokens["cache"]["write"]
            seen = set()
            for part in parts:
                if part["type"] != "tool":
                    continue
                state = part.get("state", {})
                value = state.get("input") if isinstance(state.get("input"), dict) else {}
                output = text_of(state.get("content"))
                found = categories(part["name"], value)
                seen |= found
                failed = refusal(part["name"], state, output)
                for category in found:
                    result["by_tool"][category]["calls"] += 1
                    result["by_tool"][category]["refusals"] += failed is not None
                if failed is not None:
                    request = value.get("request") if isinstance(value.get("request"), dict) else {}
                    action = (request.get("input") or {}).get("action_id")
                    operation = "/".join(x for x in (request.get("operation"), action) if x)
                    result["refusals"].append({"tool": part["name"], "operation": operation,
                                               "message": str(failed)[:600]})
                result["commands"].append({
                    "actor": "agent" if root else "helper", "tool": part["name"],
                    "input": json.dumps(value, ensure_ascii=False)[:2000],
                    "outcome": (("FAILED: " + str(failed)) if failed is not None else output)[:600]})
            if tokens:
                category = "none" if not seen else next(iter(seen)) if len(seen) == 1 else "mixed"
                add(result["by_tool"][category]["request_usage"], tokens)
    connection.close()
    return result
