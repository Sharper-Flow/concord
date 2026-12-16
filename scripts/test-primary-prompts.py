#!/usr/bin/env python3
"""Tests for scripts/check-primary-prompts.py.

Positive scenarios run the checker against the real profiles and intake example.
Negative scenarios copy them into a temporary tree, break one invariant on
purpose, and prove the checker reports it: a host tool name in frontmatter,
duplicated conduct text, a lost intake boundary, or a retired example. The named
profiles prove their contract: the Concord-RTE and Concord profiles carry Build-level grants
with no workflow denial, Concord-Planner keeps
its path-scoped edits, ask-default shell, utility-only delegation, and
work-state denials, and the retired concord-coordinator and concord-operator
profiles are rejected on sight.
"""
from __future__ import annotations

import importlib.util
import contextlib
import io
import shutil
import tempfile
import unittest
from unittest.mock import patch
from pathlib import Path
import json

ROOT = Path(__file__).resolve().parents[1]

spec = importlib.util.spec_from_file_location("check_primary_prompts", ROOT / "scripts" / "check-primary-prompts.py")
check_primary_prompts = importlib.util.module_from_spec(spec)
spec.loader.exec_module(check_primary_prompts)


def rule(action: str, resource: str, effect: str) -> str:
    return "  - " + json.dumps({"action": action, "resource": resource, "effect": effect}) + "\n"


class PrimaryPromptCheckTests(unittest.TestCase):
    def setUp(self) -> None:
        self.tempdir = tempfile.TemporaryDirectory()
        self.root = Path(self.tempdir.name)
        prompts = self.root / check_primary_prompts.PROMPT_DIR
        prompts.mkdir(parents=True)
        instructions = self.root / ".concord/instructions"
        instructions.mkdir(parents=True)
        shutil.copy2(ROOT / ".concord/instructions" / "evidence.md", instructions / "evidence.md")
        for name in check_primary_prompts.PRIMARY_PROMPT_FILES:
            shutil.copy2(ROOT / check_primary_prompts.PROMPT_DIR / name, prompts / name)
        profiles = self.root / check_primary_prompts.PROFILE_DIR
        profiles.mkdir(parents=True)
        for path in (ROOT / check_primary_prompts.PROFILE_DIR).glob("*.md"):
            shutil.copy2(path, profiles / path.name)

    def tearDown(self) -> None:
        self.tempdir.cleanup()

    def findings(self) -> list[str]:
        return check_primary_prompts.check_primary_prompts(self.root)

    def rewrite(self, name: str, transform) -> None:
        directory = check_primary_prompts.PROFILE_DIR if (self.root / check_primary_prompts.PROFILE_DIR / name).is_file() else check_primary_prompts.PROMPT_DIR
        path = self.root / directory / name
        before = path.read_text(encoding="utf-8")
        after = transform(before)
        self.assertNotEqual(before, after, f"fixture transform left {name} unchanged")
        path.write_text(after, encoding="utf-8")

    def test_named_profiles_ship_as_managed_agents(self) -> None:
        installer = (ROOT / "scripts" / "install.py").read_text(encoding="utf-8")
        for name in check_primary_prompts.NAMED_PROFILE_FILES:
            self.assertIn(f'"{name}"', installer)

    def test_missing_named_profile_reports(self) -> None:
        (self.root / check_primary_prompts.PROFILE_DIR / "Concord-RTE.md").unlink()
        findings = self.findings()
        self.assertTrue(any("missing named primary profile" in finding and "Concord-RTE.md" in finding for finding in findings))
        (self.root / check_primary_prompts.PROFILE_DIR / "Concord.md").unlink()
        findings = self.findings()
        self.assertTrue(any("missing named primary profile" in finding and "Concord.md" in finding for finding in findings))

    def test_concord_lost_build_permission_grants_report(self) -> None:
        def strip_grants(text: str) -> str:
            for tool in check_primary_prompts.PRIMARY_BUILD_TOOLS:
                line = rule(tool, "*", "allow")
                self.assertIn(line, text, line)
                text = text.replace(line, "")
            return text

        self.rewrite("Concord.md", strip_grants)
        findings = self.findings()
        for tool in check_primary_prompts.PRIMARY_BUILD_TOOLS:
            self.assertTrue(
                any("Concord.md" in finding and tool in finding for finding in findings),
                tool,
            )

    def test_concord_workflow_denial_reports(self) -> None:
        # Concord holds no profile ceiling: a workflow denial in its
        # frontmatter would strand the end-to-end work the role exists for.
        self.rewrite(
            "Concord.md",
            lambda text: text.replace(rule("webfetch", "*", "allow"), rule("webfetch", "*", "allow") + rule("concord_work_define", "*", "deny")),
        )
        findings = self.findings()
        self.assertTrue(any("Concord.md" in finding and "concord_work_define" in finding for finding in findings))

    def test_rte_lost_build_permission_grants_report(self) -> None:
        def strip_grants(text: str) -> str:
            for tool in check_primary_prompts.PRIMARY_BUILD_TOOLS:
                line = rule(tool, "*", "allow")
                self.assertIn(line, text, line)
                text = text.replace(line, "")
            return text

        self.rewrite("Concord-RTE.md", strip_grants)
        findings = self.findings()
        for tool in check_primary_prompts.PRIMARY_BUILD_TOOLS:
            self.assertTrue(
                any("Concord-RTE.md" in finding and tool in finding for finding in findings),
                tool,
            )

    def test_rte_workflow_denial_reports(self) -> None:
        # The RTE holds no profile ceiling: a workflow denial in its
        # frontmatter would strand the job the role exists for.
        self.rewrite(
            "Concord-RTE.md",
            lambda text: text.replace(rule("webfetch", "*", "allow"), rule("webfetch", "*", "allow") + rule("concord_work_define", "*", "deny")),
        )
        findings = self.findings()
        self.assertTrue(any("Concord-RTE.md" in finding and "concord_work_define" in finding for finding in findings))

    def test_named_profiles_cannot_reallow_host_bash_denials(self) -> None:
        for name in check_primary_prompts.FULL_PROFILE_FILES:
            for effect in ("allow", "ask"):
                self.setUp()
                self.rewrite(name, lambda text: text.replace("permissions:\n", "permissions:\n" + rule("shell", "git *", effect), 1))
                self.assertTrue(any(name in finding and "bash rules must only deny named commands" in finding for finding in self.findings()), effect)

    def assert_planner_finding(self, transform, fragment: str) -> None:
        self.rewrite("Concord-Planner.md", transform)
        findings = self.findings()
        self.assertTrue(any("Concord-Planner.md" in finding and fragment in finding for finding in findings), findings)

    def test_wildcard_follows_opencode_matching(self) -> None:
        match = check_primary_prompts.wildcard_match
        self.assertTrue(match("git status", "git status *"))
        self.assertTrue(match("git status --short", "git status *"))
        self.assertFalse(match("git statusx", "git status *"))
        self.assertTrue(match(".planning/a/b.md", ".planning/*"))
        self.assertFalse(match("xplanning/a.md", ".planning/*"))
        self.assertTrue(match("ab", "a?"))
        self.assertFalse(match("a(b)", "a.b."))
        rules = [("*", "deny"), ("gh pr *", "deny"), ("gh pr view *", "allow")]
        self.assertEqual(check_primary_prompts.evaluate(rules, "gh pr view 1"), "allow")
        self.assertEqual(check_primary_prompts.evaluate(rules, "gh pr merge 1"), "deny")
        self.assertEqual(check_primary_prompts.evaluate([], "anything"), "ask")

    def test_connected_tool_name_boundaries(self) -> None:
        match = check_primary_prompts.CONNECTED_TOOL_NAME.search
        for naming in ("lgrep", "tools.lgrep.search_semantic", "Context7", "context7", "Exa", "query Exa for research"):
            with self.subTest(naming=naming):
                self.assertIsNotNone(match(naming))
        # Word boundaries: ordinary prose must not trip the rule.
        for prose in ("For example, use glob first", "execute the plan", "examples"):
            with self.subTest(prose=prose):
                self.assertIsNone(match(prose))

    def test_generated_helper_names_connected_tool_reports(self) -> None:
        self.rewrite("concord-explore.md", lambda text: text + "\nFor example, call `tools.lgrep.search_semantic`.\n")
        self.assertEqual(self.findings(), [])
        with patch.object(check_primary_prompts, "ROOT", self.root), contextlib.redirect_stdout(io.StringIO()) as output:
            self.assertEqual(check_primary_prompts.main(), 0)
        self.assertIn("primary agent advisory:", output.getvalue())
        self.assertIn("concord-explore.md", output.getvalue())
        self.assertIn("'lgrep'", output.getvalue())

    def test_generated_helper_research_service_name_reports(self) -> None:
        self.rewrite("concord-lookup.md", lambda text: text + "\nQuery Exa for current research.\n")
        self.assertEqual(self.findings(), [])
        self.assertTrue(any("concord-lookup.md" in item and "'Exa'" in item for item in check_primary_prompts.generated_profile_name_advisories(self.root)))

    def test_named_profile_body_connected_tool_name_reports(self) -> None:
        self.rewrite("Concord.md", lambda text: text + "\nUse Context7 for library documentation.\n")
        self.assertEqual(self.findings(), [])
        self.assertTrue(any("Concord.md" in item and "'Context7'" in item for item in check_primary_prompts.generated_profile_name_advisories(self.root)))

    def test_generated_helper_host_tool_fragment_does_not_add_findings(self) -> None:
        self.rewrite("concord-advisor.md", lambda text: text.replace("permissions:\n", "permissions:\n" + rule("exa_search", "*", "deny"), 1))
        self.assertEqual(self.findings(), [])

    def test_advisory_does_not_change_existing_blocking_findings(self) -> None:
        self.rewrite("Concord.md", lambda text: text.replace(rule("edit", "*", "allow"), "", 1))
        before = self.findings()
        self.assertTrue(before)
        self.rewrite("concord-lookup.md", lambda text: text + "\nQuery Exa.\n")
        self.assertEqual(self.findings(), before)
        with patch.object(check_primary_prompts, "ROOT", self.root), contextlib.redirect_stdout(io.StringIO()) as output:
            self.assertEqual(check_primary_prompts.main(), 1)
        self.assertIn("primary agent advisory:", output.getvalue())
        self.assertIn("primary agent finding:", output.getvalue())

    def test_planner_edit_outside_planning_reports(self) -> None:
        self.assert_planner_finding(lambda text: text.replace(rule("edit", "*", "deny"), rule("edit", "*", "allow"), 1), "permission.edit")

    def test_planner_unscoped_editor_grant_reports(self) -> None:
        self.assert_planner_finding(lambda text: text.replace(rule("webfetch", "*", "allow"), rule("webfetch", "*", "allow") + rule("edit", "*", "allow"), 1), "unscoped 'edit: allow'")

    def test_planner_reallowed_push_reports(self) -> None:
        self.assert_planner_finding(lambda text: text.replace(rule("shell", "git push *", "deny"), "", 1), "'git push origin main' to ask, not deny")
        self.setUp()
        self.assert_planner_finding(lambda text: text.replace(rule("shell", "git stash *", "deny"), rule("shell", "gh pr merge *", "allow") + rule("shell", "git stash *", "deny"), 1), "'gh pr merge 12 --auto --squash' to allow, not deny")

    def test_planner_allow_default_shell_reports(self) -> None:
        self.assert_planner_finding(lambda text: text.replace(rule("shell", "*", "ask"), rule("shell", "*", "allow"), 1), 'permission.bash must open with "*": ask')

    def test_planner_lane_delegation_reports(self) -> None:
        self.assert_planner_finding(lambda text: text.replace(rule("subagent", "*", "deny"), rule("subagent", "*", "allow"), 1), "'concord-implement' to allow, not deny")

    def test_planner_lost_work_state_denial_reports(self) -> None:
        self.assert_planner_finding(lambda text: text.replace(rule("concord_work_transition", "*", "deny"), "", 1), "does not deny Concord tool concord_work_transition")

    def test_rte_coordination_issue_reports(self) -> None:
        path = self.root / check_primary_prompts.PROFILE_DIR / "Concord-RTE.md"
        original = path.read_text(encoding="utf-8")
        for inserted in (
            "Create a scoped coordination issue when the assignment needs one.",
            "Record the directive on the Coordination\n  Issue.",
            "Reuse the matching coordination issues.",
        ):
            with self.subTest(inserted=inserted):
                self.rewrite("Concord-RTE.md", lambda _: original + f"\n{inserted}\n")
                findings = self.findings()
                self.assertEqual(len(findings), 1, findings)
                self.assertIn("Concord-RTE.md names", findings[0])
                self.assertIn("never an issue", findings[0])

    def test_retired_coordinator_profile_reports(self) -> None:
        # Zero tolerance: a checkout that still ships a retired profile
        # fails the validator.
        (self.root / check_primary_prompts.PROFILE_DIR / "concord-coordinator.md").write_text(
            "---\nmode: primary\n---\n\n# Concord coordinator\n", encoding="utf-8"
        )
        findings = self.findings()
        self.assertTrue(any("concord-coordinator" in finding for finding in findings))

    def test_retired_operator_profile_reports(self) -> None:
        # Zero tolerance, and the rule is not coordinator-specific: a
        # checkout that still ships the retired operator profile fails the
        # validator too.
        (self.root / check_primary_prompts.PROFILE_DIR / "concord-operator.md").write_text(
            "---\nmode: primary\n---\n\n# Concord operator\n", encoding="utf-8"
        )
        findings = self.findings()
        self.assertTrue(any("concord-operator" in finding for finding in findings))

    def test_named_profile_body_routing_by_generated_id_reports(self) -> None:
        self.rewrite("Concord.md", lambda text: text + "\nAsk concord-review.\n")
        findings = self.findings()
        self.assertTrue(any("Concord.md" in finding and "concord-review" in finding for finding in findings))

    def test_hidden_utility_id_is_accepted(self) -> None:
        self.rewrite("Concord.md", lambda text: text + "\nAsk concord-explore.\n")
        self.assertEqual(self.findings(), [])

    def test_example_routing_uses_profile_visibility(self) -> None:
        self.rewrite("concord-0.md", lambda text: text + "\nAsk concord-explore and concord-review.\n")
        findings = self.findings()
        self.assertTrue(any("concord-0.md" in finding and "concord-review" in finding for finding in findings), findings)
        self.assertFalse(any("concord-0.md" in finding and "concord-explore" in finding for finding in findings), findings)

    def test_routing_tracks_changed_profile_visibility(self) -> None:
        self.rewrite("concord-explore.md", lambda text: text.replace("hidden: true\n", "hidden: false\n"))
        self.assertTrue(any("Concord.md" in finding and "concord-explore" in finding for finding in self.findings()))

    def test_routing_ban_fails_closed_without_visible_profiles(self) -> None:
        for path in (self.root / check_primary_prompts.PROFILE_DIR).glob("concord-*.md"):
            path.unlink()
        self.assertTrue(any("no visible generated agent profile" in finding for finding in self.findings()))

    def test_named_profile_host_tool_in_frontmatter_reports(self) -> None:
        self.rewrite("Concord.md", lambda text: text.replace(rule("webfetch", "*", "allow"), rule("webfetch", "*", "allow") + rule("exa_*", "*", "allow"), 1))
        findings = self.findings()
        self.assertTrue(any("Concord.md" in finding and "exa_" in finding for finding in findings))

    def test_repository_examples_pass(self) -> None:
        self.assertEqual(check_primary_prompts.check_primary_prompts(ROOT), [])

    def test_examples_are_outside_discovery_and_release_paths(self) -> None:
        self.assertEqual(check_primary_prompts.PROMPT_DIR.parts, ("examples", "opencode", "agents"))
        installer = (ROOT / "scripts" / "install.py").read_text(encoding="utf-8")
        release = (ROOT / ".github" / "workflows" / "release.yml").read_text(encoding="utf-8")
        self.assertNotIn("examples/opencode/agents", release)
        self.assertNotIn("prompts/concord-", release)
        for name in check_primary_prompts.PRIMARY_PROMPT_FILES:
            self.assertFalse((ROOT / ".opencode" / "agents" / name).exists())
            self.assertNotIn(name, installer)

    def test_missing_prompt_reports(self) -> None:
        (self.root / check_primary_prompts.PROMPT_DIR / "concord-0.md").unlink()
        findings = self.findings()
        self.assertTrue(any("missing primary agent example" in finding for finding in findings))

    def test_host_tool_name_in_frontmatter_reports(self) -> None:
        self.rewrite("concord-0.md", lambda text: text.replace("permissions:\n", "permissions:\n" + rule("github_*", "*", "allow"), 1))
        findings = self.findings()
        self.assertTrue(any("github_'" in finding and "frontmatter" in finding for finding in findings))

    def test_host_mutation_tool_permission_in_coordinator_frontmatter_reports(self) -> None:
        self.rewrite("Concord.md", lambda text: text.replace(rule("edit", "*", "allow"), rule("edit", "*", "allow") + rule("morph_edit", "*", "allow")))
        findings = self.findings()
        self.assertTrue(any("morph_edit" in finding and "frontmatter" in finding for finding in findings))

    def test_unclosed_frontmatter_reports_without_traceback(self) -> None:
        self.rewrite("concord-0.md", lambda text: text.replace("\n---\n", "\n", 1))
        findings = self.findings()
        self.assertTrue(any("frontmatter is not closed" in finding for finding in findings))

    def test_retired_examples_report(self) -> None:
        for name in check_primary_prompts.RETIRED_PRIMARY_EXAMPLES:
            with self.subTest(name=name):
                path = self.root / check_primary_prompts.PROMPT_DIR / name
                path.write_text("---\nmode: primary\n---\n", encoding="utf-8")
                self.assertTrue(any(
                    "retired primary agent example" in finding and name in finding
                    for finding in self.findings()
                ))
                path.unlink()

    def test_retired_examples_do_not_ship(self) -> None:
        for name in check_primary_prompts.RETIRED_PRIMARY_EXAMPLES:
            self.assertFalse((ROOT / check_primary_prompts.PROMPT_DIR / name).exists())

    def test_duplicated_lookup_obligation_reports(self) -> None:
        self.rewrite("concord-0.md", lambda text: text + "\nRecall is not evidence.\n")
        findings = self.findings()
        self.assertTrue(any("duplicates the technical-unknown" in finding for finding in findings))

    def test_law_context_obligation_missing_from_evidence_reports(self) -> None:
        path = self.root / ".concord/instructions/evidence.md"
        text = path.read_text(encoding="utf-8")
        marker = check_primary_prompts.LAW_CONTEXT_MARKERS[0]
        self.assertIn(marker, text)
        path.write_text(text.replace(marker, "removed"), encoding="utf-8")
        self.assertTrue(any("missing the law-context obligation marker" in finding for finding in self.findings()))

    def test_law_context_obligation_duplicated_in_named_profiles_reports(self) -> None:
        marker = check_primary_prompts.LAW_CONTEXT_MARKERS[0]
        for name in check_primary_prompts.NAMED_PROFILE_FILES:
            with self.subTest(name=name):
                self.rewrite(name, lambda text: text + "\n" + marker + "\n")
                self.assertTrue(any(name in finding and "duplicates the law-context" in finding for finding in self.findings()))

    def test_law_context_obligation_duplicated_in_intake_example_reports(self) -> None:
        marker = check_primary_prompts.LAW_CONTEXT_MARKERS[0]
        self.rewrite("concord-0.md", lambda text: text + "\n" + marker + ".\n")
        self.assertTrue(any("concord-0.md duplicates the law-context" in finding for finding in self.findings()))

    def test_intake_retains_exact_permissions_without_launcher_requirements(self) -> None:
        text = check_primary_prompts.read_prompt(ROOT, "concord-0.md")
        frontmatter = check_primary_prompts.split_frontmatter(text)
        frontmatter = "\n".join("description: <description>" if line.startswith("description: ") else line
                                for line in frontmatter.splitlines())
        self.assertEqual(frontmatter, """# Example only. Concord never installs or manages this file.
description: <description>
mode: primary
permissions:
  - {"action": "edit", "resource": "*", "effect": "deny"}
  - {"action": "morph_edit", "resource": "*", "effect": "deny"}
  - {"action": "shell", "resource": "*", "effect": "deny"}
  - {"action": "shell", "resource": "gh issue list *", "effect": "allow"}
  - {"action": "shell", "resource": "gh issue view *", "effect": "allow"}
  - {"action": "subagent", "resource": "*", "effect": "deny"}
  - {"action": "concord_work_transition", "resource": "*", "effect": "deny"}""")
        body = check_primary_prompts.flatten(check_primary_prompts.body(text))
        for marker in ("dispatch", "lane", "packet", "attempt window", "retry a failure"):
            with self.subTest(marker=marker):
                self.assertNotIn(marker, body)

    def test_intake_boundary_loss_reports(self) -> None:
        self.rewrite("concord-0.md", lambda text: text.replace(rule("edit", "*", "deny"), ""))
        findings = self.findings()
        self.assertTrue(any("intake boundary" in finding for finding in findings))

    def test_intake_later_grant_overrides_denial(self) -> None:
        original = check_primary_prompts.read_prompt(self.root, "concord-0.md")
        for action in ("edit", "morph_edit", "concord_work_transition", "subagent"):
            with self.subTest(action=action):
                self.rewrite("concord-0.md", lambda _: original.replace(
                    "\n---\n", "\n" + rule(action, "*", "allow").rstrip() + "\n---\n", 1,
                ))
                self.assertTrue(any("intake boundary" in finding and action in finding for finding in self.findings()))

    def test_intake_github_planning_write_grants_report(self) -> None:
        original = check_primary_prompts.read_prompt(self.root, "concord-0.md")
        for pattern in ("gh issue create *", "gh issue edit *", "gh issue comment *", "gh issue create*", "gh issue close *", "gh api *"):
            with self.subTest(pattern=pattern):
                self.rewrite("concord-0.md", lambda _: original.replace(
                    rule("shell", "gh issue view *", "allow"),
                    rule("shell", "gh issue view *", "allow") + rule("shell", pattern, "allow"),
                ))
                self.assertTrue(any("unapproved bash grant" in finding for finding in self.findings()))

    def test_coordinator_task_boundary_loss_reports(self) -> None:
        self.rewrite(
            "Concord.md",
            lambda text: text.replace(rule("subagent", "*", "allow"), rule("subagent", "*", "deny")),
        )
        findings = self.findings()
        self.assertTrue(any("does not allow task by default" in finding for finding in findings))

    def test_copied_profiles_and_example_pass(self) -> None:
        self.assertEqual(self.findings(), [])


if __name__ == "__main__":
    raise SystemExit(unittest.main())
