package ui

import (
	"cmp"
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
		{Agent: "claude", Name: ".claude-work", Env: workEnv, Plan: "Team 5x", Note: "paused: its sign-in lapsed", Limits: []proto.Limit{{Window: "7d", Percent: 30}}},
		{Agent: "codex", Name: "default", Plan: "Free", Limits: []proto.Limit{{Window: "30d", Percent: 0, Resets: soon}}},
	}}
	m.resize()

	return m
}

// TestUsageView holds what the tab draws and does in a narrow column: under
// a heading, a row per window of each account together, 5h over 7d, a
// model's own allowance a ┃ on the window it shares, a stale account's name in the
// warning color over its last limits, and the active one's in the ok color;
// the cursor goes row by row and takes the account's every row, and ⏎ makes
// one the account new sessions start with.
func TestUsageView(t *testing.T) {
	m := usageModel(t)
	m.showView(viewUsage)

	out := checkWidths(t, m)
	for _, want := range []string{
		"Sessions  Usage", "╌╌╌", " 5h ", " 7d ", " 30d ", "✳ de…", "✳ .c…", "◎ de…", " 40% ", " 96% ", "┃", "2d 2h", " 30% ",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("no %q:\n%s", want, out)
		}
	}

	rows := m.us.rows(m)

	kinds := make([]int, len(rows))
	for i, r := range rows {
		kinds[i] = r.kind
	}

	if want := []int{usHead, usLimit, usLimit, usGap, usLimit, usGap, usLimit}; !slices.Equal(kinds, want) {
		t.Fatalf("rows %v, want %v", kinds, want)
	}

	if len(rows[2].ticks) != 1 || rows[2].ticks[0].Percent != 18 || !rows[6].solo || rows[1].solo || strings.Contains(out, " 18% ") || strings.Contains(out, "lapsed") || strings.Contains(out, "Max 5x") {
		t.Fatalf("7d row %+v, codex %+v, the first %+v, a tick's share, the stale reason or a plan drawn:\n%s", rows[2], rows[6], rows[1], out)
	}

	view := strings.Split(m.View().Content, "\n")
	if work, first := view[bodyY(t, m, "✳ .c…")], view[bodyY(t, m, " 40% ")]; !strings.Contains(work, fgParams(pal.warn)) || !strings.Contains(first, fgParams(pal.ok)) {
		t.Fatalf("the stale name not in the warning color %q, or the active one not in ok %q", work, first)
	}

	if week := strings.Split(out, "\n")[bodyY(t, m, " 96% ")]; !strings.Contains(week, "┃━") || strings.Contains(week, "default") {
		t.Fatalf("the weekly meter: %q", week)
	}

	// The cursor starts on the first account and passes the heading over it.
	press(m, "up")

	if m.us.l.sel != 1 {
		t.Fatalf("cursor on row %d, want the first account", m.us.l.sel)
	}

	// Down goes row by row, the account's 7d first.
	press(m, "down")

	if r := m.us.selected(m); r == nil || r.acct.Name != "default" || r.lim.Window != "7d" {
		t.Fatalf("down selects %+v", r)
	}

	press(m, "down")

	if r := m.us.selected(m); r == nil || r.acct.Name != ".claude-work" {
		t.Fatalf("down selects %+v", r)
	}

	press(m, "enter")

	if !slices.Equal(m.st.Active["claude"], workEnv) {
		t.Fatalf("active %v", m.st.Active)
	}

	// An agent's only account has nothing to pick.
	press(m, "end", "enter")

	if _, set := m.st.Active["codex"]; set {
		t.Fatalf("codex made active: %v", m.st.Active)
	}

	press(m, "a")

	if m.st.Settings.Switch != "auto" || !strings.Contains(checkWidths(t, m), "auto") {
		t.Fatalf("profile_switch %q", m.st.Settings.Switch)
	}

	// A filter keeps the accounts it matches.
	press(m, "ctrl+f", "w", "o", "r", "k")

	if got := m.us.rows(m); len(got) != 2 || got[0].kind != usHead || got[1].acct.Name != ".claude-work" {
		t.Fatalf("filtered rows %+v", got)
	}
}

// TestUsageWide holds the tab in a wide column: ● before the active account's
// name in a column of its own, the meters lined up across the windows, and
// the cursor's account tinted in every row; an account with no limits
// known says why after the windows.
func TestUsageWide(t *testing.T) {
	m := usageModel(t)
	m.usage.Accounts = append(m.usage.Accounts, proto.Account{Agent: "grok", Name: "default", Note: "signed out"})
	m.st.Settings.Right, m.st.Settings.WidthR = proto.Columns{{Views: []string{"agents"}}}, 62
	m.resize()
	m.showView(viewUsage)

	out := checkWidths(t, m)
	lines := strings.Split(out, "\n")
	at := func(want, sub string) int {
		before, _, _ := strings.Cut(lines[bodyY(t, m, want)], sub)
		return ansi.StringWidth(before)
	}

	if !strings.Contains(lines[bodyY(t, m, " 40% ")], "✳ ● default") || !strings.Contains(out, "✳   .claude-work") || !strings.Contains(out, "◎   default") ||
		at(" 40% ", "━") != at(" 30% ", "━") || at(" 40% ", "%") != at(" 0% ", "%") || !strings.Contains(out, "◆   default") || !strings.Contains(out, "signed out") {
		t.Fatalf("the rows:\n%s", out)
	}

	if rows := m.us.rows(m); rows[len(rows)-1].kind != usNote || rows[len(rows)-2].kind != usGap {
		t.Fatalf("no note after a blank: %+v", rows[len(rows)-2:])
	}

	press(m, "down")

	sel, _ := m.rowColors(viewUsage, true, false)
	view := strings.Split(m.View().Content, "\n")

	if h5, d7, work := view[bodyY(t, m, " 40% ")], view[bodyY(t, m, " 96% ")], view[bodyY(t, m, " 30% ")]; !strings.Contains(h5, bgParams(sel)) || !strings.Contains(d7, bgParams(sel)) || strings.Contains(work, bgParams(sel)) {
		t.Fatalf("the selected account's 5h row %q, 7d %q, the other's %q", h5, d7, work)
	}

	// alt+↓ moves the account past the next, and the cursor stays on it.
	press(m, "alt+down")

	if r, rows := m.us.selected(m), m.us.rows(m); r == nil || r.acct.Name != "default" || r.acct.Agent != "claude" || rows[1].acct.Name != ".claude-work" {
		t.Fatalf("after alt+down %+v, rows %+v", r, rows[:4])
	}
}

// TestUsageTabs holds the header: Usage is its second tab while an account is
// known and usage is on, each tab cut to its share in a narrow column, and
// the body goes back to Sessions when the tab goes.
func TestUsageTabs(t *testing.T) {
	m := usageModel(t)

	labels := func(w int) []string {
		var out []string

		end := 0

		for _, tb := range m.headTabs(viewAgents, w) {
			if tb.x < end || tb.x+tb.w > w {
				t.Fatalf("tabs overlap or leave %d cells: %+v", w, m.headTabs(viewAgents, w))
			}

			out, end = append(out, tb.label), tb.x+tb.w+1
		}

		return out
	}

	if got := labels(40); !slices.Equal(got, []string{"Sessions", "Usage"}) {
		t.Fatalf("tabs %q", got)
	}

	if got := labels(13); !slices.Equal(got, []string{"Sessions", "U"}) { // the other by its icon
		t.Fatalf("narrow tabs %q", got)
	}

	if got := labels(8); !slices.Equal(got, []string{"Sess", "U"}) { // narrower, the shown one is cut
		t.Fatalf("narrower tabs %q", got)
	}

	showView(m, viewUsage)

	if !m.shown(viewUsage) || m.shown(viewAgents) {
		t.Fatal("Show Usage does not show it")
	}

	// Gone and back, the tab does not take the column again by itself.
	m.onUsage(proto.Usage{})

	if !m.shown(viewAgents) {
		t.Fatal("no accounts, and Sessions is not back")
	}

	m.onUsage(usageModel(t).usage)

	if m.shown(viewUsage) || len(m.headTabs(viewAgents, 60)) != 2 {
		t.Fatal("the tab came back in front on its own")
	}

	showView(m, viewUsage)

	m.st.Settings.Usage = false

	if !m.shown(viewAgents) || slices.ContainsFunc(m.headTabs(viewAgents, 40), func(tb tab) bool { return tb.v == viewUsage }) {
		t.Fatal("the tab stays with usage off")
	}

	if slices.ContainsFunc(m.viewItems(), func(it item) bool { return it.label == "Show Usage" }) {
		t.Fatal("in the palette with usage off")
	}

	if chip, _, _ := m.usageChip(); chip != nil {
		t.Fatalf("a chip with usage off: %+v", chip)
	}
}

// TestUsageChip holds the status bar: the account new sessions start with
// and its fullest limit, and with an offer the profile with room, which a
// click makes the active one.
func TestUsageChip(t *testing.T) {
	m := usageModel(t)

	status, _ := m.statusLine(m.w)
	if !strings.Contains(ansi.Strip(status), " claude default 96% ") || strings.Contains(ansi.Strip(status), "use ") {
		t.Fatalf("status %q", ansi.Strip(status))
	}

	clickStatus(m, "claude default")

	if !m.shown(viewUsage) {
		t.Fatal("a click does not show the tab")
	}

	m.onUsage(proto.Usage{Accounts: m.usage.Accounts, Offer: map[string][]string{"claude": workEnv}})

	if status, _ = m.statusLine(m.w); !strings.Contains(ansi.Strip(status), " claude default 96% use .claude-work ") {
		t.Fatalf("status with an offer %q", ansi.Strip(status))
	}

	clickStatus(m, "use .claude-work")

	if !slices.Equal(m.st.Active["claude"], workEnv) {
		t.Fatalf("active %v", m.st.Active)
	}

	// A profile dropped from the config since: sessions start on the default,
	// and the chip and the tab say so.
	m.st.Active["claude"] = []string{"CLAUDE_CONFIG_DIR=/gone"}

	if status, _ = m.statusLine(m.w); !strings.Contains(ansi.Strip(status), " claude default 96% ") || !m.active(m.usage.Accounts[0]) {
		t.Fatalf("status with a profile gone %q", ansi.Strip(status))
	}
}

// TestProfileRoom holds the pickers that name a profile: each says how spent
// it is, a new session's opens on the active one, and a session's move lists
// the others.
func TestProfileRoom(t *testing.T) {
	m := usageModel(t)
	m.st.Active = map[string][]string{"claude": workEnv}

	if !m.profilePicker(m.ws, "claude", nil) {
		t.Fatal("no choice of profile")
	}

	items := m.modal.items

	// The footer says what runs where, the settings that tell profiles apart
	// in the accent color.
	if ansi.Strip(items[1].detail) != m.ws+" ❯ "+workEnv[0]+" claude" || !strings.Contains(items[1].detail, fgParams(pal.headerAccent)+"m"+workEnv[0]) {
		t.Fatalf("the work profile's detail %q", items[1].detail)
	}

	v := ansi.Strip(m.View().Content)
	if !strings.Contains(v, "├") || !strings.Contains(v, ansi.Strip(items[1].detail)) {
		t.Fatal("the footer does not say what the selected profile runs")
	}

	// A profile is Usage's block: its name over its plan beside a row per
	// window, 5h over 7d, the meters and shares lined up, Fable's own limit
	// a ┃ on the 7d meter, Usage's dashed rule between two profiles. Work says why its
	// limits are stale over the last ones, and ● marks the active one. The box ends
	// with the last profile's rows.
	lines := strings.Split(v, "\n")
	cell := func(s, sub string) int {
		before, _, _ := strings.Cut(s, sub)
		return ansi.StringWidth(before)
	}

	at := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "default  5h ") })
	if at < 0 || at+6 >= len(lines) {
		t.Fatalf("no default block:\n%s", v)
	}

	top := lines[slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "╭") })]
	box := func(l string) string { return ansi.Cut(l, cell(top, "╭")+1, cell(top, "╮")) } // the line inside the frame

	h5, d7, gap, work, plan, paused, rule := box(lines[at]), box(lines[at+1]), box(lines[at+2]), box(lines[at+3]), box(lines[at+4]), box(lines[at+5]), lines[at+6]
	if !strings.Contains(h5, " 40%    2d 2h") || !strings.Contains(d7, "Max 5x   7d ━") || !strings.Contains(d7, " 96%    2d 2h") || strings.Count(d7, "┃") != 1 ||
		cell(h5, "━") != cell(d7, "━") || cell(h5, "%") != cell(d7, "%") ||
		strings.Trim(gap, " ╌") != "" || !strings.Contains(gap, "╌") ||
		!strings.Contains(work, "● work     7d ━") || !strings.Contains(work, " 30%") || strings.Contains(work, "lapsed") ||
		strings.TrimSpace(plan) != "Team 5x" || strings.TrimSpace(paused) != "paused" || !strings.HasPrefix(strings.TrimSpace(rule), "├") {
		t.Fatalf("the profiles' blocks:\n%s", strings.Join([]string{h5, d7, gap, work, plan, paused, rule}, "\n"))
	}

	// Both of work's rows are its own: the cursor on it, they are drawn
	// selected, and a click on its plan's row picks it.
	md := m.modal
	if sel := md.l.sel; md.disp[sel].label != "work" || !md.disp[sel+1].part || md.owner(sel+1) != sel {
		t.Fatalf("work's plan row is not part of it: %+v", md.disp)
	}

	checkWidths(t, m)

	if items[0].lead || !items[1].lead {
		t.Fatalf("the active profile is not the one selected: %+v", items)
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

	if m.modal == nil || len(m.modal.items) != 1 || m.modal.items[0].label != "default" {
		t.Fatalf("move picker %+v", m.modal)
	}

	// The session's row offers the same profiles on hover, before its flag
	// and its ✕, as a dropdown at the pointer.
	m.modal = nil
	rows := m.ag.rows(m)
	sess := slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agSession && r.s.ID == id })
	w := m.bodyW(viewAgents)

	acts := m.ag.actions(m, rows[sess], w)
	if len(acts) != 3 || acts[0].g != icProfile || acts[1].g != icFlag || acts[2].g != icClose || acts[0].x+acts[0].w != acts[1].x || acts[1].x+acts[1].w != acts[2].x {
		t.Fatalf("a movable session's buttons %+v", acts)
	}

	m.mouseX, m.mouseY = 7, 4
	acts[0].run(m)

	if m.modal == nil || len(m.modal.items) != 1 || m.modal.items[0].label != "default" || m.modal.x != 7 || m.modal.y != 5 {
		t.Fatalf("the row's Move to Profile opened %+v", m.modal)
	}

	// A host's session runs with its own config there: no profile of this
	// machine's is its to move to.
	remote := m.sessions[0]
	remote.ID = "box:" + remote.ID

	if m.canMove(&remote) {
		t.Fatal("a host's session moves to a profile of this machine")
	}

	// A profile is told by all it sets, not by its config alone: one that
	// sets no config is not the default, and a session in it can go there.
	m.st.Settings.Profiles = map[string]map[string][]string{"claude": {"fast": {"ANTHROPIC_MODEL=x"}}}
	m.st.ResumeEnv = map[string][]string{"claude": {"CLAUDE_CONFIG_DIR"}}
	m.sessions[0].Env = []string{"TERM=x", "ANTHROPIC_MODEL=x"}
	m.sessions[0].Conversation = &proto.Conversation{Agent: "claude", ID: "c1"}
	m.moveProfile(id)

	labels := make([]string, len(m.modal.items))
	for i, it := range m.modal.items {
		labels[i] = it.label
	}

	if want := []string{"default", "work"}; !slices.Equal(labels, want) {
		t.Fatalf("from fast the picker offers %q, want %q", labels, want)
	}

	m.modal = nil
	m.sessions[0].Conversation = nil

	m.moveProfile(id)

	if m.modal != nil || m.canMove(m.session(id)) {
		t.Fatal("a session with no conversation known can be moved")
	}

	if acts := m.ag.actions(m, m.ag.rows(m)[sess], w); len(acts) != 2 || acts[0].g != icFlag || acts[1].g != icClose {
		t.Fatalf("an unmovable session's buttons %+v", acts)
	}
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
	} {
		if c.got != c.want {
			t.Errorf("meter %q, want %q", c.got, c.want)
		}
	}

	// A tick is a ┃ colored as its own share is, one at 0% none.
	ticked := limitMeter(8, 25, []proto.Limit{{Percent: 100}, {Percent: 0}, {Percent: 50}}, dim)
	if segsText(ticked) != "━━──┃──┃" || ticked[7].st.GetForeground() != pal.errc || ticked[4].st.GetForeground() != plain.GetForeground() {
		t.Errorf("ticks %q", segsText(ticked))
	}

	// The used part takes the warning and the error color near the end; the
	// rest stays faint.
	low, high := limitMeter(8, 25, nil, dim), limitMeter(8, 96, nil, dim)
	if low[0].st.GetForeground() != dim.GetForeground() || low[7].st.GetForeground() != pal.indentGuide || high[0].st.GetForeground() != pal.errc {
		t.Errorf("meter colors %v %v, full %v", low[0].st.GetForeground(), low[7].st.GetForeground(), high[0].st.GetForeground())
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

// TestHeadTabHover is the mouse over the header's tabs: the rule under the
// one it is on is tinted, at that tab's cells, and the shown one stays as it
// is.
func TestHeadTabHover(t *testing.T) {
	m := usageModel(t)
	m.st.Settings.Right = proto.Columns{{Views: []string{"agents", "search"}, Width: 30}}
	m.resize()

	s := m.colOf(viewAgents)
	rc := m.colRect(s)
	top := bodyY(t, m, "Sessions  Usage")

	for _, tb := range m.headTabs(viewAgents, rc.w) {
		m.Update(tea.MouseMotionMsg{X: rc.x + tb.x, Y: top})

		rule := strings.Split(m.View().Content, "\n")[top+1]
		before, _, hot := strings.Cut(rule, "\x1b["+fgParams(pal.sashHover))

		switch {
		case tb.v == viewAgents && hot:
			t.Fatal("the shown tab lights under the mouse")
		case tb.v != viewAgents && (!hot || ansi.StringWidth(before) != rc.x+tb.x):
			t.Fatalf("%q at %d: tinted %v, after %d cells", tb.label, rc.x+tb.x, hot, ansi.StringWidth(before))
		}

		if want := ifElse(tb.label == viewTitles[tb.v], "", viewTitles[tb.v]); m.tip != want { // an icon alone, named by the tip
			t.Fatalf("%q tips %q", tb.label, m.tip)
		}
	}

	m.Update(tea.MouseMotionMsg{X: rc.x + 1, Y: top + 3})

	if rule := strings.Split(m.View().Content, "\n")[top+1]; strings.Contains(rule, fgParams(pal.sashHover)) {
		t.Fatal("the tint stays once the mouse left the header")
	}
}

// TestUsageUseTip is the mouse on Usage: on an account's name its plan and
// why its limits are stale, on another account's row what ⏎ does, on a meter
// with a model's ┃ its name, and on the active account's row nothing.
func TestUsageUseTip(t *testing.T) {
	m := usageModel(t)
	showView(m, viewUsage)

	s := m.colOf(viewUsage)
	rc := m.colRect(s)
	x0 := rc.x
	right := rc.x + rc.w - 1
	tip := func(x, y int) string {
		m.Update(tea.MouseMotionMsg{X: x, Y: y})
		m.View()

		return m.tip
	}

	work := bodyY(t, m, " 30% ")

	if want := "Start New claude Sessions as .claude-work  ⏎"; tip(right-1, work) != want {
		t.Fatalf("tip %q, want %q", m.tip, want)
	}

	if want := "Team 5x · its sign-in lapsed"; tip(x0+3, work) != want {
		t.Fatalf("the account's name says %q, want %q", m.tip, want)
	}

	if got := tip(right-1, bodyY(t, m, " 40% ")); got != "" {
		t.Fatalf("the active account says %q", got)
	}

	week := bodyY(t, m, " 96% ")
	line := ansi.Strip(strings.Split(m.View().Content, "\n")[week])
	before, _, _ := strings.Cut(line, "┃")

	if want := "┃ Fable's Own 7d Limit  18%"; tip(ansi.StringWidth(before), week) != want {
		t.Fatalf("the weekly meter says %q, want %q", m.tip, want)
	}
}

// TestProfileShown: a session off its agent's default says which profile it
// runs in, in its row and its frame's title; one on the default says nothing.
func TestProfileShown(t *testing.T) {
	m := usageModel(t)
	s := &m.sessions[0]
	s.Conversation, s.Program = &proto.Conversation{Agent: "claude", ID: "c1"}, "claude" // claude in its shell: the tree lists it
	s.Name = "mine"                                                                      // apart from the harness's own name
	m.sess = s.ID

	if got := m.profileOf(s); got != "" || strings.Contains(m.mainTitle(), "claude-work") {
		t.Fatalf("on the default it says %q, title %q", got, m.mainTitle())
	}

	if got := m.harnessOf(s); got != "claude · default" {
		t.Fatalf("on the default its tip says %q", got)
	}

	s.Env, m.profileOn = append(s.Env, workEnv...), nil // as a sessions message does
	m.st.Settings.Right, m.st.Settings.WidthR = proto.Columns{{Views: []string{"agents"}}}, 47
	m.resize()

	if got := m.profileOf(s); got != "work" {
		t.Fatalf("in a config no profile names it says %q", got)
	}

	if got := m.harnessOf(s); got != "claude · work" {
		t.Fatalf("its tip says %q", got)
	}

	if !strings.HasSuffix(m.mainTitle(), " · work") {
		t.Fatalf("title %q", m.mainTitle())
	}

	line := func(name string) string {
		for _, l := range strings.Split(ansi.Strip(m.View().Content), "\n") {
			if strings.Contains(l, name) {
				return l
			}
		}

		return ""
	}
	head := filepath.Base(m.projectOf(m.ws))

	if !strings.Contains(line(head), " work ") || strings.Contains(line("mine"), "work") {
		t.Fatalf("the project's usual profile goes on its heading alone: %q, %q", line(head), line("mine"))
	}

	// Only a session off the usual one says its own, in the heading's column.
	other := *s
	other.ID, other.Name, other.Env = "s2", "other", nil
	third := *s
	third.ID, third.Name = "s3", "third"
	m.sessions, m.profileOn = append(m.sessions, other, third), nil

	if strings.Contains(line("third"), "work") || !strings.Contains(line("other"), " default ") {
		t.Fatalf("the rows say %q and %q", line("third"), line("other"))
	}

	end := func(l, word string) int { return ansi.StringWidth(l[:strings.LastIndex(l, word)+len(word)]) }
	if a, b := end(line(head), " work"), end(line("other"), " default"); a != b {
		t.Fatalf("the heading's profile ends at %d, the session's at %d", a, b)
	}

	// profile_initial, or a column a whole profile would leave a name too
	// little room in, puts its first letter there.
	m.st.Settings.Initial = true

	if l := line("other"); !strings.Contains(l, " d ") || strings.Contains(l, "default") {
		t.Fatalf("profile_initial does not cut the profile to a letter: %q", l)
	}

	m.st.Settings.Initial, m.st.Settings.WidthR = false, 32
	m.resize()

	if l := line("other"); !strings.Contains(l, " d ") || strings.Contains(l, "default") {
		t.Fatalf("a narrow column keeps the whole profile: %q", l)
	}

	s = &m.sessions[0]

	m.st.Settings.Profiles, m.profileOn = map[string]map[string][]string{"claude": {"work": workEnv}}, nil

	if got := m.profileOf(s); got != "work" {
		t.Fatalf("in profile work it says %q", got)
	}

	checkWidths(t, m)
}

// TestUsageDragReorder drags an account among its agent's by any of its
// rows: no row moves while its own fade where they are, a hairline marks the
// drop and its name rides the pointer, the release moves it
// and saves the order, another agent's rows take no drop, and alt+↑↓ moves it
// within its agent.
func TestUsageDragReorder(t *testing.T) {
	m := usageModel(t)
	m.showView(viewUsage)

	cs, _ := m.layout()
	x := cs[m.colOf(viewUsage)].x + 1
	from, to := bodyY(t, m, " 30% "), bodyY(t, m, " 40% ")
	names := func() []string {
		out := make([]string, len(m.usage.Accounts))
		for i, a := range m.usage.Accounts {
			out[i] = a.Agent + ":" + a.Name
		}

		return out
	}
	original := names()

	m.Update(tea.MouseClickMsg{X: x, Y: from, Button: tea.MouseLeft})

	if m.drag == nil || m.drag.kind != dragProfile || m.drag.col != 1 {
		t.Fatalf("a press on an account starts a drag: %+v", m.drag)
	}

	m.Update(tea.MouseMotionMsg{X: x, Y: bodyY(t, m, " 0% "), Button: tea.MouseLeft})

	if m.drag.slot != -1 {
		t.Fatalf("another agent's row takes a drop: %d", m.drag.slot)
	}

	m.Update(tea.MouseMotionMsg{X: x, Y: to, Button: tea.MouseLeft})

	if m.drag.slot != 0 || !slices.Equal(names(), original) || !slices.Equal(m.us.dropSlots(m, m.us.rows(m)), []int{1}) {
		t.Fatalf("the rows stay put while the drop is marked: slot %d, marks %v, %v", m.drag.slot, m.us.dropSlots(m, m.us.rows(m)), names())
	}

	if bodyY(t, m, " 40% ") != to || !strings.Contains(checkWidths(t, m), "▎✳ .claude-work") || !strings.Contains(checkWidths(t, m), "╎") {
		t.Fatalf("no row moves, the held one faded and carried:\n%s", checkWidths(t, m))
	}

	_, cmd := m.Update(tea.MouseReleaseMsg{X: x, Y: to, Button: tea.MouseLeft})
	if want := []string{"claude:.claude-work", "claude:default", "codex:default"}; cmd == nil || m.drag != nil || !slices.Equal(names(), want) {
		t.Fatalf("the release saves the order: cmd %v, drag %+v, %v", cmd != nil, m.drag, names())
	}

	if r := m.us.selected(m); r == nil || r.acct.Name != ".claude-work" {
		t.Fatalf("the moved account stays selected: %+v", r)
	}

	press(m, "alt+up")

	if names()[0] != "claude:.claude-work" {
		t.Fatalf("alt+up past the first: %v", names())
	}

	press(m, "alt+down", "alt+down")

	if !slices.Equal(names(), original) {
		t.Fatalf("alt+down stays among its agent's: %v", names())
	}
}

// TestUsageAgentReorder drags an agent with a single account by its row: the
// release moves its accounts with it and saves the order, the selection
// stays on its account, and alt+↑↓ on an only account or alt+shift+↑↓ on any
// moves its agent.
func TestUsageAgentReorder(t *testing.T) {
	m := usageModel(t)
	m.showView(viewUsage)

	cs, _ := m.layout()
	x := cs[m.colOf(viewUsage)].x + 1
	names := func() []string {
		out := make([]string, len(m.usage.Accounts))
		for i, a := range m.usage.Accounts {
			out[i] = a.Agent + ":" + a.Name
		}

		return out
	}
	original := names()
	codexFirst := []string{"codex:default", "claude:default", "claude:.claude-work"}

	codex := bodyY(t, m, " 0% ")
	m.Update(tea.MouseClickMsg{X: x, Y: codex, Button: tea.MouseLeft})

	if m.drag == nil || m.drag.kind != dragAgent || m.drag.col != 1 {
		t.Fatalf("a press on an only account starts its agent's drag: %+v", m.drag)
	}

	claude := bodyY(t, m, " 30% ")
	m.Update(tea.MouseMotionMsg{X: x, Y: claude, Button: tea.MouseLeft})

	if m.drag.slot != 0 || !slices.Equal(names(), original) || !slices.Equal(m.us.dropSlots(m, m.us.rows(m)), []int{1}) {
		t.Fatalf("the rows stay put while the drop is marked: slot %d, %v", m.drag.slot, names())
	}

	if bodyY(t, m, " 30% ") != claude || !strings.Contains(checkWidths(t, m), "▎◎ Codex") {
		t.Fatalf("no row moves, the agent carried:\n%s", checkWidths(t, m))
	}

	_, cmd := m.Update(tea.MouseReleaseMsg{X: x, Y: claude, Button: tea.MouseLeft})
	if cmd == nil || m.drag != nil || !slices.Equal(names(), codexFirst) {
		t.Fatalf("the release saves the order: cmd %v, drag %+v, %v", cmd != nil, m.drag, names())
	}

	if r := m.us.selected(m); r == nil || r.acct.Agent != "codex" {
		t.Fatalf("the moved agent's account stays selected: %+v", r)
	}

	press(m, "alt+down")

	if !slices.Equal(names(), original) {
		t.Fatalf("alt+down on an only account moves its agent: %v", names())
	}

	press(m, "g", "alt+shift+up")

	if !slices.Equal(names(), original) {
		t.Fatalf("alt+shift+up past the first: %v", names())
	}

	press(m, "alt+shift+down")

	if r := m.us.selected(m); !slices.Equal(names(), codexFirst) || r == nil || r.acct.Name != "default" || r.acct.Agent != "claude" {
		t.Fatalf("alt+shift+down moves the account's agent, the account selected: %v, %+v", names(), r)
	}
}

// TestUsagePools holds an account's pools, as agy's groups: each a block of
// its own after the account's own, named by the pool alone for an agent's
// only account, its meter lined up with every other agent's.
func TestUsagePools(t *testing.T) {
	m := usageModel(t)
	m.usage.Accounts = append(m.usage.Accounts, proto.Account{Agent: "agy", Name: "default", Plan: "Starter", Limits: []proto.Limit{
		{Window: "5h", Pool: "Gemini", Percent: 12}, {Window: "7d", Pool: "Gemini", Percent: 30}, {Window: "5h", Pool: "Claude and GPT", Percent: 82},
	}})
	m.st.Settings.Right, m.st.Settings.WidthR = proto.Columns{{Views: []string{"agents"}}}, 62
	m.resize()
	m.showView(viewUsage)

	lines := strings.Split(checkWidths(t, m), "\n")
	at := func(want, sub string) int {
		before, _, _ := strings.Cut(lines[bodyY(t, m, want)], sub)
		return ansi.StringWidth(before)
	}

	if !strings.Contains(lines[bodyY(t, m, " 12% ")], "✦   Gemini ") || !strings.Contains(lines[bodyY(t, m, " 82% ")], "✦   Claude and GPT ") ||
		at(" 12% ", "━") != at(" 40% ", "━") || at(" 82% ", "%") != at(" 40% ", "%") || strings.Contains(strings.Join(lines, "\n"), "Gemini 5h") {
		t.Fatalf("a pool's rows:\n%s", strings.Join(lines, "\n"))
	}

	if rows := m.us.rows(m); rows[8].pool != "Gemini" || rows[9].pool != "Gemini" || rows[9].lim.Window != "7d" || rows[10].pool != "Claude and GPT" {
		t.Fatalf("the pools' rows %+v", rows)
	}
}

// TestUsageModelRow holds a model's own limit with no row of every model's
// on its window: a row of the account's block, the model named in the name
// column under the account, as the picker draws it, and the account named
// once.
func TestUsageModelRow(t *testing.T) {
	m := usageModel(t)
	m.usage.Accounts[0].Limits = []proto.Limit{{Window: "5h", Percent: 40}, {Window: "7d", Model: "Fable", Percent: 70}}
	m.st.Settings.Right, m.st.Settings.WidthR = proto.Columns{{Views: []string{"agents"}}}, 62
	m.resize()
	m.showView(viewUsage)

	out := checkWidths(t, m)
	if week := strings.Split(out, "\n")[bodyY(t, m, " 70% ")]; !strings.Contains(week, " Fable ") || strings.Contains(week, "default") || strings.Contains(week, "✳") || strings.Count(out, "✳ ● default") != 1 {
		t.Fatalf("the model's row %q:\n%s", week, out)
	}
}

// TestProfileRenamed holds a session's profile by the name Usage gave it,
// the default's too.
func TestProfileRenamed(t *testing.T) {
	m := usageModel(t)
	s := &m.sessions[0]
	s.Conversation, s.Env = &proto.Conversation{Agent: "claude", ID: "c1"}, workEnv
	m.st.Names = map[string]map[string]string{"claude": {workEnv[0]: "stengl", "": "personal"}}

	if got := m.profileOf(s); got != "stengl" {
		t.Fatalf("renamed, it says %q", got)
	}

	s.Env, m.profileOn = nil, nil

	if got := m.harnessOf(s); got != "claude · personal" {
		t.Fatalf("on the renamed default its tip says %q", got)
	}
}

// TestUsualProfile holds the profile a project's heading says: the one most
// of its agent sessions run in, the default where two have as many, nothing
// of a shell's.
func TestUsualProfile(t *testing.T) {
	m := usageModel(t)
	project := m.projectOf(m.ws)
	agent := func(id string, env []string) proto.Session {
		return proto.Session{SessionSpec: proto.SessionSpec{ID: id, Workspace: m.ws, Agent: "claude", Env: env, Conversation: &proto.Conversation{Agent: "claude", ID: id}}}
	}
	shell := proto.Session{SessionSpec: proto.SessionSpec{ID: "sh", Workspace: m.ws, Agent: "shell"}}

	m.sessions = []proto.Session{shell, agent("a", workEnv), agent("b", nil)}
	if got := m.usualProfile(project); got != "" {
		t.Fatalf("one of each, the heading says %q", got)
	}

	m.sessions = append(m.sessions, agent("c", workEnv))
	if got := m.usualProfile(project); got != "work" {
		t.Fatalf("two of three in work, the heading says %q", got)
	}
}

// TestUsageSortByUse holds s's Sort by Most Used: the accounts by their
// fullest limit, the fullest first, the heading saying so, and no reordering
// while sorted.
func TestUsageSortByUse(t *testing.T) {
	m := usageModel(t)
	m.usage.Accounts[0].Limits[0].Percent, m.usage.Accounts[0].Limits[1].Percent = 10, 10 // default's 5h and 7d under work's 30%
	m.showView(viewUsage)
	checkWidths(t, m) // the cursor on the first account

	names := func() (got []string) {
		for _, r := range m.us.rows(m) {
			if r.kind == usLimit && r.lim.Window == "7d" {
				got = append(got, r.acct.Name)
			}
		}

		return got
	}

	if got := names(); !slices.Equal(got, []string{"default", ".claude-work"}) {
		t.Fatalf("7d in profile order %v", got)
	}

	press(m, "down", "down", "s") // on work's 7d row, the second
	choose(t, m, "  Sort by Most Used")

	if got := names(); !slices.Equal(got, []string{".claude-work", "default"}) || !strings.Contains(checkWidths(t, m), "by use") {
		t.Fatalf("7d by use %v", got)
	}

	if r := m.us.selected(m); r == nil || r.acct.Name != ".claude-work" {
		t.Fatalf("the cursor left its account: %+v", r)
	}

	press(m, "alt+down", "alt+shift+down")

	if m.usage.Accounts[1].Name != ".claude-work" || m.usage.Accounts[2].Agent != "codex" {
		t.Fatalf("reordered while sorted: %v", m.usage.Accounts)
	}

	press(m, "s")
	choose(t, m, "  Sort by Profile Order")

	if got := names(); !slices.Equal(got, []string{"default", ".claude-work"}) || strings.Contains(checkWidths(t, m), "by use") {
		t.Fatalf("7d back in profile order %v", got)
	}
}

// TestUsageSortOrders holds the header's sort button and each order it
// offers: the most room first, the account a session ran on last first, and
// the one whose fullest limit resets soonest first, one that does not say
// last; a sort picked again turns around, the profiles' own order does not.
func TestUsageSortOrders(t *testing.T) {
	m := usageModel(t)
	m.usage.Accounts[1].Name = "work"                                // as the daemon names the config, and profileOf the session on it
	m.usage.Accounts[2].Limits[0].Resets = time.Now().Add(time.Hour) // codex's before default's 50h
	m.sessions = []proto.Session{
		{SessionSpec: proto.SessionSpec{ID: "a", Workspace: m.ws, Agent: "claude", Env: workEnv, Conversation: &proto.Conversation{Agent: "claude", ID: "a"}}, Updated: time.Now()},
		{SessionSpec: proto.SessionSpec{ID: "b", Workspace: m.ws, Agent: "codex", Conversation: &proto.Conversation{Agent: "codex", ID: "b"}}, Updated: time.Now().Add(-time.Hour)},
	}
	showView(m, viewUsage)

	order := func() (got []string) {
		for _, r := range m.us.rows(m) {
			if r.inert() || len(got) > 0 && got[len(got)-1] == r.acct.Agent+" "+r.acct.Name {
				continue
			}

			got = append(got, r.acct.Agent+" "+r.acct.Name)
		}

		return got
	}

	s := m.colOf(viewAgents)
	rc := m.colRect(s)
	m.Update(tea.MouseMotionMsg{X: rc.x + 1, Y: m.barH(s)})

	acts := m.headerActions(s, viewUsage, rc.w)
	if len(acts) == 0 || acts[0].tip != "Sort…  s" {
		t.Fatalf("no sort button in Usage's header: %+v", acts)
	}

	for _, tc := range []struct {
		label, word string
		want        []string
	}{
		{"Sort by Most Room", "by room", []string{"codex default", "claude work", "claude default"}},
		{"Sort by Recently Used", "by recent", []string{"claude work", "codex default", "claude default"}},
		{"Sort by Soonest Reset", "by reset", []string{"codex default", "claude default", "claude work"}},
	} {
		acts[0].run(m)
		choose(t, m, "  "+tc.label)

		if got := order(); !slices.Equal(got, tc.want) || !strings.Contains(checkWidths(t, m), tc.word) {
			t.Fatalf("%s: %v, want %v", tc.label, got, tc.want)
		}

		acts[0].run(m)

		if !slices.ContainsFunc(m.modal.disp, func(it item) bool { return it.label == "✓ "+tc.label }) {
			t.Fatalf("%s is not checked: %+v", tc.label, m.modal.disp)
		}

		m.modal = nil
	}

	acts[0].run(m)
	choose(t, m, "✓ Sort by Soonest Reset") // picked again, it turns around

	if got := order(); !slices.Equal(got, []string{"claude work", "claude default", "codex default"}) || !strings.Contains(checkWidths(t, m), "by reset ↑") {
		t.Fatalf("reversed: %v", got)
	}

	acts[0].run(m)
	choose(t, m, "✓ Sort by Soonest Reset ↑")

	if got := order(); !slices.Equal(got, []string{"codex default", "claude default", "claude work"}) || m.st.Settings.USort != "reset" {
		t.Fatalf("turned back: %v %q", got, m.st.Settings.USort)
	}

	acts[0].run(m)
	choose(t, m, "  Sort by Profile Order")
	acts[0].run(m)
	choose(t, m, "✓ Sort by Profile Order")

	if m.st.Settings.USort != "profiles" {
		t.Fatalf("the profiles' own order turned around: %q", m.st.Settings.USort)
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
