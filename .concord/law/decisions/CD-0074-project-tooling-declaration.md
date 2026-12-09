---
{
  "id": "CD-0074",
  "title": "A project declares its ready tooling as a validated manifest",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "repository-verification",
  "applies_to_domain_ids": []
}
---
# CD-0074: A project declares its ready tooling as a validated manifest

- **Status:** Accepted
- **Date:** 2026-08-25
- **Scope:** Per-project declaration of configured quality tooling;
  `.concord/tooling.v1.json`; [`contracts/project-tooling.v1.schema.json`](../../../contracts/project-tooling.v1.schema.json);
  `scripts/check-project-tooling.py`; issue #510
- **Approval:** Operator approved the surface and its boundary in the session
  that opened issue #510 on 2026-08-25; the merged pull request is the public
  record.
- **Related:** CD-0040 (D6), CD-0043 (D1),
  CD-0055 (D1), [`../../docs/capability-placement.md`](../../docs/capability-placement.md) §3–§4
- **Preserves:** CD-0043 D1's host-owned methodology boundary; CD-0040 D6's
  probe-family limit

## Context

An agent entering a Concord-managed project cannot tell which quality tools,
scanners, and check commands are already configured there. It rediscovers them
by reading `AGENTS.md` prose, guessing, or not at all. The infrequent tools
lose worst: a scanner that is configured but deliberately kept out of CI is
invisible, so it never gets used.

A Project locator alone does not declare configured tools or sanctioned check
commands. An agent needs that declaration before choosing verification.

## Decision

### D1. One hand-authored manifest per project holds the intent

`.concord/tooling.v1.json` declares, per tool: an `id`, a `purpose`, the
`invocation` an agent runs, a required cost `tier`, optional `cost_hint`,
optional `config_path`, optional `automation_path`, and optional `notes`.
These fields are hand-authored because
they have no upstream source to drift from. The
invocation and the sanctioned entry point are exactly the facts a filesystem
read cannot produce: both `go test ./...` and `bin/oc-test` work in this
repository, and only intent says which one is sanctioned.

### D2. Every derived claim is proved at check time

`scripts/check-project-tooling.py` validates the manifest on every CI run,
wired through `scripts/check-json.py`. It rejects unknown fields, bad tiers,
duplicate ids, duplicate JSON keys, unsafe paths, text made only
from JSON whitespace, and multiline invocations. Text bounds count raw string
length, matching JSON Schema. It proves that `config_path` and
`automation_path` resolve to
regular files inside the repository. It rejects symlink escapes, including a
manifest symlink that resolves outside the repository. It does not inspect
automation file contents. A missing manifest is a finding, not a vacuous pass.
Deleting the declaration must be a visible decision.

Concord publishes and checks
`contracts/project-tooling.v1.schema.json` as the owner of the contract. An
adopting project needs only `.concord/tooling.v1.json` and any files that its
entries reference. It does not need to vendor the schema.

### D3. The manifest carries facts, never methodology

CD-0043 D1 excludes lane methodology from durable state, and this record keeps
that boundary intact. "`gosec` is configured, invoked as `gosec ./...`,
on-demand, slow" is a fact about a tool and belongs in the manifest. "Run `gosec`
before reviewing crypto changes" is methodology and stays host-owned. The
manifest states what a tool is and how it is invoked; it never states when an
agent should choose it.

### D4. No new probe family

CD-0040 D6 restricts core execution to the accepted Git probes. The checker
performs file reads only: manifest JSON and referenced path resolution. Concord
never executes a declared tool to test availability,
because the commands come from repository content and executing them is a new
probe family with security semantics this record does not open. Host
availability, if ever needed, arrives as an attributed report from an
authenticated trusted client under CD-0040 D6's existing channel.

### D5. Cost and automation pointers do not select tools

The required `tier` (`fast`, `standard`, or `slow`) describes cost, not when
an agent should select a tool. An optional bounded `cost_hint` adds an estimate
or limit without changing the cost classification.
An optional `automation_path` is an informational repository-relative pointer.
The checker proves only safe file resolution. It does not parse the file, infer
tool-selection policy, or use CI text as authority.

## Consequences

- Every Concord-managed project may carry the manifest; this repository
  dogfoods it with six entries, including `bin/oc-test` as the sanctioned local
  entry.
- The schema documents shape; the checker enforces shape plus resolution,
  because safe filesystem resolution is inexpressible in JSON Schema.
- Adding a tool is a reviewed edit plus a passing check. Removing a tool's
  configuration without updating the manifest fails
  `check-project-tooling.py`.
- Other projects adopt the surface by committing the manifest and any files it
  references. They do not need to vendor Concord's published schema. The
  checker has no dependencies beyond the standard library.

## Rejected alternatives

**A generated inventory projected from the repository.** Reading CI workflows
and config files to synthesize the list was rejected: CI excludes infrequent
tools by design, and a generated artifact would restate what the declaration
plus its check already prove. The hand-authored fields are intent with no
upstream source, so generation has nothing to generate from.

**A probing inventory that executes each tool.** Rejected under CD-0040 D6:
running repo-named binaries is a new core probe family, and it answers a
question ("is it installed on this host") the manifest deliberately does not
ask.

**Storing the declaration in the Product database or the lane packet.** No
consumer requires the manifest inside durable state today; any agent can read
the committed file. Revisit with a concrete second consumer under the
capability-placement rubric, which would also require packet schema movement
that CD-0043 explicitly avoided.

**Delegating the surface to `AGENTS.md` prose.** Rejected because prose cannot
be structurally validated, drifts silently, and is already pointer-only by
`scripts/check-agents-md.py`.

## Verification

- `scripts/test-project-tooling.py`'s `ProjectToolingTests` checks the manifest
  contract: `test_schema_free_valid_adoption_passes`,
  `test_missing_manifest_is_a_finding`, `test_unknown_tool_field_is_reported`,
  `test_bad_tier_is_reported`, `test_duplicate_tool_id_is_reported`,
  `test_duplicate_json_keys_are_rejected`,
  `test_text_fields_reject_whitespace_only_values`,
  `test_text_lengths_count_raw_characters`,
  `test_invocation_must_be_a_single_line_without_controls`, and
  `test_schema_matches_checker_contract` (D1, D2).
- The same suite's `test_manifest_symlink_escape_is_reported`,
  `test_config_path_symlink_escape_is_reported`,
  `test_automation_path_symlink_escape_is_reported`,
  `test_path_lexical_constraints_are_reported`,
  `test_unresolvable_file_paths_are_reported`,
  `test_resolvable_file_paths_pass`, and `test_file_paths_reject_directories`
  check safe file resolution (D2, D5).
- `ProjectToolingTests.test_cadence_is_rejected_as_methodology` checks that
  cadence is not a manifest field; review carries the boundary against
  methodology in free text and checks that the checker does not execute
  declared tools or inspect automation contents (D3–D5).
