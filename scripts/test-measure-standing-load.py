#!/usr/bin/env python3
"""Exercise the capture CLI with a synthetic OpenCode executable."""

import importlib.util
import json
import os
import signal
from pathlib import Path
import subprocess
import tempfile
import time
import unittest
from unittest import mock
from types import SimpleNamespace


SCRIPT = Path(__file__).with_name("measure-standing-load.py")
RAW = ('{ "model":"test-model", "messages" : [{"role":"system","content":"café"},'
       '{"role":"user","content":"Reply with exactly OK. Do not use tools."}], '
       '"tools" : [], "stream" : false }').encode()
STREAM_RAW = RAW.replace(b"false", b"true")

STUB = r'''#!/usr/bin/env python3
import json
import os
from pathlib import Path
import subprocess
import sys
import time
import urllib.request

if len(sys.argv) > 1 and sys.argv[1] == "api":
    if os.environ.get("STUB_API_FAIL"):
        sys.exit(7)
    print(json.dumps([{"type": "document", "path": "synthetic-config",
                       "info": {"model": {"providerID": "default-provider", "model": "default-model"},
                                "agents": {"synthetic": {"model": {"providerID": "test-provider",
                                                                     "model": "configured-model"}}}}}]))
    sys.exit(0)
out = Path(os.environ["OPENCODE_CONFIG"]).parent
if os.environ.get("EXPECT_CACHE") and os.environ.get("XDG_CACHE_HOME") != os.environ["EXPECT_CACHE"]:
    sys.exit(3)
if "--log-level" in sys.argv and sys.argv[sys.argv.index("--log-level") + 1] != "debug":
    sys.exit(2)
mode = os.environ["STUB_MODE"]
if mode == "timeout":
    subprocess.Popen([sys.executable, "-c",
        "import pathlib,time; time.sleep(2); pathlib.Path(%r).write_text('alive')" %
        str(out / "descendant-alive")])
    time.sleep(30)
    sys.exit(0)
if mode == "no-request":
    sys.exit(0)
config = json.loads((out / "opencode.json").read_text())
url = config["providers"]["standing-load"]["settings"]["baseURL"] + "/chat/completions"
body = bytes.fromhex(os.environ["STUB_BODY"])
if mode == "wrong-first":
    wrong = json.loads(body)
    wrong["model"] = "wrong-model"
    request = urllib.request.Request(url, data=json.dumps(wrong).encode(),
                                     headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(request, timeout=10) as response:
        response.read()
request = urllib.request.Request(url, data=body, headers={"Content-Type": "application/json"})
with urllib.request.urlopen(request, timeout=10) as response:
    print(response.headers["Content-Type"])
    print(response.read().decode())
'''


class StandingLoadTest(unittest.TestCase):
    def setUp(self):
        masked = [Path("/tmp").resolve(), Path(f"/run/user/{os.getuid()}").resolve()]
        if os.environ.get("XDG_RUNTIME_DIR"):
            masked.append(Path(os.environ["XDG_RUNTIME_DIR"]).resolve())
        # The capture sandbox masks runtime directories, irrespective of TMPDIR.
        bases = (Path("/var/tmp").resolve(), Path.home().resolve())
        base = next((path for path in bases if path.is_dir() and os.access(path, os.W_OK)
                     and not any(path == root or root in path.parents for root in masked)), None)
        if base is None:
            raise RuntimeError("no writable fixture directory outside masked runtime paths")
        self.tmp = tempfile.TemporaryDirectory(prefix="standing-load-test-", dir=base)
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.checkout = self.root / "project"
        self.checkout.mkdir()
        self.stub = self.root / "opencode"
        self.stub.write_text(STUB)
        self.stub.chmod(0o755)
        # The measurement must run without importing a locally installed tokenizer.
        (self.root / "tiktoken.py").write_text("raise ImportError('disabled for test')\n")
        self.out = self.root / "output"
        self.out.mkdir()
        for name in ("checkout", "data", "state", "cache", "tmp", "runtime"):
            (self.out / name).mkdir()

    def run_capture(self, mode, body=RAW, timeout=10, extra_env=None, extra_args=()):
        env = os.environ.copy()
        env.update(STUB_MODE=mode, STUB_BODY=body.hex(), PYTHONPATH=str(self.root))
        env.update(extra_env or {})
        return subprocess.run(
            ["python3", str(SCRIPT), "--opencode", str(self.stub),
             "--checkout", str(self.out / "checkout"), "--out", str(self.out),
             "--agent", "synthetic", "--model-id", "test-model",
             "--timeout", str(timeout), "--capture-worker", *extra_args],
            env=env, text=True, capture_output=True, timeout=30,
        )

    def assert_capture(self, body):
        report = json.loads((self.out / "report.json").read_text())
        self.assertEqual(report["model_id"], "test-model")
        result = report["results"][0]
        self.assertEqual(result["agent"], "synthetic")
        self.assertEqual(result["status"], "captured")
        self.assertEqual(result["host_configured_model"], {
            "status": "declarations observed; runtime routing unknown",
            "agent_declarations": [{"source": "synthetic-config",
                                     "model": {"providerID": "test-provider", "model": "configured-model"}}],
            "default_declarations": [{"source": "synthetic-config",
                                       "model": {"providerID": "default-provider", "model": "default-model"}}],
        })
        self.assertEqual(result["exit_code"], 0)
        self.assertGreaterEqual(result["first_request_elapsed_seconds"], 0)
        self.assertEqual(len(result["raw_bodies"]), 1)
        self.assertEqual(Path(result["raw_bodies"][0]).read_bytes(), body)
        request = result["requests"][0]
        self.assertEqual(request["execute_tool"], {"present": False, "definitions": []})
        self.assertEqual([b["content"] for b in request["blocks"]],
                         ["café", "Reply with exactly OK. Do not use tools."])
        self.assertEqual(request["blocks"][0]["measurement"]["utf8_bytes"], 5)
        self.assertIsNone(request["blocks"][0]["measurement"]["o200k_tokens"])
        self.assertEqual(request["blocks"][0]["measurement"]["o200k_error"],
                         "ImportError: disabled for test")
        self.assertEqual([b["wire_bytes"] for b in request["blocks"]], [7, 42])
        accounting = request["wire_accounting"]
        self.assertEqual(accounting["fields"], [
            {"field": "model", "wire_bytes": 12},
            {"field": "messages", "wire_bytes": 106},
            {"field": "tools", "wire_bytes": 2},
            {"field": "stream", "wire_bytes": 5 if body == RAW else 4},
        ])
        self.assertEqual(accounting["body_bytes"], len(body))
        self.assertEqual(accounting["part_wire_bytes"], 49)
        self.assertEqual(accounting["unmeasured_wire_bytes"], len(body) - 49)
        self.assertTrue(accounting["verified"])

    def test_plain_request_and_reply(self):
        result = self.run_capture("plain")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assert_capture(RAW)
        log = (self.out / "agent-0.log").read_text()
        self.assertIn("application/json", log)
        response = json.loads(log.split("\n", 1)[1])
        self.assertEqual(response["choices"][0]["message"], {"role": "assistant", "content": "OK"})
        self.assertEqual(response["choices"][0]["finish_reason"], "stop")

    def test_streaming_request_and_reply(self):
        result = self.run_capture("stream", STREAM_RAW)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assert_capture(STREAM_RAW)
        log = (self.out / "agent-0.log").read_text()
        self.assertIn("text/event-stream", log)
        events = [part[6:] for part in log.splitlines() if part.startswith("data: ")]
        self.assertEqual(events[-1], "[DONE]")
        chunks = [json.loads(event) for event in events[:-1]]
        self.assertEqual(chunks[0]["choices"][0]["delta"], {"role": "assistant", "content": "OK"})
        self.assertEqual(chunks[1]["choices"][0]["finish_reason"], "stop")

    def test_timeout_stops_descendant(self):
        result = self.run_capture("timeout", timeout=1)
        self.assertNotEqual(result.returncode, 0)
        report = json.loads((self.out / "report.json").read_text())
        self.assertTrue(report["results"][0]["timeout"])
        self.assertEqual(report["results"][0]["status"], "not captured")
        time.sleep(2.5)
        self.assertFalse((self.out / "descendant-alive").exists())

    def test_no_request_fails(self):
        result = self.run_capture("no-request")
        self.assertNotEqual(result.returncode, 0)
        report = json.loads((self.out / "report.json").read_text())
        self.assertEqual(report["results"][0]["status"], "not captured")

    def test_configuration_failure_is_visible(self):
        result = self.run_capture("plain", extra_env={"STUB_API_FAIL": "1"})
        self.assertEqual(result.returncode, 0, result.stderr)
        report = json.loads((self.out / "report.json").read_text())
        model = report["results"][0]["host_configured_model"]
        self.assertEqual(model["status"], "not observed")
        self.assertEqual(model["error"], "ValueError: configuration API exit 7")

    def test_reanalysis_preserves_original_request(self):
        result = self.run_capture("plain")
        self.assertEqual(result.returncode, 0, result.stderr)
        original = (self.out / "request-0-0.json").read_bytes()
        destination = self.root / "reanalyzed"
        env = os.environ.copy()
        env["PYTHONPATH"] = str(self.root)
        result = subprocess.run(
            ["python3", str(SCRIPT), "--reanalyze", str(self.out), "--out", str(destination)],
            env=env, capture_output=True, text=True, timeout=20)
        self.assertEqual(result.returncode, 0, result.stderr)
        report = json.loads((destination / "report.json").read_text())
        self.assertEqual(report["reanalyzed_from"], str(self.out))
        self.assertEqual((self.out / "request-0-0.json").read_bytes(), original)
        measurement = report["results"][0]["requests"][0]["blocks"][0]["measurement"]
        self.assertEqual(measurement["o200k_error"], "ImportError: disabled for test")

    def test_tool_and_multiple_system_blocks(self):
        tool = {"type": "function", "function": {"name": "execute", "parameters": {}}}
        body = json.dumps({
            "model": "test-model",
            "messages": [
                {"role": "system", "content": [{"type": "text", "text": "first\nline"},
                                                 {"type": "text", "text": "sécond"}]},
                {"role": "user", "content": "Reply with exactly OK. Do not use tools."},
                {"role": "user", "content": "ignore this"},
            ],
            "tools": [tool],
        }).encode()
        result = self.run_capture("plain", body)
        self.assertEqual(result.returncode, 0, result.stderr)
        report = json.loads((self.out / "report.json").read_text())
        request = report["results"][0]["requests"][0]
        self.assertEqual([block["kind"] for block in request["blocks"]],
                         ["system", "system", "user", "tool"])
        self.assertEqual(request["system_blocks_utf8_bytes"], 17)
        self.assertTrue(request["execute_tool"]["present"])
        # Wire spans keep JSON escapes: "\n" is two bytes and "é" is a six-byte \u escape.
        wire = [13, 13, 42, len(json.dumps(tool).encode())]
        self.assertEqual([block["wire_bytes"] for block in request["blocks"]], wire)
        accounting = request["wire_accounting"]
        self.assertEqual(accounting["part_wire_bytes"], sum(wire))
        self.assertEqual(accounting["unmeasured_wire_bytes"], len(body) - sum(wire))
        self.assertTrue(accounting["verified"])

    def test_only_first_request_is_accepted(self):
        result = self.run_capture("wrong-first")
        self.assertNotEqual(result.returncode, 0)
        report = json.loads((self.out / "report.json").read_text())
        self.assertEqual(report["results"][0]["status"], "not captured")
        self.assertEqual(len(report["results"][0]["requests"]), 2)

    def test_system_sections_are_lossless(self):
        checkout = self.out / "checkout"
        profile = checkout / ".opencode/agents/synthetic.md"
        profile.parent.mkdir(parents=True)
        # Generated profiles leave a blank line after frontmatter; OpenCode sends the body trimmed.
        profile.write_text("---\ndescription: synthetic\n---\n\nProfile café\n")
        instruction = checkout / "AGENTS.md"
        content = ("Host preface\nProfile café\nHost remainder\n# Code Mode\nTools.\n"
                   "<available_skills>\nskill\n</available_skills>\n"
                   f"Instructions from: {instruction}\nrules\n"
                   "<mcp_instructions>\nmcp\n</mcp_instructions>\n"
                   "Here is some useful information about the environment you are running in:\nenv\n")
        body = json.dumps({"model": "test-model", "messages": [
            {"role": "system", "content": content},
            {"role": "developer", "content": "Unmatched opening\n"},
            {"role": "user", "content": "Reply with exactly OK. Do not use tools."}
        ]}).encode()
        result = self.run_capture("plain", body)
        self.assertEqual(result.returncode, 0, result.stderr)
        report = json.loads((self.out / "report.json").read_text())
        block = report["results"][0]["requests"][0]["blocks"][0]
        sections = block["sections"]
        self.assertEqual("".join(section["content"] for section in sections), content)
        self.assertEqual(sum(section["measurement"]["utf8_bytes"] for section in sections), len(content.encode()))
        self.assertEqual([section["kind"] for section in sections],
                         ["opening", "agent_profile", "opening", "code_mode", "available_skills", "instruction",
                          "mcp_instructions", "environment"])
        self.assertEqual([section["content"] for section in sections[:3]],
                         ["Host preface\n", "Profile café", "\nHost remainder\n"])
        self.assertEqual([section["owner"] for section in sections[:3]],
                         ["unknown", "checkout", "unknown"])
        self.assertEqual(sections[1]["source"], str(profile))
        self.assertEqual(sections[5]["source"], str(instruction))
        self.assertEqual(sections[5]["owner"], "checkout")
        unmatched = report["results"][0]["requests"][0]["blocks"][1]["sections"]
        self.assertEqual([(s["kind"], s["owner"], s["content"]) for s in unmatched],
                         [("opening", "unknown", "Unmatched opening\n")])

    def test_candidate_profile_takes_precedence(self):
        checkout_profile = self.out / "checkout/.opencode/agents/synthetic.md"
        checkout_profile.parent.mkdir(parents=True)
        checkout_profile.write_text("---\ndescription: synthetic\n---\n\nShared\n")
        candidate = self.root / "candidate"
        candidate_profile = candidate / ".opencode/agents/synthetic.md"
        candidate_profile.parent.mkdir(parents=True)
        candidate_profile.write_text("---\ndescription: synthetic\n---\n\nShared\n")
        body = json.dumps({"model": "test-model", "messages": [
            {"role": "system", "content": "Shared\n"},
            {"role": "user", "content": "Reply with exactly OK. Do not use tools."}
        ]}).encode()
        result = self.run_capture("plain", body, extra_args=("--candidate-checkout", str(candidate)))
        self.assertEqual(result.returncode, 0, result.stderr)
        report = json.loads((self.out / "report.json").read_text())
        sections = report["results"][0]["requests"][0]["blocks"][0]["sections"]
        self.assertEqual([(s["kind"], s["source"], s["owner"]) for s in sections[:1]],
                         [("agent_profile", str(candidate_profile), "candidate checkout")])

    def test_capture_uses_host_cache_path(self):
        cache = str(self.root / "host-cache")
        Path(cache).mkdir()
        result = self.run_capture("plain", extra_env={"XDG_CACHE_HOME": cache, "EXPECT_CACHE": cache})
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_default_agents_follow_checkout_contracts(self):
        (self.checkout / "contracts").mkdir()
        (self.checkout / "contracts/agent-primary-profiles.v1.json").write_text(
            json.dumps({"profiles": [{"id": "fixture-primary"}, {"id": "fixture-helper"}]}))
        (self.checkout / "contracts/agent-utilities.v1.json").write_text(
            json.dumps({"utilities": [{"id": "fixture-utility"}]}))
        bwrap = self.root / "bwrap"
        bwrap.write_text("#!/usr/bin/env python3\nimport os,sys\n"
                         "from pathlib import Path\n"
                         "p=Path(os.environ['BWRAP_ARGS'])\n"
                         "with p.open('a') as f: f.write(sys.argv[sys.argv.index('--agent')+1]+'\\n')\n"
                         "sys.exit(1)\n")
        bwrap.chmod(0o755)
        log = self.root / "agents.txt"
        env = os.environ.copy()
        env.update(PATH=str(self.root) + os.pathsep + env["PATH"], BWRAP_ARGS=str(log))
        subprocess.run(["python3", str(SCRIPT), "--opencode", str(self.stub),
                        "--checkout", str(self.checkout), "--out", str(self.root / "defaults")],
                       env=env, capture_output=True, timeout=20)
        self.assertEqual(log.read_text().splitlines(),
                         ["fixture-primary", "fixture-helper", "concord-fixture-utility"])

    def test_sandbox_overlays_host_cache(self):
        cache = self.root / "host-cache"
        cache.mkdir()
        bwrap = self.root / "bwrap"
        bwrap.write_text(
            "#!/usr/bin/env python3\n"
            "import json, os, sys\n"
            "from pathlib import Path\n"
            "Path(os.environ['BWRAP_ARGS']).write_text(json.dumps(sys.argv[1:]))\n"
            "sys.exit(1)\n"
        )
        bwrap.chmod(0o755)
        output = self.root / "outer"
        args_file = self.root / "bwrap-args.json"
        env = os.environ.copy()
        env.update(PATH=str(self.root) + os.pathsep + env["PATH"], XDG_CACHE_HOME=str(cache),
                   BWRAP_ARGS=str(args_file))
        subprocess.run(["python3", str(SCRIPT), "--opencode", str(self.stub),
                        "--checkout", str(self.checkout), "--out", str(output),
                        "--agent", "synthetic"], env=env, capture_output=True, timeout=20)
        args = json.loads(args_file.read_text())
        self.assertIn("--unshare-net", args)
        self.assertIn("--unshare-pid", args)
        self.assertEqual(args[args.index("--ro-bind"):args.index("--ro-bind") + 3], ["--ro-bind", "/", "/"])
        self.assertIn(["--overlay-src", str(cache), "--tmp-overlay", str(cache)],
                      [args[i:i + 4] for i in range(len(args) - 3)])
        self.assertIn(["--bind", str(output), str(output)],
                      [args[i:i + 3] for i in range(len(args) - 2)])
        agent_out = output / "agent-0"
        for name in ("data", "state", "tmp", "runtime"):
            self.assertIn(["--perms", "0700", "--tmpfs", str(agent_out / name)],
                          [args[i:i + 4] for i in range(len(args) - 3)])
        store = agent_out / "data/opencode"
        self.assertIn(["--bind", str(store / "log"), str(store / "log")],
                      [args[i:i + 3] for i in range(len(args) - 2)])

    def sandbox_recorder(self, home):
        """Return (env, args file) for a bwrap stand-in that records its arguments and starts nothing."""
        bwrap = self.root / "bwrap"
        bwrap.write_text("#!/usr/bin/env python3\nimport json, os, sys\n"
                         "from pathlib import Path\n"
                         "Path(os.environ['BWRAP_ARGS']).write_text(json.dumps(sys.argv[1:]))\n"
                         "sys.exit(1)\n")
        bwrap.chmod(0o755)
        args_file = self.root / "args.json"
        env = os.environ.copy()
        env.update(HOME=str(home), XDG_CACHE_HOME=str(home / ".cache"),
                   PATH=str(self.root) + os.pathsep + env["PATH"], BWRAP_ARGS=str(args_file))
        return env, args_file

    def test_capture_sandbox_keeps_store_off_disk_and_hides_host_credentials(self):
        home = self.root / "home"
        host_data = home / ".local/share/opencode"
        (home / ".cache").mkdir(parents=True)
        (host_data / "captures").mkdir(parents=True)
        checkout = host_data / "worktrees/project"
        checkout.mkdir(parents=True)
        credentials = [host_data / name for name in ("auth.json", "plugin-store.json", "opencode.db")]
        for path in credentials:
            path.write_text("secret fixture")
        (host_data / "tokenizer").mkdir()
        output = host_data / "captures/outer"
        env, args_file = self.sandbox_recorder(home)
        env["TIKTOKEN_CACHE_DIR"] = str(host_data / "tokenizer")
        subprocess.run(["python3", str(SCRIPT), "--opencode", str(self.stub),
                        "--checkout", str(checkout), "--out", str(output), "--agent", "synthetic"],
                       env=env, capture_output=True, text=True, timeout=20)
        args = json.loads(args_file.read_text())
        tmpfs = [args[i + 1] for i in range(len(args) - 1) if args[i] == "--tmpfs"]
        binds = [args[i:i + 3] for i in range(len(args) - 2) if args[i] in ("--bind", "--ro-bind")]

        def within(root, target):
            return root == Path(target) or root in Path(target).parents

        def below(root, target):
            return root in Path(target).parents

        # A session or plugin can write credentials into its data, state, temporary or runtime
        # directory, so each is a sandbox tmpfs and only OpenCode's log directory persists.
        agent_out = output / "agent-0"
        store = agent_out / "data/opencode"
        for name in ("data", "state", "tmp", "runtime"):
            self.assertIn(str(agent_out / name), tmpfs)
        self.assertEqual([target for _option, _source, target in binds if within(agent_out, target)],
                         [str(store / "log")])
        # A host plugin reads its credential store from the host data directory by absolute home
        # path. Capture needs no credential, so the sandbox sees that directory empty, except for
        # the subtrees holding the checkout, the output and the tokenizer cache.
        subtrees = [str(host_data / "captures"), str(host_data / "tokenizer"), str(host_data / "worktrees")]
        self.assertIn(str(host_data), tmpfs)
        self.assertEqual([target for _option, _source, target in binds if Path(target).parent == host_data],
                         subtrees)
        self.assertTrue(all(any(within(Path(subtree), target) for subtree in subtrees)
                            for _option, _source, target in binds if below(host_data, target)))
        self.assertLess(args.index(str(host_data)), args.index(subtrees[0]))
        self.assertLess(args.index(subtrees[0]), args.index(str(output)))
        for path in credentials:
            self.assertNotIn(str(path), args)
        self.assertEqual(args[args.index("--chdir") + 1], str(checkout))

    def test_capture_refuses_host_data_directory_as_run_path(self):
        home = self.root / "home"
        host_data = home / ".local/share/opencode"
        host_data.mkdir(parents=True)
        (home / ".cache").mkdir()
        (host_data / "auth.json").write_text("secret fixture")
        env, args_file = self.sandbox_recorder(home)
        output = self.root / "refused-host-data"
        result = subprocess.run(["python3", str(SCRIPT), "--opencode", str(self.stub),
                                 "--checkout", str(host_data), "--out", str(output), "--agent", "synthetic"],
                                env=env, capture_output=True, text=True, timeout=20)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("host OpenCode data directory", result.stderr)
        self.assertFalse(args_file.exists())
        self.assertFalse(output.exists())

    def test_capture_refuses_output_in_masked_runtime_directory(self):
        runtime = self.root / "runtime"
        runtime.mkdir()
        system_tmp = tempfile.TemporaryDirectory(prefix="standing-load-test-", dir="/tmp")
        self.addCleanup(system_tmp.cleanup)
        for name, output in (("tmp", Path(system_tmp.name) / "out"), ("runtime", runtime / "out")):
            with self.subTest(name):
                env, args_file = self.sandbox_recorder(self.root / "home")
                env["XDG_RUNTIME_DIR"] = str(runtime)
                result = subprocess.run(["python3", str(SCRIPT), "--opencode", str(self.stub),
                                         "--checkout", str(self.checkout), "--out", str(output),
                                         "--agent", "synthetic"],
                                        env=env, capture_output=True, text=True, timeout=20)
                self.assertEqual(result.returncode, 2, result.stderr)
                self.assertIn("masked temporary/runtime directories cannot contain", result.stderr)
                self.assertFalse(args_file.exists())
                self.assertFalse(output.exists())

    def test_parent_signal_stops_sandbox_group(self):
        bwrap = self.root / "bwrap"
        stopped = self.root / "sandbox-stopped"
        bwrap.write_text("#!/usr/bin/env python3\nimport os,signal,sys,time\n"
                         "from pathlib import Path\n"
                         "def stop(*_):\n"
                         f"    Path({str(stopped)!r}).write_text('stopped')\n"
                         "    sys.exit(0)\n"
                         "signal.signal(signal.SIGTERM, stop)\n"
                         "print('ready:'+str(os.getpid()), flush=True)\n"
                         "time.sleep(30)\n")
        bwrap.chmod(0o755)
        env = os.environ.copy()
        env["PATH"] = str(self.root) + os.pathsep + env["PATH"]
        process = subprocess.Popen(["python3", str(SCRIPT), "--opencode", str(self.stub),
                                    "--checkout", str(self.checkout), "--out", str(self.root / "signal-out"),
                                    "--agent", "synthetic"], env=env, stdout=subprocess.PIPE,
                                   stderr=subprocess.DEVNULL, text=True)
        pid = None
        try:
            pid = int(process.stdout.readline().strip().split(":")[1])
            process.send_signal(signal.SIGTERM)
            process.communicate(timeout=5)
            self.assertEqual(process.returncode, 128 + signal.SIGTERM)
            self.assertTrue(stopped.exists())
        finally:
            if pid is not None:
                try:
                    os.killpg(pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
            if process.poll() is None:
                process.kill()
                process.wait()

    def load_module(self):
        spec = importlib.util.spec_from_file_location("standing_load", SCRIPT)
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        return module

    def test_live_meter_first_record_and_configured_model(self):
        module = self.load_module()
        meter = self.root / "meter.jsonl"
        record = {"agent": "synthetic", "providerID": "provider", "modelID": "actual",
                  "tokens": {"input": 100}, "cache": {"read": 20, "write": 5}}
        meter.write_text(json.dumps(record) + "\n" + json.dumps({**record, "modelID": "configured"}) + "\n")
        def live(configured):
            with mock.patch.object(module, "measure", return_value={"o200k_tokens": 10}):
                return module.live_record(meter, "synthetic", configured)
        fallback = live({"agent_declarations": [{"model": {"providerID": "provider", "model": "configured"}}]})
        self.assertEqual(fallback["model"], "actual")
        self.assertFalse(fallback["model_matches"])
        self.assertEqual(fallback["status"], "error")
        self.assertEqual(fallback["total"], 125)
        self.assertEqual(fallback["total_minus_first_message"], 115)
        default = live({"agent_declarations": [], "default_declarations": [{"model": "provider/actual"}]})
        self.assertEqual(default["status"], "measured")
        self.assertTrue(default["model_matches"])
        self.assertEqual(live({"agent_declarations": [], "default_declarations": []})["status"], "error")
        precedence = live({"agent_declarations": [{"model": "provider/actual"}],
                           "default_declarations": [{"model": "provider/other"}]})
        self.assertEqual(precedence["status"], "measured")
        self.assertEqual(module.live_record(self.root / "missing", "synthetic", {})["status"], "error")
        meter.write_text("")
        self.assertEqual(live({"agent_declarations": [{"model": "provider/actual"}]})["status"], "error")
        meter.write_text(json.dumps({**record, "agent": "title"}) + "\n" + json.dumps(record) + "\n")
        self.assertEqual(live({"agent_declarations": [{"model": "provider/actual"}]})["status"], "error")

    def test_live_requires_candidate(self):
        result = subprocess.run(["python3", str(SCRIPT), "--live", "--out", str(self.root / "live")],
                                capture_output=True, text=True, timeout=20)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("requires --candidate-checkout", result.stderr)

    def test_live_requires_meter_file(self):
        output = self.root / "live"
        result = subprocess.run(["python3", str(SCRIPT), "--live", "--candidate-checkout", str(self.root),
                                 "--out", str(output)], capture_output=True, text=True, timeout=20)
        self.assertEqual(result.returncode, 2)
        self.assertIn("--live requires --meter-file", result.stderr)
        self.assertFalse(output.exists())

    def test_worker_strips_only_requested_prefixes_and_server(self):
        module = self.load_module()
        with mock.patch.dict(os.environ, {"FIRST_ID": "1", "SECOND_ID": "2",
                                         "KEEP_ID": "3", "OPENCODE_SERVER": "server"}, clear=True):
            module.worker_environment(self.out, [])
            self.assertEqual(os.environ["FIRST_ID"], "1")
            module.worker_environment(self.out, ["FIRST_", "SECOND_"])
            self.assertNotIn("FIRST_ID", os.environ)
            self.assertNotIn("SECOND_ID", os.environ)
            self.assertEqual(os.environ["KEEP_ID"], "3")
            self.assertNotIn("OPENCODE_SERVER", os.environ)

    def test_strip_env_prefix_rejects_empty_prefix(self):
        output = self.root / "result"
        result = subprocess.run(["python3", str(SCRIPT), "--out", str(output), "--strip-env-prefix", ""],
                                capture_output=True, text=True, timeout=20)
        self.assertEqual(result.returncode, 2)
        self.assertIn("--strip-env-prefix cannot be empty", result.stderr)
        self.assertFalse(output.exists())

    def test_meter_file_requires_live(self):
        output = self.root / "result"
        result = subprocess.run(["python3", str(SCRIPT), "--out", str(output), "--meter-file", "meter/usage.jsonl"],
                                capture_output=True, text=True, timeout=20)
        self.assertEqual(result.returncode, 2)
        self.assertIn("--meter-file requires --live", result.stderr)
        self.assertFalse(output.exists())

    def test_live_rejects_meter_paths_outside_data_home(self):
        for path in ("/absolute", "../outside", "inside/../../outside", "."):
            with self.subTest(path=path):
                result = subprocess.run(["python3", str(SCRIPT), "--live", "--candidate-checkout", str(self.root),
                                         "--meter-file", path, "--out", str(self.root / "live")],
                                        capture_output=True, text=True, timeout=20)
                self.assertEqual(result.returncode, 2)
                self.assertIn("relative path under the redirected data home", result.stderr)

    def test_live_writable_requires_live(self):
        result = subprocess.run(["python3", str(SCRIPT), "--out", str(self.root / "result"),
                                 "--live-writable", str(self.root)],
                                capture_output=True, text=True, timeout=20)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("--live-writable requires --live", result.stderr)
        self.assertFalse((self.root / "result").exists())

    def test_live_writable_validation_and_mount(self):
        home = self.root / "home"
        installed = home / ".local/share/concord/current"
        candidate = self.root / "candidate"
        for root, dirs in ((installed, ("skills", "instructions", "adapter/opencode", "agents")),
                           (candidate, ("skills", ".concord/instructions", "adapter/opencode", ".opencode/agents")),
                           (home, (".cache",))):
            for directory in dirs:
                (root / directory).mkdir(parents=True, exist_ok=True)
        env, args_file = self.sandbox_recorder(home)
        command = ["python3", str(SCRIPT), "--opencode", str(self.stub),
                   "--checkout", str(self.checkout), "--agent", "synthetic",
                   "--candidate-checkout", str(candidate), "--live", "--meter-file", "meter/usage.jsonl",
                   "--strip-env-prefix", "FIRST_", "--strip-env-prefix", "SECOND_"]
        # Validation precedes every write, so one existing output serves each refused path.
        output = self.root / "refused"
        (output / "child").mkdir(parents=True)
        (self.root / "file").write_text("not a directory")
        (self.root / "link").symlink_to(candidate / "skills")
        refused = [("relative", "absolute"),
                   (str(self.root / "missing"), "does not exist"),
                   (str(self.root / "file"), "not a directory"),
                   (str(candidate), "contains or lies inside"),
                   (str(candidate / "skills"), "contains or lies inside"),
                   (str(self.root / "link"), "contains or lies inside"),
                   (str(installed / "skills"), "contains or lies inside"),
                   (str(self.checkout), "contains or lies inside"),
                   (str(output / "child"), "contains or lies inside"),
                   (str(home), "contains or lies inside"),
                   (str(self.root), "contains or lies inside")]
        for path, reason in refused:
            with self.subTest(path=path):
                result = subprocess.run([*command, "--out", str(output), "--live-writable", path],
                                        env=env, capture_output=True, text=True, timeout=20)
                self.assertNotEqual(result.returncode, 0)
                self.assertIn("--live-writable", result.stderr)
                self.assertIn(reason, result.stderr)
                self.assertFalse(args_file.exists())
        first, second = self.root / "plugin-state", self.root / "plugin-state-2"
        for path in (first, second):
            path.mkdir()
        output = self.root / "live-output"
        subprocess.run([*command, "--out", str(output),
                        "--live-writable", str(first), "--live-writable", str(second)],
                       env=env, capture_output=True, text=True, timeout=20)
        args = json.loads(args_file.read_text())
        self.assertIn(["--meter-file", "meter/usage.jsonl"], [args[i:i + 2] for i in range(len(args) - 1)])
        self.assertEqual([args[i + 1] for i in range(len(args) - 1) if args[i] == "--strip-env-prefix"],
                         ["FIRST_", "SECOND_"])
        for path in (first, second):
            self.assertIn(["--bind", str(path), str(path)],
                          [args[i:i + 3] for i in range(len(args) - 2)])
        # Candidate read-only mounts land after writable binds, so a writable directory cannot
        # hide a candidate file mounted inside it.
        self.assertLess(args.index(str(second)), args.index(str(candidate / "skills")))
        self.assertEqual(json.loads((output / "report.json").read_text())["live_writable"],
                         [str(first), str(second)])

    def run_live_worker(self, config_log, run_log, servers):
        """Run the live worker with mounts verified and OpenCode replaced by log writes.

        config_log is log text present before the run; run_log is what the run appends; servers is
        the configured MCP server map, or None when the configuration API fails.
        """
        module = self.load_module()
        home = self.root / "home"
        installed = home / ".local/share/concord/current"
        candidate = self.root / "candidate"
        for root, dirs in ((installed, ("skills", "instructions", "adapter/opencode", "agents")),
                           (candidate, ("skills", ".concord/instructions", "adapter/opencode", ".opencode/agents")),
                           (home, (".config/opencode/agents",))):
            for directory in dirs:
                (root / directory).mkdir(parents=True, exist_ok=True)
        for profile in (installed / "agents/synthetic.md", candidate / ".opencode/agents/synthetic.md",
                        home / ".config/opencode/agents/synthetic.md"):
            profile.write_text("profile")
        log = self.out / "data/opencode/log/opencode.log"
        log.parent.mkdir(parents=True, exist_ok=True)
        log.write_text(config_log)
        args = SimpleNamespace(candidate_checkout=str(candidate), agent=["synthetic"],
                               out=str(self.out), opencode=str(self.stub), checkout=str(self.checkout), timeout=10,
                               meter_file="meter/usage.jsonl", strip_env_prefix=[])
        original_read = Path.read_text
        def read_text(path, *args, **kwargs):
            if str(path) == "/proc/self/mountinfo":
                targets = [installed / "skills", installed / "instructions", installed / "adapter/opencode",
                           installed / "agents/synthetic.md", home / ".config/opencode/agents/synthetic.md"]
                return "\n".join(f"0 0 0:0 / {target} ro - bind x ro" for target in targets)
            return original_read(path, *args, **kwargs)
        def popen(*_args, **_kwargs):
            with log.open("a") as handle:
                handle.write(run_log)
            process = mock.Mock()
            process.wait.return_value = 0
            return process
        documents = None if servers is None else [
            {"type": "document", "path": "config", "info": {"mcp": {"servers": servers}}}]
        configured = {"agent_declarations": [{"model": "provider/model"}]}
        with mock.patch.object(Path, "home", return_value=home), \
             mock.patch.object(Path, "read_text", read_text), \
             mock.patch.object(module.os.path, "samestat", return_value=True), \
             mock.patch.object(module, "configured_model", return_value=(configured, documents)), \
             mock.patch.object(module, "live_record", return_value={"status": "measured"}) as meter, \
             mock.patch.object(module.subprocess, "Popen", side_effect=popen), \
             mock.patch.object(module, "stop_group"), mock.patch.dict(os.environ):
            code = module.live_inner(args)
        self.assertEqual(meter.call_args.args[0], self.out / "data/meter/usage.jsonl")
        return code, json.loads((self.out / "report.json").read_text())["results"][0]

    def test_live_mcp_and_plugin_outcomes(self):
        def line(message, server):
            return f'timestamp=t level=INFO run=r message="{message}" server={server} tools=1 role=server\n'
        servers = {"good": {"disabled": False}, "other": {}, "off": {"disabled": True}}
        connected = line("mcp connected", "good") + line("mcp client attached", "other")
        code, result = self.run_live_worker("", connected, servers)
        self.assertEqual((code, result["status"]), (0, "measured"))
        self.assertEqual(result["mcp"]["configured"], ["good", "other"])
        self.assertEqual(result["mcp"]["missing"], [])
        cases = {
            "connect failure": ("", connected + line("mcp connect failed", "good"), servers),
            "dropped connection": ("", connected + line("mcp connection dropped", "other"), servers),
            "server never mentioned": ("", line("mcp connected", "good"), servers),
            "connected only before the run": (line("mcp connected", "other"), line("mcp connected", "good"), servers),
            "plugin error": ("", connected + "level=ERROR message=\"failed to load plugin\" plugin=x\n", servers),
            "configuration unavailable": ("", connected, None),
        }
        for name, (before, during, configured) in cases.items():
            with self.subTest(name):
                code, result = self.run_live_worker(before, during, configured)
                self.assertEqual((code, result["status"]), (1, "error"))
        _, result = self.run_live_worker("", line("mcp connected", "good"), servers)
        self.assertEqual(result["mcp"]["missing"], ["other"])

    def test_live_worker_rejects_meter_symlink_outside_data_home(self):
        outside = self.root / "outside"
        outside.mkdir()
        (self.out / "data").mkdir(parents=True, exist_ok=True)
        (self.out / "data/meter").symlink_to(outside, target_is_directory=True)
        with self.assertRaisesRegex(ValueError, "meter file must remain under the redirected data home"):
            self.run_live_worker("", "", {})

    def test_candidate_checkout_bind_paths(self):
        home = self.root / "home"
        installed = home / ".local/share/concord/v-test"
        current = home / ".local/share/concord/current"
        candidate = self.root / "candidate"
        for path in (installed / "skills", installed / "instructions",
                     installed / "adapter/opencode", installed / "agents",
                     home / ".config/opencode/agents",
                     candidate / "skills", candidate / ".concord/instructions",
                     candidate / "adapter/opencode", candidate / ".opencode/agents",
                     home / ".cache"):
            path.mkdir(parents=True, exist_ok=True)
        current.symlink_to(installed, target_is_directory=True)
        source = candidate / ".opencode/agents/concord-implement.md"
        source.write_text("candidate profile\n")
        checkout_agent = self.checkout / ".opencode/agents/concord-implement.md"
        checkout_agent.parent.mkdir(parents=True)
        checkout_agent.write_text("checkout profile\n")
        for target in (installed / "agents/concord-implement.md",
                       home / ".config/opencode/agents/concord-implement.md"):
            target.write_text("installed profile\n")
        bwrap = self.root / "bwrap"
        bwrap.write_text("#!/usr/bin/env python3\nimport json, os, sys\n"
                         "from pathlib import Path\n"
                         "Path(os.environ['BWRAP_ARGS']).write_text(json.dumps(sys.argv[1:]))\n"
                         "sys.exit(1)\n")
        bwrap.chmod(0o755)
        args_file = self.root / "candidate-args.json"
        env = os.environ.copy()
        env.update(HOME=str(home), XDG_CACHE_HOME=str(home / ".cache"),
                   PATH=str(self.root) + os.pathsep + env["PATH"], BWRAP_ARGS=str(args_file))
        result = subprocess.run(["python3", str(SCRIPT), "--opencode", str(self.stub),
                                 "--checkout", str(self.checkout), "--out", str(self.root / "candidate-out"),
                                 "--agent", "concord-implement", "--candidate-checkout", str(candidate)],
                                env=env, capture_output=True, text=True, timeout=20)
        self.assertTrue(args_file.exists(), result.stderr)
        args = json.loads(args_file.read_text())
        expected = [
            (candidate / "skills", installed / "skills"),
            (candidate / ".concord/instructions", installed / "instructions"),
            (candidate / "adapter/opencode", installed / "adapter/opencode"),
            (source, installed / "agents/concord-implement.md"),
            (source, home / ".config/opencode/agents/concord-implement.md"),
            (source, checkout_agent),
        ]
        for source, target in expected:
            self.assertIn(["--ro-bind", str(source), str(target)],
                          [args[i:i + 3] for i in range(len(args) - 2)])
        auth = home / ".local/share/opencode/auth.json"
        auth.parent.mkdir(parents=True)
        auth.write_text("secret fixture")
        account = auth.parent / "account.json"
        account.write_text("secret fixture")
        mcp = auth.parent / "mcp-auth.json"
        mcp.symlink_to(account)
        env["XDG_DATA_HOME"] = str(self.root / "project-data")
        live_out = self.root / "live-output"
        result = subprocess.run(["python3", str(SCRIPT), "--opencode", str(self.stub),
                                 "--checkout", str(self.checkout), "--out", str(live_out),
                                 "--agent", "concord-implement", "--candidate-checkout", str(candidate), "--live",
                                 "--meter-file", "meter/usage.jsonl"],
                                env=env, capture_output=True, text=True, timeout=20)
        args = json.loads(args_file.read_text())
        self.assertNotIn("--unshare-net", args)
        self.assertNotIn("--model", args)
        # OpenCode copies mounted credentials into its data store, so the data directory must be a
        # tmpfs mounted before the credentials, with only the log directory persisted under the output.
        store = live_out / "agent-0/data/opencode"
        tmpfs = args.index("--tmpfs", args.index(str(live_out)))
        self.assertEqual(args[tmpfs + 1], str(store.parent))
        self.assertIn(["--bind", str(store / "log"), str(store / "log")],
                      [args[i:i + 3] for i in range(tmpfs, len(args) - 2)])
        for name, source in (("auth.json", auth), ("account.json", account), ("mcp-auth.json", account)):
            self.assertIn(["--ro-bind", str(source), str(store / name)],
                          [args[i:i + 3] for i in range(tmpfs, len(args) - 2)])
            self.assertFalse((store / name).exists())
        account.unlink()
        result = subprocess.run(["python3", str(SCRIPT), "--opencode", str(self.stub),
                                 "--checkout", str(self.checkout), "--out", str(self.root / "missing-auth-output"),
                                 "--agent", "concord-implement", "--candidate-checkout", str(candidate), "--live",
                                 "--meter-file", "meter/usage.jsonl"],
                                env=env, capture_output=True, text=True, timeout=20)
        args = json.loads(args_file.read_text())
        self.assertNotIn(str(self.root / "missing-auth-output/agent-0/data/opencode/account.json"), args)
        self.assertNotIn(str(self.root / "missing-auth-output/agent-0/data/opencode/mcp-auth.json"), args)
        auth.unlink()
        subprocess.run(["python3", str(SCRIPT), "--opencode", str(self.stub),
                        "--checkout", str(self.checkout), "--out", str(self.root / "no-auth-output"),
                         "--agent", "concord-implement", "--candidate-checkout", str(candidate), "--live",
                         "--meter-file", "meter/usage.jsonl"],
                       env=env, capture_output=True, text=True, timeout=20)
        args = json.loads(args_file.read_text())
        self.assertNotIn(str(self.root / "no-auth-output/agent-0/data/opencode/auth.json"), args)
        # Live mode runs on the host's real state, so the host data directory stays visible.
        self.assertNotIn(["--tmpfs", str(auth.parent)],
                         [args[i:i + 2] for i in range(len(args) - 1)])
        for source, target in expected:
            self.assertIn(["--ro-bind", str(source), str(target)],
                          [args[i:i + 3] for i in range(len(args) - 2)])


if __name__ == "__main__":
    unittest.main(verbosity=2)
