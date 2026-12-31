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

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/xseman/pando/internal/font"
)

// palette holds every color the UI draws with. Nothing else defines a color,
// so switching themes can never leave a dark-only color on a light terminal.
// Values follow VS Code's 2026 themes; herdr-sidebar's Material set colors the file icons.
type palette struct {
	light                                                                        bool
	modified, untracked, added, renamed, deleted, conflict, ignored              ink
	selBg, selUnfocusedBg, hoverBg                                               ink
	selFg                                                                        ink // nil keeps each segment's own color
	accent, headerAccent                                                         ink
	buttonBg, buttonFg, buttonHoverBg, mutedButtonBg, mutedButtonFg              ink
	inputBorder, inputBg, sectionBg, badgeBg, badgeFg                            ink
	keycapBg, keycapFg                                                           ink
	textSelBg, matchBg, wordHiBg                                                 ink
	matchFg                                                                      ink // a search match's text over matchBg; nil keeps the text's own
	rangeHiBg, findMatchBg, findHitBg                                            ink // Go to Line's line; find's other and current matches
	lineHiBg                                                                     ink // the cursor's line in a file, VS Code's editor.lineHighlightBackground; nil for none
	diffDelBg, diffDelWordBg, diffAddBg, diffAddWordBg, diffDelMark, diffAddMark ink
	diffModMark                                                                  ink // a line changed, in the gutter and on the scrollbar: yellow, apart from the added green and the text
	// merge conflict blocks in an editor: VS Code's merge.*Background over the editor background
	mergeCurrentHeadBg, mergeCurrentBg, mergeIncomingHeadBg, mergeIncomingBg, mergeCommonHeadBg, mergeCommonBg ink
	ok, warn, errc, attention                                                                                  ink
	blockedBg, limitBg, doneBg                                                                                 ink // session_highlight: error, warning and attention over the sidebar
	blockedSoftBg, limitSoftBg, doneSoftBg                                                                     ink // the other shade of their pulse
	blockedFrontBg, limitFrontBg, doneFrontBg, idleFrontBg                                                     ink // the row of the session on screen, deep enough to stand out among tinted ones
	sliderBg, sliderHoverBg, sliderActiveBg                                                                    ink // VS Code's scrollbarSlider at rest, hovered and held over the editor
	trackBg                                                                                                    ink // the scrollbar's track, a solid column; nil for none
	panelBorder                                                                                                ink // the lines around the panels
	boxBorder                                                                                                  ink // the frame of a box over the screen: a dialog, a menu, a tip
	focusBorder                                                                                                ink // the line around the front tab of the panel with the keyboard
	sashHover                                                                                                  ink // VS Code's sash.hoverBorder: a divider under a resting pointer, a shade off the accent it drags in; also the focused commit message box's frame and a GitHub comment's
	whitespace                                                                                                 ink // VS Code's editorWhitespace.foreground: the · and → in a selection; the inactive indent guides of Files and the editor too, tree.inactiveIndentGuidesStroke's shade
	indentGuide                                                                                                ink // VS Code's tree.indentGuidesStroke: Files' active indent guide, the one around the selection, and the editor's around the cursor
	mdCode, mdCodeBg                                                                                           ink // code in rendered Markdown: inline code's text, glow's salmon, and the background of it and of code blocks
	lineNumber, lineNumberActive                                                                               ink // a file's line numbers and the cursor's, Dark and Light Modern's (subtler than 2026's); nil is the terminal's text color
	highlightFg                                                                                                ink // VS Code's list.highlightForeground: the letters a query matched in a picker, a completion or a hover's label
	descFg                                                                                                     ink // VS Code's descriptionForeground: a picker's dates, details and group labels, where Faint is not drawn by every terminal
}

func hex(s string) ink { return inkOf(lipgloss.Color(s)) }
func ansi16(n int) ink { return inkIndexed | ink(n) } //nolint:gosec // 0 to 255

var (
	// vscodeDark is VS Code's Dark 2026: flat neutral greys, a teal accent,
	// translucent list colors flattened over the editor and sidebar
	// backgrounds.
	vscodeDark = palette{
		modified: hex("#e5ba7d"), untracked: hex("#73c991"), added: hex("#73c991"), renamed: hex("#73c991"),
		deleted: hex("#f48771"), conflict: hex("#f48771"), ignored: hex("#666666"), // sleepers and ignored files recede, as Simple Light's
		selBg: hex("#383a3c"), selUnfocusedBg: hex("#2c2d2e"), hoverBg: hex("#262728"),
		accent: hex("#3994bc"), headerAccent: hex("#48a0c7"),
		buttonBg: hex("#297aa0"), buttonFg: hex("#ffffff"), buttonHoverBg: hex("#3a8db5"),
		mutedButtonBg: hex("#2c2d2e"), mutedButtonFg: hex("#a6a6a6"), // grey: nothing to do, or not the active repository
		inputBorder: hex("#55575a"), inputBg: hex("#242526"), sectionBg: hex("#202122"), badgeBg: hex("#3c3d40"), badgeFg: hex("#cccccc"),
		keycapBg: hex("#313233"), keycapFg: hex("#bfbfbf"),
		textSelBg: hex("#21536a"), matchBg: hex("#1e4352"), wordHiBg: hex("#192d37"),
		rangeHiBg: hex("#242526"), findMatchBg: hex("#1d3d4b"), findHitBg: hex("#255f77"), lineHiBg: hex("#1f2021"),
		diffDelBg: hex("#352021"), diffDelWordBg: hex("#5a3232"), diffAddBg: hex("#1b2d1d"), diffAddWordBg: hex("#274129"),
		diffDelMark: hex("#f28772"), diffAddMark: hex("#72c892"), diffModMark: hex("#e2c08d"),
		mergeCurrentHeadBg: hex("#2f7366"), mergeCurrentBg: hex("#25403b"), mergeIncomingHeadBg: hex("#2f628f"), mergeIncomingBg: hex("#25394b"),
		mergeCommonHeadBg: hex("#383838"), mergeCommonBg: hex("#282828"),
		ok: hex("#7a7a7a"), warn: hex("#d1ab00"), errc: hex("#f48771"), attention: hex("#bb95df"),
		blockedBg: hex("#4f342e"), limitBg: hex("#4a3f1e"), doneBg: hex("#3d3248"),
		blockedSoftBg: hex("#35272a"), limitSoftBg: hex("#332b1a"), doneSoftBg: hex("#2b2733"),
		blockedFrontBg: hex("#7d3f33"), limitFrontBg: hex("#665212"), doneFrontBg: hex("#5f4580"), idleFrontBg: hex("#505357"),
		sliderBg: hex("#57585a"), sliderHoverBg: hex("#676869"), sliderActiveBg: hex("#6e6f70"),
		panelBorder: hex("#45474b"), boxBorder: hex("#6f7072"), focusBorder: hex("#4fb3dc"),
		sashHover: hex("#2c7092"), whitespace: hex("#3e3f40"), indentGuide: hex("#6f7072"), mdCode: hex("#ff7b72"), mdCodeBg: hex("#242526"),
		lineNumber: hex("#6e7681"), lineNumberActive: hex("#cccccc"), descFg: hex("#9d9d9d"), highlightFg: hex("#6cb8dc"),
	}
	// simpleLight is Simple Light (github.com/xseman/simple-light), the
	// author's VS Code and Zed theme on Light Modern: black text, few
	// colors. Ink marks focus, a soft grey the selected row, and color is
	// left to states; idle is grey. Zed's values where its theme names one
	// (the scrollbar), VS Code's for the rest; diffs and the cursor's line
	// keep pando's own.
	simpleLight = palette{
		light: true,
		// Git states as ttt's default-light colors them: modified amber, added green, deleted red.
		modified: hex("#9e6a03"), untracked: hex("#1b7a2a"), added: hex("#1b7a2a"), renamed: hex("#1b7a2a"),
		deleted: hex("#c72a2a"), conflict: hex("#c586c0"), ignored: hex("#a3a3a3"),
		selBg: hex("#e2e2e2"), selUnfocusedBg: hex("#ececec"), hoverBg: hex("#f2f2f2"), selFg: hex("#000000"),
		accent: hex("#1a1a1a"), headerAccent: hex("#1a1a1a"),
		// The solid button with RGB white text; ANSI white is grey on light profiles.
		buttonBg: hex("#1a1a1a"), buttonFg: hex("#ffffff"), buttonHoverBg: hex("#333333"),
		mutedButtonBg: hex("#e5e5e5"), mutedButtonFg: hex("#3b3b3b"),
		inputBorder: hex("#b8b8b8"), inputBg: hex("#ffffff"), sectionBg: hex("#f8f8f8"), badgeBg: hex("#cccccc"), badgeFg: hex("#3b3b3b"),
		keycapBg: hex("#eaeaea"), keycapFg: hex("#3b3b3b"),
		// Matches in yellow, the one selected deeper. The word under the cursor
		// keeps pando's blue: Simple Light's #d6ebff turns cyan in 256 colors.
		textSelBg: hex("#bed6ed"), matchBg: hex("#ffe9a8"), wordHiBg: hex("#d9e9f7"),
		rangeHiBg: hex("#eaeaea"), findMatchBg: hex("#fff4b0"), findHitBg: hex("#ffdd00"), lineHiBg: hex("#f2f2f2"),
		// pando's own diff colors, not Simple Light's.
		diffDelBg: hex("#f3dada"), diffDelWordBg: hex("#e2a8a8"), diffAddBg: hex("#e6ecdb"), diffAddWordBg: hex("#c5d1aa"),
		diffDelMark: hex("#ad0707"), diffAddMark: hex("#587c0c"), diffModMark: hex("#2090d3"), // VS Code light's modified gutter: yellow fades on white
		mergeCurrentHeadBg: hex("#a0e4d7"), mergeCurrentBg: hex("#d9f4ef"), mergeIncomingHeadBg: hex("#a0d3ff"), mergeIncomingBg: hex("#d9edff"),
		mergeCommonHeadBg: hex("#c0c0c0"), mergeCommonBg: hex("#e6e6e6"),
		ok: hex("#8c8c8c"), warn: hex("#925500"), errc: hex("#bc000a"), attention: hex("#862f95"),
		blockedBg: hex("#edd4d4"), limitBg: hex("#f0e2c8"), doneBg: hex("#e2d9e8"),
		blockedSoftBg: hex("#f6e8e8"), limitSoftBg: hex("#f7eedd"), doneSoftBg: hex("#efeaf3"),
		blockedFrontBg: hex("#e79a9a"), limitFrontBg: hex("#e5bf78"), doneFrontBg: hex("#c7a6d6"), idleFrontBg: hex("#c0c0c0"),
		// Zed's slider over no track.
		sliderBg: hex("#c1c1c1"), sliderHoverBg: hex("#929292"), sliderActiveBg: hex("#666666"),
		panelBorder: hex("#c4c4c8"), boxBorder: hex("#a8a8ad"), focusBorder: hex("#1a1a1a"),
		sashHover: hex("#8a8a8a"), whitespace: hex("#d3d3d3"), indentGuide: hex("#c4c4c9"), mdCode: hex("#ab6526"), mdCodeBg: hex("#f8f8f8"),
		lineNumber: hex("#6e7681"), lineNumberActive: hex("#171184"), descFg: hex("#6e6e6e"), highlightFg: hex("#0066bf"),
	}
	// terminalPal inherits the terminal profile's ANSI colors. Diff tints stay
	// RGB: an ANSI background would collide with remapped syntax colors.
	terminalPal = palette{
		modified: ansi16(3), untracked: ansi16(2), added: ansi16(10), renamed: ansi16(2),
		deleted: ansi16(1), conflict: ansi16(9), ignored: ansi16(8), descFg: ansi16(8), highlightFg: ansi16(12),
		selBg: ansi16(8), selUnfocusedBg: ansi16(0), hoverBg: ansi16(0), selFg: ansi16(15),
		accent: ansi16(4), headerAccent: ansi16(12),
		buttonBg: ansi16(4), buttonFg: ansi16(15), buttonHoverBg: ansi16(12),
		mutedButtonBg: ansi16(0), mutedButtonFg: ansi16(7),
		inputBorder: ansi16(8), inputBg: ansi16(0), sectionBg: ansi16(0), badgeBg: ansi16(8), badgeFg: ansi16(15),
		keycapBg: ansi16(8), keycapFg: ansi16(15),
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
		blockedFrontBg: vscodeDark.blockedFrontBg, limitFrontBg: vscodeDark.limitFrontBg, doneFrontBg: vscodeDark.doneFrontBg, idleFrontBg: ansi16(8),
		sliderBg: ansi16(8), sliderHoverBg: ansi16(7), sliderActiveBg: ansi16(7),
		panelBorder: ansi16(8), boxBorder: ansi16(8), focusBorder: ansi16(12),
		sashHover: ansi16(12), whitespace: ansi16(8), indentGuide: ansi16(7), mdCode: ansi16(9), mdCodeBg: ansi16(0),
		lineNumber: ansi16(8),
	}

	// themeNames is the Settings cycle order; "vscode" follows the terminal background.
	themeNames = []string{"vscode", "vscode-dark", "vscode-light", "terminal"}

	pal       = vscodeDark
	iconsNerd bool   // glyphs from a Nerd Font
	lookDark  = true // the theme is dark, which VS Code shades a staged change's gutter mark darker on

	plain  = style{}
	dim    = fg(pal.descFg) // a color, not SGR faint: not every terminal draws faint
	bold   = plain.Bold(true)
	accent = plain.Foreground(pal.headerAccent).Bold(true)
)

// matchStyle is base marking a search match: on match_bg, in match_fg when
// a theme gives one.
func matchStyle(base style) style {
	if base = base.Background(pal.matchBg); pal.matchFg != 0 {
		base = base.Foreground(pal.matchFg)
	}

	return base
}

// colorKeys maps config.toml [colors] keys to the palette fields they override.
func (p *palette) colorKeys() map[string]*ink {
	return map[string]*ink{
		"modified": &p.modified, "untracked": &p.untracked, "added": &p.added, "renamed": &p.renamed,
		"deleted": &p.deleted, "conflict": &p.conflict, "ignored": &p.ignored,
		"sel_bg": &p.selBg, "sel_unfocused_bg": &p.selUnfocusedBg, "hover_bg": &p.hoverBg, "sel_fg": &p.selFg,
		"accent": &p.accent, "header_accent": &p.headerAccent,
		"button_bg": &p.buttonBg, "button_fg": &p.buttonFg, "button_hover_bg": &p.buttonHoverBg,
		"muted_button_bg": &p.mutedButtonBg, "muted_button_fg": &p.mutedButtonFg,
		"input_border": &p.inputBorder, "input_bg": &p.inputBg, "section_bg": &p.sectionBg, "badge_bg": &p.badgeBg, "badge_fg": &p.badgeFg,
		"keycap_bg": &p.keycapBg, "keycap_fg": &p.keycapFg, "text_sel_bg": &p.textSelBg, "match_bg": &p.matchBg, "match_fg": &p.matchFg, "word_hi_bg": &p.wordHiBg,
		"range_hi_bg": &p.rangeHiBg, "find_match_bg": &p.findMatchBg, "find_hit_bg": &p.findHitBg, "line_highlight_bg": &p.lineHiBg,
		"diff_del_bg": &p.diffDelBg, "diff_del_word_bg": &p.diffDelWordBg, "diff_add_bg": &p.diffAddBg,
		"diff_add_word_bg": &p.diffAddWordBg, "diff_del_mark": &p.diffDelMark, "diff_add_mark": &p.diffAddMark, "diff_mod_mark": &p.diffModMark,
		"merge_current_head_bg": &p.mergeCurrentHeadBg, "merge_current_bg": &p.mergeCurrentBg,
		"merge_incoming_head_bg": &p.mergeIncomingHeadBg, "merge_incoming_bg": &p.mergeIncomingBg,
		"merge_common_head_bg": &p.mergeCommonHeadBg, "merge_common_bg": &p.mergeCommonBg,
		"ok": &p.ok, "warn": &p.warn, "error": &p.errc, "attention": &p.attention,
		"blocked_bg": &p.blockedBg, "limit_bg": &p.limitBg, "done_bg": &p.doneBg, "blocked_soft_bg": &p.blockedSoftBg, "limit_soft_bg": &p.limitSoftBg, "done_soft_bg": &p.doneSoftBg,
		"blocked_front_bg": &p.blockedFrontBg, "limit_front_bg": &p.limitFrontBg, "done_front_bg": &p.doneFrontBg, "idle_front_bg": &p.idleFrontBg,
		"scrollbar_slider": &p.sliderBg, "scrollbar_slider_hover": &p.sliderHoverBg, "scrollbar_slider_active": &p.sliderActiveBg, "scrollbar_track": &p.trackBg,
		"panel_border": &p.panelBorder, "box_border": &p.boxBorder, "focus_border": &p.focusBorder, "sash_hover": &p.sashHover, "whitespace": &p.whitespace, "indent_guide": &p.indentGuide,
		"md_code": &p.mdCode, "md_code_bg": &p.mdCodeBg,
		"line_number": &p.lineNumber, "line_number_active": &p.lineNumberActive, "description": &p.descFg, "list_highlight": &p.highlightFg,
	}
}

// parseColor reads "#rrggbb" or an ANSI color number 0-255.
func parseColor(s string) (ink, bool) {
	if _, err := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32); err == nil && len(s) == 7 && s[0] == '#' {
		return hex(s), true
	}

	if n, err := strconv.Atoi(s); err == nil && n >= 0 && n <= 255 {
		return ansi16(n), true
	}

	return 0, false
}

// lookGen counts the looks applied that differ from the one before: what was
// drawn in an older one is drawn again. From 1, as 0 is what was not drawn yet.
var lookGen = 1

// applyLook selects the palette, applies the config's [colors] overrides
// (invalid ones are skipped; pando doctor lists the keys) and the icon set.
func applyLook(theme string, dark bool, icons string, colors map[string]string) {
	was, wasDark, wasNerd := pal, lookDark, iconsNerd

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

	iconsNerd = icons == "nerd"
	accent = plain.Foreground(pal.headerAccent).Bold(true)
	dim = fg(pal.descFg)

	if pal != was || lookDark != wasDark || iconsNerd != wasNerd { // each state event applies it again
		lookGen++
	}
}

func fg(c ink) style { return plain.Foreground(c) }

func statusColor(letter byte) ink {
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

// keycapHot is the raised look of a key, or of a button under the mouse.
func keycapHot() style {
	return plain.Background(pal.keycapBg).Foreground(pal.keycapFg)
}

// toggledOn is the look of a button whose switch is on.
func toggledOn() style {
	return plain.Background(pal.accent).Foreground(pal.buttonFg)
}

// tabGap is the blank cell after every tab in a frame.
const tabGap = 1

// badge is a count in a chip of its own color.
func badge(s string) seg {
	return sgOwn(" "+s+" ", plain.Background(pal.badgeBg).Foreground(pal.badgeFg))
}

// glyph is a Nerd Font icon, named after its VS Code codicon (or its Font
// Awesome / devicon name where herdr-sidebar picks one of those), with the
// text shown without one.
type glyph struct{ name, nerd, text string }

func (g glyph) s() string {
	if iconsNerd {
		return g.nerd
	}

	return g.text
}

var (
	icFiles      = glyph{"folder-open (fa)", "\uf07c", "Files"}
	icGit        = glyph{"source-control", "\uea68", "Git"}
	icShell      = glyph{"terminal", "\uea85", ""} // a shell's tab in the bottom panel
	icRefresh    = glyph{"refresh", "", "⟳"}
	icAdd        = glyph{"add", "", "+"}
	icDiscard    = glyph{"discard", "", "↶"}
	icTwistyR    = glyph{"chevron-right (twistie)", "\ueab6", "▸"} // a folded tree node's, VS Code's twistie
	icTwistyD    = glyph{"chevron-down (twistie)", "\ueab4", "▾"}  // an open one's
	icClose      = glyph{"close", "", "✕"}
	icBranch     = glyph{"source-control", "\uea68", "⎇"}
	icFind       = glyph{"search", "\uea6d", "⌕"} // one cell without the font
	icCase       = glyph{"case-sensitive", "\ueab1", "Aa"}
	icWord       = glyph{"whole-word", "\ueb7e", "ab"}
	icRegex      = glyph{"regex", "\ueb38", ".*"}
	icUp         = glyph{"arrow-up", "\ueaa1", "↑"}
	icDown       = glyph{"arrow-down", "\uea9a", "↓"}
	icReplace    = glyph{"replace", "\ueb3d", "↹"}
	icPreserve   = glyph{"preserve-case", "\ueb2e", "AB"}
	icReplaceAll = glyph{"replace-all", "\ueb3c", "⇄"}
	icTag        = glyph{"tag", "\uea66", "#"}
	icDetach     = glyph{"debug-disconnect", "\uead0", "◇"}
	icMainWt     = glyph{"home", "\ueb06", "⌂"}           // a project's own checkout
	icLinkedWt   = glyph{"source-control", "\uea68", "⑂"} // a linked worktree of it
	icPin        = glyph{"pin", "\ueb2b", "○"}            // the button that pins a project
	icResume     = glyph{"history", "\uea82", "↺"}        // the one that resumes an earlier conversation
	icProfile    = glyph{"account", "\ueb99", "⇆"}        // the one that moves a session to another profile
	icPinned     = glyph{"pinned", "\ueba0", "⊙"}         // a pinned project's
	icFlag       = glyph{"flag-o (fa)", "\uf11d", "◇"}    // the button that flags a session
	icFlagged    = glyph{"flag (fa)", "\uf024", "◆"}      // a flagged session's
	icRemote     = glyph{"remote", "\ueb3a", "@"}         // what runs on a host, before its name, as VS Code's remote indicator
	icUsage      = glyph{"pulse", "\ueb31", "%"}
	icSettings   = glyph{"config (seti)", "\ue615", "="}
	icSideL      = glyph{"layout-sidebar-left", "\uebf3", "◧"}  // brings back the left panel, VS Code's layout controls
	icSideR      = glyph{"layout-sidebar-right", "\uebf4", "◨"} // the right one
	allGlyphs    = []glyph{
		icFiles, icGit, icRefresh,
		icAdd, icDiscard, icTwistyR, icTwistyD, icClose, icBranch,
		icFind, icCase, icWord, icRegex,
		icUp, icDown, icTag, icDetach, icReplace, icPreserve, icReplaceAll,
		icMainWt, icLinkedWt, icPin, icPinned, icResume, icProfile, icFlag, icFlagged, icRemote, icUsage, icSettings, icSideL, icSideR,
	}
)

// Doctor lists every UI glyph with its codepoint and the installed font that
// draws it, so one screenshot shows what the terminal renders.
func Doctor(w io.Writer) {
	for _, g := range allGlyphs {
		r, _ := utf8.DecodeRuneInString(g.nerd)
		out, _ := exec.Command("fc-list", fmt.Sprintf(":charset=%x", r), "family").Output()
		has := "no installed font"

		for i, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if l != "" && (i == 0 || strings.Contains(strings.ToLower(l), "nerd")) {
				has = l
			}
		}

		_, _ = fmt.Fprintf(w, "%-16s U+%04X  %s  %-6s  %s\n", g.name, r, g.nerd, g.text, has)
	}

	switch fam := terminalFont(); {
	case nerdFamily(fam):
		_, _ = fmt.Fprintf(w, "\nTerminal font: %s\n", fam)
	case font.Ready():
		_, _ = fmt.Fprintln(w, "\nA terminal takes the icons from any installed font that has them. If they show as\nboxes, restart it, set a Nerd Font in it, or run `pando set icons ascii`.")
	default:
		_, _ = fmt.Fprintln(w, "\nNo font here has the icons. Set a Nerd Font in the terminal, or run\n`pando set icons ascii`.")
	}

	p := vscodeDark
	keys := p.colorKeys()
	_, _ = fmt.Fprintln(w, "\n[colors] keys for config.toml, with the vscode-dark values:")

	for _, k := range slices.Sorted(maps.Keys(keys)) {
		v := "(terminal default)"
		if *keys[k] != 0 {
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

// terminalMsg is the name of the terminal tmux shows the TUI in.
type terminalMsg string

// askTerminal asks which terminal the TUI shows in, for a glyph the terminal
// draws itself, as no font has it. The answer is a tea.TerminalVersionMsg.
// tmux would say its own name: there it is a terminalMsg, with the name the
// terminal of its client gave.
func askTerminal() tea.Msg {
	if os.Getenv("TMUX") == "" {
		return tea.RequestTerminalVersion()
	}

	name, _ := exec.Command("tmux", "display", "-p", "#{client_termtype}").Output() // no answer, no such glyph

	return terminalMsg(name)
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

type fileKind struct{ glyph, rgb string }

var fileKinds = map[string]fileKind{
	"dir": {"", "#90a4ae"}, "dirOpen": {"", "#90a4ae"}, "rust": {"", "#dea584"},
	"python": {"", "#3572a5"}, "js": {"", "#f1e05a"}, "ts": {"", "#3178c6"},
	"react": {"", "#61dafb"}, "json": {"", "#cbcb41"}, "markdown": {"", "#519aba"},
	"html": {"", "#e34c26"}, "css": {"", "#42a5f5"}, "config": {"", "#6d8086"},
	"xml": {"", "#e37933"}, "shell": {"", "#4eaa25"}, "powershell": {"\U000f0a0a", "#5391fe"},
	"c": {"", "#f34b7d"}, "csharp": {"\U000f031b", "#178600"}, "go": {"", "#00add8"},
	"ruby": {"", "#701516"}, "php": {"", "#4f5d95"}, "java": {"", "#b07219"},
	"kotlin": {"", "#a97bff"}, "swift": {"", "#f05138"}, "lua": {"", "#51a0cf"},
	"sql": {"", "#f29111"}, "data": {"", "#33a852"}, "text": {"", "#9e9e9e"},
	"log": {"", "#757575"}, "pdf": {"", "#e53935"}, "image": {"", "#26a69a"},
	"audio": {"", "#ec407a"}, "video": {"", "#ff7043"}, "archive": {"", "#afb42b"},
	"lock": {"", "#ffd54f"}, "binary": {"", "#ef5350"}, "font": {"", "#b0bec5"},
	"notebook": {"", "#f57c00"}, "git": {"", "#f14e32"}, "docker": {"", "#0db7ed"},
	"package": {"", "#8d6e63"}, "build": {"", "#6d8086"}, "readme": {"", "#42a5f5"},
	"license": {"", "#ffd54f"}, "env": {"", "#ffd54f"}, "file": {"", "#90a4ae"},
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

// iconSeg is a file's tinted icon and a space; empty with text icons.
func iconSeg(name string, dir, open bool) seg {
	if !iconsNerd {
		return sg("", plain)
	}

	k := fileKinds[kindOf(name, dir, open)]

	return sg(k.glyph+" ", fg(tint(k.rgb)))
}

// tint darkens bright icon colors on a light background so they stay legible.
func tint(rgb string) ink {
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

	return inkOf(color.RGBA{uint8(r), uint8(g), uint8(b), 255})
}
