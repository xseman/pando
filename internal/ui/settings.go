package ui

import (
	"cmp"
	"image/color"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/xseman/pando/internal/git"
)

// setting is one row of Settings: its section and group, its label (the
// palette's "Preferences: label" too), the values a dropdown offers (nil
// for a checkbox), its value as shown ("on" or "off" for a checkbox), and
// how a value is set.
type setting struct {
	section, group, label string
	opts                  []string
	get                   func(m *Model) string
	set                   func(m *Model, v string) tea.Cmd
	note                  func(v string) string // what a value stands for, after it; nil or "" nothing
}

// checkbox is a setting that is on or off, written as key.
func checkbox(section, group, label, key string, get func(s *Model) bool, then ...func(m *Model) tea.Cmd) setting {
	return setting{
		section: section, group: group, label: label,
		get: func(m *Model) string { return onOff(get(m)) },
		set: func(m *Model, v string) tea.Cmd {
			cmds := []tea.Cmd{m.setSettings(map[string]any{key: v == "on"})}
			for _, f := range then {
				cmds = append(cmds, f(m))
			}

			return tea.Batch(cmds...)
		},
	}
}

func onOff(b bool) string { return ifElse(b, "on", "off") }

// settingsTable is every setting Settings shows, in order.
func settingsTable() []setting {
	ints := func(ns []int, hint func(int) string) []string {
		out := make([]string, len(ns))
		for i, n := range ns {
			out[i] = hint(n)
		}

		return out
	}
	pick := func(ns []int, hint func(int) string, v string) int {
		return ns[max(slices.Index(ints(ns, hint), v), 0)]
	}
	screen := func(m *Model) tea.Cmd { return m.fetchScreen() }

	return []setting{
		{
			section: "Appearance", group: "Theme", label: "Color theme", opts: themeNames,
			get: func(m *Model) string { return cmp.Or(m.st.Settings.Theme, "vscode") },
			set: func(m *Model, v string) tea.Cmd { return m.setSettings(map[string]any{"color_theme": v}) },
		},
		{
			section: "Appearance", group: "Theme", label: "Icons", opts: iconSets,
			get: func(m *Model) string { return m.st.Settings.Icons },
			set: func(m *Model, v string) tea.Cmd { return m.setSettings(map[string]any{"icons": v}) },
		},
		checkbox("Appearance", "Window", "Panel borders", "panel_borders", func(m *Model) bool { return m.st.Settings.Borders }, screen),
		checkbox("Appearance", "Window", "Tooltips", "tooltips", func(m *Model) bool { return m.st.Settings.Tips }),
		checkbox("Appearance", "Window", "Frame group on hover", "group_hover", func(m *Model) bool { return m.st.Settings.GroupHov }),

		checkbox("Explorer", "Files", "Hidden files", "hidden", func(m *Model) bool { return m.st.Settings.Hidden }),
		checkbox("Explorer", "Files", "Git decorations", "git_deco", func(m *Model) bool { return m.st.Settings.GitDeco }, (*Model).refreshGit),
		{
			section: "Explorer", group: "Files", label: "Sort files by", opts: []string{"name", "type"},
			get: func(m *Model) string { return cmp.Or(m.st.Settings.ExSort, "name") },
			set: func(m *Model, v string) tea.Cmd { return m.setSettings(map[string]any{"explorer_sort": v}) },
		},
		checkbox("Explorer", "Files", "Auto reveal", "auto_reveal", func(m *Model) bool { return m.st.Settings.Reveal }),

		checkbox("Source Control", "Changes", "Git changes as tree", "git_tree", func(m *Model) bool { return m.st.Settings.GitTree }),
		{
			section: "Source Control", group: "Diffs", label: "Diff view", opts: []string{"inline", "split"},
			get: func(m *Model) string { return ifElse(m.st.Settings.DiffView == "split", "split", "inline") },
			set: func(m *Model, v string) tea.Cmd {
				if v == ifElse(m.st.Settings.DiffView == "split", "split", "inline") {
					return nil
				}

				return m.toggleDiffView()
			},
		},
		{
			section: "Source Control", group: "Diffs", label: "Diff whole file", get: func(m *Model) string { return onOff(m.st.Settings.DiffFull) },
			set: func(m *Model, v string) tea.Cmd {
				if (v == "on") == m.st.Settings.DiffFull {
					return nil
				}

				return m.toggleDiffFull()
			},
		},
		{
			section: "Source Control", group: "Commit messages", label: "Message agent", opts: append([]string{"auto"}, git.SuggestAgents...),
			get:  func(m *Model) string { return cmp.Or(m.st.Settings.MsgAgent, "auto") },
			set:  func(m *Model, v string) tea.Cmd { return m.setSettings(map[string]any{"commit_agent": v}) },
			note: agentNote,
		},
		{
			section: "Source Control", group: "Commit messages", label: "Message style", opts: []string{"conventional", "repository", "plain"},
			get: func(m *Model) string { return cmp.Or(m.st.Settings.MsgStyle, "conventional") },
			set: func(m *Model, v string) tea.Cmd { return m.setSettings(map[string]any{"commit_style": v}) },
		},

		checkbox("Editor", "Code", "Format on save", "format_on_save", func(m *Model) bool { return m.st.Settings.FmtSave }),
		checkbox("Editor", "Code", "Diagnostics", "lsp_diagnostics", func(m *Model) bool { return m.st.Settings.Diags }),
		checkbox("Editor", "View", "Breadcrumbs", "breadcrumbs", func(m *Model) bool { return m.st.Settings.Crumbs }),
		{
			section: "Editor", group: "View", label: "Word wrap", get: func(m *Model) string { return onOff(m.st.Settings.Wrap) },
			set: func(m *Model, v string) tea.Cmd {
				if (v == "on") == m.st.Settings.Wrap {
					return nil
				}

				return m.toggleWrap()
			},
		},
		{
			section: "Editor", group: "View", label: "Render whitespace", opts: blankModes,
			get: func(m *Model) string { return cmp.Or(m.st.Settings.Blanks, "none") },
			set: func(m *Model, v string) tea.Cmd { return m.setSettings(map[string]any{"render_whitespace": v}) },
		},
		{
			section: "Editor", group: "View", label: "Markdown width", opts: ints(mdWidths, mdWidthHint),
			get: func(m *Model) string { return mdWidthHint(m.st.Settings.MDWidth) },
			set: func(m *Model, v string) tea.Cmd {
				return m.setSettings(map[string]any{"markdown_width": pick(mdWidths, mdWidthHint, v)})
			},
		},
		{
			section: "Editor", group: "Tabs", label: "Editor limit", opts: ints(edLimits, edLimitHint),
			get: func(m *Model) string { return edLimitHint(m.st.Settings.EdLimit) },
			set: func(m *Model, v string) tea.Cmd {
				return m.setSettings(map[string]any{"editor_limit": pick(edLimits, edLimitHint, v)})
			},
		},

		checkbox("Sessions", "Claude", "Claude in background", "claude_background", func(m *Model) bool { return m.st.Settings.ClaudeBg }),
		{
			section: "Sessions", group: "Sleep", label: "Sleep after", opts: ints(sleepAfters, sleepHint),
			get: func(m *Model) string { return sleepHint(m.st.Settings.Sleep) },
			set: func(m *Model, v string) tea.Cmd {
				return m.setSettings(map[string]any{"sleep_after": pick(sleepAfters, sleepHint, v)})
			},
		},

		{
			section: "Sessions", group: "Machines", label: "Upload limit", opts: ints(uploadLimits, uploadHint),
			get: func(m *Model) string { return uploadHint(m.st.Settings.Upload) },
			set: func(m *Model, v string) tea.Cmd {
				return m.setSettings(map[string]any{"upload_limit": pick(uploadLimits, uploadHint, v)})
			},
		},

		checkbox("Sessions", "Usage", "Plan limits", "usage", func(m *Model) bool { return m.st.Settings.Usage }),
		{
			section: "Sessions", group: "Usage", label: "Switch profile", opts: []string{"off", "notify", "auto"},
			get: func(m *Model) string { return cmp.Or(m.st.Settings.Switch, "off") },
			set: func(m *Model, v string) tea.Cmd { return m.setSettings(map[string]any{"profile_switch": v}) },
		},
		{
			section: "Sessions", group: "Usage", label: "Switch at", opts: ints(switchAts, switchHint),
			get: func(m *Model) string { return switchHint(m.st.Settings.SwitchAt) },
			set: func(m *Model, v string) tea.Cmd {
				return m.setSettings(map[string]any{"profile_switch_at": pick(switchAts, switchHint, v)})
			},
		},
		checkbox("Sessions", "Usage", "Profile initial only", "profile_initial", func(m *Model) bool { return m.st.Settings.Initial }),
		{
			section: "Sessions", group: "Usage", label: "Sort by", opts: []string{"profiles", "use", "room", "recent", "reset"},
			get: func(m *Model) string { return cmp.Or(m.st.Settings.USort, "profiles") },
			set: func(m *Model, v string) tea.Cmd { return m.setSettings(map[string]any{"usage_sort": v}) },
		},
	}
}

// switchAts are the shares of a limit Settings cycles profile_switch_at through.
var switchAts = []int{80, 90, 95, 100}

func switchHint(n int) string { return strconv.Itoa(n) + "%" }

// agentNote is what a Message agent value stands for: the agent "auto"
// picks, or that the one named is not installed.
func agentNote(v string) string {
	switch {
	case v == "auto":
		return cmp.Or(git.SuggestAgent(v), "none")
	case !git.Installed(v):
		return "missing"
	}

	return ""
}

// uploadLimits are the megabytes Settings cycles upload_limit through; 0 none.
var uploadLimits = []int{0, 5, 10, 50, 100}

func uploadHint(n int) string {
	if n <= 0 {
		return "off"
	}

	return strconv.Itoa(n) + " MB"
}

// sleepAfters are the minutes Settings cycles sleep_after through; 0 never.
var sleepAfters = []int{0, 30, 60, 120, 240, 480}

func sleepHint(n int) string {
	if n <= 0 {
		return "off"
	}

	return strconv.Itoa(n) + " min"
}

// next is the value after the setting's current one: on and off flip, a
// dropdown's go round.
func (s setting) next(m *Model) string {
	if s.opts == nil {
		return ifElse(s.get(m) == "on", "off", "on")
	}

	return s.opts[(slices.Index(s.opts, s.get(m))+1)%len(s.opts)]
}

// settingsItems are the settings for the palette and [keys], grouped under
// their sections' headings: running one moves it to its next value.
func settingsItems(m *Model) []item {
	var (
		items   []item
		section string
	)

	for _, s := range settingsTable() {
		if s.section != section {
			if section != "" {
				items = append(items, item{})
			}

			section = s.section
			items = append(items, heading(section))
		}

		items = append(items, item{label: s.label, hint: s.get(m), run: func(m *Model) tea.Cmd { return s.set(m, s.next(m)) }})
	}

	return items
}

// settingsSections are the sections in the order the table has them.
func settingsSections() []string {
	var out []string

	for _, s := range settingsTable() {
		if !slices.Contains(out, s.section) {
			out = append(out, s.section)
		}
	}

	return out
}

// settingsPage is the Settings box, a modal in the middle of the screen as
// the desktop client's: a search and its sections down the left, the
// section's groups on the right, or every setting the search finds under
// its section; each setting a checkbox or a dropdown. A change applies at
// once, through the daemon, and the frame under the box shows it.
type settingsPage struct {
	sec, at, top int // the section, its setting with the keyboard, the first row shown
	hr, hx       int // the row and cell inside the frame under the mouse, hr -1 for none
	drop         *settingsDrop
	q            textBox // the search; focused while it has the keyboard
}

// settingsDrop is a dropdown's values open under its control, sel with the
// keyboard; x and y are where lines last drew its frame, inside the box's.
type settingsDrop struct {
	s    setting
	sel  int
	x, y int
}

// Layout of the box, in cells inside its frame: the sections' column, then
// the rows, a setting's label 2 into them, its control at settingsCtrlX,
// a dropdown's ▼ settingsDropW past it.
const (
	settingsNavW  = 18
	settingsCtrlX = 30
	settingsDropW = 22
	settingsRowsW = settingsCtrlX + settingsDropW + 2
	settingsTopH  = 1 // a blank over the rows
	settingsFindY = 1 // the search's row in the left column
	settingsSecY  = 3 // the first section's, a blank under the search
)

// openSettings shows the Settings box.
func (m *Model) openSettings() tea.Cmd {
	m.modal = &modal{form: newSettingsPage(m), x: -1, mid: true}

	return nil
}

func newSettingsPage(m *Model) *settingsPage {
	sp := &settingsPage{hr: -1, q: newTextBox()}
	sp.q.Prompt, sp.q.Placeholder = "", "Search"
	sp.q.SetStyles(inputStyles(m.dark))

	return sp
}

// query is the search typed, "" for none.
func (sp *settingsPage) query() string { return strings.TrimSpace(sp.q.Value()) }

// openSetting shows the Settings box with the keyboard on the setting
// labelled label.
func (m *Model) openSetting(label string) tea.Cmd {
	table := settingsTable()
	i := slices.IndexFunc(table, func(s setting) bool { return s.label == label })
	sp := newSettingsPage(m)
	sp.sec = slices.Index(settingsSections(), table[i].section)
	k := slices.IndexFunc(sp.rows(), func(r settingsRow) bool { return r.i == i })
	sp.at = slices.Index(sp.settings(), k)
	m.modal = &modal{form: sp, x: -1, mid: true}

	return nil
}

// settingsRow is one row of a section: a group's heading or a setting (i
// into the table), -1 for neither.
type settingsRow struct {
	group string
	i     int
}

// rows are the section's rows: each group's heading, then its settings,
// a blank between groups. Under a search they are what it finds, each
// under its section's heading.
func (sp *settingsPage) rows() []settingsRow {
	q := sp.query()
	if q == "" {
		return sectionRows(sp.sec)
	}

	var (
		out     []settingsRow
		section string
	)

	for i, s := range settingsTable() {
		if !hits(q, s.label) {
			continue
		}

		if s.section != section {
			if section != "" {
				out = append(out, settingsRow{i: -1})
			}

			section = s.section
			out = append(out, settingsRow{group: section, i: -1})
		}

		out = append(out, settingsRow{i: i})
	}

	return out
}

func sectionRows(sec int) []settingsRow {
	var out []settingsRow

	section, group := settingsSections()[sec], ""
	for i, s := range settingsTable() {
		if s.section != section {
			continue
		}

		if s.group != group {
			if group != "" {
				out = append(out, settingsRow{i: -1})
			}

			group = s.group
			out = append(out, settingsRow{group: group, i: -1})
		}

		out = append(out, settingsRow{i: i})
	}

	return out
}

// settings are the rows that are settings, as indexes into rows.
func (sp *settingsPage) settings() []int {
	var out []int

	for k, r := range sp.rows() {
		if r.i >= 0 {
			out = append(out, k)
		}
	}

	return out
}

// size is as tall as the longest section, so the box keeps its height
// from section to section.
func (sp *settingsPage) size() (w, h, placed int) {
	n := 0
	for i := range settingsSections() {
		n = max(n, len(sectionRows(i)))
	}

	h = n + settingsTopH + 3 // a blank under the rows, the frame

	return settingsNavW + settingsRowsW + 2, h, h
}

func (sp *settingsPage) lines(m *Model, w, h int) []string {
	iw, ih := w-2, max(h-2, 1)
	rows, sel := sp.rows(), sp.settings()

	at := -1
	if sp.at < len(sel) {
		at = sel[sp.at]
	}

	bh := max(ih-settingsTopH-1, 1)
	if at >= 0 { // the row with the keyboard stays in view
		sp.top = max(min(sp.top, at), at-bh+1)
	}

	sp.top = max(min(sp.top, len(rows)-bh), 0)
	table, rw, q := settingsTable(), max(iw-settingsNavW, 0), sp.query()
	inner := make([]string, ih)

	for r := range ih {
		nav := blank(settingsNavW)

		if r == settingsFindY {
			nav = " " + sp.field(settingsNavW-2) + " "
		}

		if i := r - settingsSecY; i >= 0 && i < len(settingsSections()) {
			var bg color.Color

			st := plain

			switch {
			case i == sp.sec && q == "": // a search shows no section
				bg, st = pal.selBg, bold
				if pal.selFg != nil {
					st = st.Foreground(pal.selFg)
				}

			case r == sp.hr && sp.hx < settingsNavW:
				bg = pal.hoverBg
			}

			nav = " " + row(settingsNavW-2, bg, []seg{sg(" "+ansi.Truncate(settingsSections()[i], settingsNavW-4, "…"), st)}) + " "
		}

		body := blank(rw)

		switch k := sp.top + r - settingsTopH; {
		case r < settingsTopH || r >= settingsTopH+bh:
		case k < len(rows):
			body = sp.row(m, table, rows[k], q, k == at, r == sp.hr && sp.hx >= settingsNavW, rw)
		case k == 0:
			body = row(rw, nil, []seg{sg("No settings found", dim)})
		}

		inner[r] = nav + body
	}

	if sp.drop != nil {
		sp.drawDrop(m, inner, iw, at-sp.top+settingsTopH)
	}

	side := dim.Render("│")
	title := ansi.Truncate(" Settings ", iw, "… ")
	out := []string{dim.Render("╭") + bold.Render(title) + dim.Render(strings.Repeat("─", max(iw-ansi.StringWidth(title), 0))+"╮")}

	for _, l := range inner {
		out = append(out, side+l+side)
	}

	edge := strings.Repeat("─", iw)
	if iw > 6 { // the keys in the bottom edge, as a picker's
		hint := ansi.Truncate(fitHints(sp.hints(), iw-4), iw-4, "…")
		edge = "─ " + hint + " " + strings.Repeat("─", iw-3-ansi.StringWidth(hint))
	}

	return append(out, dim.Render("╰"+edge+"╯"))
}

// field is the search w cells wide: its caret while it has the keyboard,
// else "/" at its right end while empty, the key that goes to it.
func (sp *settingsPage) field(w int) string {
	icon := sg(" "+icFind.s()+" ", fg(pal.descFg))

	if sp.q.Focused() {
		sp.q.SetWidth(max(w-5, 1)) // a cell for the caret past the text

		return row(w, pal.inputBg, []seg{icon, sgOwn(realCaret(sp.q.View()), plain)})
	}

	if v := sp.q.Value(); v != "" {
		return row(w, pal.inputBg, []seg{icon, sg(v, plain)})
	}

	return row(w, pal.inputBg, []seg{icon, sg("Search", fg(pal.descFg))}, sg("/ ", fg(pal.descFg)))
}

// row draws row r of the section w cells wide, the words of q lit in its
// label: lit has the keyboard, hot the mouse.
func (sp *settingsPage) row(m *Model, table []setting, r settingsRow, q string, lit, hot bool, w int) string {
	switch {
	case r.i < 0 && r.group == "":
		return blank(w)
	case r.i < 0:
		return row(w, nil, []seg{sg(r.group+" ", dim), sg(strings.Repeat("─", max(min(settingsRowsW, w)-ansi.StringWidth(r.group)-3, 0)), fg(pal.inputBorder))})
	}

	var bg color.Color

	switch {
	case lit:
		bg = pal.selBg
	case hot:
		bg = pal.hoverBg
	}

	s := table[r.i]
	label := ansi.Truncate(s.label, settingsCtrlX-3, "…")
	segs := appendRuns([]seg{sg("  ", plain)}, label, wordRuns(q, label), plain)
	segs = append(segs, sg(blank(max(settingsCtrlX-2-ansi.StringWidth(label), 1)), plain))

	if s.opts == nil {
		segs = append(segs, sg("[", dim), sg(ifElse(s.get(m) == "on", "x", " "), plain), sg("]", dim))
	} else {
		v := s.get(m)
		if s.note != nil && s.note(v) != "" {
			v += " · " + s.note(v)
		}

		v = ansi.Truncate(v, settingsDropW-4, "…")
		segs = append(segs, sg("❱ ", dim), sg(v, plain), sg(blank(max(settingsDropW-2-ansi.StringWidth(v), 1)), plain), sg("▼", dim))
	}

	return row(w, bg, segs)
}

// drawDrop lays the open dropdown over the rows under its control, at
// inner row y, or over it where the box has no room below.
func (sp *settingsPage) drawDrop(m *Model, inner []string, iw, y int) {
	d := sp.drop
	dw := settingsDropW + 2
	x := min(settingsNavW+settingsCtrlX-1, max(iw-dw, 0))

	h := len(d.s.opts) + 2

	d.y = y + 1
	if d.y+h > len(inner) {
		d.y = max(y-h, 0)
	}

	d.x = x
	cur := d.s.get(m)
	lines := []string{dim.Render("┌" + strings.Repeat("─", dw-2) + "┐")}

	for i, v := range d.s.opts {
		var bg color.Color
		if i == d.sel {
			bg = pal.selBg
		}

		segs := []seg{sg(" "+v, plain)}
		if d.s.note != nil && d.s.note(v) != "" {
			segs = append(segs, sg(" "+d.s.note(v), dim))
		}

		lines = append(lines, dim.Render("│")+row(dw-2, bg, segs, sg(ifElse(v == cur, "✓ ", "  "), plain))+dim.Render("│"))
	}

	lines = append(lines, dim.Render("└"+strings.Repeat("─", dw-2)+"┘"))

	for i, l := range lines {
		if r := d.y + i; r < len(inner) {
			inner[r] = cutHead(inner[r], x) + "\x1b[m" + l + "\x1b[m" + cutTail(inner[r], x+dw)
		}
	}
}

// selected is the setting with the keyboard, false for none.
func (sp *settingsPage) selected() (setting, bool) {
	sel := sp.settings()
	if sp.at < 0 || sp.at >= len(sel) {
		return setting{}, false
	}

	return settingsTable()[sp.rows()[sel[sp.at]].i], true
}

// act is ⏎ or a click on a setting's control: a checkbox flips, a dropdown
// opens its values under the control, on the one it has, as VS Code's select.
func (sp *settingsPage) act(m *Model, s setting) tea.Cmd {
	if s.opts == nil {
		return s.set(m, s.next(m))
	}

	sp.drop = &settingsDrop{s: s, sel: max(slices.Index(s.opts, s.get(m)), 0)}

	return nil
}

// section shows section i from its first setting.
func (sp *settingsPage) section(i int) {
	n := len(settingsSections())
	sp.sec, sp.at, sp.top, sp.drop = (i+n)%n, 0, 0, nil
	sp.q.SetValue("")
	sp.q.Blur()
}

// find is a key while the search has the keyboard: ↑ ↓ ⏎ go to what it
// found, tab and esc leave it (esc emptied), the rest edit it.
func (sp *settingsPage) find(m *Model, k tea.KeyPressMsg) tea.Cmd {
	switch k.String() {
	case "up", "down":
		n := len(sp.settings())
		sp.at = max(min(sp.at+ifElse(k.String() == "up", -1, 1), n-1), 0)

	case "enter":
		if s, ok := sp.selected(); ok {
			return sp.act(m, s)
		}

	case "tab", "shift+tab":
		sp.q.Blur()
	case "esc":
		sp.q.SetValue("")
		sp.q.Blur()

	case "ctrl+,":
		m.modal = nil
	default:
		before := sp.q.Value()

		cmd := sp.q.Update(k)
		if sp.q.Value() != before {
			sp.at, sp.top = 0, 0
		}

		return cmd
	}

	return nil
}

func (sp *settingsPage) key(m *Model, k tea.KeyPressMsg) tea.Cmd {
	if d := sp.drop; d != nil {
		switch k.String() {
		case "up", "k":
			d.sel = max(d.sel-1, 0)
		case "down", "j":
			d.sel = min(d.sel+1, len(d.s.opts)-1)
		case "enter", "space":
			sp.drop = nil
			return d.s.set(m, d.s.opts[d.sel])

		case "esc", "q", "ctrl+c":
			sp.drop = nil
		}

		return nil
	}

	if sp.q.Focused() {
		return sp.find(m, k)
	}

	n := len(sp.settings())

	switch k.String() {
	case "/":
		return sp.q.Focus()
	case "up", "k":
		sp.at = max(sp.at-1, 0)
	case "down", "j":
		sp.at = min(sp.at+1, n-1)
	case "home", "g":
		sp.at = 0
	case "end", "G":
		sp.at = n - 1
	case "tab", "]":
		sp.section(sp.sec + 1)
	case "shift+tab", "[":
		sp.section(sp.sec - 1)
	case "enter", "space":
		if s, ok := sp.selected(); ok {
			return sp.act(m, s)
		}

	case "left", "right", "h", "l":
		s, ok := sp.selected()
		if !ok {
			return nil
		}

		if s.opts == nil {
			return s.set(m, s.next(m))
		}

		i := slices.Index(s.opts, s.get(m)) + ifElse(k.String() == "left" || k.String() == "h", -1, 1)

		return s.set(m, s.opts[(i+len(s.opts))%len(s.opts)])

	case "esc", "q", "ctrl+c", "ctrl+,":
		if k.String() == "esc" && sp.q.Value() != "" { // what was found goes first
			sp.section(sp.sec)
			return nil
		}

		m.modal = nil
	}

	return nil
}

// click takes row r and cell cx inside the frame: a section, a setting (its
// control acts), a dropdown's value; a click off an open dropdown closes it.
func (sp *settingsPage) click(m *Model, r, cx int) tea.Cmd {
	if d := sp.drop; d != nil {
		sp.drop = nil

		if i := r - d.y - 1; cx > d.x && cx < d.x+settingsDropW+1 && i >= 0 && i < len(d.s.opts) {
			return d.s.set(m, d.s.opts[i])
		}

		return nil
	}

	if cx < settingsNavW {
		if r == settingsFindY {
			return sp.q.Focus()
		}

		if i := r - settingsSecY; i >= 0 && i < len(settingsSections()) {
			sp.section(i)
		}

		return nil
	}

	at := slices.Index(sp.settings(), sp.top+r-settingsTopH)
	if r < settingsTopH || at < 0 {
		return nil
	}

	sp.at = at
	if s, _ := sp.selected(); cx-settingsNavW >= settingsCtrlX && cx-settingsNavW < settingsCtrlX+ifElse(s.opts == nil, 3, settingsDropW) {
		return sp.act(m, s)
	}

	return nil
}

// hover is the row and cell under the mouse, r -1 off the box.
func (sp *settingsPage) hover(r, cx int) { sp.hr, sp.hx = r, cx }

// wheel moves the keyboard, a dropdown's while one is open.
func (sp *settingsPage) wheel(_, d int) {
	if dr := sp.drop; dr != nil {
		dr.sel = max(min(dr.sel+d, len(dr.s.opts)-1), 0)
		return
	}

	sp.at = max(min(sp.at+d, len(sp.settings())-1), 0)
}

// paste goes into the search while it has the keyboard.
func (sp *settingsPage) paste(msg tea.PasteMsg) tea.Cmd {
	if !sp.q.Focused() {
		return nil
	}

	sp.at, sp.top = 0, 0

	return sp.q.Update(msg)
}

// hints are the box's keys: a dropdown's while one is open, the search's
// while it has the keyboard.
func (sp *settingsPage) hints() string {
	switch {
	case sp.drop != nil:
		return "↑↓ move  ⏎ set  esc back"
	case sp.q.Focused():
		return "↑↓ move  ⏎ set  tab settings  esc clear"
	}

	return "↑↓ move  ⏎ space set  ←→ change  tab section  / search  esc close"
}
