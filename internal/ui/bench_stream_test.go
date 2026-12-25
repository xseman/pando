package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/xseman/pando/internal/proto"
)

// A session's terminal as it is used all day: agents print while the user
// reads, types, scrolls and selects. Every benchmark draws after each message,
// as Bubble Tea does, at both ends of a window's size.

// streamSizes are the windows measured.
var streamSizes = [][2]int{{220, 55}, {400, 100}}

// streamKeep is the scrollback of a benchmark's session.
const streamKeep = 5000

// agentLine is line n of an agent's output as the daemon renders it: prose,
// tool calls with a path, a diff's rows padded to cols, blank lines.
func agentLine(n, cols int) string {
	var s string

	switch n % 8 {
	case 0:
		s = fmt.Sprintf("\x1b[38;2;215;119;87m●\x1b[m \x1b[1mUpdate\x1b[m(internal/ui/agents.go:%d)", n)
	case 1:
		s = fmt.Sprintf("  \x1b[38;5;246m⎿ \x1b[m Updated \x1b[1minternal/ui/agents.go\x1b[m with \x1b[1m%d\x1b[m additions", n%90)
	case 2, 3:
		s = fmt.Sprintf("\x1b[48;2;34;92;43m%6d + \x1b[38;2;102;217;239mfunc\x1b[38;2;248;248;242m step%d(ctx context.Context) \x1b[38;2;102;217;239merror\x1b[38;2;248;248;242m {", n, n)
		s += blank(cols-strWidth(s)) + "\x1b[m"

	case 4:
		s = fmt.Sprintf("\x1b[48;2;122;41;54m%6d - \x1b[38;2;248;248;242mreturn fmt.Errorf(\"step %d: %%w\", err)", n, n)
		s += blank(cols-strWidth(s)) + "\x1b[m"

	case 5:
		s = fmt.Sprintf("  The daemon renders line %d and the client draws it; see https://example.com/doc/%d for why.", n, n)
	case 6:
		s = fmt.Sprintf("  \x1b[38;5;246m%d passed\x1b[m, ok  \tgithub.com/xseman/pando/internal/ui %d.%02ds", n, n%60, n%100)
	}

	return s
}

// wideLine is a row of truecolor cells and wide characters, no two alike.
func wideLine(n, cols int) string {
	var b strings.Builder

	for x := 0; x+4 <= cols; x += 4 {
		fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm世%c ", (x*3+n)%256, (n*7+x)%256, (x+n*5)%256, 'a'+rune((x+n)%26))
	}

	return b.String() + "\x1b[m"
}

// agentScreen is the screen of a session that printed n lines, its spinner
// at step spin: the lines, then an agent's prompt. Every call builds its
// strings anew, as decoding the daemon's answer does.
func agentScreen(n, spin, cols, rows int, line func(n, cols int) string) proto.Screen {
	rule := strings.Repeat("─", cols)
	foot := []string{
		"", fmt.Sprintf("\x1b[38;2;215;119;87m%c Thinking… \x1b[38;5;246m(%ds · esc to interrupt)\x1b[m", []rune("·✢✳✶✻✽")[spin%6], spin), "",
		"\x1b[38;5;244m" + rule + "\x1b[m", "❯ ", "\x1b[38;5;244m" + rule + "\x1b[m", "  \x1b[38;5;246m? for shortcuts\x1b[m",
	}

	lines := make([]string, 0, rows)
	for y := range rows - len(foot) {
		lines = append(lines, line(n+y, cols))
	}

	return proto.Screen{
		Lines: append(lines, foot...), CursorX: 2, CursorY: rows - 3, CursorVisible: true,
		Cols: cols, Scrollback: streamKeep, Pushed: streamKeep + n,
	}
}

// streamModel is a w by h window with session s1 over the editor area,
// showing agentScreen.
func streamModel(tb testing.TB, w, h int) *Model {
	tb.Helper()

	m := testModelSized(tb, w, h)
	drainInputs(m)

	m.Update(focusSessionMsg("s1"))
	m.Update(eventMsg{Kind: "screen", ID: "s1"})
	land(m, "s1", agentScreen(0, 0, m.mainW()-1, m.mainH(), agentLine))

	if len(m.term.scr.Lines) != m.mainH() {
		tb.Fatal("the session's screen did not land")
	}

	return m
}

// land gives m the screen its terminal showing session id asked for.
func land(m *Model, id string, scr proto.Screen) {
	ts := []*term{&m.term, &m.tv.term}

	for _, p := range m.grid.leaves() {
		if p != m.cur {
			ts = append(ts, &p.g.term)
		}
	}

	for _, t := range ts {
		if t.fetching && t.flight == id {
			m.Update(screenMsg{id, scr, nil, t.seq})
			_ = m.View()

			return
		}
	}
}

// stream is a session's turn: the daemon says its screen changed, then the
// screen comes.
func stream(m *Model, id string, scr proto.Screen) {
	m.Update(eventMsg{Kind: "screen", ID: id})
	_ = m.View()
	land(m, id, scr)
}

// eachSize runs f at each of streamSizes, given how to make the screens the
// session goes through: a turn's screens are built outside the clock.
func eachSize(b *testing.B, f func(b *testing.B, m *Model, cols, rows int)) {
	b.Helper()

	for _, size := range streamSizes {
		b.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(b *testing.B) {
			m := streamModel(b, size[0], size[1])

			b.ReportAllocs()
			f(b, m, m.mainW()-1, m.mainH())
		})
	}
}

// turns are the screens of n turns, built by f, which a benchmark goes
// through over and over.
func turns(n int, f func(i int) proto.Screen) func() proto.Screen {
	all, i := make([]proto.Screen, n), 0
	for i := range all {
		all[i] = f(i)
	}

	return func() proto.Screen {
		i++
		return all[i%n]
	}
}

// BenchmarkStreamScroll is output that moved the screen by one line, or five.
func BenchmarkStreamScroll(b *testing.B) {
	for _, by := range []int{1, 5} {
		b.Run(fmt.Sprintf("by%d", by), func(b *testing.B) {
			eachSize(b, func(b *testing.B, m *Model, cols, rows int) {
				b.Helper()

				next := turns(64, func(i int) proto.Screen { return agentScreen(i*by, i, cols, rows, agentLine) })

				for b.Loop() {
					stream(m, "s1", next())
				}
			})
		})
	}
}

// BenchmarkStreamSpinner is an agent that thinks: one line of its screen
// changed.
func BenchmarkStreamSpinner(b *testing.B) {
	eachSize(b, func(b *testing.B, m *Model, cols, rows int) {
		b.Helper()

		next := turns(6, func(i int) proto.Screen { return agentScreen(0, i, cols, rows, agentLine) })

		for b.Loop() {
			stream(m, "s1", next())
		}
	})
}

// BenchmarkStreamSame is a screen equal to the last.
func BenchmarkStreamSame(b *testing.B) {
	eachSize(b, func(b *testing.B, m *Model, cols, rows int) {
		b.Helper()

		next := turns(6, func(int) proto.Screen { return agentScreen(0, 0, cols, rows, agentLine) })

		for b.Loop() {
			stream(m, "s1", next())
		}
	})
}

// BenchmarkStreamRepaint is a screen with nothing of the last on it, in
// truecolor and wide characters.
func BenchmarkStreamRepaint(b *testing.B) {
	eachSize(b, func(b *testing.B, m *Model, cols, rows int) {
		b.Helper()

		next := turns(8, func(i int) proto.Screen { return agentScreen(i*rows, i, cols, rows, wideLine) })

		for b.Loop() {
			stream(m, "s1", next())
		}
	})
}

// BenchmarkStreamGroups is a turn of each of three sessions side by side.
func BenchmarkStreamGroups(b *testing.B) {
	eachSize(b, func(b *testing.B, m *Model, _, _ int) {
		b.Helper()

		base := m.sessions[0]
		m.sessions = nil

		for i := range 3 {
			s := base
			s.ID, s.Agent = fmt.Sprint("c", i), "claude"
			m.sessions = append(m.sessions, s)
		}

		m.Update(sessionsMsg(m.sessions))
		m.splitSessions(m.ws)

		if !m.tiled() || len(m.grid.leaves()) != 3 {
			b.Fatal("not three groups")
		}

		m.Update(nil)

		next := turns(64, func(i int) proto.Screen { return agentScreen(i, i, m.mainW()-1, m.mainH(), agentLine) })

		m.eachGroup(func() { m.term.fetching = false }) // the split's own fetches, which nothing answers

		for b.Loop() {
			scr := next()
			for _, s := range m.sessions {
				stream(m, s.ID, scr)
			}
		}
	})
}

// BenchmarkStreamPanel is a turn of the Terminal panel's shell, under a
// session that rests.
func BenchmarkStreamPanel(b *testing.B) {
	eachSize(b, func(b *testing.B, m *Model, _, _ int) {
		b.Helper()

		m.sessions = append(m.sessions, termSession(m.ws, "t1"))
		m.toggleTerminal()

		w, h := m.termBody()
		if m.tv.id != "t1" || h < 8 {
			b.Fatalf("panel shows %q, %d rows", m.tv.id, h)
		}

		m.tv.fetching, m.term.fetching = false, false
		next := turns(64, func(i int) proto.Screen { return agentScreen(i, i, w-1, h, agentLine) })

		for b.Loop() {
			stream(m, "t1", next())
		}
	})
}

// BenchmarkStreamHidden is output of a session no group shows.
func BenchmarkStreamHidden(b *testing.B) {
	eachSize(b, func(b *testing.B, m *Model, _, _ int) {
		b.Helper()

		s := m.sessions[0]
		s.ID = "s2"
		m.sessions = append(m.sessions, s)

		for b.Loop() {
			m.Update(eventMsg{Kind: "screen", ID: "s2"})
			_ = m.View()
		}
	})
}

// BenchmarkStreamType is a letter typed into the session, from the key to
// its echo drawn.
func BenchmarkStreamType(b *testing.B) {
	eachSize(b, func(b *testing.B, m *Model, cols, rows int) {
		b.Helper()

		next := turns(26, func(i int) proto.Screen {
			scr := agentScreen(0, 0, cols, rows, agentLine)
			scr.Lines[rows-3] += strings.Repeat("x", i)
			scr.CursorX += i

			return scr
		})

		for b.Loop() {
			m.Update(keyMsg("x"))
			_ = m.View()
			stream(m, "s1", next())
		}
	})
}

// BenchmarkStreamWheel is a wheel notch through the scrollback and the page
// it asked for.
func BenchmarkStreamWheel(b *testing.B) {
	eachSize(b, func(b *testing.B, m *Model, cols, rows int) {
		b.Helper()

		page := func(i int) proto.Screen {
			scr := agentScreen(streamKeep-3*i, 0, cols, rows, agentLine)
			for y := rows - 7; y < rows; y++ {
				scr.Lines[y] = agentLine(streamKeep-3*i+y, cols)
			}

			scr.Pushed, scr.CursorVisible = streamKeep, false

			return scr
		}

		up := turns(64, page)
		x, y := m.mainX()+5, m.mainY()+5

		for b.Loop() {
			if m.term.scroll > streamKeep-100 {
				m.term.scroll = 0
			}

			m.Update(tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelUp})
			_ = m.View()

			if !m.term.fetching {
				b.Fatal("the wheel asked for no page")
			}

			land(m, "s1", up())
		}
	})
}

// BenchmarkStreamSelect drags a selection over the session's text.
func BenchmarkStreamSelect(b *testing.B) {
	eachSize(b, func(b *testing.B, m *Model, cols, rows int) {
		b.Helper()

		x, y := m.mainX(), m.mainY()
		m.Update(tea.MouseClickMsg{X: x + 3, Y: y + 2, Button: tea.MouseLeft})

		i := 0
		for b.Loop() {
			i++
			m.Update(tea.MouseMotionMsg{X: x + 5 + i%(cols-10), Y: y + 5 + i/3%(rows-10), Button: tea.MouseLeft})
			_ = m.View()
		}

		if !m.term.selecting {
			b.Fatal("nothing selected")
		}
	})
}

// BenchmarkStreamHover moves the pointer over the session's text, its paths
// and URLs under it now and then.
func BenchmarkStreamHover(b *testing.B) {
	eachSize(b, func(b *testing.B, m *Model, _, rows int) {
		b.Helper()

		x, y := m.mainX(), m.mainY()

		i := 0
		for b.Loop() {
			i++
			m.Update(tea.MouseMotionMsg{X: x + 5 + i%60, Y: y + i/7%(rows-10)})
			_ = m.View()
		}
	})
}

// BenchmarkStreamFind is a turn of a session with its find widget open on a
// word every eighth line of the scrollback has: the screen, then the text
// searched again.
func BenchmarkStreamFind(b *testing.B) {
	eachSize(b, func(b *testing.B, m *Model, cols, rows int) {
		b.Helper()

		press(m, "ctrl+f")
		press(m, "s", "t", "e", "p")

		var all []string
		for n := range streamKeep + 64 + rows {
			all = append(all, strings.TrimRight(ansi.Strip(agentLine(n, cols)), " "))
		}

		texts := make([][]string, 64)
		for i := range texts {
			texts[i] = strings.Split(strings.Join(all[i:i+streamKeep+rows], "\n"), "\n")
		}

		i := 0
		next := turns(64, func(i int) proto.Screen { return agentScreen(streamKeep+i, i, cols, rows, agentLine) })

		for b.Loop() {
			i++

			stream(m, "s1", next())
			m.Update(termTextMsg{t: &m.term, id: "s1", seq: m.term.find.seq, lines: texts[i%64]})
			_ = m.View()
		}

		if len(m.term.find.hits) < 600 {
			b.Fatalf("%d hits", len(m.term.find.hits))
		}
	})
}

// BenchmarkStreamImage is an app drawing pictures, a browser: the screen's
// placeholder cells stay, a frame of 100 KB comes with each.
func BenchmarkStreamImage(b *testing.B) {
	eachSize(b, func(b *testing.B, m *Model, cols, rows int) {
		b.Helper()

		m.kitty.on, m.kitty.cell = true, [2]int{8, 16}

		img := fileImage{id: 16, cols: min(cols, placeholderCells), rows: rows}
		data := make([]byte, 75<<10)

		next := turns(8, func(int) proto.Screen {
			scr := agentScreen(0, 0, cols, rows, agentLine)
			scr.Lines, scr.AltScreen = img.cells(cols, rows), true
			scr.Graphics = kittyTransmit(img, data)

			return scr
		})

		for b.Loop() {
			stream(m, "s1", next())
		}
	})
}

// BenchmarkStreamResize drags the window's edge: a size, then the screen
// reflowed to it.
func BenchmarkStreamResize(b *testing.B) {
	eachSize(b, func(b *testing.B, m *Model, cols, rows int) {
		b.Helper()

		w, h := m.w, m.h
		next := turns(8, func(i int) proto.Screen { return agentScreen(0, 0, cols-i, rows, agentLine) })

		i := 0
		for b.Loop() {
			i++
			m.term.fetching = false
			m.Update(tea.WindowSizeMsg{Width: w - i%8, Height: h})
			_ = m.View()
			land(m, "s1", next())
		}
	})
}
