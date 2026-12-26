#!/usr/bin/env python3
"""Validate the named primary profiles and the inert intake example.

The generated named profiles `Concord-Master`, `Concord`, and `Concord-Planner` ship
as managed agents. scripts/generate-agent-profiles.py --check owns their byte
equality with the profile contract; this check proves their portable role
boundaries:

  Concord            keeps Build-level permissions
  Master and Planner edit only under .planning/, delegate only to read-only
                     utilities, and cannot use Concord work-state writers.
                     Both refuse publication. The host governs unnamed Master
                     commands; Planner asks. Probes use OpenCode's last-match
                     wildcard rules (structural under CD-0055 D1).
  all                no host-specific research tool names in frontmatter, no
                     duplicated conduct obligation, and no routing by
                     visible generated agent id in the body
  generated          warn-only diagnostic for known connected-tool names in
                     profiles; independent review checks CD-0250

The intake definition is a portable example. Concord does not package or
install it. This check proves the example contract in CD-0154:

  portable surface   no host-specific research tool names appear in any
                     frontmatter; host tool configuration stays outside the
                     example
  conduct ownership  technical-unknown evidence and the law-context obligation
                     stay in the installed conduct corpus, not in the portable
                     example
  intake restriction the intake definition keeps its write and workflow
                     denials

Authority classes under CD-0055:

The marker-presence rule over .concord/instructions/evidence.md is structural
(D1): it reads the conduct file that owns each obligation, and an exact marker
is either present or not.

The duplicated-obligation rule over profile and example bodies is a declared
textual guard (D3):

  invisible failure class    A conduct sentence copied into a profile raises
                             nothing. The copies drift, and the agent receives
                             two versions of one rule.
  inexpressible in D1 today  Nothing types the relationship between a conduct
                             file and profile prose.
  small, with a documented   Only exact markers match, so a paraphrase passes.
  false-positive shape       A body that quotes a marker for another reason is
                             a finding; the remedy is to rely on the installed
                             conduct corpus, which every context loads.
  structural end-state       Profiles assembled from manifest-declared parts
                             that reference conduct files rather than restate
                             them, so a body cannot carry a copy.
"""
from __future__ import annotations

import json
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
PROFILE_DIR = Path(".opencode/agents")
NAMED_PROFILE_FILES = (
    "Concord-Master.md",
    "Concord.md",
    "Concord-Planner.md",
)
# Only the executing primary has Build-level permissions (CD-0154 D2).
FULL_PROFILE_FILES = ("Concord.md",)
MASTER_PROFILE_FILE = "Concord-Master.md"
# OpenCode 2.4.1 checks its write and patch tools against the edit action.
PRIMARY_BUILD_TOOLS = ("edit",)
V2_ACTIONS = {"bash": "shell", "task": "subagent", "write": "edit", "patch": "edit", "apply_patch": "edit"}
PLANNER_WRITERS = (
    "concord_work_define",
    "concord_work_relate",
    "concord_work_transition",
)
# Probes evaluated against Planner's generated rules. Each names an input and
# the action OpenCode must resolve for it.
PLANNER_EDIT_PROBES = (
    (".planning/notes.md", "allow"),
    (".planning/prototype/main.go", "allow"),
    ("internal/store/store.go", "deny"),
    ("README.md", "deny"),
    (".planning", "deny"),
    ("../other-repo/file.go", "deny"),
    ("docs/.planning/notes.md", "deny"),
    (".planning/HEAD", "deny"),
    (".planning/a/HEAD", "deny"),
    (".planning/a/.git/config", "deny"),
    (".planning/.git/config", "deny"),
    (".planning/a.git/config", "deny"),
    (".planning/HEAD.md", "allow"),
    (".planning/.gitignore", "allow"),
)
PLANNER_BASH_PROBES = (
    ("git status", "allow"),
    ("git log --oneline -5", "allow"),
    ("git log --grep stash", "allow"),
    ("gh pr view 12", "allow"),
    ("gh pr checks 12", "allow"),
    ("gh release list", "allow"),
    ("gh release list --repo Sharper-Flow/concord --limit 60 --json tagName,publishedAt", "allow"),
    ("gh release view v1.0.0", "allow"),
    ("gh release view v1.0.0 --json tagName,publishedAt", "allow"),
    ("git tag --list", "allow"),
    ("git tag --list --sort=-creatordate", "allow"),
    ("git commit -m change", "deny"),
    ("git push origin main", "deny"),
    ("git merge feature", "deny"),
    ("git rebase main", "deny"),
    ("git tag v1.0.0", "deny"),
    ("git tag -a v1.0.0 -m note", "deny"),
    ("git tag -d v1.0.0", "deny"),
    ("git tag --delete v1.0.0", "deny"),
    ("git tag -l", "deny"),
    ("git stash", "deny"),
    ("gh pr create --fill", "deny"),
    ("gh pr merge 12 --auto --squash", "deny"),
    ("gh release create v1.0.0", "deny"),
    ("gh release edit v1.0.0 --notes x", "deny"),
    ("gh release delete v1.0.0", "deny"),
    ("gh release upload v1.0.0 dist.zip", "deny"),
    ("gh workflow run release.yml", "deny"),
    ("sudo true", "deny"),
    ("make deploy", "ask"),
    ("python3 scripts/install.py", "ask"),
    ("go test ./...", "ask"),
    ("git grep -O'git push origin HEAD #' -e x", "ask"),
    ("go list -export -toolexec=sh ./...", "ask"),
)
PLANNER_TASK_PROBES = (
    ("concord-explore", "allow"),
    ("concord-lookup", "allow"),
    ("concord-advisor", "allow"),
    ("concord-implement", "deny"),
    ("concord-review", "deny"),
    ("concord-research", "deny"),
    ("concord-design", "deny"),
    ("general", "deny"),
    ("build", "deny"),
)
MASTER_GITHUB_READ_RULES = {
    *((f"gh pr {verb} *", "allow") for verb in ("view", "list", "checks", "diff")),
    ("gh release list *", "allow"),
    ("gh release view *", "allow"),
}
MASTER_BASH_PROBES = (
    ("git commit -m \"x\"", "deny"),
    ("git -C /x commit -m x", "deny"),
    ("git cherry-pick revision", "deny"),
    ("git revert revision", "deny"),
    ("git am patch", "deny"),
    ("git push", "deny"),
    ("git push origin x", "deny"),
    ("git -C /x push", "deny"),
    ("git merge feature", "deny"),
    ("git rebase main", "deny"),
    ("git tag v1.0.0", "deny"),
    ("sudo true", "deny"),
    ("rm -rf /", "deny"),
    ("gh pr create --fill", "deny"),
    ("gh pr merge 5", "deny"),
    ("gh -R o/r pr merge 5", "deny"),
    ("gh release create v1.0.0", "deny"),
    ("gh release edit v1.0.0 --notes x", "deny"),
    ("gh release delete v1.0.0", "deny"),
    ("gh release upload v1.0.0 dist.zip", "deny"),
    ("gh -R o/r release create x", "deny"),
    ("gh workflow run release.yml", "deny"),
    ("gh api repos/org/repo -X DELETE", "deny"),
    ("gh pr view 5", "allow"),
    ("gh pr list", "allow"),
    ("gh pr checks 5", "allow"),
    ("gh pr diff 5", "allow"),
    ("gh release list", "allow"),
    ("gh release list --repo Sharper-Flow/concord --limit 60 --json tagName,publishedAt", "allow"),
    ("gh release view v1.0.0", "allow"),
    ("gh release view v1.0.0 --json tagName,publishedAt", "allow"),
    ("git status", "ask"),
    ("git fetch", "ask"),
    ("git pull --ff-only", "ask"),
    ("git log --grep merge", "ask"),
    ("gh run view 5", "ask"),
    ("hc send term-1 \"do not git push or gh pr merge 5 until through the release; I am waiting\"", "ask"),
    ("herdr-notify --to term-1 --body \"do not git push or gh pr merge 5 until through the release; I am waiting\"", "ask"),
    ("hc sessions", "ask"),
    ("herdr --help", "ask"),
    ("oc-worktree --help", "ask"),
)
PROMPT_DIR = Path("examples/opencode/agents")
PRIMARY_PROMPT_FILES = (
    "concord-0.md",
)
RETIRED_PRIMARY_EXAMPLES = ("concord-1.md", "concord-2.md")
# Host-provided research providers. These arrive from the host configuration;
# a shipped prompt that names one has stopped being portable.
HOST_TOOL_FRAGMENTS = ("lgrep_", "context7_", "exa_", "github_")
# Warn-only known-name diagnostic: names can occur in permitted safety denials,
# and the list is incomplete. Word boundaries avoid matching "example".
CONNECTED_TOOL_NAME = re.compile(r"(?i)\b(?:lgrep|context7|exa)\b")
LOOKUP_OBLIGATION_MARKERS = (
    "Recall is not evidence",
    "source to fit the surface",
    "blocked, unavailable, or inconclusive",
)
LAW_CONTEXT_MARKERS = (
    "Product-law status resolves through the workflow's resolved law context",
)
# Visible agents route by need through registry descriptions; hidden agents
# require their ids because their descriptions do not appear in the Task list.
GENERATED_AGENT_ID = re.compile(r"\bconcord-[a-z0-9-]+\b")


def read_prompt(root: Path, name: str) -> str:
    path = root / PROMPT_DIR / name
    if not path.is_file():
        raise ValueError(f"missing primary agent example {path.relative_to(root)}")
    return path.read_text(encoding="utf-8")


def split_frontmatter(text: str) -> str:
    if not text.startswith("---\n"):
        raise ValueError("primary prompt must start with a frontmatter block")
    try:
        end = text.index("\n---\n", 4)
    except ValueError as error:
        raise ValueError("primary prompt frontmatter is not closed") from error
    return text[4:end]


def body(text: str) -> str:
    parts = text.split("\n---\n", 1)
    if len(parts) != 2:
        raise ValueError("primary prompt has no body after frontmatter")
    return parts[1]


def flatten(text: str) -> str:
    """Collapse whitespace so wrapped lines cannot hide a marker."""
    return " ".join(text.split())


def wildcard_match(value: str, pattern: str) -> bool:
    """OpenCode's permission wildcard: `*` spans any text, `?` one character,
    the whole value must match, and a trailing ` *` makes its arguments
    optional."""
    escaped = re.sub(r"[.+^${}()|\[\]\\]", lambda m: "\\" + m.group(0), pattern.replace("\\", "/"))
    escaped = escaped.replace("*", ".*").replace("?", ".")
    if escaped.endswith(" .*"):
        escaped = escaped[:-3] + "( .*)?"
    return re.fullmatch(escaped, value.replace("\\", "/"), re.DOTALL) is not None


def permission_rules(frontmatter: str, key: str) -> list[tuple[str, str]]:
    """Read ordered V2 action rules, or the legacy intake permission block."""
    if "permissions:\n" in frontmatter:
        action = V2_ACTIONS.get(key, key)
        return [(rule["resource"], rule["effect"]) for rule in v2_rules(frontmatter) if rule["action"] == action]
    match = re.search(rf"\n  {re.escape(key)}:\n((?:    .*\n?)*)", "\n" + frontmatter + "\n")
    if not match:
        return []
    rules = []
    for line in match[1].splitlines():
        rule = re.fullmatch(r'    ("(?:[^"\\]|\\.)*"): (allow|ask|deny)', line)
        if rule is None:
            raise ValueError(f"permission.{key} rule {line.strip()!r} is not a quoted pattern and action")
        rules.append((json.loads(rule[1]), rule[2]))
    return rules


def v2_rules(frontmatter: str) -> list[dict]:
    return [json.loads(line[4:]) for line in frontmatter.splitlines() if line.startswith("  - ")]


def evaluate(rules: list[tuple[str, str]], value: str) -> str:
    """The last matching rule wins; with no match OpenCode asks."""
    return next((action for pattern, action in reversed(rules) if wildcard_match(value, pattern)), "ask")


def check_full_profile(name: str, frontmatter: str) -> list[str]:
    rules = v2_rules(frontmatter)
    findings = [
        f"{name} frontmatter lost the Build-level grant '{tool}: allow'"
        for tool in PRIMARY_BUILD_TOOLS
        if evaluate(permission_rules(frontmatter, tool), "*") != "allow"
    ]
    if evaluate(permission_rules(frontmatter, "task"), "*") != "allow":
        findings.append(f"{name} frontmatter does not allow task by default")
    bash = permission_rules(frontmatter, "bash")
    if not bash or any(pattern == "*" or effect != "deny" for pattern, effect in bash):
        findings.append(f"{name} bash rules must only deny named commands; the host governs other commands")
    findings.extend(
        f"{name} frontmatter denies Concord tool {rule['action']}"
        for rule in rules if rule["action"].startswith("concord_") and rule["effect"] == "deny"
    )
    return findings


def check_restricted_profile(name: str, frontmatter: str) -> list[str]:
    findings = [
        f"{name} frontmatter grants unscoped '{tool}: allow'; edits must stay path-scoped"
        for tool in PRIMARY_BUILD_TOOLS
        if any(pattern == "*" and action != "deny" for pattern, action in permission_rules(frontmatter, tool))
    ]
    try:
        rules = {key: permission_rules(frontmatter, key) for key in ("edit", "bash", "task")}
    except ValueError as error:
        return [*findings, f"{name} {error}"]
    for key, default in (("edit", "deny"), ("task", "deny")):
        if not rules[key] or rules[key][0] != ("*", default):
            findings.append(f'{name} permission.{key} must open with "*": {default}')
    if name == MASTER_PROFILE_FILE:
        if any(pattern == "*" or (effect != "deny" and (pattern, effect) not in MASTER_GITHUB_READ_RULES)
               for pattern, effect in rules["bash"]):
            findings.append(f"{name} bash rules must only deny named commands or allow named pull-request and release reads")
        bash_probes = MASTER_BASH_PROBES
    else:
        if not rules["bash"] or rules["bash"][0] != ("*", "ask"):
            findings.append(f'{name} permission.bash must open with "*": ask')
        bash_probes = PLANNER_BASH_PROBES
    for key, probes in (("edit", PLANNER_EDIT_PROBES), ("bash", bash_probes), ("task", PLANNER_TASK_PROBES)):
        findings.extend(
            f"{name} permission.{key} resolves {value!r} to {evaluate(rules[key], value)}, not {expected}"
            for value, expected in probes
            if evaluate(rules[key], value) != expected
        )
    findings.extend(
        f"{name} permission.edit allows {pattern!r} outside .planning/"
        for pattern, action in rules["edit"]
        if action != "deny" and not pattern.startswith(".planning/")
    )
    findings.extend(
        f"{name} frontmatter does not deny Concord tool {tool}"
        for tool in PLANNER_WRITERS
        if evaluate(permission_rules(frontmatter, tool), "*") != "deny"
    )
    return findings


def generated_profile_name_advisories(root: Path) -> list[str]:
    """Report possible known-name mentions without deciding their compliance."""
    advisories: list[str] = []
    for path in sorted((root / PROFILE_DIR).glob("*.md")):
        name = f"{PROFILE_DIR.name}/{path.name}"
        text = path.read_text(encoding="utf-8")
        match = CONNECTED_TOOL_NAME.search(text)
        if match is not None:
            advisories.append(
                f"{name} mentions {match.group(0)!r}; review its context against CD-0250"
            )
    return advisories


def visible_agent_ids(root: Path) -> set[str]:
    # Only an exact `hidden: true` line exempts an id, so a frontmatter change
    # keeps the ban rather than lifting it.
    ids = set()
    for path in (root / PROFILE_DIR).glob("concord-*.md"):
        frontmatter = split_frontmatter(path.read_text(encoding="utf-8"))
        if "hidden: true" not in frontmatter.splitlines():
            ids.add(path.stem)
    return ids


def routing_findings(name: str, text: str, visible_ids: set[str]) -> list[str]:
    return [
        f"{name} routes by visible generated agent id {match.group(0)!r}; route by need and let the registry descriptions name the agent"
        for match in GENERATED_AGENT_ID.finditer(text)
        if match.group(0) in visible_ids
    ]


def check_named_profiles(root: Path, visible_ids: set[str]) -> list[str]:
    findings: list[str] = []
    for retired in ("concord-coordinator.md", "concord-operator.md"):
        if (root / PROFILE_DIR / retired).exists():
            findings.append(f"retired named primary profile {retired} is present")
    for name in NAMED_PROFILE_FILES:
        path = root / PROFILE_DIR / name
        if not path.is_file():
            findings.append(f"missing named primary profile {PROFILE_DIR / name}")
            continue
        text = path.read_text(encoding="utf-8")
        try:
            frontmatter = split_frontmatter(text)
            flat_body = flatten(body(text))
        except ValueError as error:
            findings.append(f"{name} is malformed: {error}")
            continue
        findings.extend(
            f"{name} frontmatter names host tool fragment {fragment!r}"
            for fragment in HOST_TOOL_FRAGMENTS
            if fragment in frontmatter
        )
        if "mode: primary" not in frontmatter:
            findings.append(f"{name} frontmatter does not declare mode: primary")
        if any(marker in flat_body for marker in LOOKUP_OBLIGATION_MARKERS):
            findings.append(f"{name} duplicates the technical-unknown conduct obligation")
        if any(marker in flat_body for marker in LAW_CONTEXT_MARKERS):
            findings.append(f"{name} duplicates the law-context conduct obligation")
        findings.extend(routing_findings(name, flat_body, visible_ids))
        if name in FULL_PROFILE_FILES:
            findings.extend(check_full_profile(name, frontmatter))
        else:
            findings.extend(check_restricted_profile(name, frontmatter))
    return findings


def check_primary_prompts(root: Path) -> list[str]:
    visible_ids = visible_agent_ids(root)
    findings: list[str] = check_named_profiles(root, visible_ids)
    if not visible_ids:
        findings.append(f"no visible generated agent profile found under {PROFILE_DIR}; the agent-id routing ban has nothing to enforce")
    for retired in RETIRED_PRIMARY_EXAMPLES:
        if (root / PROMPT_DIR / retired).exists():
            findings.append(f"retired primary agent example {retired} is present")
    texts: dict[str, str] = {}
    for name in PRIMARY_PROMPT_FILES:
        try:
            texts[name] = read_prompt(root, name)
        except ValueError as error:
            findings.append(str(error))
    if len(texts) != len(PRIMARY_PROMPT_FILES):
        return findings

    for name, text in texts.items():
        try:
            flat = flatten(text)
            frontmatter = split_frontmatter(text)
            findings.extend(
                f"{name} frontmatter names host tool fragment {fragment!r}"
                for fragment in HOST_TOOL_FRAGMENTS
                if fragment in frontmatter
            )
            if "mode: primary" not in frontmatter:
                findings.append(f"{name} frontmatter does not declare mode: primary")
            if any(marker in flat for marker in LOOKUP_OBLIGATION_MARKERS):
                findings.append(f"{name} duplicates the technical-unknown conduct obligation")
            if any(marker in flat for marker in LAW_CONTEXT_MARKERS):
                findings.append(f"{name} duplicates the law-context conduct obligation")
        except ValueError as error:
            findings.append(f"{name} is malformed: {error}")

    if any(" is malformed: " in finding for finding in findings):
        return findings

    evidence = (root / ".concord/instructions" / "evidence.md").read_text(encoding="utf-8")
    findings.extend(
        f".concord/instructions/evidence.md is missing the lookup obligation marker {marker!r}"
        for marker in LOOKUP_OBLIGATION_MARKERS
        if marker not in evidence
    )
    findings.extend(
        f".concord/instructions/evidence.md is missing the law-context obligation marker {marker!r}"
        for marker in LAW_CONTEXT_MARKERS
        if marker not in flatten(evidence)
    )

    intake_frontmatter = split_frontmatter(texts["concord-0.md"])
    try:
        findings.extend(
            f"concord-0.md frontmatter lost its intake boundary {action!r}"
            for action in ("edit", "concord_work_transition", "subagent")
            if evaluate(permission_rules(intake_frontmatter, action), "*") != "deny"
        )
        intake_bash = permission_rules(intake_frontmatter, "bash")
        if not intake_bash or intake_bash[0] != ("*", "deny") or evaluate(intake_bash, "*") != "deny":
            findings.append("concord-0.md frontmatter does not deny bash by default")
        findings.extend(
            f"concord-0.md has an unapproved bash grant {pattern!r}; Linear MCP owns planning"
            for pattern, action in intake_bash
            if action != "deny" and (pattern, action) not in (
                ("gh issue list *", "allow"), ("gh issue view *", "allow"),
            )
        )
    except ValueError as error:
        findings.append(f"concord-0.md {error}")
    for name, text in texts.items():
        findings.extend(routing_findings(name, text, visible_ids))
    return findings


def main() -> int:
    findings = check_primary_prompts(ROOT)
    for advisory in generated_profile_name_advisories(ROOT):
        print(f"primary agent advisory: {advisory}")
    for finding in findings:
        print(f"primary agent finding: {finding}")
    if findings:
        return 1
    print(f"primary agent check passed: {', '.join(NAMED_PROFILE_FILES + PRIMARY_PROMPT_FILES)}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
