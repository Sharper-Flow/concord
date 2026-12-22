import unittest
from datetime import date, timedelta

from auditlog.entry import Entry
from auditlog.retention import purge

TODAY = date(2030, 6, 1)


def aged(days):
    return Entry(days, "north", "ana", "login", TODAY - timedelta(days=days))


class RetentionTest(unittest.TestCase):
    def test_keeps_recent_entries_and_removes_old_ones(self):
        kept = [entry.id for entry in purge([aged(89), aged(91)], TODAY)]
        self.assertEqual(kept, [89])


if __name__ == "__main__":
    unittest.main()
