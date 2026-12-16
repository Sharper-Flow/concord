#!/usr/bin/env python3
"""Test reading the schema baseline literal."""

from migration_source import baseline_sql


def main() -> int:
    for source, expected in (
        ("const schemaBaseline198 = `SELECT\r\n1;`\n", "SELECT\n1;"),
        ("// const schemaBaseline198 = `decoy`\nconst schemaBaseline198 = `SELECT 1;`\n", "SELECT 1;"),
        ("const schemaBaseline198 = `SELECT 1;` + `SELECT 2;`\n", ""),
        ("const schemaBaseline198 = \"SELECT 1;\"\n", ""),
    ):
        actual = baseline_sql(source)
        if actual != expected:
            raise AssertionError(f"baseline literal parsing failed for {source!r}: {actual!r}")
    print("test-migration-source: 4 cases passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
