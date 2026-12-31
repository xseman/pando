package ui

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/proto"
)

// workEnv picks the work account in usageModel.
var workEnv = []string{"CLAUDE_CONFIG_DIR=/home/u/.claude-work"}

// bodyY is the screen row holding s.
func bodyY(t *testing.T, m *Model, s string) int {
	t.Helper()

	i := slices.IndexFunc(strings.Split(checkWidths(t, m), "\n"), func(l string) bool { return strings.Contains(l, s) })
	if i < 0 {
		t.Fatalf("no %q", s)
	}

	return i
}

// usageModel is a test model with usage on and three accounts measured: two
// of claude, the default active and work's limits stale, and codex's one.
func usageModel(t *testing.T) *Model {
	t.Helper()

	m := testModelSized(t, 120, 30)
	m.st.Settings.Usage, m.st.Settings.Switch, m.st.Settings.SwitchAt = true, "notify", 95
	m.st.Agents["claude"], m.st.Agents["codex"] = []string{"claude"}, []string{"codex"}
	m.st.Seen = map[string][][]string{"claude": {workEnv}}

	soon := time.Now().Add(50*time.Hour + 30*time.Minute)
	m.usage = proto.Usage{Accounts: []proto.Account{
		{Agent: "claude", Name: "default", Plan: "Max 5x", Limits: []proto.Limit{
			{Window: "5h", Percent: 40, Resets: soon},
			{Window: "7d", Percent: 96, Resets: soon},
			{Window: "7d", Model: "Fable", Percent: 18, Resets: soon},
		}},
		{Agent: "claude", Name: ".claude-work", Env: workEnv, Plan: "Team 5x", Note: "paused: its sign-in lapsed", Limits: []proto.Limit{{Window: "7d", Percent: 30, Resets: soon}}},
		{Agent: "codex", Name: "default", Plan: "Free", Limits: []proto.Limit{{Window: "30d", Percent: 0, Resets: soon}}},
	}}

	return m
}

// TestUsagePage holds what the page draws and does: an account's name over
// its plan beside a line per window, 5h over 7d, the meters, shares and resets
// lined up, a model's own limit a ┃ on the window it shares with a legend
// under the accounts, why an account's limits are not current under them, and
// ● new sessions at the active one. The cursor goes account by account and
// takes its every row, and ⏎ makes one the account new sessions start with.
func TestUsagePage(t *testing.T) {
	m := usageModel(t)
	m.usage.Accounts = append(m.usage.Accounts, proto.Account{Agent: "grok", Name: "default", Note: "signed out"})
	m.usage.Accounts[0].Checked = time.Now().Add(-90 * time.Second)
	m.viewToTab(viewUsage, m.cur, sideInto)

	out := checkWidths(t, m)
	lines := strings.Split(out, "\n")
	line := func(want string) string { // inside the group's frame, its sides are not the meter's ticks
		return ansi.Cut(lines[bodyY(t, m, want)], m.mainX(), m.mainX()+m.mainW())
	}
	at := func(want, sub string) int {
		before, _, _ := strings.Cut(line(want), sub)
		return ansi.StringWidth(before)
	}

	for want, on := range map[string]string{
		" 40% ": "default", " 96% ": "Max 5x", " 30% ": ".claude-work", "Team 5x": "paused · its sign-in lapsed",
		"✳ Claude": "Claude ───", "◎ ChatGPT": "codex ───", "◆ Grok": "Grok ───",
	} {
		if !strings.Contains(line(want), on) {
			t.Fatalf("no %q beside %q:\n%s", on, want, out)
		}
	}

	if !strings.Contains(out, "updated 1 minute ago") || !strings.Contains(out, "┃ is the limit of a single model") || strings.Contains(out, " 18% ") ||
		!strings.Contains(line(" 40% "), "● ") || strings.Contains(line(" 30% "), "● ") {
		t.Fatalf("the page:\n%s", out)
	}

	if at(" 40% ", "━") != at(" 30% ", "━") || at(" 40% ", "%") != at(" 0% ", "%") || at(" 40% ", "2d 2h") != at(" 96% ", "2d 2h") || strings.Count(line(" 96% "), "┃") != 1 {
		t.Fatalf("the columns do not line up:\n%s", out)
	}

	press(m, "up") // no further than the first

	view := strings.Split(m.View().Content, "\n")
	for want, on := range map[string]bool{" 40% ": true, " 96% ": true, " 30% ": false} {
		if l := view[bodyY(t, m, want)]; strings.Contains(l, bgParams(pal.selBg)) != on {
			t.Fatalf("%q selected is not %v: %q", want, on, l)
		}
	}

	press(m, "down", "enter")

	if !slices.Equal(m.st.Active["claude"], workEnv) {
		t.Fatalf("active %v", m.st.Active)
	}

	// An agent's only account has nothing to pick.
	m.us.sel = accountKey(m.usage.Accounts[2])
	press(m, "enter")

	if _, set := m.st.Active["codex"]; set {
		t.Fatalf("codex made active: %v", m.st.Active)
	}

	press(m, "a")

	if m.st.Settings.Switch != "auto" || !strings.Contains(checkWidths(t, m), "switches automatically") {
		t.Fatalf("profile_switch %q", m.st.Settings.Switch)
	}

	clickBody(m, bodyY(t, m, " 40% "))

	if m.us.sel != accountKey(m.usage.Accounts[0]) {
		t.Fatalf("a click selects %q", m.us.sel)
	}

	m.usage.Accounts = nil

	if out := checkWidths(t, m); !strings.Contains(out, "No plan limits known") {
		t.Fatalf("with no account:\n%s", out)
	}
}

// clickBody is a left click in the main area, on screen row y.
func clickBody(m *Model, y int) {
	m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: m.mainX() + 6, Y: y})
}

// TestUsageWidths holds the page in any editor: the meters grow with it up to
// usMeter cells, and in a narrow one the mark of new sessions gives up its
// words before the meters go under usMeterWide, then the names go over the
// limits, whole.
func TestUsageWidths(t *testing.T) {
	m := usageModel(t)

	for w, want := range map[int]int{200: usMeter, 108: usMeter, 80: usMeterWide, 60: 13, 44: 14, sideW: 10} {
		rows, cw := m.us.rows(m, w)

		lines := make([]string, len(rows))

		for i, r := range rows {
			if n := segsWidth(r.left) + segsWidth(r.right); n > w {
				t.Fatalf("a row of %d cells in %d: %q", n, w, segsText(r.left))
			}

			lines[i] = segsText(r.left)
		}

		text := strings.Join(lines, "\n")
		line := lines[ifElse(w < 60, 2, 1)] // under its account's name in the narrowest
		meter := strings.Count(line, "━") + strings.Count(line, "─") + strings.Count(line, "╾")

		if cw > w || meter < want || strings.Contains(text, "● new sessions") != (w >= 80) {
			t.Fatalf("in %d cells the page takes %d, its meter %d:\n%s", w, cw, meter, text)
		}
	}

	m.us.rows(m, 24) // no room for a meter, and a model's tick to put on it
}

// TestUsageOpens: the limits in the status bar show Usage in the panel over
// the session, and a second click or esc puts the panel and the keyboard back.
func TestUsageOpens(t *testing.T) {
	m := usageModel(t)
	m.showView(viewAgents)
	m.sess, m.preview = m.sessions[0].ID, false

	for _, leave := range []func(){
		func() { clickStatus(m, "week 96%") },
		func() { press(m, "esc") },
	} {
		clickStatus(m, "week 96%")

		if !m.focused(viewUsage) || !m.showsSession() {
			t.Fatalf("a click on the limits shows view %d, focus %d", m.side, m.focus)
		}

		leave()

		if !m.showsSession() || m.focus != onSide || m.side != viewAgents || len(m.editors) != 0 {
			t.Fatalf("left on %q, session %v, focus %d", m.pv.kind, m.showsSession(), m.focus)
		}
	}

	listed := func() bool {
		return slices.ContainsFunc(m.viewItems(), func(it item) bool { return it.label == "Open Usage" })
	}

	if !listed() {
		t.Fatal("not in the palette")
	}

	m.st.Settings.Usage = false

	if chip, _ := m.usageChip(); chip != nil || listed() {
		t.Fatalf("with usage off: a chip %+v, in the palette %v", chip, listed())
	}
}

// TestUsageChip holds the status bar: each window of the account new
// sessions start with, and with an offer the profile with room, which a
// click makes the active one.
func TestUsageChip(t *testing.T) {
	m := usageModel(t)
	bar := func() string {
		status, _ := m.statusLine(m.w)
		return ansi.Strip(status)
	}

	if got := bar(); !strings.Contains(got, " 5h 40%   week 96% ") || strings.Contains(got, "use ") {
		t.Fatalf("status %q", got)
	}

	m.onUsage(proto.Usage{Accounts: m.usage.Accounts, Offer: map[string][]string{"claude": workEnv}})

	if got := bar(); !strings.Contains(got, " 5h 40%   week 96%   use .claude-work ") {
		t.Fatalf("status with an offer %q", got)
	}

	clickStatus(m, "use .claude-work")

	if got := bar(); !slices.Equal(m.st.Active["claude"], workEnv) || !strings.Contains(got, " week 30% ") || strings.Contains(got, "96%") {
		t.Fatalf("active %v, status %q", m.st.Active, got)
	}

	// A profile dropped from the config since: sessions start on the default,
	// and the chip and the page say so.
	m.st.Active["claude"] = []string{"CLAUDE_CONFIG_DIR=/gone"}

	if got := bar(); !strings.Contains(got, " 5h 40%   week 96% ") || !m.active(m.usage.Accounts[0]) {
		t.Fatalf("status with a profile gone %q", got)
	}
}

// TestProfileRoom holds the menus that name a profile: each says how spent it
// is, a new session's opens on the active one, a session's move on the one it
// runs in.
func TestProfileRoom(t *testing.T) {
	m := usageModel(t)
	m.st.Active = map[string][]string{"claude": workEnv}
	_ = m.drop(m.startMenu(m.ws, "claude", nil))

	// A profile is Usage's block: its name over its plan beside a row per
	// window, 5h over 7d, the meters and shares lined up, Fable's own limit
	// a ┃ on the 7d meter, a dashed rule between two profiles. Work says why its
	// limits are stale under the last ones, and ● marks the active one.
	x, y, w, h, _ := m.modal.rect(m)
	lines := strings.Split(checkWidths(t, m), "\n")[y+1 : y+h-1]

	for i, l := range lines {
		lines[i] = ansi.Cut(l, x+1, x+w-1)
	}

	cell := func(s, sub string) int {
		before, _, _ := strings.Cut(s, sub)
		return ansi.StringWidth(before)
	}

	h5, d7, gap, work, plan, paused := lines[0], lines[1], lines[2], lines[3], lines[4], lines[5]
	if len(lines) != 6 || !strings.Contains(h5, "default  5h ") || !strings.Contains(h5, " 40%    2d 2h") ||
		!strings.Contains(d7, "Max 5x   7d ━") || !strings.Contains(d7, " 96%    2d 2h") || strings.Count(d7, "┃") != 1 ||
		cell(h5, "━") != cell(d7, "━") || cell(h5, "%") != cell(d7, "%") ||
		strings.Trim(gap, " ╌") != "" || !strings.Contains(gap, "╌") ||
		!strings.Contains(work, "● work     7d ━") || !strings.Contains(work, " 30%") ||
		strings.TrimSpace(plan) != "Team 5x" || strings.TrimSpace(paused) != "paused" {
		t.Fatalf("the profiles' blocks:\n%s", strings.Join(lines, "\n"))
	}

	// Both of work's rows are its own: the cursor on it, they are drawn
	// selected, and a click on its plan's row picks it.
	md := m.modal
	if sel := md.l.sel; md.disp[sel].label != "work" || !md.disp[sel+1].part || md.owner(sel+1) != sel {
		t.Fatalf("work's plan row is not part of it: %+v", md.disp)
	}

	// A profile with no config of its own spends the default's plan.
	m.st.ResumeEnv = map[string][]string{"claude": {"CLAUDE_CONFIG_DIR"}}

	if a, ok := m.spends("claude", []string{"ANTHROPIC_MODEL=x"}); !ok || a.Name != "default" {
		t.Fatalf("a profile on the default's sign-in spends %+v", a)
	}

	if a, ok := m.spends("claude", []string{"CLAUDE_CONFIG_DIR=/elsewhere"}); ok {
		t.Fatalf("a config nothing is known of spends %+v", a)
	}

	m.modal = nil
	m.st.ResumeID = map[string][]string{"claude": {"claude", "--resume", "{id}"}}
	m.sessions[0].Conversation = &proto.Conversation{Agent: "claude", ID: "c1", Env: workEnv}
	m.sessions[0].Program = "claude" // claude in its shell: the tree lists it

	id := m.sessions[0].ID
	m.moveProfile(id)

	// It opens on the profile the session is in; picking that one moves nothing.
	opened := func() bool {
		return m.modal != nil && slices.Equal(itemLabels(m.modal.items), []string{"default", "work"}) && m.modal.items[1].lead && !m.modal.items[0].lead
	}

	if !opened() || m.modal.items[1].run(m) != nil || m.modal.items[0].run(m) == nil {
		t.Fatalf("move menu %+v", m.modal)
	}

	// The session's row menu moves it too.
	m.modal = nil
	m.ag.l.sel = slices.IndexFunc(m.ag.rows(m), func(r agRow) bool { return r.kind == agSession && r.s.ID == id })
	offered := func() int {
		return slices.IndexFunc(m.ag.items(m), func(it item) bool { return it.label == "Move to Profile…" })
	}

	at := offered()
	if at < 0 {
		t.Fatal("a movable session's menu has no Move to Profile")
	}

	m.ag.items(m)[at].run(m)

	if !opened() {
		t.Fatalf("the row's Move to Profile opened %+v", m.modal)
	}

	// A profile is told by all it sets, not by its config alone: one that
	// sets no config is not the default, and a session in it can go there.
	m.st.Settings.Profiles = map[string]map[string][]string{"claude": {"fast": {"ANTHROPIC_MODEL=x"}}}
	m.st.ResumeEnv = map[string][]string{"claude": {"CLAUDE_CONFIG_DIR"}}
	m.sessions[0].Env = []string{"TERM=x", "ANTHROPIC_MODEL=x"}
	m.sessions[0].Conversation = &proto.Conversation{Agent: "claude", ID: "c1"}
	m.moveProfile(id)

	if got := itemLabels(m.modal.items); !slices.Equal(got, []string{"default", "fast", "work"}) || !m.modal.items[1].lead || m.modal.items[0].lead {
		t.Fatalf("from fast the menu offers %q", got)
	}

	m.modal = nil
	m.sessions[0].Conversation = nil

	m.moveProfile(id)

	if m.modal != nil || m.canMove(m.session(id)) {
		t.Fatal("a session with no conversation known can be moved")
	}

	if offered() >= 0 {
		t.Fatal("an unmovable session's menu offers Move to Profile")
	}
}

// TestHostProfiles: a host's session names and moves to the profiles its own
// machine has, never this one's.
func TestHostProfiles(t *testing.T) {
	m := usageModel(t)
	m.st.Active = map[string][]string{"claude": nil}
	m.st.ResumeID = map[string][]string{"claude": {"claude", "--resume", "{id}"}}
	m.st.ResumeEnv = map[string][]string{"claude": {"CLAUDE_CONFIG_DIR"}}

	rocket := []string{"CLAUDE_CONFIG_DIR=/home/b/.claude-rocket"}
	s := m.sessions[0]
	s.ID, s.Workspace, s.Program = "box:s9", "box:/home/b/p", "claude"
	s.Conversation = &proto.Conversation{Agent: "claude", ID: "c9", Env: rocket}
	m.sessions = append(m.sessions, s)
	m.hosts = []proto.Host{{Name: "box", State: "connected"}}

	if m.canMove(&s) {
		t.Fatal("a host's session moves to a profile of this machine")
	}

	m.Update(hostsMsg{{Name: "box", State: "connected", Accounts: []proto.Account{
		{Agent: "claude", Name: "default", Plan: "Max 5x", Limits: []proto.Limit{{Window: "5h", Percent: 61}}},
		{Agent: "claude", Name: "boost", Env: rocket},
		{Agent: "codex", Name: "default"},
	}}})

	if got := m.harnessOf(&s); got != "claude · boost" {
		t.Fatalf("its tip says %q, not the host's name of its profile", got)
	}

	m.moveProfile(s.ID)

	if m.modal == nil || !slices.Equal(itemLabels(m.modal.items), []string{"default", "boost"}) || !m.modal.items[1].lead {
		t.Fatalf("the picker offers %+v", m.modal)
	}

	if v := ansi.Strip(m.View().Content); !strings.Contains(v, "Max 5x") || !strings.Contains(v, " 61%") {
		t.Fatalf("the picker does not show how spent the host's account is:\n%s", v)
	}

	checkWidths(t, m)
}

func TestUntil(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)

	for d, want := range map[time.Duration]string{
		76 * time.Hour:                 "3d 4h",
		130 * time.Minute:              "2h 10m",
		45*time.Minute + 59e9:          "45m",
		-time.Minute:                   "0m",
		24*time.Hour - time.Nanosecond: "23h 59m",
	} {
		if got := until(now.Add(d), now); got != want {
			t.Errorf("until %v = %q, want %q", d, got, want)
		}
	}

	if got := until(time.Time{}, now); got != "" {
		t.Errorf("no reset reads %q", got)
	}
}

func TestLimitMeter(t *testing.T) {
	for _, c := range []struct {
		got, want string
	}{
		{segsText(limitMeter(8, 0, nil, dim)), "────────"},
		{segsText(limitMeter(8, 2, nil, dim)), "╾───────"}, // any use shows
		{segsText(limitMeter(8, 50, nil, dim)), "━━━━────"},
		{segsText(limitMeter(8, 60, nil, dim)), "━━━━╾───"},
		{segsText(limitMeter(8, 100, nil, dim)), "━━━━━━━━"},
		{segsText(limitMeter(0, 50, nil, dim)), ""},
	} {
		if c.got != c.want {
			t.Errorf("meter %q, want %q", c.got, c.want)
		}
	}

	// A tick is a ┃ colored as its own share is, one at 0% none.
	ticked := limitMeter(8, 25, []proto.Limit{{Percent: 100}, {Percent: 0}, {Percent: 50}}, dim)
	if segsText(ticked) != "━━──┃──┃" || ticked[1].st.fg != dim.fg || ticked[2].st.fg != pal.indentGuide || ticked[7].st.fg != pal.errc || ticked[4].st.fg != plain.fg {
		t.Errorf("ticks %q", segsText(ticked))
	}

	// The used part takes the warning and the error color near the end; the
	// rest stays faint.
	low, high := limitMeter(8, 25, nil, dim), limitMeter(8, 96, nil, dim)
	if low[0].st.fg != dim.fg || low[1].st.fg != pal.indentGuide || high[0].st.fg != pal.errc {
		t.Errorf("meter colors %v %v, full %v", low[0].st.fg, low[1].st.fg, high[0].st.fg)
	}
}

// TestRoomWindows holds the picker's columns, a window each, and what a
// window's meter shows: the limit every model draws from, else the fullest
// of the models' own, agy's groups, the others its ticks.
func TestRoomWindows(t *testing.T) {
	groups := []proto.Limit{{Window: "5h", Pool: "Gemini", Percent: 12}, {Window: "5h", Pool: "Claude and GPT", Percent: 81}, {Window: "7d", Pool: "Gemini", Percent: 30}}

	if got := roomWindows([]proto.Account{{Limits: groups}, {Limits: []proto.Limit{{Window: "1mo"}}}}); !slices.Equal(got, []string{"5h", "7d", "1mo"}) {
		t.Fatalf("windows %q", got)
	}

	shown, ticks := windowLimit(groups, "5h")
	if shown.Pool != "Claude and GPT" || len(ticks) != 1 || ticks[0].Pool != "Gemini" {
		t.Fatalf("5h shows %+v, ticks %+v", shown, ticks)
	}

	if shown, _ := windowLimit(groups, "1mo"); shown != (proto.Limit{}) {
		t.Fatal("a window with no limit shows one")
	}
}

// segsText is the text of segments, their styles dropped.
func segsText(ss []seg) string {
	var b strings.Builder
	for _, s := range ss {
		b.WriteString(s.s)
	}

	return b.String()
}

// TestUsageTickTip is the mouse on a line with a model's ┃: whose limit it is.
func TestUsageTickTip(t *testing.T) {
	m := usageModel(t)
	m.viewToTab(viewUsage, m.cur, sideInto)

	m.Update(tea.MouseMotionMsg{X: m.mainX() + 10, Y: bodyY(t, m, " 96% ")})
	m.View()

	if want := "┃ Fable's Own 7d Limit  18%"; m.tip != want {
		t.Fatalf("the weekly line says %q, want %q", m.tip, want)
	}
}

// TestSessionTip: the tip of a session's row says what it runs on, then the
// limits of the profile it runs in, not of the active one, and why they are
// not current. An agent typed into a shell says no profile: it can be in any.
func TestSessionTip(t *testing.T) {
	m := usageModel(t)
	claude := func(env []string) *proto.Conversation {
		return &proto.Conversation{Agent: "claude", ID: "c1", Env: env}
	}

	for name, c := range map[string]struct {
		s     proto.Session
		named string
		want  []string
	}{
		"default": {
			s: proto.Session{SessionSpec: proto.SessionSpec{Conversation: claude(nil)}, Model: "claude-opus-5-6", Effort: "medium"},
			want: []string{
				"claude-opus-5-6 · medium",
				"",
				"default              Max 5x",
				"5h ━━━━──────  40%    2d 2h",
				"7d ━┃━━━━━━━╾  96%    2d 2h",
			},
		},
		"stale, under a cut name": {
			s:     proto.Session{SessionSpec: proto.SessionSpec{Conversation: claude(workEnv)}, Model: "claude-opus-5-6", Effort: "medium"},
			named: "a name the row has no room for",
			want: []string{
				"a name the row has no room for",
				"claude-opus-5-6 · medium",
				"",
				"work · paused          Team 5x",
				"7d ━━━───────  30%       2d 2h",
			},
		},
		"codex": {
			s: proto.Session{SessionSpec: proto.SessionSpec{Agent: "codex"}, Program: "codex", Model: "gpt-5.5", Effort: "high"},
			want: []string{
				"codex · gpt-5.5 · high",
				"",
				"default                 Free",
				"30d ──────────   0%    2d 2h",
			},
		},
		"codex in a shell": {
			s:    proto.Session{SessionSpec: proto.SessionSpec{Agent: "shell"}, Program: "codex", Model: "gpt-5.5", Effort: "high"},
			want: []string{"codex · gpt-5.5 · high"},
		},
		"no limits known": {
			s:    proto.Session{SessionSpec: proto.SessionSpec{Conversation: claude([]string{"CLAUDE_CONFIG_DIR=/x/.claude-new"})}},
			want: []string{"claude", "new"},
		},
		"shell": {
			s:    proto.Session{SessionSpec: proto.SessionSpec{Agent: "bash"}, Program: "bash"},
			want: []string{""},
		},
	} {
		got := strings.Split(ansi.Strip(m.sessionTip(&c.s, c.named)), "\n")
		for i := range got {
			got[i] = strings.TrimRight(got[i], " ")
		}

		if !slices.Equal(got, c.want) {
			t.Errorf("%s:\n%s\nwant:\n%s", name, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
		}
	}
}

// TestSessionTipOver: a session's tip leaves the rows under its own to the
// pointer, unless there is no room over it.
func TestSessionTipOver(t *testing.T) {
	m := usageModel(t)
	m.side = viewAgents

	s := m.sessions[0]
	s.Program, s.Conversation = "claude", &proto.Conversation{Agent: "claude", ID: "c1"}
	m.sessions = nil

	for i := range 12 {
		s.ID, s.Name = fmt.Sprintf("s%d", i), fmt.Sprintf("tab%d", i)
		m.sessions = append(m.sessions, s)
	}

	y := func(name string) int { return bodyY(t, m, name+" ") }

	for name, over := range map[string]bool{"tab0": false, "tab9": true} {
		at := y(name)
		m.Update(tea.MouseMotionMsg{X: 8, Y: at})
		elapse(m, tipDelay)

		if tip := y("Max 5x"); (tip < at) != over {
			t.Errorf("%s on row %d has its tip on row %d:\n%s", name, at, tip, checkWidths(t, m))
		}

		m.Update(tea.MouseMotionMsg{X: m.w - 5, Y: 10})
	}
}

// TestRowButtons: the row under the pointer has buttons, a session's flag and
// the profile it runs in, and a project's pin. At rest there is none but the
// flag of a flagged session whose state hides it, a session asleep keeps its
// profile to itself, and nothing else on the row moves.
func TestRowButtons(t *testing.T) {
	m := usageModel(t)
	m.st.ResumeID = map[string][]string{"claude": {"claude", "--resume", "{id}"}}
	m.side, m.st.Width = viewAgents, 47

	s := &m.sessions[0]
	s.Conversation, s.Program, s.Name = &proto.Conversation{Agent: "claude", ID: "c1", Env: workEnv}, "claude", "mine"
	s.Env, m.profileOn = append(s.Env, workEnv...), nil
	id := s.ID

	at := func(kind int) int {
		return slices.IndexFunc(m.ag.rows(m), func(r agRow) bool { return r.kind == kind })
	}
	y := func(kind int) int { return m.bodyTop(viewAgents) + at(kind) }
	line := func(kind int) string {
		rc := m.sideRect()
		return ansi.Cut(strings.Split(checkWidths(t, m), "\n")[y(kind)], rc.x, rc.x+rc.w)
	}
	column := func(l, word string) int { return ansi.StringWidth(l[:max(strings.LastIndex(l, word), 0)]) }

	off := func() { m.Update(tea.MouseMotionMsg{X: m.w - 5, Y: 10}) }
	over := func(kind int, word string) int { // the pointer on word in kind's row
		m.Update(tea.MouseMotionMsg{X: 3, Y: y(kind)})
		x := m.sideRect().x + column(line(kind), word)
		m.Update(tea.MouseMotionMsg{X: x, Y: y(kind)})
		line(kind)

		return x
	}

	off()

	rest := line(agSession)
	if strings.ContainsAny(rest, "⇆◇") || !strings.Contains(rest, " work ") || strings.Contains(line(agProject), "○") {
		t.Fatalf("at rest there is no button: %q, %q", rest, line(agProject))
	}

	x := over(agSession, "work")
	if l := line(agSession); column(l, "work") != column(rest, "work") || column(l, "idle") != column(rest, "idle") || !strings.Contains(l, "⇆ work") || m.tip != "Move to Profile…" {
		t.Fatalf("the button stands where the profile does: %q, then %q, tip %q", rest, l, m.tip)
	}

	click(m, x, y(agSession), tea.MouseLeft)

	if m.modal == nil || !m.modal.items[1].lead || m.modal.x != x-1 || m.modal.y != y(agSession)+1 {
		t.Fatalf("a click opens the profiles under it: %+v", m.modal)
	}

	m.modal = nil

	x = over(agSession, "◇")
	if m.tip != "Flag to Come Back To  f" {
		t.Fatalf("the flag's tip: %q in %q", m.tip, line(agSession))
	}

	click(m, x, y(agSession), tea.MouseLeft)

	if l := line(agSession); !m.session(id).Flagged || strings.Contains(l, "◇") || column(l, "◆") != x-m.sideRect().x || m.tip != "Remove Flag  f" {
		t.Fatalf("a click flags the session: %q, tip %q", l, m.tip)
	}

	for _, status := range []string{"running", "blocked"} { // a state that hides the flag's own
		m.session(id).Status = status

		over(agSession, status[:1])
		hover := line(agSession)

		off()

		if l := line(agSession); !strings.Contains(l, "◆") || column(l, "◆") != column(hover, "◆") {
			t.Fatalf("%s, its flag shows at rest, where the button is: %q, then %q", status, l, hover)
		}
	}

	m.session(id).Status = "idle"
	x = over(agSession, "◆")
	click(m, x, y(agSession), tea.MouseLeft)

	if m.session(id).Flagged || !strings.Contains(line(agSession), "◇") {
		t.Fatalf("a second one takes the flag off: %q", line(agSession))
	}

	s = m.session(id)
	s.Status = "asleep"

	off()

	if l := line(agSession); strings.Contains(l, "work") {
		t.Fatalf("a session asleep says its profile: %q", l)
	}

	x = over(agProject, "○")
	if !strings.HasPrefix(m.tip, "Pin Project") {
		t.Fatalf("the pin's tip: %q in %q", m.tip, line(agProject))
	}

	click(m, x, y(agProject), tea.MouseLeft)

	if len(m.st.Pinned) != 1 || !strings.Contains(line(agProject), "⊙") {
		t.Fatalf("a click pins the project: %v, %q", m.st.Pinned, line(agProject))
	}

	// A narrow row keeps its name: the profile is only its icon.
	m.st.Width = 24
	m.Update(tea.MouseMotionMsg{X: 3, Y: y(agSession)})

	if l := line(agSession); strings.Contains(l, "work") || !strings.Contains(l, "mine") {
		t.Fatalf("a narrow row: %q", l)
	}
}

// TestMoveProjectProfile: a project's heading moves every session awake in it,
// its worktrees' too, to one profile. One asleep and one already there stay.
func TestMoveProjectProfile(t *testing.T) {
	m := usageModel(t)
	m.st.ResumeID = map[string][]string{"claude": {"claude", "--resume", "{id}"}}
	m.side, m.st.Width = viewAgents, 47

	project := m.st.Projects[0]
	feat := filepath.Join(t.TempDir(), "feat")
	m.wss = []proto.Workspace{{Path: project, Project: project, Branch: "main", Main: true}, {Path: feat, Project: project, Branch: "feat"}}

	in := func(ws, id, status string, env []string) proto.Session {
		s := agentIn(ws, id, status)
		s.Agent, s.Program, s.Env = "claude", "claude", env
		s.Conversation = &proto.Conversation{Agent: "claude", ID: "c-" + id, Env: env}

		return s
	}
	m.sessions = []proto.Session{
		in(project, "a", "idle", nil),
		in(feat, "b", "running", nil),
		in(project, "c", "asleep", nil),
		in(project, "d", "idle", workEnv),
	}
	m.profileOn = nil

	m.ag.l.sel = 0

	at := slices.IndexFunc(m.ag.items(m), func(it item) bool { return it.label == "Move Sessions to Profile…" })
	if at < 0 {
		t.Fatalf("the project's menu: %q", itemLabels(m.ag.items(m)))
	}

	// The button does what the menu does.
	y := m.bodyTop(viewAgents)
	m.Update(tea.MouseMotionMsg{X: 3, Y: y})

	rc := m.sideRect()
	l := ansi.Cut(strings.Split(checkWidths(t, m), "\n")[y], rc.x, rc.x+rc.w)

	before, _, ok := strings.Cut(l, "⇆")
	if !ok {
		t.Fatalf("no button on the heading: %q", l)
	}

	click(m, rc.x+ansi.StringWidth(before), y, tea.MouseLeft)

	if m.modal == nil || m.modal.title != "Move 3 Sessions to Profile (1 working)" || !slices.Equal(itemLabels(m.modal.items), []string{"default", "work"}) {
		t.Fatalf("the picker: %+v", m.modal)
	}

	checkWidths(t, m)

	// A flash and a call for each session that moves.
	for i, want := range []int{1 + 1, 1 + 2} {
		msg, ok := m.modal.items[i].run(m)().(tea.BatchMsg)
		if !ok || len(msg) != want {
			t.Fatalf("%s: %d commands, want %d", m.modal.items[i].label, len(msg), want)
		}
	}

	// One that began to work under the picker stays, and a profile named as the
	// default is one of its own.
	m.st.Settings.Profiles = map[string]map[string][]string{"claude": {"default": {"CLAUDE_CONFIG_DIR=/named"}}}
	m.profileOn = nil
	_ = m.moveProfiles([]string{"a", "b", "d"})
	picker := m.modal.items
	m.session("a").Status = "running"

	for i, want := range []int{1 + 1, 1 + 2, 1 + 1} { // the default: d; the one named so: b and d; work: b
		if msg, ok := picker[i].run(m)().(tea.BatchMsg); !ok || len(msg) != want {
			t.Fatalf("%s: %d commands, want %d", picker[i].label, len(msg), want)
		}
	}

	m.modal = nil
	m.sessions = m.sessions[2:3]
	m.ag.laid = nil

	if ls := itemLabels(m.ag.items(m)); slices.Contains(ls, "Move Sessions to Profile…") {
		t.Fatalf("a project with none awake offers the move: %q", ls)
	}
}

// TestStartButtons: under the pointer a project and a worktree start a session,
// a new one or one that resumes, a project's in its checkout, folded too; a row
// short of cells keeps its name and drops the buttons.
func TestStartButtons(t *testing.T) {
	m := usageModel(t)
	m.st.Agents = map[string][]string{"claude": {"sh"}, "codex": {"sh"}} // installed on CI too
	m.st.ResumeID = map[string][]string{"claude": {"claude", "--resume", "{id}"}, "codex": {"codex", "resume", "{id}"}}
	m.side, m.st.Width = viewAgents, 47
	project := m.st.Projects[0]
	feat := filepath.Join(t.TempDir(), "feat")
	m.wss = []proto.Workspace{{Path: project, Project: project, Branch: "main", Main: true}, {Path: feat, Project: project, Branch: "feat"}}
	m.sessions = []proto.Session{agentIn(project, "a", "idle"), agentIn(feat, "b", "idle")}

	line := func(kind int) (int, string) { // kind's row under the pointer
		y := m.bodyTop(viewAgents) + slices.IndexFunc(m.ag.rows(m), func(r agRow) bool { return r.kind == kind })
		m.Update(tea.MouseMotionMsg{X: 3, Y: y})
		rc := m.sideRect()

		return y, ansi.Cut(strings.Split(checkWidths(t, m), "\n")[y], rc.x, rc.x+rc.w)
	}
	pick := func(kind int, button string) string { // the title of what a click on button opens
		m.modal = nil
		y, l := line(kind)

		before, _, ok := strings.Cut(l, button)
		if !ok {
			t.Fatalf("no %s in %q", button, l)
		}

		click(m, m.sideRect().x+ansi.StringWidth(before), y, tea.MouseLeft)

		if m.modal == nil {
			t.Fatalf("%s in %q opened nothing", button, l)
		}

		return m.modal.title
	}

	name := filepath.Base(project)
	want := func(kind int, button, title string) {
		t.Helper()

		if got := pick(kind, button); got != title {
			t.Fatalf("%s opened %q, want %q", button, got, title)
		}
	}

	want(agProject, "+", "") // asks which worktree first
	want(agProject, "↺", "Resume in "+name)

	want(agWorkspace, "+", "New session in feat")
	want(agWorkspace, "↺", "Resume in feat")

	m.modal = nil
	m.ag.collapsed = map[string]bool{project: true}

	want(agProject, "↺", "Resume in "+name)

	m.modal, m.ag.collapsed = nil, nil
	m.st.Width = 24
	m.wss[1].Branch = "a-branch-with-a-long-name"

	if _, l := line(agWorkspace); strings.Contains(l, "+") || !strings.Contains(l, "a-branch-with") {
		t.Fatalf("a narrow row: %q", l)
	}
}

// TestProfileShown: a session off its agent's default says which profile it
// runs in, in its row; one on the default says nothing.
func TestProfileShown(t *testing.T) {
	m := usageModel(t)
	s := &m.sessions[0]
	s.Conversation, s.Program = &proto.Conversation{Agent: "claude", ID: "c1"}, "claude" // claude in its shell: the tree lists it
	s.Name = "mine"                                                                      // apart from the harness's own name
	m.sess = s.ID

	if got := m.profileOf(s); got != "" {
		t.Fatalf("on the default it says %q", got)
	}

	if got := m.harnessOf(s); got != "claude · default" {
		t.Fatalf("on the default its tip says %q", got)
	}

	s.Env, m.profileOn = append(s.Env, workEnv...), nil // as a sessions message does
	m.side, m.st.Width = viewAgents, 47

	if got := m.profileOf(s); got != "work" {
		t.Fatalf("in a config no profile names it says %q", got)
	}

	if got := m.harnessOf(s); got != "claude · work" {
		t.Fatalf("its tip says %q", got)
	}

	line := func(name string) string { // the panel's row, the tab names the session too
		rc := m.sideRect()

		for _, l := range strings.Split(ansi.Strip(m.View().Content), "\n")[m.bodyTop(viewAgents):] {
			if l = ansi.Cut(l, rc.x, rc.x+rc.w); strings.Contains(l, name) {
				return l
			}
		}

		return ""
	}

	other := *s
	other.ID, other.Name, other.Env = "s2", "other", nil
	third := *s
	third.ID, third.Name = "s3", "third"
	m.sessions, m.profileOn = append(m.sessions, other, third), nil

	if !strings.Contains(line("mine"), " work ") || !strings.Contains(line("third"), " work ") ||
		strings.Contains(line("other"), "default") || strings.Contains(line("other"), "work") {
		t.Fatalf("the rows say %q, %q and %q", line("mine"), line("third"), line("other"))
	}

	// The profiles end in one column, whatever stands after them.
	end := func(l string) int { return ansi.StringWidth(l[:strings.LastIndex(l, " work")]) }
	if a, b := end(line("mine")), end(line("third")); a != b {
		t.Fatalf("one profile ends at %d, the other at %d", a, b)
	}

	// A column a profile would leave a name too little room in goes without
	// it: the tip says it.
	m.st.Width = 24

	if l := line("third"); l == "" || strings.Contains(l, "work") {
		t.Fatalf("a narrow column keeps the profile: %q", l)
	}

	s = &m.sessions[0]

	m.st.Settings.Profiles, m.profileOn = map[string]map[string][]string{"claude": {"work": workEnv}}, nil

	if got := m.profileOf(s); got != "work" {
		t.Fatalf("in profile work it says %q", got)
	}

	checkWidths(t, m)
}

// TestUsageLines holds an account's lines: its pools, as agy's groups, a block
// each under its name after the plan's own, windows shortest first, a model's
// own limit a tick on the line of its window or, with none, a line under the
// model's name.
func TestUsageLines(t *testing.T) {
	a := proto.Account{Limits: []proto.Limit{
		{Window: "5h", Pool: "Gemini"},
		{Window: "7d", Pool: "Gemini"},
		{Window: "5h", Pool: "Claude and GPT"},
		{Window: "7d", Model: "Fable"},
		{Window: "5h", Model: "Opus"},
		{Window: "5h"},
	}}

	var got []string

	for _, l := range accountLimits(a) {
		got = append(got, l.head+l.lim.Window+strings.Repeat("┃", len(l.ticks)))
	}

	if want := []string{"5h┃", "Fable", "7d", "Gemini", "5h", "7d", "Claude and GPT", "5h"}; !slices.Equal(got, want) {
		t.Fatalf("lines %q, want %q", got, want)
	}

	// The names take no column: the meters stay where they are without a pool,
	// and line up.
	m := usageModel(t)
	bare := m.us.cols([]usAccount{{limits: accountLimits(m.usage.Accounts[0])}}, 60)

	if named := m.us.cols([]usAccount{{limits: accountLimits(a)}}, 60); named != bare {
		t.Fatalf("columns with pools %+v, without %+v", named, bare)
	}

	m.usage.Accounts = append(m.usage.Accounts, proto.Account{Agent: "agy", Name: "default", Plan: "Starter", Limits: []proto.Limit{
		{Window: "5h", Pool: "Gemini", Percent: 12}, {Window: "7d", Pool: "Gemini", Percent: 31}, {Window: "5h", Pool: "Claude and GPT", Percent: 82},
	}})
	m.viewToTab(viewUsage, m.cur, sideInto)

	out := checkWidths(t, m)
	lines := strings.Split(out, "\n")
	at := func(want string) int {
		before, _, _ := strings.Cut(lines[bodyY(t, m, want)], "━")
		return ansi.StringWidth(before)
	}

	if strings.Count(out, "Gemini") != 1 || at(" 12% ") != at(" 40% ") || at(" 31% ") != at(" 82% ") || at(" 12% ") != at(" 82% ") {
		t.Fatalf("a pool's lines:\n%s", out)
	}
}

// TestUsageMoves holds the page's order: the daemon's, whatever a reset, until
// a profile moves among its agent's or a group among the groups, by key or
// by drag. Nothing leaves its group.
func TestUsageMoves(t *testing.T) {
	m := usageModel(t)
	m.usage.Accounts[2].Limits[0].Resets = time.Now().Add(time.Minute)
	m.viewToTab(viewUsage, m.cur, sideInto)
	checkWidths(t, m)

	order := func(what, want string) {
		t.Helper()

		var got []string
		for _, a := range m.usage.Accounts {
			got = append(got, a.Agent+":"+a.Name)
		}

		if s := strings.Join(got, " "); s != want {
			t.Fatalf("%s: %s, want %s", what, s, want)
		}
	}
	drag := func(from, to string) {
		x := m.mainX() + 6
		m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: bodyY(t, m, from)})

		y := bodyY(t, m, to)
		m.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: y})
		checkWidths(t, m)
		m.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
		checkWidths(t, m)

		if m.drag != nil {
			t.Fatalf("still held: %+v", m.drag)
		}
	}

	order("as the daemon has them", "claude:default claude:.claude-work codex:default")
	press(m, "alt+down")
	order("alt+down", "claude:.claude-work claude:default codex:default")
	press(m, "alt+down")
	order("no further than its group", "claude:.claude-work claude:default codex:default")
	press(m, "alt+shift+down")
	order("alt+shift+down", "codex:default claude:.claude-work claude:default")

	drag(" 40% ", " 30% ")
	order("a profile dragged up", "codex:default claude:default claude:.claude-work")
	drag(" 40% ", " 0% ")
	order("a profile over another group", "codex:default claude:default claude:.claude-work")
	drag("✳ Claude", " 0% ")
	order("a group by its heading", "claude:default claude:.claude-work codex:default")
	drag(" 0% ", " 40% ")
	order("a group by its only account", "codex:default claude:default claude:.claude-work")
	drag(" 0% ", " 40% ")
	order("over the next one's upper half it stays", "codex:default claude:default claude:.claude-work")
	drag(" 0% ", " 30% ")
	order("over its lower half it goes below", "claude:default claude:.claude-work codex:default")
	drag(" 0% ", " 40% ")

	if m.us.sel != accountKey(m.usage.Accounts[0]) {
		t.Fatalf("the one dragged is selected, not %q", m.us.sel)
	}

	// A refresh can take the group a drag holds.
	x := m.mainX() + 6
	m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: bodyY(t, m, "◎ ChatGPT")})
	m.usage.Accounts = m.usage.Accounts[1:]
	m.View()
	y := bodyY(t, m, " 30% ")
	m.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: y})
	checkWidths(t, m)
	m.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
	order("the held group gone", "claude:default claude:.claude-work")
}

// TestUsageDragMark holds what a drag in Usage shows, as one in Sessions does:
// no row moves until the release, what is held fades where it is and its name
// rides the pointer, and the line where it would land turns the accent.
func TestUsageDragMark(t *testing.T) {
	m := usageModel(t)
	m.viewToTab(viewUsage, m.cur, sideInto)

	x := m.mainX() + 6
	before := strings.Split(checkWidths(t, m), "\n")
	hold := func(from, to string) (lines []string, at int) {
		t.Helper()
		m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: bodyY(t, m, from)})

		at = slices.IndexFunc(before, func(l string) bool { return strings.Contains(l, to) })
		m.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: at})
		checkWidths(t, m)

		return strings.Split(m.View().Content, "\n"), at
	}
	drop := func() { m.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: 0, Y: 0}) } // off the page: nothing moves
	accent := fgParams(pal.accent) + "m─"

	lines, at := hold(" 40% ", "Team 5x") // the first profile over the second's lower half
	if !strings.Contains(ansi.Strip(lines[at-4]), "╎   default") || !strings.Contains(ansi.Strip(lines[at-3]), "╎   Max 5x") {
		t.Fatalf("the held profile fades where it is:\n%s", ansi.Strip(strings.Join(lines, "\n")))
	}

	if !strings.Contains(ansi.Strip(lines[at+1]), "▎default") || !strings.Contains(lines[at+1], accent) {
		t.Fatalf("its name rides the pointer, over the mark under the second: %q", lines[at+1])
	}

	drop()

	lines, at = hold(" 30% ", " 40% ") // the second over the first's upper half
	if !strings.Contains(lines[at-1], accent) || !strings.Contains(ansi.Strip(lines[at-1]), "✳ Claude") {
		t.Fatalf("the group's heading is the mark over its first: %q", lines[at-1])
	}

	drop()

	lines, at = hold("✳ Claude", " 0% ") // a group over the last one's upper half: its own place
	if strings.Contains(strings.Join(lines[:at+3], ""), accent) || !strings.Contains(ansi.Strip(lines[at+1]), "▎Claude") {
		t.Fatalf("no mark for the group's own place:\n%s", ansi.Strip(strings.Join(lines, "\n")))
	}

	drop()

	if got := m.usage.Accounts[0].Name + m.usage.Accounts[1].Name; got != "default.claude-work" || m.drag != nil {
		t.Fatalf("let go off the page it stays: %q, %+v", got, m.drag)
	}

	m.usage.Accounts[0].Limits = m.usage.Accounts[0].Limits[:2] // no tick, so no legend under the last block

	before = strings.Split(checkWidths(t, m), "\n")
	if lines, at = hold("✳ Claude", "    Free"); !strings.Contains(lines[at], ulParams(pal.accent)) {
		t.Fatalf("past the last, its last row is ruled: %q", lines[at])
	}
}

// TestWindowSpan holds the order Usage's windows go in: shortest first, a
// name it does not read last.
func TestWindowSpan(t *testing.T) {
	wins := []string{"limit", "30d", "7d", "1mo", "45m", "5h"}
	slices.SortStableFunc(wins, func(x, y string) int { return cmp.Compare(windowSpan(x), windowSpan(y)) })

	if want := []string{"45m", "5h", "7d", "30d", "1mo", "limit"}; !slices.Equal(wins, want) {
		t.Fatalf("windows %q, want %q", wins, want)
	}
}

// TestUsageNarrowKeepsWindows: short of room the accounts' names are cut, and
// whose limit and which window it is stays readable.
func TestUsageNarrowKeepsWindows(t *testing.T) {
	m := usageModel(t)
	soon := time.Now().Add(50 * time.Hour)
	m.usage.Accounts = append(m.usage.Accounts, proto.Account{Agent: "agy", Name: "a-long-account-name", Plan: "Pro", Limits: []proto.Limit{
		{Pool: "Claude and GPT", Window: "5h", Percent: 3, Resets: soon}, {Pool: "Claude and GPT", Window: "1mo", Percent: 4, Resets: soon},
	}})
	m.viewToTab(viewUsage, m.cur, sideInto)

	for w := 80; w <= 130; w++ {
		m.st.Width = sideW
		m.Update(tea.WindowSizeMsg{Width: w, Height: 40})

		out := checkWidths(t, m)

		for want, window := range map[string]string{" 40% ": " 5h ", " 96% ": " 7d ", " 30% ": " 7d ", "  3% ": " 5h ", "  4% ": " 1mo "} {
			if line := strings.Split(out, "\n")[bodyY(t, m, want)]; !strings.Contains(line, window) {
				t.Fatalf("%d wide: no%s in %q", w, window, line)
			}
		}

		if !strings.Contains(out, "Claude and GPT") {
			t.Fatalf("%d wide: the pool has no name:\n%s", w, out)
		}
	}
}
