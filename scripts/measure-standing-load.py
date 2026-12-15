#!/usr/bin/env python3
"""Capture OpenCode's first provider request in an isolated network namespace.

Artifacts contain complete prompts and may contain secrets. Keep them private.
The sandbox does not isolate filesystem Unix sockets or host services reached
through them; read-only mounts are not a complete security boundary.
"""

import argparse
import functools
import hashlib
import json
import os
import re
import signal
import subprocess
import sys
import threading
import tempfile
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path


LIMITATIONS = [
    "Filesystem Unix sockets remain reachable despite read-only mounts and network isolation; "
    "host services contacted through them can mutate host state. This is not a security boundary.",
    "Local MCP processes may run; remote MCP servers are unreachable by design. "
    "A missing capture is not proof of an MCP failure.",
    "Read-only host paths can prevent plugins from starting.",
    "Candidate mounts mirror the release workflow packaging paths and must change when packaging changes.",
    "Temporary and runtime socket directories are masked, but sockets elsewhere remain reachable.",
    "The selected OpenAI-compatible provider may select a different system prompt "
    "than the agent's ordinary provider. Source attribution is heuristic.",
    "Raw request bodies, logs, and reports can contain sensitive data; keep the output private.",
]
PROMPT = "Reply with exactly OK. Do not use tools."
LOOPBACK = ".".join(("127", "0", "0", "1"))
ENCODING_URL = "https://openaipublic.blob.core.windows.net/encodings/o200k_base.tiktoken"
ENCODING_SHA256 = "446a9538cb6c348e3516120d7c08b09f57c36495e2acfffe59a5bf8b0cfb1a2d"


def tokenizer_cache():
    return (os.environ.get("TIKTOKEN_CACHE_DIR") or os.environ.get("DATA_GYM_CACHE_DIR")
            or str(Path(tempfile.gettempdir()) / "data-gym-cache"))


@functools.lru_cache(maxsize=1)
def encoding():
    import tiktoken
    cache = Path(tokenizer_cache()) / hashlib.sha1(ENCODING_URL.encode()).hexdigest()
    data = cache.read_bytes()
    if hashlib.sha256(data).hexdigest() != ENCODING_SHA256:
        raise ValueError(f"invalid o200k_base cache hash: {cache}")
    return tiktoken.get_encoding("o200k_base")


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def stop_group(process):
    try:
        os.killpg(process.pid, signal.SIGTERM)
    except ProcessLookupError:
        pass
    try:
        process.wait(timeout=3)
    except subprocess.TimeoutExpired:
        try:
            os.killpg(process.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
        process.wait()


def json_bytes(value):
    return json.dumps(value, ensure_ascii=False, separators=(",", ":")).encode("utf-8")


def skip_space(text, pos):
    while pos < len(text) and text[pos] in " \t\r\n":
        pos += 1
    return pos


def members(text, pos):
    """Return {key or index: (start, end)} character spans of the object or array at pos."""
    decoder = json.JSONDecoder()
    closer = {"{": "}", "[": "]"}.get(text[pos])
    if closer is None:
        raise ValueError(f"expected an object or array at offset {pos}")
    spans = {}
    index = 0
    pos = skip_space(text, pos + 1)
    while text[pos] != closer:
        key = index
        if closer == "}":
            key, pos = decoder.raw_decode(text, pos)
            pos = skip_space(text, pos)
            if text[pos] != ":":
                raise ValueError(f"missing colon at offset {pos}")
            pos = skip_space(text, pos + 1)
        _, end = decoder.raw_decode(text, pos)
        spans[key] = (pos, end)  # A repeated key keeps its last value, as json.loads does.
        index += 1
        pos = skip_space(text, end)
        if text[pos] == ",":
            pos = skip_space(text, pos + 1)
        elif text[pos] != closer:
            raise ValueError(f"missing comma at offset {pos}")
    return spans


def wire_accounting(raw, items):
    """Locate each measured part in the request body and account for the remaining bytes.

    A part's wire bytes are its JSON-encoded span in the body. The accounting holds when the
    spans are disjoint and each decodes to the measured content, so parts plus unmeasured
    bytes equal the body.
    """
    text = raw.decode("utf-8")
    fields = members(text, skip_space(text, 0))
    messages = members(text, fields["messages"][0]) if "messages" in fields else {}
    tools = members(text, fields["tools"][0]) if "tools" in fields else {}
    spans = []
    decodes = True
    for item in items:
        if item["kind"] == "tool":
            span = tools[item["tool_index"]]
        else:
            span = members(text, messages[item["message_index"]][0])["content"]
            if text[span[0]] == "[":
                span = members(text, span[0])[item["block_index"]]
                if text[span[0]] == "{":
                    span = members(text, span[0]).get("text", span)
        item["wire_bytes"] = len(text[span[0]:span[1]].encode("utf-8"))
        decodes &= json.loads(text[span[0]:span[1]]) == item["content"]
        spans.append(span)
    ordered = sorted(spans)
    disjoint = all(left[1] <= right[0] for left, right in zip(ordered, ordered[1:]))
    part_bytes = sum(item["wire_bytes"] for item in items)
    return {"body_bytes": len(raw), "part_wire_bytes": part_bytes,
            "unmeasured_wire_bytes": len(raw) - part_bytes,
            "fields": [{"field": key, "wire_bytes": len(text[start:end].encode("utf-8"))}
                       for key, (start, end) in fields.items()],
            "parts_disjoint": disjoint, "parts_decode_to_content": decodes,
            "verified": disjoint and decodes}


def measure(value):
    encoded = value.encode("utf-8") if isinstance(value, str) else json_bytes(value)
    result = {"utf8_bytes": len(encoded), "sha256": hashlib.sha256(encoded).hexdigest()}
    try:
        result["o200k_tokens"] = len(encoding().encode(encoded.decode("utf-8"), disallowed_special=()))
    except Exception as exc:
        result["o200k_tokens"] = None
        result["o200k_error"] = f"{type(exc).__name__}: {exc}"
    return result


def default_agents(checkout):
    def contract(name):
        return json.loads((checkout / "contracts" / name).read_text(encoding="utf-8"))
    return [*(entry["id"] for entry in contract("agent-primary-profiles.v1.json")["profiles"]),
            *("concord-" + entry["id"] for entry in contract("agent-utilities.v1.json")["utilities"])]


SECTION_MARKERS = re.compile(
    r"(?m)^Instructions from: ([^\n]+)(?:\n|$)|^# Code Mode[^\n]*|"
    r"^<available_skills>|^</available_skills>[ \t]*(?:\n|$)|^<mcp_instructions>|^</mcp_instructions>[ \t]*(?:\n|$)|"
    r"^Here is some useful information about the environment you are running in:[^\n]*"
)


def path_owner(path, checkout, candidate):
    """Name the owner a source path proves; a path outside the known roots stays unknown."""
    path = Path(path)
    if candidate and (path == candidate or candidate in path.parents):
        return "candidate checkout"
    if checkout and (path == checkout or checkout in path.parents):
        return "checkout"
    if path.is_relative_to(Path.home() / ".config/opencode"):
        return "host config"
    if path.is_relative_to(Path.home() / ".local/share/concord"):
        return "candidate Concord release" if candidate else "installed Concord release"
    return "unknown"


def agent_profile(agent, checkout, candidate=None):
    """Return (path, body) for each readable profile file in load precedence order.

    A candidate run loads the candidate's profile; otherwise a project profile overrides the
    host one. OpenCode sends the body trimmed.
    """
    if not agent or Path(agent).name != agent:
        return []
    paths = [root / ".opencode/agents" / f"{agent}.md" for root in (candidate, checkout) if root]
    paths += [Path.home() / ".config/opencode/agents" / f"{agent}.md",
              Path.home() / ".local/share/concord/current/agents" / f"{agent}.md"]
    profiles = []
    for path in paths:
        try:
            content = path.read_text(encoding="utf-8")
        except (OSError, UnicodeError):
            continue
        match = re.match(r"\A---\r?\n.*?^---\r?\n", content, re.MULTILINE | re.DOTALL)
        body = content[match.end():].strip() if match else ""
        if body:
            profiles.append((path, body))
    return profiles


def system_sections(text, checkout=None, candidate=None, profiles=()):
    sections = []
    cursor = 0
    kind = "opening"
    source = None
    evidence = "opening system content; ownership is unverified"

    def add(end):
        if end <= cursor:
            return
        content = text[cursor:end]
        found = next(((path, body, content.find(body)) for path, body in profiles
                      if kind == "opening" and body in content), None)
        if found:
            path, body, start = found
            for part, part_kind, part_source, owner, proof in (
                (content[:start], "opening", None, "unknown", evidence),
                (body, "agent_profile", str(path), path_owner(path, checkout, candidate),
                 "exact match of the trimmed profile body"),
                (content[start + len(body):], "opening", None, "unknown", evidence),
            ):
                if part:
                    sections.append({"kind": part_kind, "source": part_source, "owner": owner,
                                     "evidence": proof, "measurement": measure(part), "content": part})
            return
        owner = path_owner(source, checkout, candidate) if source else "unknown"
        sections.append({"kind": kind, "source": source, "owner": owner, "evidence": evidence,
                         "measurement": measure(content), "content": content})

    for match in SECTION_MARKERS.finditer(text):
        marker = match.group(0)
        if marker.startswith("</"):
            add(match.end())
            cursor = match.end()
            kind, source, evidence = "unattributed", None, "text after closing marker"
            continue
        add(match.start())
        cursor = match.start()
        source = match.group(1)
        if source:
            kind, evidence = "instruction", marker.rstrip("\n")
        elif marker.startswith("# Code Mode"):
            kind, evidence = "code_mode", marker
        elif marker.startswith("<available_skills>"):
            kind, evidence = "available_skills", marker
        elif marker.startswith("<mcp_instructions>"):
            kind, evidence = "mcp_instructions", marker
        else:
            kind, evidence = "environment", marker
        source = source if kind == "instruction" else None
    add(len(text))
    return sections


def blocks(body, checkout=None, candidate=None, agent=None):
    items = []
    user_seen = False
    profiles = agent_profile(agent, checkout, candidate)
    for index, message in enumerate(body.get("messages", [])):
        role = message.get("role")
        if role not in ("system", "developer") and not (role == "user" and not user_seen):
            continue
        user_seen |= role == "user"
        content = message.get("content", "")
        parts = content if isinstance(content, list) else [content]
        for number, part in enumerate(parts):
            text = part.get("text", part) if isinstance(part, dict) else part
            evidence = re.findall(r"(?:^|\s)((?:/|~/)[^\s<>\"']+)", text) if isinstance(text, str) else []
            owner = "instruction or profile (path mentioned)" if evidence else "unknown"
            item = {"kind": role, "message_index": index, "block_index": number,
                    "owner_guess": owner, "source_path_evidence": evidence,
                    "measurement": measure(text), "content": text}
            if role in ("system", "developer") and isinstance(text, str):
                item["sections"] = system_sections(text, checkout, candidate, profiles)
                item["section_bytes_match"] = (
                    "".join(s["content"] for s in item["sections"]) == text
                    and sum(s["measurement"]["utf8_bytes"] for s in item["sections"]) == item["measurement"]["utf8_bytes"]
                )
            items.append(item)
    for index, tool in enumerate(body.get("tools", [])):
        name = tool.get("function", {}).get("name", tool.get("name", "unknown"))
        items.append({"kind": "tool", "tool_index": index, "name": name,
                      "owner_guess": "unknown", "source_path_evidence": [],
                      "measurement": measure(tool), "content": tool})
    return items


def captured(raw, model_id, checkout=None, candidate=None, agent=None):
    body = json.loads(raw)
    items = blocks(body, checkout, candidate, agent)
    execute = [x for x in items if x["kind"] == "tool" and x["name"] == "execute"]
    system = [x for x in items if x["kind"] in ("system", "developer")]
    identity = {"model_matches": body.get("model") == model_id,
                "prompt_matches": any(x["kind"] == "user" and
                                      isinstance(x["content"], str) and PROMPT in x["content"]
                                      for x in items)}
    identity["verified"] = all(identity.values())
    return {"wire_accounting": wire_accounting(raw, items), "blocks": items,
            "request_identity": identity,
            "system_blocks_utf8_bytes": sum(x["measurement"]["utf8_bytes"] for x in system),
            "system_prompt_variant": {"status": "observed content; upstream variant name unknown",
                                      "block_sha256": [x["measurement"]["sha256"] for x in system],
                                      "source_paths": sorted({p for x in system for p in x["source_path_evidence"]})},
             "execute_tool": {"present": bool(execute), "definitions": [x["measurement"] for x in execute]}}


def configured_model(opencode, checkout, env, timeout, log_path, agent):
    """Return the agent's model declarations and the configuration documents they came from.

    The documents are None when the configuration API could not be read.
    """
    result = {"status": "not observed", "agent_declarations": [], "default_declarations": []}
    documents = None
    try:
        with log_path.open("wb") as log:
            process = subprocess.Popen([opencode, "api", "--standalone", "get", "/api/config"],
                                       cwd=checkout, env=env, stdout=subprocess.PIPE,
                                       stderr=log, start_new_session=True)
            try:
                output, _ = process.communicate(timeout=min(timeout, 20))
                if process.returncode:
                    raise ValueError(f"configuration API exit {process.returncode}")
            finally:
                stop_group(process)
        documents = json.loads(output)
        if not isinstance(documents, list):
            raise ValueError("configuration API returned a non-list")
        for document in documents:
            if document.get("type") != "document":
                continue
            info = document.get("info", {})
            source = document.get("path")
            if "model" in info:
                result["default_declarations"].append({"source": source, "model": info["model"]})
            agent_info = info.get("agents", {}).get(agent, {})
            if "model" in agent_info:
                result["agent_declarations"].append({"source": source, "model": agent_info["model"]})
        result["status"] = "declarations observed; runtime routing unknown"
    except (OSError, ValueError, TypeError, KeyError, AttributeError, subprocess.TimeoutExpired) as exc:
        result["error"] = f"{type(exc).__name__}: {exc}"
        documents = None
    return result, documents


def enabled_mcp_servers(documents):
    """Return the MCP server names the configuration enables; later documents override earlier ones."""
    servers = {}
    for document in documents:
        if document.get("type") != "document":
            continue
        for name, server in document.get("info", {}).get("mcp", {}).get("servers", {}).items():
            servers[name] = server.get("disabled") is not True
    return sorted(name for name, enabled in servers.items() if enabled)


def declared_model(configured):
    """Return the configured provider/model, preferring the agent's declaration over the default."""
    declarations = configured.get("agent_declarations") or configured.get("default_declarations") or []
    declared = declarations[-1]["model"] if declarations else None
    if isinstance(declared, dict):
        declared = declared.get("providerID", "") + "/" + declared.get("model", "")
    return declared


def live_record(path, agent, configured):
    try:
        record = json.loads(path.read_text(encoding="utf-8").splitlines()[0])
        if record["agent"] != agent:
            raise ValueError("first meter record belongs to another agent")
        provider, model = record["providerID"], record["modelID"]
        values = [record["tokens"]["input"], record["cache"]["read"], record["cache"]["write"]]
        if not all(type(value) is int and value >= 0 for value in values):
            raise ValueError("invalid meter token counts")
        declared = declared_model(configured)
        prompt = measure(PROMPT)["o200k_tokens"]
        if prompt is None:
            raise ValueError("o200k_base prompt estimate unavailable")
        total = sum(values)
        result = {"status": "measured", "provider": provider, "model": model,
                  "configured_model": declared, "model_matches": provider + "/" + model == declared,
                  "input": values[0], "cache_read": values[1], "cache_write": values[2],
                  "total": total, "first_message_tokens": prompt,
                  "first_message_estimate": "o200k_base text only; excludes message framing",
                  "total_minus_first_message": total - prompt}
        if not declared:
            result.update(status="error", error="configured model not observed")
        elif not result["model_matches"]:
            result.update(status="error", error="session model differs from the configured model")
        return result
    except (OSError, IndexError, ValueError, KeyError, TypeError) as exc:
        return {"status": "error", "error": f"{type(exc).__name__}: {exc}"}


def plugin_errors(text):
    return [line for line in text.splitlines()
            if re.search(r"plugin", line, re.I)
            and re.search(r"error|read.only|failed|eacces|erofs", line, re.I)]


def log_offsets(directory):
    return {path: path.stat().st_size for path in directory.glob("*.log")}


def live_log_status(directory, expected, offsets):
    """Read MCP and plugin outcomes from OpenCode log text written after the given offsets.

    expected is the list of MCP servers the configuration enables, or None when unknown.
    """
    connected, failed, errors, plugins = set(), set(), [], []
    for path in sorted(directory.glob("*.log")):
        try:
            with path.open("rb") as handle:
                handle.seek(offsets.get(path, 0))
                text = handle.read().decode("utf-8", errors="replace")
        except OSError as exc:
            errors.append(f"cannot read {path}: {exc}")
            continue
        plugins.extend(plugin_errors(text))
        for line in text.splitlines():
            message = re.search(r'\bmessage="(mcp [^"]*)"', line)
            if not message:
                continue
            server = re.search(r'\bserver=([^\s"]+)', line)
            name = server.group(1) if server else "unknown"
            if message.group(1) in ("mcp connected", "mcp client attached"):
                connected.add(name)
            elif re.search(r"fail|error|drop|timeout|timed out", message.group(1), re.I):
                failed.add(name)
                errors.append(line)
    missing = sorted(set(expected) - connected - failed) if expected is not None else None
    if expected is None:
        status = "configured servers not observed"
    elif missing:
        status = "configured servers did not connect"
    else:
        status = "observed"
    return {"mcp": {"configured": expected, "connected": sorted(connected), "failed": sorted(failed),
                    "missing": missing, "status": status, "errors": errors},
            "plugin_errors": plugins}


def release_mappings(candidate, installed):
    """Pair candidate paths with installed release paths, mirroring the release workflow packing step."""
    return [(candidate / "skills", installed / "skills"),
            (candidate / ".concord/instructions", installed / "instructions"),
            (candidate / "adapter/opencode", installed / "adapter/opencode")]


def worker_environment(out, strip_env_prefixes):
    os.environ.setdefault("TIKTOKEN_CACHE_DIR", tokenizer_cache())
    for name, directory in (("XDG_DATA_HOME", "data"), ("XDG_STATE_HOME", "state"),
                            ("XDG_RUNTIME_DIR", "runtime"), ("TMPDIR", "tmp"),
                            ("TMP", "tmp"), ("TEMP", "tmp")):
        os.environ[name] = str(out / directory)
    # Disconnect the worker from a host server; caller-selected prefixes remove host session identity.
    for name in list(os.environ):
        if name.startswith(tuple(strip_env_prefixes)) or name in ("OPENCODE_SERVER", "OPENCODE_SERVER_URL"):
            del os.environ[name]


def run_logged(command, cwd, env, log_path, timeout):
    """Run command in its own process group, logging output; return exit, timeout, or error fields."""
    result = {}
    with log_path.open("wb") as log:
        try:
            process = subprocess.Popen(command, cwd=cwd, env=env, stdout=log,
                                       stderr=subprocess.STDOUT, start_new_session=True)
            try:
                result["exit_code"] = process.wait(timeout=timeout)
            finally:
                stop_group(process)
        except subprocess.TimeoutExpired:
            result["timeout"] = True
        except OSError as exc:
            result["error"] = str(exc)
    return result


def live_inner(args):
    if not args.candidate_checkout:
        raise ValueError("live worker requires candidate mounts")
    candidate = Path(args.candidate_checkout).resolve(strict=True)
    installed = (Path.home() / ".local/share/concord/current").resolve(strict=True)
    pairs = release_mappings(candidate, installed)
    source = candidate / ".opencode/agents" / (args.agent[0] + ".md")
    pairs += [(source, installed / "agents" / source.name),
              (source, Path.home() / ".config/opencode/agents" / source.name)]
    mounts = Path("/proc/self/mountinfo").read_text().splitlines()
    for source, target in pairs:
        target = target.resolve(strict=True)
        if not os.path.samestat(source.stat(), target.stat()) or not any(
                line.split()[4].replace("\\040", " ") == str(target)
                and "ro" in line.split()[5].split(",") for line in mounts):
            raise ValueError(f"required read-only candidate mount missing: {target}")
    out = Path(args.out)
    worker_environment(out, args.strip_env_prefix or [])
    data = (out / "data").resolve()
    meter = (data / args.meter_file).resolve()
    if not meter.is_relative_to(data):
        raise ValueError("meter file must remain under the redirected data home")
    agent = args.agent[0]
    env = os.environ.copy()
    configured, documents = configured_model(args.opencode, args.checkout, env, args.timeout,
                                             out / "config-0.log", agent)
    try:
        expected = enabled_mcp_servers(documents) if documents is not None else None
    except (AttributeError, TypeError):
        expected = None
    log_dir = out / "data/opencode/log"
    offsets = log_offsets(log_dir)
    command = [args.opencode, "run", "--standalone", "--agent", agent, PROMPT]
    result = {"agent": agent, "command": command, "host_configured_model": configured}
    result.update(run_logged(command, args.checkout, env, out / "agent-0.log", args.timeout))
    result.update(live_record(meter, agent, configured))
    result.update(live_log_status(log_dir, expected, offsets))
    if (result.get("exit_code") != 0 or result["mcp"]["errors"] or result["plugin_errors"]
            or result["mcp"]["status"] != "observed"):
        result["status"] = "error"
    write_json(out / "report.json", {"results": [result]})
    return 0 if result["status"] == "measured" else 1


def inner(args):
    out = Path(args.out)
    worker_environment(out, args.strip_env_prefix or [])
    current = {"index": None, "started": None}
    lock = threading.Lock()
    captures = {}
    first_elapsed = {}

    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *unused):
            pass

        def do_POST(self):
            raw = self.rfile.read(int(self.headers.get("Content-Length", "0")))
            if self.path != "/v1/chat/completions":
                self.send_error(404)
                return
            with lock:
                index = current["index"]
                first_elapsed.setdefault(index, time.monotonic() - current["started"])
                number = len(captures.setdefault(index, []))
                path = out / f"request-{index}-{number}.json"
                path.write_bytes(raw)
                captures[index].append(str(path))
            try:
                request = json.loads(raw)
            except ValueError:
                self.send_error(400)
                return
            common = {"id": "capture", "created": 1, "model": args.model_id}
            if request.get("stream"):
                chunk = dict(common, object="chat.completion.chunk", choices=[
                    {"index": 0, "delta": {"role": "assistant", "content": "OK"}, "finish_reason": None}])
                end = dict(common, object="chat.completion.chunk", choices=[
                    {"index": 0, "delta": {}, "finish_reason": "stop"}])
                data = ("data: " + json.dumps(chunk) + "\n\ndata: " + json.dumps(end) +
                        "\n\ndata: [DONE]\n\n").encode()
                content_type = "text/event-stream"
            else:
                data = json_bytes(dict(common, object="chat.completion", choices=[
                    {"index": 0, "message": {"role": "assistant", "content": "OK"}, "finish_reason": "stop"}]))
                content_type = "application/json"
            self.send_response(200)
            self.send_header("Content-Type", content_type)
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)

    server = ThreadingHTTPServer((LOOPBACK, 0), Handler)
    server.daemon_threads = True
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    config = {"providers": {"standing-load": {
        "name": "Standing load capture",
        "package": "@opencode/ai/providers/openai-compatible",
        "settings": {"baseURL": f"http://{LOOPBACK}:{server.server_port}/v1", "apiKey": "synthetic"},
        "models": {args.model_id: {"name": args.model_id, "capabilities": {"tools": True},
                                    "limit": {"context": 1000000, "output": 4096}}}}}}
    write_json(out / "opencode.json", config)
    env = os.environ.copy()
    env["OPENCODE_DISABLE_MODELS_FETCH"] = "true"
    capture_env = dict(env, OPENCODE_CONFIG=str(out / "opencode.json"))
    results = []
    try:
        agents = args.agent or default_agents(Path(args.checkout))
        if args.probe_only:
            agents = agents[:1]
        for index, agent in enumerate(agents):
            current["index"] = index
            command = [args.opencode, "run", "--standalone", "--print-logs", "--log-level", "debug", "--agent", agent,
                       "--model", "standing-load/" + args.model_id, PROMPT]
            result = {"agent": agent, "command": command, "status": "not captured",
                      "mcp": "remote MCP unreachable by design; actual MCP state not observed",
                      "host_configured_model": configured_model(
                          args.opencode, args.checkout, env, args.timeout, out / f"config-{index}.log", agent)[0]}
            current["started"] = time.monotonic()
            result.update(run_logged(command, args.checkout, capture_env, out / f"agent-{index}.log", args.timeout))
            paths = captures.get(index, [])
            result["raw_bodies"] = paths
            result["first_request_elapsed_seconds"] = first_elapsed.get(index)
            result["requests"] = []
            for path in paths:
                try:
                    result["requests"].append(captured(Path(path).read_bytes(), args.model_id,
                                                       Path(args.checkout),
                                                       Path(args.candidate_checkout) if args.candidate_checkout else None,
                                                       agent))
                except (ValueError, UnicodeError, KeyError, TypeError) as exc:
                    result["requests"].append({"parse_error": str(exc), "path": path})
            first = result["requests"][0] if result["requests"] else {}
            if (first.get("request_identity", {}).get("verified")
                    and first.get("wire_accounting", {}).get("verified")):
                result["status"] = "captured"
            log_text = (out / f"agent-{index}.log").read_text(encoding="utf-8", errors="replace")
            result["loaded_sources"] = [line for line in log_text.splitlines()
                                        if re.search(r"(instruction|agent|profile)", line, re.I)
                                        and re.search(r"[/\\].*\.(?:md|jsonc?)", line, re.I)]
            result["plugin_errors"] = plugin_errors(log_text)
            results.append(result)
    finally:
        server.shutdown()
        server.server_close()
        thread.join()
    write_json(out / "report.json", {"model_id": args.model_id, "results": results})
    return 0 if all(r["status"] == "captured" for r in results) else 1


def aggregate_report(out, report):
    results = report["results"]
    write_json(out / "report.json", report)
    lines = ["# Standing load", "", "Sensitive: full requests and logs are private.", "",
             *["- " + item for item in LIMITATIONS], "",
             "Part bytes and tokens count decoded content; body bytes count the JSON request as sent.", "",
             "| Agent | Status | First request seconds | System bytes | System tokens | Total part bytes "
             "| Total part tokens | Body bytes | Unmeasured body bytes | Wire accounting |",
             "| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | --- |"]
    largest = []
    for result in results:
        first = result["requests"][0] if result["requests"] else {}
        parts = first.get("blocks", [])
        system = [part for part in parts if part["kind"] in ("system", "developer")]
        def total_tokens(items):
            values = [part["measurement"]["o200k_tokens"] for part in items]
            return str(sum(values)) if values and all(value is not None for value in values) else "unavailable"
        byte_total = sum(part["measurement"]["utf8_bytes"] for part in parts)
        system_total = sum(part["measurement"]["utf8_bytes"] for part in system)
        elapsed = result.get("first_request_elapsed_seconds")
        elapsed_text = f"{elapsed:.3f}" if elapsed is not None else "unavailable"
        wire = first.get("wire_accounting", {})
        wire_text = "verified" if wire.get("verified") else "failed or unavailable"
        lines.append(f"| {result['agent']} | {result['status']} | {elapsed_text} | {system_total} | {total_tokens(system)} "
                     f"| {byte_total} | {total_tokens(parts)} | {wire.get('body_bytes', 'unavailable')} "
                     f"| {wire.get('unmeasured_wire_bytes', 'unavailable')} | {wire_text} |")
        for part in parts:
            largest.append((part["measurement"]["utf8_bytes"], result["agent"], part["kind"], part.get("name", "")))
    lines += ["", "## Ten largest parts", "", "| Bytes | Agent | Kind | Name |", "| ---: | --- | --- | --- |"]
    for size, agent, kind, name in sorted(largest, reverse=True)[:10]:
        lines.append(f"| {size} | {agent} | {kind} | {name} |")
    lines += ["", "## Largest parts by agent"]
    for result in results:
        lines += ["", f"### {result['agent']}", "", "| Bytes | Tokens | Kind | Name |",
                  "| ---: | ---: | --- | --- |"]
        first = result["requests"][0] if result["requests"] else {}
        parts = sorted(first.get("blocks", []), key=lambda part: part["measurement"]["utf8_bytes"], reverse=True)
        for part in parts[:10]:
            measurement = part["measurement"]
            tokens = measurement["o200k_tokens"]
            name = str(part.get("name", "")).replace("|", "\\|").replace("\n", " ")
            lines.append(f"| {measurement['utf8_bytes']} | {tokens if tokens is not None else 'unavailable'} | {part['kind']} | {name} |")
    lines += ["", "## Top sections and tools per agent by tokens",
              "", "Section tokens are measured separately and are not additive across section boundaries."]
    for result in results:
        lines += ["", f"### {result['agent']}"]
        first = result["requests"][0] if result["requests"] else {}
        parts = first.get("blocks", [])
        sections = [section for part in parts for section in part.get("sections", [])]
        tools = [part for part in parts if part["kind"] == "tool"]
        system = [part for part in parts if part["kind"] in ("system", "developer")]
        matches = bool(system) and all(part.get("section_bytes_match", False) for part in system)
        lines += [f"Section byte sums: {'verified' if matches else 'failed or unavailable'}."]
        for label, entries in (("Sections", sections), ("Tools", tools)):
            lines += ["", f"#### {label}", "", "| Tokens | Bytes | Kind | Source or name | Owner | Evidence |",
                      "| ---: | ---: | --- | --- | --- | --- |"]
            def token_key(item):
                value = item["measurement"]["o200k_tokens"]
                return value if value is not None else -1
            for item in sorted(entries, key=token_key, reverse=True)[:10]:
                measurement = item["measurement"]
                tokens = measurement["o200k_tokens"]
                values = [str(tokens) if tokens is not None else "unavailable",
                          str(measurement["utf8_bytes"]), item["kind"],
                          str(item.get("source") or item.get("name", "")),
                          str(item.get("owner", item.get("owner_guess", "unknown"))),
                          str(item.get("evidence", ""))]
                lines.append("| " + " | ".join(value.replace("|", "\\|").replace("\n", " ") for value in values) + " |")
    lines += ["", "## Host configuration declarations", "",
              "Configuration documents are listed in discovery order; declarations do not prove effective runtime routing.",
              "", "| Agent | Agent model declarations | Default model declarations |",
              "| --- | --- | --- |"]
    for result in results:
        models = result.get("host_configured_model", {})
        agent_models = json.dumps(models.get("agent_declarations", []), ensure_ascii=False)
        defaults = json.dumps(models.get("default_declarations", []), ensure_ascii=False)
        if models.get("status") != "declarations observed; runtime routing unknown":
            agent_models = "not observed: " + str(models.get("error", "not recorded"))
            defaults = "not observed"
        def safe(value):
            return value.replace("|", "\\|").replace("\n", " ")
        lines.append(f"| {safe(result['agent'])} | {safe(agent_models)} | {safe(defaults)} |")
    lines += ["", "Source evidence, errors, wire accounting, and full blocks are in report.json and per-agent logs."]
    (out / "report.md").write_text("\n".join(lines) + "\n", encoding="utf-8")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--opencode", help="Absolute path to the OpenCode executable")
    parser.add_argument("--checkout", help="Checkout whose configuration and profiles to load")
    parser.add_argument("--out", required=True, help="New private output directory (all captures are sensitive)")
    parser.add_argument("--candidate-checkout", help="Mount candidate shipped files over the installed release")
    parser.add_argument("--reanalyze", help="Re-analyze raw bodies from a retained report")
    parser.add_argument("--agent", action="append", help="Agent to measure; repeat to select multiple")
    parser.add_argument("--model-id", default="claude-opus-5-5")
    parser.add_argument("--timeout", type=int, default=180, help="Per-agent timeout in seconds")
    parser.add_argument("--probe-only", action="store_true", help="Run only the first selected agent to probe configuration")
    parser.add_argument("--live", action="store_true", help="Make real provider calls using configured models")
    parser.add_argument("--meter-file", metavar="RELPATH", help="Live provider meter JSONL path under redirected data home")
    parser.add_argument("--strip-env-prefix", action="append", metavar="PREFIX",
                        help="Strip environment names starting with PREFIX from workers; repeat as needed")
    parser.add_argument("--live-writable", action="append", metavar="DIR",
                        help="Bind an existing host directory read-write inside the live sandbox; repeat to name several")
    parser.add_argument("--capture-worker", action="store_true", help=argparse.SUPPRESS)
    args = parser.parse_args()
    if args.live and (not args.candidate_checkout or args.reanalyze or args.probe_only):
        parser.error("--live requires --candidate-checkout and cannot be combined with --reanalyze or --probe-only")
    if args.live and not args.meter_file:
        parser.error("--live requires --meter-file")
    if args.meter_file and (not args.live or Path(args.meter_file).is_absolute()
                            or ".." in Path(args.meter_file).parts or args.meter_file == "."):
        parser.error("--meter-file requires --live and a relative path under the redirected data home")
    if args.strip_env_prefix and any(not prefix for prefix in args.strip_env_prefix):
        parser.error("--strip-env-prefix cannot be empty")
    if args.capture_worker:
        return live_inner(args) if args.live else inner(args)
    if args.live_writable and not args.live:
        parser.error("--live-writable requires --live")
    if args.live:
        print("WARNING: live mode makes real provider calls.", file=sys.stderr)
    if args.reanalyze:
        out = Path(args.out).resolve()
        os.umask(0o077)
        out.mkdir(mode=0o700, parents=False, exist_ok=False)
        source = Path(args.reanalyze).resolve(strict=True)
        report = json.loads((source / "report.json").read_text(encoding="utf-8"))
        report["reanalyzed_from"] = str(source)
        for result in report["results"]:
            result["requests"] = [captured(Path(path).read_bytes(), report["model_id"],
                                           Path(report["checkout"]) if report.get("checkout") else None,
                                           Path(report["candidate_checkout"]) if report.get("candidate_checkout") else None,
                                           result["agent"])
                                  for path in result["raw_bodies"]]
        aggregate_report(out, report)
        return 0
    if not args.checkout or not args.opencode:
        parser.error("--checkout and --opencode are required for capture")
    checkout = Path(args.checkout).resolve(strict=True)
    executable = Path(args.opencode).resolve(strict=True)
    out = Path(args.out).resolve()
    if not checkout.is_dir() or not executable.is_file() or args.timeout <= 0:
        parser.error("checkout and executable must exist and timeout must be positive")
    if out == checkout or checkout in out.parents:
        parser.error("output must be outside the checkout")
    candidate = Path(args.candidate_checkout).resolve(strict=True) if args.candidate_checkout else None
    installed = (Path.home() / ".local/share/concord/current").resolve(strict=True) if candidate else None
    protected = (out, checkout, executable, Path(__file__).resolve(), Path(sys.executable).resolve())
    writables = []
    for item in args.live_writable or []:
        path = Path(item)
        if not path.is_absolute():
            parser.error(f"--live-writable requires an absolute directory path: {item}")
        try:
            path = path.resolve(strict=True)
        except (OSError, RuntimeError):
            parser.error(f"--live-writable directory does not exist: {item}")
        if not path.is_dir():
            parser.error(f"--live-writable path is not a directory: {item}")
        for root in (*protected, candidate, installed):
            if path == root or path in root.parents or root in path.parents:
                parser.error(f"--live-writable path contains or lies inside {root}: {path}")
        writables.append(path)
    host_data = (Path.home() / ".local/share/opencode").resolve()
    needed = (*protected, candidate, Path(tokenizer_cache()).resolve())
    if not args.live and host_data in needed:
        parser.error(f"capture masks the host OpenCode data directory, so no run path may be that directory: {host_data}")
    runtime_paths = {Path("/tmp")}
    configured_runtime = os.environ.get("XDG_RUNTIME_DIR")
    if configured_runtime:
        runtime_paths.add(Path(configured_runtime).resolve())
    runtime_paths.add(Path(f"/run/user/{os.getuid()}"))
    for path in runtime_paths:
        if any(path == target or path in target.parents for target in protected):
            parser.error("masked temporary/runtime directories cannot contain the output, checkout, or executables")
    masks = []
    for path in sorted(runtime_paths, key=lambda item: len(item.parts)):
        if path.is_dir():
            masks.extend(["--tmpfs", str(path)])
    print("WARNING: filesystem Unix socket IPC can bypass containment; see report limitations.", file=sys.stderr)
    cache = Path(os.environ.get("XDG_CACHE_HOME") or Path.home() / ".cache").resolve()
    if not cache.is_dir():
        parser.error("host cache directory must exist for the temporary overlay")
    candidate_binds = []
    missing = []
    if candidate:
        mappings = release_mappings(candidate, installed)
        for source in sorted((candidate / ".opencode/agents").glob("*oncord*.md")):
            for target in (installed / "agents" / source.name,
                           Path.home() / ".config/opencode/agents" / source.name):
                if target.exists():
                    mappings.append((source, target))
                else:
                    missing.append({"candidate": str(source), "missing_target": str(target)})
            checkout_agent = checkout / ".opencode/agents" / source.name
            if checkout_agent.exists() and source != checkout_agent:
                mappings.append((source, checkout_agent))
        for source, target in mappings:
            if not source.exists() or not target.exists():
                parser.error(f"candidate mount source or target missing: {source} -> {target}")
            candidate_binds.extend(["--ro-bind", str(source), str(target)])
    os.umask(0o077)
    out.mkdir(mode=0o700, parents=False, exist_ok=False)
    host_data_mask = []
    if not args.live and host_data.is_dir():
        # Capture needs no host credential. OpenCode and its plugins keep credential stores in the
        # host data directory by absolute home path, whatever XDG_DATA_HOME says, so the sandbox
        # sees an empty directory there. Only a subtree holding a path the run needs stays visible.
        host_data_mask = ["--tmpfs", str(host_data)]
        for subtree in sorted({host_data / path.relative_to(host_data).parts[0]
                               for path in needed if path and host_data in path.parents}):
            host_data_mask += ["--ro-bind", str(subtree), str(subtree)]
    results = []
    agents = args.agent or default_agents(checkout)
    if args.probe_only:
        agents = agents[:1]
    for index, agent in enumerate(agents):
        agent_out = out / f"agent-{index}"
        agent_out.mkdir(mode=0o700)
        for name in ("data", "state", "cache", "tmp", "runtime"):
            (agent_out / name).mkdir(mode=0o700)
        forwarded = ["--capture-worker", "--opencode", str(executable), "--checkout", str(checkout),
                     "--out", str(agent_out), "--timeout", str(args.timeout), "--agent", agent]
        if not args.live:
            forwarded += ["--model-id", args.model_id]
        if args.candidate_checkout:
            forwarded += ["--candidate-checkout", str(candidate)]
        if args.live:
            forwarded += ["--live", "--meter-file", args.meter_file]
        for prefix in args.strip_env_prefix or []:
            forwarded += ["--strip-env-prefix", prefix]
        # OpenCode and its plugins can write credentials into the per-agent data, state, temporary
        # and runtime directories, so those live on sandbox tmpfs; only OpenCode's log directory
        # persists under the output.
        store = agent_out / "data/opencode"
        (store / "log").mkdir(mode=0o700, parents=True)
        sandbox_binds = [argument for name in ("data", "state", "tmp", "runtime")
                         for argument in ("--perms", "0700", "--tmpfs", str(agent_out / name))]
        sandbox_binds += ["--bind", str(store / "log"), str(store / "log")]
        if args.live:
            for name in ("auth.json", "account.json", "mcp-auth.json"):
                source = host_data / name
                if source.is_file():
                    sandbox_binds.extend(["--ro-bind", str(source.resolve(strict=True)), str(store / name)])
        command = ["bwrap", "--die-with-parent", *([] if args.live else ["--unshare-net"]), "--unshare-pid", "--ro-bind", "/", "/",
                   "--dev", "/dev", "--proc", "/proc", *masks, *host_data_mask,
                   "--overlay-src", str(cache), "--tmp-overlay", str(cache),
                   "--bind", str(out), str(out),
                   *[argument for path in writables for argument in ("--bind", str(path), str(path))],
                   *candidate_binds,
                   *sandbox_binds,
                   "--chdir", str(checkout), sys.executable, str(Path(__file__).resolve()), *forwarded]
        def interrupted(signum, _frame):
            raise SystemExit(128 + signum)
        previous = {sig: signal.signal(sig, interrupted) for sig in (signal.SIGINT, signal.SIGTERM)}
        try:
            process = subprocess.Popen(command, start_new_session=True)
            try:
                exit_code = process.wait(timeout=args.timeout + 30)
            finally:
                stop_group(process)
        except subprocess.TimeoutExpired:
            exit_code = 1
        except OSError as exc:
            print(f"sandbox failed: {exc}", file=sys.stderr)
            exit_code = 1
        finally:
            for sig, handler in previous.items():
                signal.signal(sig, handler)
        report_path = agent_out / "report.json"
        if report_path.exists():
            result = json.loads(report_path.read_text(encoding="utf-8"))["results"][0]
        else:
            result = {"agent": agent, "status": "not captured", "requests": [],
                      "raw_bodies": [], "error": "sandbox did not produce a report"}
        result["sandbox_exit_code"] = exit_code
        results.append(result)
    if args.live:
        report = {"mode": "live", "checkout": str(checkout), "prompt": PROMPT,
                  "candidate_checkout": str(candidate), "candidate_missing_targets": missing,
                  "candidate_bind_args": candidate_binds,
                  "live_writable": [str(path) for path in writables], "results": results,
                  "limitations": ["Read-only mounts do not isolate filesystem sockets or prevent remote effects.",
                                  "The fixed prompt token estimate excludes message framing and may differ from provider tokenization.",
                                  "Read-only credentials cannot be refreshed by OpenCode.",
                                  "Provider and model are the session's selected model as the meter records it; "
                                  "a provider-side model substitution is not observed.",
                                  "The meter's treatment of fields the provider omits depends on its producer."]}
        write_json(out / "report.json", report)
        print("Agent | Status | Provider/model | Configured match | Input | Cache read | Cache write | Total | Prompt estimate | Net")
        for result in results:
            identity = str(result.get("provider", "unavailable")) + "/" + str(result.get("model", "unavailable"))
            print(" | ".join([str(result.get("agent")), str(result.get("status")), identity] +
                             [str(result.get(key, "unavailable")) for key in
                              ("model_matches", "input", "cache_read", "cache_write", "total", "first_message_tokens", "total_minus_first_message")]))
            mcp = result.get("mcp", {})
            print(f"  MCP: {mcp.get('status', 'configured servers not observed')}; "
                  f"connected={mcp.get('connected', [])}; failed={mcp.get('failed', [])}; "
                  f"missing={mcp.get('missing')}; plugin errors={len(result.get('plugin_errors', []))}")
        return 0 if all(r["status"] == "measured" and r["sandbox_exit_code"] == 0 for r in results) else 1
    report = {"limitations": LIMITATIONS, "checkout": str(checkout), "model_id": args.model_id,
              "prompt": PROMPT, "candidate_checkout": str(candidate) if args.candidate_checkout else None,
              "candidate_missing_targets": missing, "candidate_bind_args": candidate_binds,
              "results": results}
    aggregate_report(out, report)
    return 0 if all(r["status"] == "captured" and r["sandbox_exit_code"] == 0 for r in results) else 1


if __name__ == "__main__":
    raise SystemExit(main())
