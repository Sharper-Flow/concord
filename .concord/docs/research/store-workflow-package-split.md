# Workflow engine package split: does it earn its place?

This is the canonical research record for
[CON-2022](https://linear.app/sharper-flow/issue/CON-2022/one-store-package-holds-every-domain-and-needs-parallel-store-tx-and-q).

## Question and verdict

**Question.** Should the workflow engine move out of `internal/store` into its
own Go package, built only on a transaction-scoped interface, so that a nested
call through the single pooled SQLite connection cannot compile?

**Verdict: no.** The split does not earn its place. Keep one `store` package
and keep `TestTxScope` as the structural guard over the one-connection rule.

- A plain extraction does not reach the goal. The extracted package must
  import `internal/store`, and `store.Store` is exported, so workflow code
  could still take a `*store.Store` and compile a nested pool call.
- Reaching the goal needs a three-layer split. That split moves most shared
  store machinery into a new lower package and still keeps the guard.
- The workflow code already follows the rule that the split would enforce.
  The duplication the issue names mostly lies outside the workflow engine.

## Subject and method

- Subject: commit
  [`e625dd2602719742f0b2dd9136cc7776d6ad7d56`](https://github.com/Sharper-Flow/concord/commit/e625dd2602719742f0b2dd9136cc7776d6ad7d56).
- Workflow cluster (W): `internal/store/workflow*.go`, `workpin.go` and
  `generated_workflow_templates.go`, non-test files only. Rest (R): every other
  non-test file in `internal/store`.
- Dependency map: a `go/types` type check of the package's non-test files with
  the source importer reported 0 errors. Every identifier that resolves to a
  package-level object or method defined in another file counts as one
  reference. References are then grouped by cluster. Struct fields and local
  variables are excluded.
- Function inventories came from top-level `func` declarations.

## Findings

### The workflow code is already transaction-scoped

- W holds about 8.4k of the package's 27k production lines, in 32 files.
- W has one `*Store` method,
  `PrepareWorkflowActionProof` (`internal/store/workflow_preflight.go:61`).
  It has four functions that open a read transaction from the pool:
  `workflow_preflight.go:40`, `workflow_takeover.go:23`,
  `workflow_resume_read.go:35` and `:113`. `ReadWorkPin`
  (`workpin.go:51`) is a fifth pool-opening entry point.
- About 137 W functions take `*Transaction`, `queryer` or `*sql.Tx`.
- `TestTxScope` already refuses a transaction-scoped function that also takes
  or references `*Store` (`internal/store/txscope_test.go`, property 1). CD-0055
  names that test as the proof of the transaction-scope rule.
- The guard is syntactic and has one gap that matters here. It inspects
  functions whose parameters are transaction handles and closures passed to
  `Transact`, `TransactDurable`, `readSnapshot` or `ReadTransaction`. It does
  not inspect a function that holds `*Store` and opens its own read
  transaction with `beginReadTx`, which is how all five entry points above
  work. At the subject commit, none of them uses `s` or `s.db` after its
  transaction opens, so none makes a nested pool call. Design B would not
  close this gap: those entry points need both the pool and the transaction,
  so they would stay in the composing store layer.

### The Store/Tx duplication sits mostly outside the workflow engine

- The package has 73 `*Store` methods, about 150 functions ending in `Tx` and
  8 ending in `Q`.
- 27 `Tx` functions have a twin whose name differs only by the suffix and
  letter case, and one `Q` function has a twin. Four of those pairs are in W:
  `ReadWorkPin`, `ReadWorkflowResume`, `architectureBindingProductID` and
  `workflowPlanStepAttemptAdmission`. Most others serve trusted clients,
  Project locators, relation attribution and membership.
- 23 of the 28 pairs join a `*Store` entry point to a transaction-scoped
  core, the shape that `internal/store/doc.go` prescribes. The other five,
  including the last two W pairs, are two transaction openers that share a
  stem (`beginRead`, `beginWrite`), one `*sql.DB` entry point
  (`validateMembershipInvariants`), an adapter between transaction handles and
  a wrapper around a pure check. Moving the workflow engine to another package
  removes none of the pairs by itself.

### Workflow code needs much of the rest of the store

W uses 103 distinct R symbols. 65 of them have an unexported name or
receiver type (an estimate from capitalization, not a compiler inventory).

- `errors.go` alone takes 677 references: `newFailure` (271), `wrapFailure`
  (61) and the `Kind*` failure constants.
- `Event` (83), `queryer` (23), `Transaction` (13), the write scope
  (`writeScope`, `newWriteScope`, `applyEffect`, `appendEvent`,
  `ApplyOperationResult`), `workProjection`, `readWork`,
  `updateWorkVersionByID`, the law snapshot readers and knowledge-home
  resolution.

### The rest of the store calls back into workflow code

R uses 84 distinct W symbols, so a split creates an import cycle unless each
of these call sites moves or gains a hook:

| R file | References | What it needs from W |
|---|---|---|
| `operation.go` | 86 | The event registry `eventKindRegistry` (`operation.go:135`) registers workflow event kinds, payload validators and folds beside generic ones. |
| `lifecycle.go` | 12 | Workflow terminal, plan and contract behaviour in lifecycle folds. |
| `project_handoffs.go` | 11 | Workflow contract authority and plan storage. |
| `query.go` | 4 | Workflow law revision, contract authority and workflow read helpers. |
| `session_resume_read.go` | 3 | Workflow resume read and contract version inside the same snapshot as session identity. |
| `work_version_actions.go` | 3 | `workflowProjectionError` for write-failure classification. |
| `law_boundary.go`, `events.go`, `knowledge_authority.go`, `work_size_retirement.go` | 6 | Contract versions, advancement events and related helpers. |

Each inverted call site would be a seam with exactly one production adapter,
which is indirection, not a seam with something varying across it.

### Tests would move with the code

The 154 `workflow*_test.go` and `workpin*_test.go` files (20.6k lines) are all
internal `package store` tests that use unexported fixtures. A split relocates
or rewrites them.

### Repository surfaces that name store paths

A move also touches path-keyed surfaces, none of them Product law:
`internal/store/boundary_test.go` classifies files by the `internal/store/`
prefix, `.concord/docs/reachability-exceptions.v1.json` names store import
paths, and `.concord/docs/core-architecture.md` lists store entry points.
CD-0222 D2 derives Domain identity from the registry, never from paths, so the
Domain registry would not change.

## Designs compared

| Design | Meets "cannot compile"? | Cost | Twins removed? | Guard |
|---|---|---|---|---|
| A. `internal/workflow` imports `internal/store` | No: workflow code can still name `*store.Store`. | Breaks 84 back-references; exports about 65 symbols; moves 154 test files. | No | Unchanged |
| B. Tx-scoped core without `Store`, workflow on the core, store composes both | Yes, for workflow code. | The core absorbs errors, events, write scope, effect application, projections and law readers, which is most of the shared store. Breaks the same cycles and moves the same tests. | Not by itself | Still needed for the rest of the store and for the nil-comparison and open-cursor properties |
| C. One package, `TestTxScope` as the structural guard (chosen) | Enforced by the structural guard, not the compiler, except inside functions that open their own read transaction | None | No | Unchanged |
| D. Move only the five pool-opening workflow entry points | No: no package boundary | Small | No | Unchanged |

Only B reaches the stated end state. Its cost is a restructuring of most of the
store package, and it gives back a compiler check over code that already passes
the existing structural check. The guard stays either way, because the rest of
the store and the guard's nil-comparison and open-cursor properties still need
it. Neither B nor C covers the `beginReadTx` entry points; closing that gap is
a guard change, independent of any package split.

## Uncertainty

- The count of about 65 symbols needing export comes from identifier
  capitalization, not from compiling a split.
- Design B's exact core contents and adapter signatures were not designed, so
  its migration cost is an order-of-magnitude estimate.
- Revisit this verdict if the structural guard begins to miss real nested pool
  calls, or if a second adapter appears at the event registry or lifecycle
  seams.
