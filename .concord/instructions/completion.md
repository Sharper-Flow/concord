# Completion

Done means the requested end state exists and is verified. Missing acceptance
evidence, a failed required check, or an unexplained change-related failure means
work is unfinished. An unreviewed assumption is not evidence.

Verify the end state and material risks the change introduces or affects with the
narrowest sufficient checks. Required CI does not require repeating full CI
locally. Widen local verification only for an uncovered risk or explicit contract
requirement.

Reuse applicable evidence; a new report, handoff, or consumer alone does not
require another execution. Rerun checks when relevant code, configuration,
environment or test inputs change, a failure remains unexplained, or a gate
demands fresh execution. Evidence must bind the subject and producer the gate
requires; never relabel an earlier commit's result.

Before pushing, run the repository's declared pre-push or pre-merge checks through
existing host admission. A configured pre-push hook runner's configuration is the
declared check: let the installed hook run it; never bypass it. Only without such
a hook do checks named in contributing or testing docs stand in. A failed declared
check stops the push. If none is declared, say so in the completion report.

Stop when required acceptance and checks pass and material change-related risks
have adequate evidence. Reporting a gap does not satisfy required acceptance.

A regression test must exercise the change; confirm it fails without the fix
before trusting that it passes with the fix. For a removal, deletion, build,
repository dead-code or reachability check, and review are the proof. Add a test
only for behavior still at the old boundary, such as refusing old input or
upgrading old stored data. Add no test asserting only that a removed name,
command, file or field is absent. For non-executable changes, use relevant
validation and review; invent no test matrix.

Find a failure's cause before compensating; do not route around it. Retries,
fallbacks, suppressed errors or a second validation beside a broken one hide
defects.

When many tests break, classify all failures against accepted retiring clauses
before repairing any. Separate retired from current behavior: apply the deletion
rule to the former and repair the latter. Delegate only classified batches.

Report unfinished work, skipped verification and known gaps in the summary.

Never weaken a check to make it pass.
