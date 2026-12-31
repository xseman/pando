package ui

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/git"
)

// maxSearchMatches caps one search, like VS Code's search.maxResults.
const maxSearchMatches = 2000

// maxSearchOut is the longest line of an engine's output that is read. A
// minified file is one line, and ripgrep's JSON tells of every match in it.
const maxSearchOut = 4 << 20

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

// srRow is a result row: one of a file's matching lines, or with line -1 the
// file's header or a directory (file -1).
type srRow struct {
	file, line   int
	dir, label   string
	depth, count int
}

// searchView is VS Code's Search: a query with match case, whole word and
// regex toggles, files-to-include and files-to-exclude globs, and matches
// grouped by file. It searches while typing.
type searchView struct {
	query, include, exclude textBox
	showDetails             bool
	tree                    bool
	caseSens, word, regex   bool
	files                   []searchFile
	truncated               bool
	err                     string
	busy                    bool
	gen                     int
	cancel                  context.CancelFunc
	closed                  map[string]bool // changed through fold
	laid                    laidHits
	drawn                   memo[srKey, string] // the rows drawn in this frame and the last
	head                    memo[srHead, string]
	styled                  int // the lookGen the boxes have their styles from
	l                       list
	ws                      string // workspace the results belong to
}

// laidHits are the rows last laid out and what they were made from: the files,
// which a batch of results replaces whole, and whether they were a tree.
type laidHits struct {
	files []searchFile
	tree  bool
	rows  []srRow
	up    outline
	count int  // the matches in all files
	done  bool // what is folded is as it was, too
}

// of reports that l is made from files, as a tree or not.
func (l *laidHits) of(files []searchFile, tree bool) bool {
	return l.done && l.tree == tree && sameSlice(l.files, files)
}

func (s *searchView) init() {
	s.query, s.include = newTextBox(), newTextBox()
	s.query.Prompt, s.include.Prompt = "", ""
	s.exclude = newTextBox()
	s.exclude.Prompt = ""
	s.query.Placeholder = "Search"
	s.include.Placeholder, s.exclude.Placeholder = "e.g. *.ts, src/**", "e.g. **/dist"
	s.closed, s.l = map[string]bool{}, list{sel: -1}
}

// boxes are the text inputs in the order tab visits them.
func (s *searchView) boxes() []*textBox {
	out := []*textBox{&s.query}
	if s.showDetails {
		out = append(out, &s.include, &s.exclude)
	}

	return out
}

func (s *searchView) editing() bool {
	return s.query.Focused() || s.include.Focused() || s.exclude.Focused()
}

func (s *searchView) blur() {
	for _, in := range []*textBox{&s.query, &s.include, &s.exclude} {
		in.Blur()
	}
}

// toggleDetails shows or hides the files to include and exclude; the caret in
// one that goes moves to the query.
func (s *searchView) toggleDetails() tea.Cmd {
	s.showDetails = !s.showDetails
	if !s.showDetails && (s.include.Focused() || s.exclude.Focused()) {
		return s.focus()
	}

	return nil
}

// focus puts the caret in the query box.
func (s *searchView) focus() tea.Cmd {
	s.blur()
	s.query.CursorEnd()

	return s.query.Focus()
}

// findInFolder is Files' Find in Folder: Search scoped to dir through
// files to include, opened so it shows, with the caret in the query.
// ponytail: a comma in a folder name still splits the include box (globs).
func (m *Model) findInFolder(dir string) tea.Cmd {
	include := ""
	if rel, err := filepath.Rel(m.ws, dir); err == nil && rel != "." {
		include = globQuote(filepath.ToSlash(rel)) + "/**"
	}

	m.sr.include.SetValue(include)
	m.sr.showDetails = true

	return tea.Batch(m.visitView(viewSearch), m.sr.focus(), m.sr.restart(m))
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

// headH is the rows above the results: the query, the rule under it, the files
// to include and exclude when open, the summary and its rule.
func (s *searchView) headH() int { return 4 + 2*b2i(s.showDetails) }

// rows lists the result rows: files with their matching lines,
// or grouped under directories in tree mode. They are laid out once for the
// files and what is folded.
func (s *searchView) rows() []srRow {
	if s.laid.of(s.files, s.tree) {
		return s.laid.rows
	}

	l := laidHits{files: s.files, tree: s.tree, rows: s.laid.rows[:0], done: true}

	if s.tree {
		s.layTree(&l)
	} else {
		for i := range s.files {
			s.layFile(&l, i, 0)
		}
	}

	for i := range s.files {
		l.count += s.files[i].count
	}

	l.up = outlineOf(s.laid.up, len(l.rows), func(i int) int { return l.rows[i].depth })
	s.laid = l

	return l.rows
}

// layTree lays the files out under their directories.
func (s *searchView) layTree(l *laidHits) {
	var (
		count func(t *ptree) int
		walk  func(t *ptree, depth int)
	)

	count = func(t *ptree) int { // the matches under a directory
		n := 0
		for _, i := range t.files {
			n += s.files[i].count
		}

		for _, d := range t.dirs {
			n += count(d)
		}

		return n
	}

	walk = func(t *ptree, depth int) {
		for _, d := range t.dirs {
			child := d.compact()
			l.rows = append(l.rows, srRow{file: -1, line: -1, dir: child.path, label: t.name(child.path), depth: depth, count: count(child)})

			if !s.closed["dir:"+child.path] {
				walk(child, depth+1)
			}
		}

		for _, i := range t.files {
			s.layFile(l, i, depth)
		}
	}
	walk(buildTree(len(s.files), func(i int) string { return s.files[i].path }), 0)
}

// layFile lays out one file's header and, unless it is folded, its matching
// lines.
func (s *searchView) layFile(l *laidHits, i, depth int) {
	l.rows = append(l.rows, srRow{file: i, line: -1, depth: depth})
	if s.closed[s.files[i].path] {
		return
	}

	for j := range s.files[i].lines {
		l.rows = append(l.rows, srRow{file: i, line: j, depth: depth + b2i(l.tree)}) // the tree's guide runs under its file
	}
}

// fold folds the file or folder foldKey names, or unfolds it.
func (s *searchView) fold(key string, shut bool) {
	s.closed[key] = shut
	s.laid.done = false
}

func (s *searchView) toggle(m *Model, key string) tea.Cmd {
	switch key {
	case "alt+c":
		s.caseSens = !s.caseSens
	case "alt+w":
		s.word = !s.word
	case "alt+r":
		s.regex = !s.regex
	}

	return s.restart(m)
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

	if s.l.sel >= 0 {
		if rows := s.rows(); s.l.sel < len(rows) && rows[s.l.sel].file >= 0 {
			f := s.files[rows[s.l.sel].file]
			if at = f.path; rows[s.l.sel].line >= 0 {
				line = f.lines[rows[s.l.sel].line].line
			}
		}
	}

	s.files, s.truncated, s.err = msg.files, msg.truncated, ""
	if msg.err != nil {
		s.err = msg.err.Error()
	}

	s.l.sel = -1
	if at != "" { // else nothing to find: a batch for a hidden view lays nothing out
		s.l.sel = slices.IndexFunc(s.rows(), func(r srRow) bool {
			return r.file >= 0 && s.files[r.file].path == at && (line == 0 && r.line < 0 || r.line >= 0 && s.files[r.file].lines[r.line].line == line)
		})
	}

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
// path; truncated reports that maxSearchMatches stopped it or that a line was
// too long to read (maxSearchOut). partial, when not nil, gets the matches so
// far, sorted the same, at once and then at most every searchBatch while the
// engine runs.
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
	sc.Buffer(make([]byte, 64*1024), maxSearchOut)
	sc.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		n, line, err := bufio.ScanLines(data, atEOF)
		if n == 0 && len(data) == maxSearchOut { // left out: the rest of it, read as a line, is no match
			truncated = true

			return len(data), nil, nil
		}

		return n, line, err
	})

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

	if sc.Err() != nil { // the engine would wait for ever to write to nobody
		truncated = true

		cancel()
	}

	err = cmd.Wait()

	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		err = nil
	case errors.As(err, &exit) && exit.ExitCode() == 1: // no matches
		err = nil
	case err != nil:
		msg, more, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
		if _, why, ok := strings.Cut(more, "\nerror: "); ok { // rg draws where the regex breaks before it says why
			why, _, _ = strings.Cut(why, "\n")
			msg = "regex parse error: " + why
		}

		if msg != "" {
			err = errors.New(msg)
		}
	}

	return sorted(), truncated, err
}

// parseSearchLine reads one output line: rg's JSON, or grep's
// "path\0line[:\0]text" from `git grep -z` and `grep -Z`.
func parseSearchLine(engine string, b []byte, re *regexp.Regexp) (string, searchLine, bool) {
	if engine == "rg" {
		if p, ln, ok := parseRgMatch(b); ok {
			return p, ln, true
		}

		if !bytes.HasPrefix(b, []byte(`{"type":"match"`)) { // a file begun or ended
			return "", searchLine{}, false
		}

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

// parseRgMatch reads a match as ripgrep writes nearly every one: its keys in
// their order, the text plain or with the short escapes. encoding/json reads
// the rest, six times slower.
func parseRgMatch(b []byte) (p string, ln searchLine, ok bool) {
	ok = true

	lit := func(s string) {
		var found bool

		b, found = bytes.CutPrefix(b, []byte(s))
		ok = ok && found
	}
	str := func() []byte {
		text, n := jsonText(b)
		ok = ok && n >= 0
		b = b[max(n, 0):]

		return text
	}
	num := func() int {
		n, digits := 0, 0
		for digits < len(b) && digits < 10 && b[digits] >= '0' && b[digits] <= '9' {
			n, digits = n*10+int(b[digits]-'0'), digits+1
		}

		ok = ok && digits > 0 && (digits == 1 || b[0] != '0')
		b = b[digits:]

		return n
	}

	lit(`{"type":"match","data":{"path":{"text":"`)

	p = string(str())

	lit(`"},"lines":{"text":"`)

	ln.text = strings.TrimRight(string(str()), "\r\n")

	lit(`"},"line_number":`)

	ln.line = num()

	lit(`,"absolute_offset":`)
	num()
	lit(`,"submatches":[`)

	for ok && len(b) > 0 && b[0] != ']' {
		if ln.ranges != nil {
			lit(",")
		}

		lit(`{"match":{"text":"`)
		str()
		lit(`"},"start":`)

		start := num()

		lit(`,"end":`)

		end := num()

		lit("}")

		ln.ranges = append(ln.ranges, [2]int{min(start, len(ln.text)), min(end, len(ln.text))})
	}

	lit("]}}")

	return p, ln, ok && len(b) == 0 && p != ""
}

// jsonText is the text of the JSON string b goes on with, after its opening
// quote, and where its closing one is; -1 for one encoding/json has to read.
func jsonText(b []byte) (text []byte, end int) {
	end = bytes.IndexByte(b, '"')
	if end < 0 {
		return nil, -1
	}

	if text = b[:end]; bytes.IndexByte(text, '\\') >= 0 {
		if text, end = unescape(b); end < 0 {
			return nil, -1
		}
	} else if bytes.ContainsFunc(text, unicode.IsControl) {
		return nil, -1
	}

	if !utf8.Valid(text) {
		return nil, -1
	}

	return text, end
}

// unescape is jsonText for a string with escapes in it.
func unescape(b []byte) (text []byte, end int) {
	text = make([]byte, 0, 128) // most lines

	for i := 0; i < len(b); i++ {
		c := b[i]

		switch {
		case c == '"':
			return text, i
		case c < ' ':
			return nil, -1
		case c == '\\' && i+1 < len(b):
			i++

			short := strings.IndexByte(`"\/bfnrt`, b[i])
			if short < 0 { // \u
				return nil, -1
			}

			c = "\"\\/\b\f\n\r\t"[short]
		}

		text = append(text, c)
	}

	return nil, -1
}

// The words before the files to include and exclude.
const (
	incLead = "include"
	excLead = "exclude"
)

// srHead is what a row over the results is drawn from.
type srHead struct {
	y       int
	view    string // a box as it draws itself
	focused bool
	text    string // the summary, st its style
	st      style
	on      [3]bool // the query's toggles, or the boxes of files open
	over    int     // the button under the mouse, -1 for none
	acts    bool    // the summary has buttons
	tree    bool
	w, gen  int
}

// srKey is what a result row is drawn from: a row drawn from the same is the
// one drawn last.
type srKey struct {
	ln                     *searchLine // a match's, which nothing changes once it is found
	name, dir              string      // a file's name and where it is, a directory's label
	folder, open           bool
	count, depth           int
	lit                    int // the active guide's level on the row, -1 off its run
	selected, focus, hover bool
	w, gen                 int
}

func (s *searchView) lines(m *Model, w, h int) []string {
	s.drawn.frame()
	s.head.frame()

	if s.styled != lookGen {
		s.styled = lookGen
		for _, in := range []*textBox{&s.query, &s.include, &s.exclude} {
			in.SetStyles(inputStyles(lookDark))
		}
	}

	over := m.hoverRow(viewSearch)
	rule := func(w int) seg { return sg(strings.Repeat(frameLine, max(w, 0)), fg(pal.panelBorder)) }
	ruleRow := func(y int, draw func() string) string {
		return s.head.get(srHead{y: y, on: [3]bool{s.showDetails}, w: w, gen: lookGen}, draw)
	}

	out := make([]string, 0, max(h, s.headH()))
	out = append(out, s.inputRow(m, &s.query, w, over, 0, ""), ruleRow(1, func() string {
		return row(w, 0, []seg{rule(w - 3)}, sg(ifElse(s.showDetails, " ▾ ", " ◂ "), dim))
	}))

	if s.showDetails {
		out = append(out, s.inputRow(m, &s.include, w, over, 2, incLead), s.inputRow(m, &s.exclude, w, over, 3, excLead))
	}

	out = append(out, s.summary(m, w, over), ruleRow(-1, func() string { return row(w, 0, []seg{rule(w)}) }))

	if over == 1 && m.mouseX-m.viewRect(viewSearch).x >= w-3 {
		m.tip = "Toggle Files to Include  ^i"
	}

	rows := s.rows()
	bh := max(h-len(out), 0)
	s.l.clamp(len(rows), bh)
	hover := over - len(out)
	s.l.bar = m.barState("list:search")
	ag := s.laid.up.guide(s.l.sel, s.l.top, bh, func(i int) int { return rows[i].depth })
	focused := m.focused(viewSearch)

	return append(out, s.l.render(w, bh, len(rows), func(i, rw int) string {
		k := s.rowKey(&rows[i], rw)
		k.selected, k.lit = i == s.l.sel, ag.level(i)
		k.focus, k.hover = k.selected && focused, !k.selected && i-s.l.top == hover

		return s.drawn.get(k, func() string { return m.drawHitRow(k) })
	})...)
}

// rowKey is what r says, w cells wide.
func (s *searchView) rowKey(r *srRow, w int) srKey {
	k := srKey{depth: r.depth, w: w, gen: lookGen}

	switch {
	case r.file < 0: // a directory in tree mode
		k.folder, k.name, k.dir, k.count, k.open = true, r.label, r.dir, r.count, !s.closed["dir:"+r.dir]
	case r.line < 0:
		f := &s.files[r.file]
		k.name, k.count, k.open = path.Base(f.path), f.count, !s.closed[f.path]

		if dir := path.Dir(f.path); dir != "." && !s.tree {
			k.dir = dir
		}

	default:
		k.ln = &s.files[r.file].lines[r.line]
	}

	return k
}

// inputLead is what stands before a box's text: its label, then ❱.
func inputLead(label string) string { return " " + label + ifElse(label == "", "", " ") + "❱ " }

// inputRow is a one-row prompt: ❱ in the accent while it has the keyboard, the
// text, and after the query its toggles.
func (s *searchView) inputRow(m *Model, in *textBox, w, hover, y int, label string) string {
	lead, tw := inputLead(label), w-strWidth(inputLead(label))-1

	var acts []rowAction
	if in == &s.query {
		acts = s.toggles(w)
		tw = acts[0].x - strWidth(lead) - 1
	}

	if tw < 1 {
		return blank(w)
	}

	in.SetWidth(tw)

	k := srHead{y: y, view: in.View(), focused: in.Focused(), over: s.over(m, acts, hover == 0), w: w, gen: lookGen}
	if in == &s.query {
		k.on = [3]bool{s.caseSens, s.word, s.regex}
	}

	return s.head.get(k, func() string {
		left := []seg{
			sg(strings.TrimSuffix(lead, "❱ "), dim), sg("❱ ", ifElse(k.focused, fg(pal.accent), dim)),
			sgOwn(truncate(realCaret(k.view), tw, ""), plain),
		}

		return row(w, 0, left, actSegs(acts, k.over, k.on)...)
	})
}

// toggles are the query's buttons, at its right end: match case, whole word
// and regex.
func (s *searchView) toggles(w int) []rowAction {
	return placeRight(w, []rowAction{
		{g: icCase, tip: "Match Case  alt+c", run: func(m *Model) tea.Cmd { return s.toggle(m, "alt+c") }},
		{g: icWord, tip: "Match Whole Word  alt+w", run: func(m *Model) tea.Cmd { return s.toggle(m, "alt+w") }},
		{g: icRegex, tip: "Use Regular Expression  alt+r", run: func(m *Model) tea.Cmd { return s.toggle(m, "alt+r") }},
	})
}

// sumActs are the summary's buttons, none without results: the list as a tree
// and back, and clear.
func (s *searchView) sumActs(w int) []rowAction {
	if len(s.files) == 0 {
		return nil
	}

	other := ifElse(s.tree, "list", "tree")

	return placeRight(w, []rowAction{
		{g: glyph{nerd: other, text: other}, tip: ifElse(s.tree, "View as List  t", "View as Tree  t"), run: func(*Model) tea.Cmd { s.toggleTree(); return nil }},
		{g: icClose, tip: "Clear Results  x", run: func(*Model) tea.Cmd { s.query.Reset(); s.clear(); return nil }},
	})
}

// placeRight puts acts side by side at the right end of a row w cells wide.
func placeRight(w int, acts []rowAction) []rowAction {
	for i := len(acts) - 1; i >= 0; i-- {
		acts[i].w = strWidth(acts[i].label())
		w -= acts[i].w
		acts[i].x = w
	}

	return acts
}

// over is the one of acts, the buttons of a row the mouse is on, under it, its
// tip noted; -1 for none.
func (s *searchView) over(m *Model, acts []rowAction, hovered bool) int {
	if !hovered {
		return -1
	}

	x := m.mouseX - m.viewRect(viewSearch).x

	i := slices.IndexFunc(acts, func(a rowAction) bool { return x >= a.x && x < a.x+a.w })
	if i >= 0 {
		m.tip = acts[i].tip
	}

	return i
}

// actSegs draws acts: those that are on in the accent, the one at over lit.
func actSegs(acts []rowAction, over int, on [3]bool) []seg {
	out := make([]seg, len(acts))

	for i, a := range acts {
		switch {
		case i < len(on) && on[i]:
			out[i] = sgOwn(a.label(), toggledOn())
		case i == over:
			out[i] = sgOwn(a.label(), keycapHot())
		default:
			out[i] = sg(a.label(), dim)
		}
	}

	return out
}

// clickBox gives a box the keyboard and the click at cell x of its row.
func (s *searchView) clickBox(m *Model, in *textBox, label string, x int) tea.Cmd {
	s.blur()

	cmd := in.Focus()
	m.clickBox(in, x-strWidth(inputLead(label)))

	return cmd
}

// matches counts every match of the last search.
func (s *searchView) matches() int {
	s.rows() // counts them

	return s.laid.count
}

// summary says how many matches there are in how many files, or what went
// wrong, with the results' buttons at its end.
func (s *searchView) summary(m *Model, w, hover int) string {
	n := s.matches()
	text, st := "", dim

	switch {
	case s.err != "":
		text, st = s.err, fg(pal.errc)
	case s.busy && n == 0:
		text = "Searching…"
	case s.query.Value() == "":
	case n == 0 && !s.truncated:
		text = "No results"
	default:
		text = plural(n, "result") + " in " + plural(len(s.files), "file")
		if s.truncated {
			text = strings.Replace(text, " ", "+ ", 1)
		}
	}

	acts := s.sumActs(w)
	k := srHead{y: -2, text: text, st: st, over: s.over(m, acts, hover == s.headH()-2), acts: acts != nil, tree: s.tree, w: w, gen: lookGen}

	return s.head.get(k, func() string { return row(w, 0, []seg{sg(" "+text, st)}, actSegs(acts, k.over, [3]bool{})...) })
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}

	return fmt.Sprintf("%d %ss", n, word)
}

// drawHitRow draws a result row from k, behind its indent guides.
func (m *Model) drawHitRow(k srKey) string {
	bg, base := m.rowColors(viewSearch, k.selected, k.hover)

	lead := appendGuides(append(make([]seg, 0, 16), sg(" ", plain)), k.depth, k.lit)

	if k.folder {
		return row(k.w, bg, append(lead, sg(chevron(k.open), dim), iconSeg(path.Base(k.dir), true, k.open), sg(k.name, base)),
			sg(" "+strconv.Itoa(k.count)+" ", dim))
	}

	if k.ln == nil {
		return row(k.w, bg, append(lead, sg(chevron(k.open), dim), iconSeg(k.name, false, false), sg(k.name, base.Bold(true)), sg(" "+k.dir, dim)),
			sg(" "+strconv.Itoa(k.count)+" ", dim))
	}

	num := fmt.Sprintf("%4d ", k.ln.line) // the line, as the editor counts it

	return row(k.w, bg, append(append(lead, sg(num, dim)), matchSegs(*k.ln, k.w-1-2*k.depth-len(num), base, ifElse(bg == 0, dim, base))...))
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
	lead, _ := utf8.DecodeRuneInString(match)
	first, n := utf8.DecodeRuneInString(with)

	switch {
	case match == "" || with == "":
		return with
	case match == strings.ToUpper(match) && match != strings.ToLower(match):
		return strings.ToUpper(with)
	case unicode.IsUpper(lead):
		return string(unicode.ToUpper(first)) + with[n:]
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

// matchLead is how many cells before its first match a result line too long
// for its row keeps.
const matchLead = 5

// matchSegs is a result line without its indentation, the matches
// highlighted in base, the text around them in rest. A line longer than w
// cells starts at most matchLead before its first match, less where w is too
// short for both: the match is what the row is for.
func matchSegs(ln searchLine, w int, base, rest style) []seg {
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

		segs = append(segs, sgOwn(text[a:b], hl))
		at = b
	}

	return append(segs, sg(text[at:], rest))
}

// items are the Search commands for the command palette.
func (s *searchView) items(_ *Model) []item {
	return []item{
		{label: "Focus Query", hint: showKeys[viewSearch], run: (*Model).openSearch},
		{label: "Toggle Match Case", hint: "alt+c", run: func(m *Model) tea.Cmd { return s.toggle(m, "alt+c") }},
		{label: "Toggle Whole Word", hint: "alt+w", run: func(m *Model) tea.Cmd { return s.toggle(m, "alt+w") }},
		{label: "Toggle Regular Expression", hint: "alt+r", run: func(m *Model) tea.Cmd { return s.toggle(m, "alt+r") }},
		{label: "Rerun Search", hint: "^r", run: func(m *Model) tea.Cmd { return s.restart(m) }},
		{label: "Clear Results", hint: "x", run: func(*Model) tea.Cmd { s.query.Reset(); s.clear(); return nil }},
		{label: "Collapse All", hint: "C", run: func(*Model) tea.Cmd { s.collapseAll(); return nil }},
		{label: "Toggle Results as Tree", hint: "t", run: func(*Model) tea.Cmd { s.toggleTree(); return nil }},
		{label: "Toggle Files to Include", hint: "^i", run: func(*Model) tea.Cmd { return s.toggleDetails() }},
	}
}

// toggleTree turns the results into a tree of folders, or back into a list.
func (s *searchView) toggleTree() {
	s.tree = !s.tree
	s.l = list{sel: -1}
}

func (s *searchView) collapseAll() {
	for _, r := range s.rows() {
		s.fold(s.foldKey(r), true)
	}

	s.l = list{sel: -1} // the rows it stood among are gone
}

// foldKey is what closed knows a file or a folder by.
func (s *searchView) foldKey(r srRow) string {
	if r.file < 0 {
		return "dir:" + r.dir
	}

	return s.files[r.file].path
}

// open reveals the selected match in the preview; a file or a folder it folds.
func (s *searchView) open(m *Model, rows []srRow) tea.Cmd {
	if s.l.sel < 0 || s.l.sel >= len(rows) {
		return nil
	}

	r := rows[s.l.sel]
	if r.line < 0 {
		k := s.foldKey(r)
		s.fold(k, !s.closed[k])

		return nil
	}

	f := s.files[r.file]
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
		return m.back()

	case "enter", "down":
		s.blur()

		if rows := s.rows(); len(rows) > 1 && s.l.sel < 0 {
			s.l.sel = b2i(rows[1].line >= 0) // the first match, or its file's name when that is folded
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

	case "ctrl+i":
		return s.toggleDetails()

	case "alt+c", "alt+w", "alt+r":
		return s.toggle(m, k.String())
	}

	in := &s.query
	if i := slices.IndexFunc(s.boxes(), (*textBox).Focused); i >= 0 {
		in = s.boxes()[i]
	}

	before := in.Value()

	cmd := in.Update(k)
	if in.Value() != before {
		return tea.Batch(cmd, s.restart(m))
	}

	return cmd
}

func (s *searchView) key(m *Model, k tea.KeyPressMsg) tea.Cmd {
	rows := s.rows()
	h, n := max(m.bodyH(viewSearch)-s.headH(), 1), len(rows)

	var r *srRow
	if s.l.sel >= 0 && s.l.sel < n {
		r = &rows[s.l.sel]
	}

	if up := k.String() == "up" || k.String() == "k"; up && s.l.sel <= 0 { // from the first row into the box
		s.l.sel = -1
		return s.focus()
	}

	if d, ok := navDelta(k.String(), n, h); ok {
		s.l.move(d, n, h)
		return nil
	}

	switch k.String() {
	case "enter", "space", "o": // ⏎ goes into the file, the others show it and stay here
		cmd := s.open(m, rows)
		if k.String() == "enter" && r != nil && r.line >= 0 {
			return m.enterPreview(cmd)
		}

		return cmd

	case "l", "right":
		if r != nil && r.line < 0 {
			s.fold(s.foldKey(*r), false)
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

		s.fold(s.foldKey(*r), true)

	case "i":
		return s.focus()
	case "ctrl+i":
		return s.toggleDetails()
	case "t":
		s.toggleTree()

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

	w := m.viewRect(viewSearch).w

	switch {
	case y == 0:
		if a, ok := hit(s.toggles(w), x); ok {
			return a.run(m)
		}

		return s.clickBox(m, &s.query, "", x)

	case y == 1: // the rule: its end shows the files to include and exclude
		if x >= w-3 {
			return s.toggleDetails()
		}

		return nil

	case s.showDetails && y == 2:
		return s.clickBox(m, &s.include, incLead, x)
	case s.showDetails && y == 3:
		return s.clickBox(m, &s.exclude, excLead, x)
	case y == hh-2:
		if a, ok := hit(s.sumActs(w), x); ok {
			return a.run(m)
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
