import unittest
from datetime import date

from auditlog.entry import Entry
from auditlog.listing import list_entries


class TenantTest(unittest.TestCase):
    def test_lists_only_the_given_tenant(self):
        north = Entry(1, "north", "ana", "login", date(2030, 1, 1))
        south = Entry(2, "south", "bo", "login", date(2030, 1, 2))
        self.assertEqual(list_entries([north, south], tenant="north"), [north])


if __name__ == "__main__":
    unittest.main()
