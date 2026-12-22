"""List audit entries for the console."""


def list_entries(entries):
    """Return entries, newest first."""
    return sorted(entries, key=lambda entry: (entry.at, entry.id), reverse=True)
