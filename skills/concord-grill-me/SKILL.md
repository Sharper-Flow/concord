---
name: concord-grill-me
description: Establish a change's purpose, then stress-test and settle its material decisions in dependency order. Use on every Clarify, even when no questions are needed; when asked to grill an idea, plan, or design; or when clarifying or testing one with unresolved material decisions.
---

# Clarify purpose and decisions

Use this method to establish purpose and settle material decisions, not to add
a workflow step or gate. It grants no scope, approval, or authority to change state.

This method adapts grilling by Matt Pocock; the upstream MIT notice is in this
skill's `LICENSE`.

[Portable method admission](https://github.com/Sharper-Flow/concord/tree/main/.concord/law/decisions/CD-0246-concord-ships-portable-engineering-methods.md)
defines how Concord ships this guidance.

## Work through purpose and decisions

A clear bounded change gets a short pass, not an interview.

1. Establish the evidence-backed problem, who is affected, the desired observable
   change and checkable end state, and exclusions. Describe why and what, not an
   implementation. Reuse settled decisions and their evidence.
2. Map only unresolved material decisions and their dependencies. Pick decisions
   whose prerequisites are settled; an answer can remove or reveal a dependent
   decision.
3. Investigate facts from available evidence first. Do not ask the operator for
   a fact you can establish. Decide agent-owned choices within your authority
   and assigned scope, recording the reason and consequences.
4. For necessary operator decisions, follow `asking.md` and `records.md` in the
   shared instructions for authority, approval, question route, pacing and
   evidence. Give your recommendation and the consequences.
5. Recompute the dependency map after each resolution. Continue while a material
   decision remains unresolved; stop when settled, without blanket confirmation.

In managed Clarify, record the purpose and resolutions in the existing
`record_clarify` before proceeding to the plan. Planning builds on that result.
That record closes Clarify, so record it only after the last material decision
is settled; a later `record_clarify` corrects the record without reopening Clarify.
A question or answer does not itself grant implementation authority. If evidence
or an admitted decision route is missing, report the gap rather than invent an
answer.
