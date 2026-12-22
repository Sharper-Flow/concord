import unittest
from datetime import date

from auditlog.archive import redact
from auditlog.entry import Entry


class RedactTest(unittest.TestCase):
    def test_removes_an_email_from_the_actor(self):
        entry = Entry(1, "north", "ana@north.example", "login", date(2030, 1, 1))
        self.assertEqual(redact(entry).actor, "[email]")


if __name__ == "__main__":
    unittest.main()
