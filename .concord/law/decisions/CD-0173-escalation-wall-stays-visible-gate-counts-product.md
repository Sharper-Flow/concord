---
{
  "id": "CD-0173",
  "title": "Native Task mints no Concord authority",
  "authority": {
    "tier": "derived"
  },
  "home_domain_id": "workflow-engine",
  "applies_to_domain_ids": []
}
---
# CD-0173: Native Task mints no Concord authority

- **Status:** Accepted
- **Date:** 2026-09-23
- **Scope:** Native Task authority
- **Related:** CD-0013

## Decision

### D1. Native Task mints no Concord authority

Native Task execution creates no Concord authorization, dispatch window or
attempt. Scope and safety gates govern the coordinator's recorded workflow
actions under [CD-0242 D6](CD-0242-knowledge-first-workflows-keep-current-state-not-history.md#d6-native-task-belongs-to-the-host).

## Verification

- `adapter/opencode/v2-registration.test.ts#setup registers the catalog through the v2 tool editor`
  checks the registered Concord tool names and the sole `context` session hook
  (D1). Host review owns native Task execution; registration alone does not
  establish what the host does when a Task starts or finishes.
