# /// script
# dependencies = ["fonttools", "brotli"]
# ///
"""Builds the display font of the site from the titles on its pages.

    curl -fLO 'https://raw.githubusercontent.com/google/fonts/main/ofl/notoserifkr/NotoSerifKR%5Bwght%5D.ttf'
    uv run site/fonts/build.py 'NotoSerifKR%5Bwght%5D.ttf'

Run it again after a title changes. It takes weight 900 of Noto Serif KR,
narrows the outlines to 76 %, a little more than both apps do, keeps only the characters that
titles use and writes one file for Latin and one for Korean.
"""
import hashlib
import pathlib
import sys
from html.parser import HTMLParser

from fontTools.pens.transformPen import TransformPen
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.subset import Options, Subsetter
from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont

SHA256 = "11f8d5de6f1b79195efba3828aaa2ec95c1178f5ae976fb23c8d53250a9938f3"
WIDTH = 0.76
SITE = pathlib.Path(__file__).resolve().parent.parent
TITLES = {"h1", "h2", "h3"}


class Titles(HTMLParser):
    """Collects the text of titles and of elements with data-display."""

    def __init__(self):
        super().__init__()
        self.open, self.text = [], set()

    def handle_starttag(self, tag, attrs):
        if tag not in {"br", "img", "input", "link", "meta", "source", "wbr"}:
            self.open.append(tag in TITLES or "data-display" in dict(attrs))

    def handle_endtag(self, tag):
        if self.open:
            self.open.pop()

    def handle_data(self, data):
        if any(self.open):
            self.text |= set(data)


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
    narrow(font)
    for record in font["name"].names:
        if record.nameID in (1, 4):
            record.string = "WinRei Display"
        elif record.nameID == 6:
            record.string = "WinReiDisplay-Black"
    font.flavor = "woff2"
    font.save(out)
    print(f"{out.relative_to(SITE)}  {len(chars)} characters  {out.stat().st_size / 1024:.0f} KB")


source = pathlib.Path(sys.argv[1])
if hashlib.sha256(source.read_bytes()).hexdigest() != SHA256:
    sys.exit("This is not the version of Noto Serif KR that both apps use.")
titles = Titles()
for page in (SITE / "index.html", SITE / "ko/index.html"):
    titles.feed(page.read_text())
latin = {chr(c) for c in range(0x20, 0x7F)} | set("“”‘’…·–")
build(source, latin, SITE / "fonts/display-latin.woff2", ["kern", "liga"])
build(source, {c for c in titles.text if ord(c) > 0x2E80}, SITE / "fonts/display-cjk.woff2", ["kern", "vert"])
