package proto

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/BurntSushi/toml"
)

// mustJSON marshals v the way the wire does and fails the test if it cannot.
func mustJSON(t *testing.T, v any) string {
	t.Helper()

	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal %T: %v", v, err)
	}

	return string(b)
}

func TestDir(t *testing.T) {
	t.Run("runtime dir wins, over an instance too", func(t *testing.T) {
		t.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")
		t.Setenv("PANDO_RUNTIME_DIR", "/tmp/gvt/run")
		t.Setenv("PANDO_INSTANCE", "nike") // a session's own commands reach their daemon

		if got := Dir(); got != "/tmp/gvt/run" {
			t.Fatalf("Dir: got %q, want /tmp/gvt/run", got)
		}
	})
	t.Run("xdg gets a pando subdirectory", func(t *testing.T) {
		xdg := "/run/user/1000"

		t.Setenv("PANDO_RUNTIME_DIR", "")
		t.Setenv("XDG_RUNTIME_DIR", xdg)
		t.Setenv("PANDO_INSTANCE", "")

		if got, want := Dir(), filepath.Join(xdg, "pando"); got != want {
			t.Fatalf("Dir: got %q, want %q", got, want)
		}
	})
	t.Run("a named instance lives inside the default's", func(t *testing.T) {
		xdg := "/run/user/1000"

		t.Setenv("PANDO_RUNTIME_DIR", "")
		t.Setenv("XDG_RUNTIME_DIR", xdg)
		t.Setenv("PANDO_INSTANCE", "nike")

		if got, want := Dir(), filepath.Join(xdg, "pando", "instances", "nike"); got != want || Instance() != "nike" {
			t.Fatalf("Dir: got %q, want %q", got, want)
		}

		t.Setenv("PANDO_INSTANCE", "default")

		if got, want := Dir(), filepath.Join(xdg, "pando"); got != want || Instance() != "" {
			t.Fatalf("the default by name: got %q, want %q", got, want)
		}
	})
	t.Run("temp dir fallback", func(t *testing.T) {
		t.Setenv("PANDO_RUNTIME_DIR", "")
		t.Setenv("XDG_RUNTIME_DIR", "")
		t.Setenv("PANDO_INSTANCE", "")

		defer func(d string) { runUser = d }(runUser)

		runUser = t.TempDir()

		uid := strconv.Itoa(os.Getuid())
		if got, want := Dir(), filepath.Join(os.TempDir(), "pando-"+uid); got != want {
			t.Fatalf("Dir: got %q, want %q", got, want)
		}

		// An ssh without PAM names no runtime directory, but the user has one.
		if err := os.Mkdir(filepath.Join(runUser, uid), 0o700); err != nil {
			t.Fatal(err)
		}

		if got, want := Dir(), filepath.Join(runUser, uid, "pando"); got != want {
			t.Fatalf("Dir beside logind's: got %q, want %q", got, want)
		}
	})
}

// TestSocketPathLength pins the sun_path limit the runtime directory has to
// stay under. proto does not enforce it -- `pando serve` checks for > 104
// bytes -- so what proto owes the caller is an untruncated path; the kernel
// does the rejecting.
func TestSocketPathLength(t *testing.T) {
	dir := filepath.Join(t.TempDir(), strings.Repeat("d", 200))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}

	t.Setenv("PANDO_RUNTIME_DIR", dir)

	long := SocketPath()
	if long != dir+"/pando.sock" || len(long) <= 104 {
		t.Fatalf("SocketPath: got %q (%d bytes), want the full path over the limit", long, len(long))
	}

	if ln, err := net.Listen("unix", long); err == nil {
		_ = ln.Close()

		t.Fatalf("listen on %d bytes: want an error", len(long))
	}
	// The same directory listens fine once the path is short enough, so the
	// failure above is the length and nothing else.
	t.Setenv("PANDO_RUNTIME_DIR", t.TempDir())

	ln, err := net.Listen("unix", SocketPath())
	if err != nil {
		t.Fatalf("listen on %d bytes: %v", len(SocketPath()), err)
	}

	_ = ln.Close()
}

// fullSettings has every field set to something other than its zero value, so
// a field with a wrong tag cannot round-trip by accident.
func fullSettings() Settings {
	return Settings{
		Hidden:   true,
		Icons:    "nerd",
		Theme:    "vscode-dark",
		DiffView: "split",
		LSP:      map[string][]string{"go": {"gopls"}},
		Format:   map[string][]string{"go": {"gofmt"}},
		FmtSave:  true,
		ClaudeBg: true,
		TabSize:  2,
		Spaces:   true,
		MDWidth:  100,
		Keys:     map[string]string{"ctrl+g": "view.showSearch"},
		Colors:   map[string]string{"selBg": "#264f78"},
		Sounds:   true,
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	want := fullSettings()

	t.Run("json", func(t *testing.T) {
		var got Settings
		if err := json.Unmarshal([]byte(mustJSON(t, want)), &got); err != nil {
			t.Fatalf("unmarshal settings: %v", err)
		}

		if !reflect.DeepEqual(got, want) {
			t.Fatalf("json round trip: got %+v, want %+v", got, want)
		}
	})
	t.Run("toml", func(t *testing.T) {
		b, err := toml.Marshal(want)
		if err != nil {
			t.Fatalf("marshal settings: %v", err)
		}

		var got Settings
		if err := toml.Unmarshal(b, &got); err != nil {
			t.Fatalf("unmarshal settings: %v", err)
		}

		if !reflect.DeepEqual(got, want) {
			t.Fatalf("toml round trip: got %+v, want %+v", got, want)
		}
	})
}

// TestSettingsTags holds the promise the type's doc comment makes: every field
// is tagged for both encodings, under one name, and no two share it.
func TestSettingsTags(t *testing.T) {
	rt := reflect.TypeOf(Settings{})
	seen := map[string]string{}

	for i := range rt.NumField() {
		f := rt.Field(i)

		js, ok := f.Tag.Lookup("json")
		if !ok || js == "" || js == "-" {
			t.Errorf("%s: no json tag", f.Name)
			continue
		}

		tm, ok := f.Tag.Lookup("toml")
		if !ok || tm != js {
			t.Errorf("%s: toml tag %q, want the json name %q", f.Name, tm, js)
		}

		if prev, dup := seen[js]; dup {
			t.Errorf("%s: tag %q already used by %s", f.Name, js, prev)
		}

		seen[js] = f.Name
	}
}

// TestWireShapes pins the bytes on the socket: the field names and which of
// them disappear when empty.
func TestWireShapes(t *testing.T) {
	shapes := []struct {
		name string
		v    any
		want string
	}{
		{"request", Request{Method: "ping"}, `{"method":"ping"}`},
		{"request params", Request{Method: "state.set", Params: json.RawMessage(`{"hidden":true}`)}, `{"method":"state.set","params":{"hidden":true}}`},
		{"response result", Response{Result: json.RawMessage(`[]`)}, `{"result":[]}`},
		{"response error", Response{Error: "no such session"}, `{"error":"no such session"}`},
		{"response empty", Response{}, `{}`},
		{"event", Event{Kind: "state"}, `{"event":"state"}`},
		{"event screen", Event{Kind: "screen", ID: "s1"}, `{"event":"screen","id":"s1"}`},
		{"event focus", Event{Kind: "focus", Data: json.RawMessage(`{"session":"s1"}`)}, `{"event":"focus","data":{"session":"s1"}}`},
		{"focus params", FocusParams{Session: "s1"}, `{"session":"s1"}`},
		{"input", InputParams{ID: "s1", Text: "ls\n"}, `{"id":"s1","text":"ls\n"}`},
		{"input key", InputParams{ID: "s1", Keys: []Key{{Code: 'a', Mod: 2}}}, `{"id":"s1","keys":[{"code":97,"mod":2}]}`},
		{"screen params", ScreenParams{ID: "s1", Cols: 80, Rows: 24}, `{"id":"s1","cols":80,"rows":24}`},
		{"session spec", SessionSpec{ID: "s1", Workspace: "/w", Agent: "claude", Cmd: []string{"claude"}}, `{"id":"s1","workspace":"/w","agent":"claude","cmd":["claude"]}`},
		{"editor", Editor{Path: "/a.go", Line: 3}, `{"path":"/a.go","line":3,"col":0}`},
	}
	for _, tc := range shapes {
		t.Run(tc.name, func(t *testing.T) {
			if got := mustJSON(t, tc.v); got != tc.want {
				t.Fatalf("encode: got %s, want %s", got, tc.want)
			}
		})
	}
}

// TestEventRoundTrip checks that a stream of events survives the encoder and
// decoder Subscribe puts them through.
func TestEventRoundTrip(t *testing.T) {
	want := Event{Kind: "focus", ID: "s1", Data: json.RawMessage(`{"workspace":"/w"}`)}

	var got Event
	if err := json.Unmarshal([]byte(mustJSON(t, want)), &got); err != nil {
		t.Fatalf("unmarshal event: %v", err)
	}

	if got.Kind != want.Kind || got.ID != want.ID || string(got.Data) != string(want.Data) {
		t.Fatalf("event round trip: got %+v, want %+v", got, want)
	}

	var fp FocusParams
	if err := json.Unmarshal(got.Data, &fp); err != nil {
		t.Fatalf("unmarshal focus: %v", err)
	}

	if fp.Workspace != "/w" {
		t.Fatalf("focus workspace: got %q, want /w", fp.Workspace)
	}
}

func TestDraftKey(t *testing.T) {
	saved := Draft{WS: "/w", Path: "/w/a.go", Name: "Untitled-1", Text: "x", Mod: time.Unix(1, 0)}
	if got := saved.Key(); got != "/w/a.go" {
		t.Fatalf("Key: got %q, want the path", got)
	}

	if got := (Draft{WS: "/w", Name: "Untitled-1"}).Key(); got != "untitled:Untitled-1" {
		t.Fatalf("Key: got %q, want untitled:Untitled-1", got)
	}

	var back Draft
	if err := json.Unmarshal([]byte(mustJSON(t, saved)), &back); err != nil {
		t.Fatalf("unmarshal draft: %v", err)
	}

	if !back.Mod.Equal(saved.Mod) || back.Text != saved.Text || back.Key() != saved.Key() {
		t.Fatalf("draft round trip: got %+v, want %+v", back, saved)
	}
}

func TestBuildID(t *testing.T) {
	id := BuildID()

	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("executable: %v", err)
	}

	st, err := os.Stat(exe)
	if err != nil {
		t.Fatalf("stat %s: %v", exe, err)
	}

	want := strconv.FormatInt(st.Size(), 10) + "-" + strconv.FormatInt(st.ModTime().UnixNano(), 10)
	if id != want {
		t.Fatalf("BuildID: got %q, want %q", id, want)
	}

	if again := BuildID(); again != id {
		t.Fatalf("BuildID: got %q on the second call, want %q", again, id)
	}
}

func TestWithoutNoColor(t *testing.T) {
	env := []string{"PATH=/bin", "NO_COLOR=1", "TERM=xterm", "NO_COLORS=keep", "ANO_COLOR=keep"}
	got := WithoutNoColor(env)

	want := []string{"PATH=/bin", "TERM=xterm", "NO_COLORS=keep", "ANO_COLOR=keep"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("WithoutNoColor: got %q, want %q", got, want)
	}

	if len(env) != 5 || env[1] != "NO_COLOR=1" {
		t.Fatalf("WithoutNoColor: it modified its argument, %q", env)
	}

	if got := WithoutNoColor(nil); got != nil {
		t.Fatalf("WithoutNoColor(nil): got %q, want nil", got)
	}
}

// serveSocket answers the pando socket in-process: one handler call per
// connection, each value it returns encoded as one JSON line. It is enough to
// exercise the client side of the protocol without a daemon; internal/daemon
// covers the real server. The goroutines never touch t, which only the test
// goroutine may fail.
func serveSocket(t *testing.T, handle func(Request) []any) chan Request {
	t.Helper()

	ln, err := net.Listen("unix", SocketPath())
	if err != nil {
		t.Fatalf("listen %s: %v", SocketPath(), err)
	}

	t.Cleanup(func() { _ = ln.Close() })

	seen := make(chan Request, 8)

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}

			go func() {
				defer func() { _ = conn.Close() }()

				var req Request
				if json.NewDecoder(conn).Decode(&req) != nil {
					return
				}

				seen <- req

				enc := json.NewEncoder(conn)
				for _, v := range handle(req) {
					if enc.Encode(v) != nil {
						return
					}
				}
			}()
		}
	}()

	return seen
}

func TestCall(t *testing.T) {
	t.Setenv("PANDO_RUNTIME_DIR", t.TempDir())
	seen := serveSocket(t, func(Request) []any {
		return []any{Response{Result: json.RawMessage(`{"build":"abc"}`)}}
	})

	var got struct {
		Build string `json:"build"`
	}
	if err := Call("ping", FocusParams{Session: "s1"}, &got); err != nil {
		t.Fatalf("call ping: %v", err)
	}

	if got.Build != "abc" {
		t.Fatalf("call ping: got %q, want abc", got.Build)
	}

	req := <-seen
	if req.Method != "ping" || string(req.Params) != `{"session":"s1"}` {
		t.Fatalf("the server saw %+v, want ping with the focus params", req)
	}
	// A nil result discards the reply, and nil params send no params key.
	if err := Call("shutdown", nil, nil); err != nil {
		t.Fatalf("call shutdown: %v", err)
	}

	if req = <-seen; req.Method != "shutdown" || req.Params != nil {
		t.Fatalf("the server saw %+v, want shutdown with no params", req)
	}

	if got := DaemonBuild(); got != "abc" {
		t.Fatalf("DaemonBuild: got %q, want abc", got)
	}
}

func TestCallError(t *testing.T) {
	t.Setenv("PANDO_RUNTIME_DIR", t.TempDir())
	serveSocket(t, func(req Request) []any {
		if req.Method == "hangup" {
			return nil // close without answering
		}

		return []any{Response{Error: "no such session"}}
	})

	var out []Workspace

	err := Call("session.input", nil, &out)
	if err == nil || err.Error() != "no such session" {
		t.Fatalf("call: got %v, want the server's error", err)
	}

	if out != nil {
		t.Fatalf("call: got %#v, want the result left alone on an error", out)
	}

	if err := Call("hangup", nil, nil); err == nil {
		t.Fatal("call: want an error when the server answers nothing")
	}
}

func TestSubscribe(t *testing.T) {
	t.Setenv("PANDO_RUNTIME_DIR", t.TempDir())

	want := []Event{{Kind: "state"}, {Kind: "sessions"}, {Kind: "screen", ID: "s1"}}
	seen := serveSocket(t, func(Request) []any {
		out := make([]any, len(want))
		for i, ev := range want {
			out[i] = ev
		}

		return out
	})

	ch, err := Subscribe()
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	var got []Event
	for ev := range ch { // the server closes after the last event
		got = append(got, ev)
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("subscribe: got %+v, want %+v", got, want)
	}

	if req := <-seen; req.Method != "subscribe" {
		t.Fatalf("the server saw %q, want subscribe", req.Method)
	}
}

// TestNoDaemon checks the client calls fail rather than hang when nothing is
// listening. The daemon package covers the connected side end to end.
func TestNoDaemon(t *testing.T) {
	t.Setenv("PANDO_RUNTIME_DIR", t.TempDir())

	if err := Call("ping", nil, nil); err == nil {
		t.Fatal("Call: want an error with no socket")
	}

	if _, err := Subscribe(); err == nil {
		t.Fatal("Subscribe: want an error with no socket")
	}

	if got := DaemonBuild(); got != "" {
		t.Fatalf("DaemonBuild: got %q, want empty with no socket", got)
	}
}

// TestCallUnmarshalableParams covers the branch of Call that runs before the
// reply can matter: params that do not encode.
func TestCallUnmarshalableParams(t *testing.T) {
	t.Setenv("PANDO_RUNTIME_DIR", t.TempDir())
	serveSocket(t, func(Request) []any { return []any{Response{}} })

	if err := Call("ping", make(chan int), nil); err == nil {
		t.Fatal("Call: want an error for params that do not encode")
	}
}

// TestPeak holds an account spent by the limits every model draws from: a
// model's own at its end left the status bar at 100% while the others had
// room, and so did a pool's, as Copilot's chat. Only pools', as agy's, are
// its peak.
func TestPeak(t *testing.T) {
	for _, c := range []struct {
		limits []Limit
		want   float64
		known  bool
	}{
		{[]Limit{{Window: "7d", Percent: 59}, {Window: "7d", Model: "Fable", Percent: 100}, {Window: "5h", Percent: 3}}, 59, true},
		{[]Limit{{Window: "5h", Pool: "Gemini", Percent: 12}, {Window: "5h", Pool: "Claude and GPT", Percent: 81}}, 81, true},
		{[]Limit{{Window: "1mo", Percent: 20}, {Window: "1mo", Pool: "chat", Percent: 100}}, 20, true},
		{nil, 0, false},
	} {
		if got, known := (Account{Limits: c.limits}).Peak(); got != c.want || known != c.known {
			t.Errorf("Peak of %+v = %v %v, want %v %v", c.limits, got, known, c.want, c.known)
		}
	}
}
