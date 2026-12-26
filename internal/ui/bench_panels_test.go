package ui

import (
	"fmt"
	"slices"
	"strconv"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/xseman/pando/internal/proto"
)

// sessionsModel is benchModel with Sessions in front and n sessions in it:
// ten to a project, spread over its checkout and two linked worktrees, one
// made from the other, every fourth project pinned. Among them are ones that
// work, wait, sleep and finished, some with subagents or recurring jobs, half
// of them in a profile, beside two accounts' limits. s0, on screen, is idle;
// s1 works, right under it.
func sessionsModel(tb testing.TB, n int) *Model {
	tb.Helper()

	m := benchModel(tb)
	m.side = viewAgents
	m.st.Settings.SessHi, m.st.Settings.Usage = "tint", true
	m.st.Settings.Profiles = map[string]map[string][]string{"claude": {"work": workEnv, "fast": {"ANTHROPIC_MODEL=x"}}}
	m.st.ResumeID = map[string][]string{"claude": {"claude", "--resume"}}
	m.usage = proto.Usage{Accounts: []proto.Account{
		{Agent: "claude", Name: "default", Plan: "Max 5x", Limits: []proto.Limit{{Window: "5h", Percent: 40}, {Window: "7d", Percent: 76}}},
		{Agent: "claude", Name: ".claude-work", Env: workEnv, Plan: "Team 5x", Limits: []proto.Limit{{Window: "7d", Percent: 30}}},
	}}
	m.sessions, m.wss, m.st.Projects = nil, nil, nil

	now := time.Now()

	for i := range n {
		project := fmt.Sprintf("/src/team/project-%d", i/10)
		linked := []string{project, project + "-feat", project + "-fix"}

		if i%10 == 0 {
			m.st.Projects = append(m.st.Projects, project)
			m.wss = append(m.wss,
				proto.Workspace{Path: linked[0], Project: project, Branch: "main", Main: true},
				proto.Workspace{Path: linked[1], Project: project, Branch: "feat/login"},
				proto.Workspace{Path: linked[2], Project: project, Branch: "fix/login", Parent: linked[1]})

			if i%40 == 30 {
				m.st.Pinned = append(m.st.Pinned, project)
			}
		}

		id := fmt.Sprint("s", i)
		s := proto.Session{
			SessionSpec: proto.SessionSpec{
				ID: id, Workspace: linked[i%10/4], Agent: "claude", Name: fmt.Sprintf("feat_session_%d", i),
				Created: now.Add(time.Duration(i-n) * time.Hour), Conversation: &proto.Conversation{Agent: "claude", ID: id},
			},
			Status: []string{"idle", "running", "asleep", "blocked", "idle"}[i%5],
			Title:  "✳ Working on it", Program: "claude", Model: "claude-opus-5-5", Effort: "medium",
			Updated: now.Add(-time.Duration(i) * time.Minute), Attention: i%10 == 4,
		}

		if i%2 == 1 {
			s.Env = workEnv
		}

		if i%7 == 1 {
			s.Subagents = []proto.Subagent{{Type: "Explore", Description: "looks around"}, {Type: "fork", Description: "goes on"}}
		}

		if i%11 == 5 {
			s.Schedules = []proto.Schedule{{Every: "5m", Prompt: "check the build"}}
		}

		m.sessions = append(m.sessions, s)
	}

	m.ws, m.sess, m.preview = m.wss[0].Path, "s0", false
	m.sessTabs = map[string][]string{m.ws: {"s0", "s1"}}
	m.term.id, m.focus = "s0", onSide
	m.ag.l.sel = 1
	m.Update(sessionsMsg(slices.Clone(m.sessions)))
	m.mouseX, m.mouseY = m.w-1, m.h-1
	_ = m.View()

	return m
}

// benchSessions runs step, an Update, on sessionsModel, each with the frame
// Bubble Tea draws after it, however soon after the last (motionGap).
func benchSessions(b *testing.B, step func(m *Model, i int)) {
	b.Helper()

	for _, n := range []int{3, 60, 500} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			m := sessionsModel(b, n)

			b.ReportAllocs()

			for i := 0; b.Loop(); i++ {
				m.drawnAt = time.Time{}

				step(m, i)

				_ = m.View()
			}
		})
	}
}

// BenchmarkSessionsSpin turns the ⠴ of the sessions that work, as it does
// every spinStep for hours.
func BenchmarkSessionsSpin(b *testing.B) {
	benchSessions(b, func(m *Model, _ int) { m.Update(spinMsg{}) })
}

// BenchmarkSessionsSpinUnseen is BenchmarkSessionsSpin with Files over them.
func BenchmarkSessionsSpinUnseen(b *testing.B) {
	benchSessions(b, func(m *Model, _ int) {
		m.side, m.sessTabs = viewFiles, nil
		m.Update(spinMsg{})
	})
}

// BenchmarkSessionsPulse turns the tint of the sessions that wait.
func BenchmarkSessionsPulse(b *testing.B) {
	benchSessions(b, func(m *Model, _ int) { m.Update(blinkMsg{}) })
}

// BenchmarkSessionsTick is the tick every two seconds, all that comes while
// nothing happens.
func BenchmarkSessionsTick(b *testing.B) {
	benchSessions(b, func(m *Model, _ int) { m.Update(tickMsg{}) })
}

// BenchmarkSessionsSame is a sessions event that changes nothing.
func BenchmarkSessionsSame(b *testing.B) {
	benchSessions(b, func(m *Model, _ int) {
		m.Update(eventMsg{Kind: "sessions"})
		m.Update(sessionsMsg(slices.Clone(m.sessions)))
	})
}

// BenchmarkSessionsStatus is a sessions event that changes a session's state.
func BenchmarkSessionsStatus(b *testing.B) {
	benchSessions(b, func(m *Model, i int) {
		ss := slices.Clone(m.sessions)
		ss[1].Status = []string{"running", "idle"}[i%2]
		m.Update(sessionsMsg(ss))
	})
}

// BenchmarkSessionsAdd is a sessions event that adds a session, then takes
// it away.
func BenchmarkSessionsAdd(b *testing.B) {
	benchSessions(b, func(m *Model, i int) {
		ss := slices.Clone(m.sessions)
		if i%2 == 0 {
			s := ss[0]
			s.ID, s.Created = "new", time.Now()
			ss = append(ss, s)
		} else {
			ss = ss[:len(ss)-1]
		}

		m.Update(sessionsMsg(ss))
	})
}

// BenchmarkSessionsState is a state event that changes nothing.
func BenchmarkSessionsState(b *testing.B) {
	benchSessions(b, func(m *Model, _ int) { m.Update(stateMsg(m.st)) })
}

// BenchmarkSessionsHover moves the pointer down the rows and over their
// buttons.
func BenchmarkSessionsHover(b *testing.B) {
	benchSessions(b, func(m *Model, i int) {
		rc := m.viewRect(viewAgents)
		m.Update(tea.MouseMotionMsg{X: rc.x + rc.w - 2 - i%6, Y: m.bodyTop(viewAgents) + i%m.bodyH(viewAgents)})
	})
}

// BenchmarkSessionsKey walks the selection ten rows down, then up.
func BenchmarkSessionsKey(b *testing.B) {
	benchSessions(b, func(m *Model, i int) { m.Update(keyMsg(ifElse(i/10%2 == 0, "down", "up"))) })
}

// BenchmarkSessionsWheel scrolls ten notches down, then up.
func BenchmarkSessionsWheel(b *testing.B) {
	benchSessions(b, func(m *Model, i int) {
		rc := m.viewRect(viewAgents)
		m.Update(tea.MouseWheelMsg{X: rc.x + 5, Y: 10, Button: ifElse(i/10%2 == 0, tea.MouseWheelDown, tea.MouseWheelUp)})
	})
}

// BenchmarkSessionsFold folds the first project, then unfolds it.
func BenchmarkSessionsFold(b *testing.B) {
	benchSessions(b, func(m *Model, _ int) {
		m.ag.l.sel = 0
		m.Update(keyMsg("space"))
	})
}

// BenchmarkSessionsFilter types a letter into the filter, then deletes it.
func BenchmarkSessionsFilter(b *testing.B) {
	benchSessions(b, func(m *Model, i int) {
		switch {
		case i == 0:
			m.startFilter(viewAgents)
			fallthrough

		case i%2 == 0:
			m.Update(keyMsg("1"))
		default:
			m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
		}
	})
}

// BenchmarkSessionsDrag carries the first project over the list.
func BenchmarkSessionsDrag(b *testing.B) {
	benchSessions(b, func(m *Model, i int) {
		x, top := m.viewRect(viewAgents).x+5, m.bodyTop(viewAgents)
		if i == 0 {
			m.st.Projects = append(m.st.Projects, "/src/other") // one alone does not move
			m.Update(tea.MouseClickMsg{X: x, Y: top, Button: tea.MouseLeft})

			if m.drag == nil || m.drag.kind != dragRow {
				b.Fatal("no project held")
			}
		}

		m.Update(tea.MouseMotionMsg{X: x, Y: top + i%m.bodyH(viewAgents), Button: tea.MouseLeft})
	})
}

// usageBench is sessionsModel with Usage open on six accounts of three agents.
func usageBench(tb testing.TB) *Model {
	tb.Helper()

	m := sessionsModel(tb, 60)
	reset := time.Now().Add(50 * time.Hour)
	m.usage.Accounts = nil

	for _, agent := range []string{"claude", "codex", "agy"} {
		for i, name := range []string{"default", "work"} {
			a := proto.Account{Agent: agent, Name: name, Plan: "Max 5x", Checked: time.Now(), Limits: []proto.Limit{
				{Window: "5h", Percent: 40, Resets: reset},
				{Window: "7d", Percent: 76, Resets: reset},
				{Window: "7d", Model: "Fable", Percent: 18, Resets: reset},
			}}
			if i > 0 {
				a.Env = []string{"DIR=/" + name}
			}

			m.usage.Accounts = append(m.usage.Accounts, a)
		}
	}

	m.viewToTab(viewUsage, m.cur, sideInto)
	_ = m.View()

	return m
}

// benchPage runs step on m, each with its frame.
func benchPage(b *testing.B, m *Model, step func(i int)) {
	b.Helper()
	b.ReportAllocs()

	for i := 0; b.Loop(); i++ {
		m.drawnAt = time.Time{}

		step(i)

		_ = m.View()
	}
}

// BenchmarkUsageTick redraws Usage, as the tick does.
func BenchmarkUsageTick(b *testing.B) {
	m := usageBench(b)
	benchPage(b, m, func(int) { m.Update(tickMsg{}) })
}

// BenchmarkUsageHover moves the pointer down Usage's rows.
func BenchmarkUsageHover(b *testing.B) {
	m := usageBench(b)
	benchPage(b, m, func(i int) { m.Update(tea.MouseMotionMsg{X: m.mainX() + 8, Y: m.mainY() + i%m.mainH()}) })
}

// BenchmarkUsageDrag carries Usage's first account over the others.
func BenchmarkUsageDrag(b *testing.B) {
	m := usageBench(b)
	m.Update(tea.MouseClickMsg{X: m.mainX() + 8, Y: m.mainY() + 1, Button: tea.MouseLeft})

	if m.drag == nil || m.drag.kind != dragProfile {
		b.Fatal("no account held")
	}

	benchPage(b, m, func(i int) {
		m.Update(tea.MouseMotionMsg{X: m.mainX() + 8, Y: m.mainY() + i%m.mainH(), Button: tea.MouseLeft})
	})
}

// machinesBench is sessionsModel with Machines open on this machine, 20 hosts
// beside it, each running a session.
func machinesBench(tb testing.TB) *Model {
	tb.Helper()

	m := sessionsModel(tb, 60)

	for i := range 20 {
		host := fmt.Sprint("box-", i)
		m.hosts = append(m.hosts, proto.Host{Name: host, State: "connected", System: "linux/amd64", Version: "1.2.3", Home: "/home/u"})
		m.st.Settings.Hosts = append(m.st.Settings.Hosts, host)
		m.wss = append(m.wss, proto.Workspace{Path: host + ":/home/u/p", Project: host + ":/home/u/p", Branch: "main", Main: true})

		s := m.sessions[i]
		s.ID, s.Workspace = host+":r1", host+":/home/u/p"
		m.sessions = append(m.sessions, s)
	}

	machinesTab(m, "")
	_ = m.View()

	return m
}

// BenchmarkMachinesHover moves the pointer down Machines' rows.
func BenchmarkMachinesHover(b *testing.B) {
	m := machinesBench(b)
	benchPage(b, m, func(i int) { m.Update(tea.MouseMotionMsg{X: m.mainX() + 8, Y: m.mainY() + i%m.mainH()}) })
}

// BenchmarkMachinesKey walks Machines' rows, ten down and ten up.
func BenchmarkMachinesKey(b *testing.B) {
	m := machinesBench(b)
	benchPage(b, m, func(i int) { m.Update(keyMsg(ifElse(i/10%2 == 0, "down", "up"))) })
}

// BenchmarkMachinesSpin turns the ⠴ on Machines and in Sessions.
func BenchmarkMachinesSpin(b *testing.B) {
	m := machinesBench(b)
	benchPage(b, m, func(int) { m.Update(spinMsg{}) })
}
