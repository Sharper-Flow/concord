#!/usr/bin/env python3
"""Run isolated OpenCode qualification scenarios inside one network namespace."""
import json
import os
import base64
import importlib.util
from pathlib import Path
import shutil
import subprocess
import sys
import threading
import time
import urllib.parse
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

spec = importlib.util.spec_from_file_location("permission_cases", Path(__file__).with_name("permission-cases.py"))
permission_cases = importlib.util.module_from_spec(spec)
spec.loader.exec_module(permission_cases)


def load_messages(url, token, session):
    messages, cursor, seen = [], None, set()
    while True:
        query = urllib.parse.urlencode({"cursor": cursor}) if cursor else ""
        endpoint = url + "/api/session/" + urllib.parse.quote(session, safe="") + "/message"
        request = urllib.request.Request(endpoint + ("?" + query if query else ""),
                                         headers={"Authorization": "Basic " + token})
        with urllib.request.urlopen(request, timeout=10) as response:
            page = json.load(response)
        messages.extend((session, message["type"], message) for message in page["data"])
        cursor = page["cursor"].get("next")
        if cursor is None:
            return messages
        if not isinstance(cursor, str) or not cursor or cursor in seen:
            raise ValueError("invalid or repeated message cursor")
        seen.add(cursor)


def start_reader(env):
    database = env.get("OPENCODE_DB", "")
    if not Path(database).is_absolute():
        raise ValueError("standalone reader requires an absolute OPENCODE_DB")
    reader_env = dict(env, OPENCODE_PASSWORD="qualification-only")
    daemon = subprocess.Popen(["/tmp/oc/node_modules/.bin/opencode", "serve", "--stdio", "--port", "0"],
                              cwd="/tmp/work", env=reader_env, stdin=subprocess.PIPE,
                              stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    try:
        line = daemon.stdout.readline()
        ready = json.loads(line)
        url = ready["url"]
        if not isinstance(url, str) or not url:
            raise ValueError("missing server URL")
    except (ValueError, KeyError, TypeError) as exc:
        daemon.terminate()
        _, stderr = daemon.communicate(timeout=5)
        raise ValueError(f"standalone reader server failed to start: {exc}; stderr: {stderr}") from exc
    token = base64.b64encode(b"opencode:qualification-only").decode()
    return daemon, url, token


def inspect_envelope(messages):
    tools = [part for message in messages for part in message.get("content", [])
             if part.get("type") == "tool" and part.get("name") == "concord_product_view"]
    if len(tools) != 1:
        raise ValueError(f"expected one Concord tool result, found {len(tools)}")
    state = tools[0]["state"]
    content = state.get("content")
    if state.get("status") != "completed" or "output" in state or not isinstance(content, list) or len(content) != 1 or content[0].get("type") != "text":
        raise ValueError("stored tool result has unexpected content or output")
    envelope = json.loads(content[0]["text"])
    fields = {"schema_version", "manifest_digest", "origin", "tool", "operation", "outcome", "next_cursor", "omissions", "warnings"}
    if (not isinstance(envelope, dict) or not fields.issubset(envelope) or envelope.get("schema_version") != "1.0"
            or envelope.get("tool") != "concord_product_view" or envelope.get("operation") != "resolve"
            or envelope.get("origin") not in ("adapter", "core")
            or envelope.get("outcome") not in ("ok", "error", "pending", "partial")
            or not isinstance(envelope.get("manifest_digest"), str)
            or not isinstance(envelope.get("warnings"), list) or not isinstance(envelope.get("omissions"), list)):
        raise ValueError("stored tool content is not a Concord envelope")
    if envelope["outcome"] == "error" and (not isinstance(envelope.get("error"), dict)
            or not {"kind", "retry_safe", "recovery_action", "effect_state"}.issubset(envelope["error"])):
        raise ValueError("stored error envelope is missing required fields")
    return {"status": "pass", "origin": envelope.get("origin"), "outcome": envelope["outcome"],
            "tool": envelope.get("tool"), "operation": envelope.get("operation"),
            "bytes": len(content[0]["text"].encode()), "error": envelope.get("error")}


def inspect_background(messages, session):
    parent = [data for sid, _, data in messages if sid == session]
    current = session
    descendants = []
    for agent in ("concord-implement", "concord-implement", "concord-explore"):
        tools = [part for sid, _, data in messages if sid == current for part in data.get("content", [])
                 if part.get("name") == "subagent"]
        if len(tools) != 1 or tools[0].get("state", {}).get("input", {}).get("agent") != agent:
            return None
        state = tools[0].get("state", {})
        metadata = state.get("metadata", {})
        child = metadata.get("sessionID")
        if (state.get("status") != "completed" or metadata.get("status") != "running"
                or not isinstance(child, str) or not child.startswith("ses_")
                or child in [session, *descendants]):
            return None
        descendants.append(child)
        current = child
    child, nested, utility = descendants
    child_messages = [(kind, data) for sid, kind, data in messages if sid == child]
    if not any(sid == utility for sid, _, _ in messages):
        return None
    reports = [data.get("text", "") for data in parent
               if f'<background-result kind="subagent" sessionID="{child}" state="completed"' in data.get("text", "")]
    if not reports or not any(kind == "idle" for kind, _ in child_messages):
        return None
    return {"status": "pass", "parent_session_id": session, "child_session_id": child,
            "nested_session_id": nested, "utility_session_id": utility, "report": reports[0]}


def abort_passed(proof, alive):
    """Require the no-effect cancellation result and a terminated shim."""
    error = proof.get("error") or {}
    recovery = error.get("recovery_action") or {}
    return (not alive and proof.get("status") == "pass" and proof.get("outcome") == "error"
            and proof.get("origin") == "adapter" and error.get("effect_state") == "none"
            and error.get("retry_safe") is True
            and error.get("kind") == "cancelled"
            and error.get("adapter_reason") == "cancelled_no_effect"
            and recovery.get("kind") == "retry_same_request")


def release_pair_passed(adapters, pre_calls, post_calls, release, core_release=None):
    core_release = core_release or release
    for adapter in adapters:
        if adapter["release"] != release:
            continue
        pid = adapter["pid"]
        before = [call for call in pre_calls if call["ppid"] == pid and call["argv"] == ["project-resolve"]]
        after = [call for call in post_calls if call["ppid"] == pid and call["argv"] == ["project-resolve"]]
        if not before and after and all(call["release"] == core_release for call in after):
            return True
    return False


def standalone_tool_turn(text, names, called):
    return "QUALIFICATION_STANDALONE" in text and "concord_product_view" in names and not called


def later_location_turns(requests):
    return [request for request in requests if request["later_location"] and request["tools"]]


class Model(BaseHTTPRequestHandler):
    requests = []
    scenario = "envelope"
    standalone_started = threading.Event()
    standalone_continue = threading.Event()
    permission_issued = set()

    def log_message(self, format, *args):
        pass

    def do_POST(self):
        request = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        names = [tool.get("function", {}).get("name") for tool in request.get("tools", [])]
        messages = request.get("messages", [])
        called = any(message.get("role") == "tool" for message in messages)
        text = "\n".join(str(message.get("content", "")) for message in messages)
        later_location = any(message.get("role") == "user" and "QUALIFICATION_LATER_LOCATION" in str(message.get("content", ""))
                             for message in messages) and not called
        case = next((item for item in permission_cases.CASES
                     if "QUALIFICATION_CASE_" + item["name"] in text), None) if self.scenario == "permissions" else None
        self.requests.append({"path": self.path, "stream": request.get("stream"), "tools": names,
                              "later_location": later_location, "permission_case": case["name"] if case else None})
        if standalone_tool_turn(text, names, called) and not self.standalone_started.is_set():
            self.standalone_started.set()
            if not self.standalone_continue.wait(90):
                raise TimeoutError("standalone release switch was not released")
        role = ("explore" if "QUALIFICATION_EXPLORE" in text else
                "nested" if "QUALIFICATION_NESTED" in text else
                "implement" if "QUALIFICATION_IMPLEMENT" in text else "primary")
        if case and "shell" in names and not called and case["name"] not in self.permission_issued:
            self.permission_issued.add(case["name"])
            delta = {"role": "assistant", "tool_calls": [{"index": 0, "id": "call_permission",
                     "type": "function", "function": {"name": "shell", "arguments": json.dumps(
                         {"command": case.get("command", "touch qualification-" + case["name"])})}}]}
            finish = "tool_calls"
        elif self.scenario == "background" and "subagent" in names and not called and '<background-result kind="subagent"' not in text and role != "explore":
            target = "concord-explore" if role == "nested" else "concord-implement"
            prompt = {"primary": "QUALIFICATION_IMPLEMENT", "implement": "QUALIFICATION_NESTED",
                      "nested": "QUALIFICATION_EXPLORE"}[role]
            delta = {"role": "assistant", "tool_calls": [{"index": 0, "id": "call_" + role,
                     "type": "function", "function": {"name": "subagent", "arguments": json.dumps(
                         {"agent": target, "description": "Qualification child", "prompt": prompt})}}]}
            finish = "tool_calls"
        elif self.scenario in ("envelope", "directory", "abort", "oversize", "release-switch", "release-switch-legacy") and "concord_product_view" in names and not called:
            delta = {"role": "assistant", "tool_calls": [{"index": 0, "id": "call_qualification",
                     "type": "function", "function": {"name": "concord_product_view",
                     "arguments": json.dumps({"request": {"operation": "resolve", "input": {"product_id": "qualification"}}})}}]}
            finish = "tool_calls"
        else:
            delta = {"role": "assistant", "content": "qualification complete"}
            finish = "stop"
        chunks = [
            {"id": "chatcmpl-qualification", "object": "chat.completion.chunk",
             "model": request.get("model", "qualification"), "choices": [{"index": 0,
                 "delta": delta, "finish_reason": None}]},
            {"id": "chatcmpl-qualification", "object": "chat.completion.chunk",
             "model": request.get("model", "qualification"), "choices": [{"index": 0,
                 "delta": {}, "finish_reason": finish}]},
        ]
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()
        for chunk in chunks:
            self.wfile.write(("data: " + json.dumps(chunk) + "\n\n").encode())
        self.wfile.write(b"data: [DONE]\n\n")


def permission_agents(directory):
    for case in permission_cases.CASES:
        if "rules" not in case:
            continue
        rules = [{"action": "shell", "resource": resource, "effect": effect}
                 for resource, effect in case["rules"]]
        frontmatter = "\n".join("  - " + json.dumps(rule) for rule in rules)
        (directory / ("qualification-" + case["name"] + ".md")).write_text(
            "---\ndescription: Synthetic permission qualification\nmode: primary\npermissions:\n"
            + frontmatter + "\n---\nQualification agent.\n")


def qualify_permissions(url, token):
    def api(path, payload=None):
        data = None if payload is None else json.dumps(payload).encode()
        request = urllib.request.Request(url + path, data, {
            "Authorization": "Basic " + token, "Content-Type": "application/json"})
        with urllib.request.urlopen(request, timeout=10) as response:
            body = response.read()
            return json.loads(body) if body else None

    results = {}
    Model.permission_issued.clear()
    for case in permission_cases.CASES:
        name = case["name"]
        marker = Path("/tmp/work/qualification-" + name)
        marker.unlink(missing_ok=True)
        command = case.get("command", "touch qualification-" + name)
        created = api("/api/session", {"agent": case.get("agent", "qualification-" + name)})["data"]
        session = created["id"]
        prefix = "/api/session/" + session
        api(prefix + "/prompt", {"text": "QUALIFICATION_CASE_" + name})
        requests = []
        rejected = False
        tools = []
        agents = []
        offered = []
        idle = False
        terminal_ask = False
        deadline = time.monotonic() + 30
        while time.monotonic() < deadline:
            pending = api(prefix + "/permission")["data"]
            for request in pending:
                if not any(seen["id"] == request["id"] for seen in requests):
                    requests.append(request)
                    if (case["effect"] == "ask" and len(requests) == 1
                            and request.get("sessionID") == session and request.get("action") == "shell"
                            and request.get("resources") == [command]
                            and request.get("source", {}).get("type") == "tool"
                            and request.get("source", {}).get("id") == "call_permission"):
                        api(prefix + "/permission/" + request["id"] + "/reply", {"decision": "reject"})
                        rejected = True
            messages = load_messages(url, token, session)
            tools = [part for _, kind, data in messages if kind == "assistant"
                     for part in data.get("content", []) if part.get("type") == "tool"]
            agents = [created.get("agent")] + [data.get("agent") for _, kind, data in messages if kind == "assistant"]
            offered = [request["tools"] for request in Model.requests if request.get("permission_case") == name]
            idle = any(kind == "idle" for _, kind, _ in messages)
            terminal_ask = (case["effect"] == "ask" and not pending
                            and permission_cases.evaluate(case, session, requests, tools, marker.exists(),
                                                          rejected, offered, agents, idle))
            if idle or terminal_ask:
                break
            time.sleep(0.05)
        if terminal_ask and not idle:
            api(prefix + "/interrupt", {})
        pending = api(prefix + "/permission")["data"]
        passed = (not pending and (idle or terminal_ask)
                  and permission_cases.evaluate(case, session, requests, tools, marker.exists(),
                                                rejected, offered, agents, idle))
        results[name] = {"status": "pass" if passed else "fail", "idle": idle,
                         "session": session, "agents": agents, "offered": offered, "requests": requests,
                         "rejected": rejected, "marker": marker.exists(), "tools": tools}
    return {"status": "pass" if all(value["status"] == "pass" for value in results.values()) else "fail",
            "cases": results}


def main(scenario):
    Model.scenario = scenario
    home = Path.home()
    release = home / ".local/share/concord/v0.0.0"
    adapter = release / "adapter/opencode"
    shutil.copytree("/tmp/repo/adapter/opencode", adapter, dirs_exist_ok=True)
    (release / "bin").mkdir(parents=True, exist_ok=True)
    switching = scenario in ("release-switch", "release-switch-legacy")
    shimmed = scenario in ("directory", "abort", "oversize") or switching
    core = release / "bin/concord"
    core.unlink(missing_ok=True)
    if shimmed:
        shutil.copy2("/tmp/work/concord", release / "bin/concord-real")
        shutil.copy2("/tmp/repo/scripts/testdata/qualify-opencode-host/core-shim.py", core)
        core.chmod(0o755)
    else:
        shutil.copy2("/tmp/work/concord", core)
    shim_dir = home / ".cache/qualification-shim"
    shim_dir.mkdir(parents=True, exist_ok=True)
    (shim_dir / "calls.jsonl").write_text("")
    (shim_dir / "adapters.jsonl").write_text("")
    (shim_dir / "mode").write_text("sleep" if scenario == "abort" else "oversize" if scenario == "oversize" else "record")
    (shim_dir / "sleeping").unlink(missing_ok=True)
    (adapter / "generated-release.ts").write_text(
        f"export const coreBinary: string = {json.dumps(str(release.parent / 'current/bin/concord'))}\n")
    if switching:
        (adapter / "index.ts").write_text(
            'import { appendFileSync } from "node:fs"\n'
            'import plugin from "./concord-plugin"\n'
            f'const marker = {json.dumps(str(release))}\n'
            f'const log = {json.dumps(str(shim_dir / "adapters.jsonl"))}\n'
            'export default { ...plugin, async setup(ctx) {\n'
            '  appendFileSync(log, JSON.stringify({ release: marker, pid: process.pid, directory: ctx.location.directory }) + "\\n")\n'
            '  return plugin.setup(ctx)\n'
            '} }\n')
    (release.parent / "current").unlink(missing_ok=True)
    (release.parent / "current").symlink_to(release)
    entry = release.parent / "adapter-entry"
    entry.mkdir(exist_ok=True)
    shutil.copy2(adapter / "release-entry.ts", entry / "index.ts")
    registration = release.parent / "current/adapter/opencode" if scenario == "release-switch-legacy" else entry
    config = home / ".config/opencode"
    config.mkdir(parents=True, exist_ok=True)
    shutil.copytree("/tmp/repo/.opencode/agents", config / "agents", dirs_exist_ok=True)
    if scenario == "permissions":
        permission_agents(config / "agents")
    server = ThreadingHTTPServer((".".join(("127", "0", "0", "1")), 0), Model)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    (config / "opencode.json").write_text(json.dumps({
        "autoupdate": False,
        "model": "qualification/model",
        "experimental": {"subagent_depth": 3},
        "plugins": [str(registration)],
        "providers": {"qualification": {"name": "Qualification", "package": "@opencode/ai/providers/openai-compatible",
                      "settings": {"baseURL": f"http://{server.server_address[0]}:{server.server_port}/v1"},
                      "models": {"model": {"name": "Qualification"}}}},
    }))
    db_dir = home / ".local/state/concord-qualification"
    db_dir.mkdir(parents=True, exist_ok=True)
    env = {"HOME": str(home), "PATH": "/tmp/oc/node_modules/.bin:/usr/bin:/bin", "LANG": "C.UTF-8",
           "OPENCODE_DISABLE_MODELS_FETCH": "true", "OPENCODE_DB": "/tmp/work/qualification.db", "XDG_CONFIG_HOME": str(home / ".config"),
           "XDG_DATA_HOME": str(home / ".local/share"), "XDG_STATE_HOME": str(home / ".local/state"),
           "XDG_CACHE_HOME": str(home / ".cache"), "CONCORD_DB_PATH": str(db_dir / "qualification.db"), "QUALIFICATION_SHIM_DIR": str(shim_dir)}
    daemon = None
    standalone = None
    try:
        if Model.scenario in ("permissions", "background", "directory", "abort", "release-switch", "release-switch-legacy"):
            env["OPENCODE_PASSWORD"] = "qualification-only"
            cwd = Path("/tmp/work")
            if Model.scenario in ("directory", "release-switch", "release-switch-legacy"):
                for name in ("repo-a", "repo-b"):
                    repo = cwd / name
                    repo.mkdir(exist_ok=True)
                    subprocess.run(["git", "init", "-q", str(repo)], check=True, env=env, capture_output=True, timeout=10)
            if Model.scenario == "directory":
                cwd = cwd / "repo-a"
            daemon = subprocess.Popen(["/tmp/oc/node_modules/.bin/opencode", "serve", "--stdio", "--port", "0"],
                                      cwd=cwd, env=env, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                      stderr=subprocess.PIPE, text=True)
            ready = json.loads(daemon.stdout.readline())
            target = ["--server", ready["url"]]
            if Model.scenario == "permissions":
                subprocess.run(["git", "init", "-q", "/tmp/work"], check=True, env=env, capture_output=True, timeout=10)
                token = base64.b64encode(b"opencode:qualification-only").decode()
                proof = qualify_permissions(ready["url"], token)
                print(json.dumps({"permissions_effective": proof}))
                return proof["status"] == "pass"
            if Model.scenario in ("release-switch", "release-switch-legacy"):
                first = subprocess.run(["/tmp/oc/node_modules/.bin/opencode", "run", *target, "--format", "json", "qualification"],
                                       cwd="/tmp/work", env=env, capture_output=True, text=True, timeout=90)
                if first.returncode:
                    raise ValueError(f"first location failed: {first.stderr} {first.stdout}")
                first_calls_end = len((shim_dir / "calls.jsonl").read_text().splitlines())
                first_adapters_end = len((shim_dir / "adapters.jsonl").read_text().splitlines())
                Model.standalone_started.clear()
                Model.standalone_continue.clear()
                standalone = subprocess.Popen(
                    ["/tmp/oc/node_modules/.bin/opencode", "run", "--standalone", "--format", "json", "QUALIFICATION_STANDALONE"],
                    cwd="/tmp/work", env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
                if not Model.standalone_started.wait(90):
                    raise ValueError("standalone did not reach its model request before the release switch")
                copy = release.parent / "v0.0.1"
                if copy.exists():
                    shutil.rmtree(copy)
                shutil.copytree(release, copy)
                (copy / "adapter/opencode/generated-release.ts").write_text(
                    f"export const coreBinary: string = {json.dumps(str(release.parent / 'current/bin/concord'))}\n")
                copied_index = copy / "adapter/opencode/index.ts"
                copied_index.write_text(copied_index.read_text().replace(json.dumps(str(release)), json.dumps(str(copy))))
                switch_calls_boundary = len((shim_dir / "calls.jsonl").read_text().splitlines())
                (release.parent / "current").unlink()
                (release.parent / "current").symlink_to(copy)
                Model.standalone_continue.set()
                standalone_stdout, standalone_stderr = standalone.communicate(timeout=90)
                if standalone.returncode:
                    raise ValueError(f"in-flight standalone failed: {standalone_stderr} {standalone_stdout}")
                standalone = None
                second_request_start = len(Model.requests)
                shared_calls_start = len((shim_dir / "calls.jsonl").read_text().splitlines())
                shared_adapters_start = len((shim_dir / "adapters.jsonl").read_text().splitlines())
            if Model.scenario in ("directory", "abort", "release-switch", "release-switch-legacy"):
                body = json.dumps({"location": {"directory": "/tmp/work/repo-b"}} if Model.scenario != "abort" else {}).encode()
                token = base64.b64encode(b"opencode:qualification-only").decode()
                request = urllib.request.Request(ready["url"] + "/api/session", body,
                    {"Authorization": "Basic " + token, "Content-Type": "application/json"})
                with urllib.request.urlopen(request, timeout=10) as response:
                    created = json.load(response)["data"]
                target += ["--session", created["id"]]
        else:
            daemon = None
            target = ["--standalone"]
        prompt = "QUALIFICATION_LATER_LOCATION" if switching else "qualification"
        command = ["/tmp/oc/node_modules/.bin/opencode", "run", *target, "--format", "json", prompt]
        if Model.scenario == "abort":
            process = subprocess.Popen(command, cwd="/tmp/work", env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
            deadline = time.monotonic() + 45
            while not (shim_dir / "sleeping").exists() and time.monotonic() < deadline and process.poll() is None:
                time.sleep(0.05)
            if not (shim_dir / "sleeping").exists():
                process.kill()
                stdout, stderr = process.communicate(timeout=5)
                raise ValueError(f"shim did not start sleeping: {stdout} {stderr}")
            pid = int((shim_dir / "sleeping").read_text())
            request = urllib.request.Request(ready["url"] + "/api/session/" + created["id"] + "/interrupt", b"{}",
                {"Authorization": "Basic " + token, "Content-Type": "application/json"})
            with urllib.request.urlopen(request, timeout=10) as response:
                interrupted = json.load(response)
            stdout, stderr = process.communicate(timeout=30)
            deadline = time.monotonic() + 10
            while Path(f"/proc/{pid}").exists() and time.monotonic() < deadline:
                time.sleep(0.05)
            alive = Path(f"/proc/{pid}").exists()
            messages = [data for _, kind, data in load_messages(ready["url"], token, created["id"])
                        if kind == "assistant"]
            try:
                proof = inspect_envelope(messages)
            except (ValueError, KeyError) as exc:
                proof = {"status": "fail", "reason": str(exc), "messages": messages}
            passed = abort_passed(proof, alive)
            print(json.dumps({"abort": {"status": "pass" if passed else "fail", "core": "shim",
                              "interrupt": interrupted, "shim_pid": pid, "shim_alive": alive,
                              "run_exit": process.returncode, "proof": proof}}))
            return passed
        result = subprocess.run(command, cwd="/tmp/work", env=env, capture_output=True, text=True, timeout=90)
        if result.returncode:
            if Model.scenario in ("release-switch", "release-switch-legacy"):
                offered = any("concord_product_view" in request["tools"] for request in later_location_turns(Model.requests[second_request_start:]))
                print(json.dumps({"release_switch": {"status": "fail", "tool_offered": offered,
                      "registration": "legacy" if Model.scenario.endswith("legacy") else "stable",
                      "diagnosis": "later_location_run_failed",
                      "reason": f"opencode run exited {result.returncode}: {result.stderr}"}}))
                return False
            raise ValueError(f"opencode run exited {result.returncode}: {result.stderr} {result.stdout}")
        events = [json.loads(line) for line in result.stdout.splitlines() if line]
        sessions = {event["sessionID"] for event in events if event.get("sessionID")}
        if len(sessions) != 1:
            if Model.scenario in ("release-switch", "release-switch-legacy"):
                offered = any("concord_product_view" in request["tools"] for request in later_location_turns(Model.requests[second_request_start:]))
                print(json.dumps({"release_switch": {"status": "fail", "tool_offered": offered,
                      "registration": "legacy" if Model.scenario.endswith("legacy") else "stable",
                      "diagnosis": "later_location_session_missing",
                      "reason": f"expected one session, found {len(sessions)}"}}))
                return False
            raise ValueError(f"expected one session, found {len(sessions)}")
        session = sessions.pop()
        if Model.scenario == "background":
            deadline = time.monotonic() + 35
            token = base64.b64encode(b"opencode:qualification-only").decode()
            proof = None
            while time.monotonic() < deadline:
                messages = load_messages(ready["url"], token, session)
                generation = messages
                seen = {session}
                for agent in ("concord-implement", "concord-implement", "concord-explore"):
                    children = [part.get("state", {}).get("metadata", {}).get("sessionID")
                                for _, _, data in generation for part in data.get("content", [])
                                if part.get("name") == "subagent"
                                and part.get("state", {}).get("input", {}).get("agent") == agent]
                    generation = []
                    for child in children:
                        if isinstance(child, str) and child.startswith("ses_") and child not in seen:
                            seen.add(child)
                            generation.extend(load_messages(ready["url"], token, child))
                    messages.extend(generation)
                proof = inspect_background(messages, session)
                if proof:
                    break
                time.sleep(0.1)
            proof = proof or {"status": "fail", "reason": "missing running generation, child idle, or completed report"}
            print(json.dumps({"background_subagent": proof}))
            return proof["status"] == "pass"
        else:
            if daemon:
                token = base64.b64encode(b"opencode:qualification-only").decode()
                url = ready["url"]
            else:
                daemon, url, token = start_reader(env)
            all_messages = load_messages(url, token, session)
            messages = [data for _, kind, data in all_messages if kind == "assistant"]
            if Model.scenario in ("release-switch", "release-switch-legacy"):
                later_turns = later_location_turns(Model.requests[second_request_start:])
                offered = any("concord_product_view" in request["tools"] for request in later_turns)
                try:
                    proof = inspect_envelope(messages)
                except (ValueError, KeyError) as exc:
                    proof = {"status": "fail", "reason": str(exc)}
                calls = [json.loads(line) for line in (shim_dir / "calls.jsonl").read_text().splitlines()]
                adapters = [json.loads(line) for line in (shim_dir / "adapters.jsonl").read_text().splitlines()]
                shared_calls = calls[shared_calls_start:]
                shared_adapters = adapters[shared_adapters_start:]
                fresh = subprocess.run(
                    ["/tmp/oc/node_modules/.bin/opencode", "run", "--standalone", "--format", "json", "QUALIFICATION_FRESH"],
                    cwd="/tmp/work", env=env, capture_output=True, text=True, timeout=90)
                fresh_calls = [json.loads(line) for line in (shim_dir / "calls.jsonl").read_text().splitlines()][len(calls):]
                fresh_adapters = [json.loads(line) for line in (shim_dir / "adapters.jsonl").read_text().splitlines()][len(adapters):]
                old = str(release)
                new = str(copy)
                first_calls = calls[:first_calls_end]
                first_adapters = adapters[:first_adapters_end]
                standalone_pre_calls = calls[first_calls_end:switch_calls_boundary]
                standalone_post_calls = calls[switch_calls_boundary:shared_calls_start]
                standalone_adapters = adapters[first_adapters_end:shared_adapters_start]
                old_pids = {item["pid"] for item in first_adapters if item["release"] == old}
                standalone_adapters = [item for item in standalone_adapters if item["pid"] not in old_pids]
                standalone_old = release_pair_passed(standalone_adapters, standalone_pre_calls, standalone_post_calls, old, new)
                shared_at_new_location = [item for item in shared_adapters if item["pid"] in old_pids
                                          and item["directory"] == "/tmp/work/repo-b"]
                shared_old = (release_pair_passed(first_adapters, [], first_calls, old)
                              and release_pair_passed(shared_at_new_location, [], shared_calls, old, new))
                fresh_new = fresh.returncode == 0 and release_pair_passed(fresh_adapters, [], fresh_calls, new)
                passed = offered and proof["status"] == "pass" and standalone_old and shared_old and fresh_new
                diagnosis = ("later_location_missing_tool" if scenario.endswith("legacy") and later_turns and not offered
                             and release_pair_passed(first_adapters, [], first_calls, old) and standalone_old
                             else "qualified" if passed else "qualification_failed")
                print(json.dumps({"release_switch": {"status": "pass" if passed else "fail", "tool_offered": offered, "stored_envelope": proof,
                      "later_location_requests": len(later_turns), "diagnosis": diagnosis,
                      "standalone_old": standalone_old, "shared_new_location_old": shared_old, "fresh_new": fresh_new,
                      "first_adapters": first_adapters, "first_calls": first_calls,
                      "standalone_adapters": standalone_adapters, "standalone_pre_calls": standalone_pre_calls,
                      "standalone_post_calls": standalone_post_calls,
                      "shared_adapters": shared_adapters, "shared_calls": shared_calls,
                      "fresh_adapters": fresh_adapters, "fresh_calls": fresh_calls,
                      "registration": "legacy" if Model.scenario.endswith("legacy") else "stable"}}))
                return passed
            proof = inspect_envelope(messages)
            if Model.scenario == "directory":
                calls = [json.loads(line) for line in (shim_dir / "calls.jsonl").read_text().splitlines()]
                project_calls = [json.loads(call["stdin"]) for call in calls if call["argv"] == ["project-resolve"]]
                matches = len(project_calls) == 1 and all(
                    os.path.realpath(project_calls[0].get(key, "")) == os.path.realpath("/tmp/work/repo-b")
                    for key in ("directory", "worktree"))
                print(json.dumps({"session_directory": {"status": "pass" if matches else "fail",
                    "core": "shim", "server_directory": "/tmp/work/repo-a", "project_resolve": project_calls,
                    "stored_envelope": proof}}))
                return matches
            elif Model.scenario == "oversize":
                captured = (shim_dir / "real-response")
                oversized_bytes = int((shim_dir / "oversize-bytes").read_text())
                error = proof.get("error") or {}
                passed = (oversized_bytes > 51200 and proof["bytes"] <= 51200 and proof["origin"] == "adapter"
                          and proof["outcome"] == "error" and error.get("adapter_reason") == "malformed_core_response"
                          and "exceeds 51200 bytes" in error.get("message", ""))
                print(json.dumps({"oversize": {"status": "pass" if passed else "fail", "core": "shim",
                      "oversized_bytes": oversized_bytes, "proof": proof,
                      "captured_core_response": json.loads(captured.read_text()) if captured.exists() else None}}))
                return passed
            else:
                print(json.dumps({"tool_result_envelope": proof}))
                return proof["status"] == "pass"
    finally:
        Model.standalone_continue.set()
        if standalone and standalone.poll() is None:
            standalone.kill()
            standalone.communicate(timeout=5)
        if daemon:
            daemon.terminate()
            daemon.wait(timeout=5)
        server.shutdown()


if __name__ == "__main__":
    raise SystemExit(0 if all(main(scenario) for scenario in sys.argv[1:] or ["envelope"]) else 1)
