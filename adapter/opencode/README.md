# Concord OpenCode adapter

The release installer owns adapter placement and version registration. Follow
the [installation guide](../../.concord/docs/installation.md) for release artifacts,
prerequisites, upgrade, and uninstall behavior.

The release installer registers the real `adapter-entry` directory under the
Concord data root in the host `plugins` array. Its `index.ts` pins and exports
the release plugin. The manifest’s `exposure` selects which definitions enter
the first provider request. The four read tools register directly with
`codemode: false` and keep the `request` wrapper. The three mutation tools
register in the `concord` Code Mode namespace as individual operations, or
actions for `workflow_action`. Find an entry by its full path with
`search({ query: "concord.<name>", limit: 1 })`, for example `concord.record_review`.
Each rule in the entry’s signature is an optional `never` property after the
field it describes. Do not send these properties. Each entry takes the
operation input directly;
the adapter restores the canonical operation and any fixed action ID. OpenCode
uses the canonical permission to filter the catalog, and the adapter checks the
same permission boundary before transport. Parse the authoritative envelope
from `content`. The host receives bounded measurement metadata under
[CD-0084 D2](../../.concord/law/decisions/CD-0084-tool-results-are-host-tool-results.md#d2-content-is-the-only-authoritative-envelope).
The standing-load budget assumes
Code Mode is available, as it is in the generated profiles. If host policy
denies `execute`, OpenCode offers otherwise permitted entries directly.
On that route OpenCode repairs malformed input first, including deleting unknown
fields, so Concord may not see the original call.

The adapter presents the registered client reference selected by
`CONCORD_CLIENT_REF`, defaulting to `opencode`. It reads no private signing key.
An incompatible core, malformed stdout, or a failed
transport returns a typed failure and does not guess an effect.

## Planning and recorded issue identity

Agents use the Linear MCP server for all planning reads and writes. Concord
owns managed execution, not an issue or Project mirror. Its binary makes no
Linear API call and holds no Linear credential.

The agent reads the issue key, UUID, and URL through Linear MCP.
The `capture` entry records them in the same transaction as the work
item. For a work item with no recorded link, or after the issue's URL changes,
the agent records them with the `issue_link_record` entry.
Concord stores that reported identity without remote confirmation. One issue
identity belongs to one work unit; a second claim refuses. Resume reports the
recorded key and URL. Read current issue state through Linear MCP.
See [CD-0213](../../.concord/law/decisions/CD-0213-linear-mcp-is-the-only-planning-authority.md).

## Operator bootstrap CLI

`concord --help` is the bounded operator usage surface. Every listed command
reads one strict JSON object from stdin and writes one bounded JSON result. The
hyphenated and two-word forms below are the complete command vocabulary; no
other aliases are accepted:

| Hyphenated form | Two-word form |
|---|---|
| `client-register` | `client register` |
| `client-show` | `client show` |
| `client-policy-update` | `client policy-update` |
| `client-policy-expand` | `client policy-expand` |
| `client-key-rotate` | `client key-rotate` |
| `client-revoke` | `client revoke` |
| `product-create` | `product create` |
| `project-create` | `project create` |
| `product-project-add` | `product project-add` |
| `project-locator-add` | `project locator-add` |
| `project-locator-update` | `project locator-update` |
| `project-locator-remove` | `project locator-remove` |

`invoke` uses only its single-word form. A first installation
normally registers the client, runs `product-create` (which atomically creates
the Product, its first Project, and their membership), then runs
`project-locator-add`. Each setup result includes `changed_refs` with the new
Product/Project version, so the next command can use the returned version
without maintaining a separate version counter. The adapter resolves the
current Project context, then performs `invoke`.

Run `concord --help` for the complete required field lists and accepted enum
values. Operator setup commands use these closed values:

- `stage_maturity`: `prototype`, `alpha`, `beta`, `production`, `deprecated`.
- `stage_audience_commitment`: `operator_only`, `limited`, `public`.
- Membership `role`: `primary` or `secondary`.
- Locator `kind`: `canonical_path` or `git_remote`.
- Client capabilities: `product_read`, `work_define`,
  `work_transition`, `work_relate`, or `cross_scope`.

### Authorize the primary agent names before activation

Before installing or activating a release with `Concord` and `Concord-Master`,
the operator must authorize the exact agent names on every trusted client
that will run them. Agent scope matches are case-sensitive. Installing an
agent definition does not grant its name authority.

Use the same database selection and data home as the affected adapter. Inspect
the current policy, add the needed names with the operator CLI, then inspect
the result. This example uses the default client `opencode` and authorizes
`Concord` and `Concord-Master`; replace the client reference when the host
uses another client. A client that will run only Concord needs only `Concord`.
A client that will run the optional `Concord-Planner` adds that exact name the
same way.

```sh
concord client-show <<'JSON'
{"client_ref":"opencode"}
JSON
concord client-policy-expand <<'JSON'
{"client_ref":"opencode","agent_scope":["Concord","Concord-Master"]}
JSON
concord client-show <<'JSON'
{"client_ref":"opencode"}
JSON
```

Do not activate the release or select a profile until the final read
reports an active client whose `agent_scope` includes each intended exact name.
Verify that the principal, capabilities, Product scope, Project scope, and all
previous agent names survive unchanged. Retain the before and after policy
revisions with the installation evidence. On a fresh installation, register
the intended names in the client's `agent_scope` before starting managed work.

The additive command preserves existing grants under
[TS5](../../.concord/law/specs/agent-call-context-contract.md#additive-trusted-client-policy-changes).
Removing retired names is a separate operator decision through the
full-statement `client-policy-update` command; it is not part of this expansion.
The installer does not modify trusted-client policy. This is an operator
installation prerequisite, not an automatic installer check or an authority
transfer to a Master. If it is skipped, managed calls remain refused.

## Database and host resolution

The authority database is outside a Project repository:

- `CONCORD_DB_PATH` selects an explicit database path, but Concord refuses an
  override inside a Git repository or worktree.
- Without the override, Concord uses
  `$XDG_DATA_HOME/concord/concord.db` when `XDG_DATA_HOME` is set; otherwise it
  uses `~/.local/share/concord/concord.db`.
- The database parent and file are created with restricted permissions.

Project host resolution is intentionally strict. The `directory` and `worktree`
must identify a real Git repository, and that repository must match a registered
Project locator. Register a `canonical_path` locator (or a matching `git_remote`)
before the adapter invokes a tool.

Each ordinary tool call reads the session's current directory through
`ctx.session.get({ sessionID })` and uses `location.directory` for
`project-resolve` and the call envelope. It does not use the
plugin's startup directory, cache a Project, or reconstruct a host URL.
A failed read or absent directory returns a typed no-effect
failure before core invocation. Host refusal messages remain visible.

## Verbatim first installation

The following synthetic example runs from a non-Git parent directory. The
public key is from the RFC Ed25519 test pair.

```sh
export CONCORD_DB_PATH="$HOME/.local/share/concord/concord.db"
mkdir -p workspace/concord-demo
git -C workspace/concord-demo init --quiet

printf '%s\n' '{"client_ref":"demo-client","key_id":"demo-key-1","principal_ref":"demo-operator","public_key":"11qYAYKxCrfVS/7TyWQHOg7hcvPapiMlrwIaaPcHURo=","capabilities":["product_read"],"product_scope":["demo-product"],"project_scope":["demo-project"],"agent_scope":["demo-agent"]}' | concord client-register
printf '%s\n' '{"product_id":"demo-product","display_name":"Demo Product","stage_maturity":"prototype","stage_audience_commitment":"operator_only","project_id":"demo-project","project_display_name":"Demo Repository","role":"primary"}' | concord product-create
printf '%s\n' '{"project_id":"demo-project","locator_id":"demo-path","kind":"canonical_path","value":"workspace/concord-demo","expected_version":1}' | concord project-locator-add
```

The three commands print one JSON result each. Use the `changed_refs` versions
from the Product result when composing later setup mutations; the example's
new Project version is `1`, so its locator mutation uses `expected_version: 1`.
`agent_scope` names the agents this client may present. It is fail-closed: an
agent absent from the scope is refused, and a client registered with an empty
scope authorizes none. Name each agent the adapter presents, which is the
OpenCode agent name, not its definition file name.

After installing the adapter, run an adapter tool from that repository. It
resolves the matching locator and scope, then invokes the tool after core
authorization.

## Native Tasks and coordinator outcomes

OpenCode 2.x exposes native Task as the `subagent` tool. OpenCode owns its
execution, child sessions, progress, cancellation, permissions,
and model selection. The adapter does not intercept Task arguments, authorize
subagents, package prompts, or read their results into Concord evidence.

On OpenCode 2.4.1, every subagent runs in the background. Task returns a session
ID with status running; when the child goes idle, the host sends a
`<background-result kind="subagent">` report to the parent. Act on a child only
from its completed report, never by polling or sleeping.

On OpenCode 2.5.1 the `subagent` tool takes no result schema, and a follow-up
with a child's `sessionID` reaches that child, running or finished. When the
host's `codemode_agents` setting is on, an `execute` script can also [start a
child](https://github.com/anomalyco/opencode/blob/v2.5.1/packages/core/src/tool/plugin/codemode-agents.ts)
with `agent.start()`, which accepts a result schema and exposes the child's
session as `worker.id`. That worker closes with its script and cannot be
prompted afterwards. The host asks for the schema result as soon as the child's
turn ends, without waiting for subagents the child started, so a child that needs
helpers belongs on the `subagent` route.

The coordinator obtains independent review through native Task, then calls
the `record_review` entry of `concord_work_transition.workflow_action` with
`fields` containing `step_id`, `note`, `reviewer`, `result`, `commit`, and
`link`. The link points to the native Task review result. Concord does not
attest which subagent produced it; the coordinator owns that independence claim.
The [payload schema](../../contracts/agent-tool-surface-payloads.schema.json)
owns the reviewed-step shape. Independent Review judges whether evidence is
adequate; required CI remains external and mandatory.

### Session scope

Host tools create worktrees and start sessions; Concord claims, moves, and
vacates nothing (CD-0088 D1). A work item that spans two repositories gets one
host-started session per repository.

The resolved Project owns the session's Product scope. An inherited
`CONCORD_SELECTED_PRODUCT_ID` selection applies only when it names one of that
Project's Products. A Project that spans Products refuses until the operator
names one.

### Host qualification and registry probe

Preparing a session for managed work probes the calling host with `opencode
debug agents` and reads the JSON array for the identity check. The credential-free
host qualification script is `scripts/qualify-opencode-host.py`.

### Recommended host permission and fallback configuration

The generated `Concord` primary agent works end to end on its own. Optional
`Concord-Master` directs child sessions from the default branch and relays their
reserved questions. It edits only under `.planning/`, refuses named Git and
GitHub writes, allows named pull-request and release reads, and leaves other
shell commands to the host. The Master and
`Concord-Planner` delegate through Task only to read-only utilities and are
refused the Concord tools that write work state. The Planner provides optional research and backlog
refinement. It edits only under `.planning/`, refuses publication, and asks
before unnamed shell commands. The adapter checks the Planner's whole shell
command, so a redirect on a named command asks too
([CD-0149 D5](../../.concord/law/decisions/CD-0149-the-registry-gains-a-read-only-exploration-utility.md#d5-the-adapter-checks-the-whole-shell-command));
the check is not a sandbox. Numbered host examples keep their narrower Task policy;
hosts own those files and may configure their permissions independently.

The native `concord-review` helper loads the review method, repairs in-scope
findings and leaves changes uncommitted for its caller. It keeps Concord reads,
denies workflow writes and publication; delegation follows
[CD-0256](../../.concord/law/decisions/CD-0256-step-helpers-may-start-allowlisted-step-helpers.md).
Its shell rules preserve inherited host safety denies. These
command-text rules are not a sandbox; its role also prohibits direct-store and
wrapper bypasses.

The native `concord-verify` helper runs caller-named local checks under repository
test admission and an explicit caller budget, or diagnoses completed CI runs.
It reports commands, exit codes and failure evidence, linking known-flake records
only when they match. It denies editing, workflow writes and CI watch; the caller
owns waits, evidence binding and delivery. It shares the reviewer's host safety
and no-bypass boundaries. Test output alone is not a bound verification report.
The caller binds an attributed verification report for the recorded commit under
[CD-0242 D8](../../.concord/law/decisions/CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d8-evidence-is-captured-by-its-producer-and-bound-to-its-subject);
the report is a claim, not attestation that a test ran.

The native `concord-implement` helper accepts assigned paths or a subsystem,
an outcome and a named check. It returns needs-decision for missing inputs or
changes outside that assignment. For a Fix it proves the regression fails before
the fix and passes after. It works in the worktree the caller names, by default
the caller's, leaves changes uncommitted there and reports exact paths,
commands, exits and gaps. It shares the reviewer's read access, host safety and
no-bypass boundaries; delegation follows [CD-0256](../../.concord/law/decisions/CD-0256-step-helpers-may-start-allowlisted-step-helpers.md). The caller owns workflow state
and delivery.

The native `concord-research` helper investigates a framed question within the
caller's scope and budget, using exploration and external lookup for bounded
follow-up questions. It resolves law through the workflow's resolved law context, edits no files
and returns claim-level citations, uncertainty, gaps and caller decisions. The
driving session records the conclusion. It shares the verifier's editing-tool
denials and the other helpers' workflow, host safety and no-bypass boundaries;
read-only diagnostics are allowed, but command-text restrictions are not a sandbox.

The native `concord-design` helper makes one bounded visual UI or UX change in
assigned files in the worktree the caller names, by default the caller's, or
produces a planning wireframe or mock the caller assigns. It has the
implementer's edit-capable permissions, Concord reads and no-bypass boundaries;
delegation follows [CD-0256](../../.concord/law/decisions/CD-0256-step-helpers-may-start-allowlisted-step-helpers.md). It leaves changes uncommitted there and returns checks
and inspectable preview material: screenshots with their exact locations and a
live preview URL whenever reachable, identifying the exact version shown.
Missing scope or required approval returns needs-decision. The caller presents
the material and obtains operator-owned UI/UX approval; a Task result never
supplies it. Product browser tooling may be used when exposed by the host, but
the profile adds no provider.

Hosts that enable helper-to-helper-to-utility delegation under
[CD-0256](../../.concord/law/decisions/CD-0256-step-helpers-may-start-allowlisted-step-helpers.md) must set OpenCode's
[`experimental.subagent_depth`](https://github.com/anomalyco/opencode/blob/6f0514052a3c859894ad01bb14cc14dda1e44b96/packages/core/src/session/subagent-depth.ts#L14)
to `3`. Its default `1` admits the helper but stops nested Tasks; the profile's
Task allowlist does not override that host ceiling. Concord does not change it.

The read-only utility definitions deny nested Task delegation. If a host wants
per-agent model fallback behavior, configure the OMR plugin's ordered fallback
targets under its plugin tuple, for example:

```jsonc
{
  "plugins": [{"package": "opencode-model-routing", "options": {
    "agents": {
      "concord-review": { "fallback_models": ["provider/preferred", "provider/fallback"] }
    }
  }}]
}
```

This configuration is host-owned. The native Task runtime owns model selection;
Concord ships no model pin and neither reads nor asserts the host's routing.

## Instruction evaluation harness

The [instruction evaluation harness](evals/instructions/README.md) offers offline
fixture tests and bounded private calibration. It does not execute a full pilot.
