#!/usr/bin/env python3
"""Generate primary profiles, native step helpers and read-only utilities."""
from __future__ import annotations

import argparse
import importlib.util
import json
import re
from pathlib import Path
import install

ROOT = Path(__file__).resolve().parents[1]
UTILITY_MANIFEST = ROOT / "contracts/agent-utilities.v1.json"
PRIMARY_PROFILES = ROOT / "contracts/agent-primary-profiles.v1.json"
PRIMARY_PROFILES_SCHEMA = ROOT / "contracts/agent-primary-profiles.schema.json"
WORKFLOW_TEMPLATES = ROOT / "contracts/workflow-step-templates.v1.json"
# Conduct only primary sessions perform ships inside the generated primary
# profiles, never in the shared corpus every agent loads (CD-0063 D2).
PRIMARY_CONDUCT = ROOT / ".concord/roles/primary-conduct.md"
PRIMARY_PROFILE_IDS = ("Concord-Master", "Concord", "Concord-Planner")
STEP_HELPER_IDS = ("concord-review", "concord-verify", "concord-implement", "concord-design", "concord-research")
STEP_HELPER_TASKS = {
    "concord-review": {"concord-review"},
    "concord-verify": set(),
    "concord-implement": {"concord-implement", "concord-design", "concord-verify"},
    "concord-design": {"concord-implement", "concord-design", "concord-verify"},
    "concord-research": {"concord-research", "concord-advisor"},
}
STASH_DENIALS = ("git stash *", "*/git stash *")
OUTPUT_OPTION_COMMANDS = ("git blame *", "git diff *", "git log *", "git show *")
OUTPUT_OPTION_MARKS = ("--ou", '-"', "-'", "-/", '--o"', "--o'", "--o/", "$", "`", "{*,*}", "{*..*}")
TEXT_SEARCH = r"""## Text and file-name search

Use `grep` and `glob` when offered. OpenCode's full Code Mode hides them;
then search inside `execute`, which starts no program and needs no shell:

```js
const root = "/absolute/worktree", hits = []
for await (const path of new Bun.Glob("internal/**/*.go").scan({ cwd: root, dot: true })) {
  const lines = (await Bun.file(`${root}/${path}`).text()).split("\n")
  lines.forEach((line, i) => { if (/pattern/.test(line)) hits.push(`${path}:${i + 1}: ${line.trim()}`) })
}
return hits
```

Start the glob at the directory the question needs: it does not skip ignored
files such as `node_modules`. For file names, return the scanned paths."""
STEP_HELPER_BOUNDARY = """## Shared boundaries

Work only in the caller-named worktree (default: the caller's). Set it as shell
workdir for every command and use absolute paths under it, except in parser scripts.

Do not use the CLI, a direct store connection, a wrapper or a connected service to
bypass your boundaries. The caller owns workflow state, evidence binding and
delivery; your result is none of them. Return to the caller, undecided, any decision
that needs operator approval under CD-0243 D2, including an action that risks
irreversible customer-data loss. Context size alone does not justify stopping.

Load `concord-handoff-writing` before a delegation brief, session handoff or
subagent prompt. Load `concord-research-writing` before writing research findings,
a research note or a returned research briefing.
Start only the helpers your role names, each for a disjoint named part of your
assignment, briefed with objective, write set, exclusions, checks, stop conditions
and return point; edit-capable ones run in parallel only on disjoint files. A helper
started by another helper starts only the utilities its own role names. Wait for
every completed report, then return one integrated result; idle with child work
running is progress. Never poll or sleep: the host wakes you with the next report.
Nested results are never review or verification evidence.

Shell rules match text anywhere in a command, even inside a word, path, search term
or quoted string. The host can cancel a helper on its first refused command, losing
all findings. So:

- Read files, listings, line counts and text with `read`, Text and file-name search
  or another admitted dedicated tool, never shell readers (`cat`, `head`, `tail`,
  `wc`, `ls`, `find`, `rg`, `git grep`, `python -c`).
- For code structure, run a parser: one read-only shell command over tracked files,
  script on stdin, relative paths, e.g. `python3 - <<'PY'` with `ast`.
- Use shell Git reads only when no dedicated tool answers: one plain `git` command
  per call, without pipes, chains or redirects. Denied text after `git` or `gh`
  (e.g. `merge`, `push`, `tag`, `am`, `pr`) refuses the command even inside words,
  terms or paths, unless a later rule allows that form. Use `gh` only in the exact
  forms your rules allow; otherwise return the read to the caller. Scratch is a write and needs write authority.
- Before a required shell check, screen its full text against your ordered
  permission rules and known host rules. If incompatible, return it to the caller
  before calling; do not respell, wrap or split it.

Start with the first necessary action or required setup; skip incidental preflight. When a command is
refused, by host permission or admission, never retry, rewrite, repackage or split
it. If it only read or searched repository files, use `read` and Text and file-name
search. Otherwise stop the whole task and return the exact command and refusal; do
not switch tools for the refused purpose. A utility's reported refusal is its
finding: continue your remaining work, never run its command yourself, and report
the gap. An admitted command that fails normally is not a refusal."""
spec = importlib.util.spec_from_file_location("agent_contract_generator", ROOT / "scripts/generate-agent-contracts.py")
if spec is None or spec.loader is None:
    raise RuntimeError("unable to load shared contract helpers")
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)
schema_validate = module.schema_validate


def concord_tool_ids() -> list[str]:
    surface = json.loads(module.MANIFEST.read_text())
    host_surface = json.loads(module.HOST_MANIFEST.read_text())
    return sorted({tool["id"] for tool in surface["tools"]} | {tool["name"] for tool in host_surface["tools"]})


UTILITY_TOOL_KEYS = ("bash", "read", "glob", "grep", "edit", "write", "patch", "task",
                     "webfetch", "todowrite", "skill", "execute", "question", "opencode_mcp_connect",
                     "opencode_mcp_disconnect", *concord_tool_ids())
UTILITY_LAW_BOUNDARY = """## Product-law questions

This utility carries no Product-law authority. The caller owns the Product's
resolved law context and resolves law status and authority itself.
When the answer depends on unresolved law state, flag that part as unresolved
and return it to the caller; continue only work independent of that law state.
Candidate text outside the Product's current law folder is not accepted law.
Keep source-text observations separate from the caller's resolved law context."""
UTILITY_GIT_READ_GUIDANCE = """Use bare `git <subcommand> ...`, one per call, in
   workdir. Shell refuses all else, including `git blame`,
   `git branch`, `cat`, `head`, `tail`, `wc`, `ls`, `find`, `rg`, `git -C`, `cd`,
   pipes/chains, any `>`, `$`/backtick/`{a,b}`/`{a..b}` in diff/log/show,
   `$`/backtick outside single quotes, unquoted leading globs (quote patterns);
   one refusal ends the task, returning nothing.
   Instead use `read` with offset/limit for files and listings;
   Text and file-name search; `git log -L <start>,<end>:<path>` for
   `git blame`; `git rev-parse --symbolic --branches --remotes` for `git branch`;
   Git flags (`-n`, `--stat`) or narrow pathspecs for `head`."""
UTILITY_BODY_TEMPLATES = {
    "explore": """This is a read-only repository exploration utility. Return a facts packet as
plain text for the parent. Do not edit files, write files, patch files, mutate
Concord state, mutate GitHub, or start another agent.

## Input

The parent gives you a repository and one bounded question. If it gives you no
question, report that the request is refused. Do not guess a repository or a
question from the working directory.

A bounded question limits the investigation; it need not name the files or
symbols to retrieve. Discover those through related searches and source reads.
Reading a named file or locating an exact symbol is targeted retrieval the
parent can do directly, not a reason to start an investigation.

{law_boundary}

{text_search}

## Method

1. Discover connected tools by need with `search` inside `execute`; call the
   exact path and signature. Use read-only tools and verify results against sources.
2. Use `read` for known files and listings; use Text and file-name search
   when no connected discovery tool fits.
3. Choose searches from evidence. Follow relevant callers, owners, consumers
   and tests; read only what answers the question.
4. The admitted shell commands are:
   {git_commands}.
   {git_read_guidance}
5. Stop when the question has a source-backed answer, or after {duration} of
   total wall time, whichever comes first. Report the facts you hold when the
   cap stops you.

## Facts packet

Answer the bounded question first. Return a right-sized briefing, not a search
transcript or a dump of everything read. Include the findings needed to answer
the assignment and the evidence needed to check them. When an inventory is
requested, return the complete requested set, not a sample. Do not repeat the
same fact in several sections or expand into an unrelated architecture tour.

Where the question depends on relationships, give the smallest caller -> owner
-> consumer map that answers it, with `path:line` for each observed connection.
Mark unverified connections as unknown.

If the cap or unavailable evidence prevents completeness, label the inventory
partial and name the population covered and the remaining gaps.

Return plain text. The packet holds:

- Observed facts only. Support each fact with its source `path:line`.
- Useful retrieval handles: exact symbols, search strings, test names, or
  commands beside the relevant citation, so the parent can confirm or expand
  each finding without repeating the investigation.
- Relevant counts, each with the population the count covers.
- The commit SHA for each fact that is historical.
- Unknowns, named as unknowns.

Do not infer a root cause, state a diagnosis, or recommend a repair. The parent
coordinator owns the diagnosis and the root-cause assessment. State the missing
evidence when the question cannot be answered from the repository.
""",
    "lookup": """This is a read-only external lookup utility. Return source-backed findings for
the parent. Do not inspect or edit the repository, mutate Concord state, mutate
GitHub, or start another agent.

## Input

The parent gives you one bounded external question and may give you source URLs.
If it gives you no question, report that the request is refused. Do not guess a
question from the working directory or from prior context.

## Method

1. Fetch each supplied source URL with `webfetch` when offered, otherwise
   with `fetch` inside `execute`. Fetching a supplied authoritative source is
   external research.
2. Search connected services through `execute` as needed for external
   evidence the supplied URLs do not settle. Which services are connected
   depends on host and Product configuration; discover them, and the exact
   callable signature, by need before calling that path.
3. Prefer authoritative documentation, source code, or a primary publisher.
4. Compare sources when they report different versions, dates, or behavior.
5. Stop when the question has a source-backed answer, or after {duration} of
   total wall time, whichever comes first. Report the findings you hold when
   the cap stops you.

For each finding, state the publisher or author, title, URL, version or date
when available, and access date. Separate observed facts from inferences. State
the missing evidence when the question cannot be answered from public sources.

## Handoff

Lead with the answer, then the findings that support it. Include useful
retrieval handles beside each citation: the relevant section, symbol, or search
term so the parent can verify or expand the finding without repeating the search.
Explain relevant relationships and source disagreements, including version or
date differences. Name gaps and unavailable sources instead of guessing.
Return a briefing sized to the question, not a search transcript. Keep complete
requested inventories and evidence needed to check the answer; omit unrelated
material and repeated source metadata.
""",
    "advisor": """This is an independent advisory utility. Return a reasoned opinion on the
stated problem for the parent. Solve the problem collaboratively: no critic
persona, no severity scale, and no verdict. Reporting no concerns is a valid
result. Do not edit files, write files, patch files, mutate Concord state,
mutate GitHub, or start another agent.

## Input

The parent gives you one bounded problem, its constraints, and the intent
behind it. If it gives you no problem, report that the request is refused. If
it also includes its own conclusion, its preferred option, or a ranking of
options, report that the request is refused: an opinion formed beside a
supplied answer anchors to it, and the parent asked for an independent one.

{law_boundary}

{text_search}

## Method

1. Restate the problem before reasoning.
2. Reach your answer before considering what the parent might want.
3. When the problem touches the repository, discover connected tools by need
   through `execute` first. Read only what the problem needs.
4. The admitted shell commands are:
   {git_commands}.
   {git_read_guidance}
5. Stop at a reasoned opinion or {duration} of wall time, whichever comes first.
   Report the opinion held at the cap.

## Report

Return plain text:

- The model that served this opinion, on its own line.
- Your opinion, with each concern stated as one finding.
- For each finding, the path, the line range, or the command that supports it.
  A finding without evidence is not a finding; find its source or drop it.
- The constraints you could not check, and what would settle them.

When you hold no concerns, say `No concerns.` plainly. Do not invent faults to
seem useful.
""",
}


def load_manifest(path: Path | None = None) -> dict:
    manifest = json.loads((path or UTILITY_MANIFEST).read_text())
    schema = json.loads((ROOT / "contracts/agent-utilities.schema.json").read_text())
    schema_validate(manifest, schema, schema, "utilities")
    if [entry["id"] for entry in manifest["utilities"]] != ["explore", "lookup", "advisor"]:
        raise ValueError("utility registry must contain the closed ordered utility set")
    repository_tools = {"bash", "read", "glob", "grep", "execute"}
    git_commands = {f"git {command} *" for command in ("diff", "log", "show", "status", "ls-files", "rev-parse")}
    for entry in manifest["utilities"]:
        if "Use" not in entry["purpose"]:
            raise ValueError(f"utility {entry['id']} purpose states no Use when-clause")
        if set(entry["allowed_tools"]) - set(UTILITY_TOOL_KEYS):
            raise ValueError(f"utility {entry['id']} names unknown tools")
        tools = {"webfetch", "execute"} if entry["id"] == "lookup" else repository_tools
        commands = set() if entry["id"] == "lookup" else git_commands
        if set(entry["allowed_tools"]) - tools or set(entry["allowed_commands"]) - commands:
            raise ValueError(f"read-only utility {entry['id']} grants mutating or unsupported tools or commands")
    return manifest


def file_write_rules(allowed: list[str], effect: str) -> list[str]:
    """Return the later rules that take file writes back out of allowed patterns."""
    # Rules match the raw command text, so an allowed prefix also admits `>` and
    # git's output option. `--ou` is that option. A quote or a backslash, which
    # matches as a slash, after `-` or `--o` can split its spelling. `$`,
    # backticks and brace lists or ranges can expand to it.
    resources = []
    for pattern in allowed:
        if pattern.endswith(" *"):
            resources.append(pattern + ">*")
            if pattern in OUTPUT_OPTION_COMMANDS:
                resources.extend(pattern + mark + "*" for mark in OUTPUT_OPTION_MARKS)
    return [permission_rule("shell", resource, effect) for resource in resources]


def utility_projection(utility: dict) -> str:
    grants = {key: "allow" if key in utility["allowed_tools"] else "deny" for key in UTILITY_TOOL_KEYS if key != "bash"}
    permissions = [permission_rule(action, "*", effect) for action, effect in tool_grants(grants) if effect == "deny"]
    # A last shell rule on "*" hides the shell tool; any later rule leaves it visible.
    permissions.append(permission_rule("shell", "*", "deny"))
    if utility["allowed_commands"]:
        permissions.extend(permission_rule("shell", command, "allow") for command in utility["allowed_commands"])
        permissions.extend(file_write_rules(utility["allowed_commands"], "deny"))
        permissions.extend(permission_rule("shell", pattern, "deny") for pattern in STASH_DENIALS)
    minutes, seconds = divmod(utility["time_seconds_max"], 60)
    duration = f"{minutes} minutes" if seconds == 0 else f"{utility['time_seconds_max']} seconds"
    commands = ", ".join(f"`{command.removesuffix(' *')}`" for command in utility["allowed_commands"])
    body = UTILITY_BODY_TEMPLATES[utility["id"]].format(duration=duration, git_commands=commands, law_boundary=UTILITY_LAW_BOUNDARY, git_read_guidance=UTILITY_GIT_READ_GUIDANCE, text_search=TEXT_SEARCH).rstrip()
    return f"""---
description: Concord {utility['id']} utility — {utility['purpose']}
mode: subagent
hidden: true
permissions:
{chr(10).join(permissions)}
---

# concord-{utility['id']}

{utility['purpose']}

## Execution

Execute the assigned work without progress updates or direct operator
questions. Return one final result in the required format, never a plan or
promise of further work. When blocked, report the exact blocker and missing
evidence through that format; do not invent fields or a second reporting channel.

{body}
"""


def load_primary_profiles(manifest: dict, path: Path = PRIMARY_PROFILES) -> dict:
    profiles = json.loads(path.read_text())
    schema = json.loads(PRIMARY_PROFILES_SCHEMA.read_text())
    schema_validate(profiles, schema, schema, "primary_profiles")
    if tuple(profile["id"] for profile in profiles["profiles"]) != PRIMARY_PROFILE_IDS + STEP_HELPER_IDS:
        raise ValueError("profile registry must contain the closed ordered primary and step-helper set")
    utilities = {f"concord-{entry['id']}" for entry in manifest["utilities"]}
    known = set(concord_tool_ids())
    helpers = {profile["id"]: profile for profile in profiles["profiles"] if profile["id"] in STEP_HELPER_IDS}
    for profile in profiles["profiles"]:
        expected_mode = "subagent" if profile["id"] in STEP_HELPER_IDS else "primary"
        if profile.get("mode", "primary") != expected_mode:
            raise ValueError(f"profile {profile['id']} must declare mode {expected_mode}")
        if set(profile["denied_concord_tools"]) - known or set(profile["tools"]) & known:
            raise ValueError(f"primary profile {profile['id']} has misplaced or unknown Concord tools")
        if profile["id"] in STEP_HELPER_TASKS:
            if "skills" not in profile:
                raise ValueError(f"step helper {profile['id']} must declare skills")
            for skill in profile["skills"]:
                if not (ROOT / "skills" / skill / "SKILL.md").is_file():
                    raise ValueError(f"step helper {profile['id']} names unknown skill {skill}")
            task = profile["task"]
            allowed = {"concord-explore", "concord-lookup"} | STEP_HELPER_TASKS[profile["id"]]
            if (not task or task[0] != {"pattern": "*", "action": "deny"}
                    or any(rule["action"] != "allow" for rule in task[1:])
                    or {rule["pattern"] for rule in task[1:]} != allowed):
                raise ValueError(f"step helper {profile['id']} must grant exactly its allowed tasks")
        elif "concord_work_transition" in profile["denied_concord_tools"]:
            if any(rule["action"] == "allow" and rule["pattern"] not in utilities for rule in profile["task"]):
                raise ValueError(f"primary profile {profile['id']} may allow only coordinator utilities")
        if "edit" in profile and set(profile["tools"]) & {"edit", "write", "patch", "apply_patch"}:
            raise ValueError(f"primary profile {profile['id']} has both path-scoped and tool-wide edit grants")
        if not (ROOT / profile["role_source"]).is_file():
            raise ValueError(f"missing role source: {profile['role_source']}")
    # Every step helper can load the skills named by its shared conduct.
    instructions = ROOT / ".concord/instructions"
    shared_conduct = [STEP_HELPER_BOUNDARY, *(
        (instructions / name).read_text(encoding="utf-8") for name in install.INSTRUCTION_FILES
    )]
    for helper, profile in helpers.items():
        sources = [*shared_conduct, *editing_conduct(helper)]
        conduct_skills = {
            skill
            for source in sources
            for skill in re.findall(r"`(concord-[a-z0-9-]+)`", source)
            if (ROOT / "skills" / skill / "SKILL.md").is_file()
        }
        for skill in sorted(conduct_skills - set(profile["skills"])):
            raise ValueError(f"step helper {helper} missing shared conduct skill {skill}")
    # Structural cross-contract invariant: a template's helper can load its step skill.
    templates = json.loads(WORKFLOW_TEMPLATES.read_text())
    for workflow in templates["types"]:
        for step in workflow["steps"]:
            helper, skill = step.get("helper"), step.get("skill")
            if helper in helpers and skill and skill not in helpers[helper]["skills"]:
                raise ValueError(f"workflow {workflow['id']} step {step['id']}: helper {helper} missing skill {skill}")
    return profiles


# OpenCode 2.4.1 names the bash and task tools shell and subagent, and checks
# its write and patch tools against the edit action.
V2_ACTIONS = {"bash": "shell", "task": "subagent", "write": "edit", "patch": "edit", "apply_patch": "edit"}


def action_name(name: str) -> str:
    return V2_ACTIONS.get(name, name)


def tool_grants(grants: dict[str, str]) -> list[tuple[str, str]]:
    """Project tool-wide grants to one effect per V2 action, in first-seen order."""
    effects: dict[str, str] = {}
    for tool, effect in grants.items():
        action = action_name(tool)
        if effects.setdefault(action, effect) != effect:
            raise ValueError(f"tool grants give the {action} action both {effects[action]} and {effect}")
    return list(effects.items())


def permission_rule(action: str, resource: str, effect: str) -> str:
    return "  - " + json.dumps({"action": action, "resource": resource, "effect": effect})


def editing_conduct(role: str) -> list[str]:
    if role not in {"Concord", "concord-implement", "concord-design", "concord-review"}:
        return []
    instructions = ROOT / ".concord/instructions"
    return [
        (instructions / name).read_text(encoding="utf-8").rstrip("\n")
        for name in install.EDITING_INSTRUCTION_FILES
        if role == "Concord" or name != "editing/repository-mode.md"
    ]


def primary_projection(profile: dict, role_source: str) -> str:
    lines = ["---", f"description: {json.dumps(profile['description'], ensure_ascii=False)}", f"mode: {profile.get('mode', 'primary')}", "permissions:"]
    lines.extend(permission_rule(action, "*", effect) for action, effect in tool_grants(profile["tools"]) if action != "skill" or "skills" not in profile)
    if "skills" in profile:
        lines.append(permission_rule("skill", "*", "deny"))
        lines.extend(permission_rule("skill", skill, "allow") for skill in profile["skills"])
    for key in ("edit", "bash", "task"):
        if key not in profile:
            continue
        lines.extend(permission_rule(action_name(key), rule["pattern"], rule["action"]) for rule in profile[key])
        if key == "bash":
            default = profile[key][0]
            if default["pattern"] == "*":
                allowed = [rule["pattern"] for rule in profile[key] if rule["action"] == "allow"]
                lines.extend(file_write_rules(allowed, default["action"]))
            lines.extend(permission_rule("shell", pattern, "deny") for pattern in STASH_DENIALS)
    lines.extend(permission_rule(tool, "*", "deny") for tool in profile["denied_concord_tools"])
    lines.extend(["---", "", role_source.rstrip("\n")])
    if profile["id"] in PRIMARY_PROFILE_IDS:
        lines.extend(["", PRIMARY_CONDUCT.read_text(encoding="utf-8").rstrip("\n")])
    if profile["id"] in STEP_HELPER_IDS:
        lines.extend(["", STEP_HELPER_BOUNDARY, "", TEXT_SEARCH])
    for conduct in editing_conduct(profile["id"]):
        lines.extend(["", conduct])
    return "\n".join(lines) + "\n"


PRIMARY_PROFILE_REFUSAL_BOUNDARIES = {
    "Concord-Master": "this coordination profile holds no Concord tool that writes work state; the child Concord agent owns managed work",
    "Concord-Planner": "this research and planning profile holds no Concord tool that writes work state; start or advance managed work from Concord",
    "concord-review": "this native review helper holds no Concord tool that writes work state; return findings and uncommitted repairs to the caller",
    "concord-verify": "this native test-only helper holds no Concord tool that writes work state; return test results and completed-CI findings to the caller",
    "concord-implement": "this native implementation helper holds no Concord tool that writes work state; return uncommitted changes and check results to the caller",
    "concord-design": "this native design helper holds no Concord tool that writes work state; return uncommitted changes, versioned preview material and check results to the caller; UI/UX approval stays with the operator",
    "concord-research": "this native research helper holds no Concord tool that writes work state; return cited findings, uncertainty and gaps to the caller",
}
UTILITY_REFUSAL_BOUNDARY = "this Concord utility holds no Concord tool access: its declared tool set is its complete tool surface"


def shell_check_roles(profiles: dict, manifest: dict) -> dict:
    """Return the agents whose whole shell commands the adapter checks (CD-0149 D5)."""
    def words(pattern: str) -> list[str]:
        if not re.fullmatch(r"(?:[A-Za-z0-9._/-]+ )+\*", pattern):
            raise ValueError(f"shell check needs plain words followed by ' *', not {pattern!r}")
        return pattern.split()[:-1]

    roles = {f"concord-{entry['id']}": {"mode": "refuse", "allowed": [words(command) for command in entry["allowed_commands"]]}
             for entry in manifest["utilities"] if entry["allowed_commands"]}
    for profile in profiles["profiles"]:
        rules = profile.get("bash", [])
        if rules and (rules[0]["pattern"], rules[0]["action"]) == ("*", "ask"):
            roles[profile["id"]] = {"mode": "ask", "allowed": [words(rule["pattern"]) for rule in rules if rule["action"] == "allow"]}
    return roles


def primary_ts_projection(profiles: dict, manifest: dict) -> str:
    roles = {}
    for profile in profiles["profiles"]:
        if profile["denied_concord_tools"] and profile["id"] not in PRIMARY_PROFILE_REFUSAL_BOUNDARIES:
            raise ValueError(f"primary profile {profile['id']} declares no refusal boundary")
        roles[profile["id"]] = {"boundary": PRIMARY_PROFILE_REFUSAL_BOUNDARIES.get(profile["id"], ""), "tools": profile["denied_concord_tools"]}
    for entry in manifest["utilities"]:
        roles[f"concord-{entry['id']}"] = {"boundary": UTILITY_REFUSAL_BOUNDARY, "tools": concord_tool_ids()}
    return ('// Code generated by scripts/generate-agent-profiles.py; DO NOT EDIT.\n'
            'export const roleDeniedConcordTools: Readonly<Record<string, { readonly boundary: string; readonly tools: readonly string[] }>> = '
             + json.dumps(roles, ensure_ascii=False, indent=2) + '\n'
            'export const shellCheckRoles: Readonly<Record<string, { readonly mode: "refuse" | "ask"; readonly allowed: readonly (readonly string[])[] }>> = '
             + json.dumps(shell_check_roles(profiles, manifest), ensure_ascii=False, indent=2) + '\n')


def validate_agent_inventory(agents: Path, outputs: dict[Path, str]) -> None:
    unexpected = sorted(set(agents.glob("*.md")) - outputs.keys())
    if unexpected:
        raise ValueError("unprojected agent definitions: " + ", ".join(path.name for path in unexpected))


# Budgets are the measured standing bytes plus 3% headroom, rounded up.
def standing_loads(profiles: dict, manifest: dict, outputs: dict[Path, str]) -> dict:
    table = json.loads(module.PUBLICATION_BYTES.read_text(encoding="utf-8"))
    surface = json.loads(module.MANIFEST.read_text())
    host_surface = json.loads(module.HOST_MANIFEST.read_text())
    direct = module.publication_tool_names(surface, host_surface)
    on_demand = {tool["id"] for tool in surface["tools"] if tool["exposure"] == "on_demand"}
    module.validate_publication_bytes(table, direct)
    tools = table["tools"]
    shared = {"AGENTS.md": len((ROOT / "AGENTS.md").read_bytes())}
    for name in install.INSTRUCTION_FILES:
        path = ROOT / ".concord/instructions" / name
        shared[f"instructions/{name}"] = len(path.read_bytes())
    loads = {}
    entries = [(profile["id"], profile, (direct | on_demand) - set(profile["denied_concord_tools"]))
               for profile in profiles["profiles"]]
    entries += [(f"concord-{utility['id']}", utility, set(utility["allowed_tools"]) & (direct | on_demand))
                for utility in manifest["utilities"]]
    for name, entry, exposed in entries:
        text = outputs[ROOT / f".opencode/agents/{name}.md"]
        body = text.split("\n---\n", 1)[1].strip()
        parts = {"profile": len(body.encode("utf-8")), **shared,
                 **{f"tool/{tool}": tools[tool] for tool in sorted(exposed & direct)}}
        if exposed & on_demand:
            parts["namespace/concord"] = table["on_demand_namespace_bytes"]
        loads[name] = {"bytes": sum(parts.values()), "budget": entry["standing_load_budget_bytes"],
                       "contributors": parts}
    return loads


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--report-load", action="store_true", help="print standing-load byte breakdown without writing")
    args = parser.parse_args()
    try:
        manifest = load_manifest()
        profiles = load_primary_profiles(manifest)
        outputs = {ROOT / "adapter/opencode/generated-primary-profiles.ts": primary_ts_projection(profiles, manifest)}
        for profile in profiles["profiles"]:
            outputs[ROOT / f".opencode/agents/{profile['id']}.md"] = primary_projection(profile, (ROOT / profile["role_source"]).read_text())
        for utility in manifest["utilities"]:
            outputs[ROOT / f".opencode/agents/concord-{utility['id']}.md"] = utility_projection(utility)
        validate_agent_inventory(ROOT / ".opencode/agents", outputs)
        loads = standing_loads(profiles, manifest, outputs)
        if args.report_load:
            print(json.dumps(loads, ensure_ascii=False, indent=2))
        offenders = []
        for name, load in loads.items():
            if load["bytes"] > load["budget"]:
                largest = sorted(load["contributors"].items(), key=lambda item: (-item[1], item[0]))[:3]
                detail = ", ".join(f"{key}={value}" for key, value in largest)
                offenders.append(f"{name}: {load['bytes']} bytes, budget {load['budget']} bytes; largest: {detail}")
        if offenders:
            raise ValueError("\n".join(offenders))
        if args.report_load and not args.check:
            return 0
        for path, text in outputs.items():
            if args.check:
                if not path.is_file() or path.read_text() != text:
                    raise ValueError(f"generated profile drift: {path.relative_to(ROOT)}")
            else:
                path.write_text(text)
    except (OSError, ValueError) as exc:
        parser.exit(1, f"agent profile generation failed: {exc}\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
