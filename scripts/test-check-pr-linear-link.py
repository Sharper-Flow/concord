#!/usr/bin/env python3
"""Tests for scripts/check-pr-linear-link.py — the guard must require exactly
one non-closing Related-to line on work/work-* pull requests, refuse closing
phrases in the title and the body of every pull request (Linear parses both),
and pass branches without closing phrases and non-PR events."""
import importlib.util
import json
import subprocess
import sys
import tempfile
from pathlib import Path
from unittest.mock import patch

ROOT = Path(__file__).resolve().parent.parent

spec = importlib.util.spec_from_file_location(
    "check_pr_linear_link", Path(__file__).with_name("check-pr-linear-link.py")
)
guard = importlib.util.module_from_spec(spec)
spec.loader.exec_module(guard)

# The check owns `.github/workflows/pr-linear-link.yml` because a pull
# request `types` list is a workflow-level trigger field: adding `edited`
# inside ci.yml would re-run every CI job on a body edit.
GUARD_WORKFLOW = ROOT / ".github/workflows/pr-linear-link.yml"
CI_WORKFLOW = ROOT / ".github/workflows/ci.yml"


def test_work_branch_without_related_line_is_rejected() -> None:
    ok, detail = guard.check_pr_link("work/work-421f82d67e7aa19c64a35bda", "feat: add a thing", "feat: add a thing")
    assert not ok, "a work pull request without the line must be rejected"
    assert "Related to <TEAM>-<n>" in detail, detail


def test_related_to_line_is_accepted() -> None:
    body = "feat: add a thing\n\nRelated to CON-427\n"
    ok, detail = guard.check_pr_link("work/work-abc", "feat: add a thing", body)
    assert ok, detail
    assert "CON-427" in detail, detail


def test_related_to_requires_the_whole_line() -> None:
    body = "This change relates to CON-427 and more.\nRelated to stuff CON-427 done"
    ok, _ = guard.check_pr_link("work/work-abc", "feat: add a thing", body)
    assert not ok, "an inline mention must not satisfy the contract"


def test_team_key_vocabulary() -> None:
    ok, _ = guard.check_pr_link("work/work-abc", "feat: add a thing", "Related to ENG-123\n")
    assert ok, "alphanumeric team keys must be accepted"
    ok, _ = guard.check_pr_link("work/work-abc", "feat: add a thing", "Related to con-427\n")
    assert not ok, "a lowercase key is not a Linear issue key"


def test_closing_phrase_is_rejected_even_with_related_line() -> None:
    body = "Related to CON-427\n\nFixes CON-999\n"
    ok, detail = guard.check_pr_link("work/work-abc", "feat: add a thing", body)
    assert not ok, "a closing phrase must fail the check"
    assert "CON-999" in detail, detail
    assert "CD-0213 D5 leaves issue status" in detail, detail
    assert "Linear MCP server or the operator" in detail, detail


# Linear's closing magic words, verbatim from https://linear.app/docs/github.
LINEAR_CLOSING_WORDS = [
    "close", "closes", "closed", "closing",
    "fix", "fixes", "fixed", "fixing",
    "resolve", "resolves", "resolved", "resolving",
    "complete", "completes", "completed", "completing",
    "implement", "implements", "implemented", "implementing",
    "linear issue",
]


def test_every_linear_closing_word_is_rejected_mid_line() -> None:
    for word in LINEAR_CLOSING_WORDS:
        body = f"Related to CON-427\n\nThe merge {word} CON-999 outright.\n"
        ok, detail = guard.check_pr_link("work/work-abc", "feat: add a thing", body)
        assert not ok, f"{word!r} mid-line before the key must fail the check: {detail}"
        assert "CON-999" in detail, (word, detail)


def test_every_linear_closing_word_is_rejected_at_line_start() -> None:
    for word in LINEAR_CLOSING_WORDS:
        body = f"Related to CON-427\n\n{word.capitalize()}: CON-999\n"
        ok, detail = guard.check_pr_link("work/work-abc", "feat: add a thing", body)
        assert not ok, f"{word!r} at line start must fail the check: {detail}"
        assert "CON-999" in detail, (word, detail)


def test_closing_detection_is_case_insensitive() -> None:
    for word in ("FIXES", "Linear Issue", "Resolving"):
        ok, detail = guard.check_pr_link("work/work-abc", "feat: add a thing", f"{word} CON-999\n")
        assert not ok, f"{word!r} must fail the check: {detail}"
        assert "CON-999" in detail, (word, detail)


def test_a_key_before_the_word_is_not_a_closing_phrase() -> None:
    body = "Related to CON-427\n\nCON-999 was closed last quarter by a different change.\n"
    ok, _ = guard.check_pr_link("work/work-abc", "feat: add a thing", body)
    assert ok, "the word after the key is prose, not a closing phrase"


def test_a_closing_word_without_a_key_after_it_is_not_a_closing_phrase() -> None:
    body = "Related to CON-427\n\nThis change fixes the flaky drain test suite.\n"
    ok, _ = guard.check_pr_link("work/work-abc", "feat: add a thing", body)
    assert ok, "a closing word with no issue key after it must stay accepted"


def test_a_word_that_merely_contains_a_closing_word_is_not_a_closing_phrase() -> None:
    body = "Related to CON-427\n\nThe fixer CON-999 ships in a follow-up.\n"
    ok, _ = guard.check_pr_link("work/work-abc", "feat: add a thing", body)
    assert ok, "fixer is not a closing word"


# Linear accepts a closing magic word before a Linear issue URL as well as a
# bare key (https://linear.app/docs/github): `Fixes
# https://linear.app/workspace/issue/ENG-123/title` closes ENG-123 too.


def test_every_linear_closing_word_is_rejected_before_a_linear_issue_url() -> None:
    for word in LINEAR_CLOSING_WORDS:
        body = (
            "Related to CON-427\n\n"
            f"{word.capitalize()} https://linear.app/example/issue/CON-999/some-slug\n"
        )
        ok, detail = guard.check_pr_link("work/work-abc", "feat: add a thing", body)
        assert not ok, f"{word!r} before a Linear issue URL must fail the check: {detail}"
        assert "CON-999" in detail, (word, detail)


def test_a_closing_word_before_a_slugless_linear_issue_url_is_rejected() -> None:
    body = "Related to CON-427\n\nFixes https://linear.app/example/issue/CON-999\n"
    ok, detail = guard.check_pr_link("work/work-abc", "feat: add a thing", body)
    assert not ok, "a Linear issue URL without a slug still closes the issue"
    assert "CON-999" in detail, detail


def test_a_closing_word_before_a_linear_issue_url_in_the_title_is_rejected() -> None:
    ok, detail = guard.check_pr_link(
        "work/work-abc",
        "Fixes https://linear.app/example/issue/CON-77/title",
        "Related to CON-427\n",
    )
    assert not ok, "a Linear issue URL after a closing word in the title must fail the check"
    assert "title" in detail and "CON-77" in detail, detail


def test_a_closing_word_before_a_non_linear_url_is_not_a_closing_phrase() -> None:
    body = "Related to CON-427\n\nFixes https://github.com/example/repo/issues/999\n"
    ok, _ = guard.check_pr_link("work/work-abc", "feat: add a thing", body)
    assert ok, "a GitHub issue URL is not a Linear issue and closes nothing here"


def test_a_linear_issue_url_without_a_closing_word_is_prose() -> None:
    body = "Related to CON-427\n\nSee https://linear.app/example/issue/CON-999/some-slug for context.\n"
    ok, _ = guard.check_pr_link("work/work-abc", "feat: add a thing", body)
    assert ok, "a bare Linear issue URL with no closing word links, but closes nothing"


def test_a_linear_issue_url_that_is_not_an_issue_page_is_not_a_closing_phrase() -> None:
    body = "Related to CON-427\n\nFixes https://linear.app/example/project/CON-999\n"
    ok, _ = guard.check_pr_link("work/work-abc", "feat: add a thing", body)
    assert ok, "a linear.app URL without /issue/ does not name an issue key"


# Linear parses a closing magic word in the pull request title as well as the
# body (https://linear.app/docs/github), so the title gets the same scan.


def test_a_closing_phrase_in_the_title_is_rejected() -> None:
    ok, detail = guard.check_pr_link("work/work-abc", "Fixes CON-427", "Related to CON-999\n")
    assert not ok, "a work pull request titled with a closing phrase must be rejected"
    assert "title" in detail, detail
    assert "CON-427" in detail, detail
    assert "CD-0213 D5 leaves issue status" in detail, detail
    assert "Linear MCP server or the operator" in detail, detail


def test_every_linear_closing_word_is_rejected_in_the_title() -> None:
    for word in LINEAR_CLOSING_WORDS:
        ok, detail = guard.check_pr_link("work/work-abc", f"{word.capitalize()} CON-999", "Related to CON-427\n")
        assert not ok, f"{word!r} in the title must fail the check: {detail}"
        assert "CON-999" in detail, (word, detail)


def test_title_closing_detection_is_case_insensitive() -> None:
    ok, detail = guard.check_pr_link("work/work-abc", "FIXES CON-999", "Related to CON-427\n")
    assert not ok, "an uppercase closing word in the title must fail the check"
    assert "CON-999" in detail, detail


def test_a_title_without_a_closing_phrase_passes() -> None:
    ok, detail = guard.check_pr_link("work/work-abc", "concord: add the thing", "Related to CON-427\n")
    assert ok, detail


def test_a_title_closing_word_without_a_key_is_prose() -> None:
    ok, _ = guard.check_pr_link("work/work-abc", "Fix the flaky drain suite", "Related to CON-427\n")
    assert ok, "a closing word with no issue key after it must stay accepted"


def test_a_title_key_before_the_word_is_prose() -> None:
    ok, _ = guard.check_pr_link("work/work-abc", "CON-999 was fixed elsewhere", "Related to CON-427\n")
    assert ok, "the word after the key is prose, not a closing phrase"


def test_a_title_mention_is_not_the_related_line() -> None:
    ok, _ = guard.check_pr_link("work/work-abc", "Related to CON-427", "no line here")
    assert not ok, "the Related-to line is required in the body, not the title"


# A closing word directly before any <TEAM>-<n> token refuses, whatever the
# token means. Whether Linear acts on it depends on which teams and issues the
# workspace holds, and the check does not read the workspace: a fixed team list
# would let a team created later close issues unchecked. Ordinary prose of the
# same shape refuses too, and the refusal tells the author how to reword it.
REWORD = "put another word between the closing word and the token, or drop the closing word"


def test_a_future_team_key_after_a_closing_word_is_refused() -> None:
    ok, detail = guard.check_pr_link("work/work-abc", "feat: add a thing", "Related to CON-427\n\nCloses FUTURETEAM-1\n")
    assert not ok, "a key from a team that does not exist yet must still refuse"
    assert "FUTURETEAM-1" in detail, detail


def test_sha256_prose_after_a_closing_word_is_refused() -> None:
    body = "Related to CON-427\n\nImplements SHA-256 digests for the store.\n"
    ok, detail = guard.check_pr_link("work/work-abc", "feat: add a thing", body)
    assert not ok, "SHA-256 has the shape of an issue key and SHA is a team, so it must refuse"
    assert "'Implements SHA-256'" in detail, detail
    assert REWORD in detail, detail


def test_utf8_prose_after_a_closing_word_is_refused_with_rewording_guidance() -> None:
    body = "Related to CON-427\n\nThe decoder reads complete UTF-8 sequences.\n"
    ok, detail = guard.check_pr_link("work/work-abc", "feat: add a thing", body)
    assert not ok, "UTF-8 has the shape of an issue key, so it must refuse"
    assert detail.startswith("the body has the closing phrase 'complete UTF-8',"), detail
    assert "closing UTF-8 if such an issue exists" in detail, "the refusal must not claim UTF-8 is an issue"
    assert REWORD in detail, detail
    assert "Related to <TEAM>-<n>" in detail, detail


def test_the_refusal_quotes_every_closing_phrase_it_found() -> None:
    body = "Related to CON-427\n\nFixes CON-1 and then Resolves https://linear.app/example/issue/CON-2/slug\n"
    ok, detail = guard.check_pr_link("work/work-abc", "feat: add a thing", body)
    assert not ok, detail
    assert "'Fixes CON-1'" in detail, detail
    assert "'Resolves https://linear.app/example/issue/CON-2'" in detail, detail


def test_a_title_refusal_quotes_the_title_phrase() -> None:
    ok, detail = guard.check_pr_link("work/work-abc", "fix: complete UTF-8 decoding", "Related to CON-427\n")
    assert not ok, detail
    assert "title" in detail and "'complete UTF-8'" in detail, detail
    assert REWORD in detail, detail


def test_the_refusal_names_the_rule_and_the_link_fix() -> None:
    body = "Related to CON-427\n\nThe decoder reads complete UTF-8 sequences.\n"
    ok, detail = guard.check_pr_link("work/work-abc", "feat: add a thing", body)
    assert not ok, detail
    assert "never put a closing word directly before an issue key" in detail, detail
    assert "Linear ignores a negation before the word" in detail, detail
    assert "'Related to <TEAM>-<n>' line in the body" in detail, detail


def test_rewording_the_prose_passes() -> None:
    body = "Related to CON-427\n\nThe decoder reads complete, valid UTF-8 sequences.\n"
    ok, detail = guard.check_pr_link("work/work-abc", "feat: add a thing", body)
    assert ok, detail


def test_non_work_branch_passes_without_a_body() -> None:
    ok, detail = guard.check_pr_link("feature/thing", "", "")
    assert ok, detail
    assert "not a Concord work branch" in detail, detail


# Linear ignores a negation before a closing word, so a slice that says it
# does not complete its issue still moves that issue to Done at merge. These
# sentences are verbatim from slice pull requests on non-work branches whose
# merges did exactly that, so the closing-word scan cannot stop at
# work/work-* branches.
INCIDENT_SLICES = [
    ("con-1320-durable-owner", "This does not complete CON-1320."),
    ("fix-con-1100-law-rule-evidence", "This PR does not close CON-1100 or claim whole-record acceptance."),
    ("test-con-1100-removal-confirmation", "It does not complete CON-1100 or qualify its whole-record coverage pointers."),
]


def test_incident_closing_wordings_on_non_work_branches_are_rejected() -> None:
    for branch, sentence in INCIDENT_SLICES:
        ok, detail = guard.check_pr_link(branch, "fix: deliver one slice of a larger issue", f"{sentence}\n")
        assert not ok, f"the incident wording from {branch!r} must fail the check: {detail}"


def test_incident_closing_wording_in_a_non_work_title_is_rejected() -> None:
    ok, detail = guard.check_pr_link(
        "con-1320-durable-owner",
        "fix(store): this does not complete CON-1320",
        "one slice of a larger issue\n",
    )
    assert not ok, "an incident wording in a non-work title must fail the check"
    assert "title" in detail and "CON-1320" in detail, detail


def test_cli_rejects_non_work_pull_request_incident_body() -> None:
    with tempfile.TemporaryDirectory() as directory:
        event_path = Path(directory) / "event.json"
        event_path.write_text(
            json.dumps(
                {
                    "pull_request": {
                        "head": {"ref": "fix-con-1100-law-rule-evidence"},
                        "title": "fix(conflicts): qualify existing law-change rule evidence",
                        "body": "This PR does not close CON-1100 or claim whole-record acceptance.\n",
                    }
                }
            ),
            encoding="utf-8",
        )
        result = subprocess.run(
            [sys.executable, str(Path(__file__).with_name("check-pr-linear-link.py")), "pull_request", str(event_path)],
            capture_output=True,
            text=True,
        )
    assert result.returncode == 1, result.stdout
    assert "closing phrase" in result.stdout and "CON-1100" in result.stdout, result.stdout


QUEUE_REF = "refs/heads/gh-readonly-queue/main/pr-1350-6dc40f1b3d345e898fec2f0e7a9fe9518c9336bd"


def test_merge_group_resolves_the_queued_pull_request() -> None:
    calls = []

    def runner(argv, **kwargs):
        calls.append(argv)
        payload = {"headRefName": "work/work-abc", "title": "feat: add a thing", "body": "Related to CON-425\n"}
        return subprocess.CompletedProcess(argv, 0, stdout=json.dumps(payload), stderr="")

    pr = guard.resolve_pr("merge_group", {"merge_group": {"head_ref": QUEUE_REF}}, runner)
    assert pr["headRefName"] == "work/work-abc", pr
    assert pr["title"] == "feat: add a thing", pr
    assert pr["body"] == "Related to CON-425\n", pr
    assert calls == [["gh", "pr", "view", "1350", "--json", "headRefName,title,body"]], calls
    ok, _ = guard.check_pr_link(pr["headRefName"], pr["title"], pr["body"])
    assert ok, "a merge queue entry carrying the line must pass"


def test_merge_group_checks_the_queued_work_branch() -> None:
    def runner(argv, **kwargs):
        payload = {"headRefName": "work/work-abc", "title": "feat: add a thing", "body": "no link"}
        return subprocess.CompletedProcess(argv, 0, stdout=json.dumps(payload), stderr="")

    pr = guard.resolve_pr("merge_group", {"merge_group": {"head_ref": QUEUE_REF}}, runner)
    ok, _ = guard.check_pr_link(pr["headRefName"], pr["title"], pr["body"])
    assert not ok, "a queued work branch without the line must fail"


def test_merge_group_checks_the_queued_title() -> None:
    def runner(argv, **kwargs):
        payload = {"headRefName": "work/work-abc", "title": "Fixes CON-77", "body": "Related to CON-425\n"}
        return subprocess.CompletedProcess(argv, 0, stdout=json.dumps(payload), stderr="")

    pr = guard.resolve_pr("merge_group", {"merge_group": {"head_ref": QUEUE_REF}}, runner)
    ok, detail = guard.check_pr_link(pr["headRefName"], pr["title"], pr["body"])
    assert not ok, "a queued work branch whose title closes an issue must fail"
    assert "title" in detail and "CON-77" in detail, detail


def test_unrecognized_merge_group_ref_refuses() -> None:
    try:
        guard.resolve_pr("merge_group", {"merge_group": {"head_ref": "refs/heads/work/work-abc"}}, None)
    except SystemExit as err:
        assert "merge queue head" in str(err), err
    else:
        raise AssertionError("an unrecognized merge queue ref must refuse closed")


def test_gh_failure_refuses() -> None:
    def runner(argv, **kwargs):
        return subprocess.CompletedProcess(argv, 1, stdout="", stderr="no pull request found")

    try:
        guard.resolve_pr("merge_group", {"merge_group": {"head_ref": QUEUE_REF}}, runner)
    except SystemExit as err:
        assert "cannot read pull request" in str(err), err
    else:
        raise AssertionError("a failed gh read must refuse closed")


def test_cli_passes_on_non_pull_request_events() -> None:
    with tempfile.TemporaryDirectory() as directory:
        event_path = Path(directory) / "event.json"
        event_path.write_text(json.dumps({}), encoding="utf-8")
        exit_code = subprocess.run(
            [sys.executable, str(Path(__file__).with_name("check-pr-linear-link.py")), "push", str(event_path)],
            capture_output=True,
            text=True,
        ).returncode
    assert exit_code == 0, "a push event has no pull request to check"


def test_cli_rejects_work_pull_request_missing_line() -> None:
    with tempfile.TemporaryDirectory() as directory:
        event_path = Path(directory) / "event.json"
        event_path.write_text(
            json.dumps({"pull_request": {"head": {"ref": "work/work-abc"}, "body": "no line here"}}),
            encoding="utf-8",
        )
        result = subprocess.run(
            [sys.executable, str(Path(__file__).with_name("check-pr-linear-link.py")), "pull_request", str(event_path)],
            capture_output=True,
            text=True,
        )
    assert result.returncode == 1, result.stdout
    assert "Related to <TEAM>-<n>" in result.stdout, result.stdout


def test_cli_rejects_work_pull_request_closing_title() -> None:
    with tempfile.TemporaryDirectory() as directory:
        event_path = Path(directory) / "event.json"
        event_path.write_text(
            json.dumps({"pull_request": {"head": {"ref": "work/work-abc"}, "title": "Fixes CON-427", "body": "Related to CON-427\n"}}),
            encoding="utf-8",
        )
        result = subprocess.run(
            [sys.executable, str(Path(__file__).with_name("check-pr-linear-link.py")), "pull_request", str(event_path)],
            capture_output=True,
            text=True,
        )
    assert result.returncode == 1, result.stdout
    assert "title" in result.stdout and "CON-427" in result.stdout, result.stdout


def test_missing_or_invalid_head_metadata_refuses_on_both_events() -> None:
    for head_ref in (None, "", False, 0, [], {}):
        for event_name in ("pull_request", "merge_group"):
            pr = {}
            if head_ref is not None:
                pr["headRefName"] = head_ref

            def runner(argv, **kwargs):
                return subprocess.CompletedProcess(argv, 0, stdout=json.dumps(pr), stderr="")

            event = {"merge_group": {"head_ref": QUEUE_REF}} if event_name == "merge_group" else {
                "pull_request": {"head": {"ref": head_ref}},
            }
            try:
                guard.resolve_pr(event_name, event, runner)
            except SystemExit as err:
                assert "headRefName" in str(err), err
            else:
                raise AssertionError((event_name, head_ref, "missing branch must not exempt linkage"))


def test_bad_queue_json_refuses() -> None:
    for payload in ("[]", "not json"):
        def runner(argv, **kwargs):
            return subprocess.CompletedProcess(argv, 0, stdout=payload, stderr="")
        try:
            guard.resolve_pr("merge_group", {"merge_group": {"head_ref": QUEUE_REF}}, runner)
        except SystemExit as err:
            assert "cannot read pull request" in str(err), err
        else:
            raise AssertionError(payload)


def test_cli_ad_hoc_branch_passes_at_any_size() -> None:
    with tempfile.TemporaryDirectory() as directory:
        event_path = Path(directory) / "event.json"
        pr = {"head": {"ref": "ad-hoc"}, "additions": 7000, "deletions": 201, "changed_files": 221, "body": ""}
        event_path.write_text(json.dumps({"action": "opened", "pull_request": pr}), encoding="utf-8")
        result = subprocess.run(
            [sys.executable, str(Path(guard.__file__)), "pull_request", str(event_path)],
            capture_output=True, text=True,
        )
    assert result.returncode == 0, result.stdout + result.stderr


def test_body_file_copies_event_and_queue_content_verbatim() -> None:
    original = "Related to CON-425\n\n$(echo literal) — `body`\r\n"
    with tempfile.TemporaryDirectory() as folder:
        event_file = Path(folder) / "event.json"
        body_file = Path(folder) / "body"
        event_file.write_text(json.dumps({
            "pull_request": {"head": {"ref": "work/work-abc"}, "body": original},
        }), encoding="utf-8")
        assert guard.main(["pull_request", str(event_file), "--pr-body-file", str(body_file)]) == 0
        assert body_file.read_bytes() == original.encode("utf-8")
        body_file.unlink()
        event_file.write_text(json.dumps({"merge_group": {"head_ref": QUEUE_REF}}), encoding="utf-8")
        with patch.object(guard, "read_queued_pr", return_value={"headRefName": "work/work-abc", "body": original}):
            assert guard.main(["merge_group", str(event_file), "--pr-body-file", str(body_file)]) == 0
        assert body_file.read_bytes() == original.encode("utf-8")


def test_rule_approvals_use_pinned_event_revisions_and_shared_body() -> None:
    text = GUARD_WORKFLOW.read_text(encoding="utf-8")
    assert "fetch-depth: 0" in text
    assert "github.event.merge_group.base_sha || github.event.pull_request.base.sha" in text
    assert "github.event.merge_group.head_sha || github.event.pull_request.head.sha" in text
    assert text.index("Check issue linkage") < text.index("Check rule approvals")
    assert text.count('--pr-body-file "$RUNNER_TEMP/concord-pr-body"') == 2


def test_guard_workflow_reruns_on_a_body_edit() -> None:
    text = GUARD_WORKFLOW.read_text(encoding="utf-8")
    assert "pull_request:" in text, "the guard workflow must trigger on pull_request"
    types = text.split("types:", 1)[1].split("\n", 1)[0]
    for event_type in ("opened", "synchronize", "reopened", "edited"):
        assert event_type in types, f"pull_request types must include {event_type}: {types}"


def test_guard_workflow_carries_the_merge_queue_gate() -> None:
    text = GUARD_WORKFLOW.read_text(encoding="utf-8")
    assert "merge_group:" in text, "the required check must report on merge queue entries"


def test_guard_job_runs_the_check_with_scoped_permission() -> None:
    text = GUARD_WORKFLOW.read_text(encoding="utf-8")
    assert "verify-pr-linear-link:" in text, "the job name is the required check name"
    assert "pull-requests: read" in text, "only the merge queue path needs pull_requests read"
    assert "python3 scripts/check-pr-linear-link.py" in text, "the job must run the guard"


def test_ci_workflow_keeps_its_jobs_off_body_edits() -> None:
    text = CI_WORKFLOW.read_text(encoding="utf-8")
    assert "verify-pr-linear-link:" not in text, "the check moved to its own workflow"
    assert "types:" not in text, "ci.yml keeps the default pull_request types; edited must not re-run its jobs"


def test_ci_workflow_no_longer_grants_pull_requests_read() -> None:
    text = CI_WORKFLOW.read_text(encoding="utf-8")
    assert "pull-requests: read" not in text, "no ci.yml job reads a pull request through gh"


if __name__ == "__main__":
    failures = 0
    for name, fn in sorted(globals().items()):
        if name.startswith("test_") and callable(fn):
            try:
                fn()
                print(f"ok  {name}")
            except AssertionError as err:
                failures += 1
                print(f"FAIL {name}: {err}")
    sys.exit(1 if failures else 0)
