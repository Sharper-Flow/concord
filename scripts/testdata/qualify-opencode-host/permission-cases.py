"""Synthetic effective-permission cases and their evidence requirements."""

CASES = (
    {"name": "allow", "effect": "allow", "rules": [("*", "allow")]},
    {"name": "ask", "effect": "ask", "rules": [("*", "ask")]},
    {"name": "deny", "effect": "removed", "rules": [("*", "deny")]},
    {"name": "specific_allow", "effect": "allow",
     "rules": [("*", "deny"), ("touch qualification-specific_allow", "allow")]},
    {"name": "specific_deny", "effect": "deny",
     "rules": [("*", "allow"), ("touch qualification-specific_deny", "deny")]},
    {"name": "broad_ask_last", "effect": "ask",
     "rules": [("touch qualification-broad_ask_last", "allow"), ("*", "ask")]},
    {"name": "explore_allow", "effect": "allow", "agent": "concord-explore",
     "command": "git rev-parse --is-inside-work-tree", "output": "true\n"},
    {"name": "explore_deny", "effect": "deny", "agent": "concord-explore"},
    {"name": "planner_allow", "effect": "allow", "agent": "Concord-Planner",
     "command": "git rev-parse --is-inside-work-tree", "output": "true\n"},
    {"name": "planner_ask", "effect": "ask", "agent": "Concord-Planner"},
)


def evaluate(case, session, requests, tools, marker, rejected, offered, agents, idle):
    """Require the native request, tool result and marker to agree."""
    effect = case["effect"]
    command = case.get("command", "touch qualification-" + case["name"])
    agent = case.get("agent", "qualification-" + case["name"])
    offered = [names for names in offered if names]
    if len(agents) < 2 or any(actual != agent for actual in agents) or not offered:
        return False
    if effect == "removed":
        return idle and all("shell" not in names for names in offered) and not tools and not requests and not rejected and not marker
    matching = [tool for tool in tools
                if tool.get("name") == "shell"
                and tool.get("state", {}).get("input", {}).get("command") == command]
    if len(matching) != 1 or len(tools) != 1 or "shell" not in offered[0]:
        return False
    state = matching[0]["state"]
    if effect == "allow":
        output = case.get("output", "(no output)")
        return (not requests and not rejected and marker == ("output" not in case)
                and state.get("status") == "completed"
                and state.get("metadata", {}).get("exit") == 0
                and state.get("content") == [{"type": "text", "text": output}])
    if effect == "deny":
        return (not requests and not rejected and not marker and state.get("status") == "error"
                and state.get("error") == {"type": "permission.rejected", "message": "Permission denied: shell"})
    return (len(requests) == 1 and requests[0].get("action") == "shell"
            and requests[0].get("sessionID") == session
            and requests[0].get("resources") == [command]
            and requests[0].get("source", {}).get("type") == "tool"
            and requests[0].get("source", {}).get("id") == matching[0].get("id")
            and rejected and not marker and state.get("status") == "error"
            and state.get("error") == {"type": "aborted", "message": "The user declined this tool call"})
