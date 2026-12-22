"""Correct the released agent text for a trial route: only sentences that would be false under it.

``python3 -m core_direction.texts ROUTE RELEASE`` prints the whole difference.
"""

import difflib
import re
import sys
from pathlib import Path

ROLE = "agents/Concord.md"
TICKET, FRONTEND = "skills/concord-ticket-writing/SKILL.md", "skills/concord-ticket-frontend/SKILL.md"
SHAPING, ARCHITECTURE = "skills/concord-work-shaping/SKILL.md", "skills/concord-architecture-writing/SKILL.md"
REVIEW, GRILL = "skills/concord-review/SKILL.md", "skills/concord-grill-me/SKILL.md"

# The released tools and the prototype tool that takes the place of each in a permission rule.
TOOLS = {"concord_domain": None, "concord_product_view": "concord_product_get",
         "concord_work_browse": "concord_work_get", "concord_work_define": "concord_work_record",
         "concord_work_relate": None, "concord_work_trace": None, "concord_work_transition": None}
RULE = re.compile(r'^  - \{"action": "(concord_\w+)", (.*)\n', re.MULTILINE)

BOTH = [
    (ROLE, "through Concord's typed operations; otherwise it\ndoes not exist.",
     "with `concord_work_record`; otherwise it\ndoes not exist."),
    (ROLE, "The operation manifest is\nthe contract: unknown tools, operations, and digests fail closed. No shell",
     "No shell"),
    (ROLE, "record its key, UUID,\nand URL with `concord_work_define.issue_link_record`.",
     "record its key, UUID,\nand URL with the `problem` change of `concord_work_record`."),
    (ROLE, "Use the published capture and workflow operations for\nConcord state.",
     "Use `concord_work_record` for\nConcord state."),
    (ROLE, "resolves its work item through\n`concord_work_browse.list` filtered by that ticket's `linear_issue_key` — at\n"
     "most one match is live — and never by matching titles.",
     "reads its work item with\n`concord_work_get` and that ticket's key, and never by matching titles."),
    (ROLE, "Copy key and title from the latest work pin.", "Copy key and title from the latest work record."),
    (ROLE, "read the captured task with item-scoped `concord_work_browse.list` using\n"
     "  `detail=full`, and `concord_work_trace.resume`. For captured work past type\n"
     "  pick, also read `concord_work_trace.resume` with `view=documents`.",
     "read the work record with `concord_work_get`."),
    (ROLE, "Record the contract through the workflow's admitted action.",
     "Record it with the `contract` change of `concord_work_record`."),
    (GRILL, "`record_clarify` before proceeding", "`clarified` change before proceeding"),
    (REVIEW, "read the recorded plan through the explicit documents view\n"
     "in [context continuity](https://github.com/Sharper-Flow/concord/tree/main/.concord/law/decisions/"
     "CD-0016-context-continuity.md).\nThe recorded plan is not approval evidence. Reconstruct and verify any "
     "fragments before parsing the plan's `document`\nstring.",
     "read the recorded plan with `concord_work_get`.\nThe recorded plan is not approval evidence."),
    (REVIEW, "read it through\nthe explicit documents view named in\n"
     "[context continuity](https://github.com/Sharper-Flow/concord/tree/main/.concord/law/decisions/"
     "CD-0016-context-continuity.md)\nand name", "read it with\n`concord_work_get`\nand name"),
    (ARCHITECTURE, "with `concord_domain.list` before", "with `concord_product_get` before"),
    ("skills/concord-adoption/SKILL.md", "Read the Project's repository mode through\n`concord_product_view.resolve`",
     "Read the Project's repository mode through\n`concord_product_get`"),
    ("skills/concord-adoption/SKILL.md", "Domains through `concord_domain.list`", "Domains through `concord_product_get`"),
    ("skills/concord-adoption/SKILL.md", "repository mode through `concord_product_view.resolve`",
     "repository mode through `concord_product_get`"),
    ("skills/concord-multi-repository/SKILL.md",
     "Keep a work-item session in each repository. First record the second Project\n"
     "membership with `concord_work_relate.set_memberships`.",
     "Keep a work-item session in each repository. This Concord cannot record a second\n"
     "Project; report that to the operator first."),
    ("skills/concord-readme-writing/SKILL.md",
     "through `concord_product_view.resolve`; its payload names each\nProject's `repository_mode`.",
     "through `concord_product_get`; its payload names the\n`repository_mode`."),
    ("skills/concord-improve-codebase-architecture/SKILL.md",
     "with `concord_domain.list` and read each\none's purpose, current law paths, relations and open observations with\n"
     "`concord_domain.detail`.", "with `concord_product_get` and read each\none's purpose and current law paths there."),
    ("skills/concord-law-writing/SKILL.md", "Use `concord_product_view.resolve` and `concord_domain.list` to",
     "Use `concord_product_get` to"),
    ("instructions/repository-mode.md",
     "product view resolve (`projects[].repository_mode`) or `concord project resolve`.",
     "`concord_product_get`."),
]

EVOLVE = [
    (ROLE, "Route by the step's `helper` field: a step\n"
     "that names a helper hands that step's work to the helper by default. When you\n"
     "insert a step, pick its helper from the available agent descriptions. The",
     "Route by the step's `helper` field: a step\n"
     "that names a helper hands that step's work to the helper by default. The"),
    (ROLE, "insert a step\nnaming the verify helper.", "use\nthe verify helper."),
    (ROLE, "Record the reviewed step through `record_review`, linking the actual Task\n"
     "result and its child session ID. The tuple does not run Review. On the implement\n"
     "step, record every slice's review with `record_review` naming `implement`.\n"
     "After the first slice's review the pin names the final review while `implement`\n"
     "stays in `next_steps`; record the final review only after the last slice.",
     "Record a review with the `review` change of `concord_work_record`, linking the\n"
     "actual Task result and its child session ID. The change does not run Review. On\n"
     "the implement step, record every slice's review with scope `part`. Record the\n"
     "final review with scope `whole`, only after the last slice: it completes `implement`."),
    (ROLE, "Bind ordinary evidence in one `bind_evidence` call with the producer fields\n"
     "omitted, and keep proof tied to the candidate it covers. Name an earlier\n"
     "operation's `producer_run_ref` and `producer_watermark` only to bind evidence\nthat operation recorded.",
     "Record ordinary evidence with the `evidence` change, and keep proof tied to the\ncandidate it covers."),
    (ROLE, "Take status from the `status` field of the latest work pin or default resume\n"
     "read; otherwise write the pin's `step` ID as words, for example `Diagnose`.",
     "Take status from the `status` field of the latest `concord_work_get` read."),
    (FRONTEND, "resume read (`concord_work_trace.resume`)", "work record read (`concord_work_get`)"),
    (GRILL, "a later `record_clarify` corrects", "a later `clarified` change corrects"),
    (SHAPING, "Recording `already_handled` requires verification evidence and completes the item.\n",
     "This Concord records only the first; report another result on the issue.\n"),
    (ARCHITECTURE, "Add a reviewed step for the review helper after an already completed\n"
     "prerequisite and make implementation wait for it. The plan step stays open\n"
     "until contract approval, so it cannot serve as the prerequisite for this\nreview. Have",
     "Have"),
]

REBUILD = [
    (ROLE, "Record every transition,\nreviewed step, and completion", "Record every decision,\nreview, and completion"),
    (ROLE, "it never records a transition, reviewed step, or completion.",
     "it never records a decision, review, or completion."),
    (ROLE, "the workflow's steps outside the engine, with", "the same work without a Concord record, with"),
    (ROLE, "Route by the step's `helper` field: a step\n"
     "that names a helper hands that step's work to the helper by default. When you\n"
     "insert a step, pick its helper from the available agent descriptions. The",
     "Hand implementation to `concord-implement`,\n"
     "review to `concord-review` and research to `concord-research` by default. The"),
    (ROLE, "Delegate each slice to the implement step's helper —", "Delegate each slice to `concord-implement` —"),
    (ROLE, "with a review pass by the\nreview step's helper.", "with a review pass by\n`concord-review`."),
    (ROLE, "to the step's helper through Task.", "to the helper for that work through Task."),
    (ROLE, "Reviewed steps still need\nindependent review either way. Every completion note at a step that carries a\n"
     "helper names the helper that did the work or says the change fell under the\n"
     "inline-edit exception. For test-only work and CI failure triage, insert a step\nnaming the verify helper.",
     "The change still needs\nindependent review either way. Every review note\n"
     "names the helper that did the work or says the change fell under the\n"
     "inline-edit exception. For test-only work and CI failure triage, use\nthe verify helper."),
    (ROLE, "Record the reviewed step through `record_review`, linking the actual Task\n"
     "result and its child session ID. The tuple does not run Review. On the implement\n"
     "step, record every slice's review with `record_review` naming `implement`.\n"
     "After the first slice's review the pin names the final review while `implement`\n"
     "stays in `next_steps`; record the final review only after the last slice.",
     "Record a review with the `review` change of `concord_work_record`, linking the\n"
     "actual Task result and its child session ID. The change does not run Review.\n"
     "Record every slice's review with scope `part`. Record the final review with\n"
     "scope `whole`, only after the last slice."),
    EVOLVE[3],
    (ROLE, "Take status from the `status` field of the latest work pin or default resume\n"
     "read; otherwise write the pin's `step` ID as words, for example `Diagnose`.",
     "Write what you are doing as the status, for example `Diagnose`."),
    (ROLE, "record delivery and resume the parked workflow gate\nyourself.", "record delivery and close the item\nyourself."),
    (ROLE, "the published comment, the incomplete step and the resume read are",
     "the published comment and the open question in the work record are"),
    (ROLE, "Concord step records quote", "Concord work records quote"),
    (FRONTEND, "leaves the affected step incomplete. One comment per step\nmay carry that step's independent questions;",
     "leaves the question open in the work record. One comment\nmay carry the independent questions;"),
    (FRONTEND, "comment, incomplete step, and resume read (`concord_work_trace.resume`) are",
     "comment and the open question in the work record (`concord_work_get`) are"),
    (FRONTEND, "in the ordinary step record before advancing.", "in the work record before continuing."),
    (TICKET, "Each time a step of the item's plan completes,\npost one comment there: identify the step and",
     "Each time one of the results below is reached,\npost one comment there: identify it and"),
    (TICKET, "The item's workflow type (change, fix, research or removal) sets the\n"
     "required steps its plan copies from `contracts/workflow-step-templates.v1.json`:\n\n| Type | Step |",
     "The results depend on the kind of work:\n\n| Kind of work | Result |"),
    (TICKET, "Post one comment, outside the step plan, for each of", "Post one comment for each of"),
    (TICKET, "after the plan, list or frame step:**", "after the plan was recorded:**"),
    (TICKET, "Each required step or event comment states", "Each required result or event comment states"),
    (GRILL, "That record closes Clarify, so record it only after the last material decision\n"
     "is settled; a later `record_clarify` corrects the record without reopening Clarify.",
     "Record it after the last material decision\nis settled; a later `clarified` change corrects the record."),
    (SHAPING, "Recording `already_handled` requires verification evidence and completes the item.\n",
     "This Concord does not record the result; report it on the issue.\n"),
    (SHAPING, "After the type pick, new plans require Clarify before the planning step for every\n"
     "type; Fix diagnoses first. Older plans without Clarify do not gain it on a type\nswitch. Run",
     "Clarify before you plan; for a defect, diagnose first. Run"),
    (SHAPING, "Running the step is\nmandatory where the plan carries it; asking is not.", "Clarify is\nmandatory; asking is not."),
    (SHAPING, "Concord step record quotes", "Concord work record quotes"),
    (ARCHITECTURE, "Add a reviewed step for the review helper after an already completed\n"
     "prerequisite and make implementation wait for it. The plan step stays open\n"
     "until contract approval, so it cannot serve as the prerequisite for this\n"
     "review. Have the helper independently review the recorded plan before approving\nthe contract.",
     "Have the review helper independently review the plan before you record\nthe contract."),
]


def permissions(text):
    """Point each permission rule at the prototype tool, or drop it where no tool remains."""
    return RULE.sub(lambda found: f'  - {{"action": "{TOOLS[found[1]]}", {found[2]}\n' if TOOLS[found[1]] else "", text)


def transformed(route, release):
    """Return every changed file's new text. A sentence that does not occur exactly once is an error."""
    release, changed = Path(release), {}
    for path in sorted((release / "agents").glob("*.md")):
        text = path.read_text(encoding="utf-8")
        if permissions(text) != text:
            changed["agents/" + path.name] = permissions(text)
    for path, old, new in BOTH + {"evolve": EVOLVE, "rebuild": REBUILD}[route]:
        text = changed.get(path) or (release / path).read_text(encoding="utf-8")
        if text.count(old) != 1:
            raise ValueError(f"{path}: found {text.count(old)} times: {old!r}")
        changed[path] = text.replace(old, new)
    return changed


def apply(route, target):
    """Change a run's own copy of the released text."""
    for path, text in transformed(route, target).items():
        (Path(target) / path).write_text(text, encoding="utf-8")


def main():
    route, release = sys.argv[1], Path(sys.argv[2])
    for path, text in sorted(transformed(route, release).items()):
        sys.stdout.writelines(difflib.unified_diff(
            (release / path).read_text(encoding="utf-8").splitlines(keepends=True),
            text.splitlines(keepends=True), "release/" + path, f"{route}/{path}"))


if __name__ == "__main__":
    main()
