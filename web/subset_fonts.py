"""Build optional preload fonts from the bundled Galmuri originals.

Only maintainers rebuilding these assets need FontTools and Brotli. The
original fonts remain available to render other player names and chat.
"""

import argparse
from io import BytesIO
from pathlib import Path

from fontTools import subset
from fontTools.pens.recordingPen import DecomposingRecordingPen
from fontTools.ttLib import TTFont

WEB = Path(__file__).resolve().parent
ASSETS = WEB / "assets"


def characters():
    # Include common names in addition to the literal interface text.
    chars = set(range(0x20, 0x100))
    chars.update(range(0x2000, 0x2070))
    chars.update(range(0x3130, 0x3190))
    # Keeping these CJK reference shapes makes small Korean labels render
    # like the original in the Chromium comparison, including regular text.
    chars.update(map(ord, "田囗国國日目口回二三王主一水中由甲金木林書川本軍四人天門大漢"))
    chars.update(i for i in range(0xAC00, 0xD7A4) if len(chr(i).encode("euc_kr")) == 2)
    paths = [p for p in WEB.iterdir() if p.suffix in {".css", ".html", ".js"}]
    paths += [p for p in (WEB.parent / "internal").rglob("*.go") if not p.name.endswith("_test.go")]
    for path in paths:
        chars.update(map(ord, path.read_text(encoding="utf-8")))
    return chars


def build(source, style, chars):
    font = TTFont(source, recalcTimestamp=False)
    if style == "Bold":
        font["head"].macStyle |= 1  # Match the source's OS/2 bold flag.
    options = subset.Options()
    options.name_IDs = ["*"]
    options.name_languages = ["*"]
    options.layout_features = ["*"]
    sub = subset.Subsetter(options)
    sub.populate(unicodes=chars & font.getBestCmap().keys())
    sub.subset(font)
    # Give this derivative its own family while retaining attribution,
    # copyright, license and version metadata from the original.
    family = "MMS Interface"
    names = {1: family, 2: style, 3: f"MMS;MMSInterface-{style}", 4: f"{family} {style}",
             6: f"MMSInterface-{style}", 16: family, 17: style, 21: family, 22: style}
    for record in font["name"].names:
        if record.nameID in names:
            record.string = names[record.nameID].encode(record.getEncoding())
    out = BytesIO()
    font.save(out)
    return out.getvalue()


def verify(source, data, chars):
    full, small = TTFont(source), TTFont(BytesIO(data))
    cmap, reduced = full.getBestCmap(), small.getBestCmap()
    if set(reduced) != chars & cmap.keys():
        raise ValueError("unexpected character coverage")
    if not {0, 13, 14} <= {r.nameID for r in small["name"].names}:
        raise ValueError("missing font license metadata")
    for table, fields in [("head", ("unitsPerEm",)), ("hhea", ("ascent", "descent", "lineGap")),
                          ("OS/2", ("sTypoAscender", "sTypoDescender", "sTypoLineGap", "usWeightClass"))]:
        if any(getattr(full[table], key) != getattr(small[table], key) for key in fields):
            raise ValueError(f"changed layout metrics in {table}")
    original, subset_glyphs = full.getGlyphSet(), small.getGlyphSet()
    for codepoint, name in reduced.items():
        a, b = original[cmap[codepoint]], subset_glyphs[name]
        pen_a, pen_b = DecomposingRecordingPen(original), DecomposingRecordingPen(subset_glyphs)
        a.draw(pen_a)
        b.draw(pen_b)
        if a.width != b.width or pen_a.value != pen_b.value:
            raise ValueError(f"changed outline or advance at U+{codepoint:04X}")
    return len(reduced)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="verify the committed output without writing")
    args = parser.parse_args()
    chars = characters()
    for style, suffix in [("Regular", ""), ("Bold", "-Bold")]:
        source = ASSETS / f"Galmuri11{suffix}.woff2"
        output = ASSETS / f"MMSInterface{suffix}.woff2"
        data = build(source, style, chars)
        size = verify(source, data, chars)
        if args.check:
            if not output.exists() or output.read_bytes() != data:
                raise SystemExit(f"{output.name} differs from the generated subset")
        else:
            output.write_bytes(data)
        print(output.name, size, "characters,", len(data), "bytes")


if __name__ == "__main__":
    main()
