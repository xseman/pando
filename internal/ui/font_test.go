package ui

import (
	"encoding/binary"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/xseman/pando/internal/proto"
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

// TestSignsApart keeps one sign for one thing, with the font and without it: a
// pin was an idle session's ○, and a worktree had a branch's icon. An exited
// session is left out, as its ✕ is the one that closes a tab too, and so is a
// flagged one, which has the flag's own.
func TestSignsApart(t *testing.T) {
	signs := map[string]string{}
	sign := func(s, of string) {
		if was := signs[s]; was != "" && was != of {
			t.Errorf("%q is %s and %s", s, was, of)
		}

		signs[s] = of
	}

	for _, s := range []proto.Session{
		{Status: "asleep"},
		{Status: "blocked"},
		{Status: "running"},
		{Status: "idle"},
		{Status: "idle", Attention: true},
		{Status: "idle", HitLimit: &proto.HitLimit{}},
		{Status: "idle", Schedules: []proto.Schedule{{}}},
	} {
		glyph, _ := sessionGlyph(s)
		sign(strings.TrimSpace(glyph), "a session "+sessionState(s))
	}

	for _, g := range allGlyphs {
		if g == icGit { // the branch's icon, as in VS Code
			continue
		}

		sign(g.nerd, g.name+" as "+g.text)
		sign(g.text, g.name+" as "+g.text)
	}
}
