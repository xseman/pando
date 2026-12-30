#!/usr/bin/env -S uv run --script
# /// script
# dependencies = ["fonttools==4.60.1"]
# ///
"""Cut PandoIcons.ttf, the icons internal/ui draws, out of Symbols Nerd Font Mono.

	internal/font/icons.py SymbolsNerdFontMono-Regular.ttf

The committed font is cut from Nerd Fonts v3.5.1; another release redraws icons.
Run it when an icon joins or leaves theme.go: TestIconsCovered names a missing one.
"""

import pathlib
import re
import sys

from fontTools import subset
from fontTools.ttLib import TTFont

here = pathlib.Path(__file__).parent


def private(code):
	if 0xF5D0 <= code <= 0xF60D:  # branch lines, which the terminal draws itself (agents.go)
		return False

	return 0xE000 <= code <= 0xF8FF or code >= 0xF0000


codes = set()
for path in here.parent.glob("ui/*.go"):
	if path.name.endswith("_test.go"):
		continue

	text = path.read_text()
	codes |= {ord(c) for c in text}
	codes |= {int(a or b, 16) for a, b in re.findall(r"\\u([0-9a-fA-F]{4})|\\U([0-9a-fA-F]{8})", text)}

codes = sorted(filter(private, codes))
font = TTFont(sys.argv[1], recalcTimestamp=False)

missing = [hex(c) for c in codes if c not in font.getBestCmap()]
if missing:
	sys.exit(f"not in {sys.argv[1]}: {' '.join(missing)}")

options = subset.Options(layout_features=[], name_IDs=["*"], notdef_outline=True, hinting=False, glyph_names=False)
subsetter = subset.Subsetter(options)
subsetter.populate(unicodes=codes)
subsetter.subset(font)

names = {1: "Pando Icons", 3: "Pando Icons Regular", 4: "Pando Icons Regular", 6: "PandoIcons-Regular", 16: "Pando Icons"}
for record in list(font["name"].names):
	if record.nameID in names:
		font["name"].setName(names[record.nameID], record.nameID, record.platformID, record.platEncID, record.langID)

font.save(here / "PandoIcons.ttf")
print(len(codes), "icons")
