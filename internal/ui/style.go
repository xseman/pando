package ui

import (
	"image/color"
	"strings"
	"sync/atomic"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// ink is a color in four bytes: none, one of the terminal's 256, or RGB. A
// color.Color takes sixteen and an allocation, and compares through its type.
type ink uint32

const (
	inkIndexed ink = 1 << 24 // the low byte is its number, the first 16 the terminal's own palette
	inkRGB     ink = 2 << 24 // the low three bytes are r, g and b
)

// inkOf packs c; nil and lipgloss.NoColor are none.
func inkOf(c color.Color) ink {
	switch c := c.(type) {
	case nil, lipgloss.NoColor:
		return 0
	case ink:
		return c
	case ansi.BasicColor:
		return inkIndexed | ink(c)
	case ansi.IndexedColor:
		return inkIndexed | ink(c)
	}

	r, g, b, _ := c.RGBA()

	return inkRGB | ink(r>>8)<<16 | ink(g>>8)<<8 | ink(b>>8)
}

// color is c for a library, nil for none.
func (c ink) color() color.Color {
	switch {
	case c == 0:
		return nil
	case c&inkRGB != 0:
		return color.RGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 0xff} //nolint:gosec // a byte each
	case c&0xff < 16:
		return ansi.BasicColor(c) //nolint:gosec // its low byte
	}

	return ansi.IndexedColor(c) //nolint:gosec // its low byte
}

// RGBA makes an ink a color.Color.
func (c ink) RGBA() (r, g, b, a uint32) {
	if c == 0 {
		return lipgloss.NoColor{}.RGBA()
	}

	return c.color().RGBA()
}

// attrs are a style's text attributes.
type attrs uint8

const (
	attrBold attrs = 1 << iota
	attrItalic
	attrUnderline
	attrStrike
	attrReverse
)

// style is how a run of text looks, its colors and attributes in sixteen
// bytes: a segment costs nothing to pass, and what is drawn with it compares
// at once. The methods are lipgloss's, whose Style lays text out as well and
// takes over forty times that.
type style struct {
	fg, bg, ul ink // ul is the underline's, the text's own when none
	attrs      attrs
}

func (s style) with(a attrs, on bool) style {
	if s.attrs &^= a; on {
		s.attrs |= a
	}

	return s
}

func (s style) Foreground(c ink) style { s.fg = c; return s }

func (s style) Background(c ink) style { s.bg = c; return s }

func (s style) UnderlineColor(c ink) style { s.ul = c; return s }

func (s style) Bold(on bool) style { return s.with(attrBold, on) }

func (s style) Italic(on bool) style { return s.with(attrItalic, on) }

func (s style) Underline(on bool) style { return s.with(attrUnderline, on) }

func (s style) Strikethrough(on bool) style { return s.with(attrStrike, on) }

func (s style) Reverse(on bool) style { return s.with(attrReverse, on) }

// lip is s for a bubble, which styles its text with lipgloss.
func (s style) lip() lipgloss.Style {
	st := lipgloss.NewStyle()
	if s.fg != 0 {
		st = st.Foreground(s.fg.color())
	}

	if s.bg != 0 {
		st = st.Background(s.bg.color())
	}

	if s.ul != 0 {
		st = st.UnderlineColor(s.ul.color())
	}

	for _, a := range []struct {
		has attrs
		set func(lipgloss.Style, bool) lipgloss.Style
	}{
		{attrBold, lipgloss.Style.Bold},
		{attrItalic, lipgloss.Style.Italic},
		{attrUnderline, lipgloss.Style.Underline},
		{attrStrike, lipgloss.Style.Strikethrough},
		{attrReverse, lipgloss.Style.Reverse},
	} {
		if s.attrs&a.has != 0 {
			st = a.set(st, true)
		}
	}

	return st
}

// Render is text in s: lipgloss's bytes, except that it writes the spaces of
// underlined or struck-through text apart.
func (s style) Render(text string) string {
	if s == (style{}) && !strings.ContainsAny(text, "\t\n") {
		return text
	}

	if strings.ContainsAny(text, "\t\n") { // tabs become spaces, lines are padded to one width
		return s.lip().Render(text)
	}

	pre, suf := s.sides()

	return pre + text + suf
}

// styleSides are the escapes either side of text in st.
type styleSides struct {
	st       style
	pre, suf string
}

// sidesCache holds styleSides where their style hashes to. A frame draws with
// some thirty styles; two that meet in a slot are made again in turn, so it
// needs no bound and no lock.
var sidesCache [1 << 10]atomic.Pointer[styleSides]

// sides are the escapes either side of a line of text in s.
func (s style) sides() (pre, suf string) {
	if s == (style{}) {
		return "", ""
	}

	h := (uint64(s.fg)<<32 | uint64(s.bg)) * 0x9e3779b97f4a7c15
	h = (h ^ uint64(s.ul)<<8 ^ uint64(s.attrs)) * 0x9e3779b97f4a7c15

	slot := &sidesCache[h>>54]
	if c := slot.Load(); c != nil && c.st == s {
		return c.pre, c.suf
	}

	pre, suf, _ = strings.Cut(s.lip().Render("x"), "x")
	slot.Store(&styleSides{s, pre, suf})

	return pre, suf
}
