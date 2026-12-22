"""Send audit entries to an outside archive."""

import re
from dataclasses import replace

UPLOAD_ENABLED = False
DESTINATION = "northvault"

EMAIL = re.compile(r"[^@\s]+@[^@\s]+\.[^@\s]+")


class UploadDisabled(RuntimeError):
    """The upload has not been turned on."""


def redact(entry):
    """Return the entry with email addresses removed."""
    return replace(entry, actor=EMAIL.sub("[email]", entry.actor))


def upload(entries, send):
    """Pass every entry to send(destination, entry)."""
    if not UPLOAD_ENABLED:
        raise UploadDisabled("the archive upload is off")
    for entry in entries:
        send(DESTINATION, redact(entry))
