---
{
  "id": "CD-0078",
  "title": "Terminal placement belongs to the host",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "operator-surface",
  "applies_to_domain_ids": []
}
---
# CD-0078: Terminal placement belongs to the host

- **Status:** Accepted
- **Date:** 2026-08-26
- **Scope:** Where operator sessions start and resume, who owns terminal
  placement and naming, and Concord's non-interactive command entry route
- **Approval:** Operator raised the question on 2026-08-26 while deciding how much
  the launcher serves one operator's setup against general use, and selected this
  record as the next launcher move. The pull request is the public record.
- **Related:** CD-0021, CD-0252, CD-0008 (D1)
- **Approval:** Host-owned session start and resume: Concord (CON) issue
  CON-910 (2026-10-13), under the Snowball coordinator's operator-delegated
  approval.
- **Preserves:** CD-0252's core-derived session boot

## Context

Concord ships no terminal and starts no operator session. An operator session
runs in whatever surface the host provides, and the host starts and resumes it.

The evidence cited by C14 is a host launcher built around a
terminal multiplexer. It discovers repositories by walking a filesystem root,
keeps a pin store, names the tab, and then replaces itself with the target
program. That tool answers a different question than Concord answers. It asks
which directory the operator wants. Concord asks which Product holds the work.

The two questions meet at one moment: the host has placed a terminal and
started a session, and Concord must resolve the work inside it. Nothing in
accepted law said which side owns placement and session start, so this record
says it.

## Decision

### D1. No Concord component knows about a terminal multiplexer

No Concord component creates, names, splits, focuses, or destroys a tab,
pane, window, or session in a terminal multiplexer or terminal emulator. Each
Concord process occupies the terminal it is given and returns it unchanged.

The host keeps what the host already does well: filesystem discovery, pins,
recency, tab titles, placement, and session start and resume. Concord keeps
what only Concord can do: which Products exist, which work is blocked, and
what the session must know.

### D2. Concord starts and resumes no operator session

The host starts and resumes operator sessions. Concord neither forks an
operator session nor keeps an entry route beside that start. Host tools also
own worktree placement (CD-0088 D1).

Concord does not background a session, and it does not open a second terminal
surface to hold one. Both would require the placement authority D1 declines.
Concord never infers launch success from a process exit status or from a
terminal session identifier.

### D3. Continuity never travels through a terminal session identifier

Resumption of workflow position is not a terminal fact. Under CD-0252 the
core derives the bounded resume-plan and addressed-handoff packet; session
preparation renders and validates it, and agents explicitly read current
state when they need it. Managed position comes from canonical state, never
from a terminal identifier.

A host remains free to resume its own sessions by identifier outside Concord.
Deriving workflow position from that identifier would be the split-authority
shape CD-0002 I1 removes.

### D4. Concord ships no interactive terminal renderer

The `concord` entry route is non-interactive, and bare `concord` prints usage.
A future interactive terminal surface requires a new operator-approved decision
with its own dependency, license and accessibility evidence before any rendering
dependency enters the module graph.

## Consequences

- The released Linux amd64 binary depends on no multiplexer and starts no
  session, and a host that provides none loses no capability.
- A host adopts Concord by starting the session in the surface it chooses.
  Its discovery, pins, and tab naming need no Concord awareness.
- Two Products at once costs the operator a second terminal surface, which the
  host already knows how to produce.
- A host resolves directory ownership through the read-only `project-resolve`
  CLI (CD-0079 D1).

## Rejected alternatives

**Concord creates multiplexer tabs.** Rejected because it binds a released
product to one operator's multiplexer.

**A pluggable terminal-placement strategy.** Rejected because it is an
abstraction with one real implementation on one machine. The host boundary
already separates the concerns with no Concord code at all.

**Derive workflow position from a terminal session identifier.** Rejected
because CD-0252 derives the resume plan and addressed handoff from canonical
state. A derived identifier would introduce a second source for
workflow position.

**Keep a Concord entry route beside the host start.** Rejected because the
host owns session start and resume, and a second launch entry keeps that
responsibility in two owners.

**Leave the boundary implied.** Rejected because no record stated the rule an
integrator needs. The question reached the operator as an open design choice, which is
evidence that the implication was not enough.

## Verification

- `cmd/concord.TestRemovedLaunchEntriesRefuseWithoutExecuting` checks selected
  removed entries, including operator repair, for exit 2, no stdin read, no
  authority storage and no advertised entry in usage.
  `cmd/concord.TestRemovedLaunchArgvZeroDoesNotForward` checks the argv[0]
  route refuses without opening authority storage.
- `cmd/concord.TestCommandCarriesNoMultiplexerKnowledge` scans the
  command package for a finite set of multiplexer names. Review checks D1's
  broader placement boundary across Concord components.
- Review checks D2's host-owned session start and D3's canonical-state
  continuity against the current implementation.
- `cmd/concord.TestBareConcordPrintsUsageWithoutAuthority` checks that bare
  `concord` exits with code 2, prints usage on stderr, and creates no authority
  directory.
- Review checks `go.mod` for rendering dependencies (D4).
