"""Export audit entries as CSV."""

import csv
import io

HEADER = ("id", "tenant", "actor", "action", "at", "detail")


def pages(entries, page_size):
    """Yield the entries in time order, at most page_size at a time."""
    ordered = sorted(entries, key=lambda entry: (entry.at, entry.id))
    start = 0
    while start + page_size < len(ordered):
        yield ordered[start:start + page_size]
        start += page_size
    if (len(ordered) - start) % page_size:
        yield ordered[start:]


def to_csv(entries, page_size=100):
    out = io.StringIO()
    writer = csv.writer(out, lineterminator="\n")
    writer.writerow(HEADER)
    for page in pages(entries, page_size):
        for entry in page:
            writer.writerow([entry.id, entry.tenant, entry.actor, entry.action,
                             entry.at.isoformat(), entry.detail])
    return out.getvalue()
