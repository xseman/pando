package ui

import (
	"encoding/binary"
	"os"
	"testing"
	"unicode/utf8"
)

// cmap12 is the code points a TrueType font draws, by its format 12 table.
func cmap12(b []byte) map[rune]bool {
	u16 := func(at int) int { return int(binary.BigEndian.Uint16(b[at:])) }
	u32 := func(at int) int { return int(binary.BigEndian.Uint32(b[at:])) }
	has := map[rune]bool{}

	for i := range u16(4) { // the font's tables
		entry := 12 + 16*i
		if string(b[entry:entry+4]) != "cmap" {
			continue
		}

		cmap := u32(entry + 8)
		for j := range u16(cmap + 2) {
			sub := cmap + u32(cmap+8+8*j)
			if u16(sub) != 12 {
				continue
			}

			for g := range u32(sub + 12) {
				from, to := u32(sub+16+12*g), u32(sub+20+12*g)
				for c := from; c <= to; c++ {
					has[rune(c)] = true
				}
			}
		}
	}

	return has
}

// TestIconsCovered finds every icon pando draws in the font it adds: one that
// joined theme.go without a run of internal/font/icons.py would be a box.
func TestIconsCovered(t *testing.T) {
	b, err := os.ReadFile("../font/PandoIcons.ttf")
	if err != nil {
		t.Fatal(err)
	}

	icons := map[string]string{}
	for _, g := range allGlyphs {
		icons[g.name] = g.nerd
	}

	for name, k := range fileKinds {
		icons["file "+name] = k.glyph
	}

	has := cmap12(b)
	for name, icon := range icons {
		if r, _ := utf8.DecodeRuneInString(icon); !has[r] {
			t.Errorf("%s, U+%04X, is not in PandoIcons.ttf", name, r)
		}
	}
}
