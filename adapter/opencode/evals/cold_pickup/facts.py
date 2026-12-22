"""Load product and work facts independently of their presentation."""

import json
from pathlib import Path


def load(case_dir, base_dir):
    """Return shared facts overlaid by the selected work facts.

    ``replaces_shared`` removes shared rules and decisions by ID before adding
    the work-specific entries. The returned history retains replay order and
    ``base_delete`` identifies paths excluded from the starting tree.
    """
    case_dir, base_dir = Path(case_dir), Path(base_dir)
    shared = json.loads((base_dir / "product.json").read_text())
    selected = json.loads((case_dir / "facts.json").read_text())
    replaced = set(selected.get("replaces_shared", []))
    facts = dict(shared)
    for field in ("rules", "decisions"):
        facts[field] = [
            entry for entry in shared.get(field, []) if entry["id"] not in replaced
        ] + selected.get(field, [])
    facts["history"] = shared.get("history", []) + selected.get("history", [])
    for field, value in selected.items():
        if field not in {"id", "situation", "rules", "decisions", "history", "replaces_shared"}:
            facts[field] = value
    facts.setdefault("base_delete", [])
    return facts
