# Repository mode

Before staging, committing or pushing, read the Project's repository mode from
product view resolve (`projects[].repository_mode`) or `concord project resolve`.

On: `.concord/` and Concord's agent files are ordinary Product files; commit them
like any other.

Off, or unresolved: never stage, commit or push `.concord/` or Concord's agent
files such as `.opencode/opencode.json`. The installer's link excludes them from
git through the clone's local exclude; do not undo that by staging them anyway.
An off-mode repository has no Product law unless the operator designates a separate
knowledge-home repository (CD-0200 D1); otherwise follow these instructions and the
repository's own documentation (CD-0255).
