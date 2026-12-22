---
name: concord-test-design
description: Design or review tests, check that they cover the requirements, choose what each test must prove and at which seam, judge whether a planned test earns its place, or decide when no test is warranted.
---

# Test design

Use this method to choose or review tests that prove a change's observable
outcomes. It guides judgment and adds no approval or scope beyond the assigned
work.

## Canonical references

- [Portable engineering method admission](https://github.com/Sharper-Flow/concord/tree/main/.concord/law/decisions/CD-0246-concord-ships-portable-engineering-methods.md).

## Choose behavior and seam

Before choosing tests, list what the ticket, plan or specification requires,
including failure paths. Map each requirement to a test or other named evidence
that would fail if it were unmet. Keep the list proportionate: one requirement
may need only one line.

Test observable behavior through public interfaces. A useful test reads like a
specification of a capability and survives a refactor that preserves it. Prefer
the highest public boundary that observes the promised outcome; use a lower
boundary only when the higher cannot observe it or costs too much. Load the
shipped `concord-codebase-design` skill for seam and depth vocabulary. If no seam
can hold a faithful test, record a design finding rather than write a shallow
test.

Give each behavior its own test and each independently testable slice an
independent test. Develop a vertical slice at a time instead of writing a batch
of tests against imagined implementation details.

## Prove the test

The shipped Completion instructions own when a test must be shown to fail
without the fix. What the method adds: the failure must be the expected one —
the behavior is missing, not a typo or a harness error — and a test written
after the change is proven by reverting the change, watching the test fail for
that reason, restoring the change, and watching it pass.

Assert real behavior, not the behavior of a mock. Avoid pinning private methods,
internal constants or bounds, mock call counts, or side channels: these can
break when the behavior has not changed. Derive expected values from
a specification, an independent worked example, or a literal known to be correct
from a source other than the code under test. Copying the code's current output,
or recomputing it the same way, can preserve a bug. Assert the value or effect
that matters; checking only that a value is present or that nothing was thrown
is not enough unless that is the requirement. The shipped Completion
instructions own the prohibition on absence-only tests.

Line coverage shows that code ran, not that a test would catch a wrong result.
Where that is in doubt, deliberately break the behavior, confirm a test fails,
then restore it.

For removals and non-executable changes, defer to the shipped Completion
instructions on when a test is not warranted.

## Run the checks

The Product's `.concord/tooling.v1.json` declares ready check commands; the
repository's contributing or testing documentation names its test admission
route. Run the new test and the surrounding suite through those routes, and
report each failure by name. Revisit the requirement list after the tests run
and report every requirement without evidence.
