package ui

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/xseman/pando/internal/proto"
)

// TestFrameTerminals drives sessions and shells on screen through random
// screens, keys and moves of the pointer among everything else the window
// does, and checks each frame, its cursor included, against one drawn whole:
// one given again though something changed, a row put into the last frame in
// the wrong place, or a part drawn from an old state would differ.
func TestFrameTerminals(t *testing.T) {
	for _, graphemes := range []bool{false, true} {
		for seed := range uint64(3) {
			t.Run(fmt.Sprintf("graphemes=%v/%d", graphemes, seed), func(t *testing.T) {
				frameTerminals(t, graphemes, seed)
			})
		}
	}
}

func frameTerminals(t *testing.T, graphemes bool, seed uint64) {
	t.Helper()

	defer func(g time.Duration) { motionGap = g }(motionGap)

	motionGap = 0
	m := testModelSized(t, 160, 40)
	m.graphemes = graphemes

	drainInputs(m)

	base := m.sessions[0]
	for i := range 2 {
		s := base
		s.ID, s.Agent = fmt.Sprint("c", i), "claude"
		m.sessions = append(m.sessions, s)
	}

	m.sessions = append(m.sessions, termSession(m.ws, "t1"))
	m.Update(sessionsMsg(slices.Clone(m.sessions)))
	m.Update(focusSessionMsg("s1"))

	rng := rand.New(rand.NewPCG(seed, 5))
	kinds := []func(n, cols int) string{agentLine, agentLine, wideLine, oddLine}
	n, spin, kind := 0, 0, kinds[0]

	terminals := func() []*term { // on screen
		ts := []*term{&m.term}

		for _, p := range m.shownPanes() {
			if p != m.cur {
				ts = append(ts, &p.g.term)
			}
		}

		return append(ts, &m.tv.term)
	}

	answer := func() string {
		ts := terminals()
		tt := ts[rng.IntN(len(ts))]
		id := tt.flight

		if !tt.fetching || id == "" {
			return "nothing asked"
		}

		w, h := max(tt.sized.cols, 20), max(tt.sized.rows, 8)
		scr := agentScreen(n, spin, w, h, kind)
		scr.Scrollback, scr.Pushed = 500, 500+n
		scr.CursorVisible, scr.CursorX, scr.CursorStyle = rng.IntN(9) > 0, rng.IntN(w), rng.IntN(3)
		scr.Mouse = seed == 2

		if rng.IntN(40) == 0 {
			tt.seq++ // a stale answer
			m.Update(screenMsg{id, scr, nil, tt.seq - 1})
			tt.seq--
		}

		m.Update(screenMsg{id, scr, nil, tt.seq})

		return "answer to " + id
	}

	patched, again := 0, 0
	keys := []string{"x", "enter", "esc", "ctrl+j", "ctrl+f", "ctrl+0", "ctrl+shift+e", "ctrl+b", "ctrl+shift+p", "ctrl+shift+f", "ctrl+shift+f", "ctrl+\\", "ctrl+1", "tab", "shift+pgup", "shift+end"}

	for i := range 900 {
		var op string

		x, y := rng.IntN(m.w), rng.IntN(m.h)
		if a := m.area(); rng.IntN(3) > 0 {
			x, y = a.x+rng.IntN(max(a.w, 1)), a.y+rng.IntN(max(a.h, 1))
		}

		switch r := rng.IntN(100); {
		case r < 25:
			ids := []string{"s1", "c0", "c1", "t1"}
			id := ids[rng.IntN(len(ids))]
			op = "event of " + id

			switch rng.IntN(5) {
			case 0:
				n += 1 + rng.IntN(5)
			case 1:
				kind = kinds[rng.IntN(len(kinds))]
			case 2, 3:
				spin++
			}

			m.Update(eventMsg{Kind: "screen", ID: id})

		case r < 60:
			op = answer()

		case r < 70:
			op = fmt.Sprintf("move %d,%d", x, y)
			m.Update(tea.MouseMotionMsg{X: x, Y: y})

		case r < 74:
			steps := []string{fmt.Sprintf("drag from %d,%d", x, y)}
			m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
			m.View()

			for range 1 + rng.IntN(3) {
				x, y = max(x+rng.IntN(20)-10, 0), max(y+rng.IntN(6)-3, 0)
				m.Update(tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft})

				if rng.IntN(2) == 0 {
					m.View()
				}

				if rng.IntN(3) == 0 {
					steps = append(steps, answer())
				}
			}

			op = strings.Join(steps, ", ")

			if d := freshDiff(m, m.View()); d != "" {
				t.Fatalf("step %d (%s): %s", i, op, d)
			}

			m.Update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})

		case r < 79:
			op = "wheel"

			m.Update(tea.MouseWheelMsg{X: x, Y: y, Button: []tea.MouseButton{tea.MouseWheelDown, tea.MouseWheelUp, tea.MouseWheelUp}[rng.IntN(3)]})

		case r < 87:
			op = "key " + keys[0]

			m.Update(keyMsg("x"))

		case r < 91:
			k := keys[rng.IntN(len(keys))]
			op = "key " + k

			m.Update(keyMsg(k))

		case r < 92:
			op = "split"

			m.splitSessions(m.ws)
			m.Update(nil)

		case r < 94:
			id := []string{"s1", "s1", "c0", "c1"}[rng.IntN(4)]
			op = "focus " + id
			m.Update(focusSessionMsg(id))

		case r < 95:
			m.modal = nil
			m.toggleTerminal()
			m.Update(nil)

			op = "terminal"

		case r < 96:
			w, h := 100+20*rng.IntN(8), 24+4*rng.IntN(6)
			op = fmt.Sprintf("size %dx%d", w, h)
			m.Update(tea.WindowSizeMsg{Width: w, Height: h})

		case r < 97:
			op = "status"
			ss := slices.Clone(m.sessions)
			ss[rng.IntN(len(ss))].Status = []string{"running", "idle", "blocked"}[rng.IntN(3)]
			m.Update(sessionsMsg(ss))

		case r < 98:
			op = "tip"
			m.mouseAt = time.Now().Add(-time.Second)
			m.tipOff = m.mouseAt.Add(-time.Second)
			m.Update(tipWakeMsg{})

		case r < 99:
			op = "menu bar"
			m.st.Settings.Menu = []string{"button", menuRow}[rng.IntN(2)]
			m.Update(tea.WindowSizeMsg{Width: m.w, Height: m.h + m.barH})

		default:
			op = "spin"

			m.Update(spinMsg{})
		}

		if m.modal != nil && rng.IntN(3) == 0 {
			m.Update(keyMsg("esc"))
		}

		if rng.IntN(5) == 0 { // Bubble Tea may handle several messages between two frames of a test
			continue
		}

		drawn := m.drawn
		got := m.View()

		switch {
		case drawn != nil && m.drawn == drawn:
			again++
		case m.base == nil:
			patched++
		}

		if d := freshDiff(m, got); d != "" {
			t.Fatalf("step %d (%s): %s", i, op, d)
		}
	}

	t.Logf("%d frames patched, %d given again", patched, again)

	if patched < 20 || again < 100 {
		t.Fatalf("only %d frames patched and %d given again of 900: this tests nothing", patched, again)
	}
}

// TestFrameEscHeld: esc ends a drag and goes on to the session, whose key
// alone draws nothing: what was held is let go in the frame all the same.
func TestFrameEscHeld(t *testing.T) {
	for _, held := range []string{"sash", "scrollbar"} {
		t.Run(held, func(t *testing.T) {
			m := testModelSized(t, 160, 40)
			drainInputs(m)
			m.Update(focusSessionMsg("s1"))
			m.Update(screenMsg{m.term.flight, proto.Screen{Lines: make([]string, m.mainH()), Scrollback: 500, Pushed: 500}, nil, m.term.seq})
			m.View()

			_, c := m.layout()
			at := tea.Mouse{X: c.x, Y: 15, Button: tea.MouseLeft}

			if in := m.inner(); held == "scrollbar" {
				at.X, at.Y = in.x+in.w-1, in.y+in.h-1
			}

			m.Update(tea.MouseMotionMsg{X: at.X, Y: at.Y})
			m.View()
			m.Update(tea.MouseClickMsg(at))
			m.View()

			if m.drag == nil {
				t.Fatal("the press holds nothing")
			}

			press(m, "esc")

			if m.drag != nil {
				t.Fatal("esc lets go")
			}

			if d := freshDiff(m, m.View()); d != "" {
				t.Fatal(d)
			}
		})
	}
}
