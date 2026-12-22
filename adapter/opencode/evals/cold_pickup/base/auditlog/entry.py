"""One audit entry."""

from dataclasses import dataclass
from datetime import date


@dataclass(frozen=True)
class Entry:
    id: int
    tenant: str
    actor: str
    action: str
    at: date
    detail: str = ""
