#!/usr/bin/env python3
"""Primary and native-utility projections retain their declared boundaries."""
import copy
import importlib.util
import io
import json
import os
import shutil
import subprocess
import tempfile
import unittest
from unittest import mock
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location("profiles", ROOT / "scripts/generate-agent-profiles.py")
generator = importlib.util.module_from_spec(spec)
spec.loader.exec_module(generator)
spec = importlib.util.spec_from_file_location("prompt_checks", ROOT / "scripts/check-primary-prompts.py")
checks = importlib.util.module_from_spec(spec)
spec.loader.exec_module(checks)
CONCORD_READS = ("concord_work_trace", "concord_product_view", "concord_work_browse", "concord_domain")
# A sentence only the primary conduct carries; no role source restates it.
PRIMARY_CONDUCT_MARKER = "Ask one question at a time, and wait for the answer before asking the next."
READ_BASELINE = [
    {"action": "*", "resource": "*", "effect": "allow"},
    {"action": "read", "resource": "*.env", "effect": "ask"},
    {"action": "read", "resource": "*.env.*", "effect": "ask"},
    {"action": "read", "resource": "*.env.example", "effect": "allow"},
]


def read_effect(text, path):
    rules = READ_BASELINE + checks.v2_rules(checks.split_frontmatter(text))
    return checks.evaluate([(rule["resource"], rule["effect"]) for rule in rules
                            if checks.wildcard_match("read", rule["action"])], path)


class ProfileTests(unittest.TestCase):
    def setUp(self):
        self.manifest = generator.load_manifest()
        self.profiles = generator.load_primary_profiles(self.manifest)

    def test_over_budget_refuses_generation_and_check_without_writes(self):
        profiles = copy.deepcopy(self.profiles)
        profiles["profiles"][0]["standing_load_budget_bytes"] = 1
        for args in ([], ["--check"]):
            with self.subTest(args=args), \
                 mock.patch.object(generator, "load_primary_profiles", return_value=profiles), \
                 mock.patch("sys.argv", ["generate-agent-profiles.py", *args]), \
                 mock.patch.object(Path, "write_text") as write, \
                 mock.patch("sys.stderr", new_callable=io.StringIO) as errors:
                with self.assertRaises(SystemExit) as exit:
                    generator.main()
                self.assertEqual(exit.exception.code, 1)
                self.assertIn(profiles["profiles"][0]["id"], errors.getvalue())
                self.assertIn("budget", errors.getvalue())
                write.assert_not_called()

    def test_standing_load_counts_exposed_tool_and_excludes_denied_tool(self):
        profiles = copy.deepcopy(self.profiles)
        profile = next(p for p in profiles["profiles"] if p["id"] == "concord-implement")
        outputs = {ROOT / f".opencode/agents/{p['id']}.md":
                   generator.primary_projection(p, (ROOT / p["role_source"]).read_text())
                   for p in profiles["profiles"]}
        outputs.update({ROOT / f".opencode/agents/concord-{u['id']}.md": generator.utility_projection(u)
                        for u in self.manifest["utilities"]})
        before = generator.standing_loads(profiles, self.manifest, outputs)["concord-implement"]
        table = json.loads(generator.module.PUBLICATION_BYTES.read_text())["tools"]
        self.assertEqual(before["contributors"]["tool/concord_domain"], table["concord_domain"])
        self.assertNotIn("tool/concord_work_transition", before["contributors"])
        self.assertNotIn("namespace/concord", before["contributors"])
        profile["denied_concord_tools"].append("concord_domain")
        after = generator.standing_loads(profiles, self.manifest, outputs)["concord-implement"]
        self.assertNotIn("tool/concord_domain", after["contributors"])
        self.assertEqual(before["bytes"] - after["bytes"], table["concord_domain"])

        profile["denied_concord_tools"].remove("concord_work_transition")
        with_entries = generator.standing_loads(profiles, self.manifest, outputs)["concord-implement"]
        namespace_bytes = json.loads(generator.module.PUBLICATION_BYTES.read_text())["on_demand_namespace_bytes"]
        self.assertEqual(with_entries["bytes"] - after["bytes"], namespace_bytes)
        self.assertEqual(with_entries["contributors"]["namespace/concord"], namespace_bytes)
        self.assertNotIn("tool/concord_work_transition", with_entries["contributors"])

    def test_v2_permissions_are_ordered_and_deny_unlisted_children(self):
        profile = next(p for p in self.profiles["profiles"] if p["id"] == "concord-implement")
        text = generator.primary_projection(profile, "Role\n")
        frontmatter = checks.split_frontmatter(text)
        self.assertIn('permissions:\n', frontmatter)
        self.assertIn('{"action": "subagent", "resource": "*", "effect": "deny"}', frontmatter)
        self.assertIn('{"action": "subagent", "resource": "concord-explore", "effect": "allow"}', frontmatter)
        rules = checks.permission_rules(frontmatter, "task")
        self.assertEqual(checks.evaluate(rules, "concord-explore"), "allow")
        self.assertEqual(checks.evaluate(rules, "general"), "deny")
        self.assertEqual(checks.evaluate(list(reversed(rules)), "concord-explore"), "deny")

    def test_every_profile_keeps_default_env_read_ask(self):
        cases = {
            "/work/project/.env": "ask",
            "/work/project/.env.development": "ask",
            "/work/project/.env.example": "allow",
            "/work/project/README.md": "allow",
        }
        for profile in self.profiles["profiles"]:
            text = generator.primary_projection(profile, "Role\n")
            for path, expected in cases.items():
                with self.subTest(profile=profile["id"], path=path):
                    self.assertEqual(read_effect(text, path), expected)

    def test_all_generated_frontmatter_uses_v2_fields(self):
        projections = [generator.primary_projection(p, "Role\n") for p in self.profiles["profiles"]]
        projections += [generator.utility_projection(u) for u in self.manifest["utilities"]]
        for text in projections:
            frontmatter = checks.split_frontmatter(text)
            top_level = [line.split(":", 1)[0] for line in frontmatter.splitlines() if line and not line.startswith(" ")]
            self.assertTrue(set(top_level) <= {"description", "mode", "hidden", "permissions"})
            for rule in checks.v2_rules(frontmatter):
                self.assertEqual(set(rule), {"action", "resource", "effect"})
                self.assertNotIn(rule["action"], generator.V2_ACTIONS, "OpenCode 2.4.1 never checks this action")

    def test_skill_allowlists_and_template_coverage(self):
        for profile in self.profiles["profiles"]:
            rules = checks.permission_rules(checks.split_frontmatter(generator.primary_projection(profile, "Role\n")), "skill")
            if profile["id"] not in generator.STEP_HELPER_IDS:
                self.assertEqual(checks.evaluate(rules, "any-skill"), "allow")
                continue
            self.assertEqual(rules[0], ("*", "deny"))
            self.assertEqual(rules[1:], [(skill, "allow") for skill in profile["skills"]])
            self.assertEqual(checks.evaluate(rules, "unlisted-skill"), "deny")
            for skill in profile["skills"]:
                self.assertEqual(checks.evaluate(rules, skill), "allow")

    def test_missing_template_skill_is_rejected(self):
        profiles = copy.deepcopy(self.profiles)
        helper = next(p for p in profiles["profiles"] if p["id"] == "concord-implement")
        helper["skills"].remove("concord-codebase-design")
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "profiles.json"
            path.write_text(json.dumps(profiles))
            with self.assertRaisesRegex(ValueError, "workflow change step implement: helper concord-implement missing skill concord-codebase-design"):
                generator.load_primary_profiles(self.manifest, path)

    def test_missing_shared_conduct_skill_is_rejected(self):
        for helper_id in generator.STEP_HELPER_IDS:
            with self.subTest(helper=helper_id):
                profiles = copy.deepcopy(self.profiles)
                helper = next(p for p in profiles["profiles"] if p["id"] == helper_id)
                helper["skills"].remove("concord-handoff-writing")
                with tempfile.TemporaryDirectory() as directory:
                    path = Path(directory) / "profiles.json"
                    path.write_text(json.dumps(profiles))
                    with self.assertRaisesRegex(ValueError, f"step helper {helper_id} missing shared conduct skill concord-handoff-writing"):
                        generator.load_primary_profiles(self.manifest, path)

    def test_unknown_skill_is_rejected(self):
        profiles = copy.deepcopy(self.profiles)
        next(p for p in profiles["profiles"] if p["id"] == "concord-design")["skills"].append("not-a-skill")
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "profiles.json"
            path.write_text(json.dumps(profiles))
            with self.assertRaisesRegex(ValueError, "unknown skill not-a-skill"):
                generator.load_primary_profiles(self.manifest, path)

    def test_only_native_utilities_are_generated(self):
        self.assertEqual([entry["id"] for entry in self.manifest["utilities"]], ["explore", "lookup", "advisor"])
        for utility in self.manifest["utilities"]:
            text = generator.utility_projection(utility)
            self.assertIn("mode: subagent\n", text)
            self.assertIn("hidden: true\n", text)
            rules = checks.v2_rules(checks.split_frontmatter(text))
            self.assertTrue(rules)
            self.assertEqual(next(rule["effect"] for rule in reversed(rules) if checks.wildcard_match("subagent", rule["action"])), "deny")

    def test_declared_utility_tool_and_command_grants_are_exact(self):
        for utility in self.manifest["utilities"]:
            text = generator.utility_projection(utility)
            rules = [{"action": "*", "resource": "*", "effect": "allow"}, *checks.v2_rules(checks.split_frontmatter(text))]
            def effect(action, resource="*"):
                return next((rule["effect"] for rule in reversed(rules) if checks.wildcard_match(action, rule["action"]) and checks.wildcard_match(resource, rule["resource"])), "ask")
            for tool in generator.UTILITY_TOOL_KEYS:
                if tool == "bash":
                    continue
                self.assertEqual(effect(generator.action_name(tool)), "allow" if tool in utility["allowed_tools"] else "deny", tool)
            for command in utility["allowed_commands"]:
                self.assertEqual(effect("shell", command.removesuffix(" *")), "allow")
            self.assertEqual(effect("shell", "git stash"), "deny")
            # OpenCode hides a tool whose last matching rule denies resource "*".
            last_shell = next(rule for rule in reversed(rules) if checks.wildcard_match("shell", rule["action"]))
            self.assertEqual((last_shell["resource"], last_shell["effect"]) == ("*", "deny"), not utility["allowed_commands"], utility["id"])

    def test_stash_denials_do_not_override_other_git_commands(self):
        projections = [
            (profile["id"], generator.primary_projection(profile, "Role\n"))
            for profile in self.profiles["profiles"] if "bash" in profile
        ]
        projections += [
            (utility["id"], generator.utility_projection(utility))
            for utility in self.manifest["utilities"] if utility["allowed_commands"]
        ]
        mentions = (
            "git log --grep stash", "git -C repo log --grep stash",
            'git commit -m "fix stash now"', 'git -C repo commit -m "fix stash now"',
        )
        for name, text in projections:
            rules = [{"action": "*", "resource": "*", "effect": "allow"},
                     *checks.v2_rules(checks.split_frontmatter(text))]
            def effect(command):
                return next((rule["effect"] for rule in reversed(rules)
                             if checks.wildcard_match("shell", rule["action"])
                             and checks.wildcard_match(command, rule["resource"])), "ask")
            with self.subTest(profile=name):
                for command in ("git stash", "git stash push -m x", "git stash list", "/usr/bin/git stash pop"):
                    self.assertEqual(effect(command), "deny", command)
                for command in mentions:
                    for pattern in generator.STASH_DENIALS:
                        self.assertFalse(checks.wildcard_match(command, pattern), (command, pattern))
                if any(rule["action"] == "shell" and rule["resource"] == "git log *"
                       and rule["effect"] == "allow" for rule in rules):
                    self.assertEqual(effect("git log --grep stash"), "allow")

    def test_allowed_shell_commands_do_not_write_files(self):
        utilities = {utility["id"]: utility for utility in self.manifest["utilities"]}
        planner = next(profile for profile in self.profiles["profiles"] if profile["id"] == "Concord-Planner")
        cases = [
            (name, generator.utility_projection(utilities[name]), utilities[name]["allowed_commands"], "deny")
            for name in ("explore", "advisor")
        ]
        cases.append((planner["id"], generator.primary_projection(planner, "Role\n"),
                      [rule["pattern"] for rule in planner["bash"] if rule["action"] == "allow"], "ask"))
        output_arguments = (
            "--output=out.txt", '-"-output=out.txt"', "-'-output=out.txt'", r"-\-output=out.txt",
            '--o"utput=out.txt"', "--o'utput=out.txt'", r"--o\utput=out.txt",
            '"$OPTION"', "`git log -1`", "{a,b}", "{1..2}",
        )
        reads = (
            "git status --short --branch", "git diff --stat", 'git log --oneline --grep="x" -n 2',
            "git log -S 'name() {' --oneline", 'git log -1 --format="%H %ad %s" --date=short',
            "git show HEAD:path/a.go", "git show HEAD@{1}", "git log -L1,2:path/a.go",
            'git show --stat HEAD -- "path/a.go"',
        )
        for name, text, allowed, refused in cases:
            rules = checks.permission_rules(checks.split_frontmatter(text), "bash")
            with self.subTest(profile=name):
                for pattern in allowed:
                    command = pattern.removesuffix(" *")
                    for redirect in (" > out.txt", " >> out.txt", " 2>out.txt"):
                        self.assertEqual(checks.evaluate(rules, command + redirect), refused, command + redirect)
                for command in ("git blame", "git diff", "git log", "git show"):
                    for argument in output_arguments:
                        sample = f"{command} {argument}"
                        self.assertEqual(checks.evaluate(rules, sample), refused, sample)
                for command in reads:
                    self.assertEqual(checks.evaluate(rules, command), "allow", command)
                if name == planner["id"]:
                    for command in ("git commit", "git push", "git tag v1", "gh pr merge"):
                        self.assertEqual(checks.evaluate(rules, command + " > out.txt"), "deny", command)

    def test_utilities_keep_execute(self):
        for utility in self.manifest["utilities"]:
            with self.subTest(utility=utility["id"]):
                text = generator.utility_projection(utility)
                self.assertNotIn(generator.permission_rule("execute", "*", "deny"), text)

    def test_repository_utility_method_stays_within_budget(self):
        utilities = {utility["id"]: utility for utility in self.manifest["utilities"]}
        for utility in (utilities["explore"], utilities["advisor"]):
            with self.subTest(utility=utility["id"]):
                text = generator.utility_projection(utility)
                method = text.split("## Method\n", 1)[1].split("\n## ", 1)[0]
                self.assertLessEqual(len(method.split()), {"explore": 218, "advisor": 166}[utility["id"]])

    def test_agent_inventory_refuses_unprojected_definition(self):
        with tempfile.TemporaryDirectory() as directory:
            agents = Path(directory)
            expected = {agents / "Concord.md": "primary", agents / "concord-explore.md": "utility"}
            for path, content in expected.items():
                path.write_text(content)
            unexpected = agents / "unprojected.md"
            unexpected.write_text("unprojected agent")
            with self.assertRaisesRegex(ValueError, "unprojected.*unprojected.md"):
                generator.validate_agent_inventory(agents, expected)

    def test_agent_inventory_accepts_only_projected_definitions(self):
        with tempfile.TemporaryDirectory() as directory:
            agents = Path(directory)
            expected = {agents / "Concord.md": "primary", agents / "concord-explore.md": "utility"}
            for path, content in expected.items():
                path.write_text(content)
            generator.validate_agent_inventory(agents, expected)

    def test_manifest_refuses_mutating_or_nested_task_tools(self):
        for tool in ("edit", "write", "task", "concord_work_transition"):
            manifest = copy.deepcopy(self.manifest)
            manifest["utilities"][0]["allowed_tools"].append(tool)
            with tempfile.TemporaryDirectory() as directory:
                path = Path(directory) / "utilities.json"
                path.write_text(json.dumps(manifest))
                with self.assertRaisesRegex(ValueError, "read-only utility"):
                    generator.load_manifest(path)

    def test_manifest_refuses_mutating_shell_commands(self):
        manifest = copy.deepcopy(self.manifest)
        manifest["utilities"][2]["allowed_commands"].append("git commit *")
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "utilities.json"
            path.write_text(json.dumps(manifest))
            with self.assertRaisesRegex(ValueError, "read-only utility"):
                generator.load_manifest(path)

    def test_profiles_retain_source_and_permissions(self):
        conduct = generator.PRIMARY_CONDUCT.read_text(encoding="utf-8").rstrip("\n")
        for profile in self.profiles["profiles"]:
            text = generator.primary_projection(profile, "Role source\n")
            self.assertIn(f"mode: {profile.get('mode', 'primary')}\n", text)
            if profile["id"] in generator.STEP_HELPER_IDS:
                prefix = "Role source\n\n" + generator.STEP_HELPER_BOUNDARY + "\n\n" + generator.TEXT_SEARCH
            else:
                prefix = "Role source\n\n" + conduct
                self.assertNotIn("## Shared boundaries", text)
            body = text.split("\n---\n", 1)[1].strip()
            editing = generator.editing_conduct(profile["id"])
            self.assertEqual(body, "\n\n".join([prefix, *editing]))
            for tool in profile["denied_concord_tools"]:
                self.assertIn(generator.permission_rule(tool, "*", "deny"), text)

    def test_parser_route_reaches_step_helpers_not_git_only_or_no_shell_utilities(self):
        inline_parser_command = "`python3 - <<"
        for profile in self.profiles["profiles"]:
            if profile["id"] in generator.STEP_HELPER_IDS:
                with self.subTest(profile=profile["id"]):
                    self.assertIn(inline_parser_command, generator.primary_projection(profile, "Role source"))
        for utility in self.manifest["utilities"]:
            with self.subTest(utility=utility["id"]):
                self.assertNotIn(inline_parser_command, generator.utility_projection(utility))

    def test_primary_conduct_reaches_primary_profiles_only(self):
        conduct = generator.PRIMARY_CONDUCT.read_text(encoding="utf-8").rstrip("\n")
        self.assertIn(PRIMARY_CONDUCT_MARKER, conduct)
        for profile in self.profiles["profiles"]:
            with self.subTest(profile=profile["id"]):
                text = generator.primary_projection(profile, "Role source\n")
                if profile["id"] in generator.PRIMARY_PROFILE_IDS:
                    self.assertEqual(text.count(PRIMARY_CONDUCT_MARKER), 1)
                else:
                    self.assertNotIn(conduct, text)
                    self.assertNotIn(PRIMARY_CONDUCT_MARKER, text)
        for utility in self.manifest["utilities"]:
            with self.subTest(utility=utility["id"]):
                self.assertNotIn(PRIMARY_CONDUCT_MARKER, generator.utility_projection(utility))

    def test_editing_conduct_reaches_only_the_profiles_that_need_it(self):
        directory = ROOT / ".concord" / "instructions" / "editing"
        editing_roles = {"Concord", "concord-implement", "concord-design", "concord-review"}
        expected_roles = {
            "change.md": editing_roles,
            "completion.md": editing_roles,
            "repository-mode.md": {"Concord"},
        }
        projections = {
            profile["id"]: generator.primary_projection(profile, (ROOT / profile["role_source"]).read_text())
            for profile in self.profiles["profiles"]
        }
        projections.update({f"concord-{utility['id']}": generator.utility_projection(utility)
                            for utility in self.manifest["utilities"]})
        for name, roles in expected_roles.items():
            conduct = (directory / name).read_text(encoding="utf-8").rstrip()
            for role, projection in projections.items():
                with self.subTest(file=name, role=role):
                    self.assertEqual(projection.count(conduct), int(role in roles))

    def test_step_helpers_share_boundary_only_in_projection(self):
        for profile in self.profiles["profiles"]:
            if profile["id"] not in generator.STEP_HELPER_IDS:
                continue
            with self.subTest(profile=profile["id"]):
                source = (ROOT / profile["role_source"]).read_text()
                text = generator.primary_projection(profile, source)
                self.assertNotIn("## Shared boundaries", source)
                self.assertEqual(text.count(generator.STEP_HELPER_BOUNDARY), 1)

    def test_step_helper_read_refusal_route_is_allowed(self):
        projections = [(p["id"], generator.primary_projection(p, (ROOT / p["role_source"]).read_text()))
                       for p in self.profiles["profiles"]]
        projections += [(u["id"], generator.utility_projection(u)) for u in self.manifest["utilities"]]
        for name, text in projections:
            with self.subTest(profile=name):
                if name not in (*generator.STEP_HELPER_IDS, "explore", "advisor"):
                    self.assertNotIn("## Text and file-name search", text)
                    continue
                self.assertEqual(text.count("## Text and file-name search"), 1)
                self.assertEqual(text.count("```js"), 1)
                self.assertIn("/absolute/worktree", text)
                self.assertIn("/pattern/", text)
                self.assertIn('split("\\n")', text)
                rules = checks.v2_rules(checks.split_frontmatter(text))
                flat = [(rule["action"], rule["effect"]) for rule in rules if rule["resource"] == "*"]
                for tool in ("read", "glob", "grep", "execute"):
                    with self.subTest(tool=tool):
                        self.assertEqual(checks.evaluate([("*", "allow"), *flat], generator.action_name(tool)), "allow")

    def test_primary_role_map_has_exact_population(self):
        text = generator.primary_ts_projection(self.profiles, self.manifest)
        data = json.JSONDecoder().raw_decode(text.split(" = ", 1)[1])[0]
        self.assertEqual(set(data), {"Concord", "Concord-Master", "Concord-Planner", "concord-explore", "concord-lookup", "concord-advisor", "concord-review", "concord-verify", "concord-implement", "concord-research", "concord-design"})
        for utility in self.manifest["utilities"]:
            self.assertEqual(data[f"concord-{utility['id']}"]["tools"], generator.concord_tool_ids())

    def test_shell_check_table_follows_the_allowed_commands(self):
        text = generator.primary_ts_projection(self.profiles, self.manifest)
        table = json.loads(text.split("export const shellCheckRoles", 1)[1].split(" = ", 1)[1])
        self.assertEqual({role: entry["mode"] for role, entry in table.items()},
                         {"concord-explore": "refuse", "concord-advisor": "refuse", "Concord-Planner": "ask"})
        reads = [["git", command] for command in ("diff", "log", "show", "status", "ls-files", "rev-parse")]
        self.assertEqual(table["concord-explore"]["allowed"], reads)
        self.assertEqual(table["concord-advisor"]["allowed"], reads)
        planner = table["Concord-Planner"]["allowed"]
        self.assertIn(["git", "tag", "--list"], planner)
        self.assertIn(["gh", "pr", "view"], planner)
        self.assertNotIn(["git", "commit"], planner)

    def test_shell_check_refuses_a_pattern_that_is_not_plain_words(self):
        for pattern in ("git log", "git log --format=* *", "git log 'a' *"):
            profiles = copy.deepcopy(self.profiles)
            planner = next(profile for profile in profiles["profiles"] if profile["id"] == "Concord-Planner")
            planner["bash"].append({"pattern": pattern, "action": "allow"})
            with self.subTest(pattern=pattern), self.assertRaisesRegex(ValueError, "plain words"):
                generator.primary_ts_projection(profiles, self.manifest)

    def test_restricted_primary_cannot_grant_unlisted_tasks(self):
        profiles = copy.deepcopy(self.profiles)
        planner = next(profile for profile in profiles["profiles"] if profile["id"] == "Concord-Planner")
        planner["task"].append({"pattern": "general", "action": "allow"})
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "profiles.json"
            path.write_text(json.dumps(profiles))
            with self.assertRaisesRegex(ValueError, "only coordinator utilities"):
                generator.load_primary_profiles(self.manifest, path)

    def test_reviewer_cannot_be_projected_as_a_primary(self):
        profiles = copy.deepcopy(self.profiles)
        next(profile for profile in profiles["profiles"] if profile["id"] == "concord-review")["mode"] = "primary"
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "profiles.json"
            path.write_text(json.dumps(profiles))
            with self.assertRaisesRegex(ValueError, "must declare mode subagent"):
                generator.load_primary_profiles(self.manifest, path)

    def reviewer(self):
        return next(profile for profile in self.profiles["profiles"] if profile["id"] == "concord-review")

    def verifier(self):
        return next(profile for profile in self.profiles["profiles"] if profile["id"] == "concord-verify")

    def test_researcher_effective_permissions(self):
        profile = next(profile for profile in self.profiles["profiles"] if profile["id"] == "concord-research")
        text = generator.primary_projection(profile, (ROOT / profile["role_source"]).read_text())
        self.assertIn("mode: subagent\n", text)
        self.assertNotIn("\nmodel:", text)
        frontmatter = checks.split_frontmatter(text)
        # Flat permissions append after the host grants, just like pattern rules.
        flat = [(rule["action"], rule["effect"]) for rule in checks.v2_rules(frontmatter) if rule["resource"] == "*"]
        for tool in ("edit", "write", "patch", "apply_patch", "question", "todowrite", "ci_watch",
                     "opencode_mcp_connect", "opencode_mcp_disconnect", *checks.PLANNER_WRITERS):
            self.assertEqual(checks.evaluate([("*", "allow"), *flat], generator.action_name(tool)), "deny", tool)
        for tool in ("glob", "grep", "execute", "webfetch", *CONCORD_READS):
            self.assertEqual(checks.evaluate([("*", "allow"), *flat], generator.action_name(tool)), "allow", tool)
        self.assertEqual(read_effect(text, "/work/project/README.md"), "allow")
        self.assertEqual(set(profile["denied_concord_tools"]), set(checks.PLANNER_WRITERS))
        bash = checks.permission_rules(frontmatter, "bash")
        self.assertNotIn("*", [pattern for pattern, _ in bash])
        host = [("*", "allow"), ("ps *", "deny"), ("kill *", "deny"), ("pkill *", "deny")]
        for command in ("ps aux", "kill 123", "pkill opencode", "sudo true", "rm -rf / *", "git commit -m fix",
                        "git -C repo commit -m fix", "git push origin HEAD", "git stash", "gh pr create",
                        "gh --repo org/repo pr create", "gh release create v1", "gh workflow run ci",
                        "gh api repos/org/repo", "herdr-notify --to peer", "concord invoke", "concord continuity-block"):
            self.assertEqual(checks.evaluate(host + bash, command), "deny", command)
        for command in ("git status", "git diff", "git log -n 5", "gh pr view 1", "concord --help",
                        "concord --version", "concord client show"):
            self.assertEqual(checks.evaluate(host + bash, command), "allow", command)
        tasks = checks.permission_rules(frontmatter, "task")
        for agent in ("concord-explore", "concord-lookup", "concord-research", "concord-advisor"):
            self.assertEqual(checks.evaluate(tasks, agent), "allow", agent)
        for agent in (*generator.PRIMARY_PROFILE_IDS, "concord-review", "concord-verify", "concord-implement", "concord-design", "general", "build", "unknown"):
            self.assertEqual(checks.evaluate(tasks, agent), "deny", agent)
        driver = next(profile for profile in self.profiles["profiles"] if profile["id"] == "Concord")
        driver_tasks = checks.permission_rules(checks.split_frontmatter(generator.primary_projection(driver, "Role\n")), "task")
        self.assertEqual(checks.evaluate(driver_tasks, "concord-research"), "allow")
        for other in self.profiles["profiles"]:
            if other["id"] in (*generator.STEP_HELPER_IDS, "Concord-Master", "Concord-Planner"):
                rules = [(rule["pattern"], rule["action"]) for rule in other["task"]]
                self.assertEqual(checks.evaluate(rules, "concord-research"), "allow" if other["id"] == "concord-research" else "deny", other["id"])

    def test_designer_effective_permissions(self):
        profile = next(profile for profile in self.profiles["profiles"] if profile["id"] == "concord-design")
        implementer = next(profile for profile in self.profiles["profiles"] if profile["id"] == "concord-implement")
        for key in ("tools", "bash", "task", "denied_concord_tools"):
            self.assertEqual(profile[key], implementer[key], key)
        text = generator.primary_projection(profile, (ROOT / profile["role_source"]).read_text())
        self.assertIn("mode: subagent\n", text)
        self.assertNotIn("\nmodel:", text)
        frontmatter = checks.split_frontmatter(text)
        flat = [(rule["action"], rule["effect"]) for rule in checks.v2_rules(frontmatter) if rule["resource"] == "*"]
        for tool in ("question", *checks.PLANNER_WRITERS):
            self.assertEqual(checks.evaluate([("*", "allow"), *flat], generator.action_name(tool)), "deny", tool)
        for tool in ("edit", "write", "patch", "apply_patch", "execute", "webfetch", *CONCORD_READS,
                     "playwright_browser_snapshot", "playwright_browser_take_screenshot"):
            self.assertEqual(checks.evaluate([("*", "allow"), *flat], generator.action_name(tool)), "allow", tool)
        self.assertEqual(read_effect(text, "/work/project/README.md"), "allow")
        self.assertEqual(set(profile["denied_concord_tools"]), set(checks.PLANNER_WRITERS))
        bash = checks.permission_rules(frontmatter, "bash")
        self.assertNotIn("*", [pattern for pattern, _ in bash])
        host = [("*", "allow"), ("ps *", "deny"), ("kill *", "deny"), ("pkill *", "deny")]
        for command in ("ps aux", "kill 123", "pkill opencode", "sudo true", "rm -rf / *", "git commit -m fix",
                        "git -C repo commit -m fix", "git push origin HEAD", "git stash", "gh pr create",
                        "gh release create v1", "gh workflow run ci", "gh api repos/org/repo", "herdr-notify --to peer",
                        "concord invoke", "/synthetic/bin/concord invoke", "env concord invoke", "go run ./cmd/concord invoke", "concord continuity-block"):
            self.assertEqual(checks.evaluate(host + bash, command), "deny", command)
        for command in ("git diff", "bin/oc-test targeted -- python3 scripts/test-generate-agent-profiles.py",
                        "concord --help", "concord --version", "concord client show"):
            self.assertEqual(checks.evaluate(host + bash, command), "allow", command)
        tasks = checks.permission_rules(frontmatter, "task")
        for agent in ("concord-explore", "concord-lookup", "concord-implement", "concord-design", "concord-verify"):
            self.assertEqual(checks.evaluate(tasks, agent), "allow", agent)
        for agent in (*generator.PRIMARY_PROFILE_IDS, "concord-review", "concord-research", "concord-advisor", "general", "build", "unknown"):
            self.assertEqual(checks.evaluate(tasks, agent), "deny", agent)
        for other in self.profiles["profiles"]:
            rules = [(rule["pattern"], rule["action"]) for rule in other["task"]]
            expected = "allow" if other["id"] in ("Concord", "concord-implement", "concord-design") else "deny"
            self.assertEqual(checks.evaluate(rules, "concord-design"), expected, other["id"])

    def test_implementer_effective_permissions(self):
        profile = next(profile for profile in self.profiles["profiles"] if profile["id"] == "concord-implement")
        text = generator.primary_projection(profile, (ROOT / profile["role_source"]).read_text())
        self.assertIn("mode: subagent\n", text)
        self.assertNotIn("\nmodel:", text)
        for tool in ("edit", "write", "patch", "skill", "execute"):
            self.assertEqual(profile["tools"][tool], "allow", tool)
        self.assertEqual(read_effect(text, "/work/project/README.md"), "allow")
        self.assertEqual(profile["tools"]["question"], "deny")
        self.assertEqual(set(profile["denied_concord_tools"]), set(checks.PLANNER_WRITERS))
        frontmatter = checks.split_frontmatter(text)
        bash = checks.permission_rules(frontmatter, "bash")
        self.assertNotIn("*", [pattern for pattern, _ in bash])
        host = [("*", "allow"), ("ps *", "deny"), ("kill *", "deny"), ("pkill *", "deny")]
        for command in ("ps aux", "kill 123", "sudo true", "git commit -m fix", "git push origin HEAD", "gh pr create", "gh release create v1", "herdr-notify --to peer", "concord invoke", "/synthetic/bin/concord invoke", "env concord invoke", "go run ./cmd/concord invoke", "bash -c 'concord invoke' gh pr view 1"):
            self.assertEqual(checks.evaluate(host + bash, command), "deny", command)
        for command in ("git diff", "bin/oc-test targeted -- python3 scripts/test-generate-agent-profiles.py", "concord --help", "concord --version", "concord client show"):
            self.assertEqual(checks.evaluate(host + bash, command), "allow", command)
        task = checks.permission_rules(frontmatter, "task")
        for agent in ("concord-explore", "concord-lookup", "concord-verify", "concord-implement", "concord-design"):
            self.assertEqual(checks.evaluate(task, agent), "allow", agent)
        for agent in ("general", "concord-advisor", "concord-review"):
            self.assertEqual(checks.evaluate(task, agent), "deny", agent)

    def test_verifier_is_model_free_and_has_declared_tool_permissions(self):
        profile = self.verifier()
        text = generator.primary_projection(profile, (ROOT / profile["role_source"]).read_text())
        self.assertIn("mode: subagent\n", text)
        self.assertNotIn("\nmodel:", text)
        for tool in ("edit", "write", "patch", "apply_patch", "question", "ci_watch", "todowrite"):
            self.assertEqual(profile["tools"][tool], "deny", tool)
        for tool in ("glob", "grep", "skill", "execute"):
            self.assertEqual(profile["tools"][tool], "allow", tool)
        self.assertEqual(read_effect(text, "/work/project/README.md"), "allow")
        self.assertEqual(set(profile["denied_concord_tools"]), set(checks.PLANNER_WRITERS))

    def test_verifier_effective_permissions_preserve_host_denies_and_caller_owned_waits(self):
        frontmatter = checks.split_frontmatter(generator.primary_projection(self.verifier(), "Role\n"))
        bash = checks.permission_rules(frontmatter, "bash")
        self.assertNotIn("*", [pattern for pattern, _ in bash])
        host = [("*", "allow"), ("ps *", "deny"), ("kill *", "deny"), ("pkill *", "deny")]
        for command in ("ps aux", "kill 123", "pkill opencode", "sudo true", "git commit -m fix", "git push origin HEAD",
                        "git -C repo commit -m fix", "gh pr create", "gh run rerun 1", "gh run watch 1",
                        "gh pr checks 1 --watch", "gh release create v1", "gh api repos/org/repo/actions/runs/1/rerun",
                        "herdr-notify --to peer", "ci-watch 1", "ci_watch 1", "concord invoke", "/synthetic/bin/concord invoke",
                        "env concord invoke", "go run ./cmd/concord invoke", "bash -c 'concord invoke' gh run view 1"):
            self.assertEqual(checks.evaluate(host + bash, command), "deny", command)
        for command in ("bin/oc-test targeted -- python3 scripts/test-generate-agent-profiles.py", "go test ./cmd/concord",
                        "gh run view 1 --repo org/repo --json status,jobs", "gh run view 1 --job 2 --log-failed",
                        "gh run list --repo org/repo", "git status", "git diff", "concord --help", "concord --version",
                        "concord client show"):
            self.assertEqual(checks.evaluate(host + bash, command), "allow", command)
        tasks = checks.permission_rules(frontmatter, "task")
        for agent in ("concord-explore", "concord-lookup"):
            self.assertEqual(checks.evaluate(tasks, agent), "allow", agent)
        for agent in ("general", "concord-advisor", "concord-review", "concord-verify", "concord-implement"):
            self.assertEqual(checks.evaluate(tasks, agent), "deny", agent)

    def test_reviewer_is_native_repair_capable_and_loads_the_method(self):
        profile = self.reviewer()
        text = generator.primary_projection(profile, (ROOT / profile["role_source"]).read_text())
        self.assertIn("mode: subagent\n", text)
        self.assertNotIn("\nmodel:", text)
        for tool in ("edit", "write", "patch", "skill", "execute"):
            self.assertEqual(profile["tools"][tool], "allow")
        self.assertEqual(read_effect(text, "/work/project/README.md"), "allow")
        self.assertEqual(profile["tools"]["question"], "deny")
        for tool in CONCORD_READS:
            self.assertNotIn(tool, profile["denied_concord_tools"])
        self.assertEqual(set(profile["denied_concord_tools"]), set(checks.PLANNER_WRITERS))
        self.assertIn("`concord-review`", text)

    def test_reviewer_effective_permissions_preserve_host_safety_and_block_delivery(self):
        text = generator.primary_projection(self.reviewer(), "Role source\n")
        frontmatter = checks.split_frontmatter(text)
        bash = checks.permission_rules(frontmatter, "bash")
        self.assertNotIn("*", [pattern for pattern, _ in bash])
        host = [("*", "allow"), ("kill *", "deny"), ("pkill *", "deny"), ("ps *", "deny")]
        for command in ("kill 123", "pkill opencode", "ps aux", "sudo true", "git commit -m fix", "git -C repo commit -m fix", "git push origin HEAD", "git commit-tree abc", "git cherry-pick abc", "git revert abc", "git am patch", "gh pr create", "gh --repo org/repo pr create", "gh release create v1", "gh --repo org/repo release create v1", "herdr-notify --to peer", "herdr agent prompt peer hello", "bash -c 'concord invoke' gh pr view 1"):
            with self.subTest(command=command):
                self.assertEqual(checks.evaluate(host + bash, command), "deny")
        for command in ("go test ./internal/agent", "bin/oc-test targeted -- python3 scripts/test-generate-agent-profiles.py", "git diff", "git status",
                        "go test ./cmd/concord -run TestCommandSpecs", "git diff origin/main -- cmd/concord", "git -C /synthetic/concord status", "ls cmd/concord", "gh pr view 1", "gh pr diff 1", "gh pr checks 1"):
            self.assertEqual(checks.evaluate(host + bash, command), "allow", command)
        task = checks.permission_rules(frontmatter, "task")
        for agent in ("concord-explore", "concord-lookup", "concord-review"):
            self.assertEqual(checks.evaluate(task, agent), "allow")
        for agent in ("concord-advisor", "concord-implement", "general", "build"):
            self.assertEqual(checks.evaluate(task, agent), "deny")

    def test_step_helpers_cli_denies_self_asserted_workflow_identity(self):
        for profile in self.profiles["profiles"]:
            if profile["id"] not in generator.STEP_HELPER_IDS:
                continue
            with self.subTest(profile=profile["id"]):
                bash = checks.permission_rules(checks.split_frontmatter(generator.primary_projection(profile, "Role\n")), "bash")
                for binary in ("concord", "/synthetic/bin/concord", "bin/concord", "./concord", "env concord", "env CONCORD_DB=x concord", "xargs concord", "go run ./cmd/concord"):
                    for arguments in ("invoke --agent-ref Concord", "work-capture", "work-action", "client register", "client show-extra", "continuity-block", "--db state.db invoke", "--help invoke"):
                        command = f"{binary} {arguments}"
                        self.assertEqual(checks.evaluate(bash, command), "deny", command)
                for command in ("bash -c 'concord invoke'", 'sh -c "cd repo && concord work-action"', "sh -c 'cd repo;concord invoke'", 'eval "concord invoke"',
                                 "bash -c 'concord invoke' /synthetic/bin/concord --help", "env herdr-notify --to peer", "bash -c 'herdr agent prompt peer hi'"):
                    self.assertEqual(checks.evaluate(bash, command), "deny", command)
                for command in ("hc", "hc send t1 hi", "hc run t1 ls", "hc keys t1 enter", "hc attach t1"):
                    with self.subTest(command=command):
                        self.assertEqual(checks.evaluate(bash, command), "deny")
                for command in ("ghc --version", "echo hc", "ls docs/hc", "cat hc.txt"):
                    with self.subTest(command=command):
                        self.assertNotEqual(checks.evaluate(bash, command), "deny")
                for arguments in ("--help", "--version", "client show"):
                    self.assertEqual(checks.evaluate(bash, f"concord {arguments}"), "allow", arguments)

    @unittest.skipUnless(os.environ.get("CONCORD_HOST_MERGE_PROBE"), "set CONCORD_HOST_MERGE_PROBE for isolated real-host resolution")
    def test_staged_host_admits_native_review_and_preserves_effective_denials(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            home, repo = root / "home", root / "repo"
            for path in (home / ".config/opencode", home / ".local/share", home / ".cache", repo / ".opencode/agents"):
                path.mkdir(parents=True)
            (home / ".config/opencode/opencode.json").write_text(json.dumps({"permissions": [{"action": "shell", "resource": pattern, "effect": effect} for pattern, effect in [("*", "allow"), ("ps *", "deny"), ("kill *", "deny"), ("pkill *", "deny")]]}))
            for profile in self.profiles["profiles"]:
                shutil.copyfile(ROOT / f".opencode/agents/{profile['id']}.md", repo / f".opencode/agents/{profile['id']}.md")
            env = {"PATH": os.environ["PATH"], "HOME": str(home), "XDG_CONFIG_HOME": str(home / ".config"), "XDG_DATA_HOME": str(home / ".local/share"), "XDG_CACHE_HOME": str(home / ".cache"), "XDG_STATE_HOME": str(home / ".local/state"), "OPENCODE_DISABLE_MODELS_FETCH": "true"}

            def resolve(agent):
                result = subprocess.run([os.environ["CONCORD_HOST_MERGE_PROBE"], "debug", "agents", "--standalone"], cwd=repo, env=env, capture_output=True, text=True, timeout=30)
                self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
                data = next(item for item in json.loads(result.stdout) if item["id"] == agent)
                return data

            def action(data, permission, value="*"):
                rules = [(rule["resource"], rule["effect"]) for rule in data["permissions"] if checks.wildcard_match(generator.action_name(permission), rule["action"])]
                return checks.evaluate(rules, value)

            driver, reviewer = resolve("Concord"), resolve("concord-review")
            self.assertEqual(action(driver, "read", "/work/project/.env"), "ask")
            self.assertEqual(reviewer["mode"], "subagent")
            self.assertEqual(action(driver, "task", "concord-review"), "allow")
            for tool in checks.PLANNER_WRITERS:
                self.assertEqual(action(reviewer, tool), "deny", tool)
            for tool in (*CONCORD_READS, "edit", "write"):
                self.assertEqual(action(reviewer, tool), "allow", tool)
            for command in ("ps aux", "kill 123", "pkill opencode", "concord invoke", "/synthetic/bin/concord invoke", "env concord invoke", "concord client register", "git commit -m fix", "git push origin HEAD", "gh pr create", "herdr-notify --to peer"):
                self.assertEqual(action(reviewer, "bash", command), "deny", command)
            for command in ("go test ./internal/agent", "go test ./cmd/concord -run TestCommandSpecs"):
                self.assertEqual(action(reviewer, "bash", command), "allow", command)
            self.assertEqual(action(reviewer, "question"), "deny")
            for agent in ("concord-explore", "concord-lookup", "concord-review"):
                self.assertEqual(action(reviewer, "task", agent), "allow", agent)
            for agent in ("general", "concord-advisor"):
                self.assertEqual(action(reviewer, "task", agent), "deny", agent)
            verifier = resolve("concord-verify")
            self.assertEqual(verifier["mode"], "subagent")
            self.assertEqual(action(driver, "task", "concord-verify"), "allow")
            for tool in (*checks.PLANNER_WRITERS, "edit", "write", "patch", "apply_patch", "question", "ci_watch"):
                self.assertEqual(action(verifier, tool), "deny", tool)
            for tool in ("concord_domain", "concord_work_browse", "concord_work_trace", "concord_product_view"):
                self.assertEqual(action(verifier, tool), "allow", tool)
            for command in ("ps aux", "kill 123", "pkill opencode", "concord invoke", "git commit -m fix", "git push origin HEAD", "gh run watch 1", "gh pr create", "herdr-notify --to peer"):
                self.assertEqual(action(verifier, "bash", command), "deny", command)
            for command in ("bin/oc-test targeted -- python3 scripts/test-generate-agent-profiles.py", "gh run view 1 --log-failed"):
                self.assertEqual(action(verifier, "bash", command), "allow", command)
            for agent in ("concord-explore", "concord-lookup"):
                self.assertEqual(action(verifier, "task", agent), "allow", agent)
            for agent in ("general", "concord-review", "concord-verify", "concord-implement", "concord-design", "concord-advisor"):
                self.assertEqual(action(verifier, "task", agent), "deny", agent)
            implementer = resolve("concord-implement")
            self.assertEqual(implementer["mode"], "subagent")
            self.assertEqual(action(driver, "task", "concord-implement"), "allow")
            for tool in (*checks.PLANNER_WRITERS, "question"):
                self.assertEqual(action(implementer, tool), "deny", tool)
            for tool in (*CONCORD_READS, "edit", "write"):
                self.assertEqual(action(implementer, tool), "allow", tool)
            for command in ("ps aux", "kill 123", "pkill opencode", "concord invoke", "/synthetic/bin/concord invoke", "env concord invoke", "git commit -m fix", "git push origin HEAD", "gh pr create", "herdr-notify --to peer"):
                self.assertEqual(action(implementer, "bash", command), "deny", command)
            for command in ("git diff", "bin/oc-test targeted -- python3 scripts/test-generate-agent-profiles.py", "concord --help"):
                self.assertEqual(action(implementer, "bash", command), "allow", command)
            for agent in ("concord-explore", "concord-lookup", "concord-verify", "concord-implement", "concord-design"):
                self.assertEqual(action(implementer, "task", agent), "allow", agent)
            for agent in ("general", "concord-review", "concord-advisor"):
                self.assertEqual(action(implementer, "task", agent), "deny", agent)
            researcher = resolve("concord-research")
            self.assertEqual(researcher["mode"], "subagent")
            self.assertEqual(action(driver, "task", "concord-research"), "allow")
            for tool in (*checks.PLANNER_WRITERS, "edit", "write", "patch", "apply_patch", "question"):
                self.assertEqual(action(researcher, tool), "deny", tool)
            for tool in CONCORD_READS:
                self.assertEqual(action(researcher, tool), "allow", tool)
            for command in ("ps aux", "kill 123", "pkill opencode", "concord invoke", "git commit -m fix", "git push origin HEAD", "gh pr create", "herdr-notify --to peer"):
                self.assertEqual(action(researcher, "bash", command), "deny", command)
            self.assertEqual(action(researcher, "bash", "git diff"), "allow")
            for agent in ("concord-explore", "concord-lookup", "concord-research", "concord-advisor"):
                self.assertEqual(action(researcher, "task", agent), "allow", agent)
            for agent in ("concord-review", "concord-verify", "concord-implement", "concord-design", "general"):
                self.assertEqual(action(researcher, "task", agent), "deny", agent)
            designer = resolve("concord-design")
            self.assertEqual(designer["mode"], "subagent")
            self.assertEqual(action(driver, "task", "concord-design"), "allow")
            for tool in (*checks.PLANNER_WRITERS, "question"):
                self.assertEqual(action(designer, tool), "deny", tool)
            for tool in (*CONCORD_READS, "edit", "write", "patch", "apply_patch", "playwright_browser_snapshot"):
                self.assertEqual(action(designer, tool), "allow", tool)
            for command in ("ps aux", "kill 123", "pkill opencode", "concord invoke", "git commit -m fix", "git push origin HEAD", "gh pr create", "herdr-notify --to peer"):
                self.assertEqual(action(designer, "bash", command), "deny", command)
            self.assertEqual(action(designer, "bash", "git diff"), "allow")
            for agent in ("concord-explore", "concord-lookup", "concord-implement", "concord-design", "concord-verify"):
                self.assertEqual(action(designer, "task", agent), "allow", agent)
            for agent in ("concord-review", "concord-research", "concord-advisor", "general"):
                self.assertEqual(action(designer, "task", agent), "deny", agent)

    def test_step_helper_task_allowlists(self):
        allowed = {
            "concord-review": {"concord-review"},
            "concord-verify": set(),
            "concord-implement": {"concord-implement", "concord-design", "concord-verify"},
            "concord-design": {"concord-implement", "concord-design", "concord-verify"},
            "concord-research": {"concord-research", "concord-advisor"},
        }
        targets = set(allowed) | {"concord-explore", "concord-lookup", "concord-advisor", "general", "unknown", "Concord"}
        for profile in self.profiles["profiles"]:
            if profile["id"] not in allowed:
                continue
            rules = checks.permission_rules(checks.split_frontmatter(generator.primary_projection(profile, "Role\n")), "task")
            for target in targets:
                with self.subTest(profile=profile["id"], target=target):
                    expected = "allow" if target in allowed[profile["id"]] | {"concord-explore", "concord-lookup"} else "deny"
                    self.assertEqual(checks.evaluate(rules, target), expected)

    def test_helper_refuses_non_allowlisted_task(self):
        cases = {
            "utility outside the list": ("concord-review", lambda task: task.append({"pattern": "concord-advisor", "action": "allow"})),
            "helper outside the list": ("concord-review", lambda task: task.append({"pattern": "concord-implement", "action": "allow"})),
            "wildcard grant": ("concord-implement", lambda task: task.append({"pattern": "concord-*", "action": "allow"})),
            "missing allowlisted helper": ("concord-review", lambda task: task.remove({"pattern": "concord-review", "action": "allow"})),
            "deny not first": ("concord-verify", lambda task: task.append(task.pop(0))),
            "extra deny rule": ("concord-research", lambda task: task.append({"pattern": "concord-advisor", "action": "deny"})),
        }
        for name, (helper, mutate) in cases.items():
            with self.subTest(name):
                profiles = copy.deepcopy(self.profiles)
                mutate(next(profile for profile in profiles["profiles"] if profile["id"] == helper)["task"])
                with tempfile.TemporaryDirectory() as directory:
                    path = Path(directory) / "profiles.json"
                    path.write_text(json.dumps(profiles))
                    with self.assertRaisesRegex(ValueError, f"step helper {helper} "):
                        generator.load_primary_profiles(self.manifest, path)


if __name__ == "__main__":
    unittest.main()
