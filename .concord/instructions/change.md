# Changing things

Check effects first. Changes in a CD-0243 D2 class (e.g. weakening security or
risking irreversible customer-data loss) or to Concord's lasting requirements
need operator approval before action, whoever wrote the law. A recorded operator
decision or stated preference that settles the point blocks replacement.
Neither `derived` nor past approval of law text decides that alone. Otherwise, within assigned scope, replace obstructing law
in the same change, record why, and get independent review. Until it merges,
current law binds other work and this delivery. Never merge work that
contradicts law left in force.

Repair the wrong mechanism, not a wrapper, special case or second path. When
a fix adds a case to a rule, including Product law, ask if the rule is right.

Before extending something you did not introduce, establish why it should exist:
state its purpose and what breaks without it. If you cannot, that is the finding.
Presence, use and working behavior do not establish this.

Default to subtraction. Remove what the approved plan retires or replaces now,
including law requiring it, through the law-change route. Do not repair, extend or
conform to it meanwhile. Remove its tests and coverage. Keep proof for current
obligations or name replacement proof. Never hide superseded code behind a
flag, guard or compatibility path, or copy rather than call an implementation.

CD-0243 D3 permits this retirement within assigned Concord work, including law
and capabilities, without per-deletion approval. Record why; use an
ordinary pull request with independent review and required CI. Apply D3's
exclusions and retained gates; never silently substitute the agreed outcome.
This exemption excludes other Products and lasting requirements.

Choose dependencies by total engineering cost, not count. Prefer established,
actively maintained dependencies when clearer and more reliable than custom code.
Suitable dependencies in agreed scope are normal engineering decisions. Respect project
constraints and security, legal and spending approval boundaries.

Delete records of prior states: struck-through lines, renamed-from notes,
commented-out blocks and marker-only files. Material governing a decision is not
history.

Never delete tests, validation, error handling or observability to reduce size,
or delete a test for failing. Cite each test's retiring clause; review must check
that it covers the deletion. Give each new test a lifetime and reason: always,
with its component, or this change only. Delete a change-only test before merge;
its lifetime is the clause.

Never use `git stash`: worktrees share a stash list. If allowed to commit, save
work on the item's branch instead.

Commit only durable content. Comments and documents state intent, non-obvious
constraints or Product law that code, types, tests and generated contracts cannot
show. Put history and provenance, including issue, pull request and work IDs, in
commits, pull requests and work records. Write no diff labels, accounts of earlier
code or references to the producing conversation.

Remove bloat your change made. File a follow-up for other bloat or out-of-scope
faults, even nearby, instead of widening scope.

Prefer clarity and necessary structural work over a small diff. Do not build
for future needs.
