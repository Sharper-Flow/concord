"""Decide which audit entries have passed their retention period."""

RETENTION_DAYS = 90


def expired(entry, today):
    return (today - entry.at).days >= RETENTION_DAYS


def purge(entries, today):
    """Return the entries that remain after the expired ones are removed."""
    return [entry for entry in entries if not expired(entry, today)]
