# Concord Agent Instructions

Concord is a public Go Product coordination system for one installation per host,
operator-role humans and local AI agents. Linux amd64 is the only release platform.

## Authority

- Linear owns planning, only through Linear MCP
  ([development authority](.concord/law/specs/managed-development-authority.md)).
  Pull requests and required checks own review and merge evidence.
- Surface conflicts with accepted decisions; never silently narrow a contract.
- One branch and worktree per change; never implement on `main`. Host tools create,
  place, recover and remove worktrees ([CD-0088](.concord/law/decisions/CD-0088-host-owned-work-bootstrap-preserves-pre-readiness-authority.md)).
- Develop Concord with Concord agents and the workflow. Authorized workflow-defect
  repair and work already outside it follow
  [priorities](.concord/law/constitution/priorities.md#how-concords-own-development-runs-during-the-rebuild)
  and [CD-0122](.concord/law/decisions/CD-0122-concord-workflow-scope-and-defect-repair.md).
  Use general Build only when Concord cannot act because its generated profile or
  role prompt is defective or its plugin fails to load; make no Concord workflow
  writes for that repair and name CD-0122 D2 in the PR body.
- Only files under `.concord/law/` on the default branch are
  [law](.concord/law/constitution/law-folder-authority.md); this file is not.
  Before changing one of Concord's own rules, read
  [who may change it](.concord/law/constitution/priorities.md#lasting-requirements-and-current-design).
  The operator must first approve the exact text to add, amend, retire or stop
  meeting a lasting requirement. Change any other rule within scope; existing
  approvals and gates still apply.

## Boundaries

- Never hand-edit generated files (`DO NOT EDIT` headers or
  [agent definition](.opencode/agents/) frontmatter): change the manifest or schema
  and regenerate.
- Never hand-tag or hand-cut releases; releases are automated.
- New third-party Go dependencies, framework abstractions or runtime behavior
  require accepted issue or decision scope; modernc.org/sqlite is accepted.
  Adding or changing a repository dependency requires approval. The host typecheck in
  [`scripts/check-agent-contracts.py`](scripts/check-agent-contracts.py) changes
  none (`bun add --exact` installs pinned host
  declarations in a temporary staging workspace): run it;
  `--skip-host-typecheck` leaves local evidence incomplete.
- Do not populate reserved `workflows/` or `skills/` opportunistically.
- Push through the shared pre-push hook; fix failing gates, never bypass it. Clones
  without it need [setup](CONTRIBUTING.md#required-pre-push-preflight).
- Never put personal filesystem paths, machine names, private network details,
  local service addresses, private environment paths, copied private logs or
  private prior-development history in the repository, even temporarily. Use
  synthetic scenarios and reachable public sources.
- The store pools one SQLite connection. Never call an `s.db`-backed `*Store`
  method inside a transaction: it parks forever. Use a tx-scoped core
  ([`internal/store/doc.go`](internal/store/doc.go));
  [`internal/store/txscope_test.go`](internal/store/txscope_test.go) enforces it.
- Use Go 1.26 and the pinned [`go.mod`](go.mod) toolchain. Keep Go behavior,
  types, tests and errors in their owning package. Prefer structural invariants,
  typed failures, transactions and deterministic tests over heuristic inference.
  Conventional Commit titles determine release semver.

## Concord's deletion exemption

An approved plan's retirements include their tests, coverage and governing law.

CD-0243 D3 permits this retirement within assigned Concord work, including law
and capabilities, without per-deletion approval. Record why; use an
ordinary pull request with independent review and required CI. Apply D3's
exclusions and retained gates; never silently substitute the agreed outcome.
This exemption excludes other Products and lasting requirements.

## Where to look

| Question | Source |
|---|---|
| CLI inputs and JSON-stdin rules | `commandSpecs` in [`cmd/concord/main.go`](cmd/concord/main.go); `concord --help` |
| Branch verification contract | [CI](.github/workflows/ci.yml) |
| Local test workload and admission | [`bin/oc-test`](bin/oc-test) header |
| Test selection, widening and evidence | [`TESTING.md`](TESTING.md) |
| Quality tools and check commands | [tooling](.concord/tooling.v1.json) |
| Adapter layout, tests and Task ownership | [adapter README](adapter/opencode/README.md) |
| Generated files and inputs | [contracts](scripts/generate-agent-contracts.py); [profiles](scripts/generate-agent-profiles.py) |
| PR title grammar and semver effect | [title check](scripts/check-commit-title.py); [release script](scripts/release.py) |
| Release build and publication | [release workflow](.github/workflows/release.yml) |
| Proved versus merely present | Each decision's Verification section; [CD-0249](.concord/law/decisions/CD-0249-decisions-carry-no-coverage-records.md); [exceptions](.concord/docs/reachability-exceptions.v1.json) |
| Documentation rules | [docs README](.concord/docs/README.md) |
| Package and seam ownership | [core architecture](.concord/docs/core-architecture.md) §4 |
