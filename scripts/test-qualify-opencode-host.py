#!/usr/bin/env python3
"""Pure checks for the OpenCode host qualification report."""
import importlib.util
import io
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import time
from types import SimpleNamespace
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("qualify", Path(__file__).with_name("qualify-opencode-host.py"))
qualify = importlib.util.module_from_spec(spec)
spec.loader.exec_module(qualify)
inner_spec = importlib.util.spec_from_file_location("qualification_inner", Path(__file__).parent / "testdata/qualify-opencode-host/inner.py")
inner = importlib.util.module_from_spec(inner_spec)
inner_spec.loader.exec_module(inner)


class QualificationTests(unittest.TestCase):
    def setUp(self):
        self.first = {"action": "edit", "resource": "*", "effect": "deny"}
        self.second = {"action": "shell", "resource": "git *", "effect": "allow"}
        self.expected = {"agent": {"mode": "primary", "hidden": False,
                                   "permissions": [self.first, self.second]}}

    def registry(self, rules):
        return [{"id": "agent", "mode": "primary", "hidden": False, "permissions": rules}]

    def test_permissions_match_with_host_defaults(self):
        default = {"action": "*", "resource": "*", "effect": "allow"}
        self.assertEqual([], qualify.compare_agents(self.expected, self.registry([default, self.first, self.second])))

    def test_permissions_reordered(self):
        self.assertTrue(qualify.compare_agents(self.expected, self.registry([self.second, self.first])))

    def test_permissions_missing(self):
        self.assertTrue(qualify.compare_agents(self.expected, self.registry([self.first])))

    def test_effective_permission_evidence(self):
        for case in inner.permission_cases.CASES:
            with self.subTest(case=case["name"]):
                command = case.get("command", "touch qualification-" + case["name"])
                effect = case["effect"]
                agent = case.get("agent", "qualification-" + case["name"])
                state = {"status": "completed" if effect == "allow" else "error",
                         "input": {"command": command},
                         "metadata": {"exit": 0},
                         "error": ({"type": "aborted", "message": "The user declined this tool call"}
                                   if effect == "ask" else
                                   {"type": "permission.rejected", "message": "Permission denied: shell"}),
                         "content": [{"type": "text", "text": case.get("output", "(no output)")}],
                         }
                tools = [] if effect == "removed" else [{"id": "call_permission", "name": "shell", "state": state}]
                requests = ([{"id": "per_one", "sessionID": "ses_one", "action": "shell",
                              "resources": [command], "source": {"type": "tool", "id": "call_permission"}}]
                            if effect == "ask" else [])
                marker = effect == "allow" and "output" not in case
                rejected = effect == "ask"
                offered = [["read"]] if effect == "removed" else [["shell", "read"]]
                agents = [agent, agent]
                evaluate = inner.permission_cases.evaluate
                def proof(**changes):
                    values = dict(session="ses_one", requests=requests, tools=tools, marker=marker,
                                  rejected=rejected, offered=offered, agents=agents, idle=effect != "ask")
                    return evaluate(case, **(values | changes))
                self.assertTrue(proof())
                self.assertTrue(proof(offered=[[], *offered]))
                self.assertFalse(proof(marker=not marker))
                self.assertFalse(proof(agents=[agent, "wrong-agent"]))
                self.assertFalse(proof(agents=[agent]))
                self.assertFalse(proof(offered=[]))
                if effect == "removed":
                    self.assertFalse(proof(offered=[[], []]))
                    self.assertFalse(proof(offered=[["shell"]]))
                    self.assertFalse(proof(idle=False))
                    self.assertFalse(proof(tools=[{"name": "shell"}]))
                    continue
                self.assertFalse(proof(tools=[]))
                self.assertFalse(proof(tools=tools + tools))
                self.assertFalse(proof(offered=[["read"]]))
                self.assertFalse(proof(offered=[[], ["read"], ["shell"]]))
                if effect == "ask":
                    self.assertFalse(proof(requests=[]))
                    self.assertFalse(proof(rejected=False))
                    self.assertFalse(proof(session="ses_other"))
                    self.assertFalse(proof(requests=[{**requests[0], "source": {"type": "tool", "id": "other"}}]))
                    state["error"] = {"type": "error", "message": "different error"}
                    self.assertFalse(proof())
                else:
                    self.assertFalse(proof(requests=[{"id": "per_unexpected"}]))
                if effect == "deny":
                    state["error"] = {"message": "unrelated tool error"}
                    self.assertFalse(proof())
                if effect == "allow":
                    state["content"][0]["text"] += "unexpected"
                    self.assertFalse(proof())

    def test_synthetic_agents_preserve_override_order(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            inner.permission_agents(root)
            agents = qualify.declarations(root)
            for case in inner.permission_cases.CASES:
                if "rules" not in case:
                    continue
                rules = agents["qualification-" + case["name"]]["permissions"]
                self.assertEqual(case["rules"], [(rule["resource"], rule["effect"]) for rule in rules])

    def test_agent_mode_mismatch(self):
        registry = self.registry([self.first, self.second])
        registry[0]["mode"] = "subagent"
        self.assertIn("agent: mode differs", qualify.compare_agents(self.expected, registry))

    def test_agent_hidden_mismatch(self):
        registry = self.registry([self.first, self.second])
        registry[0]["hidden"] = True
        self.assertIn("agent: hidden differs", qualify.compare_agents(self.expected, registry))

    def test_declarations_reject_invalid_frontmatter(self):
        cases = ("", "no frontmatter\n", "---\nmode: primary\n",
                 "---\nmode: primary\nhidden: perhaps\npermissions:\n---\n",
                 "---\nmode: primary\npermissions:\n  wrong\n---\n",
                 "---\nmode: invalid\npermissions:\n---\n",
                 "---\nmode: primary\n---\n",
                 "---\nmode: primary\npermissions:\n  - not-json\n---\n")
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            with self.assertRaises(ValueError):
                qualify.declarations(root)
            for content in cases:
                with self.subTest(content=content):
                    (root / "agent.md").write_text(content)
                    with self.assertRaises(ValueError):
                        qualify.declarations(root)

    def test_extra_host_agent_allowed(self):
        registry = self.registry([self.first, self.second]) + [{"id": "host-default"}]
        self.assertEqual([], qualify.compare_agents(self.expected, registry))

    def test_exit_codes(self):
        report = {"obligations": {"permissions": {"status": "pass"}, "session_prepare": {"status": "not_run"}}}
        self.assertEqual(0, qualify.exit_code(report, ["permissions"]))
        self.assertEqual(1, qualify.exit_code(report, ["permissions", "session_prepare"]))
        report["environment_refusal"] = "bwrap unavailable"
        self.assertEqual(2, qualify.exit_code(report, ["permissions"]))

    def stage_report(self, failure):
        with tempfile.TemporaryDirectory() as directory:
            cli = Path(directory)
            binary = cli / "node_modules/@opencode/cli/bin/opencode.exe"
            binary.parent.mkdir(parents=True)
            binary.write_bytes(b"host")
            def stage(argv, **kwargs):
                if argv[0] == "go":
                    return SimpleNamespace(returncode=0, stdout="", stderr="")
                if "abort" in argv:
                    if failure == "timeout":
                        raise subprocess.TimeoutExpired(argv, 170)
                    if failure == "missing":
                        return SimpleNamespace(returncode=0, stdout="", stderr="missing result")
                    if failure == "unexpected":
                        return SimpleNamespace(returncode=0, stdout='diagnostic output\n{"abort": {"status": "pass"}}\n',
                                               stderr="")
                    if failure == "nonzero-result":
                        return SimpleNamespace(returncode=1, stdout='{"abort": {"status": "pass", "shim_pid": 7}}\n',
                                               stderr="cleanup failed after result")
                    return SimpleNamespace(returncode=1, stdout="", stderr="Traceback: abort crashed")
                scenario = argv[-1]
                key = {"oversize": "oversize", "release-switch": "release_switch",
                       "permissions": "permissions_effective"}[scenario]
                return SimpleNamespace(returncode=0, stdout=json.dumps({key: {"status": "pass"}}), stderr="")
            identity = SimpleNamespace(returncode=0, stdout="opencode v1.0", stderr="")
            output = io.StringIO()
            with patch.object(sys, "argv", ["qualify", "--opencode-dir", str(cli), "--only",
                                            "abort_oversize,release_switch,permissions"]), \
                 patch.object(qualify, "run_sandbox", return_value=identity), \
                 patch.object(qualify, "sandbox_base", return_value=["sandbox"]), \
                 patch.object(qualify, "pin_version", return_value="1.0"), \
                 patch.object(qualify, "native_integrity", return_value={}), \
                 patch.object(qualify, "registry_probe", return_value="[]"), \
                 patch.object(qualify, "compare_agents", return_value=[]), \
                 patch.object(qualify.subprocess, "run", side_effect=stage), \
                 patch("sys.stdout", output):
                self.assertEqual(1, qualify.main())
            obligations = json.loads(output.getvalue())["obligations"]
            self.assertEqual("fail", obligations["abort_oversize"]["status"])
            self.assertEqual({"status": "pass"}, obligations["abort_oversize"]["oversize"])
            self.assertEqual({"status": "pass"}, obligations["release_switch"])
            self.assertEqual({"status": "pass"}, obligations["permissions"]["effective"])
            self.assertEqual("pass", obligations["permissions"]["status"])
            return obligations["abort_oversize"]["abort"]

    def test_crashed_stage_fails_only_its_obligation(self):
        self.assertEqual({"status": "fail", "reason": "stage printed no result",
                          "stage": {"exit": 1, "stderr": "Traceback: abort crashed", "unexpected_stdout": []}},
                         self.stage_report("crash"))

    def test_timed_out_stage_fails_only_its_obligation(self):
        self.assertEqual({"status": "fail", "reason": "stage timed out after 170 seconds"},
                         self.stage_report("timeout"))

    def test_missing_result_fails_only_its_obligation(self):
        self.assertEqual({"status": "fail", "reason": "stage printed no result",
                          "stage": {"exit": 0, "stderr": "missing result", "unexpected_stdout": []}},
                         self.stage_report("missing"))

    def test_unexpected_stdout_fails_and_is_reported(self):
        self.assertEqual({"status": "fail",
                          "stage": {"exit": 0, "stderr": "", "unexpected_stdout": ["diagnostic output"]}},
                         self.stage_report("unexpected"))

    def test_nonzero_exit_after_result_fails_and_keeps_detail(self):
        self.assertEqual({"status": "fail", "shim_pid": 7,
                          "stage": {"exit": 1, "stderr": "cleanup failed after result", "unexpected_stdout": []}},
                         self.stage_report("nonzero-result"))

    def test_release_switch_default_and_legacy_selection(self):
        self.assertIn("release_switch", qualify.OBLIGATIONS)
        self.assertNotIn("release_switch_legacy", qualify.OBLIGATIONS)
        self.assertEqual("release-switch", qualify.release_switch_scenario("stable"))
        self.assertEqual("release-switch-legacy", qualify.release_switch_scenario("legacy"))

    def test_release_pair_requires_post_switch_call_from_marked_adapter(self):
        adapter = [{"release": "old", "pid": 101}]
        call = {"release": "old", "ppid": 101, "argv": ["project-resolve"]}
        self.assertTrue(inner.release_pair_passed(adapter, [], [call], "old"))
        self.assertFalse(inner.release_pair_passed(adapter, [call], [], "old"))
        self.assertFalse(inner.release_pair_passed(adapter, [call], [call], "old"))
        self.assertFalse(inner.release_pair_passed(adapter, [], [{**call, "ppid": 102}], "old"))
        self.assertFalse(inner.release_pair_passed(adapter, [], [{**call, "release": "new"}], "old"))
        self.assertTrue(inner.release_pair_passed(adapter, [], [{**call, "release": "new"}], "old", "new"))
        self.assertFalse(inner.release_pair_passed(adapter, [], [{**call, "argv": ["invoke"]}], "old"))

    def test_standalone_barrier_requires_tool_turn(self):
        marker = "QUALIFICATION_STANDALONE"
        self.assertTrue(inner.standalone_tool_turn(marker, ["concord_product_view"], False))
        self.assertFalse(inner.standalone_tool_turn(marker, [], False))
        self.assertFalse(inner.standalone_tool_turn(marker, ["concord_product_view"], True))
        self.assertFalse(inner.standalone_tool_turn("other", ["concord_product_view"], False))

    def test_later_location_requires_a_request_with_tools(self):
        requests = [{"later_location": False, "tools": ["concord_product_view"]},
                    {"later_location": True, "tools": []},
                    {"later_location": True, "tools": ["other"]}]
        self.assertEqual([requests[2]], inner.later_location_turns(requests))

    def test_sandbox_environment_is_isolated(self):
        poisoned = {"OPENCODE_CONFIG": "/outside/config", "ANTHROPIC_API_KEY": "poisoned-key",
                    "XDG_CONFIG_HOME": "/outside/xdg", "PATH": "/outside/bin"}
        with patch.dict(os.environ, poisoned), patch.object(qualify.shutil, "which", return_value="/custom/bin/bwrap"), \
                patch.object(qualify.subprocess, "run") as runner:
            qualify.run_sandbox(Path("/project"), Path("/cli"), ["/usr/bin/env"])
        argv = runner.call_args.args[0]
        self.assertIn("--clearenv", argv)
        sandbox_env = {argv[i + 1]: argv[i + 2] for i, item in enumerate(argv) if item == "--setenv"}
        home = str(Path.home())
        self.assertEqual({"HOME": home, "PATH": "/tmp/oc/node_modules/.bin:/usr/bin:/bin",
                          "LANG": "C.UTF-8", "LC_ALL": "C.UTF-8",
                          "OPENCODE_DISABLE_MODELS_FETCH": "true",
                          "XDG_CONFIG_HOME": home + "/.config", "XDG_DATA_HOME": home + "/.local/share",
                          "XDG_CACHE_HOME": home + "/.cache", "XDG_STATE_HOME": home + "/.local/state"}, sandbox_env)
        self.assertEqual({}, runner.call_args.kwargs.get("env"))
        for key, value in poisoned.items():
            self.assertNotIn(value, argv)

    def test_sandbox_uses_resolved_bwrap_with_empty_environment(self):
        with patch.object(qualify.shutil, "which", return_value="/custom/bin/bwrap"), \
                patch.object(qualify.subprocess, "run") as runner:
            qualify.run_sandbox(Path("/project"), Path("/cli"), ["/usr/bin/true"])
        self.assertEqual("/custom/bin/bwrap", runner.call_args.args[0][0])
        self.assertEqual({}, runner.call_args.kwargs["env"])

    def test_pin_parsing(self):
        document = {"packages": [{"name": "bun-types", "version": "1.4.0"},
                                 {"name": "@opencode/plugin", "version": "2.3.2"}]}
        self.assertEqual("2.3.2", qualify.pin_version(document))
        with self.assertRaises(ValueError):
            qualify.pin_version({"packages": []})
        with self.assertRaises(ValueError):
            qualify.pin_version({"packages": document["packages"] * 2})

    def test_bun_lock_trailing_commas_and_strings(self):
        lock = '{"packages":{"native":["x", {"example":"comma, }"}, "sha512-test",],},}'
        self.assertEqual("sha512-test", qualify.bun_lock_json(lock)["packages"]["native"][-1])

    def test_stored_tool_envelope(self):
        envelope = {"schema_version": "1.0", "manifest_digest": "sha256:example", "origin": "adapter",
                    "tool": "concord_product_view", "operation": "resolve", "outcome": "error",
                    "next_cursor": None, "omissions": [], "warnings": [],
                    "error": {"kind": "transport_failure", "retry_safe": True,
                              "recovery_action": {"kind": "contact_operator"}, "effect_state": "none"}}
        state = {"status": "completed", "content": [{"type": "text", "text": json.dumps(envelope)}]}
        messages = [{"content": [{"type": "tool", "name": "concord_product_view", "state": state}]}]
        self.assertEqual("pass", inner.inspect_envelope(messages)["status"])
        state["output"] = "duplicate"
        with self.assertRaises(ValueError):
            inner.inspect_envelope(messages)

    def test_public_message_pages_include_all_types(self):
        pages = [
            {"data": [{"type": "assistant", "content": [{"type": "text", "text": "first"}]}],
             "cursor": {"next": "next+/=", "previous": None}},
            {"data": [{"type": "idle", "outcome": "succeeded"}],
             "cursor": {"next": None, "previous": "back"}},
        ]
        urls = []

        def open_page(request, timeout):
            urls.append(request.full_url)
            self.assertEqual("Basic token", request.get_header("Authorization"))
            return io.BytesIO(json.dumps(pages[len(urls) - 1]).encode())

        with patch.object(inner.urllib.request, "urlopen", side_effect=open_page):
            messages = inner.load_messages("http://host", "token", "ses_one")
        self.assertEqual(["assistant", "idle"], [kind for _, kind, _ in messages])
        self.assertEqual("first", messages[0][2]["content"][0]["text"])
        self.assertIn("cursor=next%2B%2F%3D", urls[1])

    def test_standalone_reader_starts_isolated_authenticated_server(self):
        from unittest.mock import Mock
        process = Mock()
        process.stdout = io.StringIO('{"url":"http://reader"}\n')
        env = {"HOME": "/isolated", "OPENCODE_DB": "/isolated/session.db"}
        with patch.object(inner.subprocess, "Popen", return_value=process) as start:
            daemon, url, token = inner.start_reader(env)
        self.assertIs(process, daemon)
        self.assertEqual("http://reader", url)
        self.assertEqual("b3BlbmNvZGU6cXVhbGlmaWNhdGlvbi1vbmx5", token)
        self.assertEqual("/isolated/session.db", start.call_args.kwargs["env"]["OPENCODE_DB"])
        self.assertEqual("qualification-only", start.call_args.kwargs["env"]["OPENCODE_PASSWORD"])
        self.assertNotIn("OPENCODE_PASSWORD", env)
        self.assertEqual(["/tmp/oc/node_modules/.bin/opencode", "serve", "--stdio", "--port", "0"],
                         start.call_args.args[0])

    def test_empty_terminal_page_returns_no_messages(self):
        page = {"data": [], "cursor": {"next": None, "previous": None}}
        with patch.object(inner.urllib.request, "urlopen",
                          return_value=io.BytesIO(json.dumps(page).encode())):
            self.assertEqual([], inner.load_messages("http://host", "token", "ses_one"))

    def test_standalone_reader_reports_startup_error(self):
        from unittest.mock import Mock
        process = Mock()
        process.stdout = io.StringIO("")
        process.communicate.return_value = ("", "reader could not start")
        with patch.object(inner.subprocess, "Popen", return_value=process):
            with self.assertRaisesRegex(ValueError, "standalone reader server failed to start:.*reader could not start"):
                inner.start_reader({"OPENCODE_DB": "/isolated/session.db"})
        process.terminate.assert_called_once()

    def test_public_message_pages_reject_repeated_cursor(self):
        page = {"data": [], "cursor": {"next": "repeat", "previous": None}}
        with patch.object(inner.urllib.request, "urlopen",
                          side_effect=lambda *args, **kwargs: io.BytesIO(json.dumps(page).encode())):
            with self.assertRaisesRegex(ValueError, "repeated message cursor"):
                inner.load_messages("http://host", "token", "ses_one")

    def test_session_prepare_rejects_skipped_go_test(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            agents = root / ".opencode/agents"
            agents.mkdir(parents=True)
            (agents / "Concord.md").write_text("---\nmode: primary\n---\n")
            skipped = SimpleNamespace(returncode=0, stdout="--- SKIP: TestHostRegistryQualification\nPASS\nok\tpackage\n", stderr="")
            with patch.object(qualify, "registry_probe", return_value="[]"), patch.object(qualify.subprocess, "run", return_value=skipped):
                result = qualify.qualify_session_prepare(root, root, root)
            self.assertEqual("fail", result["status"])
            passed = SimpleNamespace(returncode=0, stdout="--- PASS: TestHostRegistryQualification (0.01s)\nPASS\n", stderr="")
            with patch.object(qualify, "registry_probe", return_value="[]"), patch.object(qualify.subprocess, "run", return_value=passed) as runner:
                result = qualify.qualify_session_prepare(root, root, root)
            self.assertEqual("pass", result["status"])
            self.assertIn("-v", runner.call_args.args[0])
            passed.stdout += "    --- SKIP: TestHostRegistryQualification/missing.json (0.00s)\n"
            with patch.object(qualify, "registry_probe", return_value="[]"), patch.object(qualify.subprocess, "run", return_value=passed):
                result = qualify.qualify_session_prepare(root, root, root)
            self.assertEqual("fail", result["status"])

    def test_background_requires_child_idle_and_matching_report(self):
        def task(agent, child):
            return {"type": "tool", "name": "subagent", "state": {"status": "completed", "input": {"agent": agent},
                    "metadata": {"status": "running", "sessionID": child}}}
        messages = [("ses_parent", "assistant", {"content": [task("concord-implement", "ses_child")]}),
                    ("ses_child", "assistant", {"content": [task("concord-implement", "ses_nested")]}),
                    ("ses_nested", "assistant", {"content": [task("concord-explore", "ses_utility")]}),
                    ("ses_utility", "assistant", {"content": []}),
                    ("ses_child", "idle", {}),
                    ("ses_parent", "synthetic", {"text": '<background-result kind="subagent" sessionID="ses_child" state="completed">done</background-result>'})]
        proof = inner.inspect_background(messages, "ses_parent")
        self.assertEqual("pass", proof["status"])
        self.assertEqual(("ses_child", "ses_nested", "ses_utility"),
                         (proof["child_session_id"], proof["nested_session_id"], proof["utility_session_id"]))
        self.assertIsNone(inner.inspect_background(messages[:2] + messages[3:], "ses_parent"))
        self.assertIsNone(inner.inspect_background(messages[:3] + messages[4:], "ses_parent"))
        self.assertIsNone(inner.inspect_background(messages[:4] + messages[5:], "ses_parent"))
        for index in (0, 1, 2):
            state = messages[index][2]["content"][0]["state"]
            state["metadata"]["status"] = "completed"
            self.assertIsNone(inner.inspect_background(messages, "ses_parent"))
            state["metadata"]["status"] = "running"
            state["metadata"]["sessionID"] = "invalid"
            self.assertIsNone(inner.inspect_background(messages, "ses_parent"))
            state["metadata"]["sessionID"] = ("ses_child", "ses_nested", "ses_utility")[index]
            content = messages[index][2]["content"]
            content.append(task("concord-implement", "ses_extra"))
            self.assertIsNone(inner.inspect_background(messages, "ses_parent"))
            content.pop()
        self.assertEqual("pass", inner.inspect_background(messages, "ses_parent")["status"])
        self.assertIsNone(inner.inspect_background(messages[:-1], "ses_parent"))
        messages[-1] = ("ses_parent", "user", {"text": '<background-result kind="subagent" sessionID="ses_child" state="running">Background work still running:</background-result>'})
        self.assertIsNone(inner.inspect_background(messages, "ses_parent"))
        messages[-1] = ("ses_parent", "user", {"text": '<background-result kind="subagent" sessionID="ses_other" state="completed">done</background-result>'})
        self.assertIsNone(inner.inspect_background(messages, "ses_parent"))

    def abort_proof(self, **error):
        return {"status": "pass", "origin": "adapter", "outcome": "error",
                "error": {"kind": "cancelled", "retry_safe": True,
                          "recovery_action": {"kind": "retry_same_request"}, "effect_state": "none",
                          "adapter_reason": "cancelled_no_effect", **error}}

    def test_abort_accepts_cancelled_read(self):
        self.assertTrue(inner.abort_passed(self.abort_proof(), alive=False))

    def test_abort_rejects_unlawful_outcomes(self):
        self.assertFalse(inner.abort_passed(self.abort_proof(), alive=True))
        self.assertFalse(inner.abort_passed(self.abort_proof(effect_state="possible"), alive=False))
        self.assertFalse(inner.abort_passed(self.abort_proof(retry_safe=False), alive=False))
        self.assertFalse(inner.abort_passed(self.abort_proof(kind="operation_conflict", adapter_reason="unknown_effect"), alive=False))
        self.assertFalse(inner.abort_passed(self.abort_proof(kind="transport_failure", adapter_reason="io_failure"), alive=False))
        self.assertFalse(inner.abort_passed(self.abort_proof(recovery_action={"kind": "contact_operator"}), alive=False))
        self.assertFalse(inner.abort_passed(self.abort_proof(adapter_reason="spawn_failure"), alive=False))
        self.assertFalse(inner.abort_passed({**self.abort_proof(), "outcome": "ok"}, alive=False))
        self.assertFalse(inner.abort_passed({**self.abort_proof(), "status": "fail"}, alive=False))


STUB_CORE = """#!/usr/bin/env python3
import json
import sys

data = sys.stdin.buffer.read()
argv = sys.argv[1:]
if argv == ["invoke"]:
    print(json.dumps({"schema_version": "1.0", "manifest_digest": "sha256:stub", "origin": "core",
                      "tool": "concord_product_view", "operation": "resolve", "outcome": "error",
                      "next_cursor": None, "omissions": [], "warnings": [],
                      "error": {"kind": "stale_context", "retry_safe": True,
                                "recovery_action": {"kind": "refresh_context"},
                                "effect_state": "none", "message": "scope version is stale"}}))
else:
    print(json.dumps({"argv": argv, "stdin": data.decode()}))
"""


class CoreShimTests(unittest.TestCase):
    def setUp(self):
        import subprocess
        self.subprocess = subprocess
        self.directory = tempfile.TemporaryDirectory()
        self.addCleanup(self.directory.cleanup)
        root = Path(self.directory.name)
        self.shim_dir = root / "shim"
        self.shim_dir.mkdir()
        self.shim = root / "release/bin/concord"
        self.shim.parent.mkdir(parents=True)
        shutil.copy(Path(__file__).parent / "testdata/qualify-opencode-host/core-shim.py", self.shim)
        self.real = self.shim.with_name("concord-real")
        self.real.write_text(STUB_CORE)
        self.real.chmod(0o755)
        self.mode = self.shim_dir / "mode"
        self.mode.write_text("record")
        self.env = dict(os.environ, QUALIFICATION_SHIM_DIR=str(self.shim_dir))

    def run_shim(self, *argv, stdin="{}"):
        return self.subprocess.run([sys.executable, str(self.shim), *argv], input=stdin,
                                   capture_output=True, text=True, timeout=20, env=self.env, check=False)

    def test_record_mode_execs_the_real_core(self):
        result = self.run_shim("project-resolve", stdin="payload")
        self.assertEqual(0, result.returncode, result.stderr)
        self.assertEqual({"argv": ["project-resolve"], "stdin": "payload"}, json.loads(result.stdout))

    def test_sleep_mode_publishes_pid_before_sleeping(self):
        (self.shim_dir / "sleeping").unlink(missing_ok=True)
        self.mode.write_text("sleep")
        process = self.subprocess.Popen([sys.executable, str(self.shim), "project-resolve"], stdin=subprocess.PIPE,
                                        stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, env=self.env)
        try:
            process.stdin.write("{}")
            process.stdin.close()
            deadline = time.monotonic() + 10
            while not (self.shim_dir / "sleeping").exists() and time.monotonic() < deadline:
                time.sleep(0.02)
            sleeping = self.shim_dir / "sleeping"
            self.assertTrue(sleeping.exists(), "shim never announced its sleep")
            self.assertEqual(process.pid, int(sleeping.read_text()))
            self.assertIsNone(process.poll(), "shim exited before the interrupt could land")
        finally:
            process.kill()
            process.wait(timeout=10)

    def test_oversize_mode_fabricates_context_and_inflates_one_read(self):
        self.mode.write_text("oversize")
        resolved = self.run_shim("project-resolve")
        self.assertEqual(0, resolved.returncode, resolved.stderr)
        context = json.loads(resolved.stdout)
        self.assertEqual({"project_id", "product_ids", "scope_version", "main_worktree"}, set(context))
        self.assertEqual(["qualification"], context["product_ids"])
        inflated = self.run_shim("invoke", stdin='{"call_envelope": {}}')
        self.assertEqual(0, inflated.returncode, inflated.stderr)
        envelope = json.loads(inflated.stdout)
        self.assertEqual("core", envelope["origin"])
        self.assertEqual("error", envelope["outcome"])
        self.assertEqual(52000, len(envelope["error"]["details"]["qualification"]))
        oversized = len(inflated.stdout.encode())
        self.assertGreater(oversized, 51200)
        self.assertEqual(str(oversized), (self.shim_dir / "oversize-bytes").read_text())
        captured = json.loads((self.shim_dir / "real-response").read_text())
        self.assertEqual("stale_context", captured["error"]["kind"])
        self.assertNotIn("details", captured["error"])


if __name__ == "__main__":
    unittest.main()
