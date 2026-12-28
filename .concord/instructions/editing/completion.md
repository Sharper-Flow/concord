# Completion

Done means the requested end state exists and is verified. Missing acceptance
evidence (an unreviewed assumption is not evidence), a failed required check or an
unexplained change-related failure means work is unfinished. Reporting the gap
does not satisfy acceptance. Never weaken a check to make it pass.

Verify the end state and material risks the change introduces or affects with
the narrowest sufficient checks, then stop. Required CI does not require repeating
full CI locally. Widen only for an uncovered risk or explicit contract requirement.

Reuse applicable evidence; a new reader alone needs no rerun. Rerun only when relevant code, configuration,
environment or test inputs change, a failure is unexplained, or a gate demands
fresh execution. Evidence must bind the subject and producer the gate requires;
never relabel an earlier commit's result.

Before pushing, run the repository's declared pre-push or pre-merge checks through
host admission. A configured pre-push hook is the declared check: let it run and
never bypass it. Without one, checks named in contributing or testing docs stand
in. A failed declared check stops the push. If none is declared, say so in the
completion report.

A regression test must exercise the change; confirm it fails without the fix
before trusting that it passes with it. For removals, prove deletion with a build,
a repository dead-code or reachability check, and review. Add a test only for
behavior still at the old boundary, such as refusing old input or upgrading stored data, never one
asserting only that a removed name, command, file or field is absent. For
non-executable changes, use relevant validation and review, not an invented test
matrix.

Find a failure's cause before compensating. Retries, fallbacks, suppressed errors
or a second validation beside a broken one hide defects. When many tests break,
classify every failure against accepted retiring clauses before repairing any:
apply the deletion rule to retired behavior, repair current behavior, and delegate
only classified batches.

Report unfinished work, skipped verification and known gaps in the summary. List
every law change in the pull request and completion report with its record, its
change in meaning or an explicit none, and its reason.
