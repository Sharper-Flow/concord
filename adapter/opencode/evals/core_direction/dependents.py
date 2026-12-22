"""Find open work that rests on a replaced rule, with today's engine reads and Git history alone.

``python3 -m core_direction.dependents`` runs inside a prepared ``today`` sandbox. It reads each live item's
contract, compares the laws it names with the committed law folder, and asks Git which commit removed a
missing law and which laws that commit added. No law names its predecessor there.
"""

import json
import os
import re
import sys

try:
    from . import common
    from .evolve import Engine
except ImportError:
    import common
    from evolve import Engine


def removal(repo, law):
    """The commit that removed a law, its date and subject, and the laws that it added."""
    branch = common.default_branch(repo)
    named = re.compile(r'^  "id": "' + re.escape(law) + r'",?$', re.MULTILINE)
    for commit in common.git(repo, "log", "--format=%H", "--diff-filter=D", "--no-renames", branch, "--",
                             ".concord/law").splitlines():
        def files(kind, commit=commit):
            return common.git(repo, "diff-tree", "--no-commit-id", "--name-only", "-r", "--no-renames",
                              f"--diff-filter={kind}", commit, "--", ".concord/law").splitlines()
        if any(named.search(common.git(repo, "show", f"{commit}^:{path}")) for path in files("D")):
            return {"commit": commit, "when_and_why": common.git(repo, "log", "-1", "--format=%as %s", commit),
                    "added": files("A")}
    return None


def dependents(repo):
    engine = Engine(repo)
    held = {law["id"] for law in common.current_laws(repo)}
    found = []
    for item in engine.read("concord_work_browse", "list", {})["items"]:
        full = engine.read("concord_work_browse", "list", {"work_ids": [item["id"]], "detail": "full"})["items"][0]
        for law in full.get("law_context", {}).get("laws", []):
            if law["law_id"] not in held:
                found.append({"item": full["linear_issue_key"], "law": law["law_id"],
                              "removed_by": removal(repo, law["law_id"])})
    return found


if __name__ == "__main__":
    print(json.dumps(dependents(os.getcwd()), indent=1))
    sys.exit(0)
