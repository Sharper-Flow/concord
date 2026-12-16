---
{
  "id": "CD-0189",
  "title": "Session context probes the calling host once",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "agent-adapter",
  "applies_to_domain_ids": [],
  "law_relations": [
    {
      "kind": "refines",
      "target_id": "CD-0093"
    },
    {
      "kind": "refines",
      "target_id": "CD-0176"
    }
  ]
}
---
# CD-0189: Session context probes the calling host once

- **Status:** Accepted
- **Date:** 2026-09-28
- **Scope:** session-prepare's registry probe of the calling host
- **Related:** CD-0182, CD-0049, CD-0078, CD-0088, CD-0093
- **Approval:** The operator approved reopening CD-0093 D4 on 2026-09-28
  after evidence that launcher-started sessions skip the host wrapper. The
  pull request is the public record.
- **Approval:** Concord (CON) issue CON-910 (2026-10-13), under the Snowball coordinator's operator-delegated approval.
- **Preserves:** CD-0093 D2's one-directory and one-registry binding, CD-0093
  D3's fail-closed resolution, CD-0049 D4's refusal of a degraded start,
  CD-0078's host ownership of placement

## Context

An operator can run the host through a wrapper program. Host tools place the
session under CD-0088 D1.
session-prepare must verify the registry that the calling host resolves. It probes the
calling host once, under the calling host's inherited environment, in the
session's directory.

## Decision

### D1. The host owns session placement

The host owns session placement. Concord starts no host process.

### D2. The registry session-prepare verifies is the one the calling host resolves

session-prepare runs one bare registry probe in the session's directory under
the calling host's inherited environment. That environment resolves the
registry the calling session runs with, so the verification constrains the
host that executes. The probe is bounded: one probe, one document, no second
probe through any configured command, because no configured command exists.

### D3. Probe and registry refusals stay typed

Probe and registry refusals stay
typed: an unreadable registry document refuses deterministically before
managed action.

### D4. session-prepare launches nothing

session-prepare launches nothing. Native Task execution is not a Concord
session launcher.

### D5. The law moves with the code

Concord ships no wrapper name and hard-codes none.

## Costs

- session-prepare's probe cost is unchanged: one bare probe per prepared
  session, in the session's directory.

## Alternatives considered

- **Keep the configured command for session-prepare's probe.** Rejected:
  session-prepare launches nothing, so a configured launch command would
  verify a host that does not execute.
- **Read the host config file directly and skip the probe.** Rejected:
  config merging is host logic, and the registry probe already relies on the
  host's merged output.
- **An environment variable.** Rejected: a long-lived shell never sees a
  later change, and it is invisible in host config.
- **Keep a launch-only option.** Rejected: it leaves Concord owning a launch
  selection the host owns.

## Consequences

Sessions are started by the host, under the host's own wrapper and
environment. Concord's identity steps verify the registry that the calling
session actually resolves, so a wrapper cannot run a different agent
registry than the one the session asserted against.

## Verification

- `cmd/concord.TestSessionPrepareProbesTheCallingHostOnce` checks one bare
  probe and registered and unregistered handles in the active worktree.
- `cmd/concord.TestDeterministicHostRegistryRefusalsExit2` checks nonzero
  probe exit and missing executable refusals before identity.
  `cmd/concord.TestTimedOutRegistryProbeTypedAndExit1` checks a typed timeout
  and refusal before identity.
- Review checks D1, D4 and D5's host placement, no-launch and no-wrapper
  boundaries across Concord components.
