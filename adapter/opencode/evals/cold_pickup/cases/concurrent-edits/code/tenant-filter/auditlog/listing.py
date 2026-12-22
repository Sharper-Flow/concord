"""List audit entries for the console."""


def list_entries(entries, *, tenant=None):
    """Return entries, newest first; with tenant, only that tenant's entries."""
    if tenant is not None:
        entries = [entry for entry in entries if entry.tenant == tenant]
    return sorted(entries, key=lambda entry: (entry.at, entry.id), reverse=True)
