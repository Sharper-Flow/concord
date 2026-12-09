"""Read the schema baseline SQL literal from Go source."""
from __future__ import annotations

import re
from typing import NamedTuple


class Tok(NamedTuple):
    kind: str
    text: str
    at: int


GO_IDENT = re.compile(r"[A-Za-z_][A-Za-z0-9_]*")
GO_NUMBER = re.compile(r"\d[\w.]*")


def go_tokens(region: str) -> list[Tok]:
    """Tokenize Go source while preserving literal and bracket boundaries."""
    out: list[Tok] = []
    i, n = 0, len(region)
    while i < n:
        ch = region[i]
        if ch == "\n":
            out.append(Tok("newline", "\n", i))
            i += 1
        elif ch in " \t\r":
            i += 1
        elif region.startswith("//", i):
            end = region.find("\n", i)
            i = n if end < 0 else end
        elif region.startswith("/*", i):
            end = region.find("*/", i + 2)
            i = n if end < 0 else end + 2
        elif ch == '"':
            j = i + 1
            while j < n and region[j] != '"':
                j += 2 if region[j] == "\\" else 1
            j = min(j, n - 1)
            out.append(Tok("string", region[i : j + 1], i))
            i = j + 1
        elif ch == "`":
            end = region.find("`", i + 1)
            end = n - 1 if end < 0 else end
            out.append(Tok("raw", region[i : end + 1], i))
            i = end + 1
        elif ch == "'":
            j = i + 1
            while j < n and region[j] != "'":
                j += 2 if region[j] == "\\" else 1
            j = min(j, n - 1)
            out.append(Tok("rune", region[i : j + 1], i))
            i = j + 1
        else:
            match = GO_IDENT.match(region, i)
            kind = "ident"
            if not match:
                match = GO_NUMBER.match(region, i)
                kind = "number"
            if match:
                out.append(Tok(kind, match.group(0), i))
                i = match.end()
            else:
                out.append(Tok("punct", ch, i))
                i += 1
    return out


def baseline_sql(source: str) -> str:
    """Read the package-level baseline as one Go raw-string literal."""
    tokens = go_tokens(source)
    depth = 0
    for i, tok in enumerate(tokens):
        if depth == 0 and [t.text for t in tokens[i:i + 3]] == ["const", "schemaBaseline198", "="]:
            if i + 3 < len(tokens) and tokens[i + 3].kind == "raw":
                end = i + 4
                if end == len(tokens) or tokens[end].kind == "newline" or tokens[end].text == ";":
                    return tokens[i + 3].text[1:-1].replace("\r", "")
            return ""
        if tok.kind == "punct":
            if tok.text in "([{":
                depth += 1
            elif tok.text in ")]}":
                depth = max(0, depth - 1)
    return ""
