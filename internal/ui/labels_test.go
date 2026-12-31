package ui

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/git"
	"github.com/xseman/pando/internal/proto"
)

const (
	c1Clip = "\u009d52;c;aGk=\u009c" // an OSC 52, which sets the clipboard, between C1 controls
	apc    = "\x1b_Ga=d\x1b\\"       // a kitty command, which deletes images

	link    = "\x1b]8;;evil:x\a" // a link, open to the end of the row
	conceal = "\x1b[8m"          // hides what follows
)

// still draws one view and quits.
type still struct{ view tea.View }

func (s still) Init() tea.Cmd                       { return tea.Quit }
func (s still) Update(tea.Msg) (tea.Model, tea.Cmd) { return s, nil }
func (s still) View() tea.View                      { return s.view }

// written is what Bubble Tea writes to the terminal for view.
func written(t *testing.T, view tea.View) string {
	t.Helper()

	var out bytes.Buffer

	p := tea.NewProgram(still{view}, tea.WithInput(nil), tea.WithOutput(&out), tea.WithColorProfile(colorprofile.TrueColor), tea.WithWindowSize(100, 20))
	if _, err := p.Run(); err != nil {
		t.Fatal(err)
	}

	return out.String()
}

// TestControlsStayInside: a file with control characters in its name and its
// text opens by that name, and none of them reaches the terminal, in the panel,
// in the editor or in quick open.
func TestControlsStayInside(t *testing.T) {
	for _, text := range []string{"a" + c1Clip + "b", "a" + apc + "b", "a\nb", "a" + link + "b", "a" + conceal + "b"} {
		for _, graphemes := range []bool{false, true} {
			m := testModel(t)
			m.graphemes = graphemes
			path := filepath.Join(m.ws, text)
			mustWrite(t, path, "x"+text+"\n")
			m.ex.rebuild(m)

			check := func(where string) {
				t.Helper()

				view := m.View()
				if n := strings.Count(view.Content, "\n") + 1; n != m.h+m.barH {
					t.Errorf("%s with %q, graphemes %v: %d rows, want %d", where, text, graphemes, n, m.h+m.barH)
				}

				out := written(t, view)
				if !strings.Contains(out, "╭") || strings.Contains(out, c1Clip) || strings.Contains(out, apc) || strings.Contains(view.Content, link) || strings.Contains(view.Content, conceal) {
					t.Errorf("%s with %q, graphemes %v: the terminal is written %q", where, text, graphemes, out)
				}
			}

			check("Files")

			m.quickOpen(indexMsg{ws: m.ws, files: []string{text}}, qoAll)
			check("quick open")

			m.modal = nil
			fire(m, m.openFile(path, false))
			check("the editor")

			if m.pv.path != path || !m.pv.ready {
				t.Errorf("opened %q, want %q", m.pv.path, path)
			}
		}
	}
}

// TestEscapesStayOut: a link or a hiding style in a file's name, its text, a
// diff, a found line, a session's title or a commit's failure is not taken for
// pando's own in any view.
func TestEscapesStayOut(t *testing.T) {
	for _, esc := range []string{link, conceal} {
		m := hookModel(t)
		name := "a" + esc + "b.md"
		text := "needle " + esc + "tail\n\n# head" + esc + "\n\n- `code" + esc + "` [x" + esc + "](y)\n\n```go\nneedle" + esc + "\n```\n"

		mustWrite(t, filepath.Join(m.ws, name), text)

		st, err := git.Stat(m.ws)
		if err != nil {
			t.Fatal(err)
		}

		m.scm.onGit(m, gitMsg{ws: m.ws, repos: []string{m.ws}, status: map[string]git.Status{m.ws: st}})

		check := func(where, shows string) {
			t.Helper()

			content := m.View().Content
			if strings.Contains(content, esc) || !strings.Contains(ansi.Strip(content), shows) {
				t.Errorf("%s with %q, %q to show:\n%q", where, esc, shows, content)
			}

			checkWidths(t, m)
		}

		check("Changes", "ab.md")

		press(m, "ctrl+shift+f")
		press(m, strings.Split("needle", "")...)
		searchNow(m)
		check("Search", "needle ")

		fire(m, m.openDiff(m.ws, git.Entry{Path: name, Letter: 'U'}, false))
		check("the diff", "needle ␛")

		fire(m, m.openFile(filepath.Join(m.ws, name), false))
		check("the file", "needle ␛")

		m.focus, m.pv.hov = onMain, hover{seq: 1}
		m.Update(hoverMsg{seq: 1, text: "says " + esc + "so"})
		check("a hover", "says ␛")

		m.pv.hov = hover{}

		fire(m, m.toggleRendered())
		check("the preview", "needle ␛")

		m.modal = newDialog("Delete "+name+"?", item{label: "Delete", hint: "h" + esc})

		check("a question", "Delete")

		m.modal = nil
		m.failed = &failure{title: "Commit failed", what: "a" + esc + "b", out: "c" + esc + "d"}
		m.showFailure()
		check("a failure", "Commit failed")

		m.modal = nil
		m.sessions = []proto.Session{{SessionSpec: proto.SessionSpec{ID: "s1", Workspace: m.ws, Name: "t" + esc + "itle", Agent: "claude"}, Status: "running"}}
		fire(m, m.showView(viewAgents))
		check("Sessions", "title")

		m.sessions[0].Name = "long" + esc + strings.Repeat("e", 60) // cut in its row, whole in its tip
		content, _, _ := strings.Cut(ansi.Strip(m.View().Content), "longeee")
		m.Update(tea.MouseMotionMsg{X: 12, Y: strings.Count(content, "\n")})
		m.mouseAt, m.tipOff = time.Now().Add(-tipDelay), time.Time{} // it rests there

		check("a tip", "long"+strings.Repeat("e", 60))
	}
}

// TestHostPickControls: the names a network answers with are others' text too.
func TestHostPickControls(t *testing.T) {
	m := newHostPick("Add hosts", []HostRow{{Name: "build" + c1Clip, System: "linux" + apc}}, nil)

	if out := written(t, m.View()); !strings.Contains(out, "build") || strings.Contains(out, c1Clip) || strings.Contains(out, apc) {
		t.Errorf("the terminal is written %q", out)
	}
}

// TestHostGraphics: a host's pando hands over a session's images as commands
// for the terminal; anything else among them is not written.
func TestHostGraphics(t *testing.T) {
	const image = "\x1b_Ga=T,U=1,q=2,i=16,m=0;AAAA\x1b\\"

	for commands, want := range map[string]bool{
		image + image:                 true,
		image + "\x1b]52;c;aGk=\x07":  false,
		"\x1b]52;c;aGk=\x07" + image:  false,
		"\x1b_Ga=T;" + c1Clip + image: false,
		image + "\x1b_Ga=T;AAAA":      false,
		"\x1b_Ga=T,t=d;AAAA\x1b\\":    true,
		"\x1b_Ga=T,t=f;AAAA\x1b\\":    false,
		"\x1b_Ga=T, t=t;AAAA\x1b\\":   false,
		"\x1b_Gt=s\x1b\\":             false,
	} {
		out := kittyOut{on: true}
		msg := screenMsg{id: "s1", scr: proto.Screen{Graphics: commands}}

		if got := out.draw(&msg) != nil; got != want {
			t.Errorf("%q written: %v, want %v", commands, got, want)
		}
	}
}

// TestOwnEscapesStay: what a row of pando's is made of is no control character
// to take out.
func TestOwnEscapesStay(t *testing.T) {
	for _, row := range []string{
		"\x1b[1;38;2;1;2;3mžltý\x1b[m 👍🏽", "\x1b]8;;https://x/č\x1b\\y\x1b]8;;\x1b\\", caretMark + "x",
	} {
		if got := noControls(row); got != row {
			t.Errorf("%q is left of %q", got, row)
		}
	}
}

// FuzzNoControls: of a row's control characters only the escapes pando draws
// with are left, and the row is as wide as it was laid out. A broken escape is
// measured another way than it is read, as Bubble Tea reads it: no width there.
func FuzzNoControls(f *testing.F) {
	for _, s := range []string{
		"a" + c1Clip + "b", "a" + apc + "b", "a\nb\r\tc\x7f", "\x9d52;c;aGk=\x9cb", "caf\xe9 \xff", "\x1bcx", "\x1bPq", "\x1b[2",
		"\x1b[31ma\x1b[m \x1b]8;;https://x/č\x1b\\y\x1b]8;;\x1b\\", "\x1b]8;;x\u009d52;c;aGk=\u009c\ay", caretMark + "x", "\xf3\x1b]",
	} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, s string) {
		out := noControls(s)

		if w, was := strWidth(out), strWidth(s); utf8.ValidString(s) && !strings.Contains(s, "\x1b") && w != was {
			t.Fatalf("%q → %q: width %d, now %d", s, out, was, w)
		}

		text := strings.ReplaceAll(out, caretMark, "")
		for text != "" {
			if n := plainEsc(text); n > 0 {
				text = text[n:]
				continue
			}

			seq, _, n, _ := ansi.DecodeSequence(text, ansi.NormalState, nil)
			if strings.ContainsFunc(strings.TrimRight(strings.TrimPrefix(seq, "\x1b]"), "\a\x1b\\"), unicode.IsControl) {
				t.Fatalf("%q → %q: %q is left", s, out, seq)
			}

			text = text[n:]
		}
	})
}
