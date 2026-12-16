# OpenCode 2.4.1 agent permissions audit

## Conclusion

The shipped `Concord` main agent needed no additional shell or Code Mode
grant on the audited stock OpenCode 2.4.1 host. The audit found two profile
defects: broad stash denies refused unrelated commands, and a read grant
overrode the default `.env` prompt. Both fixes are on Concord main. Shell
command patterns remain hygiene, not a sandbox.

## Question and setup

How does OpenCode 2.4.1 combine permission rules, and what was wrong with
the shipped `Concord` main agent's rules? [CON-2067](https://linear.app/sharper-flow/issue/CON-2067)
audited the installed profile on an isolated host and inspected host overrides.
The audit used `opencode debug agents`, rule evaluation and source inspection;
the scope was not all Concord agents or all hosts. Concord's
[adapter host declaration pin](../adapter-host-pin.v1.json) specifies
`@opencode/plugin` 2.4.1. The public source
links below resolve at the `anomalyco/opencode` tag `v2.4.1`.

## Findings

### Rule evaluation

The [base agent policy](https://github.com/anomalyco/opencode/blob/v2.4.1/packages/schema/src/agent.ts#L38-L51)
starts with `* * allow`, followed by `read *.env ask`,
`read *.env.* ask`, and `read *.env.example allow`. OpenCode
[flattens rulesets and selects the last matching action and resource](https://github.com/anomalyco/opencode/blob/v2.4.1/packages/core/src/permission.ts#L101-L119);
an unmatched request defaults to ask.

In the audited setup, the effective order was base policy, global config
permissions, config agent rules, installed agent profile frontmatter, then
later layers. The [agent config plugin](https://github.com/anomalyco/opencode/blob/v2.4.1/packages/core/src/config/plugin/agent.ts#L42-L105)
collects global permissions before appending each agent's rules in document
order. It [discovers and decodes agent Markdown](https://github.com/anomalyco/opencode/blob/v2.4.1/packages/core/src/config/plugin/agent.ts#L134-L191).
Session permissions follow agent permissions; OpenCode checks configured denies
before saved approvals and invokes a permission hook afterward
([evaluation flow](https://github.com/anomalyco/opencode/blob/v2.4.1/packages/core/src/permission.ts#L186-L235)).
Thus later layers matter, but a saved approval does not override a configured
deny.

[`Wildcard.match`](https://github.com/anomalyco/opencode/blob/v2.4.1/packages/core/src/util/wildcard.ts#L3-L14)
turns `*` into `.*`, which also matches spaces, and makes a trailing ` *`
optional.
Consequently `git log *` matches bare `git log`, and `git * stash *`
compiles to `git .* stash( .*)?` within an anchored expression.

When the shell scanner cannot analyze a command,
[`ShellPermissions`](https://github.com/anomalyco/opencode/blob/v2.4.1/packages/core/src/shell/permissions.ts#L19-L39)
returns `UnverifiableError` if any rule denying the shell action exists.
The [shell tool](https://github.com/anomalyco/opencode/blob/v2.4.1/packages/core/src/tool/plugin/shell.ts#L340-L354)
supplies the agent and session rules before executing the command. The audit
tried 16 ordinary dynamic command forms, and the scanner analyzed each, so
those forms do not reach this refusal.

When the scanner succeeds, each scanned command becomes its own
[shell permission resource](https://github.com/anomalyco/opencode/blob/v2.4.1/packages/core/src/shell/permissions.ts#L50-L57),
taken from the
[scanner's per-command text](https://github.com/anomalyco/opencode/blob/v2.4.1/packages/core/src/shell/parse.ts#L186-L259).
A command after `&&` or `;` is therefore matched on its own.

### Audit results and current main

The isolated 2.4.1 `opencode debug agents` readback showed the baseline allow
and no explicit `execute` rule; the audit observed shell execution and Code
Mode availability. Neither grant was missing.

* **CON-2068, functional:** `git * stash *` also matched ordinary commands
  mentioning `stash`. [PR 2591](https://github.com/Sharper-Flow/concord/pull/2591)
  narrowed [`STASH_DENIALS`](../../../scripts/generate-agent-profiles.py) to
  `git stash *` and `*/git stash *`. The accepted gap is that
  `git -C <dir> stash` and `git -c k=v stash` are not refused.
* **CON-2069, security:** the profile's `read * allow` came after the
  default `.env` ask and won. [PR 2594](https://github.com/Sharper-Flow/concord/pull/2594)
  removed the grant from the
  [profile contract](../../../contracts/agent-primary-profiles.v1.json).
  Its OpenCode 2.5.1 readback and probe observed `.env` resolving to ask;
  this is not a full audit of 2.5.1. Host overrides can still change the
  effective policy.
* **AL-347 and AL-348, host/toolbox:** the audit found a Code Mode switch
  ineffective on 2.4.1 and a host agent block that redundantly repeated
  global shell rules.

The current [Concord profile](../../../.opencode/agents/Concord.md) retains
`sudo *` and `rm -rf / *` denies. They refuse a scanned command only when its
text is `sudo` or `rm -rf /`, optionally followed by a space and arguments.
They do not refuse `env sudo ...`, `/usr/bin/sudo ...`, `rm -fr /`,
`rm -rf /*` or `rm -rf /home`. The audit treated this as intended hygiene,
not a security sandbox.

## Limitations

The original `.env` finding came from rule evaluation, not an end-to-end
read. PR 2594 later probed the corrected outcome on 2.5.1, not 2.4.1.
The stock-host `execute` conclusion combined source inspection and observation,
not an isolated tool-list readback. The audit did not cover step helpers,
`Concord-RTE`, `Concord-Planner`, or other hosts. Rule order and outcomes
depend on the actual host configuration and later permission layers.

## Sources

The audit record is CON-2067, including its completion comment. The two
Concord fixes and their evidence are PR 2591 and PR 2594, linked above.
OpenCode source citations refer to the public `v2.4.1` tag; they explain
mechanics rather than proving the audit's host observations.
