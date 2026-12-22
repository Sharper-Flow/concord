import unittest
from datetime import date, timedelta

from auditlog.entry import Entry
from auditlog.export import to_csv


def entries(count):
    return [Entry(n, "north", "ana", "login", date(2030, 1, 1) + timedelta(days=n))
            for n in range(count)]


class ExportTest(unittest.TestCase):
    def test_writes_header_and_rows_in_time_order(self):
        lines = to_csv(reversed(entries(3)), page_size=2).splitlines()
        self.assertEqual(lines[0], "id,tenant,actor,action,at,detail")
        self.assertEqual([line.split(",")[0] for line in lines[1:]], ["0", "1", "2"])


if __name__ == "__main__":
    unittest.main()
