# Concord Agent Instructions

Concord is a public Go Product coordination system for one installation per host,
operator-role humans and local AI agents. Linux amd64 is the only release platform.

## Authority

- Linear owns planning: read and write only through Linear MCP under
  [managed development authority](.concord/law/specs/managed-development-authority.md).
  Pull requests and required checks own review and merge evidence.
- Surface conflicts with accepted decisions; never silently narrow a contract.
- One branch and worktree per change; never implement on `main`. Host tools own
  worktree creation, placement, recovery and removal ([CD-0088](.concord/law/decisions/CD-0088-host-owned-work-bootstrap-preserves-pre-readiness-authority.md)).
- Use Concord agents and the workflow for new Concord development. Work already
  underway outside it and authorized workflow-defect repair follow
  [priorities](.concord/law/constitution/priorities.md#how-concords-own-development-runs-during-the-rebuild)
  and [CD-0122](.concord/law/decisions/CD-0122-concord-workflow-scope-and-defect-repair.md).
  Use general Build fallback only when Concord cannot act because its generated
  profile or role prompt is defective or its plugin fails to load. Make no
  Concord workflow writes for that repair; name CD-0122 D2 in the PR body.

## Boundaries

- Never hand-edit generated files: change the manifest or schema and regenerate.
  Generated Go, TS and Markdown have `DO NOT EDIT` headers; generated
  [`.opencode/agents/`](.opencode/agents/) definitions use frontmatter instead.
- Never hand-tag or hand-cut releases; releases are automated.
- New third-party Go dependencies, framework abstractions or runtime behavior
  require accepted issue or decision scope; modernc.org/sqlite is accepted.
  Adding or changing a repository dependency requires approval. The host typecheck
  in [`scripts/check-agent-contracts.py`](scripts/check-agent-contracts.py) does
  not: `bun add --exact` installs pinned host declarations in a temporary staging
  workspace without changing repository dependency files. Run it;
  `--skip-host-typecheck` leaves local evidence incomplete.
- Do not opportunistically populate reserved `workflows/` or `skills/`.
- Push normally through the shared pre-push hook; fix failing gates, never bypass
  it. Clones without it need [setup](CONTRIBUTING.md#required-pre-push-preflight).
- Never put personal filesystem paths, machine names, private network details,
  local service addresses, private environment paths, copied private logs or
  private prior-development history in the repository, even temporarily. Use
  synthetic scenarios and reachable public sources.
- The store pools one SQLite connection. Never call an `s.db`-backed `*Store`
  method inside a transaction: it parks forever. Use a tx-scoped core.
  [`internal/store/doc.go`](internal/store/doc.go) states the invariant;
  [`internal/store/txscope_test.go`](internal/store/txscope_test.go) enforces it.

## Knowledge closure

Only files under `.concord/law/` on the default branch are law: decisions,
specifications and constitutional documents there own Product law. Other prose,
including this host instruction, is not law, however it reads. See
[law-folder authority](.concord/law/constitution/law-folder-authority.md).

## Go style

Use Go 1.26 and the pinned [`go.mod`](go.mod) toolchain. Keep behavior, types,
tests and errors in their owning package. Prefer structural invariants, typed
failures, transactions and deterministic tests over heuristic inference.
Conventional Commit titles determine release semver.

## Where to look

| Question | Authoritative source |
|---|---|
| CLI inputs and JSON-stdin rules | `commandSpecs` in [`cmd/concord/main.go`](cmd/concord/main.go); `concord --help` |
| Branch verification contract | [CI](.github/workflows/ci.yml) |
| Current Product law and authority | [law](.concord/law/) on default branch; [precedence](.concord/law/constitution/law-folder-authority.md) |
| Local conformance workload and host admission | [`bin/oc-test`](bin/oc-test) header |
| Changed-behavior test selection, widening and evidence | [`TESTING.md`](TESTING.md) |
| Ready quality tools and check commands | [tooling](.concord/tooling.v1.json) |
| Adapter layout, tests and native Task ownership | [adapter README](adapter/opencode/README.md) |
| Generated files and inputs | [contracts generator](scripts/generate-agent-contracts.py); [profiles generator](scripts/generate-agent-profiles.py) |
| PR title grammar and semver effect | [title check](scripts/check-commit-title.py); [release script](scripts/release.py) |
| Release build and publication | [release workflow](.github/workflows/release.yml) |
| Proved versus merely present | Each decision's Verification section; [CD-0249](.concord/law/decisions/CD-0249-decisions-carry-no-coverage-records.md); [reachability exceptions](.concord/docs/reachability-exceptions.v1.json) |
| Product law, priorities and documentation rules | [docs README](.concord/docs/README.md); [priorities](.concord/law/constitution/priorities.md) |
| Package and seam ownership | [core architecture](.concord/docs/core-architecture.md) §4 |
