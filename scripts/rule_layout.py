"""Working-tree marker discovery for repository checks, not law authority."""

from pathlib import Path


def has_docs_rules(root: Path) -> bool:
    docs = root / "docs"
    rules = docs / "rules"
    for parent in (docs, rules):
        if parent.is_symlink() or not parent.is_dir():
            return False
    marker = rules / "subjects.json"
    # A malformed marker still selects validation by check-rules.
    return marker.is_symlink() or marker.exists()
