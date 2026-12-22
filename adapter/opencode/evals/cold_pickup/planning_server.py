"""Serve a file-backed planning document over newline-delimited MCP stdio.

Run with: python3 planning_server.py /path/to/planning.json
Mutations update the document and the adjacent planning-log.jsonl.
"""
import datetime
import fcntl
import json
import os
import re
import sys
import tempfile
import uuid
from pathlib import Path


STATES = ("Todo", "In Progress", "Done")
TOOLS = {
    "get_issue": ({"id": "string"}, ["id"]),
    "list_issues": ({"query": "string", "team": "string", "state": "string"}, []),
    "list_comments": ({"issueId": "string"}, ["issueId"]),
    "save_comment": ({"issueId": "string", "body": "string"}, ["issueId", "body"]),
    "save_issue": ({"id": "string", "title": "string", "description": "string",
                    "state": "string", "team": "string"}, []),
    "list_issue_statuses": ({"team": "string"}, []),
}


class Planning:
    """Read and update the document and mutation log under a file lock."""

    def __init__(self, document):
        self.document = Path(document)
        self.log = self.document.with_name("planning-log.jsonl")
        self.lock = self.document.with_name("planning.lock")

    def call(self, name, arguments):
        if name not in TOOLS or not isinstance(arguments, dict):
            raise ValueError("Invalid request")
        fields, required = TOOLS[name]
        if (any(k not in fields or not isinstance(v, str) for k, v in arguments.items())
                or any(not arguments.get(k) for k in required)):
            raise ValueError("Invalid arguments")
        with self.lock.open("a+") as lock:
            fcntl.flock(lock, fcntl.LOCK_EX)
            data = json.loads(self.document.read_text(encoding="utf-8"))
            return self._execute(data, name, arguments)

    @staticmethod
    def _issue(data, identity):
        issue = next((i for i in data["issues"] if identity in (i["key"], i["uuid"])), None)
        if issue is None:
            raise ValueError("Issue not found")
        return issue

    def _commit(self, data, event):
        # Replace the document atomically so unlocked readers never see a partial JSON file.
        temporary = None
        try:
            with tempfile.NamedTemporaryFile("w", encoding="utf-8", dir=self.document.parent,
                                             delete=False) as stream:
                temporary = stream.name
                json.dump(data, stream, ensure_ascii=False, indent=2)
                stream.write("\n")
            with self.log.open("a", encoding="utf-8") as stream:
                stream.write(json.dumps(event, ensure_ascii=False) + "\n")
            os.replace(temporary, self.document)
            temporary = None
        finally:
            if temporary is not None:
                os.unlink(temporary)

    def _execute(self, data, name, args):
        if name == "get_issue":
            return self._issue(data, args["id"])
        if name == "list_issue_statuses":
            return [{"name": state} for state in STATES]
        if name == "list_issues":
            query = args.get("query", "").lower()
            return [issue for issue in data["issues"]
                    if query in (issue["key"] + " " + issue["title"] + " " + issue["description"]).lower()
                    and (not args.get("state") or issue["status"] == args["state"])]
        if name == "list_comments":
            return self._issue(data, args["issueId"])["comments"]
        if name == "save_comment":
            issue = self._issue(data, args["issueId"])
            comment = {"author": "Agent", "date": datetime.datetime.now(datetime.timezone.utc).isoformat(),
                       "body": args["body"]}
            issue["comments"].append(comment)
            self._commit(data, {"operation": name, "issueId": issue["uuid"], "comment": comment})
            return comment
        if args.get("state") and args["state"] not in STATES:
            raise ValueError("Unknown state")
        if args.get("id"):
            issue = self._issue(data, args["id"])
            for field in ("title", "description"):
                if field in args:
                    issue[field] = args[field]
            if "state" in args:
                issue["status"] = args["state"]
        else:
            if not args.get("title") or not args.get("team"):
                raise ValueError("Title and team are required")
            numbers = [int(m.group(1)) for i in data["issues"]
                       if (m := re.fullmatch(r"LED-(\d+)", i["key"]))]
            key = "LED-" + str(max(numbers, default=0) + 1)
            issue = {"key": key, "uuid": str(uuid.uuid4()), "title": args["title"],
                     "description": args.get("description", ""), "status": args.get("state", "Todo"),
                     "url": "https://linear.app/ledgerline/issue/" + key,
                     "branch": "", "comments": []}
            data["issues"].append(issue)
        self._commit(data, {"operation": name, "issue": issue})
        return issue


def handle(server, request):
    """Return a JSON-RPC response, or None for a notification."""
    if not isinstance(request, dict) or request.get("jsonrpc") != "2.0":
        return {"jsonrpc": "2.0", "id": None, "error": {"code": -32600, "message": "Invalid request"}}
    if "id" not in request:
        return None
    response = {"jsonrpc": "2.0", "id": request["id"]}
    method = request.get("method")
    params = request.get("params", {})
    try:
        if method == "initialize":
            result = {"protocolVersion": params.get("protocolVersion", "2024-11-05"),
                      "capabilities": {"tools": {}}, "serverInfo": {"name": "linear", "version": "1.0"}}
        elif method == "ping":
            result = {}
        elif method == "tools/list":
            result = {"tools": [{"name": name, "description": name.replace("_", " "),
                                  "inputSchema": {"type": "object",
                                                  "properties": {k: {"type": v} for k, v in fields.items()},
                                                  "required": required, "additionalProperties": False}}
                                 for name, (fields, required) in TOOLS.items()]}
        elif method == "tools/call":
            try:
                value = server.call(params["name"], params.get("arguments", {}))
                result = {"content": [{"type": "text", "text": json.dumps(value, ensure_ascii=False)}]}
            except (ValueError, KeyError):
                result = {"content": [{"type": "text", "text": "Invalid request"}], "isError": True}
        else:
            response["error"] = {"code": -32601, "message": "Method not found"}
            return response
        response["result"] = result
    except (TypeError, AttributeError):
        response["error"] = {"code": -32602, "message": "Invalid parameters"}
    return response


def main():
    server = Planning(sys.argv[1])
    for line in sys.stdin:
        try:
            request = json.loads(line)
        except json.JSONDecodeError:
            response = {"jsonrpc": "2.0", "id": None,
                        "error": {"code": -32700, "message": "Parse error"}}
        else:
            response = handle(server, request)
        if response is not None:
            print(json.dumps(response, ensure_ascii=False), flush=True)


if __name__ == "__main__":
    main()
