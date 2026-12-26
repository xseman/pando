package daemon

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/xseman/pando/internal/proto"
)

// conversationSource reads which conversation an agent's process has open,
// from what the agent itself publishes about its running processes.
type conversationSource interface {
	// open is the conversation process pid has open, "" when it does not
	// say; job is the background job it runs in when pid only attaches to
	// it, worker that job's own process, and name the conversation's name,
	// as the agent shows it, byUser when the user gave it rather than the
	// agent. title is the terminal title pid set.
	open(pid int, title string) (id, job, name string, byUser bool, worker int)
	// holder is a live process that has conversation c open, 0 when none;
	// job is set when that process is a background job, which outlives pando
	// and is attached to again rather than resumed.
	holder(c proto.Conversation) (pid int, job string)
	// saved reports whether conversation c has anything to continue.
	saved(c proto.Conversation) bool
	// origin is the conversation c was copied from, while c has nothing of
	// its own to continue; "" otherwise.
	origin(c proto.Conversation) string
	// title is conversation c's title as the agent keeps it, "" when it has
	// none: what names a session attached to a job that has no name.
	title(c proto.Conversation) string
	// share makes conversation c readable from the config env picks too, so
	// the agent started there continues it.
	share(c proto.Conversation, env []string) error
}

// conversations are the agents whose open conversation pando can tell, by
// program; any other agent resumes its latest one through [resume].
// ponytail: claude only; codex keeps its rollout file open, readable from /proc/<pid>/fd.
var conversations = map[string]conversationSource{"claude": claudeSource{}}

// forkArgs are what an agent's resume_id command takes to resume a
// conversation as a new one, keeping the old as it was: a copied session's.
// An agent with none has its copy start afresh.
var forkArgs = map[string][]string{"claude": {"--fork-session"}}

// nameFlags are what an agent takes to name the conversation it starts or
// continues, so it shows the session's name too.
// ponytail: claude only; copilot has --name, but pando reads no name back from it.
var nameFlags = map[string]string{"claude": "--name"}

// withName is agent's argv naming its conversation name, when the session
// has one and the agent takes it.
func withName(argv []string, agent string, spec proto.SessionSpec) []string {
	flag := nameFlags[agent]
	if flag == "" || len(argv) == 0 || spec.Name == "" {
		return argv
	}

	return append(slices.Clip(argv), flag, shellWord(spec.Name))
}

// claudeDir is Claude Code's config directory, where it keeps
// sessions/<pid>.json for every running process.
func claudeDir() string {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return d
	}

	h, _ := os.UserHomeDir()

	return filepath.Join(h, ".claude")
}

// claudeDirIn is the config directory env names, else the daemon's.
func claudeDirIn(env []string) string {
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "CLAUDE_CONFIG_DIR="); ok && v != "" {
			return v
		}
	}

	return claudeDir()
}

// claudeKey is what keeps conversation c's transcript read: its config
// directory and id. Moved to another profile, claude may write a new
// transcript there, one with no link to the old.
func claudeKey(c proto.Conversation) string {
	return filepath.Join(claudeDirIn(c.Env), c.ID)
}

type claudeSource struct{}

// claudeProcess is the part of Claude Code's sessions/<pid>.json pando reads:
// sessionId follows /clear and /resume inside the running process.
type claudeProcess struct {
	PID       int    `json:"pid"`
	SessionID string `json:"sessionId"`
	ProcStart string `json:"procStart"` // /proc/<pid>/stat starttime, so a reused pid does not count
	Kind      string `json:"kind"`      // "interactive", or "bg" for a background session its daemon runs
	JobID     string `json:"jobId"`     // a background session's job, what `claude attach` takes
	Name      string `json:"name"`      // the conversation's name, the one claude puts in its terminal title
	// NameSource is who gave Name: "user" (/rename, --name), "auto" (claude
	// from the conversation), "derived" (a made-up host-adjective-noun).
	NameSource string `json:"nameSource"`
}

// name is p's Name and whether the user gave it; "" for a made-up one, which
// says nothing of the conversation.
func (p claudeProcess) name() (string, bool) {
	if p.NameSource == "derived" {
		return "", false
	}

	return p.Name, p.NameSource == "user"
}

// bgJob is the background job p runs, "" for a process in a terminal.
func (p claudeProcess) bgJob() string {
	if p.Kind != "bg" {
		return ""
	}

	return p.JobID
}

// readClaude reads one sessions/<pid>.json; ok when its process still runs.
// Claude rewrites the file in place rather than renaming a new one over it,
// so a read can land between the truncate and the write: one that does not
// parse is read again before the process counts as gone. Taken for gone, a
// background job would be resumed by id, which claude refuses while the job
// holds the conversation, rather than attached to.
func readClaude(path string) (claudeProcess, bool) {
	return parseClaude(func() ([]byte, error) { return os.ReadFile(path) })
}

// parseClaude is readClaude over read, one look at the file each call.
func parseClaude(read func() ([]byte, error)) (claudeProcess, bool) {
	var p claudeProcess

	for try := 0; ; try++ {
		b, err := read()
		if err != nil {
			return p, false
		}

		p = claudeProcess{}
		if json.Unmarshal(b, &p) == nil {
			break
		}

		if try == tornRetries {
			return p, false
		}

		time.Sleep(tornWait)
	}

	if p.PID <= 0 || p.SessionID == "" {
		return p, false
	}

	return p, p.ProcStart == startTime(p.PID)
}

// tornRetries and tornWait bound the rereads of a sessions file caught half
// written: claude writes a few hundred bytes, so one wait is plenty.
const (
	tornRetries = 5
	tornWait    = 10 * time.Millisecond
)

// open reads the conversation of a claude in the terminal from its own
// sessions/<pid>.json. `claude attach JOB` and `claude agents` write none:
// the conversation is the background session whose job id JOB begins, or
// the one whose name the agents view puts in its title while it shows it.
func (claudeSource) open(pid int, title string) (id, job, name string, byUser bool, worker int) {
	dir := envOf(pid, "CLAUDE_CONFIG_DIR")
	if dir == "" {
		dir = claudeDir()
	}

	if p, ok := readClaude(filepath.Join(dir, "sessions", strconv.Itoa(pid)+".json")); ok && p.PID == pid {
		name, byUser = p.name()

		return p.SessionID, p.bgJob(), name, byUser, 0
	}

	argv := cmdline(pid)
	glyph := func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) } // what claude puts before a name in its title
	title = strings.TrimLeftFunc(title, glyph)

	var shows func(claudeProcess) bool

	switch i := slices.Index(argv, "attach"); {
	case i >= 1 && i+1 < len(argv) && argv[i+1] != "":
		shows = func(p claudeProcess) bool { return strings.HasPrefix(p.bgJob(), argv[i+1]) }
	case slices.Index(argv, "agents") >= 1 && title != "":
		shows = func(p claudeProcess) bool { return strings.TrimLeftFunc(strings.TrimSpace(p.Name), glyph) == title }
	default:
		return "", "", "", false, 0
	}

	var found []claudeProcess

	for _, p := range claudeProcesses(dir) {
		if p.bgJob() != "" && shows(p) {
			found = append(found, p)
		}
	}

	if len(found) != 1 { // none, or a prefix too short or a name too common to say which
		return "", "", "", false, 0
	}

	name, byUser = found[0].name()

	return found[0].SessionID, found[0].JobID, name, byUser, found[0].PID
}

// holder prefers a background job to any other process with c open: the
// job is what outlives pando, and a process left of a session before the
// restart that still shows c must not turn the attach into a resume.
func (claudeSource) holder(c proto.Conversation) (pid int, job string) {
	for _, p := range claudeProcesses(claudeDirIn(c.Env)) {
		if p.SessionID != c.ID {
			continue
		}

		if j := p.bgJob(); j != "" {
			return p.PID, j
		}

		pid = cmp.Or(pid, p.PID)
	}

	return pid, ""
}

// claudeProcesses are the live processes dir/sessions describes. A file
// named for a pid that is gone is skipped unread: claude leaves them behind.
func claudeProcesses(dir string) []claudeProcess {
	paths, _ := filepath.Glob(filepath.Join(dir, "sessions", "*.json"))

	var out []claudeProcess

	for _, path := range paths {
		if pid, err := strconv.Atoi(strings.TrimSuffix(filepath.Base(path), ".json")); err == nil && startTime(pid) == "" {
			continue
		}

		if p, ok := readClaude(path); ok {
			out = append(out, p)
		}
	}

	return out
}

// saved looks for the transcript under any project: claude writes it with
// the first message, and `--resume` of a conversation without one fails.
func (claudeSource) saved(c proto.Conversation) bool {
	m, _ := filepath.Glob(filepath.Join(claudeDirIn(c.Env), "projects", "*", c.ID+".jsonl"))

	return len(m) > 0
}

// origin asks the background job c ran in: claude --bg --resume of a
// conversation a job had before starts a copy under a new id, whose
// transcript is written only with its first message.
func (s claudeSource) origin(c proto.Conversation) string {
	if c.Job == "" || s.saved(c) {
		return ""
	}

	b, err := os.ReadFile(filepath.Join(claudeDirIn(c.Env), "jobs", c.Job, "state.json"))
	if err != nil {
		return ""
	}

	return copiedFrom(b, c.ID)
}

// copiedFrom is the conversation that conversation id was copied from, by
// state, the jobs/<job>/state.json of the job it runs in; "" for no copy.
func copiedFrom(state []byte, id string) string {
	var job struct {
		SessionID  string `json:"sessionId"`
		CopiedFrom string `json:"copiedFromSessionId"`
	}

	if json.Unmarshal(state, &job) != nil || job.SessionID != id {
		return ""
	}

	return job.CopiedFrom
}

// share links c's transcript, and the directory of its subagents and tool
// results beside it, under the same project in the config env picks: one
// conversation, which either config continues. What is there already stays,
// but for the record of a background job c ran in there before: claude
// --bg --resume would restart that job, which sets the link aside as
// orphaned and starts with no history. Its state.json is renamed, so a new
// job starts; the job's directory, its tmp with it, stays.
func (claudeSource) share(c proto.Conversation, env []string) error {
	if filepath.Clean(claudeDirIn(env)) == filepath.Clean(claudeDirIn(c.Env)) { // where it is: its job may be live
		return nil
	}

	jobs, _ := filepath.Glob(filepath.Join(claudeDirIn(env), "jobs", "*", "state.json"))
	for _, path := range jobs {
		var job struct {
			SessionID string `json:"sessionId"`
		}

		if b, err := os.ReadFile(path); err != nil || json.Unmarshal(b, &job) != nil || job.SessionID != c.ID {
			continue
		}

		if err := os.Rename(path, path+".pando-moved"); err != nil {
			return err
		}
	}

	m, _ := filepath.Glob(filepath.Join(claudeDirIn(c.Env), "projects", "*", c.ID+".jsonl"))
	if len(m) == 0 { // nothing said yet: the agent starts afresh there
		return nil
	}

	from, err := filepath.EvalSymlinks(m[0]) // a conversation moved before is linked to where it is kept
	if err != nil {
		return err
	}

	project := filepath.Join(claudeDirIn(env), "projects", filepath.Base(filepath.Dir(m[0])))
	if err := os.MkdirAll(project, 0o700); err != nil {
		return err
	}

	for _, name := range []string{c.ID + ".jsonl", c.ID} {
		src, dst := filepath.Join(filepath.Dir(from), name), filepath.Join(project, name)
		if gone(src) || !gone(dst) {
			continue
		}

		if err := os.Symlink(src, dst); err != nil {
			return err
		}
	}

	return nil
}

// title reads the transcript's titles: the last one set by hand
// (custom-title), else the last claude generated (ai-title), which is what an
// interactive claude puts in its terminal title.
func (claudeSource) title(c proto.Conversation) string {
	titles.Lock()
	defer titles.Unlock()

	t := titles.m[claudeKey(c)]
	if t == nil {
		m, _ := filepath.Glob(filepath.Join(claudeDirIn(c.Env), "projects", "*", c.ID+".jsonl"))
		if len(m) == 0 {
			return ""
		}

		t = &titleScan{path: m[0]}
		titles.m[claudeKey(c)] = t
	}

	t.read()

	return cmp.Or(t.custom, t.ai)
}

// titles are the transcripts title has read, by claudeKey.
var titles = struct {
	sync.Mutex
	m map[string]*titleScan
}{m: map[string]*titleScan{}}

// titleScan is how far a transcript was read and the titles found in it.
type titleScan struct {
	tail

	path       string
	custom, ai string
}

// read takes in the titles appended since the last read.
func (t *titleScan) read() {
	t.tail.read(t.path, func() { t.custom, t.ai = "", "" }, t.take)
}

// take keeps the title a transcript's line sets. Only one that starts as such a
// line is decoded: the others hold whole tool results and run to hundreds of
// kilobytes.
func (t *titleScan) take(line []byte) {
	custom := bytes.HasPrefix(line, []byte(`{"type":"custom-title"`))
	if !custom && !bytes.HasPrefix(line, []byte(`{"type":"ai-title"`)) {
		return
	}

	var v struct {
		Custom string `json:"customTitle"`
		AI     string `json:"aiTitle"`
	}

	if json.Unmarshal(line, &v) != nil {
		return
	}

	if custom {
		t.custom = cmp.Or(strings.TrimSpace(v.Custom), t.custom)
	} else {
		t.ai = cmp.Or(strings.TrimSpace(v.AI), t.ai)
	}
}

// startTime is field 22 of /proc/<pid>/stat, when the process started in
// clock ticks after boot; "" when it is not running.
func startTime(pid int) string { return statField(pid, 22) }

// hasTerminal reports whether process pid still has a controlling terminal:
// field 7 of /proc/<pid>/stat, tty_nr, is 0 once the one it had is gone.
func hasTerminal(pid int) bool {
	tty := statField(pid, 7)
	return tty != "" && tty != "0"
}

// statField is field n (1-based, as proc(5) numbers them) of
// /proc/<pid>/stat, "" when the process is gone.
func statField(pid, n int) string {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return ""
	}
	// The command name, field 2, may hold spaces and parentheses.
	i := bytes.LastIndexByte(b, ')')
	if i < 0 {
		return ""
	}

	f := strings.Fields(string(b[i+1:]))
	if n < 3 || len(f) < n-2 {
		return ""
	}

	return f[n-3] // fields 3.. follow the name
}

// cmdline is process pid's argv, nil when it is gone.
func cmdline(pid int) []string {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil || len(b) == 0 {
		return nil
	}

	return strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00")
}

// envOf is variable key in the environment process pid started with.
func envOf(pid int, key string) string {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/environ")
	if err != nil {
		return ""
	}

	for kv := range strings.SplitSeq(string(b), "\x00") {
		if v, ok := strings.CutPrefix(kv, key+"="); ok {
			return v
		}
	}

	return ""
}

// agentEnv are keys as process pid has them set, KEY=VALUE: the variables
// that pick where an agent keeps its config and conversations ([resume_env]),
// which it resumes from only there.
func agentEnv(pid int, keys []string) []string {
	var out []string

	for _, k := range keys {
		if v := envOf(pid, k); v != "" {
			out = append(out, k+"="+v)
		}
	}

	return out
}

// withEnv puts env's KEY=VALUE before argv, as a shell line sets them for the
// one command; a value with anything but plain path characters is quoted.
func withEnv(env, argv []string) []string {
	if len(argv) == 0 {
		return argv
	}

	out := make([]string, 0, len(env)+len(argv))
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		out = append(out, k+"="+shellWord(v))
	}

	return append(out, argv...)
}

// shellWord is s as one word for bash, zsh and fish alike: bare when it is
// plain, else single-quoted, a quote inside closing and reopening the quotes.
func shellWord(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-./:@%+,~") == "" && s[0] != '~' {
		return s
	}

	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// withID is template t with {id} in each argument replaced by id.
func withID(t []string, id string) []string {
	out := make([]string, len(t))
	for i, a := range t {
		out[i] = strings.ReplaceAll(a, "{id}", id)
	}

	return out
}

// waitGone waits up to d for pid to be gone, then kills what is left of it;
// a negative pid is a process group, as for kill(2).
func waitGone(pid int, d time.Duration) {
	for deadline := time.Now().Add(d); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if errors.Is(kill(pid, 0), syscall.ESRCH) {
			return
		}
	}

	_ = kill(pid, syscall.SIGKILL) // it had its chance
}
