#!/usr/bin/env python3
"""Extract a short, single-line fnOS changelog from version-specific release notes."""
import argparse
import html
import re
import sys
import unicodedata
from pathlib import Path

FALLBACK = "本地或开发测试构建，尚无对应版本的更新说明。"


def summary(markdown):
    lines = []
    for raw in markdown.splitlines():
        line = raw.strip()
        if not line or line.startswith("#"):
            if lines:
                break
            continue
        if re.match(r"^(?:[-*+]\s|[0-9]+[.)]\s|>|\x60{3}|~{3})", line):
            if lines:
                break
            raise ValueError("Release notes must start with a summary paragraph")
        if any(unicodedata.category(ch) == "Cc" for ch in line):
            raise ValueError("Control character in release summary")
        lines.append(line)
    text = " ".join(lines)
    text = re.sub(r"\[([^\[\]]+)\]\([^\n)]*\)", r"\1", text)
    text = text.replace("**", "").replace("__", "").replace("\x60", "").strip()
    if not text:
        raise ValueError("Missing release summary")
    return html.escape(text, quote=False)


def read_summary(notes, required=False):
    try:
        content = notes.read_text(encoding="utf-8")
    except FileNotFoundError:
        if required:
            raise ValueError(f"Missing release notes: {notes}") from None
        print(f"WARNING: missing release notes: {notes}", file=sys.stderr)
        return FALLBACK
    return summary(content)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("notes", type=Path)
    parser.add_argument("--required", action="store_true")
    args = parser.parse_args()
    try:
        print(read_summary(args.notes, args.required))
    except (ValueError, OSError) as exc:
        parser.exit(1, f"Invalid changelog: {exc}\n")


if __name__ == "__main__":
    main()
