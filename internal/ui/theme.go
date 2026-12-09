package ui

import (
	"encoding/json"
	"fmt"
	"image/color"
	"io"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// palette holds every color the UI draws with. Nothing else defines a color,
// so switching themes can never leave a dark-only color on a light terminal.
// Values follow VS Code's 2026 themes; herdr-sidebar's Material set colors the file icons.
type palette struct {
	light                                                                        bool
	modified, untracked, added, renamed, deleted, conflict, ignored              color.Color
	selBg, selUnfocusedBg, hoverBg                                               color.Color
	selFg                                                                        color.Color // nil keeps each segment's own color
	accent, headerAccent                                                         color.Color
	buttonBg, buttonFg, buttonHoverBg, buttonSep, mutedButtonBg, mutedButtonFg   color.Color
	inputBorder, inputBg, sectionBg, badgeBg, badgeFg                            color.Color
	keycapBg, keycapFg                                                           color.Color
	twistieHoverBg                                                               color.Color // a tree chevron or a row's hover button under the pointer, clear of hover_bg and sel_bg
	textSelBg, matchBg, wordHiBg                                                 color.Color
	matchFg                                                                      color.Color // a search match's text over matchBg; nil keeps the text's own
	rangeHiBg, findMatchBg, findHitBg                                            color.Color // Go to Line's line; find's other and current matches
	lineHiBg                                                                     color.Color // the cursor's line in a file, VS Code's editor.lineHighlightBackground; nil for none
	diffDelBg, diffDelWordBg, diffAddBg, diffAddWordBg, diffDelMark, diffAddMark color.Color
	diffModMark                                                                  color.Color // a line changed, in the gutter and on the scrollbar: yellow, apart from the added green and the text
	// merge conflict blocks in an editor: VS Code's merge.*Background over the editor background
	mergeCurrentHeadBg, mergeCurrentBg, mergeIncomingHeadBg, mergeIncomingBg, mergeCommonHeadBg, mergeCommonBg color.Color
	ok, warn, errc, attention                                                                                  color.Color
	blockedBg, limitBg, doneBg                                                                                 color.Color // session_highlight: error, warning and attention over the sidebar
	blockedSoftBg, limitSoftBg, doneSoftBg                                                                     color.Color // the other shade of their pulse
	sliderBg, sliderHoverBg, sliderActiveBg, rulerBorder                                                       color.Color // VS Code's scrollbarSlider at rest, hovered and held over the editor, and editorOverviewRuler.border, the same as activityBar.border
	trackBg                                                                                                    color.Color // the scrollbar's track, a solid column; nil draws a thin rule in rulerBorder
	tabBorder                                                                                                  color.Color // tab.border, a shade stronger for a terminal
	panelBorder                                                                                                color.Color // panel_borders' frames and the dividers between columns, as soft as Claude Code's prompt rules
	sashHover                                                                                                  color.Color // VS Code's sash.hoverBorder: a divider under a resting pointer, a shade off the accent it drags in; also the focused commit message box's frame and a GitHub comment's
	whitespace                                                                                                 color.Color // VS Code's editorWhitespace.foreground: the · and → of render_whitespace; the inactive indent guides of the Explorer and the editor too, tree.inactiveIndentGuidesStroke's shade
	indentGuide                                                                                                color.Color // VS Code's tree.indentGuidesStroke: the Explorer's active indent guide, the one around the selection, and the editor's around the cursor
	mdCode, mdCodeBg                                                                                           color.Color // code in rendered Markdown: inline code's text, glow's salmon, and the background of it and of code blocks
	lineNumber, lineNumberActive                                                                               color.Color // a file's line numbers and the cursor's, Dark and Light Modern's (subtler than 2026's); nil is the terminal's text color
	barBg                                                                                                      color.Color // VS Code's activityBar.background and statusBar.background: the activity bar down a side, a rail and the status bar; the editor strip's band, editorGroupHeader.tabsBackground; nil keeps the terminal's
	barActiveBg                                                                                                color.Color // VS Code 2026's activity bar tile under the open view's icon, and a tab under the mouse on the band; nil marks the edge instead, and takes hover_bg
	highlightFg                                                                                                color.Color // VS Code's list.highlightForeground: the letters a query matched in a picker, a completion or a hover's label
	descFg                                                                                                     color.Color // VS Code's descriptionForeground: a picker's dates, details and group labels, where Faint is not drawn by every terminal
}

func hex(s string) color.Color { return lipgloss.Color(s) }
func ansi16(n int) color.Color { return lipgloss.Color(strconv.Itoa(n)) }

var (
	// vscodeDark is VS Code's Dark 2026: flat neutral greys, a teal accent,
	// translucent list colors flattened over the editor and sidebar
	// backgrounds.
	vscodeDark = palette{
		modified: hex("#e5ba7d"), untracked: hex("#73c991"), added: hex("#73c991"), renamed: hex("#73c991"),
		deleted: hex("#f48771"), conflict: hex("#f48771"), ignored: hex("#666666"), // sleepers and ignored files recede, as Simple Light's
		selBg: hex("#2c4259"), selUnfocusedBg: hex("#2c2d2e"), hoverBg: hex("#2b2c2d"),
		accent: hex("#3994bc"), headerAccent: hex("#48a0c7"),
		buttonBg: hex("#297aa0"), buttonFg: hex("#ffffff"), buttonHoverBg: hex("#3a8db5"), buttonSep: hex("#5aa9c9"),
		mutedButtonBg: hex("#2c2d2e"), mutedButtonFg: hex("#a6a6a6"), // grey: nothing to do, or not the active repository
		inputBorder: hex("#55575a"), inputBg: hex("#242526"), sectionBg: hex("#202122"), badgeBg: hex("#3c3d40"), badgeFg: hex("#cccccc"),
		keycapBg: hex("#313233"), keycapFg: hex("#bfbfbf"), twistieHoverBg: hex("#3a536d"), // the selected row a soft blue, as Simple Light's
		textSelBg: hex("#21536a"), matchBg: hex("#1e4352"), wordHiBg: hex("#192d37"),
		rangeHiBg: hex("#242526"), findMatchBg: hex("#1d3d4b"), findHitBg: hex("#255f77"), lineHiBg: hex("#1f2021"),
		diffDelBg: hex("#352021"), diffDelWordBg: hex("#5a3232"), diffAddBg: hex("#1b2d1d"), diffAddWordBg: hex("#274129"),
		diffDelMark: hex("#f28772"), diffAddMark: hex("#72c892"), diffModMark: hex("#e2c08d"),
		mergeCurrentHeadBg: hex("#2f7366"), mergeCurrentBg: hex("#25403b"), mergeIncomingHeadBg: hex("#2f628f"), mergeIncomingBg: hex("#25394b"),
		mergeCommonHeadBg: hex("#383838"), mergeCommonBg: hex("#282828"),
		ok: hex("#7a7a7a"), warn: hex("#cca700"), errc: hex("#f48771"), attention: hex("#ad80d7"),
		blockedBg: hex("#4f342e"), limitBg: hex("#4a3f1e"), doneBg: hex("#3d3248"),
		blockedSoftBg: hex("#35272a"), limitSoftBg: hex("#332b1a"), doneSoftBg: hex("#2b2733"),
		sliderBg: hex("#57585a"), sliderHoverBg: hex("#676869"), sliderActiveBg: hex("#6e6f70"), rulerBorder: hex("#2a2b2c"), trackBg: hex("#2a2b2c"),
		tabBorder: hex("#3c3d40"), panelBorder: hex("#3c3d40"),
		sashHover: hex("#2c7092"), whitespace: hex("#3e3f40"), indentGuide: hex("#585858"), mdCode: hex("#ff7b72"), mdCodeBg: hex("#242526"),
		lineNumber: hex("#6e7681"), lineNumberActive: hex("#cccccc"), descFg: hex("#9d9d9d"), highlightFg: hex("#6cb8dc"),
		barBg: hex("#191a1b"), barActiveBg: hex("#2b2c2d"),
	}
	// simpleLight is Simple Light (github.com/xseman/simple-light), the
	// author's VS Code and Zed theme on Light Modern: black text, few
	// colors. Ink marks focus, a soft blue the selected row, and color is
	// left to states; idle is grey. Zed's values where its theme names one
	// (the scrollbar), VS Code's for the rest; diffs and the cursor's line
	// keep pando's own.
	simpleLight = palette{
		light: true,
		// Git states as ttt's default-light colors them: modified amber, added green, deleted red.
		modified: hex("#9e6a03"), untracked: hex("#1b7a2a"), added: hex("#1b7a2a"), renamed: hex("#1b7a2a"),
		deleted: hex("#c72a2a"), conflict: hex("#c586c0"), ignored: hex("#a3a3a3"),
		selBg: hex("#d3e4f8"), selUnfocusedBg: hex("#f1f1f1"), hoverBg: hex("#f5f5f5"), selFg: hex("#000000"),
		accent: hex("#1a1a1a"), headerAccent: hex("#1a1a1a"),
		// The solid button with RGB white text; ANSI white is grey on light profiles.
		buttonBg: hex("#1a1a1a"), buttonFg: hex("#ffffff"), buttonHoverBg: hex("#333333"), buttonSep: hex("#707070"),
		mutedButtonBg: hex("#e5e5e5"), mutedButtonFg: hex("#3b3b3b"),
		inputBorder: hex("#b8b8b8"), inputBg: hex("#ffffff"), sectionBg: hex("#f8f8f8"), badgeBg: hex("#cccccc"), badgeFg: hex("#3b3b3b"),
		keycapBg: hex("#eaeaea"), keycapFg: hex("#3b3b3b"), twistieHoverBg: hex("#c3d8f2"),
		// Matches in yellow, the one selected deeper. The word under the cursor
		// keeps pando's blue: Simple Light's #d6ebff turns cyan in 256 colors.
		textSelBg: hex("#bed6ed"), matchBg: hex("#ffdd00"), wordHiBg: hex("#d9e9f7"),
		rangeHiBg: hex("#eaeaea"), findMatchBg: hex("#fff4b0"), findHitBg: hex("#ffdd00"), lineHiBg: hex("#f2f2f2"),
		// pando's own diff colors, not Simple Light's.
		diffDelBg: hex("#f3dada"), diffDelWordBg: hex("#e2a8a8"), diffAddBg: hex("#e6ecdb"), diffAddWordBg: hex("#c5d1aa"),
		diffDelMark: hex("#ad0707"), diffAddMark: hex("#587c0c"), diffModMark: hex("#2090d3"), // VS Code light's modified gutter: yellow fades on white
		mergeCurrentHeadBg: hex("#a0e4d7"), mergeCurrentBg: hex("#d9f4ef"), mergeIncomingHeadBg: hex("#a0d3ff"), mergeIncomingBg: hex("#d9edff"),
		mergeCommonHeadBg: hex("#c0c0c0"), mergeCommonBg: hex("#e6e6e6"),
		ok: hex("#8c8c8c"), warn: hex("#9a5a00"), errc: hex("#c5000b"), attention: hex("#862f95"),
		blockedBg: hex("#edd4d4"), limitBg: hex("#f0e2c8"), doneBg: hex("#e2d9e8"),
		blockedSoftBg: hex("#f6e8e8"), limitSoftBg: hex("#f7eedd"), doneSoftBg: hex("#efeaf3"),
		// Zed's slider over no track: a rule down it, its border.
		sliderBg: hex("#c1c1c1"), sliderHoverBg: hex("#929292"), sliderActiveBg: hex("#666666"), rulerBorder: hex("#d8d8d8"),
		tabBorder: hex("#d8d8d8"), panelBorder: hex("#d0d0d0"),
		sashHover: hex("#8a8a8a"), whitespace: hex("#d3d3d3"), indentGuide: hex("#919191"), mdCode: hex("#ab6526"), mdCodeBg: hex("#f8f8f8"),
		lineNumber: hex("#6e7681"), lineNumberActive: hex("#171184"), descFg: hex("#6e6e6e"), highlightFg: hex("#0066bf"),
		barBg: hex("#f8f8f8"), barActiveBg: hex("#ececec"),
	}
	// terminalPal inherits the terminal profile's ANSI colors. Diff tints stay
	// RGB: an ANSI background would collide with remapped syntax colors.
	terminalPal = palette{
		modified: ansi16(3), untracked: ansi16(2), added: ansi16(10), renamed: ansi16(2),
		deleted: ansi16(1), conflict: ansi16(9), ignored: ansi16(8), descFg: ansi16(8), highlightFg: ansi16(12),
		selBg: ansi16(8), selUnfocusedBg: ansi16(0), hoverBg: ansi16(0), selFg: ansi16(15),
		accent: ansi16(4), headerAccent: ansi16(12),
		buttonBg: ansi16(4), buttonFg: ansi16(15), buttonHoverBg: ansi16(12), buttonSep: ansi16(12),
		mutedButtonBg: ansi16(0), mutedButtonFg: ansi16(7),
		inputBorder: ansi16(8), inputBg: ansi16(0), sectionBg: ansi16(0), badgeBg: ansi16(8), badgeFg: ansi16(15),
		keycapBg: ansi16(8), keycapFg: ansi16(15), twistieHoverBg: ansi16(8),
		textSelBg: ansi16(8), matchBg: ansi16(3), matchFg: ansi16(0), wordHiBg: ansi16(8),
		rangeHiBg: ansi16(0), findMatchBg: ansi16(8), findHitBg: ansi16(3),
		diffDelBg: vscodeDark.diffDelBg, diffDelWordBg: vscodeDark.diffDelWordBg,
		diffAddBg: vscodeDark.diffAddBg, diffAddWordBg: vscodeDark.diffAddWordBg,
		diffDelMark: vscodeDark.diffDelMark, diffAddMark: vscodeDark.diffAddMark, diffModMark: ansi16(3),
		mergeCurrentHeadBg: vscodeDark.mergeCurrentHeadBg, mergeCurrentBg: vscodeDark.mergeCurrentBg,
		mergeIncomingHeadBg: vscodeDark.mergeIncomingHeadBg, mergeIncomingBg: vscodeDark.mergeIncomingBg,
		mergeCommonHeadBg: vscodeDark.mergeCommonHeadBg, mergeCommonBg: vscodeDark.mergeCommonBg,
		ok: ansi16(2), warn: ansi16(3), errc: ansi16(1), attention: ansi16(5),
		blockedBg: vscodeDark.blockedBg, limitBg: vscodeDark.limitBg, doneBg: vscodeDark.doneBg,
		blockedSoftBg: vscodeDark.blockedSoftBg, limitSoftBg: vscodeDark.limitSoftBg, doneSoftBg: vscodeDark.doneSoftBg,
		sliderBg: ansi16(8), sliderHoverBg: ansi16(7), sliderActiveBg: ansi16(7), rulerBorder: ansi16(8),
		tabBorder: ansi16(8), panelBorder: ansi16(8),
		sashHover: ansi16(12), whitespace: ansi16(8), indentGuide: ansi16(7), mdCode: ansi16(9), mdCodeBg: ansi16(0),
		lineNumber: ansi16(8),
	}

	// themeNames is the Settings cycle order; "vscode" follows the terminal background.
	// defaultDrawers are the Source Control drawers shown without a setting.
	defaultDrawers = []string{"Graph", "Commits", "Branches", "Remotes", "Stashes"}

	themeNames = []string{"vscode", "vscode-dark", "vscode-light", "terminal"}

	// iconSets is the Settings cycle order: Nerd Font glyphs, herdr-sidebar's
	// emoji, or plain text labels.
	iconSets = []string{"nerd", "emoji", "ascii"}

	// blankModes is the Settings cycle order of render_whitespace, VS Code's.
	blankModes = []string{"none", "boundary", "selection", "trailing", "all"}

	pal        = vscodeDark
	iconsNerd  bool   // glyphs from a Nerd Font
	iconsEmoji bool   // emoji, which any font draws
	lookDark   = true // the theme is dark, which VS Code shades a staged change's gutter mark darker on

	plain  = lipgloss.NewStyle()
	dim    = fg(pal.descFg) // a color, not SGR faint: not every terminal draws faint
	bold   = lipgloss.NewStyle().Bold(true)
	accent = lipgloss.NewStyle().Foreground(pal.headerAccent).Bold(true)
)

// matchStyle is base marking a search match: on match_bg, in match_fg when
// a theme gives one.
func matchStyle(base lipgloss.Style) lipgloss.Style {
	if base = base.Background(pal.matchBg); pal.matchFg != nil {
		base = base.Foreground(pal.matchFg)
	}

	return base
}

// colorKeys maps config.toml [colors] keys to the palette fields they override.
func (p *palette) colorKeys() map[string]*color.Color {
	return map[string]*color.Color{
		"modified": &p.modified, "untracked": &p.untracked, "added": &p.added, "renamed": &p.renamed,
		"deleted": &p.deleted, "conflict": &p.conflict, "ignored": &p.ignored,
		"sel_bg": &p.selBg, "sel_unfocused_bg": &p.selUnfocusedBg, "hover_bg": &p.hoverBg, "sel_fg": &p.selFg,
		"accent": &p.accent, "header_accent": &p.headerAccent,
		"button_bg": &p.buttonBg, "button_fg": &p.buttonFg, "button_hover_bg": &p.buttonHoverBg, "button_sep": &p.buttonSep,
		"muted_button_bg": &p.mutedButtonBg, "muted_button_fg": &p.mutedButtonFg,
		"input_border": &p.inputBorder, "input_bg": &p.inputBg, "section_bg": &p.sectionBg, "badge_bg": &p.badgeBg, "badge_fg": &p.badgeFg,
		"keycap_bg": &p.keycapBg, "keycap_fg": &p.keycapFg, "twistie_hover_bg": &p.twistieHoverBg, "text_sel_bg": &p.textSelBg, "match_bg": &p.matchBg, "match_fg": &p.matchFg, "word_hi_bg": &p.wordHiBg,
		"range_hi_bg": &p.rangeHiBg, "find_match_bg": &p.findMatchBg, "find_hit_bg": &p.findHitBg, "line_highlight_bg": &p.lineHiBg,
		"diff_del_bg": &p.diffDelBg, "diff_del_word_bg": &p.diffDelWordBg, "diff_add_bg": &p.diffAddBg,
		"diff_add_word_bg": &p.diffAddWordBg, "diff_del_mark": &p.diffDelMark, "diff_add_mark": &p.diffAddMark, "diff_mod_mark": &p.diffModMark,
		"merge_current_head_bg": &p.mergeCurrentHeadBg, "merge_current_bg": &p.mergeCurrentBg,
		"merge_incoming_head_bg": &p.mergeIncomingHeadBg, "merge_incoming_bg": &p.mergeIncomingBg,
		"merge_common_head_bg": &p.mergeCommonHeadBg, "merge_common_bg": &p.mergeCommonBg,
		"ok": &p.ok, "warn": &p.warn, "error": &p.errc, "attention": &p.attention,
		"blocked_bg": &p.blockedBg, "limit_bg": &p.limitBg, "done_bg": &p.doneBg, "blocked_soft_bg": &p.blockedSoftBg, "limit_soft_bg": &p.limitSoftBg, "done_soft_bg": &p.doneSoftBg,
		"scrollbar_slider": &p.sliderBg, "scrollbar_slider_hover": &p.sliderHoverBg, "scrollbar_slider_active": &p.sliderActiveBg, "overview_ruler_border": &p.rulerBorder, "scrollbar_track": &p.trackBg,
		"tab_border": &p.tabBorder, "panel_border": &p.panelBorder, "sash_hover": &p.sashHover, "whitespace": &p.whitespace, "indent_guide": &p.indentGuide,
		"md_code": &p.mdCode, "md_code_bg": &p.mdCodeBg, "bar_bg": &p.barBg, "bar_active_bg": &p.barActiveBg,
		"line_number": &p.lineNumber, "line_number_active": &p.lineNumberActive, "description": &p.descFg, "list_highlight": &p.highlightFg,
	}
}

// parseColor reads "#rrggbb" or an ANSI color number 0-255.
func parseColor(s string) (color.Color, bool) {
	if _, err := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32); err == nil && len(s) == 7 && s[0] == '#' {
		return hex(s), true
	}

	if n, err := strconv.Atoi(s); err == nil && n >= 0 && n <= 255 {
		return lipgloss.Color(s), true
	}

	return nil, false
}

// lookGen counts the looks applied: what was drawn in an older one is
// drawn again.
var lookGen int

// applyLook selects the palette, applies the config's [colors] overrides
// (invalid ones are skipped; pando doctor lists the keys) and the icon set.
func applyLook(theme string, dark bool, icons string, colors map[string]string) {
	lookGen++

	switch {
	case theme == "terminal":
		pal, lookDark = terminalPal, dark
	case theme == "vscode-dark", theme != "vscode-light" && dark:
		pal, lookDark = vscodeDark, true
	default:
		pal, lookDark = simpleLight, false
	}

	keys := pal.colorKeys()
	for k, v := range colors {
		if c, ok := parseColor(v); ok && keys[k] != nil {
			*keys[k] = c
		}
	}

	iconsNerd, iconsEmoji = icons == "nerd", icons == "emoji"
	accent = lipgloss.NewStyle().Foreground(pal.headerAccent).Bold(true)
	dim = fg(pal.descFg)
}

func fg(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }

func statusColor(letter byte) color.Color {
	switch letter {
	case 'M', '*':
		return pal.modified
	case 'A':
		return pal.added
	case 'U':
		return pal.untracked
	case 'D':
		return pal.deleted
	case 'R', 'C':
		return pal.renamed
	case '!':
		return pal.conflict
	}

	return pal.ignored
}

// keycap draws a key as a small raised chip.
func keycap(k string) string { return keycapHot().Render(" " + k + " ") }

// keycapHot is the raised look of a key, or of a button under the mouse.
func keycapHot() lipgloss.Style {
	return lipgloss.NewStyle().Background(pal.keycapBg).Foreground(pal.keycapFg)
}

// rowButtonHot is a row's button under the mouse: the row under it is already
// in hover_bg or sel_bg, which keycap_bg barely stands out from.
func rowButtonHot() lipgloss.Style {
	return keycapHot().Background(pal.twistieHoverBg)
}

// tabGap is the column after every tab of a strip, where tab.border's
// hairline sets it apart from the next.
const tabGap = 1

// tabCloseW is the cells ending a tab's label that close it: a space, the ✕
// and a space, which closeHot raises together.
const tabCloseW = 3

// tabClose is the end of a tab's label: the ✕ on the active tab and on the
// one under the mouse, as much blank on the others, so a tab keeps its width
// whichever one shows it and the strip never shifts under the pointer, as
// VS Code's does.
func tabClose(shown bool) string {
	if shown {
		return icClose.s() + " "
	}

	return strings.Repeat(" ", ansi.StringWidth(icClose.s())) + " "
}

// editorMark is the end of an editor tab: ● while it has unsaved changes and
// the mouse is not on it, else tabClose's ✕.
func editorMark(active, over, dirty bool) string {
	if !dirty || over {
		return tabClose(active || over)
	}

	return "●" + strings.Repeat(" ", max(ansi.StringWidth(icClose.s())-1, 0)) + " "
}

// tabChip draws one tab of a strip: the active one bold, any other dim, both
// without a fill, so the strips agree with the editor's; a tab with a bg (the
// one under the mouse, a session's highlight) is dim on it. A blank follows,
// as herdr's tabs have.
func tabChip(label string, active bool, bg color.Color) []seg {
	st := dim

	switch {
	case active:
		st = lipgloss.NewStyle().Bold(true)
		if pal.selFg != nil {
			st = st.Foreground(pal.selFg)
		}

	case bg != nil:
		st = dim.Background(bg)
	}

	return []seg{sgOwn(label, st), sg(" ", plain)}
}

// closeHot raises the tabCloseW cells that end a chip's label, as a button
// under the mouse, so the tab shows where a click closes it.
func closeHot(chip []seg) []seg {
	r := []rune(chip[0].s)
	if len(r) < tabCloseW {
		return chip
	}

	body, x := chip[0], sgOwn(string(r[len(r)-tabCloseW:]), keycapHot())
	body.s = string(r[:len(r)-tabCloseW])

	return append([]seg{body, x}, chip[1:]...)
}

// badge is a count in a chip of its own color.
func badge(s string) seg {
	return sgOwn(" "+s+" ", lipgloss.NewStyle().Background(pal.badgeBg).Foreground(pal.badgeFg))
}

// glyph is a Nerd Font icon, named after its VS Code codicon (or its Font
// Awesome / devicon name where herdr-sidebar picks one of those), with the
// emoji herdr-sidebar draws in its place and the text shown with neither.
type glyph struct{ name, nerd, text, emoji string }

func (g glyph) s() string {
	switch {
	case iconsNerd:
		return g.nerd
	case iconsEmoji && g.emoji != "":
		return g.emoji
	}

	return g.text
}

// short is the glyph at its narrowest, for a chip one cell wide: the icon, or
// the first letter of the label without one.
func (g glyph) short() string {
	if iconsNerd || (iconsEmoji && g.emoji != "") {
		return g.s()
	}

	r, _ := utf8.DecodeRuneInString(g.text) // a one-rune label is a symbol, not a word

	return string(r)
}

var (
	icFiles      = glyph{"folder", "\uea83", "Files", "📁"}
	icGit        = glyph{"code-fork (fa)", "\uf126", "Git", "🔀"}
	icSpaces     = glyph{"multiple-windows", "\ueb23", "Sessions", "🪟"}
	icTerminal   = glyph{"terminal", "", "Term", "💻"}
	icDot        = glyph{"circle-filled", "\ueabc", "•", ""}
	icGear       = glyph{"gear", "", "⚙", "⚙"}
	icNewFile    = glyph{"new-file", "", "+f", "📄"}
	icNewDir     = glyph{"new-folder", "", "+d", "📁"}
	icRefresh    = glyph{"refresh", "", "⟳", "⟳"}
	icCollapse   = glyph{"collapse-all", "", "-", "⊟"}
	icTree       = glyph{"list-tree", "", "tree", ""}
	icList       = glyph{"list-flat", "", "list", ""}
	icAdd        = glyph{"add", "", "+", ""}
	icRemove     = glyph{"remove", "", "−", ""}
	icDiscard    = glyph{"discard", "", "↶", ""}
	icWorktree   = glyph{"repo-forked", "", "+⎇", ""}
	icSparkle    = glyph{"star-full", "\ueb59", "✦", ""} // a codicon: one cell, where mdi's creation often draws two
	icCheck      = glyph{"check", "", "✓", ""}
	icChevron    = glyph{"chevron-down", "", "∨", ""}
	icTwistyR    = glyph{"chevron-right (twistie)", "\ueab6", "▸", ""} // a folded tree node's, VS Code's twistie
	icTwistyD    = glyph{"chevron-down (twistie)", "\ueab4", "▾", ""}  // an open one's
	icClose      = glyph{"close", "", "✕", ""}
	icMax        = glyph{"screen-full", "\ueb4c", "□", ""}
	icRestore    = glyph{"screen-normal", "\ueb4d", "❐", ""}
	icBranch     = glyph{"git-branch (dev)", "\ue725", "⎇", "⎇"}
	icPublish    = glyph{"cloud-upload", "\ueac3", "☁", ""}
	icSync       = glyph{"sync", "\uea77", "⇅", ""}
	icError      = glyph{"error", "\uea87", "✖", ""}
	icWarning    = glyph{"warning", "\uea6c", "⚠", ""}
	icSplit      = glyph{"split-horizontal", "", "split", ""}
	icSplitAll   = glyph{"split-horizontal (sessions)", "\ueb56", "▥", ""} // Sessions' Split Sessions: one cell without the font
	icInline     = glyph{"diff", "", "inline", ""}
	icUnfold     = glyph{"unfold", "\ueb73", "full", ""}
	icFold       = glyph{"fold", "\ueaf5", "changes", ""}
	icSearch     = glyph{"search", "\uea6d", "Search", "🔍"}
	icFind       = glyph{"search", "\uea6d", "⌕", ""} // icSearch for a header button: one cell without the font
	icCase       = glyph{"case-sensitive", "\ueab1", "Aa", ""}
	icWord       = glyph{"whole-word", "\ueb7e", "ab", ""}
	icRegex      = glyph{"regex", "\ueb38", ".*", ""}
	icEllipsis   = glyph{"ellipsis", "\uea7c", "⋯", ""}
	icClearAll   = glyph{"clear-all", "\ueabf", "✕", ""}
	icOptions    = glyph{"settings", "\ueb52", "☰", ""} // VS Code's view options: sliders, not the gear
	icPreview    = glyph{"open-preview", "\ueb28", "md", ""}
	icSource     = glyph{"go-to-file", "\uea94", "src", ""}
	icPrevRev    = glyph{"arrow-left", "\uea9b", "←", ""}
	icUp         = glyph{"arrow-up", "\ueaa1", "↑", ""}
	icDown       = glyph{"arrow-down", "\uea9a", "↓", ""}
	icNextRev    = glyph{"arrow-right", "\uea9c", "→", ""}
	icHistory    = glyph{"history", "\uea82", "rev", ""}
	icWrap       = glyph{"word-wrap", "\ueb80", "wrap", ""}
	icReplace    = glyph{"replace", "\ueb3d", "↹", ""}
	icPreserve   = glyph{"preserve-case", "\ueb2e", "AB", ""}
	icReplaceAll = glyph{"replace-all", "\ueb3c", "⇄", ""}
	icTag        = glyph{"tag", "\uea66", "#", ""}
	icDetach     = glyph{"debug-disconnect", "\uead0", "◇", ""}
	icMainWt     = glyph{"home", "\ueb06", "⌂", ""}           // a project's own checkout
	icLinkedWt   = glyph{"source-control", "\uea68", "⑂", ""} // a linked worktree of it
	icResume     = glyph{"comment-discussion", "\ueac7", "↺", ""}
	icPin        = glyph{"pin", "\ueb2b", "⊙", ""}     // a session's pin button
	icPinned     = glyph{"pinned", "\ueba0", "⊙", ""}  // a pinned session's
	icProfile    = glyph{"account", "\ueb99", "⇆", ""} // a session's Move to Profile button
	icDatabase   = glyph{"database", "\ueace", "Databases", "💾"}
	icTable      = glyph{"table", "\uebb7", "▦", ""}
	icView       = glyph{"eye", "\uea70", "◫", ""} // a view of a database: rows read, never written
	icCustom     = glyph{"tools", "\ueb6d", "Customizations", "🧰"}
	icUsage      = glyph{"pulse", "\ueb31", "Usage", "📊"}
	allGlyphs    = []glyph{
		icFiles, icGit, icSpaces, icGear, icNewFile, icNewDir, icRefresh, icCollapse, icTree, icList,
		icAdd, icRemove, icDiscard, icWorktree, icSparkle, icCheck, icChevron, icTwistyR, icTwistyD, icClose, icMax, icRestore, icBranch, icPublish, icSync, icError, icWarning, icSplit, icSplitAll, icInline, icUnfold, icFold,
		icSearch, icCase, icWord, icRegex, icEllipsis, icClearAll, icOptions, icPreview, icSource,
		icPrevRev, icNextRev, icUp, icDown, icHistory, icTag, icDetach, icReplace, icPreserve, icReplaceAll, icTerminal, icDot,
		icMainWt, icLinkedWt, icResume, icPin, icPinned, icProfile, icWrap, icGitHub, icPR, icPRDraft, icPRNew, icIssue, icBell, icBellDot, icCheckAll,
		icMerge, icCompare, icComment, icPRClosed, icReopen, icDatabase, icTable, icView, icCustom, icUsage,
	}
)

// The GitHub view's glyphs, VS Code's GitHub Pull Requests icons.
var (
	icGitHub   = glyph{"github", "\uea84", "GitHub", "🐙"}
	icPR       = glyph{"git-pull-request", "\uea64", "PR", ""}
	icPRDraft  = glyph{"git-pull-request-draft", "\uebdb", "PR", ""}
	icPRNew    = glyph{"git-pull-request-create", "\uebbc", "+PR", ""}
	icIssue    = glyph{"issues", "\ueb0c", "#", ""}
	icBell     = glyph{"bell", "\ueaa2", "!", ""}
	icBellDot  = glyph{"bell-dot", "\ueb9a", "!", ""}
	icCheckAll = glyph{"check-all", "\uebb1", "✓", ""}
	// The page's header buttons: their text is their name, which is all a terminal
	// without the font can show.
	icMerge    = glyph{"git-merge", "\ueafe", "Merge", ""}
	icCompare  = glyph{"git-compare", "\ueafd", "Changes", ""}
	icComment  = glyph{"comment", "\uea6b", "Comment", "💬"}
	icPRClosed = glyph{"git-pull-request-closed", "\uebda", "Close", ""}
	icReopen   = glyph{"issue-reopened", "\ueb0b", "Reopen", ""}
)

// viewIcon is a view's tab and rail icon.
func viewIcon(v view) glyph {
	return []glyph{icFiles, icGit, icSpaces, icSearch, icTerminal, icGitHub, icDatabase, icCustom, icUsage}[v]
}

// Doctor lists every UI glyph with its codepoint and the installed font that
// draws it, so one screenshot shows what the terminal renders.
func Doctor(w io.Writer) {
	for _, g := range allGlyphs {
		r, _ := utf8.DecodeRuneInString(g.nerd)
		out, _ := exec.Command("fc-list", fmt.Sprintf(":charset=%x", r), "family").Output()
		font := "no installed font"

		for i, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if l != "" && (i == 0 || strings.Contains(strings.ToLower(l), "nerd")) {
				font = l
			}
		}

		_, _ = fmt.Fprintf(w, "%-16s U+%04X  %s  %-2s  %-6s  %s\n", g.name, r, g.nerd, g.emoji, g.text, font)
	}

	switch fam := terminalFont(); {
	case fam == "":
		_, _ = fmt.Fprintln(w, "\nThis terminal does not report its font (Alacritty does). The icons above need a\nNerd Font set as the terminal font; otherwise run `pando set icons emoji`.")
	case !nerdFamily(fam):
		_, _ = fmt.Fprintf(w, "\nTerminal font %q is not a Nerd Font, so icons show as boxes or random glyphs.\n"+
			"Set a Nerd Font in the terminal config and restart the terminal (a running terminal\n"+
			"may have missed the config change), or run `pando set icons emoji`.\n", fam)

	default:
		_, _ = fmt.Fprintf(w, "\nTerminal font: %s\n", fam)
	}

	p := vscodeDark
	keys := p.colorKeys()
	_, _ = fmt.Fprintln(w, "\n[colors] keys for config.toml, with the vscode-dark values:")

	for _, k := range slices.Sorted(maps.Keys(keys)) {
		v := "(terminal default)"
		if *keys[k] != nil {
			v = hexColor(*keys[k])
		}

		_, _ = fmt.Fprintf(w, "  %-18s %s\n", k, v)
	}
}

// terminalFont is the font the terminal draws with, "" when it cannot tell.
// Only Alacritty answers, with the live config of the calling window.
func terminalFont() string {
	if os.Getenv("ALACRITTY_SOCKET") == "" {
		return ""
	}

	out, err := exec.Command("alacritty", "msg", "get-config").Output()

	var c struct {
		Font struct {
			Normal struct {
				Family string `json:"family"`
			} `json:"normal"`
		} `json:"font"`
	}
	if err != nil || json.Unmarshal(out, &c) != nil {
		return ""
	}

	return c.Font.Normal.Family
}

// nerdFamily reports whether a font family name is a Nerd Font build.
func nerdFamily(family string) bool {
	for _, f := range strings.Fields(strings.ToLower(family)) {
		if f == "nerd" || f == "nf" || f == "nfm" || f == "nfp" {
			return true
		}
	}

	return false
}

type fileKind struct{ glyph, emoji, rgb string }

var fileKinds = map[string]fileKind{
	"dir": {"", "📁", "#90a4ae"}, "dirOpen": {"", "📂", "#90a4ae"}, "rust": {"", "🦀", "#dea584"},
	"python": {"", "🐍", "#3572a5"}, "js": {"", "🟨", "#f1e05a"}, "ts": {"", "🔷", "#3178c6"},
	"react": {"", "🟦", "#61dafb"}, "json": {"", "🧾", "#cbcb41"}, "markdown": {"", "📝", "#519aba"},
	"html": {"", "🌐", "#e34c26"}, "css": {"", "🎨", "#42a5f5"}, "config": {"", "🔧", "#6d8086"},
	"xml": {"", "📰", "#e37933"}, "shell": {"", "🐚", "#4eaa25"}, "powershell": {"\U000f0a0a", "💻", "#5391fe"},
	"c": {"", "🔩", "#f34b7d"}, "csharp": {"\U000f031b", "🟣", "#178600"}, "go": {"", "🐹", "#00add8"},
	"ruby": {"", "💎", "#701516"}, "php": {"", "🐘", "#4f5d95"}, "java": {"", "☕", "#b07219"},
	"kotlin": {"", "🟪", "#a97bff"}, "swift": {"", "🐦", "#f05138"}, "lua": {"", "🌙", "#51a0cf"},
	"sql": {"", "💾", "#f29111"}, "data": {"", "📊", "#33a852"}, "text": {"", "📄", "#9e9e9e"},
	"log": {"", "📋", "#757575"}, "pdf": {"", "📕", "#e53935"}, "image": {"", "📷", "#26a69a"},
	"audio": {"", "🎵", "#ec407a"}, "video": {"", "🎬", "#ff7043"}, "archive": {"", "🧳", "#afb42b"},
	"lock": {"", "🔒", "#ffd54f"}, "binary": {"", "⚡", "#ef5350"}, "font": {"", "🔤", "#b0bec5"},
	"notebook": {"", "📓", "#f57c00"}, "git": {"", "🙈", "#f14e32"}, "docker": {"", "🐳", "#0db7ed"},
	"package": {"", "📦", "#8d6e63"}, "build": {"", "🔨", "#6d8086"}, "readme": {"", "📖", "#42a5f5"},
	"license": {"", "📜", "#ffd54f"}, "env": {"", "🔑", "#ffd54f"}, "file": {"", "📄", "#90a4ae"},
}

var extKinds = func() map[string]string {
	groups := map[string]string{
		"rust": "rs", "python": "py pyi", "js": "js mjs cjs", "ts": "ts", "react": "jsx tsx", "json": "json jsonc",
		"markdown": "md markdown", "html": "html htm", "css": "css scss sass less",
		"config": "toml yaml yml ini cfg conf", "xml": "xml", "shell": "sh bash zsh fish",
		"powershell": "ps1 psm1 psd1 bat cmd", "c": "c h cpp cc cxx hpp hh", "csharp": "cs", "go": "go",
		"ruby": "rb", "php": "php", "java": "java jar", "kotlin": "kt kts", "swift": "swift", "lua": "lua",
		"sql": "sql db sqlite sqlite3", "data": "csv tsv", "text": "txt", "log": "log", "pdf": "pdf",
		"image": "png jpg jpeg gif webp bmp ico svg tiff", "audio": "mp3 wav flac ogg",
		"video": "mp4 mkv avi mov webm", "archive": "zip tar gz tgz bz2 xz 7z rar", "lock": "lock",
		"binary": "exe dll so dylib a o bin wasm", "font": "ttf otf woff woff2", "notebook": "ipynb",
	}
	m := map[string]string{}

	for kind, exts := range groups {
		for _, e := range strings.Fields(exts) {
			m[e] = kind
		}
	}

	return m
}()

func kindOf(name string, dir, open bool) string {
	if dir {
		if open {
			return "dirOpen"
		}

		return "dir"
	}

	l := strings.ToLower(name)
	switch l {
	case "cargo.lock", "package-lock.json", "yarn.lock", "pnpm-lock.yaml", "go.sum":
		return "lock"
	case "cargo.toml", "package.json", "pyproject.toml", "go.mod", "gemfile":
		return "package"
	case "makefile", "justfile", "cmakelists.txt":
		return "build"
	case ".gitignore", ".gitattributes", ".gitmodules":
		return "git"
	case ".env":
		return "env"
	case "copying":
		return "license"
	}

	switch {
	case strings.HasPrefix(l, "dockerfile") || strings.HasPrefix(l, "docker-compose"):
		return "docker"
	case strings.HasPrefix(l, "readme"):
		return "readme"
	case strings.HasPrefix(l, "license"):
		return "license"
	case strings.HasPrefix(l, ".env."):
		return "env"
	}

	if i := strings.LastIndexByte(l, '.'); i >= 0 {
		if k, ok := extKinds[l[i+1:]]; ok {
			return k
		}
	}

	return "file"
}

// iconSeg is a file's tinted Nerd Font icon or its emoji, and a space; empty
// with text icons. Emoji carry their own colors and are two cells wide.
func iconSeg(name string, dir, open bool) seg {
	k := fileKinds[kindOf(name, dir, open)]

	switch {
	case iconsNerd:
		return sg(k.glyph+" ", fg(tint(k.rgb)))
	case iconsEmoji:
		return sg(k.emoji+" ", plain)
	}

	return sg("", plain)
}

// tint darkens bright icon colors on a light background so they stay legible.
func tint(rgb string) color.Color {
	if !pal.light {
		return hex(rgb)
	}

	v, err := strconv.ParseUint(strings.TrimPrefix(rgb, "#"), 16, 32)
	if err != nil {
		return hex(rgb)
	}

	r, g, b := float64(v>>16&0xff), float64(v>>8&0xff), float64(v&0xff)

	const maxLuma = 0.42
	if luma := (0.2126*r + 0.7152*g + 0.0722*b) / 255; luma > maxLuma {
		k := maxLuma / luma
		r, g, b = r*k, g*k, b*k
	}

	return color.RGBA{uint8(r), uint8(g), uint8(b), 255}
}
