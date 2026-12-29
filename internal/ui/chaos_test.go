package ui

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"iter"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/alecthomas/chroma/v3"
	"github.com/charmbracelet/x/ansi"

	"github.com/xseman/pando/internal/lsp"
	"github.com/xseman/pando/internal/proto"
)

// chaosKeys are the keys TestChaos presses: text, the editor's and the
// views' own, the commands, and keys that open and close modals.
var chaosKeys = func() []tea.KeyPressMsg {
	var ks []tea.KeyPressMsg
	for _, s := range strings.Fields("a b x z q y n m d s e w o p r u v H D R N O F C Y 1 2 3 4 5 ( ) , . / [ ] { } : @ ? > space " +
		"enter esc tab up down left right home end pgup pgdown f2 f3 f5 f8 f12 shift+up shift+down shift+left shift+right " +
		"shift+tab shift+f8 shift+f12 alt+up alt+down alt+z alt+v alt+shift+right alt+shift+left alt+, alt+. alt+t alt+enter " +
		"ctrl+p ctrl+f ctrl+h ctrl+g ctrl+s ctrl+z ctrl+y ctrl+a ctrl+c ctrl+w ctrl+n ctrl+b ctrl+k ctrl+j ctrl+d ctrl+/ " +
		"ctrl+. ctrl+space ctrl+shift+p ctrl+shift+f ctrl+shift+o ctrl+shift+m ctrl+shift+e ctrl+shift+g ctrl+0 ctrl+1 ctrl+] " +
		"ctrl+pgdown ctrl+pgup ctrl+up ctrl+down ctrl+tab ctrl+shift+[ ctrl+shift+] ctrl+{ ctrl+} ctrl+, ctrl+shift+up " +
		"alt+e alt+g alt+n alt+a alt+s alt+i alt+1 f10 shift+f10 ctrl+\\ ctrl+shift+v ctrl+shift+up alt+shift+up alt+shift+down shift+f3 " +
		"ctrl+x ctrl+shift+t ctrl+shift+pgup ctrl+shift+pgdown ctrl+2 ctrl+home ctrl+end shift+home shift+end alt+c alt+w alt+r alt+f12") {
		ks = append(ks, keyMsg(s))
	}

	return append(ks, tea.KeyPressMsg{Code: tea.KeyBackspace}, tea.KeyPressMsg{Code: tea.KeyDelete})
}()

// TestChaos drives a whole pando from a seed, as the chaos monkey of ttt
// does: a repository with changes of every kind, sessions in every state,
// both panels, editor groups, pages, pickers and menus, under random keys,
// clicks, drags, wheels, resizes, commands and the daemon's messages, late
// ones and ones for what is gone among them (chaosOps). After every event
// check holds the frame. A failure logs its seed, the least events that
// bring it back, and what each was.
//
//	PANDO_CHAOS_SEED=N    from this seed on
//	PANDO_CHAOS_SEEDS=N   as many seeds
//	PANDO_CHAOS_STEPS=N   events for each
//	PANDO_CHAOS_ONLY=1,7  these events of the seed alone
func TestChaos(t *testing.T) {
	seed, seeds, steps := chaosEnv(t, "SEED", 1), chaosEnv(t, "SEEDS", 3), chaosEnv(t, "STEPS", 100)
	if testing.Short() {
		seeds = 1
	}

	// Nothing it does may reach the person's desktop or their files: git and
	// what it needs are all it finds.
	dir := t.TempDir()

	for _, tool := range []string{"git", "sh", "grep", "sed", "cat"} {
		path, err := exec.LookPath(tool)
		if err != nil {
			t.Skipf("no %s: %v", tool, err)
		}

		mustMkdir(t, filepath.Join(dir, "bin"))

		if err := os.Symlink(path, filepath.Join(dir, "bin", tool)); err != nil {
			t.Fatalf("link %s: %v", tool, err)
		}
	}

	t.Setenv("PATH", filepath.Join(dir, "bin"))
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	for _, who := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+who+"_NAME", "t")
		t.Setenv("GIT_"+who+"_EMAIL", "t@t")
		t.Setenv("GIT_"+who+"_DATE", "2000-01-01T00:00:00Z")
	}

	// A lost daemon is started again, which here is this test binary, all its
	// tests with it: a runtime directory inside a file stops that short.
	mustWrite(t, filepath.Join(dir, "file"), "")
	t.Setenv("PANDO_RUNTIME_DIR", filepath.Join(dir, "file", "run"))

	if proto.EnsureDaemon() == nil {
		t.Fatal("a daemon could start")
	}

	t.Setenv("GIT_TEST_DATE_NOW", "946857600") // what git's "3 days ago" counts from
	keepRegexpClock(t)

	for i := range seeds {
		t.Run(fmt.Sprint("seed ", seed+i), func(t *testing.T) { chaosSeed(t, uint64(seed+i), steps) }) //nolint:gosec // a seed
	}
}

// keepRegexpClock has the clock regexp2 times chroma's matches by run on for
// good, outside every synctest bubble: started in one, where a goroutine left
// behind is a deadlock, it would wait there for a time of another's clock.
func keepRegexpClock(t *testing.T) {
	t.Helper()

	lexer := chroma.MustNewLexer(&chroma.Config{Name: "clock"}, func() chroma.Rules {
		long := chroma.EmitterFunc(func(_ []string, st *chroma.LexerState) iter.Seq[chroma.Token] {
			st.Rules["root"][0].Regexp.MatchTimeout = 1000 * time.Hour // the next match's: the clock runs till then
			return chroma.Literator()
		})

		return chroma.Rules{"root": {{Pattern: "a", Type: long}}}
	})

	if !lex(lexer, "aa", func(chroma.Token) bool { return true }) {
		t.Fatal("regexp clock: the lexer failed")
	}
}

// chaosEnv is PANDO_CHAOS_name, def while it is unset.
func chaosEnv(t *testing.T, name string, def int) int {
	t.Helper()

	s := os.Getenv("PANDO_CHAOS_" + name)
	if s == "" {
		return def
	}

	n, err := strconv.Atoi(s)
	if err != nil {
		t.Fatalf("PANDO_CHAOS_%s %q: %v", name, s, err)
	}

	return n
}

// chaosSeed runs a seed's events and, once one fails, finds the fewest that
// still do: halves of them are left out, then quarters, down to single ones.
func chaosSeed(t *testing.T, seed uint64, n int) {
	t.Helper()

	var steps []int

	for i := range n {
		steps = append(steps, i)
	}

	if only := os.Getenv("PANDO_CHAOS_ONLY"); only != "" {
		steps = nil

		for _, s := range strings.Split(only, ",") {
			i, err := strconv.Atoi(s)
			if err != nil {
				t.Fatalf("PANDO_CHAOS_ONLY %q: %v", only, err)
			}

			steps = append(steps, i)
		}
	}

	fail, log := chaos(t, seed, steps)
	if fail == "" {
		return
	}

	steps = steps[:len(log)]

	until := time.Now().Add(time.Minute)

	for size := len(steps) / 2; size > 0; size /= 2 {
		for at := 0; at < len(steps) && time.Now().Before(until); {
			less := slices.Delete(slices.Clone(steps), at, min(at+size, len(steps)))
			if f, l := chaos(t, seed, less); f != "" {
				fail, log, steps = f, l, less[:len(l)]
			} else {
				at += size
			}
		}
	}

	t.Errorf("%s\n\nPANDO_CHAOS_SEED=%d PANDO_CHAOS_SEEDS=1 PANDO_CHAOS_ONLY=%s brings it back:\n  %s", fail, seed,
		strings.ReplaceAll(strings.Trim(fmt.Sprint(steps), "[]"), " ", ","), strings.Join(log, "\n  "))
}

// chaos runs the events steps of seed on a model of its own and reports what
// went wrong, "" for nothing, and the events up to it. Each event is drawn
// from its own number, so it is the same one without those before it; the
// clock is synctest's, which only the events move.
func chaos(t *testing.T, seed uint64, steps []int) (fail string, log []string) {
	t.Helper()

	synctest.Test(t, func(t *testing.T) {
		defer func() {
			if p := recover(); p != nil {
				fail = fmt.Sprintf("panic: %v\n%s", p, debug.Stack())
			}
		}()

		c := &chaosRun{r: rand.New(rand.NewPCG(seed, 1<<32))}
		c.build(t)

		for _, step := range steps {
			c.r = rand.New(rand.NewPCG(seed, uint64(step))) //nolint:gosec // counted from 0
			log = append(log, strconv.Itoa(step)+" ")
			at, now := &log[len(log)-1], time.Now()

			k := c.r.IntN(chaosWeight)
			for _, op := range chaosOps {
				if k -= op.weight; k < 0 {
					op.run(c, func(format string, args ...any) { *at += fmt.Sprintf(format, args...) })
					break
				}
			}

			if time.Now().After(now) { // one comes each two seconds: what the clock alone changes shows then
				c.update(tickMsg{})
			}

			if fail = c.check(); fail != "" {
				return
			}
		}
	})

	return fail, log
}

// chaosRun is one run of TestChaos: the model, and what is on its way to it.
type chaosRun struct {
	r     *rand.Rand // the event's own
	m     *Model
	w, h  int // the terminal's
	files []string
	cmds  []chaosCmd    // asked for and not run yet
	late  []tea.Msg     // answered and not delivered yet
	old   []tea.Msg     // delivered: they may come again
	held  *tea.Mouse    // the button held down
	keys  string        // the last scene's
	was   proto.Session // a session gone from the list
}

type chaosCmd struct {
	name string
	run  tea.Cmd
}

// build makes the world: a project with a merge conflict and a change of
// every kind, a linked worktree, a pinned project, one on another machine,
// sessions in every state and accounts with limits.
func (c *chaosRun) build(t *testing.T) {
	t.Helper()

	c.w, c.h = 60+c.r.IntN(140), 15+c.r.IntN(45)
	m := testModelSized(t, c.w, c.h)
	c.m = m
	ws := m.ws

	code := "package a\n\nimport \"fmt\"\n\n// A says hi.\nfunc A(n int) {\n\tfor i := range n {\n\t\tfmt.Println(\"héllo 😀\", i)\n\t}\n}\n"
	texts := map[string]string{
		"a.go": code, "dir/b.txt": numbered(40), "gone.txt": "gone\n", "old name.go": code + "\n// moved\n", "both.go": "package b\n\nvar x = 1\n",
		"notes.md":     "# Notes\n\n- one\n- [ ] two\n\n| a | b |\n|---|---|\n| 1 | ｗｉｄｅ |\n\n> quote [link](https://x.y/z)\n\n```go\nx := 1\n```\n",
		"wide.txt":     strings.Repeat("ｗｉｄｅ 漢字 ", 40) + "\n\ttab\n" + strings.Repeat("e\u0301 👩‍👩‍👧 ", 20) + "\n",
		"deep/d/e/f.c": "int main(void) {\n\treturn 0;\n}\n", ".gitignore": "*.log\n",
	}

	for i := range 60 { // past any window
		texts["long.go"] += strings.Replace(code, "func A", fmt.Sprint("func F", i), 1)
		texts["long.md"] += texts["notes.md"]
	}

	for name, text := range texts {
		mustWrite(t, filepath.Join(ws, name), text)
		c.files = append(c.files, filepath.Join(ws, name))
	}

	slices.Sort(c.files)

	mustGit(t, ws, "init", "-q", "-b", "main")
	mustGit(t, ws, "add", ".")
	mustGit(t, ws, "commit", "-qm", "feat: init")
	mustGit(t, ws, "checkout", "-qb", "feat")
	mustWrite(t, filepath.Join(ws, "both.go"), "package b\n\nvar x = 2\n")
	mustGit(t, ws, "commit", "-qam", "feat: theirs")
	mustGit(t, ws, "checkout", "-q", "main")
	mustWrite(t, filepath.Join(ws, "both.go"), "package b\n\nvar x = 3\n")
	mustGit(t, ws, "commit", "-qam", "fix: ours")

	if out, err := exec.Command("git", "-C", ws, "merge", "-q", "feat").CombinedOutput(); err == nil { //nolint:noctx // it ends by itself
		t.Fatalf("no conflict: %s", out)
	}

	mustGit(t, ws, "mv", "old name.go", "new name.go")
	mustGit(t, ws, "rm", "-q", "gone.txt")
	mustWrite(t, filepath.Join(ws, "dir", "b.txt"), numbered(40, 5))
	mustGit(t, ws, "add", "dir/b.txt")
	mustWrite(t, filepath.Join(ws, "dir", "b.txt"), numbered(40, 5, 35))
	mustWrite(t, filepath.Join(ws, "a.go"), strings.Replace(code, "hi", "hello\n// there", 1))
	mustWrite(t, filepath.Join(ws, "new.txt"), "n1\nn2\n")
	mustWrite(t, filepath.Join(ws, "x.log"), "ignored\n")
	mustWrite(t, filepath.Join(ws, "bin.dat"), "a\x00b")

	linked, other, there := ws+"-feat", filepath.Join(filepath.Dir(ws), "other"), "box:/srv/tool"
	mustMkdir(t, linked)
	mustMkdir(t, other)

	st := m.st
	st.Projects, st.Pinned = append(st.Projects, other), []string{other}
	st.Agents["claude"], st.Agents["codex"] = []string{"claude"}, []string{"codex"}
	st.Seen = map[string][][]string{"claude": {workEnv}}
	st.Settings.Profiles = map[string]map[string][]string{"claude": {"work": workEnv, "fast": {"ANTHROPIC_MODEL=x"}}}
	st.Settings.Usage, st.Settings.Switch, st.Settings.SwitchAt, st.Settings.Hosts = true, "notify", 95, []string{"box", "beast"}
	st.Settings.LSP = map[string][]string{"go": {"no-such-server"}}
	st.Settings.SessHi, st.Settings.Diags = "tint", true

	if c.r.IntN(2) == 0 {
		st.Right, st.WidthR = []string{"git", "machines"}, 30
	}

	wss := []proto.Workspace{
		{Path: ws, Project: ws, Branch: "main", Main: true},
		{Path: linked, Project: ws, Branch: "feat"},
		{Path: other, Project: other, Branch: "main", Main: true},
		{Path: there, Project: there, Branch: "main", Main: true},
	}
	now := time.Now()

	var ss []proto.Session

	for i, status := range []string{"blocked", "running", "idle", "idle", "exited", "asleep", "running", "idle", "idle"} {
		s := proto.Session{SessionSpec: proto.SessionSpec{ID: fmt.Sprint("s", i), Workspace: wss[i%len(wss)].Path, Agent: "claude"}, Status: status}
		s.Program, s.Updated = "claude", now.Add(-time.Duration(i*i)*time.Hour)

		switch i {
		case 1:
			s.Env, s.Model, s.Effort, s.Name = workEnv, "opus", "high", "a session with quite a long name 漢字"
			s.Subagents = []proto.Subagent{{Type: "Explore", Description: "looks around", Started: now}, {Type: "grok", Agent: "grok", Description: "x"}}

		case 2:
			s.Attention, s.Schedules = true, []proto.Schedule{{Every: "5m", Prompt: "look again"}}
		case 3:
			s.ID = "box:" + s.ID // its place is there
		case 5:
			s.HitLimit = &proto.HitLimit{Message: "limit reached", Resets: now.Add(3 * time.Hour)}
		case 7:
			s.Agent, s.Program, s.Workspace = "shell", "sh", ws
		case 8:
			s.Agent, s.Program, s.Workspace = termAgent, "sh", ws
		}

		ss = append(ss, s)
	}

	c.was = proto.Session{SessionSpec: proto.SessionSpec{ID: "gone", Workspace: ws, Agent: "codex"}, Status: "idle"}

	c.update(stateMsg(st))
	c.update(workspacesMsg(wss))
	c.update(sessionsMsg(ss))
	c.update(hostsMsg{
		{Name: "box", State: "connected", Home: "/home/b", System: "linux/arm64", Version: "v1.2.0"},
		{Name: "beast", State: "unreachable", Error: "ssh: connect to host beast port 22: timed out"},
	})
	c.update(foundMsg{{Name: "build", Addr: "me@build.lan", From: "ssh config", Version: "1.2.0"}, {Name: "nas", From: "Tailscale", Offline: true}})
	c.update(usageMsg(c.usage()))
	c.keep(m.refreshGit())
	c.settle()
}

// update hands the model msg and keeps the commands it answers with.
func (c *chaosRun) update(msg tea.Msg) {
	_, cmd := c.m.Update(msg)
	c.keep(cmd)

	for len(c.m.inputs) > 0 { // no daemon reads them
		<-c.m.inputs
	}
}

// keep takes the commands in cmd that may run (chaosRuns); the rest reach
// for a daemon, a program or the desktop, and what they would answer c.answer
// makes up.
func (c *chaosRun) keep(cmd tea.Cmd) {
	if cmd == nil {
		return
	}

	name := runtime.FuncForPC(reflect.ValueOf(cmd).Pointer()).Name()

	if strings.Contains(name, "compactCmds") { // tea.Batch or tea.Sequence
		list := reflect.ValueOf(cmd())
		for i := range list.Len() {
			sub, _ := list.Index(i).Interface().(tea.Cmd)
			c.keep(sub)
		}

		return
	}

	if slices.ContainsFunc(chaosRuns, func(s string) bool { return strings.Contains(name, s) }) {
		c.cmds = append(c.cmds, chaosCmd{name, cmd})
		c.cmds = c.cmds[max(len(c.cmds)-64, 0):]
	}
}

// chaosRuns are the functions whose commands stay in the test's directory:
// they read files there, run git on its repository, or wait on the clock.
var chaosRuns = []string{
	"v2.Tick.", ".flash.", ").refreshGit.", ").loadIndex.", ".(*preview).load.", ".(*preview).loadAll.", ".(*preview).pickRev.", ".(*scmView).",
	".waitSearch.", ".(*quickOpenState).", ").problems.", ").noteGutter.", ".(*quickDiff).", ").stageQuick", ").onCompTick.",
}

// runCmd runs command i and delivers its answer, or keeps it for later.
func (c *chaosRun) runCmd(i int, later bool) string {
	cmd := c.cmds[i]
	c.cmds = slices.Delete(c.cmds, i, i+1)
	msg := cmd.run()

	// How many batches a search comes in hangs on how fast it runs: the last
	// is all of it.
	for {
		if s, ok := msg.(searchMsg); ok && s.partial {
			msg = <-s.ch
		} else if q, ok := msg.(quickTextMsg); ok && q.partial {
			msg = quickTextMsg{q.q, <-q.ch}
		} else {
			break
		}
	}

	name := cmd.name[strings.LastIndex(cmd.name, "/")+1:]

	if later {
		c.late = append(c.late, msg)
		return fmt.Sprintf("%s answers %T, late", name, msg)
	}

	c.deliver(msg)

	return fmt.Sprintf("%s answers %T", name, msg)
}

func (c *chaosRun) deliver(msg tea.Msg) {
	c.update(msg)

	switch msg.(type) {
	case tickMsg, spinMsg, blinkMsg, compTickMsg, hoverTickMsg, diagTickMsg, searchTickMsg, tipWakeMsg, sashMsg, redrawMsg, gitMsg, indexMsg, flashMsg:
		c.old = append(c.old, msg)
		c.old = c.old[max(len(c.old)-16, 0):]
	}
}

// settle runs what is on its way now but the clock's.
func (c *chaosRun) settle() {
	for range 3 {
		for i := 0; i < len(c.cmds); {
			if strings.Contains(c.cmds[i].name, "v2.Tick.") {
				i++
			} else {
				c.runCmd(i, false)
			}
		}
	}
}

// check draws the frame and holds it to what every frame is: as many rows as
// the terminal, each its width, the cursor on it, and the same again, drawn
// a second time or with nothing kept from the frames before.
func (c *chaosRun) check() string {
	m := c.m
	v := m.View()
	kept := v

	// Under this nothing is laid out to fit, it only must not crash: Bubble Tea
	// cuts it to the screen.
	if c.w < 30 || c.h < 6 {
		return ""
	}

	lines := strings.Split(v.Content, "\n")
	if len(lines) != c.h {
		return fmt.Sprintf("%d rows, want %d", len(lines), c.h)
	}

	for y, l := range lines {
		if w := ansi.StringWidth(l); w != c.w {
			return fmt.Sprintf("row %d is %d wide, want %d: %q", y, w, c.w, ansi.Strip(l))
		}
	}

	if p := v.Cursor; p != nil && (p.X < 0 || p.X >= c.w || p.Y < 0 || p.Y >= c.h) {
		return fmt.Sprintf("cursor at %d,%d of %dx%d", p.X, p.Y, c.w, c.h)
	}

	if d := frameDiff(m.View(), v); d != "" {
		return "drawn again: " + d
	}

	if d := freshDiff(m, v); d != "" {
		return "against a fresh frame: " + d
	}

	if d := frameDiff(m.View(), kept); d != "" {
		return "drawn after a fresh one: " + d
	}

	return ""
}

func one[T any](r *rand.Rand, of ...T) T { return of[r.IntN(len(of))] }

// chaosOp is a kind of event; note adds to its line in the log.
type chaosOp struct {
	weight int
	run    func(c *chaosRun, note func(format string, args ...any))
}

var chaosOps = []chaosOp{
	{34, func(c *chaosRun, note func(string, ...any)) {
		for range 1 + c.r.IntN(3) {
			k := one(c.r, chaosKeys...)
			if own := strings.Fields(c.keys); len(own) > 0 && c.r.IntN(3) > 0 {
				k = keyMsg(one(c.r, own...))
			}

			note("key %s ", k.String())
			c.update(k)
		}
	}},
	{12, func(c *chaosRun, note func(string, ...any)) {
		x, y := c.cell()
		b := one(c.r, tea.MouseLeft, tea.MouseLeft, tea.MouseLeft, tea.MouseRight, tea.MouseMiddle)
		mod := one(c.r, 0, 0, 0, 0, tea.ModCtrl, tea.ModShift, tea.ModAlt)

		n := one(c.r, 1, 1, 1, 2, 3)
		note("click %d,%d button %d mod %d, %d times", x, y, b, mod, n)

		for range n {
			c.update(tea.MouseClickMsg{X: x, Y: y, Button: b, Mod: mod})
			c.update(tea.MouseReleaseMsg{X: x, Y: y, Button: b, Mod: mod})
		}
	}},
	{12, func(c *chaosRun, note func(string, ...any)) { // a drag goes on over the events after it
		x, y := c.cell()
		at := tea.Mouse{X: x, Y: y, Button: tea.MouseLeft}

		switch {
		case c.held == nil:
			note("press %d,%d", x, y)

			c.held = &at
			c.update(tea.MouseClickMsg(at))

		case c.r.IntN(3) > 0:
			note("drag to %d,%d", x, y)
			c.update(tea.MouseMotionMsg(at))

		default:
			note("let go at %d,%d", x, y)

			c.held = nil
			c.update(tea.MouseReleaseMsg(at))
		}
	}},
	{8, func(c *chaosRun, note func(string, ...any)) {
		x, y := c.cell()
		note("move to %d,%d", x, y)
		c.update(tea.MouseMotionMsg{X: x, Y: y})
	}},
	{6, func(c *chaosRun, note func(string, ...any)) {
		x, y := c.cell()
		b, n := one(c.r, tea.MouseWheelUp, tea.MouseWheelDown, tea.MouseWheelDown, tea.MouseWheelLeft, tea.MouseWheelRight), one(c.r, 1, 3, 20)
		note("wheel %d at %d,%d, %d times", b, x, y, n)

		for range n {
			c.update(tea.MouseWheelMsg{X: x, Y: y, Button: b})
		}
	}},
	{5, func(c *chaosRun, note func(string, ...any)) {
		c.w, c.h = 20+c.r.IntN(200), 6+c.r.IntN(60)
		if c.r.IntN(4) == 0 {
			c.w, c.h = 1+c.r.IntN(30), 1+c.r.IntN(8)
		}

		note("resize %dx%d", c.w, c.h)
		c.update(tea.WindowSizeMsg{Width: c.w, Height: c.h})
	}},
	{6, func(c *chaosRun, note func(string, ...any)) { // as quick open would
		f := one(c.r, c.files...)
		note("open %s", filepath.Base(f))
		c.keep(c.m.openFileAt(f, c.r.IntN(12), c.r.IntN(10), 0, c.r.IntN(2) == 0))
		c.update(tea.FocusMsg{}) // a key would have brought it
	}},
	{9, func(c *chaosRun, note func(string, ...any)) {
		it := one(c.r, c.m.commands()...)
		note("command %s", it.label)
		c.keep(it.run(c.m))
		c.update(tea.FocusMsg{}) // a key would have run it
	}},
	{6, func(c *chaosRun, note func(string, ...any)) {
		scene := one(c.r, chaosScenes...)
		note("go to %s", scene.name)

		c.m.modal, c.keys = nil, scene.keys
		scene.open(c)
		c.update(tea.FocusMsg{}) // a key would have led there
	}},
	{5, func(c *chaosRun, note func(string, ...any)) {
		text := one(c.r, "fmt", "line 3", "e", "@", ":3", ">git", "日本", "a\tb\nc\r\nd", "héllo 😀", "é", "x.y/z")
		note("paste %q", text)
		c.update(tea.PasteMsg{Content: text})
	}},
	{24, func(c *chaosRun, note func(string, ...any)) {
		if len(c.cmds) > 0 {
			note("%s", c.runCmd(c.r.IntN(len(c.cmds)), c.r.IntN(4) == 0))
		}
	}},
	{6, func(c *chaosRun, note func(string, ...any)) {
		note("settle")
		c.settle()
	}},
	{5, func(c *chaosRun, note func(string, ...any)) {
		if n := len(c.late); n > 0 {
			i := c.r.IntN(n)
			msg := c.late[i]
			c.late = slices.Delete(c.late, i, i+1)

			note("late %T", msg)
			c.deliver(msg)
		}
	}},
	{3, func(c *chaosRun, note func(string, ...any)) {
		if len(c.old) > 0 {
			msg := one(c.r, c.old...)
			note("again %T", msg)
			c.update(msg)
		}
	}},
	{6, func(c *chaosRun, note func(string, ...any)) {
		d := one(c.r, 20*time.Millisecond, 400*time.Millisecond, 3*time.Second, time.Minute, 5*time.Hour)
		note("%v pass", d)
		time.Sleep(d)
	}},
	{18, func(c *chaosRun, note func(string, ...any)) {
		msg := c.answer()
		note("%T", msg)

		if msg != nil {
			c.update(msg)
		}
	}},
	{3, func(c *chaosRun, note func(string, ...any)) { // an agent at work
		f := one(c.r, c.files...)
		text := one(c.r, "", "x\n", numbered(30, c.r.IntN(30)), "<<<<<<< HEAD\na\n=======\nb\n>>>>>>> feat\n", "no end")
		note("%d bytes written to %s", len(text), filepath.Base(f))

		if err := os.MkdirAll(filepath.Dir(f), 0o755); err == nil {
			_ = os.WriteFile(f, []byte(text), 0o644) // a directory now, the model's doing: left so
		}

		c.keep(c.m.refreshGit())
	}},
}

// chaosScene is a place to be, which few random keys lead to, and the keys
// that do something there: they are pressed more often until the next scene.
type chaosScene struct {
	name, keys string
	open       func(c *chaosRun)
}

var chaosScenes = []chaosScene{
	{"Files", "j k space enter m R d N F . C shift+down ctrl+x ctrl+c ctrl+v D right left esc", func(c *chaosRun) { c.keep(c.m.visitView(viewFiles)) }},
	{"Changes", "j k space enter o v O a u { } d c H B m right left", func(c *chaosRun) { c.keep(c.m.visitView(viewGit)) }},
	{"Sessions", "j k space enter p f R w z x m alt+up alt+down right left", func(c *chaosRun) { c.keep(c.m.visitView(viewAgents)) }},
	{"a search", "j k space enter t C x left right alt+c alt+r ctrl+i / down", func(c *chaosRun) {
		c.keep(c.m.openSearch())
		c.update(tea.PasteMsg{Content: one(c.r, "line", "a", "é", "x")})
		c.update(searchTickMsg(c.m.sr.gen))
		c.settle()
		c.update(keyMsg("enter"))
	}},
	{"a diff", "j k ] [ } { s z v w shift+down c C y m O H ctrl+f enter space", (*chaosRun).diff},
	{"all changes", "j k ] [ } { s z space enter shift+down c C m O ctrl+f G g", (*chaosRun).all},
	{"a note", "c C enter j k ] m s down up esc", func(c *chaosRun) {
		c.all()
		c.press("]", "j", "shift+down", "c")
		c.update(tea.PasteMsg{Content: "why 漢字 this"})
		c.press("enter")
	}},
	{"rendered Markdown", "j k s p g G ctrl+f / m w alt+v down up enter", func(c *chaosRun) {
		c.file(one(c.r, "notes.md", "long.md"))
		c.press(one(c.r, "ctrl+shift+v", "alt+v"))
	}},
	{"a conflict", "down up ctrl+z ctrl+y enter backspace alt+f5 ctrl+f", func(c *chaosRun) {
		c.file("both.go")
		c.press("down", "down", "down", "down")
		c.m.pv.acceptAtCursor(c.m, c.r.IntN(3))
	}},
	{"find and replace", "enter tab down up alt+c alt+w alt+r alt+p x backspace esc f3 shift+f3 ctrl+z", func(c *chaosRun) {
		c.file(one(c.r, "a.go", "dir/b.txt", "wide.txt", "long.go"))
		c.press("ctrl+h")
		c.update(tea.PasteMsg{Content: one(c.r, "n", "漢", "line 3")})
	}},
	{"find in a terminal", "enter down up alt+c alt+r x backspace esc", func(c *chaosRun) {
		c.keep(c.m.switchSession("s2"))
		c.update(screenMsg{c.m.term.flight, c.screen(), nil, c.m.term.seq})
		c.m.focus = onMain
		c.press("ctrl+f")
		c.update(tea.PasteMsg{Content: one(c.r, "line", "i", "漢")})
		c.update(termTextMsg{t: &c.m.term, id: "s2", lines: ansiLines(c.screen().Lines), seq: c.m.term.find.seq})
	}},
	{"typing on a host", "a b x backspace left enter esc", func(c *chaosRun) {
		c.keep(c.m.switchSession("box:s3"))
		c.m.focus = onMain

		for range 2 + c.r.IntN(10) {
			c.update(screenMsg{c.m.term.flight, c.echoed(&c.m.term), nil, c.m.term.seq})
			c.press(one(c.r, "a", "b", "é", "backspace"))
		}
	}},
	{"Usage", "j k enter space alt+up alt+down alt+shift+up a esc", func(c *chaosRun) {
		c.keep(c.m.visitView(viewUsage))
		c.update(usageMsg(c.usage()))
	}},
	{"Machines", "j k left right enter n m r u x a", func(c *chaosRun) { c.keep(c.m.openMachines("box")) }},
	{"Settings", "down up enter space left right ] [ / tab x esc", func(c *chaosRun) { c.press("ctrl+,") }},
	{"groups", "ctrl+1 ctrl+2 ctrl+shift+up ctrl+shift+pgdown ctrl+\\ ctrl+w ctrl+tab", func(c *chaosRun) {
		c.file("a.go")
		c.press("ctrl+\\")
		c.diff()
		c.press("ctrl+\\")
	}},
}

func (c *chaosRun) press(keys ...string) {
	for _, k := range keys {
		c.update(keyMsg(k))
	}
}

// file opens a file of the worktree, read.
func (c *chaosRun) file(name string) {
	c.keep(c.m.openFile(filepath.Join(c.m.ws, name), false))
	c.settle()
	c.m.focus = onMain
}

// diff opens the diff of a change, inline or split.
func (c *chaosRun) diff() {
	st := c.m.scm.status[c.m.ws]
	if all := slices.Concat(st.Conflicts, st.Staged, st.Changes); len(all) > 0 {
		c.keep(c.m.openDiff(c.m.ws, one(c.r, all...), false))
		c.settle()
		c.m.focus = onMain
	}
}

// all opens the worktree's changes in one tab.
func (c *chaosRun) all() {
	c.keep(c.m.openAll(c.m.ws))
	c.settle()
	c.m.focus = onMain
}

func ansiLines(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = ansi.Strip(l)
	}

	return out
}

var chaosWeight = func() (n int) {
	for _, op := range chaosOps {
		n += op.weight
	}

	return n
}()

// cell is a cell of the terminal, now and then one off it, as a drag past the
// window's edge reports in some terminals.
func (c *chaosRun) cell() (x, y int) {
	if c.r.IntN(20) == 0 {
		return c.r.IntN(c.w+4) - 2, c.r.IntN(c.h+4) - 2
	}

	return c.r.IntN(c.w), c.r.IntN(c.h)
}

// screen is a session's screen: colors, wide text, links, a picture's cells.
func (c *chaosRun) screen() proto.Screen {
	cols, rows := 1+c.r.IntN(200), 1+c.r.IntN(60)
	scr := proto.Screen{Cols: cols, CursorX: c.r.IntN(cols), CursorY: c.r.IntN(rows), CursorVisible: c.r.IntN(3) > 0, CursorStyle: c.r.IntN(7)}
	scr.AltScreen, scr.Mouse, scr.Scrollback, scr.Pushed, scr.Version = c.r.IntN(4) == 0, c.r.IntN(4) == 0, c.r.IntN(300), c.r.IntN(300), c.r.IntN(3)

	for y := range rows {
		l := one(c.r, "", "\x1b[38;5;30m● line\x1b[m \x1b[1mdone\x1b[m a.go:3:2", "漢字 ｗｉｄｅ \x1b[48;2;9;9;9mbg", "\x1b]8;;https://x.y\x1b\\link\x1b]8;;\x1b\\ https://x.y/"+strings.Repeat("z", 90),
			"👩‍👩‍👧 é \U0010EEEE", strings.Repeat("─", 250), "\x1b[7mreverse", fmt.Sprint("dir/b.txt:", y))
		scr.Lines = append(scr.Lines, ansi.Truncate(l, cols, "")) // the emulator's rows are never wider
	}

	return scr
}

// echoed is t's screen as an app that got some of what was typed ahead draws
// it, or any other.
func (c *chaosRun) echoed(t *term) proto.Screen {
	e, scr := t.echo, t.scr
	if len(e.keys) == 0 || c.r.IntN(5) == 0 {
		return c.screen()
	}

	scr.Lines = slices.Clone(scr.Lines)
	e.own, e.keys = 1, e.keys[:1+c.r.IntN(len(e.keys))]
	e.draw(&scr)

	return scr
}

// usage are accounts and limits as the daemon asks for them.
func (c *chaosRun) usage() proto.Usage {
	u := proto.Usage{Accounts: []proto.Account{
		{Agent: "claude", Name: "default", Plan: "Max 5x", Checked: time.Now()},
		{Agent: "claude", Name: ".claude-work", Env: workEnv, Plan: "Team 5x", Note: one(c.r, "", "paused: its sign-in lapsed")},
		{Agent: "codex", Name: "default", Plan: "Free"},
		{Agent: "grok", Name: "default", Note: "signed out"},
	}}

	for i := range u.Accounts {
		for _, l := range []proto.Limit{{Window: "5h"}, {Window: "7d"}, {Window: "7d", Model: "Fable"}, {Window: "1mo", Pool: "Claude and GPT"}} {
			if c.r.IntN(3) > 0 {
				l.Percent, l.Resets = float64(c.r.IntN(101)), time.Now().Add(time.Duration(c.r.IntN(200))*time.Hour)
				u.Accounts[i].Limits = append(u.Accounts[i].Limits, l)
			}
		}
	}

	if c.r.IntN(3) == 0 {
		u.Offer = map[string][]string{"claude": workEnv}
	}

	u.Accounts = u.Accounts[:c.r.IntN(5)]

	return u
}

// answer is a message a daemon, a language server or the terminal sends, as
// what is asked for now or as one too late.
func (c *chaosRun) answer() tea.Msg {
	m, r := c.m, c.r
	id := c.was.ID

	if len(m.sessions) > 0 {
		id = one(r, id, one(r, m.sessions...).ID, cmp.Or(m.sess, id), cmp.Or(m.tv.id, id))
	}

	var fail error
	if r.IntN(4) == 0 {
		fail = errors.New("it failed\nfor a reason 漢字")
	}

	seq := func(n int) int { return n - b2i(r.IntN(4) == 0) } // or the one before

	switch r.IntN(32) {
	case 0, 1, 2, 3, 4:
		t := &m.term
		if r.IntN(3) == 0 {
			t = &m.tv.term
		}

		return screenMsg{cmp.Or(t.flight, id), c.echoed(t), fail, seq(t.seq)}

	case 5, 6, 7:
		ss := slices.Clone(m.sessions)
		if len(ss) == 0 {
			return sessionsMsg{c.was}
		}

		i := r.IntN(len(ss))
		s := &ss[i]

		switch r.IntN(8) {
		case 0:
			c.was = *s
			ss = slices.Delete(ss, i, i+1)

		case 1:
			if m.session(c.was.ID) == nil {
				ss = append(ss, c.was)
			}

		case 2:
			s.Attention = !s.Attention
		case 3:
			s.Title, s.Name = one(r, "", "✳ title 漢字", strings.Repeat("long ", 20)), one(r, "", "n", "名前")
		case 4:
			s.HitLimit = one(r, nil, &proto.HitLimit{Message: "limit", Resets: time.Now().Add(time.Hour)})
		case 5:
			s.Env, s.Conversation = one[[]string](r, nil, workEnv), one(r, nil, &proto.Conversation{Agent: "claude", ID: "c1", Env: workEnv})
		case 6:
			s.Interrupted = one(r, "", "running", "blocked", "shell")
		default:
			s.Status, s.Updated, s.ExitCode, s.Shell = one(r, "blocked", "running", "idle", "asleep", "exited"), time.Now(), r.IntN(3), r.IntN(5) == 0
		}

		return sessionsMsg(ss)

	case 8, 9, 10:
		return stateMsg(c.state())
	case 11:
		wss := slices.Clone(m.wss)

		switch i := r.IntN(len(wss) + 1); {
		case i == len(wss) || i == 0:
			wss = append(wss, proto.Workspace{Path: fmt.Sprintf("%s-%d", c.files[0], len(wss)), Project: wss[0].Project, Branch: "fix/ａ", Parent: one(r, "", wss[0].Path)})
		case r.IntN(2) == 0:
			wss = slices.Delete(wss, i, i+1)
		default:
			wss[i].Branch = one(r, "", "main", "feat/a-long-branch-name")
		}

		return workspacesMsg(wss)

	case 12:
		hs := slices.Clone(m.hosts)
		for i := range hs {
			hs[i].State, hs[i].Error = one(r, "connecting", "connected", "unreachable"), one(r, "", "timed out")
			hs[i].Old = r.IntN(4) == 0
		}

		return hostsMsg(hs)

	case 13:
		return usageMsg(c.usage())
	case 14:
		return eventMsg{Kind: one(r, "screen", "state", "sessions", "workspaces", "hosts", "usage", "update"), ID: id}
	case 15:
		return termTextMsg{t: &m.term, id: id, seq: seq(m.term.find.seq), lines: c.screen().Lines, move: r.IntN(4) - 1, err: fail}
	case 16:
		n := len(m.pv.plain)
		ds := map[string][]lsp.Diagnostic{}

		for range r.IntN(3) {
			line := r.IntN(n + 3) // past the end: the text moved on
			f := one(r, c.files...)
			ds[f] = append(ds[f], lsp.Diagnostic{Line: line, Col: r.IntN(9), EndLine: line + r.IntN(2), EndCol: r.IntN(20), Severity: r.IntN(5), Message: "wrong 漢字\nhere", Source: "vet"})
		}

		return diagMsg(ds)

	case 17:
		return compMsg{seq(m.pv.comp.seq), []compItem{{label: "Println", detail: "func(a ...any)", text: "Println", filter: "Println", col: -1}, {label: "漢字", text: "漢字", filter: "e", col: r.IntN(9)}}}
	case 18:
		return hoverMsg{seq(m.pv.hov.seq), one(r, "", "```go\nfunc A(n int)\n```\n\nA says **hi**.", strings.Repeat("words ", 60)), fail}
	case 19:
		return sigMsg{seq(m.pv.sig.seq), one(r, nil, &lsp.Signature{Label: "Println(a ...any)", From: 8, To: 16, Doc: "prints"})}
	case 20:
		var locs []lsp.Location
		for range r.IntN(4) {
			locs = append(locs, lsp.Location{Path: one(r, c.files...), Line: r.IntN(12), Col: r.IntN(9), EndLine: r.IntN(12), EndCol: r.IntN(20)})
		}

		return lspMsg{r.IntN(2) == 0, locs, fail}

	case 21:
		return symbolsMsg{cmp.Or(m.pv.path, c.files[0]), one(r, "@", "@:"), []lsp.Symbol{{Name: "A", Kind: 12, Line: 5, Col: 5, EndCol: 6, From: 5, To: 9}, {Name: "x", Container: "A", Kind: 13, Line: 99}}, fail}
	case 22:
		return updateMsg{Current: "v1.0.0", Latest: "v1.1.0", Notes: "## v1.1.0\n\n- more", State: one(r, "", "checking", "current", "available", "downloading", "ready", "error"), Done: 3, Total: 9, Error: "no network"}
	case 23:
		return one[tea.Msg](r, tea.BlurMsg{}, tea.FocusMsg{}, tea.ModeReportMsg{Mode: ansi.ModeUnicodeCore, Value: ansi.ModeSet}, tea.KeyboardEnhancementsMsg{Flags: 1})
	case 24:
		return one[tea.Msg](r, tea.BackgroundColorMsg{Color: one(r, color.White, color.Black)}, tea.ForegroundColorMsg{Color: color.White})
	case 25:
		return focusSessionMsg(id)
	case 26:
		return wokeMsg{id, fail}
	case 27:
		return actionsMsg{root: m.ws, path: m.pv.path, acts: []lsp.Action{{Title: "Extract 漢字", Kind: "refactor.extract"}, {Title: "Fix", Kind: "quickfix"}}, err: fail}
	case 28:
		return newWorkspaceMsg(one(r, m.wss...))
	case 29:
		return one[tea.Msg](r, besideMsg(c.was), newSessionMsg(c.was), notesSentMsg{ws: m.ws, to: "s1", notes: m.notes(m.ws), err: fail})
	case 30:
		return draftsMsg{{WS: m.ws, Path: one(r, c.files...), Text: "draft\n"}, {WS: m.ws, Name: "Untitled-1", Text: "u\n"}}
	}

	return one[tea.Msg](r, disconnectedMsg{}, reconnectMsg{err: fail}, diagFailMsg{"gopls", c.files[0], errors.New("no such server")})
}

// state is the state another TUI or the CLI made of it, read off the wire.
func (c *chaosRun) state() proto.State {
	m, r := c.m, c.r

	var st proto.State

	b, _ := json.Marshal(m.st) // it came off the wire
	_ = json.Unmarshal(b, &st)

	s := &st.Settings

	switch r.IntN(14) {
	case 0:
		s.Theme = one(r, "vscode", "vscode-dark", "vscode-light", "terminal")
	case 1:
		s.Icons = one(r, "ascii", "nerd")
	case 2:
		s.DiffView = one(r, "inline", "split")
	case 3:
		s.Menu = one(r, "button", "row", "off")
	case 4:
		s.Wrap = !s.Wrap
	case 5:
		s.TabSize, s.MDWidth = one(r, 2, 4, 8), one(r, 0, 20, 80)
	case 6:
		s.SessHi = one(r, "tint", "steady", "off")
	case 7:
		s.Files, s.Changes, s.Machines, s.Usage = r.IntN(4) > 0, r.IntN(4) > 0, r.IntN(4) > 0, r.IntN(4) > 0
	case 8:
		s.Colors = one(r, nil, map[string]string{"text_sel_bg": "#ff0000", "panel_border": "#00ff00", "sel_bg": "3"})
	case 9:
		st.Width, st.WidthR, st.TermH = one(r, 1, 30, 200), one(r, 1, 30, 200), one(r, 1, 12, 200)
	case 10:
		all := slices.Clone(viewKeys)
		r.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
		n := r.IntN(len(all) + 1)
		st.Left, st.Right = all[:n], all[n:]

	case 11:
		st.Pinned = one(r, nil, st.Projects)
	case 12:
		st.Drafts = map[string]string{notesKey(m.ws): `[{"root":` + strconv.Quote(m.ws) + `,"path":"dir/b.txt","from":5,"to":5,"code":"line 5","text":"why 漢字? ` + strings.Repeat("long ", 30) + `"}]`, m.ws: "fix: a draft"}
	default:
		s.Hidden, s.Diags = !s.Hidden, !s.Diags
	}

	return st
}
