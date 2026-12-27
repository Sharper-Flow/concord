---
{
  "id": "CD-0063",
  "title": "Concord ships an always-on operator conduct corpus",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "agent-adapter",
  "applies_to_domain_ids": []
}
---
# CD-0063: Concord ships an always-on operator conduct corpus

- **Status:** Accepted
- **Date:** 2026-08-23
- **Scope:** Ownership and delivery of agent conduct rules for projects that
  install Concord; central installation with project-held pointers; the boundary
  between shipped conduct and repository engineering law; issues #409, #410, #413
- **Approval:** Operator accepted the drafted decision as written on 2026-08-23;
  the public record is
  [issue #410 comment](https://github.com/Sharper-Flow/concord/issues/410#issuecomment-5387585623)
- **Related:** CD-0043 (D1, D3),
  [`../specs/managed-development-authority.md`](../specs/managed-development-authority.md)
- **Preserves:** CD-0043 D1 as amended by CD-0246; the skill admission boundary
  under CD-0043 D3

## Context

Concord agents run under host instruction the project does not author. An agent
at this repository receives its agent definition, the
repository `AGENTS.md`, the operator's global `AGENTS.md`, and every file the
operator lists in `instructions[]`. Measured here, 641 of those lines are
injected and bound to nothing, and 124 of them instruct behaviour this
repository forbids.

Two properties of the host make this unfixable from inside a project.
`instructions[]` concatenates across configuration layers and the schema offers
no negation, so a project can add instruction but never remove it. Agent
definitions carry no instruction field, so an agent cannot scope what reaches
it either.

Shared Concord-authored conduct needs an explicit installed instruction path to
reach host sessions. Merely storing its source does not load it.

## Decision

### D1. Concord owns agent conduct, not agent methodology

Conduct is how an agent addresses the operator and what it must establish
before it asserts. Ask one question at a time; when the operator directs
questions to Linear, one comment may carry one step's independent questions
([workflow-engine-contract §8.1](../specs/workflow-engine-contract.md#81-operator-decisions-stay-in-conversation)).
Write so the question stands alone. Verify before claiming a thing is done.
Remove now what an approved plan retires. These hold for any project, need no
host tooling, and change rarely.

Methodology remains what CD-0043 D1 made it: how a reviewer chooses what to
look at, how a verifier chooses which commands constitute proof. Procedure that
depends on a host's tools, models, or configuration stays host-owned and
unshipped. A portable engineering method ships under
[CD-0246](CD-0246-concord-ships-portable-engineering-methods.md) as a skill,
not in this always-on corpus.

The distinction is portability. Conduct that names no tool and no repository is
correct wherever Concord is installed. Host-specific procedure is host-coupled
by construction, and shipping it would make Concord the owner of prose it cannot
verify.

### D2. The installation is central; a project holds pointers

Concord installs its agent definitions, its skills, and its conduct corpus once,
under the versioned data root. A consuming project stores a reference, never a
copy. One installed version is the single source for every Concord project on
the machine.

The three surfaces reach a session differently, and the difference is not
cosmetic.

Skills take a configured path list, so a pointer is native. They load on demand
through the `skill` tool, with only a name and description in the prompt until
an agent chooses the body, so a skill visible outside a Concord project costs
nothing. The installer already registers this path and continues to.

Instructions accept absolute paths, so a pointer is native here too. They load
unconditionally, so this surface is registered per project rather than globally.
A relative entry resolves by walking up from the project and yields nothing when
absent; an absolute entry always loads. Only the project-scoped registration
keeps an always-on corpus out of unrelated projects.

The always-on corpus carries conduct every agent needs. Conduct only primary
sessions perform ships in the generated primary profiles and loads for those
agents unconditionally. Conduct on changing a Product ships in the generated
profiles of the agents that act on it and loads for them unconditionally: change
and completion conduct for agents that edit or judge edits, and repository-mode
conduct for agents that commit. Its source ships in the corpus's `editing` folder,
outside the registered pattern. The always-on corpus tells an agent whose profile
lacks one of these parts to read it there before an action that part governs.

Agents have no path key. They are discovered from fixed directories or
redirected wholesale by environment, so no per-project pointer exists. The
installer places generated definitions in the central OpenCode agents directory.
Ownership covers only the files recorded in the installer manifest, not that directory
or every Concord-named file. An agent definition is inert until
invoked by name, so central visibility carries none of the always-on leakage
that governs instructions.

`skills/` admits skills that operate Concord-defined structure under
[CD-0245](CD-0245-concord-ships-release-versioned-portable-skills.md) D1.
A shipped skill uses this installation route and is versioned by the release
under CD-0245 D2. A skill may also carry a portable engineering method under
CD-0246 D3; host-specific lane procedure stays host-owned under CD-0043 D1.

### D3. The corpus is authored, never copied

Rules are written for this corpus in Concord's own voice. Existing host rule
files are not admissible as source: they carry dated identifiers from private
prior history, and they name tooling that will not exist for a consumer
who installs Concord. Both are barred by the repository content rules.

A rule enters the corpus only if it is true without reference to a tool, a
machine, or a private prior system.

### D4. Conduct ships; repository law stays

`AGENTS.md` keeps what is specific to building Concord — the store connection
invariant, Go style, generated artifacts, knowledge closure, and the
prohibitions. It does not restate a shipped rule, and the corpus does not
restate repository law. One rule has one home.

### D5. The host loads conduct

The installed conduct corpus reaches agents through the host's instruction
loading path. Primary-only conduct reaches primary sessions through their
generated profiles. Concord records no dispatch provenance manifest and does
not attest which conduct a native Task subagent loaded (CD-0242 D6).

### D6. User customization stays outside shipped definitions

Concord replaces its generated agent definitions from the verified release on
upgrade. User model choices, tool configuration, permission additions, and
instructions belong in host-owned OpenCode configuration and instruction files,
not in edits to those definitions. Install, upgrade, repair, and uninstall
preserve those user configuration keys and instruction-file bytes. Only Concord's
own registrations are added or removed from a shared configuration file.

The host's native merge rules determine the effective agent. Global JSON agent
settings supply fields omitted by the shipped definition, such as model routing.
The markdown body replaces a same-name global JSON prompt, and its permission
rules can override global permission settings. Machine-wide agent overrides
live in the host's home-level `~/.opencode/opencode.json[c]`, which the host loads
after the generated markdown and project configuration. A release that adds a
competing model, tool setting, or permission value cannot replace the user's
same-key machine value. That file holds agent settings only; extra instructions
stay in files listed in the global configuration's `instructions[]`, and no
agent markdown is copied into the home-level directory.

Project `.opencode/opencode.json[c]` agent settings provide a project-only layer
after the global definitions and before the machine overrides. `instructions[]`
composes user instruction files alongside the shipped prompt rather than
replacing it. Concord adds no separate overlay store or merge algorithm, and
never writes or removes anything under `~/.opencode/` unless the operator links
the home directory itself as a project.

The installer never adopts, rewrites, or prunes an unmanaged agent file. If a
release introduces a name already used by a host-owned file, installation
refuses without changing that file. Modified managed definitions likewise
refuse rather than silently discarding edits; the operator moves additions to
the user layer and restores the shipped definition before retrying.

## Consequences

- A Concord project receives the corpus by reference. Upgrading the installation
  changes every project at once, with no per-project edit.
- A project that is not a Concord project receives no corpus instruction,
  because the always-on surface is registered per project rather than globally.
  Invoking a centrally installed primary profile loads its primary-only conduct.
- Corpus content is fixed per release under the data root and reproducible from
  the artifact.
- Pointers must survive an upgrade. Referencing a version-pinned path would
  break every project on release, so the installer owns a stable path and
  repairs it. `install.py` rejects a redirected skills path today, and that
  guard must be revisited rather than removed.
- The installer manages its manifest-listed central agent files and its
  registrations in each consuming project's configuration. Uninstall reverses
  those changes, not user agent settings or user instructions, and a project
  that outlives the installation degrades to no conduct rather than a dangling
  reference.
- Operator instruction that contradicts the corpus still loads, because the
  configuration can only add instruction and never remove it. The corpus
  competes on clarity, not authority, and this decision does not claim
  otherwise.
- Conduct changes ship on the release cadence rather than immediately.

## Rejected alternatives

**Register the corpus globally.** One edit covers every project. Rejected
because always-on instruction would reach projects that do not use Concord and
never consented to it. Scope is the requirement, not reach.

**Populate `skills/` with the corpus.** The delivery rail is already built and
registered. Rejected because skills load on demand, so a conduct rule would
apply only when an agent elected to read it, which is the opposite of what
conduct means.

**Copy the corpus into each project.** Visible beside the code it governs and
reviewable in place. Rejected because copies drift from the installed version
and reintroduce the per-project maintenance this decision removes.

**Copy the operator's existing rule corpus.** Rejected under D3. It would import
private prior history and host tool coupling into a public release.

## Verification

- `scripts/test-generate-agent-profiles.py` (`ProfileTests.test_editing_conduct_reaches_only_the_profiles_that_need_it`)
  checks which profiles receive editing conduct and that each receives it once (D2).
- `scripts/test-installer.py` (`InstallerTests.test_editing_conduct_installs_without_matching_the_registered_pattern`)
  checks that editing sources install and appear in the version manifest without
  falling under the registered project glob (D2).

- `scripts/test-installer.py` (`InstallerTests.test_install_links_each_existing_worktree_to_the_conduct_corpus`)
  checks the project instruction pointer, and
  `InstallerTests.test_uninstall_preserves_jsonc_comments_in_worktree_config`
  checks its removal while preserving user configuration (D2).
- `scripts/test-installer.py` (`InstallerTests.test_install_places_instructions_and_agents_in_version_tree_and_manifest`
  and `InstallerTests.test_uninstall_removes_central_agents_and_current_symlink`)
  checks central agent placement and removal (D2).
- `scripts/test-installer.py` (`InstallerTests.test_upgrade_switches_stable_root_without_rewriting_project`)
  checks that an upgrade moves the stable pointer without rewriting the project (D2).
- `scripts/test-installer.py` (`InstallerTests.test_project_never_linked_has_no_config`)
  checks that an unlinked project receives no project configuration. The host
  owns instruction loading and its behavior outside a linked project (D2, D5).
- `scripts/test-installer.py` (`InstallerTests.test_user_agent_layers_survive_upgrade_repair_and_uninstall`)
  checks user configuration, instruction bytes, and unrelated agents across
  those operations (D6). The host owns effective agent resolution; the test's
  optional real-host probe exercises that resolution when configured.
- `scripts/test-generate-agent-profiles.py`
  (`ProfileTests.test_primary_conduct_reaches_primary_profiles_only` and
  `ProfileTests.test_profiles_retain_source_and_permissions`) checks that each
  generated primary profile carries the primary conduct once and no step helper
  or utility does (D2, D5). `scripts/generate-agent-profiles.py --check` holds
  the generated profiles byte-equal to their role and conduct sources.
