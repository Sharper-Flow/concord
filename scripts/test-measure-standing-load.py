#!/usr/bin/env python3
"""Exercise the capture CLI with a synthetic OpenCode executable."""

import json
import os
import signal
from pathlib import Path
import subprocess
import tempfile
import time
import unittest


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
        self.tmp = tempfile.TemporaryDirectory(prefix="standing-load-test-")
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


if __name__ == "__main__":
    unittest.main(verbosity=2)
