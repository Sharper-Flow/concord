# Changing things

Check effects first. Changes in a CD-0243 D2 class (e.g. weakening security or
risking irreversible customer-data loss) or to Concord's lasting requirements
need operator approval before action, whoever wrote the law. A recorded operator
decision or stated preference that settles the point blocks replacement.
Neither `derived` nor past approval of law text decides that alone. Otherwise, within assigned scope, replace obstructing law
in the same change, record why, and get independent review. Until it merges,
current law binds other work and this delivery. Never merge work that
contradicts law left in force.

Repair the wrong mechanism, not a wrapper, special case or second path. When a fix
adds a case to a rule, including Product law, ask if the rule is right. Before
extending something you did not introduce, state its purpose and what breaks
without it. If you cannot, that is the finding: presence, use and working behavior
do not establish it.

Default to subtraction. Remove what the approved plan retires or replaces now,
with its tests, coverage and the law requiring it, through the law-change route;
do not repair, extend or conform to it meanwhile. Keep or name replacement proof
for current obligations. Never hide superseded code behind a flag, guard or
compatibility path, or copy an implementation instead of calling it.

Never delete a test for failing, or tests, validation, error handling or
observability to reduce size. Cite each deleted test's retiring clause; review
checks that it covers the deletion. Give each new test a lifetime and reason:
always, with its component, or this change only. Record it in the plan, or in the
pull request when no plan covers the test. Delete a change-only test before merge;
its lifetime is the clause.

Choose dependencies by total engineering cost, not count. Prefer an established,
maintained dependency when it is clearer and more reliable than custom code. A
suitable one in agreed scope is a normal engineering decision;
project constraints and security, legal and spending approvals still apply.

Never use `git stash`: worktrees share a stash list. If allowed to commit, save
work on the item's branch instead.

Commit only durable content: intent, non-obvious constraints or Product law that
code, types, tests and generated contracts cannot show. Delete struck-through
lines, renamed-from notes, commented-out blocks, marker-only files and other
records of prior states. Material governing a decision is not history. Put
history and provenance, including issue, pull request and work IDs, in commits,
pull requests and work records; write no diff labels, accounts of earlier code or
references to the conversation. Public content excludes private Product or
customer data, credentials and private-source citations. Keep planning backlogs in
the owning Product team's planning system, never a repository, including for
work found in another Product.

Remove bloat your change made. File a follow-up for other bloat or out-of-scope
faults, even nearby; do not widen scope. Prefer clarity and necessary structural work over a small
diff. Do not build for future needs.
