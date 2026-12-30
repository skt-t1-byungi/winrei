# /// script
# dependencies = ["fonttools", "brotli"]
# ///
"""Builds the title fonts of the site and those of the apps for Japanese and
Chinese.

    for f in kr/NotoSerifKR jp/NotoSerifJP sc/NotoSerifSC tc/NotoSerifTC; do
      curl -fLO "https://raw.githubusercontent.com/google/fonts/main/ofl/notoserif$f%5Bwght%5D.ttf"
    done
    uv run site/fonts/build.py NotoSerif*.ttf

Run it again after a title of the site or a text of the apps changes. One of
the fonts is enough if only its language did. Each keeps weight 900 and the
characters that are in use. The site gets the outlines narrowed to 84 %, which
the apps do themselves.
"""
import hashlib
import json
import pathlib
import re
import sys

from fontTools.pens.transformPen import TransformPen
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.subset import Options, Subsetter
from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont

SOURCES = {
    "11f8d5de6f1b79195efba3828aaa2ec95c1178f5ae976fb23c8d53250a9938f3": "ko",
    "2fd527ba12b6a44ec30d796d633360da0aeba6c5d4af1304ce12bb4dc15a7dfc": "ja",
    "050080d9255a86808f2945bffac582b31ef32bc36411ce29563b4961670c66f9": "zh-Hans",
    "0077e18f57c6908f4a000969880940bdb0dad057c0e8d98b49dc364c3d1b09c6": "zh-Hant",
}
WIDTH = 0.84
SITE = pathlib.Path(__file__).resolve().parent.parent
ROOT = SITE.parent


def narrow(font):
    glyphs, glyf, hmtx = font.getGlyphSet(), font["glyf"], font["hmtx"]
    drawn = {}
    for name in font.getGlyphOrder():
        pen = TTGlyphPen(None)
        glyphs[name].draw(TransformPen(pen, (WIDTH, 0, 0, 1, 0, 0)))
        drawn[name] = pen.glyph()
    for name, glyph in drawn.items():
        glyf[name] = glyph
        advance, _ = hmtx[name]
        glyph.recalcBounds(glyf)
        hmtx[name] = round(advance * WIDTH), getattr(glyph, "xMin", 0)
    if "GPOS" in font:
        for lookup in font["GPOS"].table.LookupList.Lookup:
            for table in lookup.SubTable:
                table = getattr(table, "ExtSubTable", table)
                for value in values(table):
                    for key in ("XAdvance", "XPlacement"):
                        if getattr(value, key, 0):
                            setattr(value, key, round(getattr(value, key) * WIDTH))


def values(table):
    for pairs in getattr(table, "PairSet", None) or []:
        for record in pairs.PairValueRecord:
            yield from filter(None, (record.Value1, record.Value2))
    for first in getattr(table, "Class1Record", None) or []:
        for second in first.Class2Record:
            yield from filter(None, (second.Value1, second.Value2))


def build(source, chars, out, features):
    font = TTFont(source)
    options = Options(layout_features=features, name_IDs=[0, 1, 2, 3, 4, 5, 6, 13, 14], notdef_outline=True, hinting=False)
    subset = Subsetter(options)
    subset.populate(text="".join(sorted(chars)))
    subset.subset(font)
    font = instantiateVariableFont(font, {"wght": 900})
    if out.suffix == ".woff2":
        narrow(font)
        font.flavor = "woff2"
    for record in font["name"].names:
        if record.nameID in (1, 4):
            record.string = "WinRei Display"
        elif record.nameID == 6:
            record.string = "WinReiDisplay-Black"
    font.save(out)
    held = "".join(sorted(chr(c) for c in font.getBestCmap() if c > 0x2E80))
    print(f"{out.relative_to(ROOT)}  {len(chars)} characters  {out.stat().st_size / 1024:.0f} KB")
    return held


def titles(lang):
    """The characters of the titles and of elements with data-display."""
    words = json.loads((SITE / f"words/{lang}.json").read_text())
    text = "".join(re.findall(r"(?:<h[1-3]\b[^>]*|data-display)>([^<]*)", (SITE / "landing.html").read_text()))
    text = re.sub(r'{{word "(\w+)"}}', lambda m: words[m[1]], text)
    for page in (SITE / "docs" / lang).glob("*.html"):
        text += page.read_text().split("</h1>")[0]
    return set(text)


def texts(lang):
    """The characters of everything the apps say."""
    host = (ROOT / "internal/host/locale/catalog_windows.go").read_text()
    host = host.split(f'Tag: "{lang}"')[1].split("\n}\n")[0]
    return set(host).union(*(text[lang] for text in json.loads((ROOT / "internal/macui/words.json").read_text()).values()))


listed = SITE / "fonts/characters.json"  # for the test
have = json.loads(listed.read_text()) if listed.exists() else {}
latin = {chr(c) for c in range(0x20, 0x7F)} | set("“”‘’…·–")
for source in map(pathlib.Path, sys.argv[1:]):
    lang = SOURCES.get(hashlib.sha256(source.read_bytes()).hexdigest())
    if not lang:
        sys.exit(f"{source} is not the version of Noto Serif that both apps use.")
    chars = titles(lang)
    if lang == "ko":
        build(source, latin, SITE / "fonts/display-latin.woff2", ["kern", "liga"])
        chars |= titles("en")
    else:
        build(source, latin | {c for c in texts(lang) if c > "~"}, ROOT / f"internal/design/assets/display-{lang}.ttf", ["kern", "liga"])
    chars = {c for c in chars if ord(c) > 0x2E80}
    have[lang] = build(source, chars, SITE / f"fonts/display-{lang}.woff2", ["kern", "vert"])
listed.write_text(json.dumps(have, ensure_ascii=False, indent=2) + "\n")
