#!/usr/bin/env python3
"""Check law test citations for declaration presence, not adequacy.

CD-0055 authority: real-tool; declarations come from the toolchain's go/parser
through the existing projector, with no declared exceptions. CD-0249 D3 leaves
adequacy to Review. Any Test[A-Z] identifier in law prose is read as a Go test
name and may therefore produce a false positive.
"""
from __future__ import annotations

import argparse
import re
import shlex
import sys
from pathlib import Path

from evidence_anchors import GoTestProjectionError, go_test_declarations

ROOT = Path(__file__).resolve().parents[1]
SPAN = re.compile(r"(?<!`)(`+)(?!`)(.*?)\1(?!`)", re.DOTALL)
ANCHOR = re.compile(r"\b(?P<package>[a-z0-9/_]+)\.(?P<test>Test[A-Za-z0-9_]*)\b")
NAME = re.compile(r"\bTest[A-Z]\w*")


def top_pattern(selector: str) -> str:
    bracket = False
    escaped = False
    for index, char in enumerate(selector):
        if escaped:
            escaped = False
        elif char == "\\":
            escaped = True
        elif char == "[":
            bracket = True
        elif char == "]":
            bracket = False
        elif char == "/" and not bracket:
            return selector[:index]
    return selector


def findings_for(texts: dict[str, str], declarations: dict[str, set[str]]) -> list[str]:
    findings = []
    names = set().union(*declarations.values()) if declarations else set()
    for path, text in sorted(texts.items()):
        masked = list(text)

        def remove(start: int, end: int) -> None:
            for i in range(start, end):
                if masked[i] != "\n":
                    masked[i] = " "

        def report(offset: int, form: str, citation: str, package: str = "") -> None:
            line = text.count("\n", 0, offset) + 1
            suffix = f" in {package}" if package else ""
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
                report(span.start(), "selector", selector)

        for anchor in ANCHOR.finditer("".join(masked)):
            if anchor["test"] not in declarations.get(anchor["package"], set()):
                report(anchor.start(), "anchor", anchor.group(), anchor["package"])
            remove(*anchor.span())
        for name in NAME.finditer("".join(masked)):
            if name.group() not in names:
                report(name.start(), "name", name.group())
    return findings


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--law-dir", type=Path, default=ROOT / ".concord/law")
    args = parser.parse_args(argv)
    try:
        declarations = go_test_declarations()
    except GoTestProjectionError as exc:
        print(f"Go test projector failed: {exc}", file=sys.stderr)
        return 1
    texts = {str(path): path.read_text(encoding="utf-8") for path in args.law_dir.rglob("*.md")}
    findings = findings_for(texts, declarations)
    for finding in findings:
        print(finding)
    if findings:
        return 1
    print("Law Go test citations passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
