package ui

import (
	"cmp"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/xseman/pando/internal/proto"
)

// termLink is a link in a line of terminal output, found the way VS Code's
// terminal finds them: an OSC 8 hyperlink, a URL, or a path with the line and
// column a compiler, a linter or a traceback prints after it.
type termLink struct {
	from, to  int    // the cells it covers, [from, to)
	url       string // a hyperlink's or a URL's target; empty for a path
	path      string // the path as printed
	line, col int    // 1-based; 0 when the text gives none
}

var (
	urlRe      = regexp.MustCompile("(?:https?|file)://[^\\s<>\"'`]+")
	fileLineRe = regexp.MustCompile(`^(file://.*?):([1-9]\d*)(?::(\d+))?$`)             // Node's file:///a.mjs:12:5
	pathRe     = regexp.MustCompile(`(?:[A-Za-z]:[\\/])?[\p{L}\p{M}\p{N}_.~+@%=/\\-]+`) // marks too: macOS names files decomposed
	quotedRe   = regexp.MustCompile(`"([^"\x00-\x1f]+)"`)                               // a path with spaces, as Python quotes it
	// lineRe is the position after a path, or after its closing quote: :12,
	// :12:5, (12), (12,5), (12, 5), ", line 12" or ", line 12, column 5"
	// (Python), #L12 or #L12C5 (GitHub's anchors).
	lineRe = regexp.MustCompile(`^"?(?::(\d+)(?::(\d+))?|\((\d+)(?:, ?(\d+))?\)|", line (\d+)(?:, col(?:umn)? (\d+))?|#L(\d+)(?:C(\d+))?)`)
)

// termLinks are the links on a terminal line as the daemon renders it,
// escape sequences in, ordered by cell: its OSC 8 hyperlinks, then the URLs
// and paths in its text that none of them covers.
func termLinks(line string) []termLink {
	plain := ansi.Strip(line)
	w := strWidth(plain)

	out := slices.DeleteFunc(osc8Links(line), func(l termLink) bool { return l.to > w }) // past a broken escape the two count apart
	for _, l := range textLinks(plain) {
		if !slices.ContainsFunc(out, func(h termLink) bool { return l.from < h.to && h.from < l.to }) {
			out = append(out, l)
		}
	}

	slices.SortFunc(out, func(a, b termLink) int { return a.from - b.from })

	return out
}

// osc8Links are the runs of cells an OSC 8 sequence gives a target, one link
// per run.
func osc8Links(line string) []termLink {
	var (
		out    []termLink
		target string
		x      int
		state  byte
	)

	p := ansi.GetParser()
	defer ansi.PutParser(p)

	for line != "" {
		seq, width, n, next := ansi.DecodeSequence(line, state, p)
		if n == 0 {
			break
		}

		line, state = line[n:], next

		switch {
		case width == 0 && ansi.HasOscPrefix(seq) && p.Command() == 8:
			target = ""
			if parts := strings.SplitN(string(p.Data()), ";", 3); len(parts) == 3 {
				target = parts[2]
			}

		case width > 0 && target != "":
			if k := len(out) - 1; k >= 0 && out[k].url == target && out[k].to == x {
				out[k].to += width
			} else {
				out = append(out, termLink{from: x, to: x + width, url: target})
			}
		}

		x += width
	}

	return out
}

// textLinks are the URLs and paths in plain text s: a run of path
// characters with a letter in it and a dot or a slash, or a line after it
// (Makefile:12). Whether it names a file is for resolveLink to find out, on
// the disk.
func textLinks(s string) []termLink {
	var out []termLink

	// ponytail: a cell is counted by the width of the text before it, so a
	// mark or a format character joining a grapheme across a link's edge
	// (U+06DD before a path) can put that link a cell off.
	// The offsets come in order within each pass (URLs, quoted paths, paths),
	// so the width runs on from the last one, starting over for the next pass:
	// a row as wide as the screen is measured once a pass, not once a link.
	at, width := 0, 0
	cells := func(i int) int {
		if i < at {
			at, width = 0, 0
		}

		width += strWidth(s[at:i])
		at = i

		return width
	}

	urls := urlRe.FindAllStringIndex(s, -1)
	for _, u := range urls {
		target := trimURL(s[u[0]:u[1]])
		l := termLink{from: cells(u[0]), to: cells(u[0] + len(target)), url: target}

		if g := fileLineRe.FindStringSubmatch(target); g != nil { // Node's file:///a.mjs:12:5
			l.url, l.line, l.col = g[1], firstInt(g[2]), firstInt(g[3])
		}

		out = append(out, l)
	}

	// A quoted path with a position after it is one link, spaces and all
	// (VS Code's: File "/a b/x.py", line 3); without one a quoted string is
	// more likely prose, whose paths the runs below find.
	for _, q := range quotedRe.FindAllStringSubmatchIndex(s, -1) {
		line, col, n := position(s[q[3]:])
		if line == 0 || !strings.ContainsAny(s[q[2]:q[3]], `./\`) ||
			slices.ContainsFunc(urls, func(u []int) bool { return q[0] < u[1] && u[0] < q[1] }) {
			continue
		}

		urls = append(urls, []int{q[0], q[3] + n}) // no path run inside it
		out = append(out, termLink{from: cells(q[2]), to: cells(q[3] + n), path: s[q[2]:q[3]], line: line, col: col})
	}

	taken := 0 // the end of the last path's position, which the next run may start inside: a.go:1x/y

	for _, r := range pathRe.FindAllStringIndex(s, -1) {
		if r[0] < taken || slices.ContainsFunc(urls, func(u []int) bool { return r[0] < u[1] && u[0] < r[1] }) {
			continue
		}

		path := strings.TrimRight(s[r[0]:r[1]], ".-") // the end of a sentence
		if !strings.ContainsFunc(path, unicode.IsLetter) {
			continue
		}

		l, end := termLink{from: cells(r[0]), path: path}, r[0]+len(path)
		if line, col, n := position(s[end:]); line > 0 && end == r[1] {
			l.line, l.col = line, col
			end += n
		}

		if l.line == 0 && !strings.ContainsAny(path, `./\`) {
			continue // a word
		}

		l.to, taken = cells(end), end
		out = append(out, l)
	}

	slices.SortFunc(out, func(a, b termLink) int { return a.from - b.from })

	return out
}

// position is the line, column and length of the position lineRe reads at
// the start of s; line 0 when there is none, as lines count from 1.
func position(s string) (line, col, n int) {
	g := lineRe.FindStringSubmatch(s)
	if len(g) == 0 {
		return 0, 0, 0
	}

	if line = firstInt(g[1], g[3], g[5], g[7]); line == 0 {
		return 0, 0, 0
	}

	return line, firstInt(g[2], g[4], g[6], g[8]), len(g[0])
}

// trimURL drops what ends the sentence around a URL: punctuation, and a
// closing parenthesis it did not open.
func trimURL(u string) string {
	for {
		t := strings.TrimRight(u, ".,;:!?'\"")
		if strings.HasSuffix(t, ")") && strings.Count(t, "(") < strings.Count(t, ")") {
			t = t[:len(t)-1]
		}

		if t == u {
			return u
		}

		u = t
	}
}

func firstInt(ss ...string) int {
	for _, s := range ss {
		if n, err := strconv.Atoi(s); err == nil {
			return n
		}
	}

	return 0
}

// linkHover is the terminal link under the pointer, in the logical line
// whose rows start at screen row ry, line n (lineAt), wrapped at cols: what
// a ctrl+click opens, underlined while the pointer stays on screen cell
// (sx, sy) and the line on those rows. The terminal's own first cell is
// screen cell (ox, oy).
type linkHover struct {
	termLink          // from and to count the cells of the rows run together
	n, ry, rows, cols int
	sx, sy            int
	ox, oy            int
	text              string // the logical line as the daemon renders it
	target            string // the file or the URL it opens
	search            bool   // no such file here, but printed with a line: quick open looks for it
}

// has reports screen cell (x, y) on the link.
func (h *linkHover) has(x, y int) bool {
	col := x - h.ox
	cell := (y-h.oy-h.ry)*h.cols + col

	return col >= 0 && col < h.cols && cell >= h.from && cell < h.to
}

// linked is the columns of the link under the pointer on screen row y, or of
// the one its buttons are up for, none the zero value. The link draws
// underlined.
// ponytail: it loses its colors under the pointer, the trade the selection
// and the find hits make (paintSpans).
func (t *term) linked(m *Model, y int) [2]int {
	h := t.link
	if b := m.linkBar; b != nil && b.at == m.spot(t) && m.linkBarShown() {
		h = &b.linkHover
	} else if h == nil || m.mouseX != h.sx || m.mouseY != h.sy {
		return [2]int{}
	}

	if y < h.ry || y >= h.ry+h.rows || t.lineAt(h.ry) != h.n {
		return [2]int{}
	}

	off := (y - h.ry) * h.cols

	a, b := max(h.from-off, 0), h.to-off
	if b <= a {
		return [2]int{}
	}

	return [2]int{a, b}
}

// lineLinks are the links of a logical line, looked for once while the
// pointer moves along it.
type lineLinks struct {
	line  string
	found []termLink
}

// hoverAt is linkAt for the pointer moving along: on the link it is on
// already it asks the disk nothing, which a click then does.
func (t *term) hoverAt(m *Model, id string, x, y int) *linkHover {
	if h := t.link; h != nil && y >= 0 && y < len(t.scr.Lines) {
		ry, rows, line := t.runOn(y)
		if at := x + (y-ry)*t.scr.Cols; h.text == line && h.n == t.lineAt(ry) && at >= h.from && at < h.to {
			still := *h
			still.ry, still.rows, still.cols = ry, rows, t.scr.Cols

			return &still
		}
	}

	return t.linkAt(m, id, x, y)
}

// linkAt is the link at cell x of screen row y, resolved against the
// worktree of session id; nil when there is none there or it leads nowhere.
func (t *term) linkAt(m *Model, id string, x, y int) *linkHover {
	if y < 0 || y >= len(t.scr.Lines) {
		return nil
	}

	ry, rows, line := t.runOn(y)
	x += (y - ry) * t.scr.Cols

	bases := []string{t.scr.Cwd} // the directory of the program in front first, as VS Code's terminal resolves; then the worktree
	if s := m.session(id); s != nil {
		bases = append(bases, s.Workspace)
	}

	host, _ := proto.SplitHost(id)

	if t.links.line != line {
		t.links = lineLinks{line, termLinks(line)}
	}

	for _, l := range t.links.found {
		if x < l.from || x >= l.to {
			continue
		}

		if host != "" && (l.url == "" || strings.HasPrefix(l.url, "file:")) {
			return nil // its files are on host: one at the same path here is another file
		}

		h := &linkHover{termLink: l, n: t.lineAt(ry), ry: ry, rows: rows, cols: t.scr.Cols, text: line}
		if h.target = resolveLink(bases, l); h.target == "" {
			// Not here: worth a search when printed with a line, or as a path
			// with a directory and an extension (rg -l, git status from a subdirectory).
			h.search = l.url == "" && (l.line > 0 && strings.ContainsAny(l.path, `./\`) ||
				strings.ContainsAny(l.path, `/\`) && filepath.Ext(l.path) != "")
			if !h.search {
				return nil
			}
		}

		return h
	}

	return nil
}

// runOn is the logical line screen row y is in: rows as wide as the
// terminal run on into the next, as wrapped text does (VS Code's terminal
// joins them the same way before it looks for links). Its first row, its
// rows, and the rows joined.
func (t *term) runOn(y int) (ry, rows int, line string) {
	// The emulator pads a row it cleared with spaces: one that ends in
	// them did not run on.
	full := func(i int) bool {
		return t.scr.Cols > 0 && strWidth(t.scr.Lines[i]) >= t.scr.Cols && strWidth(strings.TrimRight(ansi.Strip(t.scr.Lines[i]), " ")) >= t.scr.Cols
	}

	ry, last := y, y
	for ry > 0 && full(ry-1) {
		ry--
	}

	for last+1 < len(t.scr.Lines) && full(last) {
		last++
	}

	return ry, last - ry + 1, strings.Join(t.scr.Lines[ry:last+1], "")
}

// resolveLink is the file or URL link l opens: a web URL as it is, a file
// URL's or a path's file when one is there. A relative path is the first of
// bases' that has it, or a diff's a/ or b/ path in one.
// ponytail: the directory of the program in front now, not of the one that
// printed the line (VS Code's shell integration knows that), and none where
// /proc does not say.
func resolveLink(bases []string, l termLink) string {
	path := l.path

	if l.url != "" {
		u, err := url.Parse(l.url)
		if err != nil || u.Scheme != "file" {
			return l.url
		}

		path = u.Path
	}

	try := []string{expandHome(path)}
	if !filepath.IsAbs(try[0]) {
		try = nil

		for _, base := range bases {
			if base == "" {
				continue
			}

			try = append(try, filepath.Join(base, path))

			if rest, ok := strings.CutPrefix(filepath.ToSlash(path), "a/"); ok {
				try = append(try, filepath.Join(base, rest))
			} else if rest, ok := strings.CutPrefix(filepath.ToSlash(path), "b/"); ok {
				try = append(try, filepath.Join(base, rest))
			}
		}
	}

	for _, p := range try {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}

	return ""
}

// followLink is a ctrl+click on h: a URL in the browser, a file in the
// editor at its line and column, beside the session it is in, a path not
// found in quick open.
func (m *Model) followLink(h linkHover) tea.Cmd {
	switch {
	case h.search:
		return m.searchLink(h.termLink)
	case h.url != "" && !strings.HasPrefix(h.url, "file:"):
		return m.openBrowser(h.url)
	}

	open := func() tea.Cmd { return m.openLine(h.target, h.line, h.col) }
	if st, err := os.Stat(h.target); err != nil || st.IsDir() { // no group for a path that does not open
		return open()
	}

	return m.besideFor(h.target, open)
}

// linkAct is what a terminal link offers, an item of its menu and by its
// short name a button over it.
type linkAct struct {
	item

	short string
}

// linkActs are to follow h, a URL also past the browser preset in the
// system's browser, or to copy where it leads, the URL a hyperlink hides
// behind its text most of all.
func linkActs(h linkHover) []linkAct {
	web := h.url != "" && !strings.HasPrefix(h.url, "file:")

	follow := linkAct{item{label: "Open file in editor"}, "Open"}

	switch {
	case h.search:
		follow = linkAct{item{label: "Search workspace"}, "Search"}
	case web:
		follow = linkAct{item{label: "Follow link"}, "Follow"}
	}

	follow.hint = "ctrl+click"
	follow.run = func(m *Model) tea.Cmd { return m.followLink(h) }
	acts := []linkAct{follow}

	label, text := "Copy path", cmp.Or(h.target, h.path)
	if web {
		label, text = "Copy link", h.url
		acts = append(acts, linkAct{item{label: "Open in default browser", run: func(*Model) tea.Cmd { return openURL(h.url) }}, "Default browser"})
	}

	return append(acts, linkAct{item{label: label, run: func(*Model) tea.Cmd { return setClipboard(text, "copied "+text) }}, "Copy"})
}

// linkMenu is a right click on terminal link h.
func (m *Model) linkMenu(h linkHover, x, y int) tea.Cmd {
	var items []item
	for _, a := range linkActs(h) {
		items = append(items, a.item)
	}

	m.modal = newMenu("", x, y, items...)

	return nil
}

// openBrowser opens link in a terminal beside the session, running a
// browser: the browser preset under [agents], else terminal-browser. One
// not installed here, a terminal that draws no images, or a worktree on a
// host opens it in the system's.
func (m *Model) openBrowser(link string) tea.Cmd {
	browser := m.st.Agents["browser"]
	if len(browser) == 0 {
		browser = []string{"terminal-browser", "open"}
	}

	host, _ := proto.SplitHost(m.ws)
	if _, err := exec.LookPath(browser[0]); err != nil || !m.kitty.on || m.ws == "" || host != "" {
		return openURL(link)
	}

	spawn := m.newSession(m.ws, "browser", append(slices.Clip(browser), link))

	return func() tea.Msg {
		msg := spawn()
		if s, ok := msg.(newSessionMsg); ok { // beside the session the link is in
			return besideMsg(s)
		}

		return msg
	}
}

// openLine opens path at a tool's line and column, 1-based, 0 for none: a
// compiler's column counts a tab as one, the editor's cells as tab_size.
func (m *Model) openLine(path string, line, col int) tea.Cmd {
	if line <= 0 {
		return m.openFile(path, false)
	}

	return m.openFileAt(path, line-1, displayCol(fileLine(path, line-1), max(col-1, 0)), 0, false)
}

// openSpec opens FILE[:LINE[:COL]], as pando FILE and pando open take it: a
// file whose own name ends that way opens whole.
func (m *Model) openSpec(spec string) tea.Cmd {
	if _, err := os.Stat(spec); err == nil {
		return m.openFile(spec, false)
	}

	path, line, col := splitLoc(spec)

	return m.openLine(path, line, col)
}

// FileOf is the file a FILE[:LINE[:COL]] argument names, "" when it names
// none: a directory, or no such file.
func FileOf(spec string) string {
	path := spec
	if _, err := os.Stat(spec); err != nil {
		path, _, _ = splitLoc(spec)
	}

	if st, err := os.Stat(path); err == nil && st.Mode().IsRegular() {
		return path
	}

	return ""
}

// locSuffix is a :LINE or :LINE:COL at the end of a path.
var locSuffix = regexp.MustCompile(`:(\d{1,9})(?::(\d{1,9}))?$`)

// splitLoc cuts a :LINE or :LINE:COL suffix off a path, 1-based as
// compilers print them and VS Code's code -g takes them; 0 for what it
// leaves out.
func splitLoc(s string) (path string, line, col int) {
	sm := locSuffix.FindStringSubmatchIndex(s)
	if len(sm) == 0 || sm[0] == 0 {
		return s, 0, 0
	}

	line, _ = strconv.Atoi(s[sm[2]:sm[3]])
	if sm[4] >= 0 {
		col, _ = strconv.Atoi(s[sm[4]:sm[5]])
	}

	return s[:sm[0]], line, col
}

// searchLink looks for a path printed relative to somewhere else: the one
// file of the worktree whose path ends in it opens at its line, as VS Code's
// terminal does; otherwise quick open lists the candidates.
func (m *Model) searchLink(l termLink) tea.Cmd {
	load := m.loadIndex()

	q := filepath.ToSlash(l.path) // what the paths end in: not the ./ and ../ it was printed from
	for strings.HasPrefix(q, "./") || strings.HasPrefix(q, "../") {
		q = q[strings.Index(q, "/")+1:]
	}

	return func() tea.Msg {
		msg, _ := load().(indexMsg)
		msg.query, msg.line, msg.col = q, l.line, l.col

		return msg
	}
}

// openQuery is quick open for a query a link gave: the one file whose path
// ends in it opens at once, else the picker shows the query.
func (m *Model) openQuery(msg indexMsg) tea.Cmd {
	var hits []string

	for _, f := range msg.files {
		if f == msg.query || strings.HasSuffix(f, "/"+msg.query) {
			hits = append(hits, f)
		}
	}

	if len(hits) == 1 {
		path := filepath.Join(msg.ws, hits[0])

		return m.besideFor(path, func() tea.Cmd { return m.openLine(path, msg.line, msg.col) })
	}

	q := msg.query // quick open's own form, which its pick reads back
	if msg.line > 0 {
		q += ":" + strconv.Itoa(msg.line)
	}

	if msg.col > 0 {
		q += ":" + strconv.Itoa(msg.col)
	}

	cmd := m.quickOpen(msg, qoFiles)
	m.modal.input.SetValue(q)
	m.modal.refilter()

	return cmd
}

func openURL(link string) tea.Cmd {
	if link == "" {
		return nil
	}

	if err := openExternal(link); err != nil {
		return flash("open: "+err.Error(), true)
	}

	return nil
}
