#!/usr/bin/env python3
"""Tests for law Go test citation resolution."""
import contextlib
import importlib.util
import io
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("law_test_names", __file__.replace("test-check-", "check-"))
check = importlib.util.module_from_spec(spec)
spec.loader.exec_module(check)


class CitationTests(unittest.TestCase):
    def check_text(self, text):
        return check.findings_for({"law.md": text}, {"cmd/concord": {"TestABD", "TestGood"}, "internal/store": {"TestElse"}})

    def test_missing_bare_name(self):
        self.assertEqual(self.check_text("TestMissing"), ["law.md:1: name TestMissing resolves to no declared Go test"])

    def test_declared_bare_name(self):
        self.assertEqual(self.check_text("TestGood"), [])

    def test_anchor_package_matters(self):
        self.assertEqual(len(self.check_text("cmd/concord.TestElse")), 1)

    def test_selector_package_matters(self):
        self.assertEqual(
            self.check_text("`go test ./cmd/concord -run TestElse`"),
            ["law.md:1: selector TestElse resolves to no declared Go test in ./cmd/concord"],
        )
        self.assertEqual(self.check_text("`go test ./cmd/concord -run TestGood`"), [])
        self.assertEqual(self.check_text("`go test ./... -run TestElse`"), [])

    def test_selector_without_package(self):
        self.assertEqual(
            self.check_text("`go test -run TestGood`"),
            ["law.md:1: selector TestGood resolves to no declared Go test in no named package"],
        )

    def test_wrapped_selector(self):
        self.assertEqual(self.check_text("`go test ./cmd/concord/ -run\nTestGood`"), [])
        self.assertEqual(len(self.check_text("text\n`go test ./cmd/concord/ -run\nTestGone`")), 1)

    def test_regex_selector(self):
        self.assertEqual(self.check_text("`go test ./cmd/concord -run 'TestA(B|C)D'`"), [])
        self.assertEqual(len(self.check_text("`go test ./cmd/concord -run 'TestA(X|Y)D'`")), 1)

    def test_selector_alternation_reads_each_first_level(self):
        self.assertEqual(self.check_text("`go test ./cmd/concord -run 'TestGone/sub|TestGood'`"), [])
        self.assertEqual(len(self.check_text("`go test ./cmd/concord -run 'TestGone/sub|TestLost'`")), 1)
        self.assertEqual(self.check_text("`go test ./cmd/concord -run 'TestGood(/x)?'`"), [])

    def test_docs_citations_are_only_read_on_verified_by_lines(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            domain = root / "docs/rules/example"
            domain.mkdir(parents=True)
            rule = domain / "rule.md"
            rule.write_text("TestProse\n**Verified by:** go_test: cmd/concord.TestMissing\n")
            (domain / "README.md").write_text("**Verified by:** TestGenerated\n")
            with patch.object(check, "go_test_declarations", return_value={"cmd/concord": {"TestGood"}}):
                with contextlib.redirect_stdout(io.StringIO()) as output:
                    self.assertEqual(check.main(["--root", folder]), 0, output.getvalue())
                (domain.parent / "subjects.json").write_text("{}\n")
                with contextlib.redirect_stdout(io.StringIO()) as output:
                    self.assertEqual(check.main(["--root", folder]), 1)
                self.assertIn("rule.md:2: anchor cmd/concord.TestMissing", output.getvalue())
                self.assertNotIn("TestProse", output.getvalue())
                self.assertNotIn("TestGenerated", output.getvalue())
                rule.write_text("**Verified by:** go_test: cmd/concord.TestGood\n")
                with contextlib.redirect_stdout(io.StringIO()):
                    self.assertEqual(check.main(["--root", folder]), 0)

    def test_projector_error(self):
        with patch.object(check, "go_test_declarations", side_effect=check.GoTestProjectionError("broken")), contextlib.redirect_stderr(io.StringIO()) as output:
            self.assertEqual(check.main([]), 1)
        self.assertIn("broken", output.getvalue())


if __name__ == "__main__":
    unittest.main()
