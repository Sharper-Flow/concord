#!/usr/bin/env python3
"""Exercise the verification wrapper in an isolated fake command environment."""

import json
import importlib.util
import os
from pathlib import Path
import re
import resource
import shlex
import shutil
import signal
import subprocess
import sys
import tempfile
import unittest

import yaml


_plan_spec = importlib.util.spec_from_file_location("local_test_plan", Path(__file__).with_name("local-test-plan.py"))
PLANNER = importlib.util.module_from_spec(_plan_spec)
_plan_spec.loader.exec_module(PLANNER)
_shard_spec = importlib.util.spec_from_file_location("go_test_shard", Path(__file__).with_name("go-test-shard.py"))
SHARDER = importlib.util.module_from_spec(_shard_spec)
_shard_spec.loader.exec_module(SHARDER)
_read_spec = importlib.util.spec_from_file_location("read_local_go_results", Path(__file__).with_name("read-local-go-results.py"))
GO_READER = importlib.util.module_from_spec(_read_spec)
_read_spec.loader.exec_module(GO_READER)


# The deployed oc-test-gate accepts these admission classes and exits 2 on any
# other first argument. The fake gate below reproduces that contract, so a tier
# name passed where an admission class belongs fails here instead of on a
# developer machine.
GATE_ADMISSION_CLASSES = ("targeted", "smoke", "full")

FAKE_GATE = f"""#!/bin/bash
if [[ -n "${{GATE_FRAME_RECORD:-}}" ]]; then
  {sys.executable} -c 'import json, os; open(os.environ["GATE_FRAME_RECORD"], "w").write(json.dumps({{k: v for k, v in os.environ.items() if k.startswith("OC_TEST_GATE_RERUN_ARG")}}))'
fi
for name in ${{!OC_TEST_GATE_RERUN_ARG@}}; do unset "$name"; done
case "$1" in
  {'|'.join(GATE_ADMISSION_CLASSES)})
    printf '%s' "$1" >"$GATE_CLASS_RECORD"
    ;;
  *)
    echo "unknown tier: $1" >&2
    exit 2
    ;;
esac
while [[ "$1" != -- ]]; do shift; done
shift
[[ "${{REFUSE_GATE:-}}" != 1 ]] || exit 75
export FAKE_ADMITTED=1
exec "$@"
"""

FAKE_COMMAND = f"""#!{sys.executable}
import json
import os
from pathlib import Path
import resource
import sys

name = Path(sys.argv[0]).name
files = (sys.stdin.buffer.read().decode().split("\\0")[:-1]
         if name in ("lefthook", "go") and "--files-from-stdin" in sys.argv else None)
if name == "python3" and len(sys.argv) > 1 and (
        sys.argv[1].endswith("/scripts/local-test-plan.py")
        or sys.argv[1].endswith("/scripts/go-test-shard.py")
        or sys.argv[1] == "scripts/go-test-shard.py"):
    os.execv(sys.executable, [sys.executable, *sys.argv[1:]])
with open(os.environ["COMMAND_RECORD"], "a") as record:
    record.write(json.dumps({{
        "command": name,
        "args": sys.argv[1:],
        "cwd": os.getcwd(),
        "selected_product": os.environ.get("CONCORD_SELECTED_PRODUCT_ID"),
        "require_bun": os.environ.get("CONCORD_REQUIRE_BUN"),
        "conformance_long": os.environ.get("CONCORD_CONFORMANCE_LONG"),
        "rerun_frame": {{k: v for k, v in os.environ.items() if k.startswith("OC_TEST_GATE_RERUN_ARG")}},
        "fsize": resource.getrlimit(resource.RLIMIT_FSIZE),
        "files": files,
        "admitted": os.environ.get("FAKE_ADMITTED"),
    }}) + "\\n")
if os.environ.get("FAIL_COMMAND") == name:
    sys.exit(7)
if name == "go" and sys.argv[1:2] == ["list"]:
    print(os.environ["GO_LIST_OUTPUT"])
elif name == "go" and sys.argv[1:4] == ["test", "-list", "."]:
    print(os.environ["GO_TEST_LIST_OUTPUT"])
"""

REPOSITORY = Path(__file__).resolve().parents[1]
MODULE = "github.com/sharper-flow/concord"
# What the fake `go list ./...` reports: three packages CI tests in shard
# jobs, and two it tests in one run.
GO_LIST_OUTPUT = "\n".join(f"{MODULE}/{package}" for package in (
    "cmd/concord", "internal/agent", "internal/store", "internal/support", "scripts/support",
))
# What the fake `go test -list .` reports for the store package: seven
# top-level names, so every shard 1..7 of the synthetic inventory is non-empty.
GO_TEST_LIST_OUTPUT = "\n".join(
    f"TestStoreShard{letter}" for letter in "ABCDEFG"
)
# The wrapper keeps a stricter limit inherited from whatever runs this suite.
_INHERITED_HARD = resource.getrlimit(resource.RLIMIT_FSIZE)[1]
DEFAULT_FILE_LIMIT = [1024 * 1024 * 1024 if _INHERITED_HARD == resource.RLIM_INFINITY
                      else min(1024 * 1024 * 1024, _INHERITED_HARD)] * 2
# Writes 3 MiB, then exits 0: past a 1 MiB limit, yet bounded if no limit holds.
RUNAWAY_WRITER = ["/bin/bash", "-c", 'for _ in $(seq 3072); do printf "%1024s" ""; done >"$SCRATCH/runaway"']
UNSHARDED_PACKAGES = [f"{MODULE}/internal/support", f"{MODULE}/scripts/support"]
CI_UNSHARDED_STEP = "Test every package without its own shard job"


def workflow_step_run(workflow: str, step_name: str) -> str:
    """The single-line `run:` of the workflow step with this exact `name:`."""
    lines = workflow.splitlines()
    starts = [index for index, line in enumerate(lines)
              if re.fullmatch(r"\s*- name: " + re.escape(step_name), line)]
    if len(starts) != 1:
        raise AssertionError(f"expected one step named {step_name!r}, found {len(starts)}")
    start = starts[0]
    step_indent = len(lines[start]) - len(lines[start].lstrip())
    for line in lines[start + 1:]:
        indent = len(line) - len(line.lstrip())
        if line.strip() and indent <= step_indent:
            break
        if indent == step_indent + 2 and line.lstrip().startswith("run:"):
            command = line.split("run:", 1)[1].strip()
            tokens = shlex.split(command)
            # The native-results producer owns reporting, not the workload.
            # Accept only its declared CLI, not arbitrary wrapper stripping.
            if tokens[:3] == ["python3", "scripts/go-test-results.py", "--output-dir"]:
                if len(tokens) < 7 or tokens[4:7] != ["--", "go", "test"]:
                    raise AssertionError(f"unexpected results wrapper: {command}")
                return command.split(" -- ", 1)[1]
            return command
    raise AssertionError(f"step {step_name!r} has no run")


def smoke_go_command(wrapper: str) -> str:
    """The Go line of the smoke tier's script in bin/oc-test."""
    block = re.search(r"^  smoke\)\n(.*?)^    ;;$", wrapper, re.MULTILINE | re.DOTALL)
    if block is None:
        raise AssertionError("bin/oc-test has no smoke tier")
    commands = [line.strip() for line in block.group(1).splitlines() if line.strip().startswith("go ")]
    if len(commands) != 1:
        raise AssertionError(f"expected one Go command in the smoke tier, found {commands}")
    return commands[0]


class PhaseReportingTest(unittest.TestCase):
    def run_conformance(self, failure, with_gate=True):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "bin").mkdir()
            shutil.copyfile(REPOSITORY / "bin/oc-test", root / "bin/oc-test")
            for name in ("go",):
                command = root / "bin" / name
                command.write_text('#!/bin/bash\nif [[ "${FAIL_STAGE:-}" == "$1" ]]; then exit 7; fi\nexit 0\n')
                command.chmod(0o700)
            record = root / "gate-class"
            if with_gate:
                gate = root / "bin/oc-test-gate"
                gate.write_text(FAKE_GATE)
                gate.chmod(0o700)
            path = str(root / "bin") + os.pathsep + (os.environ["PATH"] if with_gate else "/usr/bin:/bin")
            env = dict(os.environ, PATH=path, FAIL_STAGE=failure, GATE_CLASS_RECORD=str(record))
            result = subprocess.run(["bash", str(root / "bin/oc-test"), "conformance"], env=env, text=True, capture_output=True, check=False)
            result.gate_class = record.read_text() if record.exists() else ""
            return result

    def test_success_reports_conformance_command(self):
        result = self.run_conformance("")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("START conformance", result.stdout)
        self.assertIn("PASS conformance", result.stdout)

    def test_failure_preserves_exit_code_and_stops(self):
        result = self.run_conformance("test")
        self.assertEqual(result.returncode, 7)
        self.assertIn("FAIL conformance", result.stderr)
        self.assertNotIn("PASS conformance", result.stdout)

    def test_gate_receives_a_supported_admission_class(self):
        result = self.run_conformance("")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn(result.gate_class, GATE_ADMISSION_CLASSES)
        self.assertNotIn("unknown tier", result.stderr)

    def test_missing_gate_refuses_heavy_work(self):
        result = self.run_conformance("", with_gate=False)
        self.assertEqual(result.returncode, 69, result.stderr)
        self.assertIn("refusing an unthrottled heavy workload", result.stderr)
        self.assertNotIn("PASS conformance", result.stdout)


class TierRoutingTest(unittest.TestCase):
    def run_wrapper(self, *args, failure="", with_gate=True, commands=("go", "bun", "python3", "probe", "lefthook"),
                    env_extra=None, preexec_fn=None):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "bin").mkdir()
            (root / "scripts").mkdir()
            shutil.copyfile(REPOSITORY / "bin/oc-test", root / "bin/oc-test")
            shutil.copyfile(REPOSITORY / "scripts/local-test-plan.py", root / "scripts/local-test-plan.py")
            shutil.copyfile(REPOSITORY / "scripts/go-test-shard.py", root / "scripts/go-test-shard.py")
            for name in commands:
                command = root / "bin" / name
                command.write_text(FAKE_COMMAND)
                command.chmod(0o700)
            gate_record = root / "gate-class"
            frame_record = root / "gate-frame"
            command_record = root / "commands.jsonl"
            if with_gate:
                gate = root / "bin/oc-test-gate"
                gate.write_text(FAKE_GATE)
                gate.chmod(0o700)
            env = dict(os.environ,
                       PATH=str(root / "bin") + os.pathsep + "/usr/bin:/bin",
                       FAIL_COMMAND=failure,
                       GATE_CLASS_RECORD=str(gate_record),
                       GATE_FRAME_RECORD=str(frame_record),
                       COMMAND_RECORD=str(command_record),
                       GO_LIST_OUTPUT=GO_LIST_OUTPUT,
                       GO_TEST_LIST_OUTPUT=GO_TEST_LIST_OUTPUT,
                       CONCORD_SELECTED_PRODUCT_ID="poison-product")
            for key in ("CONCORD_REQUIRE_BUN", "CONCORD_CONFORMANCE_LONG", "OC_TEST_MAX_FILE_MIB"):
                env.pop(key, None)
            env.update(env_extra or {}, SCRATCH=str(root))
            result = subprocess.run(["/bin/bash", str(root / "bin/oc-test"), *args],
                                    cwd=root / "bin", env=env, text=True,
                                    capture_output=True, check=False, preexec_fn=preexec_fn)
            result.gate_class = gate_record.read_text() if gate_record.exists() else ""
            result.gate_frame = json.loads(frame_record.read_text()) if frame_record.exists() else None
            result.calls = [json.loads(line) for line in command_record.read_text().splitlines()] if command_record.exists() else []
            result.repo_root = str(root)
            runaway = root / "runaway"
            result.runaway_size = runaway.stat().st_size if runaway.exists() else None
            return result

    def test_smoke_runs_go_adapter_and_json_under_smoke_admission(self):
        result = self.run_wrapper("smoke")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.gate_class, "smoke")
        self.assertEqual([(call["command"], call["args"]) for call in result.calls], [
            ("go", ["list", "./..."]),
            ("go", ["test", "-timeout=15m", *UNSHARDED_PACKAGES]),
            ("bun", ["test", "adapter/opencode/"]),
            ("python3", ["scripts/check-json.py", "--adapter-tests-external"]),
        ])
        self.assertTrue(all(call["cwd"] == result.repo_root for call in result.calls))
        self.assertIn("START smoke", result.stdout)
        self.assertIn("WAIT admission: smoke (smoke admission lane)", result.stdout)
        self.assertIn("PASS smoke", result.stdout)

    def test_smoke_go_step_is_the_ci_step_for_unsharded_packages(self):
        # CI owns which packages run as shard jobs. Smoke runs CI's own
        # command for the rest, so a package CI moves into shards leaves
        # smoke in the same change, and smoke cannot time out on it.
        workflow = (REPOSITORY / ".github/workflows/ci.yml").read_text()
        wrapper = (REPOSITORY / "bin/oc-test").read_text()
        self.assertEqual(smoke_go_command(wrapper), workflow_step_run(workflow, CI_UNSHARDED_STEP))

    def test_store_shard_docs_name_the_ci_shards(self):
        # CI owns which packages run as shard jobs and the shard count. The
        # wrapper header, TESTING.md, and the tooling declaration name
        # the store-shard route with CI's current count, so a count change in
        # ci.yml fails here until every surface moves with it.
        workflow = (REPOSITORY / ".github/workflows/ci.yml").read_text()
        counts = {}
        for package, _, count in re.findall(r"go-test-shard\.py \./(\S+) (\d+) (\d+)\)", workflow):
            counts.setdefault(package, set()).add(count)
        self.assertIn("internal/store", counts)
        store_count = counts["internal/store"].pop()
        example = f"bin/oc-test store-shard 1 {store_count}"
        prose = {
            "bin/oc-test": f"shard 1 of {store_count}:",
            "TESTING.md": f"store shard 1 of {store_count}:",
        }
        tools = json.loads((REPOSITORY / ".concord/tooling.v1.json").read_text())["tools"]
        declared = {tool["id"]: tool["invocation"] for tool in tools}
        self.assertEqual(declared.get("go-test-store"), example)
        for path, phrase in prose.items():
            with self.subTest(path=path):
                text = (REPOSITORY / path).read_text()
                for package in counts:
                    self.assertTrue(package in text, f"{path} does not name the sharded package {package}")
                self.assertTrue(example in text, f"{path} lacks the one-shard example {example}")
                self.assertEqual(set(re.findall(r"store-shard \d+ (\d+)", text)), {store_count},
                                 f"{path} names a shard count other than CI's {store_count}")
                self.assertTrue(phrase in text, f"{path} does not say {phrase}")

    def test_smoke_isolates_product_selection_for_adapter_and_json(self):
        result = self.run_wrapper("smoke")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual([call["selected_product"] for call in result.calls],
                         ["poison-product", "poison-product", None, None])
        self.assertEqual([call["require_bun"] for call in result.calls],
                         [None, None, None, "1"])

    def test_smoke_stops_at_each_failed_stage_and_preserves_exit_code(self):
        sequence = ["go", "go", "bun", "python3"]
        for name, ran in (("go", 2), ("bun", 3), ("python3", 4)):
            with self.subTest(command=name):
                result = self.run_wrapper("smoke", failure=name)
                self.assertEqual(result.returncode, 7, result.stderr)
                self.assertEqual([call["command"] for call in result.calls], sequence[:ran])
                self.assertIn("FAIL smoke (exit 7)", result.stderr)
                self.assertNotIn("PASS smoke", result.stdout)

    def test_smoke_without_gate_refuses_before_commands(self):
        result = self.run_wrapper("smoke", with_gate=False)
        self.assertEqual(result.returncode, 69, result.stderr)
        self.assertEqual(result.gate_class, "")
        self.assertEqual(result.calls, [])
        self.assertIn("refusing an unthrottled heavy workload", result.stderr)

    def test_broad_passes_command_arguments_without_shell_interpretation(self):
        args = ["test", "a file.go", "", "$(exit 99)", "--flag"]
        result = self.run_wrapper("broad", "--", "probe", *args)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.gate_class, "full")
        self.assertEqual(len(result.calls), 1)
        self.assertEqual(result.calls[0]["command"], "probe")
        self.assertEqual(result.calls[0]["args"], args)
        self.assertEqual(result.calls[0]["cwd"], result.repo_root)
        self.assertEqual(result.calls[0]["selected_product"], "poison-product")
        self.assertIn("PASS broad", result.stdout)
        self.assertIn("WAIT admission: broad (heavy admission lane)", result.stdout)

    def test_gate_receives_original_broad_argv_and_clears_inherited_frame(self):
        args = ["broad", "--", "probe", "a file.go", ""]
        result = self.run_wrapper(*args, env_extra={
            "OC_TEST_GATE_RERUN_ARGC": "99", "OC_TEST_GATE_RERUN_ARGV_99": "stale"})
        self.assertEqual(result.returncode, 0, result.stderr)
        expected = [str(Path(result.repo_root) / "bin/oc-test"), *args]
        self.assertEqual(result.gate_frame, {
            "OC_TEST_GATE_RERUN_ARGC": str(len(expected)),
            **{f"OC_TEST_GATE_RERUN_ARGV_{i}": value for i, value in enumerate(expected)},
        })
        self.assertEqual(result.gate_class, "full")
        self.assertEqual(result.calls[0]["args"], ["a file.go", ""])
        self.assertEqual(result.calls[0]["rerun_frame"], {})

    def test_gate_omits_invalid_frames_without_changing_workload(self):
        for word in ("line\nbreak", "carriage\rreturn"):
            with self.subTest(word=word):
                result = self.run_wrapper("broad", "--", "probe", word,
                                          env_extra={"OC_TEST_GATE_RERUN_ARGV_99": "stale"})
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(result.gate_frame, {})
                self.assertEqual(result.calls[0]["args"], [word])

    def test_gate_omits_frame_when_many_words_exceed_byte_total(self):
        # Each word adds at least 51 bytes to the frame's total, so these 4094
        # words exceed its 131072-byte limit.
        args = ["x"] * 4094
        result = self.run_wrapper("broad", "--", "probe", *args)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.gate_frame, {})
        self.assertEqual(result.calls[0]["args"], args)

    def test_gate_frame_respects_byte_limits_without_changing_workload(self):
        cases = {
            "word at limit": (["a" * 32768], True),
            "word above limit": (["a" * 32769], False),
            "multibyte word above limit": (["\u00e9" * 16385], False),
            "word above kernel string limit": (["a" * 131060], False),
            "frame above total limit": (["a" * 30000] * 5, False),
        }
        for label, (words, framed) in cases.items():
            with self.subTest(label):
                result = self.run_wrapper("broad", "--", "probe", *words,
                                          env_extra={"LC_ALL": "C.UTF-8"})
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(bool(result.gate_frame), framed)
                self.assertEqual(result.calls[0]["args"], words)

    def test_preflight_gate_omits_inherited_handoff(self):
        result = self.run_wrapper("preflight-gate", "--", "probe", env_extra={
            "OC_TEST_GATE_RERUN_ARGC": "1", "OC_TEST_GATE_RERUN_ARGV_0": "stale"})
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.gate_frame, {})
        self.assertEqual(result.gate_class, "smoke")
        self.assertEqual(result.calls[0]["files"], ["probe"])

    def test_targeted_preserves_failure(self):
        result = self.run_wrapper("targeted", "--", "python3", "scripts/test-probe.py", failure="python3")
        self.assertEqual(result.returncode, 7, result.stderr)
        self.assertIn("FAIL targeted (exit 7)", result.stderr)
        self.assertNotIn("PASS targeted", result.stdout)

    def test_targeted_without_gate_passes_through(self):
        result = self.run_wrapper("targeted", "--", "go", "test", "-run=^TestOne$", "./internal/store", with_gate=False)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.calls[0]["args"], ["test", "-run=^TestOne$", "./internal/store"])
        self.assertEqual(result.gate_class, "")
        self.assertIn("oc-test-gate not found", result.stderr)

    def test_targeted_shapes_preserve_native_arguments(self):
        for command in (
            ["go", "test", "-timeout=2m", "-run", "^(TestOne|TestNew)$", "./internal/store", "-race"],
            ["env", "-u", "CONCORD_SELECTED_PRODUCT_ID", "bun", "test", "adapter/opencode/worker.test.ts"],
            ["env", "GOMAXPROCS=2", "go", "test", "./internal/agent", "-run=^TestOne$"],
            ["python3", "scripts/test-oc-test.py"],
            ["python3", "scripts/check-doc-links.py"],
        ):
            with self.subTest(command=command):
                result = self.run_wrapper("targeted", "--", *command)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(result.gate_class, "targeted")
                self.assertEqual(len(result.calls), 1)
                self.assertIn("named test execution not verified", result.stdout)
                # Targeted admission passes through unqueued: it waits for no
                # lane, so it never prints a WAIT-admission line.
                self.assertNotIn("WAIT admission", result.stdout)

    def test_targeted_literal_fragments_preserve_argv_and_status(self):
        for pattern in ("Overlap", "Overlap|Sequenc", "TestOne"):
            command = ["go", "test", "-run", pattern, "./internal/store"]
            for failure, code in (("", 0), ("go", 7)):
                with self.subTest(pattern=pattern, failure=failure):
                    result = self.run_wrapper("targeted", "--", *command, failure=failure)
                    self.assertEqual(result.returncode, code, result.stderr)
                    self.assertEqual(result.gate_class, "targeted")
                    self.assertEqual([(call["command"], call["args"]) for call in result.calls],
                                     [(command[0], command[1:])])
                    self.assertIn("PASS targeted" if code == 0 else "FAIL targeted (exit 7)",
                                  result.stdout if code == 0 else result.stderr)

    def test_targeted_python_native_argv_preserves_arguments_and_status(self):
        for args in (["--root", "."], ["Suite.test_one"],
                     ["--output", "a file.json", "", "$(exit 99)", "; exit 99", "--", "*.py"]):
            command = ["python3", "scripts/check-script-tests.py", *args]
            for failure, code in (("", 0), ("python3", 7)):
                with self.subTest(args=args, failure=failure):
                    result = self.run_wrapper("targeted", "--", *command, failure=failure)
                    self.assertEqual(result.returncode, code, result.stderr)
                    self.assertEqual(result.gate_class, "targeted")
                    self.assertEqual([(call["command"], call["args"]) for call in result.calls],
                                     [(command[0], command[1:])])
                    self.assertIn("PASS targeted" if code == 0 else "FAIL targeted (exit 7)",
                                  result.stdout if code == 0 else result.stderr)

    def test_fragment_and_python_plans_do_not_execute_or_invent_full_names(self):
        for command in (
            ["go", "test", "-run", "Overlap|Sequenc", "./internal/store"],
            ["go", "test", "-run=TestOne", "./internal/store"],
            ["python3", "scripts/check-script-tests.py", "--root", "."],
        ):
            with self.subTest(command=command):
                result = self.run_wrapper("plan", "targeted", "--", *command)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(result.calls, [])
                self.assertEqual(result.gate_class, "")
                planned = json.loads(result.stdout)
                self.assertEqual(planned["command"], command)
                self.assertEqual(planned["expected_tests"], [])
                self.assertEqual(planned["admission"], "targeted")
                if command[0] == "go":
                    self.assertIn("fragment", planned["reason"])
                    self.assertNotIn("anchored", planned["reason"])

    def test_anchored_plans_keep_full_name_expectations(self):
        for pattern, names in (("^TestOne$", ["TestOne"]),
                               ("^(TestOne|TestTwo)$", ["TestOne", "TestTwo"]),
                               ("^(ExampleOne|FuzzOne)$", ["ExampleOne", "FuzzOne"])):
            with self.subTest(pattern=pattern):
                result = self.run_wrapper("plan", "targeted", "--", "go", "test",
                                          "-run", pattern, "./internal/store")
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(json.loads(result.stdout)["expected_tests"], names)
                self.assertEqual(result.calls, [])
                self.assertEqual(result.gate_class, "")

    def test_broad_and_unknown_shapes_cannot_use_targeted(self):
        for command in (
            ["go", "test", "./internal/store"],
            ["go", "test", "-run=^TestOne$", "./..."],
            ["go", "test", "-run", "", "./internal/store"],
            ["go", "test", "-run=.*", "./internal/store"],
            ["go", "test", "-run=Overlap|", "./internal/store"],
            ["go", "test", "-run=|Sequenc", "./internal/store"],
            ["go", "test", "-run=Overlap||Sequenc", "./internal/store"],
            ["go", "test", "-run=Overlap|.*", "./internal/store"],
            ["go", "test", "-run=Overlap.*", "./internal/store"],
            ["go", "test", "-run=Overlap/Sequenc", "./internal/store"],
            ["go", "test", "-run=Overlap[AB]", "./internal/store"],
            ["go", "test", "-run=(?i)Overlap", "./internal/store"],
            ["go", "test", "-run=Overlap+", "./internal/store"],
            ["go", "test", "-run=Overlap?", "./internal/store"],
            ["go", "test", "-run=Overlap{1,2}", "./internal/store"],
            ["go", "test", "-run=(Overlap|Sequenc", "./internal/store"],
            ["go", "test", "-run=^TestOne|TestTwo$", "./internal/store"],
            ["go", "test", "-run=^(TestOne$", "./internal/store"],
            ["go", "test", "-run=^TestOne$", "all"],
            ["go", "test", "-run=^$", "./internal/store"],
            ["go", "test", "-run=^TestOne$", "-bench=.", "./internal/store"],
            ["go", "test", "-run=Overlap|Sequenc", "-fuzz=FuzzOne", "./internal/store"],
            ["go", "test", "-run=Overlap|Sequenc", "-list=.", "./internal/store"],
            ["go", "test", "-run=Overlap|Sequenc", "./..."],
            ["go", "test", "-run=^TestOne$", "-args", "-run=.*"],
            ["go", "test", "-run=^TestOne$", "-run=^TestTwo$", "./internal/store"],
            ["bun", "test", "adapter/opencode/"],
            ["env", "-u", "PRODUCT", "bun", "test", "adapter/opencode/"],
            ["python3", "scripts/run-script-tests.py"],
            ["python3", "scripts/run-script-tests.py", "--dry-run", "--", "scripts/local-test-plan.py"],
            ["python3", "scripts/check-json.py"],
            ["python3", "scripts/check-json.py", "--adapter-tests-external"],
            ["python3", "scripts/not-a-check.py", "--root", "."],
            ["bash", "-c", "go test ./..."], ["probe"], ["env", "--split-string=go test ./..."],
        ):
            with self.subTest(command=command):
                result = self.run_wrapper("targeted", "--", *command)
                self.assertEqual(result.returncode, 64, result.stderr)
                self.assertEqual(result.calls, [])
                self.assertEqual(result.gate_class, "")
                self.assertIn("bin/oc-test broad", result.stderr)

    def test_plan_never_executes_or_discovers(self):
        result = self.run_wrapper("plan", "targeted", "--", "go", "test", "-run=^TestNew$", "./internal/store")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.calls, [])
        self.assertEqual(result.gate_class, "")
        self.assertEqual(json.loads(result.stdout)["expected_tests"], ["TestNew"])
        self.assertEqual(json.loads(result.stdout)["admission"], "targeted")

    def test_supported_documentation_examples_remain_targeted(self):
        for path in ("README.md", ".concord/docs/installation.md", "TESTING.md"):
            text = (REPOSITORY / path).read_text().replace("\\\n", "")
            for line in text.splitlines():
                if not line.startswith("bin/oc-test targeted -- "):
                    continue
                command = shlex.split(line)[3:]
                if "2>&1" in command:
                    command = command[:command.index("2>&1")]
                with self.subTest(path=path, command=command):
                    self.assertEqual(PLANNER.plan("targeted", command)["admission"], "targeted")

    def test_logging_keeps_complete_diagnostics_and_failure(self):
        result = self.run_wrapper("broad", "--", "bash", "-euo", "pipefail", "-c",
                                  '(printf "first\\nlast diagnostic\\n"; exit 7) 2>&1 | tee "$SCRATCH/diagnostics"')
        self.assertEqual(result.returncode, 7, result.stderr)
        self.assertIn("first\nlast diagnostic\n", result.stdout)
        self.assertIn("FAIL broad (exit 7)", result.stderr)

    def test_cancellation_and_stdin_reach_host_gate(self):
        # The host gate traps INT and TERM; a signal ignored on entry to it
        # could not be trapped, so both must arrive with their default action.
        for signum, code in ((signal.SIGTERM, 143), (signal.SIGINT, 130)):
            with self.subTest(signal=signum.name), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                (root / "bin").mkdir()
                shutil.copyfile(REPOSITORY / "bin/oc-test", root / "bin/oc-test")
                gate = root / "bin/oc-test-gate"
                gate.write_text(
                    "#!/bin/bash\n"
                    "trap 'printf \"CANCELLED INT\\n\"; exit 130' INT\n"
                    "trap 'printf \"CANCELLED TERM\\n\"; exit 143' TERM\n"
                    "IFS= read -r line\nprintf 'STDIN:%s\\n' \"$line\"\nprintf 'READY\\n'\n"
                    "while :; do read -r -t 1 _ || true; done\n")
                gate.chmod(0o700)
                child = subprocess.Popen(["bash", str(root / "bin/oc-test"), "broad", "--", "probe"],
                    env=dict(os.environ, PATH=f"{root / 'bin'}:/usr/bin:/bin"), start_new_session=True,
                    stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
                try:
                    child.stdin.write("caller input\n")
                    child.stdin.flush()
                    # These flushed lines establish that admission reached the
                    # host fake before cancellation; no sleep or timing assertion.
                    lines = [child.stdout.readline() for _ in range(4)]
                    self.assertEqual(lines[-2:], ["STDIN:caller input\n", "READY\n"])
                    child.send_signal(signum)
                    stdout, stderr = child.communicate(timeout=5)
                    self.assertEqual(child.returncode, code, stderr)
                    self.assertIn(f"CANCELLED {signum.name[3:]}", stdout)
                finally:
                    if child.poll() is None:
                        os.killpg(child.pid, signal.SIGKILL)
                        child.communicate(timeout=5)

    def test_broad_preserves_failure_and_requires_gate(self):
        failed = self.run_wrapper("broad", "--", "probe", failure="probe")
        self.assertEqual(failed.returncode, 7, failed.stderr)
        self.assertIn("FAIL broad (exit 7)", failed.stderr)
        missing = self.run_wrapper("broad", "--", "probe", with_gate=False)
        self.assertEqual(missing.returncode, 69, missing.stderr)
        self.assertEqual(missing.calls, [])

    def test_invalid_arguments_do_not_start_commands_or_request_admission(self):
        for args in ((), ("unknown",), ("full",), ("smoke", "extra"),
                     ("conformance", "extra"), ("targeted",), ("targeted", "--"),
                     ("preflight", "extra"), ("preflight", "--"), ("broad",), ("plan",),
                     ("preflight-gate",),
                     ("store-shard",), ("store-shard", "1"), ("store-shard", "1", "7", "extra"),
                     ("store-shard", "--", "1", "7"), ("store-shard", "0", "7"),
                     ("store-shard", "8", "7"), ("store-shard", "1", "0"),
                     ("store-shard", "x", "y"), ("store-shard", "-1", "7"), ("store-shard", "08", "7")):
            with self.subTest(args=args):
                result = self.run_wrapper(*args)
                self.assertEqual(result.returncode, 64, result.stderr)
                self.assertEqual(result.calls, [])
                self.assertEqual(result.gate_class, "")

    def test_usage_describes_supported_tiers(self):
        result = self.run_wrapper()
        self.assertEqual(result.returncode, 64)
        for tier in ("smoke", "targeted", "broad", "store-shard", "plan", "conformance", "preflight",
                     "preflight-gate"):
            self.assertIn(tier, result.stderr)

    def test_conformance_keeps_exact_command_environment_and_admission(self):
        result = self.run_wrapper("conformance")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.gate_class, "full")
        self.assertEqual(len(result.calls), 1)
        self.assertEqual(result.calls[0]["command"], "go")
        self.assertEqual(result.calls[0]["args"], [
            "test", "-count=1", "-run", "^TestTenProcessConformance$", "./internal/store", "-v",
        ])
        self.assertEqual(result.calls[0]["conformance_long"], "1")

    def test_ci_retains_required_correctness_population_and_signal(self):
        workflow = (REPOSITORY / ".github/workflows/ci.yml").read_text()
        name = "Run ten-process correctness acceptance conformance"
        self.assertEqual(shlex.split(workflow_step_run(workflow, name)), [
            "go", "test", "-count=1", "-run", "^TestTenProcessAcceptanceConformance$", "-v", "./internal/store",
        ])
        block = workflow.split(f"- name: {name}\n", 1)[1].split("      - name:", 1)[0]
        self.assertIn('CONCORD_CONFORMANCE_LONG: "1"', block)
        self.assertIn('CONCORD_ACCEPTANCE_RUNNER: "1"', block)

    def test_preflight_uses_the_installed_lefthook_binary(self):
        # No admission here: the pre-push battery admits once through the
        # preflight-gate tier, so preflight adds no outer slot wait.
        result = self.run_wrapper("preflight")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.gate_class, "")
        self.assertEqual(len(result.calls), 1)
        self.assertEqual(result.calls[0]["command"], "lefthook")
        self.assertEqual(result.calls[0]["args"], ["run", "pre-push"])
        self.assertEqual(result.calls[0]["cwd"], result.repo_root)
        self.assertEqual(result.calls[0]["selected_product"], "poison-product")
        self.assertIn("START preflight", result.stdout)
        self.assertIn("PASS preflight", result.stdout)
        self.assertNotIn("WAIT admission", result.stdout)

    def test_preflight_without_lefthook_runs_the_pinned_module(self):
        result = self.run_wrapper("preflight", commands=("go", "bun", "python3", "probe"))
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.gate_class, "")
        self.assertEqual(len(result.calls), 1)
        self.assertEqual(result.calls[0]["args"], [
            "run", "github.com/evilmartians/lefthook/v2@v2.1.14", "run", "pre-push",
        ])

    def test_preflight_failure_propagates(self):
        result = self.run_wrapper("preflight", failure="lefthook")
        self.assertEqual(result.returncode, 7, result.stderr)
        self.assertIn("FAIL preflight (exit 7)", result.stderr)
        self.assertNotIn("PASS preflight", result.stdout)

    def test_empty_battery_selection_forces_inner_hook(self):
        result = self.run_wrapper("preflight-gate", "--")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.gate_class, "smoke")
        self.assertEqual(result.calls[0]["args"], ["run", "preflight-battery", "--force"])

    def test_preflight_gate_admits_one_command_under_smoke_admission(self):
        args = ["a file.go", "$(exit 99)", "--flag"]
        result = self.run_wrapper("preflight-gate", "--", *args)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.gate_class, "smoke")
        self.assertEqual(len(result.calls), 1)
        self.assertEqual(result.calls[0]["command"], "lefthook")
        self.assertEqual(result.calls[0]["args"], ["run", "preflight-battery", "--files-from-stdin"])
        self.assertEqual(result.calls[0]["files"], args)
        self.assertEqual(result.calls[0]["admitted"], "1")
        self.assertEqual(result.calls[0]["cwd"], result.repo_root)
        self.assertEqual(result.calls[0]["selected_product"], "poison-product")
        self.assertIn("START preflight-gate", result.stdout)
        self.assertIn("WAIT admission: preflight-gate (smoke admission lane)", result.stdout)
        self.assertIn("PASS preflight-gate", result.stdout)

    def test_preflight_gate_failure_propagates(self):
        result = self.run_wrapper("preflight-gate", "--", "probe", failure="lefthook")
        self.assertEqual(result.returncode, 7, result.stderr)
        self.assertIn("FAIL preflight-gate (exit 7)", result.stderr)
        self.assertNotIn("PASS preflight-gate", result.stdout)

    def test_preflight_gate_without_gate_keeps_the_gate_running(self):
        # A normal push must never lose a gate because its host has no
        # admission route: the command runs natively, with a warning.
        result = self.run_wrapper("preflight-gate", "--", "probe", with_gate=False)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.gate_class, "")
        self.assertEqual([call["command"] for call in result.calls], ["lefthook"])
        self.assertEqual(result.calls[0]["files"], ["probe"])
        self.assertIsNone(result.calls[0]["admitted"])
        self.assertIn("oc-test-gate not found", result.stderr)
        self.assertIn("not admission-controlled", result.stderr)
        # Nothing was admitted, so the run waits for no lane.
        self.assertNotIn("WAIT admission", result.stdout)

    def test_preflight_gate_without_gate_still_blocks_the_push_on_failure(self):
        result = self.run_wrapper("preflight-gate", "--", "probe", with_gate=False,
                                  failure="lefthook")
        self.assertEqual(result.returncode, 7, result.stderr)
        self.assertEqual(result.gate_class, "")
        self.assertEqual([call["command"] for call in result.calls], ["lefthook"])
        self.assertIn("FAIL preflight-gate (exit 7)", result.stderr)
        self.assertNotIn("PASS preflight-gate", result.stdout)

    def test_preflight_gate_refusal_never_runs_battery(self):
        result = self.run_wrapper("preflight-gate", "--", "a.go", env_extra={"REFUSE_GATE": "1"})
        self.assertEqual(result.returncode, 75, result.stderr)
        self.assertEqual(result.calls, [])

    def test_preflight_gate_without_lefthook_runs_pinned_module(self):
        result = self.run_wrapper("preflight-gate", "--", "a.go",
                                  commands=("go", "bun", "python3", "probe"))
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.gate_class, "smoke")
        self.assertEqual(result.calls[0]["args"], [
            "run", "github.com/evilmartians/lefthook/v2@v2.1.14",
            "run", "preflight-battery", "--files-from-stdin"])
        self.assertEqual(result.calls[0]["files"], ["a.go"])
        self.assertEqual(result.calls[0]["admitted"], "1")


class StoreShardTierTest(unittest.TestCase):
    """The declared local store route: one CI shard per invocation, one full
    admission per shard, CI's exact selection, discovery inside admission."""

    run_wrapper = TierRoutingTest.run_wrapper

    def shard_pattern(self, index: int, count: int) -> str:
        return SHARDER.run_pattern(SHARDER.shard(SHARDER.listed_names(GO_TEST_LIST_OUTPUT), index, count))

    def test_store_shard_runs_one_ci_shard_under_one_full_admission(self):
        result = self.run_wrapper("store-shard", "1", "7")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.gate_class, "full")
        self.assertEqual(result.gate_frame, {
            "OC_TEST_GATE_RERUN_ARGC": "4",
            "OC_TEST_GATE_RERUN_ARGV_0": str(Path(result.repo_root) / "bin/oc-test"),
            "OC_TEST_GATE_RERUN_ARGV_1": "store-shard",
            "OC_TEST_GATE_RERUN_ARGV_2": "1",
            "OC_TEST_GATE_RERUN_ARGV_3": "7",
        })
        # Discovery (`go test -list`) and the run itself both happen inside
        # the single admission; exactly one shard's tests execute.
        self.assertEqual([(call["command"], call["args"]) for call in result.calls], [
            ("go", ["test", "-list", ".", "./internal/store"]),
            ("go", ["test", "-timeout=15m", "-run", self.shard_pattern(1, 7), "./internal/store"]),
        ])
        self.assertTrue(all(call["cwd"] == result.repo_root for call in result.calls))
        self.assertIn("START store-shard", result.stdout)
        self.assertIn("WAIT admission: store-shard (heavy admission lane)", result.stdout)
        self.assertIn("PASS store-shard", result.stdout)

    def test_store_shard_selects_ci_shard_for_each_index(self):
        for index in (2, 7):
            with self.subTest(index=index):
                result = self.run_wrapper("store-shard", str(index), "7")
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(result.gate_class, "full")
                self.assertEqual(len(result.calls), 2)
                self.assertEqual(result.calls[-1]["args"],
                                 ["test", "-timeout=15m", "-run", self.shard_pattern(index, 7), "./internal/store"])

    def test_store_shard_failure_never_reports_pass(self):
        result = self.run_wrapper("store-shard", "1", "7", failure="go")
        self.assertNotEqual(result.returncode, 0, result.stderr)
        self.assertIn("FAIL store-shard", result.stderr)
        self.assertNotIn("PASS store-shard", result.stdout)

    def test_store_shard_stops_when_the_selector_refuses(self):
        # A selector that cannot build a shard must stop the run before any
        # `go test` executes: an empty -run pattern would select the whole
        # package, the exact unsharded hold this tier exists to prevent.
        # 8 of 8 asks for a shard the synthetic inventory cannot fill; the
        # huge index passes bash's 64-bit check only by wrapping.
        for index in ("8", "18446744073709551617"):
            with self.subTest(index=index):
                result = self.run_wrapper("store-shard", index, "8")
                self.assertNotEqual(result.returncode, 0, result.stderr)
                self.assertEqual([(call["command"], call["args"]) for call in result.calls],
                                 [("go", ["test", "-list", ".", "./internal/store"])])
                self.assertIn("FAIL store-shard", result.stderr)
                self.assertNotIn("PASS store-shard", result.stdout)

    def test_store_shard_without_gate_refuses_heavy_work(self):
        result = self.run_wrapper("store-shard", "1", "7", with_gate=False)
        self.assertEqual(result.returncode, 69, result.stderr)
        self.assertEqual(result.calls, [])
        self.assertIn("refusing an unthrottled heavy workload", result.stderr)


class LefthookPreflightAdmissionTest(unittest.TestCase):
    """The pre-push hook admits one serial battery."""

    def test_pre_push_admits_one_battery(self):
        config = yaml.safe_load((REPOSITORY / "lefthook.yml").read_text())
        commands = config["pre-push"]["commands"]
        self.assertEqual(len(commands), 1, "pre-push must admit one battery, not each gate")

    def test_battery_glob_is_the_union_of_gate_globs(self):
        # An unmatched push must not wait for admission, and a matched gate
        # must never be filtered out before the battery sees its file.
        config = yaml.safe_load((REPOSITORY / "lefthook.yml").read_text())
        battery = config["pre-push"]["commands"]["battery"]["glob"]
        gates = config["preflight-battery"]["commands"].values()
        self.assertEqual(len(battery), len(set(battery)), "battery glob repeats a value")
        self.assertEqual(set(battery), {glob for gate in gates for glob in gate["glob"]})

    def test_real_lefthook_admits_one_battery(self):
        lefthook = shutil.which("lefthook")
        if not lefthook:
            self.skipTest("lefthook is not installed")
        version = subprocess.run([lefthook, "version"], capture_output=True, text=True, check=True).stdout
        if "2.1.14" not in version:
            self.skipTest("lefthook 2.1.14 is not installed")
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "bin").mkdir()
            shutil.copyfile(REPOSITORY / "lefthook.yml", root / "lefthook.yml")
            shutil.copyfile(REPOSITORY / "bin/oc-test", root / "bin/oc-test")
            (root / "bin/oc-test").chmod(0o755)
            # Inherited GIT_* variables, such as a hook's GIT_DIR or
            # GIT_INDEX_FILE, would aim the fixture at the caller's repository.
            base_env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
            base_env.update(GIT_CONFIG_NOSYSTEM="1", GIT_CONFIG_GLOBAL=os.devnull,
                            GIT_CEILING_DIRECTORIES=str(root.parent),
                            GIT_AUTHOR_NAME="Fixture", GIT_AUTHOR_EMAIL="fixture@example.invalid",
                            GIT_COMMITTER_NAME="Fixture", GIT_COMMITTER_EMAIL="fixture@example.invalid")
            def git(*args):
                return subprocess.run(["git", *args], cwd=root, env=base_env, capture_output=True,
                                      check=True).stdout.strip()
            git("init", "-q", "-b", "main")
            self.assertEqual(Path(git("rev-parse", "--absolute-git-dir").decode()).resolve(),
                             root.resolve() / ".git")
            git("add", "lefthook.yml")
            git("commit", "-q", "-m", "fixture")
            git("remote", "add", "origin", "https://example.invalid/fixture")
            git("update-ref", "refs/remotes/origin/main", "HEAD")
            git("branch", "-q", "--set-upstream-to=origin/main")
            self.assertEqual(git("diff", "--name-only", "HEAD", "@{push}"), b"")
            gate = root / "bin/oc-test-gate"
            gate.write_text('#!/bin/bash\nprintf "%s\\n" "$1" >>"$ADMISSIONS"\n'
                            '[[ "${REFUSE:-}" != 1 ]] || exit 75\n'
                            'export FAKE_ADMITTED=1\nshift 2\nexec "$@"\n')
            gate.chmod(0o755)
            (root / "bin/lefthook").symlink_to(lefthook)
            for name in ("go", "gofmt", "python3"):
                stub = root / "bin" / name
                stub.write_text('#!/bin/bash\nprintf "%s\\n" "${0##*/} $*" >>"$CALLS"\n'
                                '[[ "${REQUIRE_ADMISSION:-}" != 1 || "${FAKE_ADMITTED:-}" == 1 ]] || exit 42\n'
                                '[[ "${FAIL_NATIVE:-}" != "${0##*/}" ]]\n')
                stub.chmod(0o755)
            env = dict(base_env, PATH=f"{root / 'bin'}:/usr/bin:/bin",
                       ADMISSIONS=str(root / "admissions"), CALLS=str(root / "calls"),
                       REQUIRE_ADMISSION="1")
            all_gates = [
                "gofmt -l .",
                "go vet ./...",
                "go build ./...",
                "go test -run ^$ -timeout=15m ./...",
                "go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.13.1 run --output.text.colors=false ./...",
                "python3 scripts/check-json.py --adapter-tests-external --contract-tests-external",
                "python3 scripts/check-reachability.py",
                "python3 scripts/check-primary-prompts.py",
                "python3 scripts/check-complexity.py",
            ]
            def recorded(name):
                path = root / name
                return path.read_text().splitlines() if path.exists() else []
            # (lefthook arguments, pushed files, admissions, native gate calls)
            cases = [
                (["--files-from-stdin"], b"lefthook.yml\0", 1, 9),
                (["--files-from-stdin"], b"src/a.go\0notes.txt\0", 1, 7),
                (["--files-from-stdin"], b"scripts/check-json.py\0notes.txt\0", 1, 1),
                (["--files-from-stdin"], b"notes.txt\0", 0, 0),
                (["--files-from-stdin", "--force"], b"notes.txt\0", 1, 9),
                (["--files-from-stdin"], b"odd ' $(touch INJECTED).go\0", 1, 7),
                (["--files-from-stdin"], b"line\nbreak.go\0", 1, 7),
                (["--file", "scripts/check-json.py"], None, 1, 1),
                (["--force"], None, 1, 9),
                (["--all-files"], None, 1, 9),
            ]
            for args, files, admitted, expected in cases:
                with self.subTest(args=args, files=files):
                    for record in ("admissions", "calls"):
                        (root / record).unlink(missing_ok=True)
                    result = subprocess.run([lefthook, "run", "pre-push", *args],
                                            cwd=root, env=env, input=files,
                                            capture_output=True, check=False)
                    self.assertEqual(result.returncode, 0, (result.stdout + result.stderr).decode())
                    self.assertEqual(recorded("admissions"), ["smoke"] * admitted)
                    calls = recorded("calls")
                    self.assertEqual(len(calls), expected)
                    if expected == 9:
                        self.assertCountEqual(calls, all_gates)
                    self.assertFalse((root / "INJECTED").exists())
            for extra in ({"REFUSE": "1"}, {"FAIL_NATIVE": "go"}):
                with self.subTest(failure=extra):
                    (root / "calls").unlink(missing_ok=True)
                    result = subprocess.run([lefthook, "run", "pre-push", "--files-from-stdin"],
                                            cwd=root, env=dict(env, **extra), input=b"lefthook.yml\0",
                                            capture_output=True, check=False)
                    self.assertNotEqual(result.returncode, 0)
                    if "REFUSE" in extra:
                        self.assertFalse((root / "calls").exists())
            gate.unlink()
            for record in ("admissions", "calls"):
                (root / record).unlink(missing_ok=True)
            result = subprocess.run([lefthook, "run", "pre-push", "--files-from-stdin"],
                                    cwd=root, env=dict(env, REQUIRE_ADMISSION="0"), input=b"lefthook.yml\0",
                                    capture_output=True, check=False)
            self.assertEqual(result.returncode, 0, (result.stdout + result.stderr).decode())
            self.assertIn(b"oc-test-gate not found", result.stdout + result.stderr)
            self.assertEqual(recorded("admissions"), [])
            self.assertCountEqual(recorded("calls"), all_gates)

    def test_primary_prompt_gate_runs_checker_for_its_inputs(self):
        config = yaml.safe_load((REPOSITORY / "lefthook.yml").read_text())
        gate = config["preflight-battery"]["commands"]["check-primary-prompts"]
        self.assertEqual(gate["run"],
                         "python3 scripts/check-primary-prompts.py")
        self.assertEqual(set(gate["glob"]), {
            ".opencode/agents/*.md",
            "examples/opencode/agents/*.md",
            ".concord/instructions/evidence.md",
            "scripts/check-primary-prompts.py",
            "lefthook.yml",
        })

    def test_every_pre_push_gate_runs_through_admission(self):
        config = yaml.safe_load((REPOSITORY / "lefthook.yml").read_text())
        self.assertEqual(config["pre-push"]["commands"]["battery"]["run"],
                         "bin/oc-test preflight-gate -- {push_files}")
        commands = config["preflight-battery"]["commands"]
        self.assertEqual(len(commands), 9)
        for name, spec in commands.items():
            run = spec["run"]
            with self.subTest(gate=name):
                self.assertTrue(run.strip(), f"gate {name} is empty")
                self.assertNotIn("bin/oc-test", run)
        self.assertFalse(config["preflight-battery"].get("parallel", True),
                         "within-push gate serialization was lost")


class FileSizeLimitTest(unittest.TestCase):
    run_wrapper = TierRoutingTest.run_wrapper

    def require_hard_limit(self, minimum):
        if _INHERITED_HARD != resource.RLIM_INFINITY and _INHERITED_HARD < minimum:
            self.skipTest(f"the inherited RLIMIT_FSIZE hard limit is below this fixture's {minimum} bytes")

    def test_runaway_write_is_stopped_at_the_limit_and_reported(self):
        self.require_hard_limit(1024 * 1024)
        result = self.run_wrapper("broad", "--", *RUNAWAY_WRITER, env_extra={"OC_TEST_MAX_FILE_MIB": "1"})
        self.assertEqual(result.runaway_size, 1024 * 1024)
        self.assertEqual(result.returncode, 153, result.stderr)
        self.assertIn("FAIL broad (exit 153)", result.stderr)
        self.assertIn("SIGXFSZ", result.stderr)
        self.assertIn("1024 KiB per-file limit", result.stderr)
        self.assertNotIn("PASS broad", result.stdout)

    def test_every_tier_runs_under_the_default_limit_with_and_without_the_gate(self):
        # preflight admits nothing itself and preflight-gate keeps its gate
        # running, so both work without the host gate; the heavy tiers refuse.
        native_without_gate = ("targeted", "preflight", "preflight-gate")
        for args in (("smoke",), ("conformance",), ("preflight",), ("broad", "--", "probe"),
                     ("store-shard", "1", "7"),
                     ("preflight-gate", "--", "probe"),
                     ("targeted", "--", "python3", "scripts/test-probe.py")):
            for with_gate in (True, False):
                with self.subTest(args=args, with_gate=with_gate):
                    result = self.run_wrapper(*args, with_gate=with_gate)
                    if not with_gate and args[0] not in native_without_gate:
                        self.assertEqual(result.returncode, 69, result.stderr)
                        self.assertEqual(result.calls, [])
                        continue
                    self.assertEqual(result.returncode, 0, result.stderr)
                    self.assertTrue(result.calls)
                    self.assertEqual({tuple(call["fsize"]) for call in result.calls}, {tuple(DEFAULT_FILE_LIMIT)})

    def test_a_test_process_cannot_raise_the_limit(self):
        result = self.run_wrapper("broad", "--", "/bin/bash", "-c", "ulimit -f unlimited")
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertIn("FAIL broad", result.stderr)

    def test_one_run_sets_the_limit_to_its_stated_size(self):
        self.require_hard_limit(2 * 1024 * 1024)
        result = self.run_wrapper("broad", "--", "probe", env_extra={"OC_TEST_MAX_FILE_MIB": "2"})
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.calls[0]["fsize"], [2 * 1024 * 1024] * 2)

    def test_a_stricter_inherited_limit_is_kept(self):
        self.require_hard_limit(1024 * 1024)
        stricter = 512 * 1024
        result = self.run_wrapper("broad", "--", "probe", preexec_fn=lambda: resource.setrlimit(resource.RLIMIT_FSIZE, (stricter, stricter)))
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.calls[0]["fsize"], [stricter, stricter])

    def test_an_invalid_limit_refuses_before_any_command_or_admission(self):
        for value in ("0", "-1", "1.5", "abc", "unlimited", "10000000", "1 "):
            with self.subTest(value=value):
                result = self.run_wrapper("targeted", "--", "probe", env_extra={"OC_TEST_MAX_FILE_MIB": value})
                self.assertEqual(result.returncode, 64, result.stderr)
                self.assertIn("OC_TEST_MAX_FILE_MIB", result.stderr)
                self.assertEqual(result.calls, [])
                self.assertEqual(result.gate_class, "")


class GoResultsConsumerTest(unittest.TestCase):
    def read_fixture(self, *, expected=None, events=None, code=0, complete=True,
                     compile_only=False, interrupted=False, cached=False):
        package = "example.invalid/synthetic"
        if events is None:
            events = [
                {"Action": "run", "Package": package, "Test": "TestOne"},
                {"Action": "pass", "Package": package, "Test": "TestOne", "Elapsed": 2},
                {"Action": "output", "Package": package,
                 "Output": f"ok  {package} " + ("(cached)\n" if cached else "2.0s\n")},
                {"Action": "pass", "Package": package, "Elapsed": 2},
            ]
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "events.jsonl").write_text("".join(json.dumps(event) + "\n" for event in events))
            (root / "stderr.log").write_text("complete diagnostics\n")
            (root / "results.json").write_text(json.dumps({"schema_version": 1, "process_exit_code": code,
                "complete": complete, "compile_only": compile_only}))
            (root / "metadata.json").write_text(json.dumps({"schema_version": 1, "process_exit_code": code,
                "source_applicability": "unproved", "interrupted_signal": 15 if interrupted else None}))
            return GO_READER.read(root, [f"{package}={name}" for name in (expected or [])])

    def test_named_selection_uses_shared_reader_and_retains_applicability(self):
        result, code = self.read_fixture(expected=["TestOne"])
        self.assertEqual(code, 0)
        self.assertEqual(result["outcome"], "pass")
        self.assertTrue(result["selection"]["named_claim"])
        self.assertEqual(result["provenance"]["source_applicability"], "unproved")
        self.assertEqual(result["raw_events"], "events.jsonl")

    def test_exit_zero_without_expected_name_is_not_named_pass(self):
        result, code = self.read_fixture(expected=["TestNew"])
        self.assertEqual(code, 1)
        self.assertEqual(result["outcome"], "selection_unproved")
        self.assertEqual(result["selection"]["missing"][0]["name"], "TestNew")

    def test_skipped_expected_and_truncated_events_are_not_passes(self):
        package = "example.invalid/synthetic"
        for terminal in ("skip", None):
            events = [{"Action": "run", "Package": package, "Test": "TestOne"}]
            if terminal:
                events += [{"Action": terminal, "Package": package, "Test": "TestOne"},
                           {"Action": "pass", "Package": package}]
            result, code = self.read_fixture(expected=["TestOne"], events=events)
            self.assertEqual(code, 1)
            self.assertNotEqual(result["outcome"], "pass")

    def test_compile_only_is_explicit_and_cannot_satisfy_named_expectations(self):
        events = [{"Action": "pass", "Package": "example.invalid/synthetic"}]
        result, code = self.read_fixture(events=events, compile_only=True)
        self.assertEqual((result["outcome"], code), ("compile_only", 0))
        result, code = self.read_fixture(events=events, compile_only=True, expected=["TestOne"])
        self.assertEqual((result["outcome"], code), ("selection_unproved", 1))
        result, code = self.read_fixture(events=events, compile_only=True, expected=["TestOne"], code=2)
        self.assertEqual((result["outcome"], code), ("fail", 2))

    def test_process_failure_and_interruption_never_become_success(self):
        result, code = self.read_fixture(code=7)
        self.assertEqual((result["outcome"], code), ("fail", 7))
        result, code = self.read_fixture(interrupted=True)
        self.assertFalse(result["complete"])
        self.assertNotEqual(code, 0)

    def test_cached_measurements_remain_reused(self):
        result, code = self.read_fixture(cached=True)
        self.assertEqual(code, 0)
        self.assertTrue(result["packages"][0]["cached"])
        self.assertEqual(result["slow_tests"][0]["measurement"], "reused")

    def test_missing_artifact_is_visible(self):
        with tempfile.TemporaryDirectory() as directory:
            self.assertEqual(GO_READER.main([directory]), 1)


if __name__ == "__main__":
    unittest.main()
