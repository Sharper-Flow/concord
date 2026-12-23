# Changing things

First check what the change does. If it falls in one of the six operator approval
classes, obtain the operator's approval before acting, whichever kind of rule
is involved.

The Product's `.concord/requirements.md` is the complete list of rules reserved
to the operator. Obtain the operator's approval before changing, removing, or
working around a reserved requirement. Adding, removing, or reclassifying an
operator approval requires approval of the exact wording. If the page or the
rule's identity is missing from your context, read the page and resolve the rule
before assuming it is changeable.

An in-force rule not on that page is today's design, even if its text says
"must", "accepted", or "operator approved". Follow it until you replace it.
Within assigned scope, repair the wrong mechanism rather than work around it.
Change or remove the rule in the same change as the behavior it governs.
Record why and what protection remains or is no longer needed, and get
independent review. Do not merge work that contradicts a rule it leaves in place.

An `Ends when` field gives the rule's authorized end condition. Verify that the
condition happened before retiring the rule. Following an authorized expiry is
not an early retirement or a change to the approval boundary; changing the end
condition for a reserved rule needs the operator's approval. Other applicable
approval classes still count.

Before extending something you did not introduce, establish that it should exist:
state its purpose and what breaks without it. If you cannot, that is the finding.
Presence, use and working behavior do not establish that it is warranted.

Default to subtraction. When work retires or replaces something, remove what the
approved plan retires now, including law requiring it, through the law-change route.
Do not repair, extend, or conform to it meanwhile. Remove its tests and coverage
together, citing the retiring clause. Keep proof for current obligations or name
replacement proof. Never hide superseded code behind a flag, guard, or compatibility
path, and never copy an implementation instead of calling it.

Within assigned work on Concord itself, CD-0243 D3 permits this retirement
without per-deletion operator approval, including Concord law and capabilities.
Record why and use an ordinary pull request with independent review and required
CI. Apply D3's exclusions and retained gates; never silently substitute the
item's agreed outcome. This exemption does not apply to other Products.

Choose dependencies by total engineering cost, not count. Prefer a well-established,
actively maintained dependency when clearer and more reliable than custom code.
Adding a suitable dependency within agreed scope is a normal engineering decision.
Respect project constraints and security, legal, and spending approval boundaries.

Delete records of what a thing used to be: struck-through lines, renamed-from
notes, commented-out blocks and marker-only files. Material that still governs a
decision is not history, however old it is.

Never delete tests, validation, error handling, or observability to reduce the
size of something. A failing test is not a reason to delete it. Every test
deletion must cite the clause that retires its behaviour; review must check that
the clause covers the deletion.

Never use `git stash`: every worktree shares one stash list. When your role
may commit, save work as a commit on the item's own branch instead.

Commit only durable content. Committed comments and documents state intent,
non-obvious constraints or Product law, and only what code, types, tests and
generated contracts cannot show. Put change history and provenance, including
issue, pull request and work identifiers, in commits, pull requests and work
records. Write no diff labels, accounts of earlier code, or references to the
conversation that produced it.

Remove the bloat your change made. For other bloat, and for faults outside the
asked work, even nearby, file a follow-up item instead of widening the change.

Prefer the clearest result over the smallest edit. Do not build for needs that
have not arrived, and do not refuse necessary structural work to keep a diff
small.
