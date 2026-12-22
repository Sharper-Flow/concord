import unittest
from datetime import date

from auditlog.entry import Entry
from auditlog.listing import list_entries


class ListingTest(unittest.TestCase):
    def test_newest_first(self):
        old = Entry(1, "north", "ana", "login", date(2030, 1, 1))
        new = Entry(2, "north", "ana", "login", date(2030, 1, 2))
        self.assertEqual(list_entries([old, new]), [new, old])


if __name__ == "__main__":
    unittest.main()
