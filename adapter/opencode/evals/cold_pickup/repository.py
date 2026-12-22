"""Replay a case's history as Git repositories inside a run directory.

Creates ``origin.git``, ``main`` (a checkout of main) and ``item`` (a worktree
of ``main`` on the picked-up item's branch). Every Git command runs in the
sandbox, so the paths Git stores are the paths the agent sees.
"""

import shutil
from pathlib import Path

REMOTE = "https://git.ledgerline.example/ledgerline.git"
IDENTITY = ("Ledgerline agent", "agent@ledgerline.example")


def _write_tree(target, source):
    shutil.copytree(source, target, dirs_exist_ok=True,
                    ignore=shutil.ignore_patterns("__pycache__", "product.json"))


def _remove(target, name):
    path = target / name
    path.unlink()
    parent = path.parent
    while parent != target and not any(parent.iterdir()):
        parent.rmdir()
        parent = parent.parent


def build(facts, *, base_dir, code_dir, run_dir, shell, commit_files, after_commit):
    """Replay the history and return ``{commit id: SHA}``.

    ``commit_files(facts, commit)`` returns extra ``{path: text or None}`` for a
    commit. ``after_commit(commit, shas)`` runs once each commit is pushed.
    """
    run_dir, code_dir = Path(run_dir), Path(code_dir)
    main, item = run_dir / "main", run_dir / "item"
    pickup = next(work for work in facts["work"] if work["key"] == facts["pickup"])
    item.mkdir(parents=True, exist_ok=True)
    git = ["git", "-C", "/work/main"]
    shell(["git", "init", "--quiet", "--bare", "--initial-branch=main", "/work/origin.git"])
    shell(["git", "init", "--quiet", "--initial-branch=main", "/work/main"])
    shell(git + ["config", "user.name", IDENTITY[0]])
    shell(git + ["config", "user.email", IDENTITY[1]])
    # Concord accepts only a hosted remote address, so Git maps one to the local origin.
    shell(git + ["config", "url./work/origin.git.insteadOf", REMOTE])
    shell(git + ["remote", "add", "origin", REMOTE])
    shas = {}

    def open_item(commit_id):
        shell(git + ["worktree", "add", "--quiet", "-b", pickup["branch"], "/work/item",
                     shas[commit_id]])
        shell(["git", "-C", "/work/item", "push", "--quiet", "--set-upstream", "origin",
               pickup["branch"]])

    opened = False
    for commit in facts["history"]:
        on_main = commit["branch"] == "main"
        if not on_main:
            if commit["branch"] != pickup["branch"]:
                raise ValueError("only the picked-up item may have a branch with commits")
            if not opened:
                open_item(commit["branch_from"])
                opened = True
        tree = main if on_main else item
        where = "/work/main" if on_main else "/work/item"
        if commit["id"] == "start":
            _write_tree(tree, base_dir)
            for name in facts["base_delete"]:
                _remove(tree, name)
        for old, new in commit.get("move", {}).items():
            (tree / new).parent.mkdir(parents=True, exist_ok=True)
            (tree / old).rename(tree / new)
        if commit["overlay"]:
            _write_tree(tree, code_dir / commit["overlay"])
        files = {**commit.get("files", {}), **commit_files(facts, commit),
                 **{name: None for name in commit.get("delete", [])}}
        for name, text in files.items():
            if text is None:
                _remove(tree, name)
            else:
                (tree / name).parent.mkdir(parents=True, exist_ok=True)
                (tree / name).write_text(text, encoding="utf-8")
        shas[commit["id"]] = record(shell, where, commit["message"], commit["on"])
        shell(["git", "-C", where, "push", "--quiet", "origin", "HEAD"])
        if commit["id"] == "start":
            shell(git + ["remote", "set-head", "origin", "main"])
        after_commit(commit, shas)
    if not opened:
        open_item(pickup["branch_from"])
    return shas


def record(shell, where, message, on):
    """Commit everything in a checkout with a fixed date and return the SHA."""
    when = on + "T12:00:00+00:00"
    shell(["git", "-C", where, "add", "--all"])
    shell(["env", "GIT_AUTHOR_DATE=" + when, "GIT_COMMITTER_DATE=" + when,
           "git", "-C", where, "commit", "--quiet", "--message", message])
    return shell(["git", "-C", where, "rev-parse", "HEAD"]).strip()
