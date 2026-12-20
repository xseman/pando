package ui

import (
	"cmp"
	"fmt"
	"image/color"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/xseman/pando/internal/proto"
)

// usageMsg is the daemon's proto.Usage, read at startup and when the tab
// shows; the daemon pushes it as a `usage` event besides.
type usageMsg proto.Usage

func loadUsage() tea.Cmd {
	return func() tea.Msg {
		var u proto.Usage
		if proto.Call("usage.get", nil, &u) != nil {
			return nil // an older daemon does not know the method
		}

		return usageMsg(u)
	}
}

// refreshUsage has the daemon ask every account's service again; it answers
// with what it has when it asked a moment ago.
func refreshUsage() tea.Cmd {
	return func() tea.Msg {
		var u proto.Usage
		if err := proto.Call("usage.refresh", nil, &u); err != nil {
			return flashMsg{"usage: " + err.Error(), true}
		}

		return usageMsg(u)
	}
}

// hasUsage reports limits to show: usage is on and the daemon knows an
// account. Sessions' header has the Usage tab then, and the status bar its
// chip.
func (m *Model) hasUsage() bool { return m.st.Settings.Usage && len(m.usage.Accounts) > 0 }

// dropUsageTab forgets the Usage tab as Sessions' pick once it is gone:
// coming back later, it would take the column from under the keyboard.
func (m *Model) dropUsageTab() {
	if m.headTab == viewUsage && !m.hasUsage() {
		m.headTab = 0
	}
}

// accountAt is the index in Usage.Accounts of agent's account that env
// picks, the default for none; -1 for no such account.
func (m *Model) accountAt(agent string, env []string) int {
	return slices.IndexFunc(m.usage.Accounts, func(a proto.Account) bool { return a.Agent == agent && slices.Equal(a.Env, env) })
}

// account is agent's account that env picks, the default for none.
func (m *Model) account(agent string, env []string) (proto.Account, bool) {
	i := m.accountAt(agent, env)
	if i < 0 {
		return proto.Account{}, false
	}

	return m.usage.Accounts[i], true
}

// onUsage takes the limits and says a new offer out loud, once: the profile
// new sessions start with is near a limit and another has room.
func (m *Model) onUsage(u proto.Usage) tea.Cmd {
	had := m.usage.Offer
	m.usage = u
	m.dropUsageTab()
	m.us.l.clamp(len(m.us.rows(m)), m.bodyH(viewUsage))

	for _, agent := range slices.Sorted(maps.Keys(u.Offer)) {
		from, known := m.account(agent, m.activeEnv(agent))
		to, ok := m.account(agent, u.Offer[agent])

		if _, old := had[agent]; old || !known || !ok {
			continue
		}

		peak, _ := from.Peak()

		return flash(fmt.Sprintf("%s %s is at %.0f%% of a limit · %s has room", agent, from.Name, peak, to.Name), false)
	}

	return nil
}

// movedProfile says a profile the daemon made active since before, as
// profile_switch "auto" does; one picked here is in m.st already.
func (m *Model) movedProfile(before map[string][]string) tea.Cmd {
	for _, agent := range slices.Sorted(maps.Keys(m.st.Active)) {
		a, ok := m.account(agent, m.st.Active[agent])
		if ok && m.st.Settings.Switch == "auto" && !slices.Equal(before[agent], a.Env) {
			return flash("new "+agent+" sessions start as "+a.Name, false)
		}
	}

	return nil
}

// useProfile makes account a the one new sessions of its agent start with.
func (m *Model) useProfile(a proto.Account) tea.Cmd {
	if m.st.Active == nil {
		m.st.Active = map[string][]string{}
	}

	m.st.Active[a.Agent] = a.Env // optimistic: the daemon sends the state back

	return tea.Batch(
		do("state.set", map[string]any{"active_profile": map[string][]string{a.Agent: a.Env}}),
		flash("new "+a.Agent+" sessions start as "+a.Name, false))
}

// renameProfile asks for the name account a goes by, in Usage, the profile
// picker and on a session's chip, as session.profile takes it; empty gives
// it back the one its config or [profiles] gives it.
func (m *Model) renameProfile(a proto.Account) tea.Cmd {
	m.modal = newPrompt("Rename profile · empty names it by its config", a.Name, func(_ *Model, v string) tea.Cmd {
		names := map[string]map[string]string{a.Agent: {strings.Join(a.Env, " "): v}}

		return do("state.set", map[string]any{"profile_names": names})
	})

	return nil
}

// activeEnv is the profile new sessions of agent start with: State.Active's,
// the default's none once that profile is no account any more, as the daemon
// starts them.
func (m *Model) activeEnv(agent string) []string {
	env := m.st.Active[agent]
	if _, ok := m.account(agent, env); !ok {
		return nil
	}

	return env
}

// active reports whether a is the account new sessions of its agent start with.
func (m *Model) active(a proto.Account) bool { return slices.Equal(m.activeEnv(a.Agent), a.Env) }

// spends is the account a session of agent under env spends: its config's,
// or the default's for a profile with no config of its own. False while
// nothing is known of it.
func (m *Model) spends(agent string, env []string) (proto.Account, bool) {
	a, ok := m.account(agent, env)
	if own := slices.ContainsFunc(env, func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return slices.Contains(m.st.ResumeEnv[agent], k)
	}); !ok && !own { // no config of its own: it runs on the default's sign-in
		a, ok = m.account(agent, nil)
	}

	return a, ok && m.hasUsage()
}

// pickMeter is the meter's cells the profile picker asks room for.
const pickMeter = 30

// roomWindows are the limit windows accounts name, in the order they name
// them: claude's 5h and 7d.
func roomWindows(accounts []proto.Account) []string {
	var out []string

	for _, a := range accounts {
		for _, l := range a.Limits {
			if !slices.Contains(out, l.Window) {
				out = append(out, l.Window)
			}
		}
	}

	return out
}

// windowLimit is what a meter of limits on window shows: the limit every
// model draws from, else the fullest of the pools' and models' own, the
// others as its ticks. The zero limit for a window none of limits is on.
func windowLimit(limits []proto.Limit, window string) (proto.Limit, []proto.Limit) {
	on := slices.DeleteFunc(slices.Clone(limits), func(l proto.Limit) bool { return l.Window != window })
	if len(on) == 0 {
		return proto.Limit{}, nil
	}

	i := slices.IndexFunc(on, func(l proto.Limit) bool { return l.Model == "" && l.Pool == "" })
	if i < 0 {
		i = slices.Index(on, slices.MaxFunc(on, func(x, y proto.Limit) int { return cmp.Compare(x.Percent, y.Percent) }))
	}

	shown := on[i]
	ticks := slices.Delete(on, i, i+1)

	return shown, ticks
}

// roomRows draw account a in a profile picker as Usage's wide layout does:
// its name, marked ● when active, over its plan in nameW cells, beside a row
// per window, its label in labelW cells, a meter of w cells, then the share
// and the reset; why its limits are not current over them, or its word
// under its plan while it has limits last known. Each row is
// its left and its right.
func roomRows(a proto.Account, name string, active bool, nameW, labelW, w int) [][2][]seg {
	word := staleWord(a)
	names := slices.DeleteFunc([]string{name, a.Plan, word}, func(s string) bool { return s == "" })
	now := time.Now()

	var rows [][2][]seg

	if a.Note != "" && word == "" {
		rows = append(rows, [2][]seg{noteSegs(a.Note, labelW+1+w+13)})
	}

	for _, win := range roomWindows([]proto.Account{a}) {
		l, ticks := windowLimit(a.Limits, win)
		rows = append(rows, [2][]seg{
			append([]seg{sg(pad(limitLabel(l), labelW, false)+" ", dim)}, limitMeter(w, l.Percent, ticks, fg(pal.accent))...),
			{sg(fmt.Sprintf("%3.0f%%", l.Percent), levelStyle(l.Percent, plain)), sg(pad(until(l.Resets, now), 9, true), dim)},
		})
	}

	for len(rows) < len(names) {
		rows = append(rows, [2][]seg{})
	}

	for i := range rows {
		mark, text, st := sg("  ", plain), "", dim

		switch {
		case i == 0 && active:
			mark, text, st = sg("● ", fg(pal.ok)), names[0], plain
		case i == 0:
			text, st = names[0], plain
		case i == len(names)-1 && word != "":
			text, st = word, fg(pal.warn)
		case i < len(names):
			text = names[i]
		}

		rows[i][0] = append([]seg{mark, sg(pad(text, nameW, false)+"  ", st)}, rows[i][0]...)
	}

	return rows
}

// noteSegs say why an account's limits are not current in w cells: its word
// ("paused") in the warning color, then what it explains, cut to fit.
func noteSegs(note string, w int) []seg {
	word, why, _ := strings.Cut(note, ": ")
	if why != "" {
		why = " · " + why
	}

	return []seg{sg(word, fg(pal.warn)), sg(pad(why, w-strWidth(word), false), dim)}
}

// until is how long from now until t, as a limit's reset reads: "3d 4h",
// "2h 10m", "45m"; "" for no time.
func until(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}

	left := max(t.Sub(now), 0)
	days, hours, mins := int(left.Hours())/24, int(left.Hours())%24, int(left.Minutes())%60

	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, mins)
	}

	return fmt.Sprintf("%dm", mins)
}

// usageChip is the status bar's account new sessions start with, of the agent
// in view or else the first known: its name and fullest limit, colored as the
// limit nears. With an offer it names the profile with room, and a click
// takes it; else a click shows the tab.
func (m *Model) usageChip() ([]seg, string, func(m *Model) tea.Cmd) {
	if !m.hasUsage() {
		return nil, "", nil
	}

	agent := m.usage.Accounts[0].Agent // unless the session runs an agent with an account
	if s := m.session(m.sess); s != nil {
		for _, name := range []string{s.Program, s.Agent} { // claude started in a shell tab is claude
			if _, ok := m.account(name, nil); ok {
				agent = name

				break
			}
		}
	}

	a, ok := m.account(agent, m.activeEnv(agent))
	peak, known := a.Peak()

	if !ok || !known {
		return nil, "", nil
	}

	st := levelStyle(peak, fg(pal.descFg))
	chip := []seg{sg(fmt.Sprintf(" %s %s %.0f%% ", agent, a.Name, peak), st)}

	to, offered := m.account(agent, m.usage.Offer[agent])
	if _, pending := m.usage.Offer[agent]; !pending || !offered {
		return chip, "Show Usage  9", func(m *Model) tea.Cmd { return m.showView(viewUsage) }
	}

	chip = append(chip, sg("use "+to.Name+" ", fg(pal.headerAccent)))

	return chip, "Start New " + agent + " Sessions as " + to.Name, func(m *Model) tea.Cmd { return m.useProfile(to) }
}

// levelStyle colors a share used: the error color from 90%, the warning from
// 75%, else calm.
func levelStyle(pct float64, calm lipgloss.Style) lipgloss.Style {
	switch {
	case pct >= 90:
		return fg(pal.errc)
	case pct >= 75:
		return fg(pal.warn)
	}

	return calm
}

// usageView is the Usage tab of Sessions: each agent's plan limits by
// sign-in, and which of them new sessions start with. It shows what the
// daemon measured (Model.usage) and asks for nothing itself. w is the width
// it was last drawn in, which picks its layout (lines).
type usageView struct {
	l list
	w int
}

// usWide is the narrowest Usage that marks the active account with ● in a
// column of its own; a narrower one draws its name in the ok color.
const usWide = 50

// usMeter is the fewest cells a narrow Usage leaves its meters, cutting the
// names for them.
const usMeter = 5

const (
	usHead  = iota // the heading: "by use" and "auto" while on
	usLimit        // an account's limit on a window
	usNote         // an account with no limits known, and why
	usGap          // the rule between two accounts
)

// usRow is a row of the view. acct is the account it is about; solo marks an
// agent with one account, which has nothing to pick. pool and lim are the
// limit a row draws, ticks the models' own allowances on its window.
type usRow struct {
	kind  int
	acct  proto.Account
	solo  bool
	pool  string
	lim   proto.Limit
	ticks []proto.Limit
}

// agentNames are the agents as their makers call them.
var agentNames = map[string]string{"claude": "Claude Code", "codex": "Codex", "agy": "Antigravity", "copilot": "Copilot", "grok": "Grok"}

// agentMark is the mark that tells an agent's rows apart, and a blank after
// it: Claude Code's in its own orange, Antigravity's in Google's blue.
func agentMark(agent string) seg {
	switch agent {
	case "claude":
		return sg("✳ ", fg(hex("#d97757")))
	case "codex":
		return sg("◎ ", dim)
	case "agy":
		return sg("✦ ", fg(hex("#4285f4")))
	case "copilot":
		return sg("⬡ ", dim)
	case "grok":
		return sg("◆ ", dim)
	}

	return sg("· ", dim)
}

// inert reports a row the cursor passes over: a heading or a blank.
func (r usRow) inert() bool { return r.kind == usHead || r.kind == usGap }

// label is what the name column says on r: its account's name, a pool's
// after it, or the pool alone for an agent's only account, and the model
// after both when the limit is that model's alone.
func (r usRow) label() string {
	name := r.acct.Name

	switch {
	case r.pool != "" && r.solo:
		name = r.pool
	case r.pool != "":
		name += " " + r.pool
	}

	return strings.TrimSuffix(name+" "+r.lim.Model, " ")
}

// rowName is what the name column says on rows[i]: the label on the first
// row of its block, an account's pool's limits, which gets the agent's mark;
// on the others a model's own limit names the model where the row above is
// not its, as the picker's "Fable 7d" under the account, else nothing.
func rowName(rows []usRow, i int) (string, bool) {
	r, p := rows[i], i-1

	switch {
	case p < 0 || rows[p].inert() || !sameAccount(rows[p].acct, r.acct) || rows[p].pool != r.pool:
		return r.label(), true
	case r.lim.Model != rows[p].lim.Model:
		return r.lim.Model, false
	}

	return "", false
}

// staleWord is the word of a's note ("paused") while a still shows the limits
// last known, which colors its name; "" otherwise.
func staleWord(a proto.Account) string {
	if len(a.Limits) == 0 {
		return ""
	}

	word, _, _ := strings.Cut(a.Note, ":")

	return word
}

// staleTip says why a's limits are not current and how old they are.
func staleTip(a proto.Account) string {
	word, why, _ := strings.Cut(a.Note, ": ")

	return strings.TrimSuffix(cmp.Or(why, word)+" · measured "+ago(a.Checked), " · measured ")
}

// accountTip is what the mouse on an account's name says: its plan, and why
// its limits are not current.
func accountTip(a proto.Account) string {
	tip := a.Plan
	if staleWord(a) != "" {
		tip = strings.TrimPrefix(tip+" · "+staleTip(a), " · ")
	}

	return tip
}

// pools are the blocks of a's limits: the plan's own, then each pool in the
// order its limits come.
func pools(a proto.Account) []string {
	out := []string{""}

	for _, l := range a.Limits {
		if !slices.Contains(out, l.Pool) {
			out = append(out, l.Pool)
		}
	}

	return out
}

// rows are each account's limits together, as the profile picker draws
// them: in Usage.Accounts' order, or as usage_sort sorts them
// (accountOrder), a block per pool, the plan's own first, and in it a row per
// window, shortest first, under a heading that says the sort and the
// switch. A model's own allowance is a tick on the row of its window it
// shares, else a row of its own. The accounts with no limits known follow,
// each saying why; a dashed rule goes between two accounts. A filter keeps the
// accounts it matches.
func (v *usageView) rows(m *Model) []usRow {
	q := strings.ToLower(m.query(viewUsage))
	count := map[string]int{}

	var shown []proto.Account

	for _, a := range m.usage.Accounts {
		count[a.Agent]++

		if q == "" || strings.Contains(strings.ToLower(a.Agent+" "+agentNames[a.Agent]+" "+a.Name+" "+a.Plan), q) {
			shown = append(shown, a)
		}
	}

	if order := m.accountOrder(); order != nil {
		slices.SortStableFunc(shown, order)
	}

	// The heading is there with no flag to say too: a drop before the first
	// account marks the row above it.
	out := []usRow{{kind: usHead}}

	wins := roomWindows(shown)
	slices.SortStableFunc(wins, func(x, y string) int { return cmp.Compare(windowSpan(x), windowSpan(y)) })

	for _, a := range shown {
		if len(a.Limits) > 0 && len(out) > 1 {
			out = append(out, usRow{kind: usGap})
		}

		for _, pool := range pools(a) {
			block := len(out)

			for _, win := range wins {
				for _, l := range a.Limits {
					if l.Window != win || l.Pool != pool {
						continue
					}

					shared := slices.IndexFunc(out[block:], func(r usRow) bool { return r.lim.Window == win && r.lim.Model == "" })
					if l.Model != "" && shared >= 0 {
						out[block+shared].ticks = append(out[block+shared].ticks, l)
						continue
					}

					out = append(out, usRow{kind: usLimit, acct: a, solo: count[a.Agent] == 1, pool: pool, lim: l})
				}
			}
		}
	}

	for _, a := range shown {
		if len(a.Limits) > 0 {
			continue
		}

		if len(out) > 1 {
			out = append(out, usRow{kind: usGap})
		}

		out = append(out, usRow{kind: usNote, acct: a, solo: count[a.Agent] == 1})
	}

	return out
}

// windowSpan is how long window lasts, as the daemon names it ("45m", "5h",
// "7d", "1mo"); the longest for a name it does not read ("limit").
func windowSpan(window string) time.Duration {
	units := map[string]time.Duration{"m": time.Minute, "h": time.Hour, "d": 24 * time.Hour, "mo": 30 * 24 * time.Hour}
	num := strings.TrimRight(window, "abcdefghijklmnopqrstuvwxyz")

	n, err := strconv.Atoi(num)
	if unit, ok := units[window[len(num):]]; err == nil && ok {
		return time.Duration(n) * unit
	}

	return math.MaxInt64
}

// sameAccount reports a and b the one sign-in.
func sameAccount(a, b proto.Account) bool { return a.Agent == b.Agent && slices.Equal(a.Env, b.Env) }

func (v *usageView) selected(m *Model) *usRow {
	if rows := v.rows(m); v.l.sel >= 0 && v.l.sel < len(rows) && !rows[v.l.sel].inert() {
		return &rows[v.l.sel]
	}

	return nil
}

func (v *usageView) lines(m *Model, w, h int) []string {
	v.w = w
	rows, now := v.rows(m), time.Now()
	hover, mx := m.hoverRow(viewUsage), m.mouseCol(viewUsage)
	wide := w >= usWide

	// The names in one column and the windows in the next, so the meters
	// line up, the names cut where a narrow column would leave a meter less
	// than usMeter cells.
	resetW, nameW, labelW := ifElse(wide, 9, 8), 0, 0

	for _, r := range rows {
		if !r.inert() {
			nameW = max(nameW, strWidth(r.label()))
		}

		if r.kind == usLimit {
			labelW = max(labelW, strWidth(r.lim.Window))
		}
	}

	nameW = min(nameW, max(w-ifElse(wide, 6, 4)-labelW-1-5-resetW-1-usMeter, 3))

	v.l.bar = m.barState("list:usage")

	if v.l.sel >= 0 && v.l.sel < len(rows) && rows[v.l.sel].inert() { // first shown, or filtered: on an account
		v.move(m, 1, len(rows), m.bodyH(viewUsage))
	}

	// The cursor and the pointer take an account's every row. A drag moves
	// no row: the held account's rows fade where they are, and a hairline
	// under the row before each drop slot marks where it would land.
	slots, held := v.dropSlots(m, rows), v.held(m)
	sel, over := v.selected(m), (*usRow)(nil)

	if j := v.l.top + hover; hover >= 0 && j < len(rows) && !rows[j].inert() {
		over = &rows[j]
	}

	return v.l.render(w, h, len(rows), func(i, rw int) string {
		r, draw := rows[i], row
		if slices.Contains(slots, i+1) {
			draw = ruled
		}

		switch r.kind {
		case usGap: // a dashed rule, a cell in from either side
			rule := strings.Repeat("╌", max(rw-2, 0))

			return draw(rw, nil, []seg{sg(" ", plain), sg(rule, fg(pal.tabBorder))})

		case usHead:
			var flags []string

			if word := m.sortWord(); word != "" {
				flags = append(flags, word)
			}

			if m.st.Settings.Switch == "auto" {
				flags = append(flags, "auto")
			}

			return draw(rw, nil, nil, sg(strings.Join(append(flags, ""), " "), dim))
		}

		bg, name := m.rowColors(viewUsage, sel != nil && sameAccount(r.acct, sel.acct), over != nil && sameAccount(r.acct, over.acct))
		active := !r.solo && m.active(r.acct)

		nameSt := name

		switch {
		case staleWord(r.acct) != "":
			nameSt = fg(pal.warn)
		case active && !wide:
			nameSt = fg(pal.ok)
		}

		text, head := rowName(rows, i)

		lead := []seg{sg(" ", plain), ifElse(head, agentMark(r.acct.Agent), sg("  ", plain))}
		if wide {
			lead = append(lead, ifElse(active && head, sg("● ", fg(pal.ok)), sg("  ", plain)))
		}

		lead = append(lead, sg(pad(text, nameW, false)+" ", ifElse(head, nameSt, dim)))

		if i-v.l.top == hover {
			switch {
			case mx < segsWidth(lead):
				m.tip = accountTip(r.acct)
			case len(r.ticks) > 0:
				tips := make([]string, len(r.ticks))
				for k, t := range r.ticks {
					tips[k] = fmt.Sprintf("┃ %s's Own %s Limit  %.0f%%", t.Model, r.lim.Window, t.Percent)
				}

				m.tip = strings.Join(tips, "   ")

			case !r.solo && !active:
				m.tip = "Start New " + r.acct.Agent + " Sessions as " + r.acct.Name + "  ⏎"
			}
		}

		if held(r) { // the place it was picked up from, faded with a dashed edge
			draw = func(w int, _ color.Color, left []seg, right ...seg) string {
				left = append([]seg{sg("╎", dim)}, faded(left[1:])...)
				return row(w, nil, left, faded(right)...)
			}
		}

		if r.kind == usNote {
			return draw(rw, bg, append(lead, noteSegs(r.acct.Note, rw-segsWidth(lead)-1)...))
		}

		right := []seg{
			sg(fmt.Sprintf(" %3.0f%%", r.lim.Percent), levelStyle(r.lim.Percent, name)),
			sg(pad(until(r.lim.Resets, now), resetW, true)+" ", dim),
		}

		lead = append(lead, sg(pad(r.lim.Window, labelW, false)+" ", dim))

		cells := rw - segsWidth(lead) - segsWidth(right)
		if cells < 3 { // too narrow for a meter that says anything
			return draw(rw, bg, lead, right...)
		}

		return draw(rw, bg, append(lead, limitMeter(cells, r.lim.Percent, r.ticks, fg(pal.accent))...), right...)
	})
}

// faded are ss in the dim color, every one: a meter's levels too.
func faded(ss []seg) []seg {
	out := make([]seg, len(ss))
	for i, s := range ss {
		out[i] = sg(s.s, dim)
	}

	return out
}

// held reports a row of the account or the agent a drag carries, once it
// has moved.
func (v *usageView) held(m *Model) func(usRow) bool {
	d := m.drag

	switch {
	case d == nil || !d.moved:
	case d.kind == dragAgent && d.col < len(usageAgents(m.usage.Accounts)):
		agent := usageAgents(m.usage.Accounts)[d.col]
		return func(r usRow) bool { return r.acct.Agent == agent }

	case d.kind == dragProfile && d.col < len(m.usage.Accounts):
		a := m.usage.Accounts[d.col]
		return func(r usRow) bool { return sameAccount(r.acct, a) }
	}

	return func(usRow) bool { return false }
}

// heldLabel is the label dragGhost carries for drag d: the account's name,
// or the agent's.
func (v *usageView) heldLabel(m *Model, d *drag) string {
	switch {
	case d.kind == dragAgent && d.col < len(usageAgents(m.usage.Accounts)):
		agent := usageAgents(m.usage.Accounts)[d.col]
		return agentMark(agent).s + cmp.Or(agentNames[agent], agent)

	case d.kind == dragProfile && d.col < len(m.usage.Accounts):
		a := m.usage.Accounts[d.col]
		return agentMark(a.Agent).s + a.Name
	}

	return ""
}

// limitLabel names a limit's row in the profile picker: its window, after
// the models it is theirs when it has no window of every model's to mark
// ("Gemini 5h").
func limitLabel(l proto.Limit) string {
	return strings.TrimPrefix(l.Model+" "+l.Window, " ")
}

// limitMeter draws pct of w cells as a line: ━ used, ╾ for half a cell, ─
// the rest, any use half a cell at least; the used part in tone, or as
// levelStyle colors pct near its end. Each of ticks, a model's own share, is
// a ┃ colored as that share is.
func limitMeter(w int, pct float64, ticks []proto.Limit, tone lipgloss.Style) []seg {
	x := min(pct, 100) / 100 * float64(w)
	full := int(x)
	half := x-float64(full) >= 0.5 || pct > 0 && full == 0

	fill := levelStyle(pct, tone)
	cells := make([]seg, w)

	for i := range cells {
		switch {
		case i < full:
			cells[i] = sg("━", fill)
		case i == full && half:
			cells[i] = sg("╾", fill)
		default:
			cells[i] = sg("─", fg(pal.indentGuide))
		}
	}

	for _, t := range ticks {
		if t.Percent > 0 {
			cells[min(int(t.Percent/100*float64(w)), w-1)] = sg("┃", levelStyle(t.Percent, plain))
		}
	}

	return cells
}

// use makes row r's account the one new sessions start with; an agent's only
// account is that already.
func (v *usageView) use(m *Model, r *usRow) tea.Cmd {
	if r == nil || r.solo || m.active(r.acct) {
		return nil
	}

	return m.useProfile(r.acct)
}

// usageSort is one of usage_sort's orders: its value, its label in the sort
// menu, and the word Usage's heading says while it sorts so.
type usageSort struct{ value, label, word string }

// usageSorts are usage_sort's orders, as the sort menu lists them.
var usageSorts = []usageSort{
	{"profiles", "Sort by Profile Order", ""},
	{"use", "Sort by Most Used", "by use"},
	{"room", "Sort by Most Room", "by room"},
	{"recent", "Sort by Recently Used", "by recent"},
	{"reset", "Sort by Soonest Reset", "by reset"},
}

// usageOrder is usage_sort's order and whether it is reversed, a "-" before
// it ("-room"): the sort menu's second pick of an order.
func (m *Model) usageOrder() (string, bool) {
	order, reversed := strings.CutPrefix(m.st.Settings.USort, "-")

	return cmp.Or(order, "profiles"), reversed
}

// sortWord is what Usage's heading says of usage_sort, ↑ after it reversed;
// "" for the profiles' own order.
func (m *Model) sortWord() string {
	order, reversed := m.usageOrder()

	i := slices.IndexFunc(usageSorts, func(s usageSort) bool { return s.value == order })
	if i < 0 || usageSorts[i].word == "" {
		return ""
	}

	return usageSorts[i].word + ifElse(reversed, " ↑", "")
}

// usageSorted reports whether Usage sorts its accounts (usage_sort): nothing
// reorders them then.
func (m *Model) usageSorted() bool { return m.sortWord() != "" }

// accountOrder compares two accounts as usage_sort orders them, turned
// around when reversed; nil for the profiles' own order.
func (m *Model) accountOrder() func(x, y proto.Account) int {
	order, reversed := m.usageOrder()

	by := m.accountsBy(order)
	if by == nil || !reversed {
		return by
	}

	return func(x, y proto.Account) int { return by(y, x) }
}

// accountsBy compares two accounts by order: "use" the fullest limit (Peak)
// first, "room" the emptiest first, "recent" the one a session ran on last
// first, "reset" the one whose fullest limit resets soonest first; nil for
// any other.
func (m *Model) accountsBy(order string) func(x, y proto.Account) int {
	peak := func(a proto.Account) float64 {
		p, _ := a.Peak()
		return p
	}

	switch order {
	case "use":
		return func(x, y proto.Account) int { return cmp.Compare(peak(y), peak(x)) }
	case "room":
		return func(x, y proto.Account) int { return cmp.Compare(peak(x), peak(y)) }
	case "recent":
		used := m.accountsUsed()

		return func(x, y proto.Account) int {
			return used[[2]string{y.Agent, y.Name}].Compare(used[[2]string{x.Agent, x.Name}])
		}

	case "reset":
		return func(x, y proto.Account) int {
			tx, ty := freesAt(x), freesAt(y)
			if tx.IsZero() != ty.IsZero() { // one that does not say goes last
				return ifElse(tx.IsZero(), 1, -1)
			}

			return tx.Compare(ty)
		}
	}

	return nil
}

// accountsUsed is when a session last ran on each account, by its agent and the
// name Usage gives it: the profile it runs in (profileOf), its agent's
// default's for none.
func (m *Model) accountsUsed() map[[2]string]time.Time {
	out := map[[2]string]time.Time{}

	for i := range m.sessions {
		s := &m.sessions[i]
		if s.Conversation == nil {
			continue
		}

		agent := s.Conversation.Agent
		key := [2]string{agent, cmp.Or(m.profileOf(s), m.st.ProfileName(agent, nil, "default"))}

		if s.Updated.After(out[key]) {
			out[key] = s.Updated
		}
	}

	return out
}

// freesAt is when a's fullest limit (Peak) resets, the soonest of those as
// full; zero where none of them says.
func freesAt(a proto.Account) time.Time {
	peak, _ := a.Peak()

	var at time.Time

	for _, l := range a.Limits {
		if l.Percent == peak && !l.Resets.IsZero() && (at.IsZero() || l.Resets.Before(at)) {
			at = l.Resets
		}
	}

	return at
}

// sortMenu picks usage_sort: the header's sort button and s.
func (v *usageView) sortMenu(m *Model, x, y int) tea.Cmd {
	return m.menuOf(sortItems(m), x, y)
}

// sortItems are usage_sort's orders as menu items, the one in use checked,
// ↑ after it reversed. Picked again, a sort turns around; the profiles' own
// order stays as it is.
func sortItems(m *Model) []item {
	order, reversed := m.usageOrder()
	items := make([]item, len(usageSorts))

	for i, s := range usageSorts {
		on := order == s.value
		label, value := checked(on, s.label), s.value

		if on && s.word != "" {
			label += ifElse(reversed, " ↑", "")
			value = ifElse(reversed, s.value, "-"+s.value)
		}

		items[i] = item{label: label, run: func(m *Model) tea.Cmd { return m.setSort(value) }}
	}

	return items
}

// setSort makes usage_sort order, the cursor staying on its account.
func (m *Model) setSort(order string) tea.Cmd {
	r := m.us.selected(m)
	cmd := m.setSettings(map[string]any{"usage_sort": order})

	if r != nil {
		m.us.selectAccount(m, r.acct)
	}

	return cmd
}

// toggleAuto flips profile_switch between "auto" and "notify".
func (m *Model) toggleAuto() tea.Cmd {
	return m.setSettings(map[string]any{"profile_switch": ifElse(m.st.Settings.Switch == "auto", "notify", "auto")})
}

// move moves the selection by d rows and walks on over inert rows the same
// way, turning back at an end: the first row is a heading.
func (v *usageView) move(m *Model, d, n, h int) {
	v.l.move(d, n, h)

	rows, s := v.rows(m), min(max(d, -1), 1)
	for range n {
		if v.l.sel < 0 || v.l.sel >= len(rows) || !rows[v.l.sel].inert() {
			return
		}

		if v.l.sel+s < 0 || v.l.sel+s >= n {
			s = -s
		}

		v.l.move(s, n, h)
	}
}

func (v *usageView) key(m *Model, k tea.KeyPressMsg) tea.Cmd {
	h, n := m.bodyH(viewUsage), len(v.rows(m))

	switch k.String() {
	case "up", "k":
		v.move(m, -1, n, h)
	case "down", "j":
		v.move(m, 1, n, h)
	case "pgup":
		v.move(m, -h, n, h)
	case "pgdown":
		v.move(m, h, n, h)
	case "g", "home":
		v.move(m, -n, n, h)
	case "G", "end":
		v.move(m, n, n, h)
	case "enter", "space":
		return v.use(m, v.selected(m))
	case "alt+up", "alt+down":
		return v.shift(m, map[bool]int{true: -1, false: 1}[k.String() == "alt+up"])
	case "alt+shift+up", "alt+shift+down":
		return v.shiftAgent(m, map[bool]int{true: -1, false: 1}[k.String() == "alt+shift+up"])
	case "R", "f2":
		if r := v.selected(m); r != nil {
			return m.renameProfile(r.acct)
		}

	case "a":
		return m.toggleAuto()
	case "s":
		return v.sortMenu(m, 0, h/2)
	case "r", "ctrl+r":
		return refreshUsage()
	case "m":
		return m.menuOf(v.items(m), 0, h/2)
	}

	return nil
}

func (v *usageView) items(m *Model) []item {
	var items []item

	if r := v.selected(m); r != nil {
		if !r.solo && !m.active(r.acct) {
			items = append(items, item{label: "Use " + r.acct.Name + " for New Sessions", hint: "⏎", run: func(m *Model) tea.Cmd { return m.useProfile(r.acct) }})
		}

		items = append(items,
			item{label: "Rename Profile…", hint: "R", run: func(m *Model) tea.Cmd { return m.renameProfile(r.acct) }},
			separator())
	}

	items = append(items,
		item{label: checked(m.st.Settings.Switch == "auto", "Switch Profiles Automatically"), hint: "a", run: (*Model).toggleAuto},
		separator())
	items = append(items, sortItems(m)...)

	return append(items,
		separator(),
		item{label: "Refresh", hint: "r", run: func(*Model) tea.Cmd { return refreshUsage() }})
}

func (v *usageView) mouse(m *Model, msg tea.MouseMsg, _, y int) tea.Cmd {
	mo, rows := msg.Mouse(), v.rows(m)

	switch msg.(type) {
	case tea.MouseWheelMsg:
		v.l.wheel(wheelDelta(mo), len(rows), m.bodyH(viewUsage))
	case tea.MouseClickMsg:
		i := v.l.at(y, len(rows))
		if i >= 0 && !rows[i].inert() {
			v.l.sel = i
		}

		if mo.Button == tea.MouseRight {
			return m.menuOf(v.items(m), mo.X, mo.Y)
		}

		// An account drags among its agent's by any of its rows, an agent's
		// only account its agent among the agents; sorted (usage_sort), the order
		// is the sort's.
		switch {
		case mo.Button != tea.MouseLeft || i < 0 || rows[i].inert() || m.usageSorted():
		case rows[i].solo:
			m.drag = &drag{kind: dragAgent, col: slices.Index(usageAgents(m.usage.Accounts), rows[i].acct.Agent), slot: -1, y0: mo.Y}
		default:
			m.drag = &drag{kind: dragProfile, col: m.accountAt(rows[i].acct.Agent, rows[i].acct.Env), slot: -1, y0: mo.Y}
		}
	}

	return nil
}

// dragTo marks where the dragged account or agent would land, a hairline
// before or past the one whose place it takes (dropSlots), and
// the release moves it there. Let go anywhere else it stays.
func (v *usageView) dragTo(m *Model, d *drag, y int, release bool) tea.Cmd {
	if y != d.y0 {
		d.moved = true
	}

	if d.moved {
		d.slot = v.dropOn(m, d, v.rows(m))
	}

	if !release {
		return nil
	}

	m.drag = nil

	switch {
	case d.slot < 0:
		return nil
	case d.kind == dragAgent:
		return m.reorderAgent(d.col, d.slot)
	}

	return m.reorderProfile(d.col, d.slot)
}

// dropOn is the account whose place drag d takes with the pointer over one of
// its rows: one of the dragged one's agent, not itself; dragging an agent,
// the agent of the row, not itself. Over a heading or a blank it keeps the
// last; -1 for none.
func (v *usageView) dropOn(m *Model, d *drag, rows []usRow) int {
	y := m.hoverRow(viewUsage)
	if y < 0 || d.col >= len(m.usage.Accounts) {
		return -1
	}

	i := v.l.top + y

	switch {
	case i >= len(rows):
		return -1
	case rows[i].inert():
		return d.slot
	case d.kind == dragAgent:
		to := slices.Index(usageAgents(m.usage.Accounts), rows[i].acct.Agent)
		return ifElse(to == d.col, -1, to)
	}

	to := m.accountAt(rows[i].acct.Agent, rows[i].acct.Env)
	if to < 0 || to == d.col || m.usage.Accounts[to].Agent != m.usage.Accounts[d.col].Agent {
		return -1
	}

	return to
}

// dropSlots are the rows a drop mark goes before while an account or an
// agent drags: before the first row of the one whose place it takes moving
// up, past its last moving down; none with no drop.
func (v *usageView) dropSlots(m *Model, rows []usRow) []int {
	d := m.drag

	var on func(usRow) bool

	switch {
	case d == nil || d.slot < 0:
		return nil
	case d.kind == dragAgent && d.slot < len(usageAgents(m.usage.Accounts)):
		agent := usageAgents(m.usage.Accounts)[d.slot]
		on = func(r usRow) bool { return r.acct.Agent == agent }

	case d.kind == dragProfile && d.slot < len(m.usage.Accounts):
		to := m.usage.Accounts[d.slot]
		on = func(r usRow) bool { return sameAccount(r.acct, to) }

	default:
		return nil
	}

	var out []int

	first, last := -1, -1
	flush := func() {
		if first >= 0 {
			out = append(out, ifElse(d.slot < d.col, first, last+1))
		}

		first, last = -1, -1
	}

	for i, r := range rows {
		switch {
		case r.inert(): // the rules between its accounts keep one mark
		case on(r):
			first, last = ifElse(first < 0, i, first), i
		default:
			flush()
		}
	}

	flush()

	return out
}

// shift moves the selected account d places among its agent's, an agent's
// only account its agent among the agents: alt+↑↓'s half of the drag.
func (v *usageView) shift(m *Model, d int) tea.Cmd {
	r := v.selected(m)
	if r == nil || m.usageSorted() {
		return nil
	}

	if r.solo { // nothing to move among: the row is its agent's
		return v.shiftAgent(m, d)
	}

	from := m.accountAt(r.acct.Agent, r.acct.Env)
	to := from + d

	if from < 0 || to < 0 || to >= len(m.usage.Accounts) || m.usage.Accounts[to].Agent != r.acct.Agent {
		return nil
	}

	return m.reorderProfile(from, to)
}

// reorderProfile puts account from where account to is in Usage.Accounts, both
// of one agent, here at once and in state.json's profile_order; the moved
// account stays selected.
func (m *Model) reorderProfile(from, to int) tea.Cmd {
	a := m.usage.Accounts[from]
	rest := slices.Delete(slices.Clone(m.usage.Accounts), from, from+1)
	m.usage.Accounts = slices.Insert(rest, to, a)

	var order [][]string

	for _, b := range m.usage.Accounts {
		if b.Agent == a.Agent {
			order = append(order, b.Env)
		}
	}

	m.us.selectAccount(m, a)

	return do("state.set", map[string]any{"profile_order": map[string][][]string{a.Agent: order}})
}

// shiftAgent moves the selected account's agent d places among the agents:
// alt+shift+↑↓, as dragging an only account's row moves it.
func (v *usageView) shiftAgent(m *Model, d int) tea.Cmd {
	r := v.selected(m)
	if r == nil || m.usageSorted() {
		return nil
	}

	agents := usageAgents(m.usage.Accounts)
	from := slices.Index(agents, r.acct.Agent)

	if to := from + d; from >= 0 && to >= 0 && to < len(agents) {
		return m.reorderAgent(from, to)
	}

	return nil
}

// usageAgents are the agents of accounts, in their order.
func usageAgents(accounts []proto.Account) []string {
	var out []string

	for _, a := range accounts {
		if !slices.Contains(out, a.Agent) {
			out = append(out, a.Agent)
		}
	}

	return out
}

// reorderAgent puts agent from where agent to is among usageAgents, its
// accounts with it, here at once and in state.json's agent_order; the
// selected account stays selected.
func (m *Model) reorderAgent(from, to int) tea.Cmd {
	agents := usageAgents(m.usage.Accounts)
	agent := agents[from]
	agents = slices.Insert(slices.Delete(agents, from, from+1), to, agent)
	sel := m.us.selected(m)

	m.usage.Accounts = slices.Clone(m.usage.Accounts)
	slices.SortStableFunc(m.usage.Accounts, func(x, y proto.Account) int {
		return slices.Index(agents, x.Agent) - slices.Index(agents, y.Agent)
	})

	if sel != nil {
		m.us.selectAccount(m, sel.acct)
	}

	return do("state.set", map[string]any{"agent_order": agents})
}

// selectAccount puts the cursor on account a's first row.
func (v *usageView) selectAccount(m *Model, a proto.Account) {
	if i := slices.IndexFunc(v.rows(m), func(r usRow) bool { return !r.inert() && sameAccount(r.acct, a) }); i >= 0 {
		v.l.sel = i
		v.l.snap(m.bodyH(viewUsage))
	}
}
