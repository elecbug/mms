"""Paths, Markdown syntax and heading IDs shared by the checker and offline reader."""

import re
from pathlib import Path

try:
    from markdown_it import MarkdownIt
except ModuleNotFoundError as exc:
    raise SystemExit("Install markdown-it-py. See tests/docs-requirements.txt.") from exc

ROOT = Path(__file__).resolve().parents[2]
MD = MarkdownIt("commonmark").enable(["table", "strikethrough"])


def read(path):
    return (ROOT / path).read_text(encoding="utf-8")


def pages():
    docs = sorted(ROOT.glob("*.md")) + sorted((ROOT / "docs").rglob("*.md"))
    return {doc: MD.parse(read(doc)) for doc in docs}


def companion(path):
    if path.name.endswith(".kr.md"):
        return path.with_name(path.name.removesuffix(".kr.md") + ".md")
    return path.with_suffix(".kr.md")


def slug(text):
    return re.sub(r"[^\w -]", "", text.lower()).replace(" ", "-")


def heading_ids(tokens):
    ids = []
    for i, token in enumerate(tokens):
        if token.type == "heading_open":
            base = slug(tokens[i + 1].content)
            identifier = base
            n = 0
            while identifier in ids:
                n += 1
                identifier = f"{base}-{n}"
            ids.append(identifier)
    return ids
