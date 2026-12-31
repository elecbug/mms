"""Build a portable, searchable English and Korean manual from a trusted checkout."""

import argparse
import base64
import json
import os
import shutil
import subprocess
import tempfile
from html import escape
from pathlib import Path
from urllib.parse import quote, unquote, urlsplit, urlunsplit

from mmsdocs import MD, ROOT, companion, heading_ids, pages, read
from schema_views import attach as attach_contracts

TOOLS = ROOT / "docs/tools"
GALLERY = ROOT / "docs/screenshots"
HOME = ROOT / "docs/README.md"
SCHEMAS = (ROOT / "docs/api/openapi.yaml", ROOT / "docs/api/websocket.schema.json")
EXERCISES = (TOOLS / "layers.html", TOOLS / "score.html")
GROUPS = {
    "start": ("Get started", "시작하기"),
    "api": ("API reference", "API 명세"),
    "architecture": ("Architecture", "아키텍처"),
    "operations": ("Operations", "서비스 운영"),
}


def korean(doc):
    return doc.name.endswith(".kr.md")


def output_path(doc):
    if doc in (HOME, companion(HOME)):
        return Path("index.kr.html" if korean(doc) else "index.html")
    return doc.relative_to(ROOT).with_suffix(".html")


def group(doc):
    if doc.name.startswith("cloud-run."):
        return "operations"
    return doc.parent.name if doc.parent.name in GROUPS else "start"


def relative(path, origin):
    return quote(Path(os.path.relpath(path, origin.parent)).as_posix(), safe="/.-_")


def destination(doc, url, library):
    parts = urlsplit(url)
    if parts.scheme or parts.netloc or not parts.path:
        return url
    target = (doc.parent / unquote(parts.path)).resolve()
    if not target.is_relative_to(ROOT) or not target.exists():
        raise ValueError(f"{doc} invalid link {url}")
    if target in library:
        path = relative(output_path(target), output_path(doc))
    elif target.parent == GALLERY or target == GALLERY or target in (*SCHEMAS, *EXERCISES):
        path = relative(target.relative_to(ROOT), output_path(doc))
    else:
        # Do not copy source directories, environment files or build inputs.
        view = "tree" if target.is_dir() else "blob"
        path = f"https://github.com/elecbug/mms/{view}/master/{quote(target.relative_to(ROOT).as_posix())}"
    return urlunsplit(("", "", path, parts.query, parts.fragment))


def page_data(doc, tokens):
    ids = iter(heading_ids(tokens))
    sections = []
    for i, token in enumerate(tokens):
        if token.type == "heading_open":
            anchor = next(ids)
            token.attrSet("id", anchor)
            sections.append({"title": tokens[i + 1].content, "id": anchor, "level": token.tag, "text": []})
        elif token.type == "inline" and tokens[i-1].type != "heading_open":
            sections[-1]["text"].append("".join(t.content for t in token.children
                                               if t.type in {"text", "code_inline", "image"}))
        elif token.type == "fence" and token.info != "mermaid":
            sections[-1]["text"].append(token.content)
    if not sections or sections[0]["level"] != "h1":
        raise ValueError(f"Missing page title in {doc}")
    for section in sections:
        section["text"] = " ".join(" ".join(section["text"]).split())
    return sections


def article(doc, tokens, library, diagrams):
    sections = library[doc]
    other = library[companion(doc)]
    if [s["level"] for s in sections] != [s["level"] for s in other]:
        raise ValueError(f"Heading levels differ in {doc} and its translation")
    index = -1
    for token in tokens:
        if token.type == "heading_open":
            index += 1
            token.attrSet("data-peer", other[index]["id"])
        if token.type == "fence" and token.info == "mermaid" and token.content in diagrams:
            src = relative(diagrams[token.content], output_path(doc))
            alt = escape(sections[index]["title"])
            caption = "그림 원본 코드" if korean(doc) else "Diagram source"
            token.type = "html_block"
            token.content = (f'<figure><a href="{src}"><img loading="lazy" src="{src}" alt="{alt}"></a>'
                             f'<details><summary>{caption}</summary><pre>{escape(token.content)}</pre>'
                             '</details></figure>\n')
        for child in token.children or []:
            if child.type in ("link_open", "image"):
                attr = "href" if child.type == "link_open" else "src"
                child.attrSet(attr, destination(doc, child.attrGet(attr), library))
    # Plain HTML in the two project READMEs uses relative paths to the copied gallery.
    if len(tokens) > 4 and tokens[3].type == "paragraph_open" and "한국어" in tokens[4].content:
        tokens[3].attrSet("class", "related")
    html = MD.renderer.render(tokens, MD.options, {})
    return html.replace("<table>", '<div class="wide"><table>').replace("</table>", "</table></div>")


def sidebar(doc, library):
    current = output_path(doc)
    labels = []
    for category, title in GROUPS.items():
        docs = [p for p in library if korean(p) == korean(doc) and group(p) == category]
        docs.sort(key=lambda p: (p not in (HOME, companion(HOME)), not p.name.startswith("README."), p.name))
        links = []
        for other in docs:
            label = escape(library[other][0]["title"])
            href = relative(output_path(other), current)
            active = ' aria-current="page"' if other == doc else ""
            links.append(f'<a href="{href}"{active}>{label}</a>')
        opened = " open" if group(doc) == category else ""
        labels.append(f'<details{opened}><summary>{title[korean(doc)]}</summary>{"".join(links)}</details>')
    return "".join(labels)


def render(doc, body, library):
    lang = "ko" if korean(doc) else "en"
    target = output_path(doc)
    root = relative(Path("."), target)
    home = relative(output_path(companion(HOME) if korean(doc) else HOME), target)
    peer = relative(output_path(companion(doc)), target)
    source = relative(doc.relative_to(ROOT), target)
    markdown = "Markdown 원본" if lang == "ko" else "Markdown source"
    title = escape(library[doc][0]["title"])
    reference = ""
    if 'data-contract="' in body:
        reference = (f'<script defer src="{root}/assets/contracts.js"></script>\n'
                     f'<script defer src="{root}/assets/reference.js"></script>\n')
    category = GROUPS[group(doc)][korean(doc)]
    outline = "".join(f'<a href="#{s["id"]}" class="{s["level"]}">{escape(s["title"])}</a>'
                      for s in library[doc] if s["level"] in {"h2", "h3"})
    if lang == "ko":
        menu, contents, jump, search = "전체 문서", "이 페이지", "본문으로 이동", "문서 검색"
        placeholder, close, switch = "API 경로, 오류 코드, 키워드", "닫기", "English"
    else:
        menu, contents, jump, search = "All pages", "On this page", "Skip to content", "Search docs"
        placeholder, close, switch = "API path, error code or keyword", "Close", "한국어"
    return f"""<!doctype html>
<html lang="{lang}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="referrer" content="no-referrer">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; base-uri 'none'; form-action 'none'">
<title>{title} · MultiMinesweeper</title>
<link rel="icon" href="data:,">
<link rel="stylesheet" href="{root}/assets/manual.css">
<script defer src="{root}/assets/search-{lang}.js"></script>
{reference}<script defer src="{root}/assets/manual.js"></script>
</head>
<body data-root="{root}">
<a class="skip" href="#reader-page-main">{jump}</a>
<header><div class="bar">
  <a class="brand" href="{home}" aria-label="MultiMinesweeper"><span class="grid" aria-hidden="true"></span><span>MultiMinesweeper</span></a>
  <button hidden type="button" id="reader-open" aria-haspopup="dialog">{search} <kbd>Ctrl K</kbd></button>
  <a id="reader-language" lang="{'en' if lang == 'ko' else 'ko'}" href="{peer}">{switch}</a>
</div></header>
<div class="layout">
<nav aria-label="{menu}" class="library"><details id="reader-pages" open><summary>{menu}</summary>
{sidebar(doc, library)}</details></nav>
<nav aria-label="{contents}" class="outline"><details id="reader-outline" open><summary>{contents}</summary>
{outline}</details></nav>
<main id="reader-page-main">
<div class="section">{category}</div>
{body}
<footer><a href="{home}">← {menu}</a><a href="{source}">{markdown}</a></footer>
</main>
</div>
<dialog aria-label="{search}" id="reader-find">
<div class="toolbar"><input id="reader-query" type="search" autofocus autocomplete="off" aria-label="{search}" placeholder="{placeholder}">
<button id="reader-close" type="button">{close}</button></div>
<p id="reader-status" role="status"></p><div id="reader-results"></div>
</dialog>
</body></html>
"""


def bundled_layers():
    # Browsers block relative module imports when opened as a local file.
    # Keep the renderer and its one dependency intact inside the exercise.
    def module(source):
        return "data:text/javascript;base64," + base64.b64encode(source.encode()).decode()

    def substitute(source, key, replacement):
        if source.count(key) != 1:
            raise ValueError(f"Check the offline layer import for {key}")
        return source.replace(key, replacement)

    catalog = module(read("web/cat-catalog.js"))
    renderer = module(substitute(read("web/avatar.js"), '"./cat-catalog.js"', f'"{catalog}"'))
    html = substitute(read(TOOLS / "layers.html"), '"./web/avatar.js"', f'"{renderer}"')
    html = substitute(html, 'if(location.protocol!=="file:"){', '{')
    return substitute(html, "script-src 'self' 'unsafe-inline'", "script-src data: 'unsafe-inline'")


def draw_diagrams(docs, assets):
    diagrams = list(dict.fromkeys(t.content for tokens in docs.values() for t in tokens
                                  if t.type == "fence" and t.info == "mermaid"))
    result = subprocess.run(["node", TOOLS / "diagrams.cjs"], input=json.dumps(diagrams),
                            stdout=subprocess.PIPE, text=True, check=True)
    paths = {}
    for i, (source, svg) in enumerate(zip(diagrams, json.loads(result.stdout), strict=True)):
        name = f"diagram-{i}.svg"
        (assets / name).write_text(svg, encoding="utf-8")
        paths[source] = Path("assets") / name
    return paths


def build(out, diagrams):
    docs = pages()
    library = {path: page_data(path, tokens) for path, tokens in docs.items()}
    assets = out / "assets"
    assets.mkdir()
    attach_contracts(docs, library, assets)
    for file in ("manual.css", "manual.js"):
        shutil.copyfile(TOOLS / file, assets / file)
    images = draw_diagrams(docs, assets) if diagrams else {}
    for doc, tokens in docs.items():
        target = out / output_path(doc)
        target.parent.mkdir(parents=True, exist_ok=True)
        body = article(doc, tokens, library, images)
        target.write_text(render(doc, body, library), encoding="utf-8")
    for lang in ("en", "ko"):
        index = [[output_path(path).as_posix(), sections[0]["title"], s["id"], s["title"], s["text"],
                  s.get("operation", "")]
                 for path, sections in library.items() if korean(path) == (lang == "ko") for s in sections]
        script = "const manualIndex = " + json.dumps(index, ensure_ascii=False, separators=(",", ":")) + ";\n"
        (assets / f"search-{lang}.js").write_text(script, encoding="utf-8")
    # Preserve OpenAPI externalDocs targets next to the original schema.
    for source in (*docs, *SCHEMAS, TOOLS / "score.html", *GALLERY.iterdir(), ROOT / "LICENSE"):
        if source.is_symlink() or not source.is_file():
            raise ValueError(f"Expected a regular file in the bundle: {source}")
        if source.parent == GALLERY and source.suffix not in {".gif", ".jpg", ".png", ".webp"}:
            raise ValueError(f"Unknown screenshot format: {source.name}")
        target = out / source.relative_to(ROOT)
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(source, target)
    (out / "docs/tools/layers.html").write_text(bundled_layers(), encoding="utf-8")
    print(f"{len(docs)} pages, {len(images)} rendered diagrams")
    for path in (HOME, companion(HOME)):
        print((out / output_path(path)).as_uri())


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, help="new directory to create (default: a temporary directory)")
    parser.add_argument("--diagrams", action="store_true", help="render diagrams with local Mermaid and Chromium")
    args = parser.parse_args()
    if args.output:
        directory = args.output.resolve()
        directory.mkdir(mode=0o700)
    else:
        directory = Path(tempfile.mkdtemp(prefix="mms-docs-")).resolve()
    build(directory, args.diagrams)
