package ui

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/xseman/pando/internal/proto"
)

// contForm asks which of the sessions a restart cut off go on.
type contForm struct {
	rows  []proto.Session // as the last list of sessions has them
	cells [][3]string     // what each row says: its session, agent and what it was at
	w     [3]int          // the columns
	on    map[string]bool // what the user ticked or not, by id; any other session is when it was in a turn
	deaf  time.Time       // until then keys and clicks were for what the box came over; zero for a box asked for
	l     list
	h, iw int // the rows in view and the cells inside, as last drawn
}

// cutWords are what Interrupted says a session was at.
var cutWords = map[string]string{"running": "working", "blocked": "waiting for an answer", "shell": "background command"}

// interrupted are the sessions a restart cut off, those that were in a turn
// first.
func (m *Model) interrupted() []proto.Session {
	var ss []proto.Session

	for i := range m.sessions {
		if s := &m.sessions[i]; s.Interrupted != "" && s.Status != "exited" {
			ss = append(ss, *s)
		}
	}

	slices.SortStableFunc(ss, func(a, b proto.Session) int { return b2i(b.CutOff()) - b2i(a.CutOff()) })

	return ss
}

// askContinue opens the box by itself once a restart cut off a turn the user
// was not asked about. An open one gets the sessions as they are now, and
// goes with the last of them, or when another TUI got the answer.
func (m *Model) askContinue() {
	ask := slices.ContainsFunc(m.sessions, func(s proto.Session) bool { return s.CutOff() && !slices.Contains(m.st.Offered, s.ID) })

	if m.modal == nil {
		if ask {
			m.openContinue(time.Now().Add(time.Second))
		}

		return
	}

	f, ok := m.modal.form.(*contForm)
	if !ok {
		return
	}

	f.fill(m)

	if len(f.rows) == 0 || !ask && !f.deaf.IsZero() {
		m.modal = nil
	}
}

// openContinue opens the box, deaf until then.
func (m *Model) openContinue(deaf time.Time) {
	f := &contForm{on: map[string]bool{}, deaf: deaf}
	f.fill(m)

	m.modal = &modal{form: f, x: -1}
}

// fill reads the rows from the sessions listed.
func (f *contForm) fill(m *Model) {
	f.rows, f.cells, f.w = m.interrupted(), nil, [3]int{}

	for _, s := range f.rows {
		name := sessionName(s)
		if s.Name == "" { // its agent's: where it runs tells it from the next
			name = filepath.Base(cmp.Or(m.projectOf(s.Workspace), s.Workspace)) + "/" + name
		}

		if host, _ := proto.SplitHost(s.ID); host != "" {
			name = host + ":" + name
		}

		agent := cmp.Or(s.Program, s.Agent)
		if s.Conversation != nil {
			agent = s.Conversation.Agent
		}

		was := cutWords[s.Interrupted]
		if s.HitLimit != nil {
			was = limitWord(s, time.Now())
		}

		row := [3]string{name, agent, was}
		for i, c := range row {
			f.w[i] = max(f.w[i], strWidth(c))
		}

		f.cells = append(f.cells, row)
	}

	f.l.clamp(len(f.rows), f.h)
}

// ticked reports whether row i is to go on.
func (f *contForm) ticked(i int) bool {
	on, said := f.on[f.rows[i].ID]
	return on || !said && f.rows[i].CutOff()
}

// count is how many rows are ticked.
func (f *contForm) count() int {
	n := 0
	for i := range f.rows {
		n += b2i(f.ticked(i))
	}

	return n
}

// contHints are the keys the buttons do not say, contLater the button that
// leaves.
const (
	contHints = "space tick  a all"
	contLater = " Not Now "
)

// goLabel is the button that tells them, with how many.
func (f *contForm) goLabel() string { return fmt.Sprintf(" Continue (%d) ", f.count()) }

func (f *contForm) size(*Model) (w, h int) {
	w = max(f.w[0]+f.w[1]+f.w[2]+14, strWidth(contHints+contLater+f.goLabel())+7+buttonGap)

	return w, len(f.rows) + 5
}

func (f *contForm) lines(m *Model, w, h int) []string {
	f.iw, f.h = w-2, max(h-5, 0)
	f.l.clamp(len(f.rows), f.h)

	edge := frameOf()
	side := edge.st.Render(frameSide)
	empty := side + blank(f.iw) + side
	out := []string{edge.titled(m, w, "A restart cut off "+plural(len(f.rows), "session"), seg{}), empty}

	for _, l := range f.l.render(f.iw, f.h, len(f.rows), f.row) {
		out = append(out, side+l+side)
	}

	later := plain.Background(pal.mutedButtonBg).Foreground(pal.mutedButtonFg)
	goOn := plain.Background(pal.buttonBg).Foreground(pal.buttonFg)

	if f.count() == 0 {
		goOn = dim.Background(pal.mutedButtonBg)
	}

	keys := append([]seg{sg(" ", plain)}, keySegs(contHints, f.iw)...)
	buttons := row(f.iw, 0, keys, sgOwn(contLater, later), sg(blank(buttonGap), plain), sgOwn(f.goLabel(), goOn), sg(" ", plain))

	return append(out, empty, side+buttons+side, edge.bottom(w))
}

// row draws row i in w cells.
func (f *contForm) row(i, w int) string {
	c := f.cells[i]
	cols := pad(c[0], f.w[0], false) + "   "
	rest := pad(c[1], f.w[1], false) + "   " + c[2]

	return row(w, ifElse(i == f.l.sel, pal.selBg, 0), []seg{
		sg(" [", dim), sg(ifElse(f.ticked(i), "x", " "), plain), sg("] ", dim), sg(cols, plain), sg(rest, dim),
	})
}

func (f *contForm) key(m *Model, k tea.KeyPressMsg) tea.Cmd {
	if time.Now().Before(f.deaf) {
		return nil
	}

	switch s := k.String(); s {
	case "esc", "ctrl+c", "q":
		return f.leave(m)
	case "enter":
		return f.tell(m)
	case "space":
		f.flip(f.l.sel)
	case "a":
		all := f.count() < len(f.rows)
		for _, s := range f.rows {
			f.on[s.ID] = all
		}

	default:
		if d, ok := navDelta(s, len(f.rows), f.h); ok {
			f.l.move(d, len(f.rows), f.h)
		}
	}

	return nil
}

// flip ticks row i, or takes its tick away.
func (f *contForm) flip(i int) { f.on[f.rows[i].ID] = !f.ticked(i) }

func (f *contForm) click(m *Model, r, cx int) tea.Cmd {
	if time.Now().Before(f.deaf) {
		return nil
	}

	goOn := f.iw - 1 - strWidth(f.goLabel())
	later := goOn - buttonGap - strWidth(contLater)

	switch i := f.l.at(r-1, len(f.rows)); {
	case r <= f.h && i >= 0:
		f.l.sel = i
		f.flip(i)

	case r == f.h+2 && cx >= goOn && cx < f.iw-1:
		return f.tell(m)
	case r == f.h+2 && cx >= later && cx < goOn-buttonGap:
		return f.leave(m)
	}

	return nil
}

func (f *contForm) wheel(_, d int) { f.l.wheel(d, len(f.rows), f.h) }

func (f *contForm) paste(tea.PasteMsg) tea.Cmd { return nil }

// tell has the ticked sessions go on, each once its agent is at its prompt.
func (f *contForm) tell(m *Model) tea.Cmd {
	var cmds []tea.Cmd

	for i, s := range f.rows {
		if f.ticked(i) {
			cmds = append(cmds, do("session.continue", map[string]string{"id": s.ID}))
		}
	}

	if len(cmds) == 0 {
		return nil
	}

	note := "continuing " + plural(len(cmds), "session") + "…"

	return tea.Batch(append(cmds, flash(note, false), f.leave(m))...)
}

// leave closes the box, here and in every other TUI, until a restart cuts off
// a session it did not list. ponytail: a host's that this daemon outlives two
// restarts of is asked about after the first alone; the palette has both.
func (f *contForm) leave(m *Model) tea.Cmd {
	m.modal, m.st.Offered = nil, []string{} // not nil: null would keep the list saved before

	for _, s := range f.rows {
		m.st.Offered = append(m.st.Offered, s.ID)
	}

	return do("state.set", map[string]any{"offered": m.st.Offered})
}
