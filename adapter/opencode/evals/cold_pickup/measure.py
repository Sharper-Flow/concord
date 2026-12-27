"""Read what a run did and used from the host's own database."""

import json
import re
import sqlite3
from pathlib import Path

COUNTERS = ("requests", "input", "output", "reasoning", "cache_read", "cache_write")
CATEGORIES = ("engine", "planning", "helper", "skill", "code", "none", "mixed")
# The program at the start of a command, not a search for the word or a commit message.
ENGINE_COMMAND = re.compile(r"(?:^|[;&|(\n])\s*(?:\w+=\S*\s+)*(?:[^\s;&|()]*/)?concord\s+(?:-|[a-z])")


def usage():
    return {**dict.fromkeys(COUNTERS, 0), "by_model": {}}


def add(total, tokens, model, requests=1):
    values = {"requests": requests, "input": tokens["input"], "output": tokens["output"],
              "reasoning": tokens["reasoning"], "cache_read": tokens["cache"]["read"],
              "cache_write": tokens["cache"]["write"]}
    for name, value in values.items():
        total[name] += value
    by_model = total["by_model"].setdefault(model, dict.fromkeys(COUNTERS, 0))
    for name, value in values.items():
        by_model[name] += value


def text_of(content):
    return "\n".join(c.get("text", "") for c in content or [] if c.get("type") == "text")


def clip(text, head, tail):
    """Keep both ends: a check prints its verdict last."""
    cut = len(text) - head - tail
    return text if cut <= 0 else f"{text[:head]}\n[omitted {cut} characters]\n{text[-tail:]}"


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
            answer = None
        if isinstance(answer, dict) and answer.get("outcome") == "error":
            return (answer.get("error") or {}).get("message") or json.dumps(answer)[:600]
    if state.get("status") == "error":
        error = state.get("error")
        return (error.get("message") if isinstance(error, dict) else error) or output[:600]
    return None


def nested_concord_calls(state):
    """Read Concord calls the host recorded inside one execute tool part."""
    for row in (state.get("metadata") or {}).get("toolCalls", []):
        name = row.get("tool", "")
        if not name.startswith("concord."):
            continue
        entry = name.removeprefix("concord.")
        metadata = row.get("metadata") or {}
        error = metadata.get("error") or {}
        operation = metadata.get("operation", entry)
        if operation == "workflow_action":
            operation = f"{operation}/{entry}"
        status = row.get("status")
        outcome = metadata.get("outcome")
        if status == "error" or outcome == "error":
            result = "error"
            message = error.get("message") or error.get("kind") or "Concord call failed"
        elif status == "completed" and outcome == "ok":
            result, message = "ok", ""
        else:
            result, message = "unknown", "Concord call result"
        yield metadata.get("tool", name), operation, row.get("input", {}), result, message


def blank():
    """Return the measurements of a run that did nothing."""
    return {"usage": {"agent": usage(), "helpers": usage(), "question": usage()},
            "first_request_tokens": 0, "refusals": [], "commands": [], "helpers_started": 0,
            "by_tool": {c: {"calls": 0, "refusals": 0, "request_usage": usage()} for c in CATEGORIES},
            "answer": "", "final_message": "", "errors": [], "ended": {}}


def read(database, question_text):
    """Return usage, tool categories, commands, the final message and the answer.

    ``ended`` is the primary session's last idle record before the fixed question.
    Everything that any session did after the question belongs to the question.
    """
    connection = sqlite3.connect(f"file:{Path(database)}?mode=ro", uri=True)
    sessions = list(connection.execute(
        "SELECT id, parent_id, model, tokens_input, tokens_output, tokens_reasoning, tokens_cache_read, "
        "tokens_cache_write FROM session_v2 ORDER BY time_created"))
    roots = [identity for identity, parent, *_ in sessions if parent is None]
    if len(roots) != 1:
        raise ValueError(f"expected one primary session, found {len(roots)}")
    result = {**blank(), "helpers_started": len(sessions) - 1}
    question_at = min((created for created, data in connection.execute(
        "SELECT time_created, data FROM session_message WHERE session_id = ? AND type = 'user'", (roots[0],))
        if json.loads(data).get("text", "").strip() == question_text.strip()), default=float("inf"))
    for identity, _, model, *unseen in sessions:
        root = identity == roots[0]
        actor = result["usage"]["agent" if root else "helpers"]
        model = "{providerID}/{id}".format(**json.loads(model)) if model else None
        rows = connection.execute("SELECT id, type, time_created, data FROM session_message "
                                  "WHERE session_id = ? ORDER BY seq", (identity,)).fetchall()
        for message, kind, created, data in rows:
            data = json.loads(data)
            asked = created >= question_at
            if root and kind == "idle" and not asked:
                result["ended"] = data
            if data.get("model"):
                model = "{providerID}/{id}".format(**data["model"])
            tokens = data.get("tokens")
            if tokens:
                add(result["usage"]["question"] if asked else actor, tokens, model)
                spent = (tokens["input"], tokens["output"], tokens["reasoning"], tokens["cache"]["read"],
                         tokens["cache"]["write"])
                unseen = [total - value for total, value in zip(unseen, spent)]
            if kind != "assistant":
                continue
            parts = [json.loads(p) for (p,) in connection.execute(
                "SELECT data FROM session_part WHERE message_id = ? ORDER BY ordinal", (message,))]
            text = "\n".join(p["text"] for p in parts if p["type"] == "text" and p.get("text"))
            if data.get("error"):
                result["errors"].append(json.dumps(data["error"])[:600])
            if asked:
                if root and text and tokens and not data.get("error"):
                    result["answer"] = text
                continue
            if root and text:
                result["final_message"] = text
            if root and tokens and not result["first_request_tokens"]:
                result["first_request_tokens"] = tokens["input"] + tokens["cache"]["read"] + tokens["cache"]["write"]
            seen = set()
            for part in parts:
                if part["type"] != "tool":
                    continue
                state = part.get("state", {})
                value = state.get("input") if isinstance(state.get("input"), dict) else {}
                output = text_of(state.get("content"))
                found = categories(part["name"], value)
                nested = list(nested_concord_calls(state)) if part["name"] == "execute" else []
                if nested:
                    found.discard("engine")
                    seen.add("engine")
                seen |= found
                failed = refusal(part["name"], state, output)
                for category in found:
                    result["by_tool"][category]["calls"] += 1
                    result["by_tool"][category]["refusals"] += failed is not None
                for tool, operation, nested_input, outcome, message in nested:
                    result["by_tool"]["engine"]["calls"] += 1
                    result["by_tool"]["engine"]["refusals"] += outcome == "error"
                    if outcome == "error":
                        result["refusals"].append({"tool": tool, "operation": operation, "message": message[:600]})
                    prefix = {"ok": "", "error": "FAILED: ", "unknown": "UNKNOWN: "}[outcome]
                    result["commands"].append({
                        "actor": "agent" if root else "helper", "tool": tool,
                        "input": clip(json.dumps(nested_input, ensure_ascii=False), 1500, 1000),
                        "outcome": clip(prefix + message, 600, 900),
                    })
                if failed is not None:
                    request = value.get("request") if isinstance(value.get("request"), dict) else {}
                    action = (request.get("input") or {}).get("action_id")
                    operation = "/".join(x for x in (request.get("operation"), action) if x)
                    result["refusals"].append({"tool": part["name"], "operation": operation,
                                               "message": str(failed)[:600]})
                result["commands"].append({
                    "actor": "agent" if root else "helper", "tool": part["name"],
                    "input": clip(json.dumps(value, ensure_ascii=False), 1500, 1000),
                    "outcome": clip("FAILED: " + str(failed) if failed is not None else output, 600, 900)})
            if tokens:
                category = "none" if not seen else next(iter(seen)) if len(seen) == 1 else "mixed"
                add(result["by_tool"][category]["request_usage"], tokens, model)
        # The host may bill a call, such as a context summary, to the session without a message.
        if any(value < 0 for value in unseen):
            raise ValueError("the messages used more tokens than their session: " + identity)
        if any(unseen):
            rest = dict(zip(("input", "output", "reasoning", "read", "write"), unseen))
            add(actor, {**rest, "cache": rest}, model, requests=0)
    connection.close()
    return result
