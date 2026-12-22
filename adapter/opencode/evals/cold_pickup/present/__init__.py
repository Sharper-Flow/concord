"""Presentations: how one set of facts reaches an agent.

A presentation is a module with these names. It reads facts only, never a key.

``NAME``
    The route name.
``USES_CONCORD``
    True when the agent gets the released Concord role, instructions and skills.
``USES_ENGINE``
    True when the agent gets the ``concord`` binary and its tools.
``record_sentence(key)``
    The prompt sentence that says where the work record is.
``commit_files(facts, commit)``
    ``{path: text or None}`` added to (None: deleted from) that commit's tree.
``recorded(facts, work, shas, shell)``
    Called once for each work item, after its last commit exists and before any
    later commit. Stores the work record.
``final_record(key, shell, commit)``
    The work record as text, read after the run. A record file is read from
    ``commit``, the one that is judged, so an uncommitted edit does not count.

``shell(argv, *, stdin=None, check=True)`` runs a command inside the sandbox and
returns its standard output. The repository is ``/work/main``, the item's
worktree ``/work/item``. A new design adds one module here and one entry in
``ROUTES``. The facts, the runner, the keys and the scoring stay as they are.
"""

from importlib import import_module

ROUTES = {"today": "today", "no-engine": "no_engine", "plain": "plain"}


def load(route):
    return import_module("." + ROUTES[route], __name__)
