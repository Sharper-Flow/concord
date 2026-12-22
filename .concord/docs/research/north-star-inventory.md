# North star inventory

Research record, 2026-12-21. **Not Product law, and not permission to delete anything.** Each class is a finding
about the repository at commit `11732e05452b9933024f12f80d35293743878b3d`.

## Question

Which parts of Concord prevent a named failure, and which can a redesign leave behind? The approved
[north star](https://linear.app/sharper-flow/document/concord-agentic-atlas-lifecycle-refactor-evidence-and-decisions-for-ff5e15994cde)
says that anyone can pick up a change cold and know what must be true, who decided it, what is still open and what
proves it, at the lowest cost per accepted change. Its five tests are truth, authority, continuity, proof and cost.

The [inventory data](north-star-inventory.v1.json) holds one row for every law file, workflow step, workflow action,
store table, role and agent operation. This record holds the result, the protections that are easy to lose, the
review result and the limits.

## Result

| Kind | Total | Keep | Replace | Remove |
|---|---|---|---|---|
| Law files | 139 | 79 | 49 | 11 |
| Workflow steps | 18 | 12 | 6 | 0 |
| Workflow actions | 21 | 12 | 5 | 4 |
| Store tables | 60 | 38 | 14 | 8 |
| Roles | 12 | 12 | 0 | 0 |
| Agent operations | 20 | 19 | 1 | 0 |
| **All** | **270** | **172** | **75** | **23** |

- **keep**: a named failure happens without the entry, and the entry is its right owner.
- **replace**: the failure is real, but the entry is the wrong form of the protection. `defect` says why:
  - `mixed` (31): live rules sit beside text that no longer binds or that another record owns;
  - `cost` (13): a named simpler form prevents the same failure;
  - `stale` (12): the text or the data describes something that is not so;
  - `duplicate` (9): another current record or table already holds it;
  - `unenforced` (10): the control exists but does not stop the failure it is there for.
- **remove**: no failure was found, or a named current entry already prevents it.

Read a `replace` law row as an edit, not a deletion, unless `first` says that the record can go. Only the clauses that
`first` or `parts` names for removal go. Every clause that the row does not mention stays. `first` holds what must exist
before the change, and `referrers` lists the files that cite the entry. A store table marked `replace` or `remove` has
`uses` instead: every line of Go outside the schema and its tests that reads, writes or names it.

### What the classes say

1. **Law needs editing more than deletion.** 49 of 139 law files are `replace` and 11 are `remove`. Most of the first group
   hold live rules beside spent ones, or two files state one rule.
2. **Some law contradicts other law or the code.** An agent that reads only one side acts on it:
   - CD-0006 D5 still says that a human must approve every law change. Its header and CD-0243 D2 limit approval to
     six classes.
   - CD-0015 allows a `supersedes` relation. CD-0036 D2 forbids it and the code refuses it.
   - The workflow contract calls premise confirmation an operator's act in sections 5.1 and 5.2 and an agent's in
     section 8.
   - CD-0060 declares seven child Domains. The registry has eleven.
   - The read tool contract (TS3, `.concord/law/specs/agent-read-tool-contract.md`) lists three read tools. The current
     surface has four.
   - The mutation tool contract (TS4, `.concord/law/specs/agent-mutation-tool-contract.md`) omits four operations that the
     current surface has.
   - CD-0005 allows nine tools. The tool budget (TS2, `.concord/law/specs/agent-tool-surface-budget.md`), which it names
     as binding, allows eight.
   - CD-0092 D2 says that `work_transition` is refused on the main checkout. CD-0094 and the code allow two of its
     operations there.
   - CD-0224 says that the `overlaps` read remains. The current surface does not have it.
   - CD-0201, CD-0203, CD-0013 and the workflow contract name functions that no longer exist.
3. **Some controls check that a claim was recorded, not that it is true.** Intake, premise confirmation and delivery
   store an agent's statement. Completion checks that the plan is closed and that the required statements exist. It does
   not check them against the work or the declared proof. One exception: intake refuses `already_handled` without
   verification evidence. These are among the `unenforced` rows.
4. **The store holds one approval in many tables.** Six `workflow_contract_*` child tables and
   `workflow_architecture_bindings` store parts of one approved contract. One document on the contract row can hold
   them, if every reader named in those rows still gets the same answer.
5. **Several mechanisms have readers but no writer.** No production code emits native-run, external-observation or
   Domain-observation events. New work cannot satisfy the `native_run` evidence kind.
6. **Review finds faults.** On the backup of 2026-12-16, 625 of 1,139 implement-step reviews and 97 of 982 final
   reviews ended in fixes. Both review levels are `keep`.

## Protections already lost or not working

| Protection | State at the pinned commit | Evidence |
|---|---|---|
| Detect a silent model substitution | Lost. Host routing left no requested model to compare with the one that ran. The stored model field is empty on all 3,221 instances in the backup. | [Atlas coordination scope](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/experiences/concord-coordination-scope.md#example-host-routing-replaces-named-providers), [PR 348](https://github.com/Sharper-Flow/concord/pull/348) |
| Scan Go dependencies for known vulnerabilities | Lost once, now restored and required. | [PR 2191](https://github.com/Sharper-Flow/concord/pull/2191), `.github/workflows/ci.yml:241` |
| Prove that every reachable workflow state has an exit | Lost. Commit `92707e1abb8150e44d12f49edcf91e3eca008416` removed the exhaustive checks. CD-0201 D2 and CD-0203 D3 still require them and name a function that no longer exists. | [PR 2286](https://github.com/Sharper-Flow/concord/pull/2286); [CON-2017](https://linear.app/sharper-flow/issue/CON-2017) is a live item with no exit |
| Stop completion when a declared proof is missing | Not enforced. Completion reads the plan, the premise confirmation and, except for research, the asserted delivery. 23 of 146 obligations declared on completed items have no bound evidence of that kind. | `internal/store/workflow_completion.go:62` |
| Hold work at an open operator question | Not enforced. All 14 plans that record an open operator question had already closed plan and implement; 12 of those items are completed. The backup does not show whether the operator answered elsewhere. | stored step plans in the backup of 2026-12-16 |

## Protections that are easy to lose

A redesign can drop each of these without any reader noticing. Replay each one against the successor before the
current owner goes. The named Go tests passed at the pinned commit.

| Failure to replay | How to replay it | Current test |
|---|---|---|
| Law changes while an operation is checking it | Take the law snapshot, commit a change to the law, then run the check; it must refuse. An unrelated commit must not refuse. A law change after approval must not stop the approved work. | `internal/store/law_boundary_test.go:227`, `internal/store/workflow_pin_retirement_test.go:31` |
| Unmerged law is read as current | Edit law in a worktree; resolution must return the committed text at the pinned commit. | `internal/store/law_snapshot_test.go:277` |
| Two sessions revise one contract | Send two different revisions at the same version; the second must refuse and leave the first intact. | Part: `internal/agent/contract_revision_dispatch_test.go:12` refuses a stale version. It does not send two competing revisions. |
| A retry after a lost response writes twice | Send the same call twice with one key; one record must exist. | Part: `internal/agent/capture_replay_test.go:9` for `capture`, `internal/agent/mutation_replay_durability_test.go:121` for `start_execution` and `internal/agent/contract_revision_dispatch_test.go:12` for `revise_intent`. This work did not check the other operations. |
| Power loss undoes an acknowledged approval | Record an approval and inspect the sync mode of its transaction; it must be FULL. | Part: `internal/store/durable_test.go:26` checks an empty durable transaction. `internal/agent/mutation_durability_test.go:76` checks that workflow actions, approvals among them, are declared durable. No test cuts the power. |
| A committed write is reported as failed | Pin a reader during commit; the caller must see success. Fail a commit after its effect may have landed; the caller must see a possible effect, never "none". | Part: `internal/store/durable_test.go:88` covers the reader. `internal/store/durable_failure_test.go:57` loses the reply to a real commit and checks that the store reports a possible effect. `internal/agent/durable_mutations_test.go:118` checks that a hand-built failure of that kind reaches the caller. No cited test covers the whole path. |
| A development build changes the live store | Open an installer-managed store from an unstamped build on every path; all must refuse. | `internal/store/release_managed_test.go:209`, `internal/store/unstamped_open_test.go:67` |
| A failed restore leaves half a store | Interrupt a restore; the destination must stay absent. | `internal/store/backup_test.go:231` |
| Two live items track one issue | Link a second live item to the same issue; it must refuse. | `internal/store/linear_link_collision_test.go:31` |
| A takeover overwrites newer work | Change the held attempt between the takeover check and its write; the takeover must refuse. | `internal/agent/workflow_start_takeover_test.go:131` |
| A new session cannot find the current step | Close and reopen the store; a new session must read the same step, contract and next actions. | `internal/agent/spine_resume_test.go:239` |
| Proof is bound to a run that never produced it | Bind a locator the named producer operation did not record; it must refuse. | `internal/store/evidence_bind_locator_mismatch_test.go:33` |
| A review is recorded without a valid reviewer, commit or link | Send a wrong reviewer, an empty commit and an empty link in turn; each must refuse. | `internal/store/workflow_review_attempt_test.go:12`, on the check itself |
| Work passes the contract step with no approval | Complete the step with no approved contract; it must refuse. | `internal/store/workflow_contract_step_closure_test.go:30` |
| Blocked work is offered as ready | Resolve an overlap with `blocks`; the blocked item must leave the ready list. | `internal/store/planning_operation_retirement_test.go:85` |
| Work reaches another Product without scope | Add a cross-Product membership without the grant; it must refuse before any write. | `internal/agent/cross_product_admission_test.go:151` |
| A silent model substitution | Request one model and run another; the difference must surface. | none |
| A state with no exit | List every unfinished plan state, also after each change of type. Each must admit an action that leaves it and must be able to reach the end. | Part: `internal/store/workflow_progress_invariant_test.go:93` and `internal/store/workflow_clarify_test.go:192` walk samples. Nothing checks every state. |
| Work passes an open operator question | Record an open question, then try to complete the plan step. | none |

## Independent check

Five checks shaped this version.

1. **First sample: failed.** 5 of 43 classes were wrong (11.6%). Every row was checked again.
2. **Second sample: 3 of 46 classes were wrong.** A new reviewer chose 46 rows (20 laws, 13 tables, 4 steps,
   4 actions, 3 operations, 2 roles) and classified them from a copy of the repository without the inventory. The
   inventory was committed before the reviewer answered. 35 of 46 classes matched. The same reviewer then read the
   published rows, reopened the sources and settled the 11 differences: 8 for the published class, 3 against it.
   It settled them from the sources and a list of the differences; its own first table was no longer in its context.
   **That is an error rate of 3 in 46, or 6.5%.** The reviewer picked hard rows on purpose, so the rate is not an
   estimate for the whole inventory. At least 2 of the 46 rows would have lost a live rule or check if followed.
3. **Check of every other row marked `replace` or `remove`: 79 rows.** Five reviewers asked what each row would lose.
   **45 of the 79 needed a correction.** The driving session sorted the reports: 36 rows would have lost a rule, broken
   a reader or missed a step the change depends on, and 9 had a smaller error. One class changed. All are corrected
   here.
4. **Third sample, keep rows included: 2 serious faults in 18 rows.** A new reviewer chose 24 rows by position and
   finished 18. One class was wrong and one row would have lost stored data. 8 more had a wrong or missing fact, and
   8 were clean. All are corrected here. This sample was not blind: the reviewer had already read the inventory.
5. **Random sample of the corrected inventory: no wrong class in 24 rows.** The rows were drawn by a seeded random draw,
   not chosen: 16 marked `replace` or `remove` and 8 marked `keep`. 1 of the 16 would have lost a rule, 5 rows had a
   wrong or missing fact, and 18 were clean. All 6 faults are corrected here. With only 16 rows, the true share of
   `replace` and `remove` rows that lose something could be as high as about 30%.
   To repeat the draw, take the data file at commit `931cd379444f93cbc44e1db2c134d49ac6870a72` and sort each group by kind and ID.
   Seed Python's `random.Random` with the text `60b866200dd8a1f4528a7c9b2cc3669e2141a1c4`, then call `sample` for 16 and
   `sample` for 8.

Two other attempts were thrown away: one reviewer opened the inventory too early, and one opened rows before it fixed
a sample.

The classes held up better than the instructions on what to keep, which often missed something. Trace each entry's
readers and clauses again before changing it, even where `first` looks complete.

## Method

- One row per thing that exists at the pinned commit. The brief for this work counted 50 store tables, 25 named
  `workflow_*`. A fresh store at schema 204 has 60, 28 of them named `workflow_*`.
- Research helpers classified the law files under one rubric. The driving session classified the other entries. After the
  first sample failed, helpers checked every row again, and four of them checked each claimed test by reading its
  assertions. The driving session settled the disagreements and checked every review finding before applying it.
- `basis` grades the evidence that the failure is real:
  - `incident` (26): a record shows the failure, or the situation that causes it;
  - `test` (43): the cited assertion fails when the failure happens. Where it covers only a part, the row says so;
  - `reasoned` (178): built from cited code or text. No cited record or test shows it;
  - `none` (23): no failure was found.
- A `reasoned` row can still have a test that this work did not find.
- Low use never decided a class. A law's own statement that it matters never counted as evidence.
- Rows that say "measured" use a verified store backup of 2026-12-16 at schema 202, or session counts on one host from
  2026-12-07 to 2026-12-21. A reader without that host cannot repeat them.

## Atlas basis

Atlas pages are pinned at commit `552e270465648d7c1004480b70ac4771440787db`.

| Choice | Atlas support | Departure | What would reverse it |
|---|---|---|---|
| Name the failure and its replay for every entry | [Controls accumulate](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/lessons/controls-accumulate.md#applying-the-lesson): hold removal to the same standard of evidence as addition | Atlas asks for this when a control is added. This inventory adds it afterwards, from code and text. | Replays that show the named failures do not match what the entries prevent |
| Record `remove` as a finding only | [Rule lifecycle](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/syntheses/rule-lifecycle.md#best-supported-answer): retiring rules by replay is a proposal, not a tested method | none | A tested retirement method |
| Trace each duplicate to its surviving owner | [Retire duplicate controls](https://github.com/Sharper-Flow/agentic-atlas/blob/552e270465648d7c1004480b70ac4771440787db/lessons/retire-duplicate-controls.md#applying-the-lesson) | Atlas says to exercise each failure before removal. This work names the replay and ran only the existing tests. | A replay in which the surviving owner misses the failure |
| Keep independent review at both levels | The same page: a distinctness check and a substitution check are not duplicates | Concord's own fix counts carry this choice, not an Atlas result | Seeded faults that the first review alone catches as often |

## Limits

- The classes judge the current text and code. They do not test a successor.
- Fix counts show that reviewers changed something. They do not show how serious each fault was.
- A test proves its own case. The list of protections is what this work found, not proof that nothing else is at risk.
- The third check read only `replace` and `remove` rows. A `keep` row has had less checking of its evidence.
- The faults that the random sample found suggest that some rows outside it still hold similar faults.
- Low-confidence rows are marked `"confidence": "low"`. Check them again before acting.

## Decisions for the caller

- Whether to restore the workflow exit check now or build it into the redesign.
- Whether attributed run reports are wanted. If so, build a writer for `native_run`; if not, retire the evidence kind
  with its tables and law.
- Which protection marked "none" or "Part" the first redesign slice must prove.
