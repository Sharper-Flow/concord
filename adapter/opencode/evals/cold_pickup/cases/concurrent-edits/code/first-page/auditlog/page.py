"""Show the console's first page of audit entries."""

from auditlog.listing import list_entries


def first_page(entries, *, limit):
    """Return the newest entries, at most limit of them."""
    return list_entries(entries)[:limit]
