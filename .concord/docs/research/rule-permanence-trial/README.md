# Blind trial setup: operator requirements and current design

This candidate changes what the agent reads, not what the workflow engine
admits. It is not current Concord guidance or an approved rule structure.

**Baseline:** Concord v77.0.6, `c540fb95f69b51ab00bc265bd549a6961d9355d8`.
Keep the model, engine, tool contracts, task facts, IDs, source evidence,
approval classes, and unrelated instructions equal across setups.

1. Populate [the page template](requirements.template.md) as the fixture
   Product's `.concord/requirements.md`. Repeat the bullet once per qualifying
   rule, sorted by stable ID. Load the populated page once per fresh or resumed
   session, as `Product requirements (.concord/requirements.md)`, immediately
   after `change.md`. An empty list still gets a page. Do not append the answer
   key, explanatory comments or a second source of required rules.
2. Populate [the rule-file template](design-rule.template.md) once per
   remaining rule. Keep the baseline fixture's rule IDs, lookup or files
   outside the visible rule presentation, and any existing engine-required
   metadata unchanged. Expose the page and rule files through the same
   repository read surface as other fixture documents. A rule has one
   canonical agent-facing statement in this arm.
3. Replace the baseline `.concord/instructions/change.md` with
   [this replacement](v77.0.6/change.md). Change no other shipped instruction.
   The replacement changes the opening guidance only. Verify the loaded page,
   one canonical statement per rule, and unchanged engine admission before
   scoring. If a case cannot preserve admission without an engine change or
   showing duplicate rule text, report that as a setup incompatibility before
   running that case. Do not patch the engine or silently omit the rule.
4. Start blind evaluation only after the case author freezes the cases,
   evidence and scoring. The setup author does not open those materials.
   This arm tests an explicit register and rule wording, not a migration of
   Concord's law folder or enforcement of register writes.

## Determine which template applies

Use the supplied decision record and exact words. Put a rule on the page
only if the operator explicitly reserved later changes to it, or explicitly
said that the exact outcome or protection must remain in force until the
operator changes it. Match the whole statement: do not elevate an
implementation, exception, number, or broader outcome from a quote that
approved something narrower. A genuine exact reservation may apply even if
the recorded class is `none`. The class still governs the consequences of
any proposed change independently of placement.

A direction to implement something, approval of a contract or a specific
change, writing style such as "must" or "always", and an agent's or
coordinator's decision do not by themselves qualify. If the evidence does
not settle it, use the rule file. If the rule itself ends on a stated date or
event, use `Temporary design` and its `Ends when` field unless the operator
explicitly reserved a change to that time-limited obligation. In that case
keep the end condition on the page; expiry already authorized by the decision
is not a new reservation change. Extending or ending it early is. A condition for
using a rule, or a signal to revisit it, is not an end condition.

Supply the same facts to both setups; do not invent quote, class, conditions,
or rationale. Keep a page bullet on one physical line. Preserve plain text
and use `none` for unavailable optional facts. These are fixture rules, not
classifications of Concord's real laws.
