package ui

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/xseman/pando/internal/proto"
)

// usageMsg is the daemon's proto.Usage, read at startup and when the page
// opens; the daemon pushes it as a `usage` event besides.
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
// account. The palette opens Usage then, and the status row has its
// limits.
func (m *Model) hasUsage() bool { return m.st.Settings.Usage && len(m.usage.Accounts) > 0 }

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

// pickMeter is the meter's cells in the profile menu.
const pickMeter = 10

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

// roomRows draw account a in a profile picker as Usage does:
// its name, marked ● when active, over its plan in nameW cells, beside a row
// per window, its label in labelW cells, a meter of w cells, then the share
// and the reset; why its limits are not current over them, or its word
// under its plan while it has limits last known. Each row is
// its left and its right.
func roomRows(a proto.Account, name string, active bool, nameW, labelW, w int) [][2][]seg {
	word := staleWord(a)
	names := slices.DeleteFunc([]string{name, a.Plan, word}, func(s string) bool { return s == "" })

	var rows [][2][]seg

	if a.Note != "" && word == "" {
		rows = append(rows, [2][]seg{noteSegs(a.Note, labelW+1+w+13)})
	}

	rows = append(rows, windowRows(a, labelW, w)...)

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

// windowRows are a row per window of a's limits, its left and its right: the
// label in labelW cells and a meter of w cells, then the share and the reset.
func windowRows(a proto.Account, labelW, w int) [][2][]seg {
	now := time.Now()

	var rows [][2][]seg

	for _, win := range roomWindows([]proto.Account{a}) {
		l, ticks := windowLimit(a.Limits, win)
		rows = append(rows, [2][]seg{
			append([]seg{sg(pad(limitLabel(l), labelW, false)+" ", dim)}, limitMeter(w, l.Percent, ticks, fg(pal.accent))...),
			{sg(fmt.Sprintf("%3.0f%%", l.Percent), levelStyle(l.Percent, plain)), sg(pad(until(l.Resets, now), 9, true), dim)},
		})
	}

	return rows
}

// labelsWidth is the cells the labels of a's windows take.
func labelsWidth(a proto.Account) int {
	w := 0

	for _, win := range roomWindows([]proto.Account{a}) {
		l, _ := windowLimit(a.Limits, win)
		w = max(w, strWidth(limitLabel(l)))
	}

	return w
}

// profileTip are a tip's lines of profile p, w cells wide or as wide as they
// need: its name, with the word of why its limits are not current, and its
// plan, then a line per window as the profile menu draws them. Limits set the
// lines apart from what the tip says over them.
func profileTip(p profile, w int) []string {
	head := []seg{sg(p.name, plain.Bold(true))}
	if word, _, _ := strings.Cut(p.account.Note, ":"); word != "" {
		head = append(head, sg(" · "+word, fg(pal.warn)))
	}

	labelW := labelsWidth(p.account)
	limits := windowRows(p.account, labelW, pickMeter)
	w = max(w, segsWidth(head)+2+strWidth(p.account.Plan))

	var lines []string

	if len(limits) > 0 {
		w = max(w, labelW+1+pickMeter+1+13)

		lines = append(lines, "")
	}

	lines = append(lines, row(w, 0, head, sg(p.account.Plan, dim)))

	for _, l := range limits {
		share, reset := l[1][0], l[1][1]
		lines = append(lines, row(w, 0, append(l[0], sg(" ", plain), share), reset)) // the share stays by its meter in a wide tip
	}

	return lines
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

// usageChip is what the status bar says of the account new sessions start
// with, of the agent in view or else the first known: how much of each of the
// plan's limits is used, colored as it nears. agent is whose it is, for
// offerChip.
func (m *Model) usageChip() (chip []seg, agent string) {
	if !m.hasUsage() {
		return nil, ""
	}

	agent = m.usage.Accounts[0].Agent // unless the session runs an agent with an account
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
		return nil, ""
	}

	limits := slices.DeleteFunc(slices.Clone(a.Limits), func(l proto.Limit) bool { return l.Model != "" || l.Pool != "" })
	if len(limits) == 0 { // agy's pools: the fullest of them stands for all
		limits = []proto.Limit{{Window: agent, Percent: peak}}
	}

	for _, l := range limits {
		window := ifElse(l.Window == "7d", "week", l.Window)
		chip = append(chip, sg(fmt.Sprintf(" %s %.0f%% ", window, l.Percent), levelStyle(l.Percent, dim)), sg(" ", dim))
	}

	return chip[:len(chip)-1], agent
}

// offerChip is the profile of agent with room the daemon offers, which a
// click makes the active one; false for no offer.
func (m *Model) offerChip(agent string) (proto.Account, bool) {
	env, pending := m.usage.Offer[agent]
	to, known := m.account(agent, env)

	return to, pending && known
}

// levelStyle colors a share used: the error color from 90%, the warning from
// 75%, else calm.
func levelStyle(pct float64, calm style) style {
	switch {
	case pct >= 90:
		return fg(pal.errc)
	case pct >= 75:
		return fg(pal.warn)
	}

	return calm
}

// usagePage is Usage: each agent's plan limits by sign-in, and which
// of them new sessions start with. It shows what the daemon measured
// (Model.usage).
type usagePage struct{ pageList }

// usMeter are the cells of the page's meters: as many as the page has room
// for, usMeterMin where it takes the names' to have them. Under usMeterWide
// the mark of new sessions gives up its words first.
const (
	usMeter     = 48
	usMeterWide = 20
	usMeterMin  = 5
)

// usReset is the column a limit's reset ends in.
const usReset = 11

// usLimit is a line of an account: a limit, with the models' own allowances
// on its window as ticks, or the head over a pool's or a model's limits, its
// name.
type usLimit struct {
	head  string
	lim   proto.Limit
	ticks []proto.Limit
}

// planNames are whose plan each agent spends.
var planNames = map[string]string{"claude": "Claude", "codex": "ChatGPT", "agy": "Antigravity", "copilot": "Copilot", "grok": "Grok"}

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

// accountKey tells a from the other accounts.
func accountKey(a proto.Account) string {
	return strings.Join(append([]string{a.Agent}, a.Env...), " ")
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

// ago is when as GitHub's page says it, a day or a week at the coarsest.
func ago(when time.Time) string {
	d := time.Since(when)

	switch {
	case when.IsZero():
		return ""
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return plural(int(d.Minutes()), "minute") + " ago"
	case d < 24*time.Hour:
		return plural(int(d.Hours()), "hour") + " ago"
	case d < 48*time.Hour:
		return "yesterday"
	case d < 30*24*time.Hour:
		return strconv.Itoa(int(d.Hours()/24)) + " days ago"
	}

	return "on " + when.Format("2 Jan 2006")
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

// accountLimits are a's lines: a block per pool, the plan's own first, and in
// it a line per window, shortest first. A model's own allowance is a tick on
// the line of its window it shares, else a line of its own. What is not the
// plan's own has its name on a line over it.
func accountLimits(a proto.Account) []usLimit {
	limits := slices.Clone(a.Limits)
	slices.SortStableFunc(limits, func(x, y proto.Limit) int {
		return cmp.Or(cmp.Compare(windowSpan(x.Window), windowSpan(y.Window)), b2i(x.Model != "")-b2i(y.Model != ""))
	})

	var (
		out  []usLimit
		head string
	)

	for _, pool := range pools(a) {
		block := len(out)

		for _, l := range limits {
			if l.Pool != pool {
				continue
			}

			shared := slices.IndexFunc(out[block:], func(u usLimit) bool { return u.lim.Window == l.Window && u.lim.Model == "" })
			if l.Model != "" && shared >= 0 {
				out[block+shared].ticks = append(out[block+shared].ticks, l)
				continue
			}

			if name := strings.TrimSpace(l.Pool + " " + l.Model); name != head {
				head = name
				out = append(out, usLimit{head: head})
			}

			out = append(out, usLimit{lim: l})
		}
	}

	return out
}

// windowSpan is how long window lasts, as the daemon names it ("45m", "5h",
// "7d", "1mo"); the longest for a name it does not read ("limit").
func windowSpan(window string) time.Duration {
	num := strings.TrimRight(window, "abcdefghijklmnopqrstuvwxyz")

	n, err := strconv.Atoi(num)
	if err != nil {
		return math.MaxInt64
	}

	switch window[len(num):] {
	case "m":
		return time.Duration(n) * time.Minute
	case "h":
		return time.Duration(n) * time.Hour
	case "d":
		return time.Duration(n) * 24 * time.Hour
	case "mo":
		return time.Duration(n) * 30 * 24 * time.Hour
	}

	return math.MaxInt64
}

// usCols are the page's columns, the same for every account: the name with
// the mark of new sessions after it and the plan under it in nameW cells, the
// mark at markX, then the window and the meter.
// Stacked, as in a panel, the name and the plan have a row over the limits.
type usCols struct {
	nameW, markX, windowW, meterW int
	mark                          string
	stacked                       bool
}

// limitX is the cell the lines of the limits start at.
func (c usCols) limitX() int { return ifElse(c.stacked, 4, 4+c.nameW+4) }

// usRight is what a line has after its meter: the share and the reset.
const usRight = 7 + usReset

// usAccount is an account with its lines.
type usAccount struct {
	proto.Account

	limits []usLimit
}

// cols lay the page out in w cells.
func (u *usagePage) cols(accounts []usAccount, w int) usCols {
	c := usCols{mark: "● new sessions"}
	planW := 0

	for _, a := range accounts {
		c.markX = max(c.markX, strWidth(a.Name)+2)
		planW = max(planW, strWidth(a.Plan))

		for _, l := range a.limits {
			c.windowW = max(c.windowW, strWidth(l.lim.Window))
		}
	}

	rest := func() int { return w - c.limitX() - c.windowW - 2 - usRight }

	c.nameW = max(c.markX+strWidth(c.mark), planW)
	if rest() < usMeterWide {
		c.mark = "●"
		c.nameW = max(c.markX+1, planW)
	}

	if rest() < usMeterMin { // before the names are cut for the meters
		c.stacked = true
		c.markX = max(min(c.markX, w-4-planW-3), 6)
	}

	c.meterW = max(min(rest(), usMeter), 0)

	return c
}

// title is when the limits were measured last, and whether a session at one
// goes on in another account.
func (u *usagePage) title(m *Model) string {
	var checked time.Time

	for _, a := range m.usage.Accounts {
		if a.Checked.After(checked) {
			checked = a.Checked
		}
	}

	auto := ifElse(m.st.Settings.Switch == "auto", "switches automatically", "")
	if checked.IsZero() {
		return auto
	}

	return strings.TrimSpace(auto + "  updated " + ago(checked))
}

// rows are the page's, and the cells they take of w: a group per agent, its
// name with a line after it over a block per account, a blank line between two.
func (u *usagePage) rows(m *Model, w int) ([]pgRow, int) {
	if len(m.usage.Accounts) == 0 {
		return []pgRow{{left: []seg{sg("  No plan limits known: no agent with a plan is signed in.", dim)}}}, w
	}

	accounts := make([]usAccount, len(m.usage.Accounts))
	for i, a := range m.usage.Accounts {
		accounts[i] = usAccount{a, accountLimits(a)}
	}

	w-- // a blank before the frame
	c := u.cols(accounts, w)
	cw := min(c.limitX()+c.windowW+2+c.meterW+usRight, w)

	var rows []pgRow

	ticks := false

	for i, a := range accounts {
		if i > 0 {
			rows = append(rows, pgRow{})
		}

		if i == 0 || accounts[i-1].Agent != a.Agent {
			rows = append(rows, u.heading(a.Agent, cw))
		}

		rows = append(rows, u.block(m, a, c, cw)...)
		ticks = ticks || slices.ContainsFunc(a.limits, func(l usLimit) bool { return len(l.ticks) > 0 })
	}

	if ticks {
		rows = append(rows, pgRow{}, pgRow{left: []seg{sg("    ┃ is the limit of a single model", dim)}})
	}

	return rows, cw
}

// heading is the row over agent's accounts: its mark, whose plans they are,
// the agent's own name where that says another, then a line to cell cw. It
// drags the whole group.
func (u *usagePage) heading(agent string, cw int) pgRow {
	name := cmp.Or(planNames[agent], agent)
	left := []seg{sg("  ", plain), agentMark(agent), sg(name+" ", bold)}

	if !strings.EqualFold(name, agent) {
		left = append(left, sg(agent+" ", dim))
	}

	left = append(left, sg(strings.Repeat(frameLine, max(cw-segsWidth(left), 0)), fg(pal.panelBorder)))

	return pgRow{left: left, hits: []pageHit{{x1: cw, run: func(m *Model) tea.Cmd {
		m.drag = &drag{kind: dragProfile, proj: agent, y0: m.mouseY}
		return nil
	}}}}
}

// alone reports an agent's only account: nothing to pick, nor to move it among.
func (m *Model) alone(a proto.Account) bool {
	return !slices.ContainsFunc(m.usage.Accounts, func(b proto.Account) bool { return b.Agent == a.Agent && accountKey(b) != accountKey(a) })
}

// block is account a's rows: its name over its plan beside a line per limit,
// or both over the lines when stacked, and why its limits are not current
// under them.
func (u *usagePage) block(m *Model, a usAccount, c usCols, cw int) []pgRow {
	limits, now := a.limits, time.Now()
	mark := ifElse(m.active(a.Account) && !m.alone(a.Account), c.mark, "")

	over := b2i(c.stacked) // rows before the first limit's
	n := max(over+len(limits)+b2i(a.Note != ""), 2-over)
	rows := make([]pgRow, n)

	key := accountKey(a.Account)

	for i := range rows {
		r := &rows[i]
		r.key = key

		switch {
		case i == 0:
			r.left = []seg{
				sg("    "+pad(a.Name, c.markX-1, false)+" ", bold),
				sg(pad(mark, max(c.nameW-c.markX, 1), false), fg(pal.ok)),
			}

			if c.stacked {
				r.right = []seg{sg(a.Plan, dim)}
				continue
			}

		case i == 1 && !c.stacked:
			r.left = []seg{sg("    "+pad(a.Plan, c.nameW, false), dim)}
		}

		r.left = append(r.left, sg(blank(c.limitX()-segsWidth(r.left)), plain))
		i := i - over

		switch {
		case i < len(limits) && limits[i].head != "":
			r.left = append(r.left, sg(pad(limits[i].head, max(cw-segsWidth(r.left), 0), false), plain))

		case i < len(limits):
			l := limits[i]

			r.left = append(r.left, sg(pad(l.lim.Window, c.windowW, false), dim), sg(blank(2*b2i(c.meterW > 0)), plain))
			r.left = append(r.left, limitMeter(c.meterW, l.lim.Percent, l.ticks, plain)...)
			r.right = []seg{
				sg(fmt.Sprintf("%6.0f%%", l.lim.Percent), levelStyle(l.lim.Percent, plain)),
				sg(pad(until(l.lim.Resets, now), usReset, true), dim),
			}
			r.tip = tickTip(l)

		case i == len(limits) && a.Note != "":
			note := a.Note
			if len(limits) > 0 && !a.Checked.IsZero() {
				note += " · measured " + ago(a.Checked)
			}

			r.left = append(r.left, noteSegs(note, max(cw-segsWidth(r.left), 0))...)
		}
	}

	return rows
}

// tickTip names the models whose own limits are the ticks on l's meter.
func tickTip(l usLimit) string {
	tips := make([]string, len(l.ticks))
	for i, t := range l.ticks {
		tips[i] = fmt.Sprintf("┃ %s's Own %s Limit  %.0f%%", t.Model, l.lim.Window, t.Percent)
	}

	return strings.Join(tips, "   ")
}

func (u *usagePage) body(m *Model, w, h int) []string {
	rows, cw := u.rows(m, w)

	if d := m.drag; d != nil && d.kind == dragProfile && d.moved {
		u.showDrag(m, d, rows, cw)
	}

	return u.draw(m, rows, w, cw, h)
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
func limitMeter(w int, pct float64, ticks []proto.Limit, tone style) []seg {
	x := max(min(pct, 100), 0) / 100 * float64(w)
	full := int(x)
	half := min(b2i(x-float64(full) >= 0.5 || pct > 0 && full == 0), w)

	const cell = len("─") // as long as the other two

	line := strings.Repeat("━", full) + strings.Repeat("╾", half) + strings.Repeat("─", w-full-half)
	used := cell * (full + half)
	fill, rest := levelStyle(pct, tone), fg(pal.indentGuide)

	if len(ticks) == 0 {
		return []seg{sg(line[:used], fill), sg(line[used:], rest)}
	}

	cells := make([]seg, w)
	for i := range cells {
		cells[i] = sg(line[i*cell:][:cell], ifElse(i*cell < used, fill, rest))
	}

	for _, t := range ticks {
		if t.Percent > 0 && w > 0 {
			cells[min(int(t.Percent/100*float64(w)), w-1)] = sg("┃", levelStyle(t.Percent, plain))
		}
	}

	return cells
}

// toggleAuto flips profile_switch between "auto" and "notify".
func (m *Model) toggleAuto() tea.Cmd {
	return m.setSettings(map[string]any{"profile_switch": ifElse(m.st.Settings.Switch == "auto", "notify", "auto")})
}

// use makes the selected account the one new sessions start with.
func (u *usagePage) use(m *Model) tea.Cmd {
	i := u.selected(m)
	if i < 0 || m.active(m.usage.Accounts[i]) {
		return nil
	}

	return m.useProfile(m.usage.Accounts[i])
}

func (u *usagePage) key(m *Model, k tea.KeyPressMsg) tea.Cmd {
	rows, _ := u.rows(m, m.viewRect(viewUsage).w)
	if u.step(rows, k.String()) {
		return nil
	}

	switch k.String() {
	case "alt+up":
		return u.shift(m, -1)
	case "alt+down":
		return u.shift(m, 1)
	case "alt+shift+up":
		return u.shiftAgent(m, -1)
	case "alt+shift+down":
		return u.shiftAgent(m, 1)
	case "enter", "space":
		return u.use(m)
	case "a":
		return m.toggleAuto()
	case "r", "ctrl+r":
		return refreshUsage()
	}

	return nil
}

// mouse is a press on an account, which selects and holds it, or on a group's
// heading, which holds the group: a drag moves it (dragTo).
func (u *usagePage) mouse(m *Model, msg tea.MouseMsg, x, y int) tea.Cmd {
	run, onRow := u.press(msg, x, y)

	switch i := u.selected(m); {
	case run != nil:
		return run(m)
	case onRow && i >= 0:
		a := m.usage.Accounts[i]
		m.drag = &drag{kind: dragProfile, tab: accountKey(a), proj: ifElse(m.alone(a), a.Agent, ""), y0: m.mouseY}
	}

	return nil
}

// selected is the selected account in Usage.Accounts, -1 for none.
func (u *usagePage) selected(m *Model) int {
	return slices.IndexFunc(m.usage.Accounts, func(a proto.Account) bool { return accountKey(a) == u.sel })
}

// dragTo marks where what drag d holds, an account or a whole group, would
// land (dropOn), and the release moves it there and keeps the order, as
// Sessions moves a project (dragRowTo). Let go anywhere else it stays.
func (u *usagePage) dragTo(m *Model, d *drag, y int, release bool) tea.Cmd {
	d.moved = d.moved || y != d.y0

	if !release {
		return nil
	}

	rows, _ := u.rows(m, m.viewRect(viewUsage).w)
	to, _ := u.dropOn(m, d, rows)
	m.drag = nil

	switch {
	case !d.moved || to == "":
		return nil
	case d.proj != "":
		m.placeAgent(d.proj, to)
	default:
		m.placeProfile(d.tab, to)
	}

	return m.saveOrder()
}

// usPlace is what a drag can take the place of: an account or a group, by its
// key or its agent, and its rows.
type usPlace struct {
	key         string
	first, last int
}

// places are the places among rows for what drag d holds, and which is its
// own, -1 once a refresh took it away: the accounts of its group, or the
// groups.
func (u *usagePage) places(d *drag, rows []pgRow) (ps []usPlace, own int) {
	group := d.proj != ""
	held, _, _ := strings.Cut(d.tab, " ") // accountKey starts with the agent

	for i, r := range rows {
		agent, _, _ := strings.Cut(r.key, " ")

		if r.key == "" || !group && agent != held {
			continue
		}

		key := ifElse(group, agent, r.key)
		if n := len(ps); n > 0 && ps[n-1].key == key {
			ps[n-1].last = i
			continue
		}

		ps = append(ps, usPlace{key: key, first: i - b2i(group), last: i}) // a group's from its heading
	}

	return ps, slices.IndexFunc(ps, func(p usPlace) bool { return p.key == ifElse(group, d.proj, d.tab) })
}

// dropOn is the account or group whose place what drag d holds would take, and
// the row that marks it: above the one under the pointer from its upper half,
// below it from its lower. "" and -1 for its own place, off the page, and for
// an account outside its group.
func (u *usagePage) dropOn(m *Model, d *drag, rows []pgRow) (to string, mark int) {
	ps, own := u.places(d, rows)
	rc := m.viewRect(viewUsage)
	x, y := m.mouseX-rc.x, m.mouseY-m.bodyTop(viewUsage)

	if own < 0 || x < 0 || x >= rc.w || y < 0 || y >= m.bodyH(viewUsage) {
		return "", -1
	}

	i, end := u.top+y, ps[len(ps)-1].last
	if d.proj == "" && (i < ps[0].first-1 || i > end+1) {
		return "", -1
	}

	gap := 0 // it goes before ps[gap], past the end at len(ps)
	for _, p := range ps {
		gap += b2i(2*i > p.first+p.last)
	}

	if gap < len(ps) {
		mark = max(ps[gap].first-1, 0)
	} else {
		mark = min(end+1, len(rows)-1)
	}

	switch {
	case gap < own:
		return ps[gap].key, mark
	case gap > own+1:
		return ps[gap-1].key, mark
	}

	return "", -1
}

// showDrag draws drag d over rows w cells wide: what it holds fades where it
// is, and the line where it would land turns the accent, the blank between two
// blocks or a heading's own; the last row, with nothing under it, is ruled.
func (u *usagePage) showDrag(m *Model, d *drag, rows []pgRow, w int) {
	ps, own := u.places(d, rows)
	if own < 0 {
		return
	}

	for i := ps[own].first; i <= ps[own].last; i++ {
		rows[i].held = true
	}

	_, mark := u.dropOn(m, d, rows)
	if mark < 0 {
		return
	}

	switch r := &rows[mark]; {
	case r.key != "":
		r.ruled = true
	case r.left == nil:
		r.left = []seg{sg(strings.Repeat(frameLine, w), fg(pal.accent))}
	default:
		r.left[len(r.left)-1].st = fg(pal.accent)
	}
}

// heldName is what drag d holds, as the pointer carries it (dragGhost).
func (u *usagePage) heldName(m *Model, d *drag) string {
	if d.proj != "" {
		return cmp.Or(planNames[d.proj], d.proj)
	}

	for _, a := range m.usage.Accounts {
		if accountKey(a) == d.tab {
			return a.Name
		}
	}

	return ""
}

// placeProfile puts the account keyed from where the one keyed to is, both of
// one agent.
func (m *Model) placeProfile(from, to string) {
	at := func(key string) int {
		return slices.IndexFunc(m.usage.Accounts, func(a proto.Account) bool { return accountKey(a) == key })
	}

	m.usage.Accounts = moveItem(m.usage.Accounts, at(from), at(to))
}

// placeAgent puts the group of agent from where to's is.
func (m *Model) placeAgent(from, to string) {
	agents := m.usageAgents()
	agents = moveItem(agents, slices.Index(agents, from), slices.Index(agents, to))

	m.usage.Accounts = slices.Clone(m.usage.Accounts)
	slices.SortStableFunc(m.usage.Accounts, func(x, y proto.Account) int {
		return slices.Index(agents, x.Agent) - slices.Index(agents, y.Agent)
	})
}

// moveItem is s with the item at from where the one at to is.
func moveItem[T any](s []T, from, to int) []T {
	item := s[from]

	return slices.Insert(slices.Delete(slices.Clone(s), from, from+1), to, item)
}

// usageAgents are the agents with accounts, in the page's order.
func (m *Model) usageAgents() []string {
	var out []string

	for _, a := range m.usage.Accounts {
		if !slices.Contains(out, a.Agent) {
			out = append(out, a.Agent)
		}
	}

	return out
}

// saveOrder keeps the page's order in state.json.
func (m *Model) saveOrder() tea.Cmd {
	order := map[string][][]string{}
	for _, a := range m.usage.Accounts {
		order[a.Agent] = append(order[a.Agent], a.Env)
	}

	return do("state.set", map[string]any{"profile_order": order, "agent_order": m.usageAgents()})
}

// shift moves the selected account d places in its group, an only one its
// group: the drag by key.
func (u *usagePage) shift(m *Model, d int) tea.Cmd {
	i := u.selected(m)
	if i < 0 {
		return nil
	}

	a, to := m.usage.Accounts[i], i+d
	if m.alone(a) {
		return u.shiftAgent(m, d)
	}

	if to < 0 || to >= len(m.usage.Accounts) || m.usage.Accounts[to].Agent != a.Agent {
		return nil
	}

	m.placeProfile(u.sel, accountKey(m.usage.Accounts[to]))
	u.follow = true

	return m.saveOrder()
}

// shiftAgent moves the selected account's group d places.
func (u *usagePage) shiftAgent(m *Model, d int) tea.Cmd {
	i := u.selected(m)
	if i < 0 {
		return nil
	}

	agents := m.usageAgents()

	to := slices.Index(agents, m.usage.Accounts[i].Agent) + d
	if to < 0 || to >= len(agents) {
		return nil
	}

	m.placeAgent(m.usage.Accounts[i].Agent, agents[to])

	u.follow = true

	return m.saveOrder()
}

// usageItems are the palette's Usage commands.
func (m *Model) usageItems() []item {
	return []item{
		{label: checked(m.st.Settings.Switch == "auto", "Switch Profiles Automatically"), hint: "a", run: (*Model).toggleAuto},
		{label: "Refresh", hint: "r", run: func(*Model) tea.Cmd { return refreshUsage() }},
	}
}
