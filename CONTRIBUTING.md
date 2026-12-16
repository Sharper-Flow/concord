# Contributing to Concord

Concord is maintainer-led. Issues and pull requests are welcome, while the
operator retains final authority over accepted Product law and releases.

## Before changing code or Product law

Open an issue or proposal first for consequential changes to Product purpose,
authority, workflows, contracts, public policy, or supported platforms. Small
bug fixes, documentation corrections, and maintenance changes may begin with a
pull request when their scope is clear.

## Development flow

1. Create a focused branch and worktree from `main`; do not develop directly on
   the default branch.
2. Use a Conventional Commit-style title for commits (for example,
   `fix: reject invalid cursor`).
3. Keep changes focused, explain any contract or decision impact, and open a
   pull request against `main`.
4. Address review feedback and required checks before merge. Maintainers merge
   approved changes.

Link each Concord work pull request (`work/work-*` branch) to its Linear issue
with a non-closing `Related to <issue key>` line in the body; other branches
need no link. Never put a closing word (`Fixes`, `Closes`,
`complete`, and Linear's other closing magic words) directly before an issue
key, not even to disclaim completion: Linear ignores the negation and moves
the issue at merge. `verify-pr-linear-link` refuses the wording on every pull
request, because issue status changes only through the Linear MCP server or
the operator (CD-0213 D5).

## Verification

During development, test the behavior you changed with a focused selection
instead of a whole-package run:

```sh
go test -run '^TestChangedBehavior$' ./path/to/changed/package
```

CI splits `internal/store`, `internal/agent`, and `cmd/concord` into shard
jobs and owns each whole-suite pass; reproduce one failing `internal/store`
shard locally through the `store-shard` tier, another package's shard
through `broad`, and see [TESTING.md](TESTING.md) for suite selection. Run
the relevant repository checks before opening a pull request; the installed
pre-push hook owns the pre-push gates.

The CI workflow runs the repository validators, formatting, module tidiness,
vetting, and race-detector test run. The individual commands remain available:

```sh
gofmt -l .
python3 scripts/check-doc-links.py
python3 scripts/check-public-content.py
python3 scripts/check-json.py
bin/oc-test conformance
```

## Required pre-push preflight

The repository ships a [Lefthook](https://github.com/evilmartians/lefthook)
`pre-push` preflight (`lefthook.yml`): the cheap CI-owned gates — Go
formatting, vet, build, compile-only tests, lint, the JSON contract check,
reachability, primary-prompt validation, and complexity — run before a push
leaves the machine. A gate whose globs match none of the pushed files is
skipped, so a Python-only push skips the Go gates. Preflight
is not full-suite proof: the Go test suite, the adapter suite, the script
battery, the race detector, and acceptance run only in CI. Use the existing
[advisory script selector](TESTING.md#selection-recipes-and-widening) for focused
local feedback; it is not a hook gate.

Before the first push from a clone, install the hook from its clean, merged
checkout of `main`:

```sh
go install github.com/evilmartians/lefthook/v2@v2.1.14
lefthook install
test -x "$(git rev-parse --git-path hooks/pre-push)"
```

- `go install` puts the `lefthook` binary in `$(go env GOPATH)/bin`; that
  directory must be on `PATH`, or the installed hook cannot find the binary.
- Git hooks live in the shared common git directory, so linked worktrees use
  the same installed hook as the main checkout.
- `lefthook install` refuses to run while `core.hooksPath` points to a
  custom location, and preserves an unrelated existing hook by renaming it
  to `<hook>.old` instead of deleting it.
- `lefthook.yml` pins `min_version: 2.1.14`; an older installed binary fails
  instead of guessing at newer settings.

This clone setup step owns hook installation, not the Concord release installer.
The hook remains in the clone's common Git directory across Concord upgrades.
Repeat the setup after a fresh clone or host rebuild, or if the hook is removed. The
`no_auto_install: true` setting means a manual preflight does not repair a missing
hook. `assert_lefthook_installed: true` makes an installed hook fail when it cannot
find Lefthook; it cannot detect a missing hook.

Push normally. The installed hook queues once for `oc-test-gate`'s smoke
lane and runs the selected gates in series. If a file list exceeds
Lefthook's command length limit, each batch queues once. Pushes from linked
worktrees share this lane with `bin/oc-test smoke`, not with full-tier
suites. On a host without `oc-test-gate`, the gates run natively with a
warning.

Inside a synchronous tool call the host waits up to 30 seconds by default
(`OC_WORKLOAD_GATE_SYNC_WAIT_MS`). If the host refuses admission (exit 75),
the push fails. Rerun the whole push through the host's long-running command
route, which waits for admission within its budget.

Fix a failing gate before retrying a push; do not bypass the hook. CI remains
the verification owner. To diagnose a failure, run the same gates manually:

```sh
bin/oc-test preflight
```

Do not include credentials, private paths, private fixtures, or generated local
state. See [SECURITY.md](SECURITY.md) for vulnerability reporting.
