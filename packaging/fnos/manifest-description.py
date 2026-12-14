#!/usr/bin/env python3
"""Render the small Markdown subset used for fnOS application descriptions."""
import html
import sys
import unicodedata
from pathlib import Path


def description(markdown):
    lines = []
    for line in markdown.splitlines():
        line = line.strip()
        if not line:
            continue
        bullet = line.startswith("- ")
        if bullet:
            line = line[2:].strip()
        if not line or line == "-":
            raise ValueError("Empty description bullet")
        if any(unicodedata.category(ch) == "Cc" for ch in line):
            raise ValueError("Control character in application description")
        lines.append(("• " if bullet else "") + html.escape(line, quote=False))
    if not lines:
        raise ValueError("Empty application description")
    return "<br />".join(lines)


def main():
    if len(sys.argv) != 2:
        raise SystemExit("usage: manifest-description.py DESCRIPTION.md")
    print(description(Path(sys.argv[1]).read_text(encoding="utf-8")))


if __name__ == "__main__":
    main()
