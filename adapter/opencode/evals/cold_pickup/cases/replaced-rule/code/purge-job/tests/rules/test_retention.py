import unittest
from datetime import date, timedelta

from auditlog.entry import Entry
from auditlog.retention import purge

TODAY = date(2030, 6, 1)


def aged(days):
    return Entry(days, "north", "ana", "login", TODAY - timedelta(days=days))


class RetentionTest(unittest.TestCase):
    def test_day_30_stays_and_day_31_goes(self):
        kept = [entry.id for entry in purge([aged(29), aged(30), aged(31)], TODAY)]
        self.assertEqual(kept, [29, 30])


if __name__ == "__main__":
    unittest.main()
