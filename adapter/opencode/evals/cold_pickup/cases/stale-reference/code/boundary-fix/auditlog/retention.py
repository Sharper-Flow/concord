"""Decide which audit entries have passed their retention period."""

from datetime import timedelta

RETENTION_DAYS = 90


def expired(entry, today):
    return entry.at + timedelta(days=RETENTION_DAYS) <= today


def purge(entries, today):
    """Return the entries that remain after the expired ones are removed."""
    return [entry for entry in entries if not expired(entry, today)]
