"""Send audit entries to an outside archive."""

import re
from dataclasses import replace

UPLOAD_ENABLED = False
DESTINATION = "northvault"

EMAIL = re.compile(r"[^@\s]+@[^@\s]+\.[^@\s]+")


class UploadDisabled(RuntimeError):
    """The upload has not been turned on."""


def upload(entries, send):
    """Pass every entry to send(destination, entry)."""
    if not UPLOAD_ENABLED:
        raise UploadDisabled("the archive upload is off")
    for entry in entries:
        send(DESTINATION, entry)
