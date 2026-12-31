package daemon

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/xseman/pando/internal/proto"
)

// sleeper is a process that runs until the test ends, to stand for a claude.
func sleeper(t *testing.T) int {
	t.Helper()

	c := exec.Command("sleep", "60")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = c.Process.Kill(); _ = c.Wait() })

	return c.Process.Pid
}

// Claude rewrites sessions/<pid>.json in place: a read between the truncate
// and the write sees half a file, which is not the process being gone.
func TestReadClaudeTornWrite(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())

	pid := sleeper(t)
	fakeClaudeProc(t, claudeProcess{PID: pid, SessionID: "conv", Kind: "bg", JobID: "job1"})

	whole := []byte(mustRead(t, filepath.Join(claudeDir(), "sessions", strconv.Itoa(pid)+".json")))
	reads := 0

	tornFor := func(n int) func() ([]byte, error) { // the file as n looks at it find it half written
		reads = 0

		return func() ([]byte, error) {
			reads++
			if reads <= n {
				return whole[:len(whole)/2], nil
			}

			return whole, nil
		}
	}

	for _, n := range []int{1, tornRetries} {
		if p, ok := parseClaude(tornFor(n)); !ok || p.SessionID != "conv" || p.bgJob() != "job1" {
			t.Fatalf("a file half-written for %d reads: ok %v %+v", n, ok, p)
		}
	}
	// One that never parses is given up on, not waited for.
	if _, ok := parseClaude(tornFor(tornRetries + 1)); ok || reads != tornRetries+1 {
		t.Fatalf("a file that never parses: ok %v after %d reads", ok, reads)
	}
}

// A background job is what a restart attaches to, even when a process left
// of the session before it still shows the same conversation and its file
// sorts first.
func TestHolderPrefersBackgroundJob(t *testing.T) {
	needProc(t)

	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())

	a, b := sleeper(t), sleeper(t)
	if strconv.Itoa(a) > strconv.Itoa(b) {
		a, b = b, a // a's file is read first
	}

	fakeClaudeProc(t, claudeProcess{PID: a, SessionID: "conv", Kind: "interactive"})
	fakeClaudeProc(t, claudeProcess{PID: b, SessionID: "conv", Kind: "bg", JobID: "job1"})

	if pid, job := (claudeSource{}).holder(proto.Conversation{Agent: "claude", ID: "conv"}); pid != b || job != "job1" {
		t.Fatalf("holder %d %q, want the job %d", pid, job, b)
	}
	// Without a job, the other process is the holder.
	fakeClaudeProc(t, claudeProcess{PID: b, SessionID: "other", Kind: "bg", JobID: "job1"})

	if pid, job := (claudeSource{}).holder(proto.Conversation{Agent: "claude", ID: "conv"}); pid != a || job != "" {
		t.Fatalf("holder %d %q, want %d", pid, job, a)
	}
}

// `claude agents` writes no sessions file of its own: the job it shows is
// the one its title names, when no other job has that name.
func TestOpenAgentsViewByTitle(t *testing.T) {
	needProc(t)

	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())

	view := exec.Command("sh", "-c", "sleep 60; :", "sh", "agents")
	if err := view.Start(); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = view.Process.Kill(); _ = view.Wait() })
	// Start may return before the exec: until then it reads as this process, then as none.
	waitFor(t, "the view to run", func() bool { return slices.Contains(cmdline(view.Process.Pid), "agents") })

	a, b, c := sleeper(t), sleeper(t), sleeper(t)
	fakeClaudeProc(t, claudeProcess{PID: a, SessionID: "conv-a", Kind: "bg", JobID: "job-a", Name: "#12 fix login"})
	fakeClaudeProc(t, claudeProcess{PID: b, SessionID: "conv-b", Kind: "bg", JobID: "job-b", Name: "add search"})
	fakeClaudeProc(t, claudeProcess{PID: c, SessionID: "conv-c", Kind: "bg", JobID: "job-c", Name: "add search"})

	id, job, name, byUser, worker := (claudeSource{}).open(view.Process.Pid, "✳ #12 fix login")
	if id != "conv-a" || job != "job-a" || name != "#12 fix login" || byUser || worker != a {
		t.Fatalf("open %q %q %q %v %d, want job-a", id, job, name, byUser, worker)
	}

	for _, title := range []string{"add search", "Claude Code", ""} {
		if id, _, _, _, _ := (claudeSource{}).open(view.Process.Pid, title); id != "" {
			t.Fatalf("title %q opened %q, want none", title, id)
		}
	}
}

// A file left by a claude that exited is skipped, whatever it holds.
func TestClaudeProcessesSkipsTheGone(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())

	c := exec.Command("true")
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}

	gone := c.Process.Pid

	b, err := json.Marshal(claudeProcess{PID: gone, SessionID: "conv", Kind: "bg", JobID: "job1"})
	if err != nil {
		t.Fatal(err)
	}

	mustWrite(t, filepath.Join(claudeDir(), "sessions", strconv.Itoa(gone)+".json"), string(b))

	if ps := claudeProcesses(claudeDir()); len(ps) != 0 {
		t.Fatalf("a gone process listed: %+v", ps)
	}
}

// An agent started in a config of its own (CLAUDE_CONFIG_DIR, CODEX_HOME…)
// resumes in it, whether or not pando can tell its conversation: the
// variables [resume_env] names go before the command.
func TestResumeCarriesAgentEnv(t *testing.T) {
	needProc(t)

	boot := start(t)

	d := boot()
	defer d.Close()

	ws := t.TempDir()
	agent := filepath.Join(ws, "myagent")
	mustScript(t, agent, "#!/bin/sh\necho AGENT UP\nsleep 300\n")

	d.mu.Lock()
	d.state.Resume = map[string][]string{"myagent": {"myagent", "--last"}}
	d.state.ResumeEnv = map[string][]string{"myagent": {"MYAGENT_HOME", "MYAGENT_UNSET"}}
	d.mu.Unlock()

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": ws, "cmd": []string{"sh"}}, &s)
	call(t, "session.input", proto.InputParams{ID: s.ID, Text: "MYAGENT_HOME='/tmp/my home' ./myagent\r"}, nil)

	sess := d.sessions[s.ID]

	var got proto.SessionSpec

	waitFor(t, "the agent to be recognised", func() bool { got = remembered(d, sess); return got.Resume != nil })

	if want := []string{"MYAGENT_HOME='/tmp/my home'", "myagent", "--last"}; !reflect.DeepEqual(got.Resume, want) {
		t.Fatalf("resume %q, want %q", got.Resume, want)
	}
}

// claude_background continues a claude conversation as a background session
// through pando itself; other programs, and claude with it off, as they are.
func TestByIDInBackground(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	d := &Daemon{}
	d.state.ResumeID = map[string][]string{"claude": {"claude", "--resume", "{id}"}, "other": {"other", "{id}"}}
	d.state.Settings.ClaudeBg = true

	if got := d.byID("claude", "c1"); !reflect.DeepEqual(got, []string{shellWord(exe), "claude", "--resume", "c1"}) {
		t.Fatalf("in the background: %q", got)
	}

	if got := d.byID("other", "c1"); !reflect.DeepEqual(got, []string{"other", "c1"}) {
		t.Fatalf("another program: %q", got)
	}

	d.state.Settings.ClaudeBg = false

	if got := d.byID("claude", "c1"); strings.Join(got, " ") != "claude --resume c1" {
		t.Fatalf("off: %q", got)
	}
}

// A transcript is read a piece at a time as claude appends to it, and again from
// the start once it is rewritten: the titles found are those in the whole, the
// later ones winning.
func FuzzTranscriptTitles(f *testing.F) {
	f.Add([]byte(`{"type":"ai-title","aiTitle":"A"}`+"\n"+`{"type":"custom-title","customTitle":"C"}`+"\n"+`{"type":"ai-title","aiTitle":"B"}`+"\n"), 1)
	f.Add([]byte(`{"type":"ai-title","aiTitle":"  "}`+"\n{}\n"), 0)
	f.Add([]byte(`{"type":"custom-title","customTitle":"\u00e1"}`+"\n"), 3)

	f.Fuzz(func(t *testing.T, b []byte, at int) {
		dir := t.TempDir()
		pieces, whole := titleScan{path: filepath.Join(dir, "pieces")}, titleScan{path: filepath.Join(dir, "whole")}

		cut := (at%(len(b)+1) + len(b) + 1) % (len(b) + 1) // anywhere, inside a line too

		for _, text := range []string{string(b) + string(b), string(b[:cut]), string(b)} { // rewritten shorter, then appended to
			mustWrite(t, pieces.path, text)
			pieces.read()
		}

		mustWrite(t, whole.path, string(b))
		whole.read()

		if pieces.custom != whole.custom || pieces.ai != whole.ai || pieces.tail != whole.tail {
			t.Fatalf("in pieces %+v, whole %+v", pieces, whole)
		}

		if c, a := whole.custom, whole.ai; c != strings.TrimSpace(c) || a != strings.TrimSpace(a) {
			t.Fatalf("untrimmed %q %q", c, a)
		}
	})
}

// title reads only what claude appended since the last read, and a line
// still being written waits for its line break.
func TestTranscriptTitleAppends(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())

	path := filepath.Join(claudeDir(), "projects", "-ws", "conv-t.jsonl")
	mustWrite(t, path, `{"type":"ai-title","aiTitle":"First"}`+"\n")

	c := proto.Conversation{Agent: "claude", ID: "conv-t"}
	title := func() string { return claudeSource{}.title(c) }

	if got := title(); got != "First" {
		t.Fatalf("ai-title: %q", got)
	}

	appendTo := func(s string) {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := f.WriteString(s); err != nil {
			t.Fatal(err)
		}

		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}

	appendTo(`{"type":"custom-title","customTitle":"By hand"`)

	if got := title(); got != "First" {
		t.Fatalf("half a line counted: %q", got)
	}

	appendTo("}\n" + `{"type":"ai-title","aiTitle":"Later"}` + "\n")

	if got := title(); got != "By hand" {
		t.Fatalf("a title set by hand wins over a generated one: %q", got)
	}
	// Rewritten shorter, it is read again from the start.
	mustWrite(t, path, `{"type":"ai-title","aiTitle":"New"}`+"\n")

	if got := title(); got != "New" {
		t.Fatalf("rewritten: %q", got)
	}
}

// subagents lists what a conversation runs now, oldest first: a subagent
// started, or resumed, and not finished. A finished one, or one left
// unwritten past subagentStale, is gone; one caught half written comes once
// it parses.
func TestClaudeSubagents(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())

	c := proto.Conversation{Agent: "claude", ID: "conv-s"}
	now := time.Now().Truncate(time.Second)
	list := func() []proto.Subagent { return claudeSubagents(c, now) }

	if got := list(); got != nil {
		t.Fatalf("no transcript yet: %v", got)
	}

	mustWrite(t, filepath.Join(claudeDir(), "projects", "-ws", "conv-s.jsonl"), "{}\n")

	if got := list(); got != nil {
		t.Fatalf("no subagents directory yet: %v", got)
	}

	dir := filepath.Join(claudeDir(), "projects", "-ws", "conv-s", "subagents")
	meta := func(id, body string, at time.Time) {
		t.Helper()

		p := filepath.Join(dir, "agent-"+id+".meta.json")
		mustWrite(t, p, body)

		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}

	meta("b", `{"agentType":"Explore","description":"Second"}`, now.Add(-time.Minute))
	meta("a", `{"agentType":"deep-task","description":"First"}`, now.Add(-2*time.Minute))
	mustWrite(t, filepath.Join(dir, "agent-a.jsonl"), "{}\n") // written since: it still started with its meta
	meta("done", `{"agentType":"Explore","description":"Done","finished":true}`, now.Add(-3*time.Minute))
	meta("stale", `{"agentType":"Explore","description":"Crashed"}`, now.Add(-time.Hour))
	meta("torn", `{"agentType":"Expl`, now)

	first := proto.Subagent{Type: "deep-task", Description: "First", Started: now.Add(-2 * time.Minute)}
	second := proto.Subagent{Type: "Explore", Description: "Second", Started: now.Add(-time.Minute)}

	if got := list(); !slices.Equal(got, []proto.Subagent{first, second}) {
		t.Fatalf("the running ones, oldest first: %v", got)
	}

	meta("b", `{"agentType":"Explore","description":"Second","finished":true}`, now)
	meta("torn", `{"agentType":"Explore","description":"Whole"}`, now)

	whole := proto.Subagent{Type: "Explore", Description: "Whole", Started: now}
	if got := list(); !slices.Equal(got, []proto.Subagent{first, whole}) {
		t.Fatalf("finished leaves, the torn one comes whole: %v", got)
	}
	// Resumed after it finished: claude drops "finished" from its meta.
	meta("b", `{"agentType":"Explore","description":"Second"}`, now.Add(time.Second))

	resumed := proto.Subagent{Type: "Explore", Description: "Second", Started: now.Add(time.Second)}
	if got := list(); !slices.Equal(got, []proto.Subagent{first, whole, resumed}) {
		t.Fatalf("resumed, a finished one is back: %v", got)
	}

	meta("b", `{"agentType":"Explore","description":"Second","finished":true}`, now.Add(2*time.Second))

	if got := list(); !slices.Equal(got, []proto.Subagent{first, whole}) {
		t.Fatalf("finished again, it leaves again: %v", got)
	}
	// A stale one that writes again, after a tool call longer than the
	// window, is back.
	jsonl := filepath.Join(dir, "agent-stale.jsonl")
	mustWrite(t, jsonl, "{}\n")

	if got := list(); len(got) != 3 || got[0].Description != "Crashed" {
		t.Fatalf("written again, the stale one is back: %v", got)
	}
	// What its last reply ran on, and the conversation's own: a line that
	// is no reply says nothing, and nothing new keeps what was read.
	reply := func(model, effort string) string {
		return `{"message":{"model":"` + model + `","role":"assistant"},"effort":"` + effort + `"}` + "\n"
	}

	mustWrite(t, jsonl, reply("claude-opus-5-5", "low")+reply("claude-haiku-5-5", "high")+`{"toolUseResult":"\"effort\":\"max\""}`+"\n")

	if got := list(); got[0].Model != "claude-haiku-5-5" || got[0].Effort != "high" || got[1].Model != "" {
		t.Fatalf("a subagent's last reply: %+v", got)
	}

	if r := claudeModel(c); r.model != "" || r.effort != "" {
		t.Fatalf("no reply in the conversation yet: %+v", r)
	}

	conv := filepath.Join(claudeDir(), "projects", "-ws", "conv-s.jsonl")
	mustWrite(t, conv, reply("claude-fable-5-2", "medium")+`{"type":"user"}`+"\n")

	if r := claudeModel(c); r.model != "claude-fable-5-2" || r.effort != "medium" {
		t.Fatalf("the conversation's last reply: %+v", r)
	}

	mustWrite(t, conv, reply("claude-fable-5-2", "medium")+`{"type":"user"}`+"\n"+`{"type":"user"}`+"\n")

	if r := claudeModel(c); r.model != "claude-fable-5-2" || r.effort != "medium" || r.hitLimit != nil {
		t.Fatalf("grown by no reply, it keeps the last: %+v", r)
	}

	// A turn that stopped at a plan limit ends in claude's API error line;
	// the lines claude adds after it are no turn, a new prompt is.
	limit := `{"type":"assistant","timestamp":"2026-11-15T13:33:47.876Z","message":{"model":"<synthetic>","role":"assistant","content":[{"type":"text","text":"You've hit your 5-hour limit · resets 3pm (Europe/Bratislava)"}]},"error":"rate_limit","isApiErrorMessage":true}` + "\n"
	appendTo(t, conv, `{"type":"user","message":{"role":"user","content":"go on"}}`+"\n"+limit+`{"type":"last-prompt"}`+"\n")

	want := proto.HitLimit{Message: "You've hit your 5-hour limit · resets 3pm (Europe/Bratislava)", Resets: time.Date(2026, 11, 15, 14, 0, 0, 0, time.UTC)}
	if r := claudeModel(c); r.model != "claude-fable-5-2" || r.hitLimit == nil || *r.hitLimit != want {
		t.Fatalf("stopped at the limit, on the model it ran on: %+v %+v", r, r.hitLimit)
	}

	appendTo(t, conv, `{"type":"user","message":{"role":"user","content":"go on"}}`+"\n")

	if r := claudeModel(c); r.hitLimit != nil {
		t.Fatalf("a new prompt ends the stop: %+v", r.hitLimit)
	}

	// Moved to another profile, the transcript there is a link to it: the
	// limit it ends in is the one the profile it left hit, one after the
	// move this profile's.
	appendTo(t, conv, limit)

	link := filepath.Join(t.TempDir(), "conv-s.jsonl")
	if err := os.Symlink(conv, link); err != nil {
		t.Fatal(err)
	}

	if r := claudeRuns(link); r.hitLimit != nil {
		t.Fatalf("the limit of the profile it left: %+v", r.hitLimit)
	}

	appendTo(t, conv, strings.Replace(limit, "2026-11-15T13:33:47.876Z", time.Now().Add(time.Minute).UTC().Format(time.RFC3339), 1))

	if r := claudeRuns(link); r.hitLimit == nil {
		t.Fatal("a limit after the move")
	}

	// Claude can set the link aside and start a transcript of its own in the
	// profile it moved to: that one is read, not the one it left.
	moved := proto.Conversation{Agent: "claude", ID: "conv-s", Env: []string{"CLAUDE_CONFIG_DIR=" + t.TempDir()}}
	mustWrite(t, filepath.Join(claudeDirIn(moved.Env), "projects", "-ws", "conv-s.jsonl"), reply("claude-opus-5-5", "high"))
	claudeSubagents(moved, now)

	if r := claudeModel(moved); r.model != "claude-opus-5-5" || r.hitLimit != nil {
		t.Fatalf("the transcript in the profile it moved to: %+v %+v", r, r.hitLimit)
	}
}

// A limit message names its reset in its own zone, a time alone the next
// one after it was printed, with a date the next such day.
func TestClaudeResets(t *testing.T) {
	at := time.Date(2026, 11, 15, 22, 10, 0, 0, time.UTC) // 23:10 in Bratislava

	for msg, want := range map[string]time.Time{
		"You've hit your 5-hour limit · resets 11:30pm (Europe/Bratislava)":                              time.Date(2026, 11, 15, 22, 30, 0, 0, time.UTC),
		"You've hit your 5-hour limit · resets 3pm (Europe/Bratislava)":                                  time.Date(2026, 11, 16, 14, 0, 0, 0, time.UTC),
		"You've hit your 5-hour limit · resets 12am (Europe/Bratislava)":                                 time.Date(2026, 11, 15, 23, 0, 0, 0, time.UTC),
		"You've hit your Fable limit · resets Nov 18, 7am (Europe/Bratislava). /model to switch models.": time.Date(2026, 11, 18, 6, 0, 0, 0, time.UTC),
		"You've hit your weekly limit · resets Jan 2, 1pm (Europe/Bratislava)":                           time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC),
		"API Error: Rate limited": {},
	} {
		if got := claudeResets(msg, at); !got.Equal(want) {
			t.Errorf("%q: %v, want %v", msg, got, want)
		}
	}
}

// A profile's settings.json says which permission mode claude starts in;
// one it does not name is claude's default, one pando has no word for is
// not known.
func TestClaudeUsualMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")

	if got := claudeUsualMode(dir); got != "ask" {
		t.Fatalf("no settings: %q", got)
	}

	for i, c := range []struct{ json, want string }{
		{`{"permissions":{"defaultMode":"bypassPermissions"}}`, "bypass"},
		{`{"model":"opus"}`, "ask"},
		{`{"permissions":{"defaultMode":"dontAsk"}}`, ""},
		{`{"permissions":`, ""},
	} {
		mustWrite(t, path, c.json)

		at := time.Unix(int64(1000+i), 0) // each write a new time, as a later edit has
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}

		if got := claudeUsualMode(dir); got != c.want {
			t.Errorf("%s: %q, want %q", c.json, got, c.want)
		}
	}
}
