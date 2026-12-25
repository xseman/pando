package ui

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// simpleLightEntries are Simple Light's code colors, its Zed theme's: variables blue, strings green, numbers brown, comments grey,
// keywords bold, the rest the text's own. No background and no text color:
// the terminal's show through. noinherit keeps a name that is no variable
// (a function, a type, a key) off Name's blue.
var simpleLightEntries = chroma.StyleEntries{
	chroma.Comment:               "#969696",
	chroma.CommentPreproc:        "noinherit",
	chroma.Keyword:               "bold",
	chroma.KeywordType:           "noinherit",
	chroma.KeywordConstant:       "noinherit",
	chroma.Name:                  "#0052a3",
	chroma.NameFunction:          "noinherit",
	chroma.NameClass:             "noinherit",
	chroma.NameNamespace:         "noinherit",
	chroma.NameBuiltin:           "noinherit",
	chroma.NameBuiltinPseudo:     "noinherit bold",
	chroma.NameException:         "noinherit",
	chroma.NameDecorator:         "noinherit",
	chroma.NameConstant:          "noinherit",
	chroma.NameTag:               "noinherit",
	chroma.NameAttribute:         "noinherit",
	chroma.NameLabel:             "noinherit",
	chroma.NameProperty:          "noinherit",
	chroma.NameEntity:            "noinherit",
	chroma.LiteralString:         "#007744",
	chroma.LiteralStringInterpol: "noinherit",
	chroma.LiteralNumber:         "#9c6b00",
	chroma.GenericHeading:        "bold #aa3731",
	chroma.GenericSubheading:     "bold #aa3731",
	chroma.GenericStrong:         "bold #448c27",
	chroma.GenericEmph:           "italic #448c27",
	chroma.GenericInserted:       "#007744",
	chroma.GenericDeleted:        "#c5000b",
	chroma.Error:                 "#c5000b",
}

// simpleLightCode is simpleLightEntries as a chroma style.
var simpleLightCode = chroma.MustNewStyle("simple-light", simpleLightEntries)

// simpleDarkCode is simpleLightCode for a dark terminal: the same tokens
// colored, in shades that read on it, so code stays as calm as on light.
var simpleDarkCode = chroma.MustNewStyle("simple-dark", func() chroma.StyleEntries {
	e := maps.Clone(simpleLightEntries)
	maps.Copy(e, chroma.StyleEntries{
		chroma.Comment:           "#6e6e6e",
		chroma.Name:              "#7fb2e5",
		chroma.LiteralString:     "#7fba8a",
		chroma.LiteralNumber:     "#cfa35a",
		chroma.GenericHeading:    "bold #f29a92",
		chroma.GenericSubheading: "bold #f29a92",
		chroma.GenericStrong:     "bold #9ccc7a",
		chroma.GenericEmph:       "italic #9ccc7a",
		chroma.GenericInserted:   "#7fba8a",
		chroma.GenericDeleted:    "#f29a92",
		chroma.Error:             "#f29a92",
	})

	return e
}())

// controlWords are the keywords VS Code colors as keyword.control: what
// changes where the code goes, and imports.
var controlWords = map[string]bool{
	"return": true, "if": true, "else": true, "elif": true, "for": true, "while": true, "do": true,
	"switch": true, "case": true, "default": true, "break": true, "continue": true, "try": true,
	"catch": true, "except": true, "finally": true, "throw": true, "raise": true, "import": true,
	"export": true, "from": true, "yield": true, "await": true, "goto": true, "select": true,
	"defer": true, "go": true, "range": true, "fallthrough": true, "with": true, "match": true,
}

// jsFamily are the lexers that call every identifier NameOther.
var jsFamily = map[string]bool{"JavaScript": true, "TypeScript": true, "react": true}

// refiner retypes tokens the way VS Code's grammars tell them apart, where a
// lexer lumps them together: control keywords become KeywordPseudo, and in
// JavaScript and TypeScript a name before ( a function, a capitalized one a
// class, an all-caps one a constant, and from before a string a keyword. It
// changes types only and passes all text on, a run of tokens of one type as
// one, though maybe in parts: more says that one goes on.
type refiner struct {
	js   bool
	wait []chroma.Token   // whose type takes knowing what comes after them
	last chroma.TokenType // of the last one passed on, refined in as
	as   chroma.TokenType
	emit func(t chroma.TokenType, text string, more bool)
}

func newRefiner(lexer chroma.Lexer, emit func(t chroma.TokenType, text string, more bool)) *refiner {
	return &refiner{js: jsFamily[lexer.Config().Name], emit: emit, last: math.MinInt32}
}

// add takes the next token.
func (r *refiner) add(t chroma.TokenType, text string) {
	if text == "" {
		return
	}

	switch n := len(r.wait); {
	case n == 0 && t == r.last:
		r.emit(r.as, text, true)

		return

	case n > 0 && t == r.wait[n-1].Type:
		r.wait[n-1].Value += text
	default:
		r.wait = append(r.wait, chroma.Token{Type: t, Value: text})
	}

	r.pass(false)
}

// end passes on what is left: no token follows.
func (r *refiner) end() { r.pass(true) }

func (r *refiner) pass(end bool) {
	for len(r.wait) > 0 {
		as, ok := r.refined(end)
		if !ok {
			return
		}

		t := r.wait[0]
		r.wait = slices.Delete(r.wait, 0, 1)
		r.last, r.as = t.Type, as
		r.emit(as, t.Value, false)
	}
}

// refined is the type of the first token that waits; ok is false when that
// takes more tokens, and end says that there are none.
func (r *refiner) refined(end bool) (as chroma.TokenType, ok bool) {
	t := r.wait[0]

	keyword := t.Type.InCategory(chroma.Keyword) && t.Type != chroma.KeywordType && t.Type != chroma.KeywordConstant && t.Type != chroma.KeywordNamespace
	if !keyword && (!r.js || t.Type != chroma.NameOther) {
		return t.Type, true
	}

	if len(r.wait) == 1 && !end { // it may go on
		return 0, false
	}

	if keyword {
		switch {
		case controlWords[t.Value]:
			return chroma.KeywordPseudo, true
		case t.Type == chroma.KeywordPseudo: // a lexer's own pseudo keyword is no control word
			return chroma.Keyword, true
		}

		return t.Type, true
	}

	if t.Value == "from" {
		i := slices.IndexFunc(r.wait[1:], func(t chroma.Token) bool { return strings.TrimSpace(t.Value) != "" })
		if i < 0 && !end {
			return 0, false
		}

		if i >= 0 && r.wait[1+i].Type.InCategory(chroma.LiteralString) {
			return chroma.KeywordPseudo, true
		}
	}

	switch {
	case len(r.wait) > 1 && strings.HasPrefix(r.wait[1].Value, "("):
		return chroma.NameFunction, true
	case len(t.Value) > 1 && strings.ToUpper(t.Value) == t.Value && strings.ToLower(t.Value) != t.Value:
		return chroma.NameConstant, true
	case startsUpper(t.Value):
		return chroma.NameClass, true
	}

	return t.Type, true
}

// codeLook is how a token type looks: on starts it in a file's text, as
// chroma's true-color formatter writes it and resetSGR ends it, and st is the
// same to draw over a tint.
type codeLook struct {
	on string
	st style
}

const resetSGR = "\x1b[0m"

// codeLooks holds codeLook by token type for a light and a dark terminal: a
// style works one out through its parents each time it is asked.
var codeLooks = [2]func() map[chroma.TokenType]codeLook{
	sync.OnceValue(func() map[chroma.TokenType]codeLook { return looksOf(simpleLightCode) }),
	sync.OnceValue(func() map[chroma.TokenType]codeLook { return looksOf(simpleDarkCode) }),
}

func looksOf(s *chroma.Style) map[chroma.TokenType]codeLook {
	out := map[chroma.TokenType]codeLook{}

	for _, t := range chroma.TokenTypeValues() {
		e := s.Get(t)
		look := codeLook{st: plain}

		if e.Bold == chroma.Yes {
			look.on += "\x1b[1m"
			look.st = look.st.Bold(true)
		}

		if e.Italic == chroma.Yes {
			look.on += "\x1b[3m"
			look.st = look.st.Italic(true)
		}

		if e.Colour.IsSet() {
			look.on += fmt.Sprintf("\x1b[38;2;%d;%d;%dm", e.Colour.Red(), e.Colour.Green(), e.Colour.Blue())
			look.st = look.st.Foreground(hex(e.Colour.String()))
		}

		out[t] = look
	}

	return out
}

// styledLines are lines of code as a file shows them, each with its own
// escapes. A line's bytes are chroma's true-color formatter's, one of a run
// that goes on over a line end too: the escapes with nothing between them.
type styledLines struct {
	b     strings.Builder
	ends  []int // of the lines done, in b
	looks map[chroma.TokenType]codeLook
	on    string // the escape of the run being written
	open  bool   // it is written, resetSGR is due
}

func newStyledLines(dark bool, size int) *styledLines {
	s := &styledLines{looks: codeLooks[b2i(dark)]()}
	s.b.Grow(size)

	return s
}

func (s *styledLines) add(t chroma.TokenType, text string, more bool) {
	if !more {
		s.shut()
		s.on = s.looks[t].on
	}

	for {
		part, rest, line := strings.Cut(text, "\n")
		if s.on != "" && !s.open && (line || part != "") {
			s.b.WriteString(s.on)
			s.open = true
		}

		s.b.WriteString(part)

		if !line {
			return
		}

		s.shut()
		s.ends = append(s.ends, s.b.Len())
		text = rest
	}
}

func (s *styledLines) shut() {
	if s.open {
		s.b.WriteString(resetSGR)
		s.open = false
	}
}

// lines are the lines so far, the one being written too.
func (s *styledLines) lines() []string {
	s.shut()

	text, from := s.b.String(), 0

	out := make([]string, 0, len(s.ends)+1)
	for _, end := range s.ends {
		out = append(out, text[from:end])
		from = end
	}

	return append(out, text[from:])
}

// startsUpper reports s starting with a capital letter.
func startsUpper(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsUpper(r)
}

// mdLexer is chroma's Markdown lexer with one rule more, which takes a run of
// text no other rule can start a match in as one token; chroma's tries every
// rule at each character and spends ~80 ms on 1 000 lines. The tokens are
// the same, which FuzzMarkdownLexer holds.
var mdLexer chroma.Lexer = frontmatter{chroma.MustNewLexer(lexers.Markdown.Config(), markdownRules).SetRegistry(lexers.GlobalLexerRegistry)}

// markdownRules are chroma's, lexers/markdown.go, with the run before the
// catch-all. The run holds nothing a rule can start at: none of \ ` @ # ! [ <,
// no space before * _ ~, no line end, after which the line rules start.
func markdownRules() chroma.Rules {
	return chroma.Rules{
		"root": {
			{Pattern: `<!--[\w\W]*?-->`, Type: chroma.CommentMultiline},
			{Pattern: `^(#[^#].+\n)`, Type: chroma.ByGroups(chroma.GenericHeading)},
			{Pattern: `^(#{2,6}.+\n)`, Type: chroma.ByGroups(chroma.GenericSubheading)},
			{Pattern: `^(\s*)([*-] )(\[[ xX]\])( .+\n)`, Type: chroma.ByGroups(chroma.Text, chroma.Keyword, chroma.Keyword, chroma.UsingSelf("inline"))},
			{Pattern: `^(\s*)([*-])(\s)(.+\n)`, Type: chroma.ByGroups(chroma.Text, chroma.Keyword, chroma.Text, chroma.UsingSelf("inline"))},
			{Pattern: `^(\s*)([0-9]+\.)( .+\n)`, Type: chroma.ByGroups(chroma.Text, chroma.Keyword, chroma.UsingSelf("inline"))},
			{Pattern: `^(\s*>\s)(.+\n)`, Type: chroma.ByGroups(chroma.Keyword, chroma.GenericEmph)},
			{Pattern: "^(```\\n)([\\w\\W]*?)(^```$)", Type: chroma.ByGroups(chroma.String, chroma.Text, chroma.String)},
			{Pattern: "^(```)(\\w+)(\\n)([\\w\\W]*?)(^```$)", Type: chroma.UsingByGroup(2, 4, chroma.String, chroma.String, chroma.String, chroma.Text, chroma.String)},
			chroma.Include("inline"),
		},
		"inline": {
			{Pattern: `<!--[\w\W]*?-->`, Type: chroma.CommentMultiline},
			{Pattern: `\\.`, Type: chroma.Text},
			{Pattern: `(\s)(\*|_)((?:(?!\2).)*)(\2)((?=\W|\n))`, Type: chroma.ByGroups(chroma.Text, chroma.GenericEmph, chroma.GenericEmph, chroma.GenericEmph, chroma.Text)},
			{Pattern: `(\s)((\*\*|__).*?)\3((?=\W|\n))`, Type: chroma.ByGroups(chroma.Text, chroma.GenericStrong, chroma.GenericStrong, chroma.Text)},
			{Pattern: `(\s)(~~[^~]+~~)((?=\W|\n))`, Type: chroma.ByGroups(chroma.Text, chroma.GenericDeleted, chroma.Text)},
			{Pattern: "`[^`]+`", Type: chroma.LiteralStringBacktick},
			{Pattern: `[@#][\w/:]+`, Type: chroma.NameEntity},
			{Pattern: `(!?\[)([^]]+)(\])(\()([^)]+)(\))`, Type: chroma.ByGroups(chroma.Text, chroma.NameTag, chroma.Text, chroma.Text, chroma.NameAttribute, chroma.Text)},
			{Pattern: "(?:[^\\s\\\\`@#!\\[<]|[ \\t](?![*_~]))+", Type: chroma.Text},
			{Pattern: `.|\n`, Type: chroma.Text},
		},
	}
}

// frontmatter hands a file's leading YAML frontmatter to chroma's Markdown
// lexer, which lexes it as YAML, and the rest to its own.
type frontmatter struct{ chroma.Lexer }

func (l frontmatter) Tokenise(opts *chroma.TokeniseOptions, text string) (chroma.Iterator, error) {
	end := strings.Index(text, "\n---\n") + len("\n---\n")
	if !strings.HasPrefix(text, "---\n") || end < len("\n---\n") {
		return l.Lexer.Tokenise(opts, text)
	}

	head, err := lexers.Markdown.Tokenise(opts, text[:end])
	if err != nil {
		return nil, err
	}

	rest, err := l.Lexer.Tokenise(opts, text[end:])
	if err != nil {
		return nil, err
	}

	return chroma.Concaterator(head, rest), nil
}
