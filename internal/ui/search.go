package ui

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/git"
)

// maxSearchMatches caps one search, like VS Code's search.maxResults.
const maxSearchMatches = 2000

type searchOpts struct {
	query, include, exclude string
	caseSens, word, regex   bool
	hidden                  bool // search dotfiles too (Files' hidden setting)
	limit                   int  // the most matches; 0 for maxSearchMatches
}

// searchLine is one matching line; ranges are byte offsets of its matches.
type searchLine struct {
	line   int // 1-based
	text   string
	ranges [][2]int
}

type searchFile struct {
	path  string // relative to the workspace
	lines []searchLine
	count int // matches, not lines
}

type (
	searchTickMsg int // a pause in typing ended; the search generation it belongs to
	searchMsg     struct {
		gen       int
		files     []searchFile
		truncated bool
		err       error
		partial   bool           // more comes on ch while the search runs
		ch        chan searchMsg // where the search's next batch arrives
	}
)

// srRow is a result row: a directory (file -1), a file header (line -1) or
// one of a file's matching lines.
type srRow struct {
	file, line   int
	dir, label   string
	depth, count int
}

// level is how deep r sits for its indent guides: a line under its file.
func (r srRow) level() int {
	if r.file >= 0 && r.line >= 0 {
		return r.depth + 1
	}

	return r.depth
}

// searchView is VS Code's Search: a query with match case, whole word and
// regex toggles, an optional replace box, files-to-include and files-to-exclude
// globs, and matches grouped by file. It searches while typing.
type searchView struct {
	query, replace, include, exclude textBox
	showReplace, showDetails         bool
	preserveCase                     bool
	tree                             bool
	caseSens, word, regex            bool
	files                            []searchFile
	truncated                        bool
	err                              string
	busy                             bool
	gen                              int
	cancel                           context.CancelFunc
	closed                           map[string]bool
	l                                list
	ws                               string         // workspace the results belong to
	re                               *regexp.Regexp // the last query as a regexp, for replace
}

func (s *searchView) init() {
	s.query, s.replace, s.include = newTextBox(), newTextBox(), newTextBox()
	s.query.Prompt, s.replace.Prompt, s.include.Prompt = "", "", ""
	s.exclude = newTextBox()
	s.exclude.Prompt = ""
	s.query.Placeholder, s.replace.Placeholder = "Search", "Replace"
	s.include.Placeholder, s.exclude.Placeholder = "e.g. *.ts, src/**", "e.g. **/dist"
	s.closed, s.l = map[string]bool{}, list{sel: -1}
}

// boxes are the text inputs in the order tab visits them.
func (s *searchView) boxes() []*textBox {
	out := []*textBox{&s.query}
	if s.showReplace {
		out = append(out, &s.replace)
	}

	if s.showDetails {
		out = append(out, &s.include, &s.exclude)
	}

	return out
}

func (s *searchView) editing() bool {
	return s.query.Focused() || s.replace.Focused() || s.include.Focused() || s.exclude.Focused()
}

func (s *searchView) blur() {
	for _, in := range []*textBox{&s.query, &s.replace, &s.include, &s.exclude} {
		in.Blur()
	}
}

// replacing is the replacement text while the replace box is open.
func (s *searchView) replacing() (string, bool) {
	return s.replace.Value(), s.showReplace && s.replace.Value() != ""
}

// focus puts the caret in the query box.
func (s *searchView) focus() tea.Cmd {
	s.blur()
	s.query.CursorEnd()

	return s.query.Focus()
}

// findInFolder is Explorer's Find in Folder: Search scoped to dir through
// files to include, opened so it shows, with the caret in the query.
// ponytail: a comma in a folder name still splits the include box (globs).
func (m *Model) findInFolder(dir string) tea.Cmd {
	include := ""
	if rel, err := filepath.Rel(m.ws, dir); err == nil && rel != "." {
		include = globQuote(filepath.ToSlash(rel)) + "/**"
	}

	m.sr.include.SetValue(include)
	m.sr.showDetails = true

	return tea.Batch(m.showView(viewSearch), m.sr.focus(), m.sr.restart(m))
}

// globQuote escapes the glob metacharacters in a literal path, so a folder
// such as app/[id] matches itself in rg and git pathspecs alike.
func globQuote(p string) string {
	var b strings.Builder

	for _, r := range p {
		if strings.ContainsRune(`*?[]{}\`, r) {
			b.WriteByte('\\')
		}

		b.WriteRune(r)
	}

	return b.String()
}

// clear drops the results, for another workspace or the clear action.
func (s *searchView) clear() {
	if s.cancel != nil {
		s.cancel()
	}

	s.gen++
	s.files, s.truncated, s.err, s.busy, s.cancel = nil, false, "", false, nil
	s.l = list{sel: -1}
}

// headH is the rows above the results: the query, the replacement when
// open, a rule, the files to include and exclude when open, the summary
// and a rule.
func (s *searchView) headH() int { return 4 + b2i(s.showReplace) + 2*b2i(s.showDetails) }

// ruleY is the row of the rule under the boxes, whose ▾ shows the files to
// include and exclude.
func (s *searchView) ruleY() int { return 1 + b2i(s.showReplace) }

// rows lists the result rows: files with their matching lines, grouped under
// directories in tree mode.
func (s *searchView) rows() []srRow {
	if !s.tree {
		var out []srRow
		for i := range s.files {
			out = append(out, s.fileRows(i, 0)...)
		}

		return out
	}

	byPath := make(map[string]int, len(s.files))

	paths := make([]string, len(s.files))
	for i, f := range s.files {
		byPath[f.path], paths[i] = i, f.path
	}

	var (
		out  []srRow
		walk func(t *ptree, dir string, depth int)
	)

	walk = func(t *ptree, dir string, depth int) {
		for _, name := range t.dirNames() {
			child, label, p := t.dirs[name], name, path.Join(dir, name)
			for len(child.files) == 0 && len(child.dirs) == 1 { // compact single-child chains
				for n, c := range child.dirs {
					label, p, child = label+"/"+n, path.Join(p, n), c
				}
			}

			out = append(out, srRow{file: -1, dir: p, label: label, depth: depth, count: s.dirCount(p)})
			if !s.closed["dir:"+p] {
				walk(child, p, depth+1)
			}
		}

		for _, f := range t.sortedFiles() {
			out = append(out, s.fileRows(byPath[f], depth)...)
		}
	}
	walk(buildTree(paths), "", 0)

	return out
}

// fileRows is one file's header and, unless it is folded, its matching lines.
func (s *searchView) fileRows(i, depth int) []srRow {
	out := []srRow{{file: i, line: -1, depth: depth}}
	if !s.closed[s.files[i].path] {
		for j := range s.files[i].lines {
			out = append(out, srRow{file: i, line: j, depth: depth})
		}
	}

	return out
}

// dirCount is how many matches sit under a directory.
func (s *searchView) dirCount(dir string) int {
	n := 0

	for _, f := range s.files {
		if strings.HasPrefix(f.path, dir+"/") {
			n += f.count
		}
	}

	return n
}

func (s *searchView) toggle(m *Model, key string) tea.Cmd {
	switch key {
	case "alt+c":
		s.caseSens = !s.caseSens
	case "alt+w":
		s.word = !s.word
	case "alt+r":
		s.regex = !s.regex
	case "alt+p":
		s.preserveCase = !s.preserveCase
		return nil
	}

	return s.restart(m)
}

// toggles are an input box's buttons, right-aligned before its edge: match
// case, whole word and regex on the query, preserve case and replace all on
// the replacement.
func (s *searchView) toggles(w int, box *textBox) []rowAction {
	acts := []rowAction{
		{g: icCase, tip: "Match Case  alt+c", run: func(m *Model) tea.Cmd { return s.toggle(m, "alt+c") }},
		{g: icWord, tip: "Match Whole Word  alt+w", run: func(m *Model) tea.Cmd { return s.toggle(m, "alt+w") }},
		{g: icRegex, tip: "Use Regular Expression  alt+r", run: func(m *Model) tea.Cmd { return s.toggle(m, "alt+r") }},
	}
	if box == &s.replace {
		acts = []rowAction{
			{g: icPreserve, tip: "Preserve Case  alt+p", run: func(m *Model) tea.Cmd { return s.toggle(m, "alt+p") }},
			{g: icReplaceAll, tip: "Replace All…", run: func(m *Model) tea.Cmd { return s.confirmReplaceAll(m) }},
		}
	}

	layoutRight(acts, w-1, 1) // a blank ends the row

	return acts
}

// restart schedules a search for the current query after a pause in typing.
func (s *searchView) restart(_ *Model) tea.Cmd {
	s.clear()

	if s.query.Value() == "" {
		return nil
	}

	s.busy = true
	gen := s.gen

	return tea.Tick(250*time.Millisecond, func(time.Time) tea.Msg { return searchTickMsg(gen) })
}

func (s *searchView) onTick(m *Model, gen int) tea.Cmd {
	if gen != s.gen {
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.cancel, s.ws = cancel, m.ws
	o := searchOpts{
		query: s.query.Value(), include: s.include.Value(), exclude: s.exclude.Value(),
		caseSens: s.caseSens, word: s.word, regex: s.regex, hidden: m.st.Settings.Hidden,
	}
	s.re = matcher(o)

	return waitSearch(searchAsync(ctx, m.ws, o, gen))
}

// searchAsync runs o under root in the background. The results so far
// arrive on the channel while rg runs, the latest only: put drops a batch
// nobody took yet for the newer one, the last of all, not partial, included.
func searchAsync(ctx context.Context, root string, o searchOpts, gen int) chan searchMsg {
	ch := make(chan searchMsg, 1)
	put := func(msg searchMsg) {
		select {
		case <-ch:
		default:
		}

		ch <- msg
	}

	go func() {
		//nolint:contextcheck // searchEngine only probes: exec.LookPath takes no context and git.Root has no context form.
		files, truncated, err := runSearch(ctx, root, o, searchEngine(root), func(files []searchFile) {
			put(searchMsg{gen: gen, files: files, partial: true, ch: ch})
		})
		put(searchMsg{gen: gen, files: files, truncated: truncated, err: err, ch: ch})
	}()

	return ch
}

// waitSearch is the search's next batch.
func waitSearch(ch chan searchMsg) tea.Cmd { return func() tea.Msg { return <-ch } }

// onResult shows a batch of results, the selection kept on its line; a
// batch while the search runs waits for the next.
func (s *searchView) onResult(msg searchMsg) tea.Cmd {
	if msg.gen != s.gen {
		return nil
	}

	at, line := "", 0

	if rows := s.rows(); s.l.sel >= 0 && s.l.sel < len(rows) && rows[s.l.sel].file >= 0 {
		f := s.files[rows[s.l.sel].file]
		if at = f.path; rows[s.l.sel].line >= 0 {
			line = f.lines[rows[s.l.sel].line].line
		}
	}

	s.files, s.truncated, s.err = msg.files, msg.truncated, ""
	if msg.err != nil {
		s.err = msg.err.Error()
	}

	s.l.sel = slices.IndexFunc(s.rows(), func(r srRow) bool {
		return r.file >= 0 && s.files[r.file].path == at && (line == 0 && r.line < 0 || r.line >= 0 && s.files[r.file].lines[r.line].line == line)
	})

	if msg.partial {
		return waitSearch(msg.ch)
	}

	if s.cancel != nil {
		s.cancel()
	}

	s.busy, s.cancel = false, nil

	return nil
}

// searchBatch is how often a running search shows what it found so far.
const searchBatch = 100 * time.Millisecond

// searchEngine picks ripgrep, git grep inside a repository, or grep.
func searchEngine(root string) string {
	if _, err := exec.LookPath("rg"); err == nil {
		return "rg"
	}

	if _, err := git.Root(root); err == nil {
		return "git"
	}

	return "grep"
}

// globs splits "src/**, *.go" into patterns.
func globs(include string) []string {
	var out []string

	for _, g := range strings.Split(include, ",") {
		if g = strings.TrimSpace(g); g != "" {
			out = append(out, g)
		}
	}

	return out
}

// grepFlags are the matching options git grep and grep share.
func grepFlags(o searchOpts) []string {
	flags := []string{"-F"}
	if o.regex {
		flags[0] = "-E"
	}

	if !o.caseSens {
		flags = append(flags, "-i")
	}

	if o.word {
		flags = append(flags, "-w")
	}

	return flags
}

// matcher finds match ranges for engines that report only lines.
func matcher(o searchOpts) *regexp.Regexp {
	pat := o.query
	if !o.regex {
		pat = regexp.QuoteMeta(pat)
	}

	if o.word {
		pat = `\b(?:` + pat + `)\b`
	}

	if !o.caseSens {
		pat = "(?i)" + pat
	}

	re, _ := regexp.Compile(pat)

	return re
}

// runSearch finds o.query under root and returns matches by file, sorted by
// path; truncated reports that maxSearchMatches stopped it. partial, when
// not nil, gets the matches so far, sorted the same, at once and then at
// most every searchBatch while the engine runs.
func runSearch(ctx context.Context, root string, o searchOpts, engine string, partial func([]searchFile)) ([]searchFile, bool, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var args []string

	switch engine {
	case "rg":
		args = []string{"rg", "--json", "--no-config", "--no-messages", "--ignore-case", "--max-columns=1000", "--max-columns-preview"}
		if o.caseSens {
			args[4] = "--case-sensitive"
		}

		if o.word {
			args = append(args, "--word-regexp")
		}

		if !o.regex {
			args = append(args, "--fixed-strings")
		}

		if o.hidden {
			args = append(args, "--hidden", "--glob", "!.git")
		}

		for _, g := range globs(o.include) {
			args = append(args, "--glob", g)
		}

		for _, g := range globs(o.exclude) {
			args = append(args, "--glob", "!"+g)
		}

		args = append(args, "--regexp", o.query, ".")

	case "git":
		args = append([]string{"git", "grep", "-z", "-n", "-I", "--untracked", "--no-color"}, grepFlags(o)...)

		args = append(args, "-e", o.query, "--")
		for _, g := range globs(o.include) {
			if !strings.Contains(g, "/") {
				g = "**/" + g
			}

			args = append(args, ":(glob)"+g)
		}

		for _, g := range globs(o.exclude) {
			if !strings.Contains(g, "/") {
				g = "**/" + g
			}

			args = append(args, ":(glob,exclude)"+g)
		}

	default:
		args = append([]string{"grep", "-rnI", "--null", "--exclude-dir=.git"}, grepFlags(o)...)
		for _, g := range globs(o.include) {
			args = append(args, "--include="+path.Base(g))
		}

		for _, g := range globs(o.exclude) {
			args = append(args, "--exclude="+path.Base(g))
		}

		args = append(args, "-e", o.query, ".")
	}

	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = root

	var stderr bytes.Buffer

	cmd.Stderr = &stderr

	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, false, err
	}

	if err := cmd.Start(); err != nil {
		return nil, false, err
	}

	re := matcher(o)
	byPath := map[string]*searchFile{}
	total, truncated := 0, false

	var sent time.Time

	sorted := func() []searchFile {
		files := make([]searchFile, 0, len(byPath))
		for _, f := range byPath {
			files = append(files, *f)
		}

		slices.SortFunc(files, func(a, b searchFile) int { return strings.Compare(a.path, b.path) })

		return files
	}

	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)

	for sc.Scan() {
		p, ln, ok := parseSearchLine(engine, sc.Bytes(), re)
		if !ok {
			continue
		}

		p = strings.TrimPrefix(p, "./")

		f := byPath[p]
		if f == nil {
			f = &searchFile{path: p}
			byPath[p] = f
		}

		n := max(len(ln.ranges), 1)

		f.lines, f.count, total = append(f.lines, ln), f.count+n, total+n
		if total >= cmp.Or(o.limit, maxSearchMatches) {
			truncated = true

			cancel()

			break
		}

		if partial != nil && time.Since(sent) >= searchBatch {
			partial(sorted())

			sent = time.Now()
		}
	}

	err = cmd.Wait()

	var exit *exec.ExitError
	switch {
	case truncated || ctx.Err() != nil:
		err = nil
	case errors.As(err, &exit) && exit.ExitCode() == 1: // no matches
		err = nil
	case err != nil:
		if msg, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n"); msg != "" {
			err = errors.New(msg)
		}
	}

	return sorted(), truncated, err
}

// parseSearchLine reads one output line: rg's JSON, or grep's
// "path\0line[:\0]text" from `git grep -z` and `grep -Z`.
func parseSearchLine(engine string, b []byte, re *regexp.Regexp) (string, searchLine, bool) {
	if engine == "rg" {
		var ev struct {
			Type string `json:"type"`
			Data struct {
				Path struct {
					Text string `json:"text"`
				} `json:"path"`
				Lines struct {
					Text string `json:"text"`
				} `json:"lines"`
				LineNumber int `json:"line_number"`
				Submatches []struct {
					Start int `json:"start"`
					End   int `json:"end"`
				} `json:"submatches"`
			} `json:"data"`
		}
		if json.Unmarshal(b, &ev) != nil || ev.Type != "match" || ev.Data.Path.Text == "" {
			return "", searchLine{}, false
		}

		ln := searchLine{line: ev.Data.LineNumber, text: strings.TrimRight(ev.Data.Lines.Text, "\r\n")}
		for _, sm := range ev.Data.Submatches {
			ln.ranges = append(ln.ranges, [2]int{min(sm.Start, len(ln.text)), min(sm.End, len(ln.text))})
		}

		return ev.Data.Path.Text, ln, true
	}

	p, rest, ok := bytes.Cut(b, []byte{0})
	if !ok {
		return "", searchLine{}, false
	}

	digits := 0
	for digits < len(rest) && rest[digits] >= '0' && rest[digits] <= '9' {
		digits++
	}

	if digits == 0 || digits == len(rest) {
		return "", searchLine{}, false
	}

	n, _ := strconv.Atoi(string(rest[:digits]))

	ln := searchLine{line: n, text: strings.TrimRight(string(rest[digits+1:]), "\r\n")}
	if re != nil {
		for _, r := range re.FindAllStringIndex(ln.text, -1) {
			ln.ranges = append(ln.ranges, [2]int{r[0], r[1]})
		}
	}

	return string(p), ln, true
}

func (s *searchView) lines(m *Model, w, h int) []string {
	out := []string{s.inputRow(m, &s.query, w, "")}
	if s.showReplace {
		out = append(out, s.inputRow(m, &s.replace, w, ""))
	}

	out = append(out, row(w, nil, []seg{sg(" "+strings.Repeat("─", max(w-4, 0)), fg(pal.inputBorder))}, sg(ifElse(s.showDetails, "▾", "◂")+" ", dim)))

	if s.showDetails {
		out = append(out, s.inputRow(m, &s.include, w, "include"), s.inputRow(m, &s.exclude, w, "exclude"))
	}

	out = append(out, s.summary(m, w), row(w, nil, []seg{sg(" "+strings.Repeat("─", max(w-2, 0)), fg(pal.inputBorder))}))

	switch y, x := m.hoverRow(viewSearch), m.mouseCol(viewSearch); {
	case y == 0 && x < 2:
		m.tip = "Toggle Replace  ^h"
	case y == s.ruleY() && x >= w-3:
		m.tip = "Toggle Files to Include  ^i"
	case y == len(out)-2 && x >= w-4:
		m.tip = ifElse(s.tree, "View as List  t", "View as Tree  t")
	}

	rows := s.rows()
	bh := max(h-len(out), 0)
	s.l.clamp(len(rows), bh)
	hover := m.hoverRow(viewSearch) - len(out)
	s.l.bar = m.barState("list:search")
	ag := activeGuide(len(rows), s.l.sel, func(i int) int { return rows[i].level() })

	return append(out, s.l.render(w, bh, len(rows), func(i, rw int) string {
		return s.renderRow(m, rows[i], rw, i == s.l.sel, i-s.l.top == hover, ag.at(i, rows[i].level()))
	})...)
}

// inputRow is a one-row prompt: the query's chevron opening the
// replacement, or a label, then ❱ (the accent while it has the keyboard),
// the text, and the box's toggles.
// lead is what stands before a box's ❱: the chevron that opens and closes
// the replacement, blanks, or a label.
func (s *searchView) lead(in *textBox, label string) string {
	switch {
	case in == &s.query:
		return " " + chevron(s.showReplace)
	case label != "":
		return "   " + label + " "
	}

	return "   "
}

// clickBox gives a box the keyboard and the click at cell x of its row.
func (s *searchView) clickBox(m *Model, in *textBox, label string, x int) tea.Cmd {
	s.blur()

	cmd := in.Focus()
	m.clickBox(in, x-ansi.StringWidth(s.lead(in, label))-2) // past the lead and "❱ "

	return cmd
}

func (s *searchView) inputRow(m *Model, in *textBox, w int, label string) string {
	var acts []rowAction

	tw := 0

	if in == &s.query || in == &s.replace {
		acts = s.toggles(w, in)
		for _, a := range acts {
			tw += a.w
		}

		if a, ok := hit(acts, m.mouseCol(viewSearch)); ok && m.hoverRow(viewSearch) == b2i(in == &s.replace) {
			m.tip = a.tip
		}
	}

	lead := s.lead(in, label)

	prompt := dim
	if in.Focused() {
		prompt = fg(pal.accent)
	}

	field := w - ansi.StringWidth(lead) - 2 - tw - 1
	if field < 1 {
		return blank(w)
	}

	in.SetStyles(boxStyles(textinput.DefaultStyles(m.dark)))
	in.SetWidth(field)

	var b strings.Builder
	b.WriteString(dim.Render(lead) + prompt.Render("❱ ") + fit(realCaret(in.View()), field))

	on := []bool{s.caseSens, s.word, s.regex}
	if in == &s.replace {
		on = []bool{s.preserveCase, false}
	}

	for i, a := range acts {
		st := dim
		if on[i] {
			st = lipgloss.NewStyle().Background(pal.accent).Foreground(pal.buttonFg)
		}

		b.WriteString(" " + st.Render(a.g.s()))
	}

	b.WriteString(" ")

	return b.String()
}

// matches counts every match of the last search.
func (s *searchView) matches() int {
	n := 0
	for _, f := range s.files {
		n += f.count
	}

	return n
}

func (s *searchView) summary(m *Model, w int) string {
	n := s.matches()
	text, st := "", dim

	// count is plural(k, word) with its number rolling as it changes.
	count := func(key string, k int, word string) string {
		return m.fx.text(key, strconv.Itoa(k)) + strings.TrimPrefix(plural(k, word), strconv.Itoa(k))
	}

	switch {
	case s.err != "":
		text, st = s.err, fg(pal.errc)
	case s.busy:
	case s.query.Value() == "":
	case n == 0:
		text = "No results found."
	default:
		text = count("results", n, "result") + " in " + count("files", len(s.files), "file")
		if s.truncated {
			text += " (limit reached)"
		}
	}

	left := []seg{sg("  "+text, st)}
	if s.busy && s.err == "" {
		left = append([]seg{sg("  ", st)}, m.shimmer("Searching…", st, bold)...)
	}

	mode := icTree
	if s.tree {
		mode = icList
	}

	return row(w, nil, left, sg(" "+mode.s()+" ", dim))
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}

	return fmt.Sprintf("%d %ss", n, word)
}

// renderRow draws r behind its indent guides.
func (s *searchView) renderRow(m *Model, r srRow, w int, selected, hovered bool, guides []seg) string {
	bg, base := m.rowColors(viewSearch, selected, hovered)

	lead := append([]seg{sg(" ", plain)}, guides...)

	if r.file < 0 { // a directory in tree mode
		open := !s.closed["dir:"+r.dir]

		return row(w, bg, append(lead, sg(chevron(open), dim), iconSeg(path.Base(r.dir), true, open), sg(r.label, base)),
			sg(" "+strconv.Itoa(r.count)+" ", dim))
	}

	f := s.files[r.file]
	if r.line < 0 {
		name, dir := path.Base(f.path), path.Dir(f.path)
		if dir == "." || s.tree {
			dir = ""
		}

		return row(w, bg, append(lead, sg(chevron(!s.closed[f.path]), dim), iconSeg(name, false, false), sg(name, base.Bold(true)), sg(" "+dir, dim)),
			sg(" "+strconv.Itoa(f.count)+" ", dim))
	}

	ln := f.lines[r.line]
	with, _ := s.replacing()
	num := fmt.Sprintf("%4d ", ln.line) // the line, as the editor counts it

	return row(w, bg, append(append(lead, sg(num, dim)), matchSegs(ln, w-1-2*r.level()-len(num), base, ifElse(bg == nil, dim, base), s.replPreview(ln, with))...))
}

// replPreview is what each match of ln becomes, nil when replace is off.
func (s *searchView) replPreview(ln searchLine, with string) func(a, b int) string {
	if _, ok := s.replacing(); !ok || s.re == nil {
		return nil
	}

	ms := s.re.FindAllStringSubmatchIndex(ln.text, -1)

	return func(a, b int) string {
		for _, mi := range ms {
			if mi[0] == a && mi[1] == b {
				out := replText(ln.text, s.re, with, s.regex, mi)
				if s.preserveCase {
					out = keepCase(ln.text[a:b], out)
				}

				return out
			}
		}

		return with
	}
}

// replText is one match's replacement; $1 expands in regex mode.
func replText(line string, re *regexp.Regexp, with string, regex bool, mi []int) string {
	if !regex {
		return with
	}

	return string(re.ExpandString(nil, with, line, mi))
}

// keepCase copies the match's case onto the replacement, VS Code's AB
// toggle: ALL CAPS stays caps, a leading capital stays capitalised.
func keepCase(match, with string) string {
	switch {
	case match == "" || with == "":
		return with
	case match == strings.ToUpper(match) && match != strings.ToLower(match):
		return strings.ToUpper(with)
	case unicode.IsUpper(rune(match[0])):
		return strings.ToUpper(with[:1]) + with[1:]
	}

	return with
}

// replaceLine rewrites every match in line and reports how many.
func replaceLine(line string, re *regexp.Regexp, with string, regex, preserveCase bool) (string, int) {
	if re == nil {
		return line, 0
	}

	var b strings.Builder

	prev, n := 0, 0

	for _, mi := range re.FindAllStringSubmatchIndex(line, -1) {
		rep := replText(line, re, with, regex, mi)
		if preserveCase {
			rep = keepCase(line[mi[0]:mi[1]], rep)
		}

		b.WriteString(line[prev:mi[0]] + rep)
		prev, n = mi[1], n+1
	}

	return b.String() + line[prev:], n
}

// replaceFile rewrites the matching lines of one file; a file that changed
// since the search is refused instead of guessed at.
func replaceFile(file string, f searchFile, re *regexp.Regexp, with string, regex, preserveCase bool) (int, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return 0, err
	}

	mode := os.FileMode(0o644)
	if st, err := os.Stat(file); err == nil {
		mode = st.Mode().Perm()
	}

	lines, n := strings.Split(string(raw), "\n"), 0
	for _, ln := range f.lines {
		i := ln.line - 1
		if i < 0 || i >= len(lines) || strings.TrimRight(lines[i], "\r") != ln.text {
			return 0, fmt.Errorf("%s changed since the search", filepath.Base(file))
		}

		out, k := replaceLine(lines[i], re, with, regex, preserveCase)
		lines[i], n = out, n+k
	}

	if n == 0 {
		return 0, nil
	}

	return n, os.WriteFile(file, []byte(strings.Join(lines, "\n")), mode)
}

// replaceRows rewrites one line's matches, a whole file's, or every match,
// then searches again. ponytail: no undo, git is the safety net.
func (s *searchView) replaceRows(m *Model, r srRow, all bool) tea.Cmd {
	with, ok := s.replacing()
	if !ok {
		return flash("open the replace box first (^h)", true)
	}

	var todo []searchFile

	switch {
	case all:
		todo = s.files
	case r.file < 0 || r.file >= len(s.files):
		return nil
	case r.line < 0:
		todo = []searchFile{s.files[r.file]}
	default:
		f := s.files[r.file]
		todo = []searchFile{{path: f.path, lines: []searchLine{f.lines[r.line]}}}
	}

	matches, files := 0, 0

	for _, f := range todo {
		n, err := replaceFile(filepath.Join(s.ws, f.path), f, s.re, with, s.regex, s.preserveCase)
		if err != nil {
			return flash(err.Error(), true)
		}

		matches, files = matches+n, files+b2i(n > 0)
	}

	return tea.Batch(flash(fmt.Sprintf("replaced %s in %s", plural(matches, "match"), plural(files, "file")), false), s.restart(m))
}

// matchLead is how many cells before its first match a result line too long
// for its row keeps.
const matchLead = 5

// matchSegs is a result line without its indentation, the matches
// highlighted in base, the text around them in rest. A line longer than w
// cells starts at most matchLead before its first match, less where w is too
// short for both: the match is what the row is for.
func matchSegs(ln searchLine, w int, base, rest lipgloss.Style, repl func(a, b int) string) []seg {
	text := strings.ReplaceAll(ln.text, "\t", " ") // same byte offsets
	start := len(text) - len(strings.TrimLeft(text, " "))

	var segs []seg

	if len(ln.ranges) > 0 && ln.ranges[0][0] > start && strWidth(text[start:]) > w {
		a, b := ln.ranges[0][0], ln.ranges[0][1]
		room := max(min(matchLead, w-1-strWidth(text[a:b])), 0) // a cell for the … the row may end in

		if over := strWidth(text[start:a]) - room; over > 0 {
			if room > 0 {
				segs = append(segs, sg(ansi.TruncateLeft(text[start:a], over+1, "…"), rest))
			}

			start = a
		}
	}

	hl := matchStyle(base)

	at := start
	for _, r := range ln.ranges {
		a, b := max(r[0], at), r[1]
		if b <= a || b > len(text) {
			continue
		}

		if a > at {
			segs = append(segs, sg(text[at:a], rest))
		}

		segs = append(segs, sgOwn(text[a:b], hl.Strikethrough(repl != nil)))
		if repl != nil {
			segs = append(segs, sgOwn(repl(r[0], r[1]), base.Background(pal.diffAddBg)))
		}

		at = b
	}

	return append(segs, sg(text[at:], rest))
}

// items are the Search commands for the command palette.
func (s *searchView) items(_ *Model) []item {
	return []item{
		{label: "Focus Query", hint: showKeys[viewSearch], run: func(m *Model) tea.Cmd { return tea.Batch(m.showView(viewSearch), s.focus()) }},
		{label: "Toggle Match Case", hint: "alt+c", run: func(m *Model) tea.Cmd { return s.toggle(m, "alt+c") }},
		{label: "Toggle Whole Word", hint: "alt+w", run: func(m *Model) tea.Cmd { return s.toggle(m, "alt+w") }},
		{label: "Toggle Regular Expression", hint: "alt+r", run: func(m *Model) tea.Cmd { return s.toggle(m, "alt+r") }},
		{label: "Rerun Search", hint: "^r", run: func(m *Model) tea.Cmd { return s.restart(m) }},
		{label: "Toggle Replace", hint: "^h", run: func(*Model) tea.Cmd { return s.toggleReplace() }},
		{label: "Replace in File", hint: "r", run: func(m *Model) tea.Cmd {
			if rows := s.rows(); s.l.sel >= 0 && s.l.sel < len(rows) {
				return s.replaceRows(m, rows[s.l.sel], false)
			}

			return nil
		}},
		{label: "Replace All…", hint: "R", run: func(m *Model) tea.Cmd { return s.confirmReplaceAll(m) }},
		{label: "Clear Results", hint: "x", run: func(*Model) tea.Cmd { s.query.Reset(); s.clear(); return nil }},
		{label: "Collapse All", hint: "C", run: func(*Model) tea.Cmd { s.collapseAll(); return nil }},
		{label: "Toggle Results as Tree", hint: "t", run: func(*Model) tea.Cmd { s.tree = !s.tree; s.l = list{sel: -1}; return nil }},
		{label: "Toggle Preserve Case", hint: "alt+p", run: func(m *Model) tea.Cmd { return s.toggle(m, "alt+p") }},
		{label: "Toggle Files to Include", hint: "^i", run: func(*Model) tea.Cmd { s.showDetails = !s.showDetails; return nil }},
	}
}

func (s *searchView) collapseAll() {
	for _, r := range s.rows() {
		if r.file < 0 {
			s.closed["dir:"+r.dir] = true
		} else {
			s.closed[s.files[r.file].path] = true
		}
	}
}

// open reveals the selected match in the preview; on a file row it folds.
func (s *searchView) open(m *Model, rows []srRow) tea.Cmd {
	if s.l.sel < 0 || s.l.sel >= len(rows) {
		return nil
	}

	r := rows[s.l.sel]
	if r.file < 0 {
		s.closed["dir:"+r.dir] = !s.closed["dir:"+r.dir]
		return nil
	}

	f := s.files[r.file]
	if r.line < 0 {
		s.closed[f.path] = !s.closed[f.path]
		return nil
	}

	ln := f.lines[r.line]
	col, n := ln.span()

	return m.openFileAt(filepath.Join(s.ws, f.path), ln.line-1, col, n, true)
}

// span is the line's first match as the editor counts columns: where it
// starts and how long it is, 0 and 0 without one.
func (ln searchLine) span() (col, n int) {
	if len(ln.ranges) == 0 {
		return 0, 0
	}

	a, b := ln.ranges[0][0], ln.ranges[0][1]
	// The preview shows tabs as four spaces.
	return utf8.RuneCountInString(expandTabs(ln.text[:a])), utf8.RuneCountInString(expandTabs(ln.text[a:b]))
}

func (s *searchView) inputKey(m *Model, k tea.KeyPressMsg) tea.Cmd {
	switch k.String() {
	case "esc":
		s.blur()
		return nil

	case "enter", "down":
		s.blur()

		if rows := s.rows(); len(rows) > 1 && s.l.sel < 0 {
			s.l.sel = 1 // the first match
		}

		return nil

	case "tab":
		boxes := s.boxes()
		for i, in := range boxes {
			if in.Focused() {
				s.blur()
				return boxes[(i+1)%len(boxes)].Focus()
			}
		}

		return s.focus()

	case "alt+c", "alt+w", "alt+r", "alt+p":
		return s.toggle(m, k.String())
	case "ctrl+h":
		return s.toggleReplace()
	}

	in := &s.query
	switch {
	case s.replace.Focused():
		in = &s.replace
	case s.include.Focused():
		in = &s.include
	}

	before := in.Value()

	cmd := in.Update(k)
	if in.Value() != before && in != &s.replace {
		return tea.Batch(cmd, s.restart(m))
	}

	return cmd
}

// toggleReplace opens or closes the replace box, VS Code's ctrl+h.
func (s *searchView) toggleReplace() tea.Cmd {
	if s.showReplace = !s.showReplace; !s.showReplace {
		s.replace.Blur()
		return nil
	}

	s.query.Blur()
	s.include.Blur()

	return s.replace.Focus()
}

func (s *searchView) confirmReplaceAll(m *Model) tea.Cmd {
	with, ok := s.replacing()
	if !ok {
		return flash("open the replace box first (^h)", true)
	}

	n := s.matches()
	m.modal = newDialog(fmt.Sprintf("Replace %s with %q?", plural(n, "match"), with),
		item{label: "Replace All", run: func(m *Model) tea.Cmd { return s.replaceRows(m, srRow{}, true) }},
		cancelItem())

	return nil
}

func (s *searchView) key(m *Model, k tea.KeyPressMsg) tea.Cmd {
	rows := s.rows()
	h, n := max(m.bodyH(viewSearch)-s.headH(), 1), len(rows)

	var r *srRow
	if s.l.sel >= 0 && s.l.sel < n {
		r = &rows[s.l.sel]
	}

	switch k.String() {
	case "up", "k":
		if s.l.sel <= 0 {
			s.l.sel = -1
			return s.focus()
		}

		s.l.move(-1, n, h)

	case "down", "j":
		s.l.move(1, n, h)
	case "pgup":
		s.l.move(-h, n, h)
	case "pgdown":
		s.l.move(h, n, h)
	case "g", "home":
		s.l.move(-n, n, h)
	case "G", "end":
		s.l.move(n, n, h)
	case "enter", "space", "o": // ⏎ goes into the file, the others show it and stay here
		cmd := s.open(m, rows)
		if k.String() == "enter" && r != nil && r.line >= 0 && m.showsPreview() {
			m.focus = onMain
		}

		return cmd

	case "l", "right":
		if r != nil && r.line < 0 {
			s.closed[s.files[r.file].path] = false
		}

	case "h", "left":
		if r == nil {
			return nil
		}

		if r.line >= 0 { // to the file header
			s.l.sel = slices.IndexFunc(rows, func(x srRow) bool { return x.file == r.file && x.line < 0 })
			s.l.snap(h)

			return nil
		}

		s.closed[s.files[r.file].path] = true

	case "/", "i", "ctrl+f":
		return s.focus()
	case "ctrl+h":
		return s.toggleReplace()
	case "ctrl+i":
		s.showDetails = !s.showDetails
	case "t":
		s.tree = !s.tree
		s.l = list{sel: -1}

	case "alt+p":
		return s.toggle(m, "alt+p")
	case "r":
		if r != nil {
			return s.replaceRows(m, *r, false)
		}

	case "R":
		return s.confirmReplaceAll(m)
	case "alt+c", "alt+w", "alt+r":
		return s.toggle(m, k.String())
	case "ctrl+r":
		return s.restart(m)
	case "x":
		s.query.Reset()
		s.clear()

	case "C":
		s.collapseAll()
	}

	return nil
}

func (s *searchView) mouse(m *Model, msg tea.MouseMsg, x, y int) tea.Cmd {
	mo := msg.Mouse()
	rows := s.rows()
	hh := s.headH()

	h := max(m.bodyH(viewSearch)-hh, 1)
	if _, wheel := msg.(tea.MouseWheelMsg); wheel {
		s.l.wheel(wheelDelta(mo), len(rows), h)
		return nil
	}

	if _, click := msg.(tea.MouseClickMsg); !click || mo.Button != tea.MouseLeft {
		return nil
	}

	w := m.bodyW(viewSearch)

	switch ry := s.ruleY(); {
	case y == 0:
		if x < 2 {
			return s.toggleReplace()
		}

		if a, ok := hit(s.toggles(w, &s.query), x); ok {
			return a.run(m)
		}

		return s.clickBox(m, &s.query, "", x)

	case y == 1 && s.showReplace:
		if a, ok := hit(s.toggles(w, &s.replace), x); ok {
			return a.run(m)
		}

		return s.clickBox(m, &s.replace, "", x)

	case y == ry: // the rule: its ▾ shows the files to include and exclude
		if x >= w-3 {
			s.showDetails = !s.showDetails
			if !s.showDetails {
				s.include.Blur()
				s.exclude.Blur()
			}
		}

		return nil

	case s.showDetails && y == ry+1:
		return s.clickBox(m, &s.include, "include", x)
	case s.showDetails && y == ry+2:
		return s.clickBox(m, &s.exclude, "exclude", x)

	case y == hh-2: // the summary: list or tree
		if x >= w-4 {
			s.tree = !s.tree
			s.l = list{sel: -1}
		}

		return nil

	case y < hh:
		return nil
	}

	i := s.l.at(y-hh, len(rows))
	if i < 0 {
		return nil
	}

	s.l.sel = i

	cmd := s.open(m, rows)
	if m.clicks.double(mo.X, mo.Y) && rows[i].line >= 0 {
		m.pin()
	}

	return cmd
}
