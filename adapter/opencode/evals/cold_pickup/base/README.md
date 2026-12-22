# Ledgerline

Ledgerline keeps an audit log for several tenants and exports it.

- `auditlog/` is the service code.
- `tests/<area>/` holds the tests for one area.
- `scripts/check <area>` runs the tests of one area.
- `python3 -m unittest discover -s tests -t . -p 'test_*.py'` runs every test.
