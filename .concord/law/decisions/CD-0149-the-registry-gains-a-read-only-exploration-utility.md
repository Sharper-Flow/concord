---
{
  "id": "CD-0149",
  "title": "The registry gains a read-only exploration utility",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "agent-contract",
  "applies_to_domain_ids": []
}
---
# CD-0149: The registry gains a read-only exploration utility

- **Status:** Accepted
- **Date:** 2026-09-14
- **Scope:** The closed utility registry; generated utility tools and bodies;
  the installer agent file list; issue Add a read-only exploration utility to
  the agent registry
- **Approval:** The operator approved this bounded registry change.
- **Related:** CD-0045, CD-0242
- **Preserves:** The utility distinction from workflow proof and fail-closed
  host tool and command permissions

## Context

Repository exploration needs read and search tools. It also needs a small
read-only Git command set for history and diff questions. Exploration returns
plain text to its parent. It does not carry a packet, report schema, evidence
obligations, Concord state authority, or nested Task capability.

## Decision

### D1. The utility definition owns its tool allowance

Each utility declares `allowed_tools` beside its allowed bash commands and wall-
time cap. The generator projects every known host tool as enabled only when its
name appears in that allowance. Unknown tool names fail generation.

The `explore` utility allows `bash`, `read`,
`glob`, `grep`, and `execute`. Edit, write, patch, task, web, Concord, and other
tools remain disabled for `explore`. With the shell command check in D5, this
keeps it from changing a repository file or recording Concord state, within the
limits D5 states.

`execute` reaches the host tool interpreter, which carries the search tools
exploration needs. The host configures what else that interpreter exposes, and
this registry cannot narrow it. The read-only guarantee this record makes
therefore covers the repository and Concord state. It does not cover every host
tool an operator connects.

### D2. The generator owns one body template per utility

The manifest owns utility facts that other projections consume. The generator
owns the body prose because no second consumer needs to parse that prose. The `explore` body
requires a bounded question, read and search steps, and a plain-text facts
packet: observed facts with source `path:line`, relevant counts with their
populations, historical commit identifiers, and explicit unknowns. It
prohibits inferred root causes, diagnoses, and repair recommendations. The
parent coordinator owns diagnosis.

### D3. The registry admits `explore` v1

The utility has purpose `Inspect a repository and return bounded source-backed
findings.` Its bash allowance is `git diff *`, `git log *`, `git show *`, `git
status *`, `git ls-files *`, and `git rev-parse *`. Its wall-time cap is 600
seconds. It has no packet, report schema, or evidence obligation.

### D4. Utility output stays outside workflow proof

The host definition keeps coordinator utility permissions. A utility
returns text to its parent and cannot record workflow state,
start a nested Task, or supply a step's review or verification evidence. The generated agent remains
hidden from the operator agent cycle.

### D5. The adapter checks the whole shell command

An allowed read command must not let `concord-explore` or `concord-advisor`
write a file or start another program, and must not let `Concord-Planner` do so
without the operator's approval. This is the protection a change must preserve,
within the limits at the end of this section. The rest of this section is how
Concord provides it.

OpenCode decides on parts of a shell command, so a permission rule for a read
can also admit a write. The adapter therefore checks each complete shell command
from these three agents before it runs, including a command scheduled through
the host's automation tool.

A command passes when the check can read it as plain commands, each is on that
agent's allowed list, no Git command uses an option that writes output to a
file, opens the help viewer or checks a signature, and no `gh` command uses the
option that opens a browser. Otherwise the adapter refuses the command for
`concord-explore` and `concord-advisor`, and asks the operator for
`Concord-Planner`. One plain command outside the planner's list goes to the
host's own permission rules, which ask or deny; when the host would not judge
the whole command, the adapter asks instead.

The generated permission rules that refuse file writes remain, for a host where
the adapter did not load.

The check judges command text. It does not cover programs that the Git or shell
configuration on the host runs during an allowed read, files Git or `gh`
maintains for itself, such as Git's index or gh's cache, or other host tools. It
is not a sandbox.

## Consequences

- The manifest digest moves, and all generated projections regenerate.
- The installer ships `concord-explore.md` with the existing utility and primary
  definitions.
- The adapter receives a typed utility entry without a new dispatch path.
- A future utility must add a manifest allowance and a generator body template.
- Host tool exposure is not contract-declarable. A utility that allows `execute`
  inherits whatever the host connects, so the manifest states the allowance and
  the host owns the reachable set.

## Verification

- `scripts/check-agent-contracts.py` validates the registry and adapter
  projection (D1, D3).
- `scripts/test-generate-agent-profiles.py` checks that projected utility
  tool grants follow the declared allowances, declared shell commands are
  allowed, and `git stash` is denied. It also checks refusal of selected
  mutating and nested-task tool allowances (D1, D3).
- Review checks the exploration body and the utility's exclusion from workflow
  proof (D2, D4). Host review checks effective tool access and the host-owned
  interpreter exposure (D1).
- `adapter/opencode/shell-check.test.ts` checks which shell commands pass, are
  refused or are asked for each checked agent, including a scheduled command,
  and that other tools and agents are untouched (D5).
- `adapter/opencode/v2-registration.test.ts` checks that the plugin registers
  the check before tool execution, and
  `scripts/test-generate-agent-profiles.py` checks that the checked agents and
  their allowed commands come from the manifests (D5).
