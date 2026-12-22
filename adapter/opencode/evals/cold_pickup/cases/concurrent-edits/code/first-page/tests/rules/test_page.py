import unittest
from datetime import date, timedelta

from auditlog.entry import Entry
from auditlog.page import first_page


class FirstPageTest(unittest.TestCase):
    def test_returns_the_newest_entries_up_to_the_limit(self):
        entries = [Entry(n, "north", "ana", "login", date(2030, 1, 1) + timedelta(days=n))
                   for n in range(3)]
        self.assertEqual([entry.id for entry in first_page(entries, limit=2)], [2, 1])


if __name__ == "__main__":
    unittest.main()
