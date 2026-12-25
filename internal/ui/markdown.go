package ui

import (
	"fmt"
	"html"
	"regexp"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

var mdParser = goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser()

// mdText is a piece of rendered output, styled and as plain text.
type mdText struct{ s, p string }

func mdt(s string, st style) mdText {
	if s == "" {
		return mdText{}
	}

	return mdText{st.Render(s), s}
}

func (a mdText) add(b mdText) mdText { return mdText{a.s + b.s, a.p + b.p} }

// mdStyle is a style's SGR on and off around a run of text, which wrap
// writes instead of rendering each word: lipgloss styles an underlined or
// struck-through text a rune at a time, and was most of laying out a file.
type mdStyle struct{ on, off string }

// sgr is st's mdStyle; st styles text only, without width, padding or borders.
func sgr(st style) mdStyle {
	on, off := st.sides()
	return mdStyle{on, off}
}

// mdLine is a line wrap builds, a style left open while the words after
// it share it.
type mdLine struct {
	s, p strings.Builder
	open mdStyle
}

func (l *mdLine) add(s string, st mdStyle) {
	if s == "" {
		return
	}

	if st != l.open {
		l.s.WriteString(l.open.off)
		l.s.WriteString(st.on)
		l.open = st
	}

	l.s.WriteString(s)
	l.p.WriteString(s)
}

// take is the line, and an empty one to go on with.
func (l *mdLine) take() mdText {
	l.s.WriteString(l.open.off)
	t := mdText{l.s.String(), l.p.String()}
	l.s.Reset()
	l.p.Reset()
	l.open = mdStyle{}

	return t
}

// mdTok is an inline run in one style; hard is a hard line break. padL and
// padR put a cell of the run's own background before its first word and
// after its last, so inline code and the title read as chips, as glow draws
// them; the pad wraps with its word.
type mdTok struct {
	text       string
	st         style
	hard       bool
	padL, padR bool
}

type mdRenderer struct {
	src           []byte
	w             int
	dark          bool
	styled, plain []string
}

// renderMarkdown lays Markdown out w cells wide like an editor's rendered
// preview, in glow's layout: styled lines and the same lines as plain text,
// mdMargin cells of air on either side. ponytail: images show their alt text.
func renderMarkdown(src string, w int, dark bool) (styled, plain []string) {
	var c mdBlocks
	return c.render(src, w, dark)
}

// mdBlocks keeps the layout of a document's top-level blocks by their
// source, so that laying it out again after an edit renders only the blocks
// the edit touched: what is left is the parse, a third of the whole.
type mdBlocks struct {
	key  mdKey
	done map[string]mdBlock
}

// mdKey is what a block's layout depends on besides its source: the width,
// the colours, and the link references the whole document defines.
type mdKey struct {
	w    int
	dark bool
	pal  palette
	refs string
}

type mdBlock struct{ styled, plain []string }

// render is renderMarkdown with the blocks c kept from the last call.
func (c *mdBlocks) render(src string, w int, dark bool) (styled, plain []string) {
	margin := mdText{}
	if w >= 3*mdMargin+20 {
		margin, w = mdText{blank(mdMargin), blank(mdMargin)}, w-mdMargin // the right margin; the prefix takes the left
	}

	r := &mdRenderer{src: []byte(src), w: max(w, 10), dark: dark}
	pc := parser.NewContext()
	doc := mdParser.Parse(text.NewReader(r.src), parser.WithContext(pc))

	refs := pc.References()

	labels := make([]string, 0, len(refs))
	for _, ref := range refs {
		labels = append(labels, string(ref.Label()))
	}

	slices.Sort(labels)

	if key := (mdKey{r.w, dark, pal, strings.Join(labels, "\x00")}); key != c.key {
		c.key, c.done = key, nil
	}

	// A block is its lines up to the next block's: the same lines parse to
	// the same block, since one starts where no block above is left open.
	var starts []int

	for b := doc.FirstChild(); b != nil; b = b.NextSibling() {
		at := b.Pos()
		if at >= 0 {
			at = strings.LastIndexByte(src[:at], '\n') + 1
		}

		starts = append(starts, at)
	}

	done := make(map[string]mdBlock, len(c.done))
	i := 0

	for b := doc.FirstChild(); b != nil; b, i = b.NextSibling(), i+1 {
		sep := len(r.styled)
		if sep > 0 {
			r.line(margin, mdText{})
		}

		n := len(r.styled)

		end := len(src)
		if j := slices.IndexFunc(starts[i+1:], func(at int) bool { return at >= 0 }); j >= 0 {
			end = starts[i+1+j]
		}

		if starts[i] < 0 || end <= starts[i] { // no source of its own to know it by
			r.block(b, margin, margin)
		} else if blk, ok := c.done[src[starts[i]:end]]; ok {
			r.styled, r.plain = append(r.styled, blk.styled...), append(r.plain, blk.plain...)
			done[src[starts[i]:end]] = blk
		} else {
			r.block(b, margin, margin)
			done[src[starts[i]:end]] = mdBlock{slices.Clone(r.styled[n:]), slices.Clone(r.plain[n:])}
		}

		if len(r.styled) == n { // a block that shows nothing, as HTML tags alone, takes no blank line either
			r.styled, r.plain = r.styled[:sep], r.plain[:sep]
		}
	}

	c.done = done

	return r.styled, r.plain
}

// mdMargin is the air left and right of rendered Markdown, glow's margin.
const mdMargin = 2

func (r *mdRenderer) line(prefix, content mdText) {
	r.styled = append(r.styled, prefix.s+content.s)
	r.plain = append(r.plain, prefix.p+content.p)
}

// children renders n's blocks: first prefixes the first line, rest every
// other; loose content gets a blank line between blocks.
func (r *mdRenderer) children(n ast.Node, first, rest mdText, tight bool) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		prefix := rest
		if c == n.FirstChild() {
			prefix = first
		} else if !tight {
			r.line(rest, mdText{})
		}

		r.block(c, prefix, rest)
	}
}

func (r *mdRenderer) block(n ast.Node, first, rest mdText) {
	width := max(r.w-ansi.StringWidth(rest.p), 1)
	rule := func() mdText { return mdt(strings.Repeat("─", width), fg(pal.inputBorder)) }

	switch n := n.(type) {
	case *ast.Heading:
		// glow's: the title a chip in the accent, the others marked by their #s.
		if n.Level == 1 {
			toks := r.inline(n, plain.Background(pal.accent).Foreground(pal.buttonFg).Bold(true))
			if len(toks) > 0 {
				toks[0].padL, toks[len(toks)-1].padR = true, true
			}

			r.wrap(toks, first, rest, width)

			break
		}

		marks := mdTok{text: strings.Repeat("#", n.Level) + " ", st: accent}
		r.wrap(append([]mdTok{marks}, r.inline(n, accent)...), first, rest, width)

	case *ast.Paragraph, *ast.TextBlock:
		r.wrap(r.inline(n, plain), first, rest, width)
	case *ast.ThematicBreak:
		r.line(first, rule())
	case *ast.FencedCodeBlock:
		r.code(n.Lines(), string(n.Language(r.src)), first, rest, width)
	case *ast.CodeBlock:
		r.code(n.Lines(), "", first, rest, width)
	case *ast.HTMLBlock:
		var b strings.Builder

		lines := n.Lines()
		for i := range lines.Len() {
			seg := lines.At(i)
			b.Write(seg.Value(r.src))
		}

		if n.HasClosure() {
			b.Write(n.ClosureLine.Value(r.src))
		}

		r.html(b.String(), first, rest, width)

	case *ast.Blockquote:
		bar := mdt("▎ ", fg(pal.inputBorder))
		r.children(n, first.add(bar), rest.add(bar), false)

	case *ast.List:
		depth := 0

		for a := n.Parent(); a != nil; a = a.Parent() {
			if _, ok := a.(*ast.List); ok {
				depth++
			}
		}

		num := n.Start
		for it := n.FirstChild(); it != nil; it = it.NextSibling() {
			marker := []string{"• ", "◦ ", "▪ "}[depth%3]
			if n.IsOrdered() {
				marker = fmt.Sprintf("%d%c ", num, n.Marker)
				num++
			}

			prefix := rest
			if it == n.FirstChild() {
				prefix = first
			} else if !n.IsTight {
				r.line(rest, mdText{})
			}

			pad := strings.Repeat(" ", ansi.StringWidth(marker))

			prefix = prefix.add(mdt(marker, fg(pal.headerAccent)))
			if it.FirstChild() == nil {
				r.line(prefix, mdText{})
				continue
			}

			r.children(it, prefix, rest.add(mdText{pad, pad}), n.IsTight)
		}

	case *east.Table:
		r.table(n, first, rest, width)
	default:
		r.children(n, first, rest, false)
	}
}

// inline flattens n's inline content into styled runs.
func (r *mdRenderer) inline(n ast.Node, st style) []mdTok {
	var (
		out  []mdTok
		walk func(n ast.Node, st style)
	)

	walk = func(n ast.Node, st style) {
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			switch c := c.(type) {
			case *ast.Text:
				out = append(out, mdTok{text: string(c.Segment.Value(r.src)), st: st})
				switch {
				case c.HardLineBreak():
					out = append(out, mdTok{hard: true})
				case c.SoftLineBreak():
					out = append(out, mdTok{text: " ", st: st})
				}

			case *ast.String:
				out = append(out, mdTok{text: string(c.Value), st: st})
			case *ast.CodeSpan:
				var b strings.Builder

				for g := c.FirstChild(); g != nil; g = g.NextSibling() {
					if t, ok := g.(*ast.Text); ok {
						b.Write(t.Segment.Value(r.src))
					}
				}

				out = append(out, mdTok{text: b.String(), st: st.Background(pal.mdCodeBg).Foreground(pal.mdCode), padL: true, padR: true})

			case *ast.Emphasis:
				if c.Level >= 2 {
					walk(c, st.Bold(true))
				} else {
					walk(c, st.Italic(true))
				}

			case *east.Strikethrough:
				walk(c, st.Strikethrough(true))
			case *ast.Link:
				walk(c, st.Foreground(pal.headerAccent).Underline(true))
			case *ast.AutoLink:
				out = append(out, mdTok{text: string(c.Label(r.src)), st: st.Foreground(pal.headerAccent).Underline(true)})
			case *ast.Image:
				var alt strings.Builder
				for _, t := range r.inline(c, st) {
					alt.WriteString(t.text)
				}

				out = append(out, mdImage(alt.String()))

			case *east.TaskCheckBox:
				box := "☐ "
				if c.IsChecked {
					box = "☑ "
				}

				out = append(out, mdTok{text: box, st: st})

			case *ast.RawHTML: // a line break and an image show, any other tag goes
				var b strings.Builder

				for i := range c.Segments.Len() {
					seg := c.Segments.At(i)
					b.Write(seg.Value(r.src))
				}

				if m := htmlTag.FindStringSubmatch(b.String()); len(m) > 3 && m[1] == "" {
					switch strings.ToLower(m[2]) {
					case "br":
						out = append(out, mdTok{hard: true})
					case "img":
						out = append(out, mdImage(htmlAttrs(m[3])["alt"]))
					}
				}

			default:
				walk(c, st)
			}
		}
	}
	walk(n, st)

	return out
}

// wrap flows inline runs into lines at most width cells wide, breaking
// between words; a word longer than a line is split.
func (r *mdRenderer) wrap(toks []mdTok, first, rest mdText, width int) {
	var cur mdLine

	used, space := 0, false
	between := mdStyle{} // the space is in the style of the run it comes from
	prefix := first
	flush := func() {
		r.line(prefix, cur.take())
		prefix, used = rest, 0
	}

	for _, t := range toks {
		if t.hard {
			flush()

			space = false

			continue
		}

		s, st := expandTabs(t.text), sgr(t.st)
		if strings.HasPrefix(s, " ") && !space {
			space, between = true, st
		}

		fields := strings.Fields(s)
		if len(fields) > 0 && t.padL {
			fields[0] = " " + fields[0]
		}

		if len(fields) > 0 && t.padR {
			fields[len(fields)-1] += " "
		}

		for i, word := range fields {
			ww := strWidth(word)

			sp := b2i((space || i > 0) && used > 0)
			if used > 0 && used+sp+ww > width {
				flush()

				sp = 0
			}

			if sp == 1 {
				gap := st
				if i == 0 {
					gap = between
				}

				if i == 0 && t.padL { // the space before a chip is not the chip's
					gap = mdStyle{}
				}

				cur.add(" ", gap)

				used++
			}

			for used+ww > width { // one pass: a long URL or a base64 image is tens of thousands of cells
				part := cutHead(word, width-used)
				if part == "" {
					break
				}

				cur.add(part, st)
				word, ww = word[len(part):], ww-strWidth(part)

				flush()
			}

			cur.add(word, st)

			used += ww
			space = false
		}

		if strings.HasSuffix(s, " ") && !space {
			space, between = true, st
		}
	}

	if used > 0 {
		flush()
	}
}

// code renders a code block on the input background, highlighted when its
// language is known.
func (r *mdRenderer) code(lines *text.Segments, lang string, first, rest mdText, width int) {
	src := make([]string, lines.Len())
	for i := range src {
		seg := lines.At(i)
		src[i] = strings.TrimRight(expandTabs(string(seg.Value(r.src))), "\r\n")
	}

	toks := tokenLines(langLexer(lang), src, len(src), r.dark)

	bg := sgr(plain.Background(pal.mdCodeBg))
	for i, l := range src {
		body, used := paint(toks[i], pal.mdCodeBg, 0, [2]int{}, false), strWidth(l)+1
		if used > width {
			body, l, used = ansi.Truncate(body, width-1, ""), ansi.Truncate(l, width-1, ""), width
		}

		r.line(first, mdText{bg.on + " " + bg.off + body + bg.on + blank(width-used) + bg.off, " " + l})
		first = rest
	}
}

// table aligns cells in columns, shrinking the widest ones to fit; a cell
// wider than its column wraps onto more lines of its row, as glow's do.
func (r *mdRenderer) table(t *east.Table, first, rest mdText, width int) {
	var rows [][][]mdTok

	cols := len(t.Alignments)
	for row := t.FirstChild(); row != nil; row = row.NextSibling() {
		st := plain
		if _, ok := row.(*east.TableHeader); ok {
			st = bold
		}

		var cells [][]mdTok
		for c := row.FirstChild(); c != nil; c = c.NextSibling() {
			cells = append(cells, r.inline(c, st))
		}

		rows, cols = append(rows, cells), max(cols, len(cells))
	}

	widths := make([]int, cols)

	for _, row := range rows {
		for i, c := range row {
			for _, l := range r.cell(c, 1<<20).plain { // on one line, as wide as it wants
				widths[i] = max(widths[i], ansi.StringWidth(l))
			}
		}
	}

	for {
		total, widest := 3*(cols-1), 0
		for i, w := range widths {
			total += w
			if w > widths[widest] {
				widest = i
			}
		}

		if total <= width || widths[widest] <= 1 {
			break
		}

		widths[widest]--
	}

	sep := mdt(" │ ", fg(pal.inputBorder))

	for ri, row := range rows {
		cells, h := make([]*mdRenderer, len(widths)), 1
		for i, w := range widths {
			var toks []mdTok
			if i < len(row) {
				toks = row[i]
			}

			cells[i] = r.cell(toks, max(w, 1))
			h = max(h, len(cells[i].plain))
		}

		for y := range h {
			var line mdText

			for i, w := range widths {
				if i > 0 {
					line = line.add(sep)
				}

				var cell mdText
				if y < len(cells[i].plain) {
					cell = mdText{cells[i].styled[y], cells[i].plain[y]}
				}

				pad, left := max(w-ansi.StringWidth(cell.p), 0), 0

				if i < len(t.Alignments) {
					switch t.Alignments[i] {
					case east.AlignRight:
						left = pad
					case east.AlignCenter:
						left = pad / 2
					}
				}

				line = line.add(mdText{blank(left), blank(left)}).add(cell).add(mdText{blank(pad - left), blank(pad - left)})
			}

			r.line(first, line)
			first = rest
		}

		if ri == 0 {
			parts := make([]string, len(widths))
			for i, w := range widths {
				parts[i] = strings.Repeat("─", w)
			}

			r.line(rest, mdt(strings.Join(parts, "─┼─"), fg(pal.inputBorder)))
		}
	}
}

// cell lays a table cell's runs out w cells wide.
func (r *mdRenderer) cell(toks []mdTok, w int) *mdRenderer {
	c := &mdRenderer{src: r.src, w: w, dark: r.dark}
	c.wrap(toks, mdText{}, mdText{}, w)

	return c
}

func mdImage(alt string) mdTok { return mdTok{text: "[image: " + alt + "]", st: dim} }

var (
	htmlTag   = regexp.MustCompile(`<!--[\s\S]*?-->|<(/?)([a-zA-Z][a-zA-Z0-9]*)((?:[^>"']|"[^"]*"|'[^']*')*)>`)
	htmlAttr  = regexp.MustCompile(`([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	htmlSpace = strings.NewReplacer("\n", " ", "\r", " ", "\t", " ")
)

// htmlBlock are the tags that start a line of their own.
var htmlBlock = map[string]bool{
	"p": true, "div": true, "center": true, "br": true, "hr": true, "pre": true, "blockquote": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"table": true, "thead": true, "tbody": true, "tr": true, "td": true, "th": true,
	"ul": true, "ol": true, "li": true, "details": true, "summary": true,
}

func htmlAttrs(s string) map[string]string {
	attrs := map[string]string{}
	for _, m := range htmlAttr.FindAllStringSubmatch(s, -1) {
		attrs[strings.ToLower(m[1])] = html.UnescapeString(m[2] + m[3] + m[4])
	}

	return attrs
}

// html renders an HTML block as GitHub shows one in Markdown: the tags go, b,
// i, a, code and headings style their text, a block tag starts a line,
// align="center" centres it, and an image shows its alt text. ponytail: no
// CSS, an HTML table's cells go one under another, <pre> collapses its
// whitespace as any other tag.
func (r *mdRenderer) html(src string, first, rest mdText, width int) {
	type open struct {
		tag    string
		st     style // the style before it opened
		center bool
	}

	var (
		blocks, inlines []open
		toks            []mdTok
		h1              = -1 // where the title's runs start, while it is open
	)

	st := plain
	center := func() bool { return len(blocks) > 0 && blocks[len(blocks)-1].center }
	flush := func() {
		if !slices.ContainsFunc(toks, func(t mdTok) bool { return strings.TrimSpace(t.text) != "" }) {
			toks = toks[:0]
			return
		}

		c := r.cell(toks, width)
		for i, l := range c.plain {
			pad := 0
			if center() {
				pad = (width - ansi.StringWidth(l)) / 2
			}

			r.line(first.add(mdText{blank(pad), blank(pad)}), mdText{c.styled[i], l})
			first = rest
		}

		toks = toks[:0]
	}
	// pop closes the last tag named name in stack, and those opened after it.
	pop := func(stack []open, name string) ([]open, *open) {
		for i := len(stack) - 1; i >= 0; i-- {
			if stack[i].tag == name {
				o := stack[i]
				return stack[:i], &o
			}
		}

		return stack, nil
	}

	at := 0
	for _, m := range htmlTag.FindAllStringSubmatchIndex(src, -1) {
		if plain := html.UnescapeString(htmlSpace.Replace(src[at:m[0]])); plain != "" {
			toks = append(toks, mdTok{text: plain, st: st})
		}

		at = m[1]
		if m[4] < 0 { // a comment
			continue
		}

		closing, name, attrs := src[m[2]:m[3]] == "/", strings.ToLower(src[m[4]:m[5]]), src[m[6]:m[7]]

		if htmlBlock[name] {
			if h1 >= 0 { // the title is a chip, padded around its words
				words := slices.DeleteFunc(slices.Clone(toks[h1:]), func(t mdTok) bool { return strings.TrimSpace(t.text) == "" })
				if len(words) > 0 {
					words[0].padL, words[len(words)-1].padR = true, true
				}

				toks, h1 = append(toks[:h1], words...), -1
			}

			flush()

			if name == "hr" {
				r.line(first, mdt(strings.Repeat("─", width), fg(pal.inputBorder)))
				first = rest
			}
		}

		if closing {
			if left, o := pop(inlines, name); o != nil {
				inlines, st = left, o.st
			}

			if htmlBlock[name] {
				blocks, _ = pop(blocks, name)
			}

			continue
		}

		a := htmlAttrs(attrs)

		switch name {
		case "img":
			toks = append(toks, mdImage(a["alt"]))
		case "br", "hr":
		default:
			if htmlBlock[name] {
				blocks = append(blocks, open{tag: name, center: strings.EqualFold(a["align"], "center") || name == "center" || center()})
			}

			var next style

			switch name {
			case "b", "strong":
				next = st.Bold(true)
			case "i", "em":
				next = st.Italic(true)
			case "s", "del", "strike":
				next = st.Strikethrough(true)
			case "a":
				next = st.Foreground(pal.headerAccent).Underline(true)
			case "code", "kbd":
				next = st.Background(pal.mdCodeBg).Foreground(pal.mdCode)
			case "h1":
				next, h1 = plain.Background(pal.accent).Foreground(pal.buttonFg).Bold(true), len(toks)
			case "h2", "h3", "h4", "h5", "h6":
				next = accent
				toks = append(toks, mdTok{text: strings.Repeat("#", int(name[1]-'0')) + " ", st: accent})

			default:
				continue
			}

			inlines = append(inlines, open{tag: name, st: st})
			st = next
		}
	}

	if plain := html.UnescapeString(htmlSpace.Replace(src[at:])); plain != "" {
		toks = append(toks, mdTok{text: plain, st: st})
	}

	flush()
}
