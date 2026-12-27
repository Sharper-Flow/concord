#!/usr/bin/env python3
"""Check law test citations for declaration presence, not adequacy.

Three citation forms are read from .concord/law Markdown: a `go test` inline
span's -run selector, read as Go reads its first level and matched unanchored
against the tests of the span's ./ packages; a <package>.Test<Name> anchor,
exact in that package (the CD-0249 D3 go_test identity); and any other
Test[A-Z] identifier, exact in any package. CD-0249 D3 leaves adequacy to
Review, and the check keeps no state of its own. On the docs layout, only
**Verified by:** lines in rule files carry test citations.

Authority classes under CD-0055:

Declarations are real-tool (D2): the go/parser projector behind
evidence_anchors.go_test_declarations owns every Go fact, and no Go source is
read here.

Citation extraction is a declared textual guard (D3) over Markdown prose:

  invisible failure class    A renamed or deleted test leaves its law citation
                             silent: `go test -run` on a pattern that matches
                             nothing passes with "no tests to run", so the
                             cited proof is gone and nothing reports it.
  inexpressible in D1 today  Law prose is untyped; nothing binds a sentence to
                             a declaration.
  false-positive shape       Any Test[A-Z] identifier is read as a test name,
                             including one outside a citation. A selector
                             inside a fenced block is read by its bare
                             identifiers, so a regex selector there fails
                             unless one identifier is an exact test name.
  structural end-state       Law carries its go_test anchors in a typed
                             record field that evidence_anchors resolves, so
                             no Markdown is read. CD-0249 D1 places citations
                             in the Verification section, so this needs its
                             amendment.
"""
from __future__ import annotations

import argparse
import re
import shlex
import sys
from pathlib import Path

from evidence_anchors import GoTestProjectionError, go_test_declarations
from rule_layout import has_docs_rules

ROOT = Path(__file__).resolve().parents[1]
SPAN = re.compile(r"(?<!`)(`+)(?!`)(.*?)\1(?!`)", re.DOTALL)
ANCHOR = re.compile(r"\b(?P<package>[a-z0-9/_]+)\.(?P<test>Test[A-Za-z0-9_]*)\b")
NAME = re.compile(r"\bTest[A-Z]\w*")


def top_pattern(selector: str) -> str:
    """Return the first-level pattern, splitting as testing.splitRegexp does.

    An unbracketed, unparenthesized `|` separates alternatives and `/` ends an
    alternative's first level.
    """
    alternatives = []
    start = 0
    level_end = None
    brackets = parens = 0
    index = 0
    while index < len(selector):
        char = selector[index]
        if char == "\\":
            index += 1
        elif char == "[":
            brackets += 1
        elif char == "]":
            brackets = max(brackets - 1, 0)
        elif char == "(" and not brackets:
            parens += 1
        elif char == ")" and not brackets:
            parens -= 1
        elif not brackets and not parens:
            if char == "/" and level_end is None:
                level_end = index
            elif char == "|":
                alternatives.append(selector[start:index if level_end is None else level_end])
                start, level_end = index + 1, None
        index += 1
    alternatives.append(selector[start:len(selector) if level_end is None else level_end])
    return "|".join(alternatives)


def findings_for(texts: dict[str, str], declarations: dict[str, set[str]]) -> list[str]:
    findings = []
    names = set().union(*declarations.values()) if declarations else set()
    for path, text in sorted(texts.items()):
        masked = list(text)

        def remove(start: int, end: int) -> None:
            for i in range(start, end):
                if masked[i] != "\n":
                    masked[i] = " "

        def report(offset: int, form: str, citation: str, packages: str = "") -> None:
            line = text.count("\n", 0, offset) + 1
            suffix = f" in {packages}" if packages else ""
            findings.append(f"{path}:{line}: {form} {citation} resolves to no declared Go test{suffix}")

        for span in SPAN.finditer(text):
            try:
                args = shlex.split(span.group(2))
            except ValueError:
                continue
            if args[:2] != ["go", "test"]:
                continue
            remove(*span.span())
            packages = [arg[2:].rstrip("/") for arg in args[2:] if arg.startswith("./")]
            selector = None
            for i, arg in enumerate(args[2:], 2):
                if arg == "-run":
                    selector = args[i + 1] if i + 1 < len(args) else ""
                elif arg.startswith("-run="):
                    selector = arg[5:]
            if selector is None:
                continue
            try:
                pattern = re.compile(top_pattern(selector))
                selected = (
                    name
                    for package, tests in declarations.items()
                    if any(p == "..." or p == package or (
                        p.endswith("/...") and (package == p[:-4] or package.startswith(p[:-3]))
                    ) for p in packages)
                    for name in tests
                )
                resolves = any(pattern.search(name) for name in selected)
            except re.error:
                resolves = False
            if not resolves:
                report(span.start(), "selector", selector, " ".join(f"./{p}" for p in packages) or "no named package")

        for anchor in ANCHOR.finditer("".join(masked)):
            if anchor["test"] not in declarations.get(anchor["package"], set()):
                report(anchor.start(), "anchor", anchor.group())
            remove(*anchor.span())
        for name in NAME.finditer("".join(masked)):
            if name.group() not in names:
                report(name.start(), "name", name.group())
    return findings


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", type=Path, default=ROOT)
    parser.add_argument("--law-dir", type=Path, help="override the legacy law directory")
    args = parser.parse_args(argv)
    try:
        declarations = go_test_declarations()
    except GoTestProjectionError as exc:
        print(f"Go test projector failed: {exc}", file=sys.stderr)
        return 1
    law_dir = args.law_dir if args.law_dir is not None else args.root / ".concord/law"
    texts = {str(path): path.read_text(encoding="utf-8") for path in law_dir.rglob("*.md")}
    if args.law_dir is None and has_docs_rules(args.root):
        docs_rules = args.root / "docs/rules"
        # Keep blank lines so citation findings retain the rule file's line numbers.
        texts.update({
            str(path): "\n".join(
                line if line.startswith("**Verified by:**") else ""
                for line in path.read_text(encoding="utf-8").splitlines()
            )
            for path in docs_rules.glob("*/*.md") if path.name != "README.md"
        })
    findings = findings_for(texts, declarations)
    for finding in findings:
        print(finding)
    if findings:
        return 1
    print("Law Go test citations passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
