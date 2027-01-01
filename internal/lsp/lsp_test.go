package lsp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// readMsg reads one framed JSON-RPC message.
func readMsg(t *testing.T, r *bufio.Reader) map[string]any {
	t.Helper()

	n := 0

	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil
		}

		if line = strings.TrimSpace(line); line == "" {
			break
		}

		if v, ok := strings.CutPrefix(line, "Content-Length:"); ok {
			n, _ = strconv.Atoi(strings.TrimSpace(v))
		}
	}

	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil
	}

	var msg map[string]any
	if err := json.Unmarshal(buf, &msg); err != nil {
		t.Errorf("server got invalid json: %v", err)
	}

	return msg
}

func writeMsg(w io.Writer, msg any) {
	b, _ := json.Marshal(msg)
	// The fake server writes from its own goroutine: a closed pipe ends it.
	_, _ = fmt.Fprintf(w, "Content-Length: %d\r\n\r\n%s", len(b), b)
}

// mustWrite writes a file and the directories above it, or fails the test.
func mustWrite(t *testing.T, path, content string) {
	t.Helper()

	_ = os.MkdirAll(filepath.Dir(path), 0o755) // a failing WriteFile names the path
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// deaf takes what a client writes and answers nothing.
type deaf struct{ io.Writer }

func (deaf) Close() error { return nil }

// TestCloseStuckServer: a server that stopped reading does not hold Close, which
// has yet to kill it.
func TestCloseStuckServer(t *testing.T) {
	synctest.Test(t, func(*testing.T) {
		_, in := io.Pipe() // nobody reads the other end
		newClient(in, strings.NewReader(""), strings.NewReader(""), nil).Close()
	})
}

// TestLongStderrLine reads on past a line longer than any buffer, as the server
// would block on its next one, and keeps its start.
func TestLongStderrLine(t *testing.T) {
	c := newClient(deaf{io.Discard}, strings.NewReader(""), strings.NewReader("one\n"+strings.Repeat("x", 3<<20)+"\nlast"), nil)
	<-c.mute

	if said := c.said; len(said) != 3 || said[0] != "one" || said[1] != strings.Repeat("x", 64<<10) || said[2] != "last" {
		t.Errorf("%d lines kept: %.200q", len(said), said)
	}
}

// applyKnown applies a workspace edit asked for while the server had open's
// texts, and the files of closed as they are on disk.
func applyKnown(edit string, open map[string]string, closed ...string) error {
	c := newClient(deaf{io.Discard}, strings.NewReader(""), strings.NewReader(""), nil)
	for path, text := range open {
		_ = c.Sync(path, text) // nothing fails to be written
	}

	for _, path := range closed {
		_ = c.tell(path) // one missing is what its test is about
	}

	return c.applyWorkspaceEdit(json.RawMessage(edit), c.texts())
}

func TestClient(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.go")
	mustWrite(t, file, "package a\n")

	cr, sw := io.Pipe() // server → client
	sr, cw := io.Pipe() // client → server
	answered := make(chan bool, 1)
	initOpts := make(chan any, 1)
	opened := make(chan string, 8)

	go func() { // a minimal server
		r := bufio.NewReader(sr)
		for {
			msg := readMsg(t, r)
			if msg == nil {
				return
			}

			id, method := msg["id"], msg["method"]
			switch method {
			case "initialize":
				// t.Errorf, not Fatalf: this is the server goroutine.
				params, ok := msg["params"].(map[string]any)
				if !ok {
					t.Errorf("initialize params = %#v, want a JSON object", msg["params"])
				}

				initOpts <- params["initializationOptions"] // a nil map indexes to nil

				writeMsg(sw, map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"capabilities": map[string]any{}}})
				// A string id, as TypeScript 7's tsc sends; it waits for the answer.
				writeMsg(sw, map[string]any{
					"jsonrpc": "2.0", "id": "ts1", "method": "workspace/configuration",
					"params": map[string]any{"items": []any{map[string]any{"section": "typescript"}, map[string]any{"section": "editor"}}},
				})

			case "textDocument/definition": // a single Location
				writeMsg(sw, map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{
					"uri": uri(file), "range": map[string]any{
						"start": map[string]any{"line": 4, "character": 2},
						"end":   map[string]any{"line": 4, "character": 7},
					},
				}})

			case "textDocument/references": // LocationLinks
				writeMsg(sw, map[string]any{"jsonrpc": "2.0", "id": id, "result": []any{
					map[string]any{"targetUri": uri(file), "targetSelectionRange": map[string]any{
						"start": map[string]any{"line": 1, "character": 0},
						"end":   map[string]any{"line": 1, "character": 3},
					}},
					map[string]any{"uri": uri(file), "range": map[string]any{
						"start": map[string]any{"line": 9, "character": 1},
						"end":   map[string]any{"line": 9, "character": 4},
					}},
				}})

			case "textDocument/rename": // the new name goes into the file
				name, _ := msg["params"].(map[string]any)["newName"].(string)
				writeMsg(sw, map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{
					"changes": map[string]any{uri(file): []any{map[string]any{
						"range":   map[string]any{"start": map[string]any{"line": 0, "character": 8}, "end": map[string]any{"line": 0, "character": 9}},
						"newText": name,
					}}},
				}})

			case "textDocument/hover":
				writeMsg(sw, map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{
					"contents": map[string]any{"kind": "markdown", "value": "```go\nfunc A()\n```\n\nA does it."},
				}})

			case "textDocument/signatureHelp":
				writeMsg(sw, map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{
					"signatures": []any{map[string]any{
						"label":      "A(x int, y string)",
						"parameters": []any{map[string]any{"label": "x int"}, map[string]any{"label": []int{9, 17}}},
					}},
					"activeParameter": 1,
				}})

			case "textDocument/formatting":
				opts, _ := msg["params"].(map[string]any)["options"].(map[string]any)
				writeMsg(sw, map[string]any{"jsonrpc": "2.0", "id": id, "result": []any{map[string]any{
					"range":   map[string]any{"start": map[string]any{"line": 1, "character": 0}, "end": map[string]any{"line": 1, "character": 2}},
					"newText": fmt.Sprintf("%v%v", opts["tabSize"], opts["insertSpaces"]),
				}}})

			case "textDocument/didOpen":
				doc, _ := msg["params"].(map[string]any)["textDocument"].(map[string]any)

				text, _ := doc["text"].(string)
				select {
				case opened <- "open " + text:
				default:
				}

			case "textDocument/didChange":
				p, _ := msg["params"].(map[string]any)
				doc, _ := p["textDocument"].(map[string]any)
				changes, _ := p["contentChanges"].([]any)
				change, _ := changes[0].(map[string]any)

				opened <- fmt.Sprintf("change %v %v", doc["version"], change["text"])

			case "textDocument/didClose":
				opened <- "close"

			case nil: // our answer to the server's own request
				if msg["id"] == "ts1" {
					res, _ := msg["result"].([]any)
					answered <- len(res) == 2
				}
			}
		}
	}()

	c := newClient(cw, cr, strings.NewReader(""), nil)
	if err := c.initialize(dir, map[string]any{"tsserver": map[string]any{"path": "/ts/lib/tsserver.js"}}); err != nil {
		t.Fatal(err)
	}

	if got := fmt.Sprint(<-initOpts); got != "map[tsserver:map[path:/ts/lib/tsserver.js]]" {
		t.Fatalf("initializationOptions = %s", got)
	}

	select {
	case ok := <-answered:
		if !ok {
			t.Fatal("the server's request was answered with the wrong number of items")
		}

	case <-time.After(5 * time.Second):
		t.Fatal("the server's request went unanswered")
	}

	locs, err := c.Definition(file, 0, 0)
	if err != nil || len(locs) != 1 || locs[0] != (Location{file, 4, 2, 4, 7}) {
		t.Fatalf("definition = %+v (%v)", locs, err)
	}

	locs, err = c.References(file, 0, 0)
	if err != nil || len(locs) != 2 || locs[0].Line != 1 || locs[1].Line != 9 {
		t.Fatalf("references = %+v (%v)", locs, err)
	}
	// The first request opens the file from disk, once; Sync sends the
	// editor's text as the next version, and nothing when it is the same.
	if got := <-opened; got != "open package a\n" || len(opened) > 0 {
		t.Fatalf("the requests opened %q, then %d more", got, len(opened))
	}

	for _, text := range []string{"package overlay\n", "package overlay\n", "package a\n"} {
		if err := c.Sync(file, text); err != nil {
			t.Fatal(err)
		}
	}

	c.Forget(file)

	for _, want := range []string{"change 2 package overlay\n", "change 3 package a\n", "close"} {
		if got := <-opened; got != want {
			t.Fatalf("sent %q, want %q", got, want)
		}
	}

	if _, err := c.Definition(file, 0, 0); err != nil || <-opened != "open package a\n" {
		t.Fatalf("a forgotten file opens again from disk (%v)", err)
	}

	if err := c.Rename(file, 0, 8, "b"); err != nil {
		t.Fatal(err)
	}

	if b, _ := os.ReadFile(file); string(b) != "package b\n" {
		t.Fatalf("rename wrote %q", b)
	}

	if h, err := c.Hover(file, 0, 0); err != nil || h != "```go\nfunc A()\n```\n\nA does it." {
		t.Fatalf("hover = %q (%v)", h, err)
	}

	if s, err := c.SignatureHelp(file, 0, 0); err != nil || s == nil || s.Label[s.From:s.To] != "y string" {
		t.Fatalf("signature help = %+v (%v)", s, err)
	}

	got, err := c.Format(file, "package b\n  x\n", 2, true) // the server's edit, applied to the text sent
	if err != nil || got != "package b\n2truex\n" {
		t.Fatalf("format = %q (%v)", got, err)
	}
}

// TestMessageLength stops at a length no message has: a header is not worth
// the memory it names.
func TestMessageLength(t *testing.T) {
	for _, n := range []string{"-1", "67108865", "4611686018427387904", "99999999999999999999"} {
		c := newClient(deaf{io.Discard}, strings.NewReader("Content-Length: "+n+"\r\n\r\n"), strings.NewReader(""), nil)

		if _, err := c.call("initialize", nil); err == nil || !strings.Contains(err.Error(), "announced a message") {
			t.Errorf("%s: %v", n, err)
		}
	}
}

// parseHover reads every shape a Hover's contents come in.
func TestParseHover(t *testing.T) {
	for raw, want := range map[string]string{
		`{"contents":{"kind":"markdown","value":"**a**"}}`:             "**a**",
		`{"contents":{"kind":"plaintext","value":"a  b"}}`:             "```\na  b\n```",
		`{"contents":"just text"}`:                                     "just text",
		`{"contents":{"language":"go","value":"var x int"}}`:           "```go\nvar x int\n```",
		`{"contents":[{"language":"ts","value":"x: number"},"the x"]}`: "```ts\nx: number\n```\n\nthe x",
		`{"contents":[]}`: "",
		`null`:            "",
		`{"contents":{"kind":"markdown","value":"  padded  "},"range":{}}`: "padded",
	} {
		if got := parseHover(json.RawMessage(raw)); got != want {
			t.Errorf("parseHover(%s) = %q, want %q", raw, got, want)
		}
	}
}

// parseSignature picks the active signature and finds its active parameter
// by name or by UTF-16 offsets.
func TestParseSignature(t *testing.T) {
	for _, c := range []struct {
		raw, label, active, doc string
	}{
		{`{"signatures":[{"label":"f(a, b)","parameters":[{"label":"a"},{"label":"b"}]}],"activeParameter":1}`, "f(a, b)", "b", ""},
		{`{"signatures":[{"label":"f(😀, b)","parameters":[{"label":[2,4]},{"label":[6,7]}],"activeParameter":0}],"activeParameter":1}`, "f(😀, b)", "😀", ""},
		{`{"signatures":[{"label":"g()","documentation":{"kind":"markdown","value":"G."}},{"label":"h(x)","documentation":"H.","parameters":[{"label":"x"}]}],"activeSignature":1}`, "h(x)", "x", "H."},
		{`{"signatures":[{"label":"f()","parameters":[]}],"activeParameter":3}`, "f()", "", ""},
		{`{"signatures":[{"label":"f(a)","parameters":[{"label":[3,1]}]}]}`, "f(a)", "", ""},
	} {
		s := parseSignature(json.RawMessage(c.raw))
		if s == nil {
			t.Errorf("%s: no signature", c.raw)
			continue
		}

		if rs := []rune(s.Label); s.Label != c.label || string(rs[s.From:s.To]) != c.active || s.Doc != c.doc {
			t.Errorf("%s: %+v, active %q", c.raw, s, string(rs[s.From:s.To]))
		}
	}

	for _, raw := range []string{`null`, `{"signatures":[]}`, `{`} {
		if s := parseSignature(json.RawMessage(raw)); s != nil {
			t.Errorf("%s: %+v, want none", raw, s)
		}
	}
}

// FuzzParseSignature checks the active parameter always lies in the label,
// whatever offsets or names a server sends.
func FuzzParseSignature(f *testing.F) {
	f.Add(`{"signatures":[{"label":"f(a, b)","parameters":[{"label":"a"},{"label":[3,4]}]}],"activeParameter":1}`)
	f.Add(`{"signatures":[{"label":"é","parameters":[{"label":"\u00a9"}]}],"activeSignature":-4}`)

	f.Fuzz(func(t *testing.T, raw string) {
		s := parseSignature(json.RawMessage(raw))
		if s == nil {
			return
		}

		if n := len([]rune(s.Label)); s.From < 0 || s.From > s.To || s.To > n {
			t.Fatalf("%s: active parameter %d..%d of %d runes", raw, s.From, s.To, n)
		}
	})
}

func TestColumns(t *testing.T) {
	line := "héllo 😀x"
	if got := UTF16Col(line, 7); got != 8 {
		t.Errorf("UTF16Col = %d, want 8", got)
	}

	if got := RuneCol(line, 8); got != 7 {
		t.Errorf("RuneCol = %d, want 7", got)
	}

	if got := LanguageOf("a/b.tsx"); got != "typescriptreact" {
		t.Errorf("LanguageOf = %q", got)
	}
}

// TestSpliceInsertsInOrder: gopls writes a new test file as two inserts at
// its start, and the package clause must stay first.
func TestSpliceInsertsInOrder(t *testing.T) {
	edits := []textEdit{{NewText: "package a\n"}, {NewText: "func F() {}\n"}}

	if got, want := splice("", edits), "package a\nfunc F() {}\n"; got != want {
		t.Fatalf("spliced %q, want %q", got, want)
	}
}

// TestStaleWorkspaceEdit writes none of a rename's edits when a file reads
// other than the server's text of it: an agent wrote to it meanwhile. Line
// endings and a last newline alone are no difference.
func TestStaleWorkspaceEdit(t *testing.T) {
	dir := t.TempDir()
	path, other := filepath.Join(dir, "a.go"), filepath.Join(dir, "b.go")
	edit := fmt.Sprintf(`{"documentChanges":[
		{"textDocument":{"uri":%q},"edits":[{"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":0}},"newText":"// b\n"}]},
		{"textDocument":{"uri":%q},"edits":[{"range":{"start":{"line":2,"character":4},"end":{"line":2,"character":7}},"newText":"fresh"}]}]}`,
		uri(other), uri(path))
	apply := func(src string) (got string, err error) {
		mustWrite(t, path, src)
		mustWrite(t, other, "package a\n")

		err = applyKnown(edit, map[string]string{path: "package a\n\nvar old = 1"}, other)
		a, _ := os.ReadFile(path)
		b, _ := os.ReadFile(other)

		return string(a) + "|" + string(b), err
	}

	const moved = "// agent\npackage a\n\nvar old = 1\n"
	if got, err := apply(moved); err == nil || got != moved+"|package a\n" {
		t.Fatalf("over a file written since: %v, %q", err, got)
	}

	if got, err := apply("package a\r\n\r\nvar old = 1\r\n"); err != nil || got != "package a\r\n\r\nvar fresh = 1\r\n|// b\npackage a\n" {
		t.Fatalf("over the file it was made for: %v, %q", err, got)
	}
}

// TestStaleFileOperation deletes, overwrites and moves no file an agent wrote
// to since the server read it, and a rename without overwrite replaces none.
func TestStaleFileOperation(t *testing.T) {
	dir := t.TempDir()
	path, other := filepath.Join(dir, "a.go"), filepath.Join(dir, "b.go")
	apply := func(src, op string) (got string, err error) {
		mustWrite(t, path, src)
		mustWrite(t, other, "package b\n")

		err = applyKnown(`{"documentChanges":[`+op+`]}`, map[string]string{path: "package a\n"}, other)
		a, _ := os.ReadFile(path)
		b, _ := os.ReadFile(other)

		return string(a) + "|" + string(b), err
	}

	const (
		agent = "package a // agent\n"
		both  = "|package b\n"
	)

	remove := fmt.Sprintf(`{"kind":"delete","uri":%q}`, uri(path))
	create := fmt.Sprintf(`{"kind":"create","uri":%q,"options":{"overwrite":true}}`, uri(path))
	onto := fmt.Sprintf(`{"kind":"rename","oldUri":%q,"newUri":%q,"options":{"overwrite":true}}`, uri(other), uri(path))
	away := fmt.Sprintf(`{"kind":"rename","oldUri":%q,"newUri":%q,"options":{"overwrite":true}}`, uri(path), uri(other))
	keep := fmt.Sprintf(`{"kind":"rename","oldUri":%q,"newUri":%q}`, uri(other), uri(path))
	skip := fmt.Sprintf(`{"kind":"rename","oldUri":%q,"newUri":%q,"options":{"ignoreIfExists":true}}`, uri(other), uri(path))

	for _, op := range []string{remove, create, onto, away} {
		if got, err := apply(agent, op); err == nil || !strings.Contains(err.Error(), "reads differently") || got != agent+both {
			t.Errorf("%s over a file written since: %v, %q", op, err, got)
		}
	}

	for op, want := range map[string]string{remove: both, create: both, onto: "package b\n|", away: "|package a\n"} {
		if got, err := apply("package a\n", op); err != nil || got != want {
			t.Errorf("%s over the file it was made for: %v, %q", op, err, got)
		}
	}

	if got, err := apply(agent, keep); err == nil || !strings.Contains(err.Error(), "already exists") || got != agent+both {
		t.Errorf("a rename onto a file: %v, %q", err, got)
	}

	if got, err := apply(agent, skip); err != nil || got != agent+both {
		t.Errorf("a rename that skips an existing file: %v, %q", err, got)
	}
}

// lateServer is a server that renames Old in the files it knows, by a rename,
// an action with its edit or one with a command, and hears of a change to one
// only when it is opened. The command twice sends a second edit once the first
// is in; at once is done before its edit is.
func lateServer(t *testing.T, known map[string]string) *Client {
	t.Helper()

	cr, sw := io.Pipe() // server → client
	sr, cw := io.Pipe() // client → server

	edit := func(name any) map[string]any {
		changes := map[string]any{}

		for u, text := range known {
			for i, l := range strings.Split(text, "\n") {
				if col := strings.Index(l, "Old"); col >= 0 {
					changes[u] = []any{map[string]any{
						"range":   map[string]any{"start": map[string]any{"line": i, "character": col}, "end": map[string]any{"line": i, "character": col + 3}},
						"newText": name,
					}}
				}
			}
		}

		return map[string]any{"changes": changes}
	}

	go func() {
		var command any // the id of the command that waits for its edits

		var next func() map[string]any // its second edit

		apply := func(edit map[string]any) {
			writeMsg(sw, map[string]any{"jsonrpc": "2.0", "id": "edit", "method": "workspace/applyEdit", "params": map[string]any{"edit": edit}})
		}

		r := bufio.NewReader(sr)
		for msg := readMsg(t, r); msg != nil; msg = readMsg(t, r) {
			params, _ := msg["params"].(map[string]any)
			doc, _ := params["textDocument"].(map[string]any)
			u, _ := doc["uri"].(string)
			reply := func(id, result any) { writeMsg(sw, map[string]any{"jsonrpc": "2.0", "id": id, "result": result}) }

			switch msg["method"] {
			case "textDocument/didOpen":
				known[u], _ = doc["text"].(string)

			case "textDocument/didChange":
				change, _ := params["contentChanges"].([]any)[0].(map[string]any)
				known[u], _ = change["text"].(string)

			case "textDocument/rename":
				reply(msg["id"], edit(params["newName"]))

			case "textDocument/codeAction":
				reply(msg["id"], []any{
					map[string]any{"title": "edit", "edit": edit("Edited")},
					map[string]any{"title": "command", "command": "once"},
					map[string]any{"title": "command", "command": "at once"},
					map[string]any{"title": "command", "command": "twice"},
				})

			case "workspace/executeCommand":
				command, next = msg["id"], nil

				switch params["command"] {
				case "once":
					apply(edit("Commanded"))
				case "at once":
					apply(edit("Commanded"))
					reply(command, nil)

				case "twice":
					apply(edit("Older"))

					next = func() map[string]any { return edit("New") }
				}

			case nil: // the edit applied, or not: the command goes on either way
				if next == nil {
					reply(command, nil)
					continue
				}

				apply(next())

				next = nil
			}
		}
	}()

	return newClient(cw, cr, strings.NewReader(""), nil)
}

// TestRenameOverUnseenChange renames across a file no editor has open, which
// an agent changed after the server read it, and then once more.
func TestRenameOverUnseenChange(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.go"), filepath.Join(dir, "b.go")
	mustWrite(t, a, "func Old() {}\n")
	c := lateServer(t, map[string]string{uri(b): "var B = Old()\n"})
	writeLater(t, b, "// an agent's line\nvar B = Old()\n")

	for _, name := range []string{"Older", "New"} { // Older has Old in it: the server must know its own edit
		if err := c.Rename(a, 0, 5, name); err != nil {
			t.Fatal(err)
		}
	}

	if got, _ := os.ReadFile(b); string(got) != "// an agent's line\nvar B = Newer()\n" {
		t.Fatalf("b.go reads %q", got)
	}

	if open := c.Synced(); !slices.Equal(open, []string{a}) {
		t.Fatalf("left open on the server: %q", open)
	}
}

// TestRenameOfMovedSource: an agent's line went in above the name while the
// server looked it up. Asked again it would rename what is on that line now.
func TestRenameOfMovedSource(t *testing.T) {
	const src = "func Old() {}\n"

	path := filepath.Join(t.TempDir(), "a.go")
	mustWrite(t, path, src)

	cr, sw := io.Pipe() // server → client
	sr, cw := io.Pipe() // client → server
	c := newClient(cw, cr, strings.NewReader(""), nil)

	var asked atomic.Int32

	go func() {
		r := bufio.NewReader(sr)
		for msg := readMsg(t, r); msg != nil; msg = readMsg(t, r) {
			if msg["method"] != "textDocument/rename" {
				continue
			}

			if asked.Add(1) == 1 {
				go func() { _ = c.Sync(path, "// an agent's line\n"+src) }() // nothing fails to be written

				readMsg(t, r)
			}

			writeMsg(sw, map[string]any{"jsonrpc": "2.0", "id": msg["id"], "result": map[string]any{"changes": map[string]any{uri(path): []any{}}}})
		}
	}()

	mustWrite(t, path, "// an agent's line\n"+src)

	if err := c.Sync(path, src); err != nil {
		t.Fatal(err)
	}

	if err := c.Rename(path, 0, 5, "New"); !errors.Is(err, errStale) || asked.Load() != 1 {
		t.Fatalf("asked %d times: %v", asked.Load(), err)
	}
}

// TestActionOverUnseenChange runs actions offered before an agent changed a
// file, one the server read by itself or was shown before: neither the edit of
// one nor what a command sends is written, also when the server has heard of
// the change meanwhile. Offered anew, both are, before Run ends: pyright answers
// a command before it hears of its edit.
func TestActionOverUnseenChange(t *testing.T) {
	const src, agent = "var B = Old()\n", "// an agent's line\nvar B = Old()\n"

	for i, name := range []string{"Edited", "Commanded", "Commanded"} {
		for _, visited := range []bool{false, true} {
			dir := t.TempDir()
			a, b := filepath.Join(dir, "a.go"), filepath.Join(dir, "b.go")
			mustWrite(t, a, "func A() {}\n")
			mustWrite(t, b, src)
			c := lateServer(t, map[string]string{uri(b): src})

			if visited {
				_ = c.tell(b) // nothing fails to be written
			}

			act := offered(t, c, a)[i]
			writeLater(t, b, agent)

			for _, how := range []string{"unseen", "seen since"} {
				if err := c.Run(act); !errors.Is(err, errStale) {
					t.Errorf("%d, visited %v, %s: %v", i, visited, how, err)
				}
			}

			if got, _ := os.ReadFile(b); string(got) != agent {
				t.Fatalf("%d, visited %v: a stale edit made b.go %q", i, visited, got)
			}

			if err := c.Run(offered(t, c, a)[i]); err != nil {
				t.Fatal(err)
			}

			if got, _ := os.ReadFile(b); string(got) != strings.Replace(agent, "Old", name, 1) {
				t.Fatalf("%d, visited %v: b.go reads %q", i, visited, got)
			}
		}
	}
}

// offered are the actions of a lateServer: edit, once, at once and twice.
func offered(t *testing.T, c *Client, path string) []Action {
	t.Helper()

	acts, err := c.Actions(path, 0, 0, 0, 0)
	if err != nil || len(acts) != 4 {
		t.Fatalf("offered %+v, %v", acts, err)
	}

	return acts
}

// writeLater is mustWrite by an agent, an hour from now: a disk's clock is
// coarser than the client's.
func writeLater(t *testing.T, path, content string) {
	t.Helper()
	mustWrite(t, path, content)

	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
}

// TestTellTwiceInAMoment gives the server the text of an open file also when a
// second write came so soon that the disk's clock did not move.
func TestTellTwiceInAMoment(t *testing.T) {
	c := newClient(deaf{io.Discard}, strings.NewReader(""), strings.NewReader(""), nil)
	path, at := filepath.Join(t.TempDir(), "a.go"), time.Now()

	for _, text := range []string{"one", "two"} {
		mustWrite(t, path, text)

		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}

		if text == "one" {
			_ = c.SyncFile(path) // open in an editor; nothing fails to be written
		}

		_ = c.tell(path)

		if d, open, _ := c.had(path); !open || d.text != text {
			t.Errorf("the server has %q, open %v, want %q", d.text, open, text)
		}
	}
}

// TestActionOnClosedFile writes an edit that came with its offer into a file
// that nobody changed: never open, and open for a moment in an editor.
func TestActionOnClosedFile(t *testing.T) {
	const src = "var B = Old()\n"

	for _, visited := range []bool{false, true} {
		dir := t.TempDir()
		a, b := filepath.Join(dir, "a.go"), filepath.Join(dir, "b.go")
		mustWrite(t, a, "func A() {}\n")
		mustWrite(t, b, src)
		c := lateServer(t, map[string]string{uri(b): src})

		if visited {
			_ = c.Sync(b, src) // nothing fails to be written
			c.Forget(b)
		}

		if err := c.Run(offered(t, c, a)[0]); err != nil {
			t.Fatalf("visited %v: %v", visited, err)
		}

		if got, _ := os.ReadFile(b); string(got) != "var B = Edited()\n" {
			t.Fatalf("visited %v: b.go reads %q", visited, got)
		}
	}
}

// TestEditOfFileServerMade: typescript-language-server makes the file that "Move
// to a new file" writes to, and says nothing of it.
func TestEditOfFileServerMade(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.ts")
	writeLater(t, path, "")

	edit := fmt.Sprintf(`{"changes":{%q:[{"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":0}},"newText":"export {}\n"}]}}`, uri(path))
	if err := applyKnown(edit, nil); err != nil {
		t.Fatal(err)
	}

	if got, _ := os.ReadFile(path); string(got) != "export {}\n" {
		t.Fatalf("the new file reads %q", got)
	}
}

// TestCommandWithTwoEdits writes the second edit of a command into the files
// the first one wrote.
func TestCommandWithTwoEdits(t *testing.T) {
	const src = "var Old int\n"

	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.go"), filepath.Join(dir, "b.go")
	mustWrite(t, a, src)
	mustWrite(t, b, src)
	c := lateServer(t, map[string]string{uri(b): src})

	if err := c.Run(offered(t, c, a)[3]); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{a, b} {
		if got, _ := os.ReadFile(path); string(got) != "var Newer int\n" {
			t.Errorf("%s reads %q", filepath.Base(path), got)
		}
	}
}

func TestApplyWorkspaceEdit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")

	const src = "package a\n\nfunc λx() int {\n\treturn 1\n}\n"
	mustWrite(t, path, src)
	// Two edits at once, and a non-ASCII rune before the second so its column
	// counts in UTF-16 units, not in bytes.
	edit := fmt.Sprintf(`{"changes":{%q:[
		{"range":{"start":{"line":3,"character":8},"end":{"line":3,"character":9}},"newText":"42"},
		{"range":{"start":{"line":2,"character":5},"end":{"line":2,"character":7}},"newText":"Sum"}]}}`,
		"file://"+path)
	if err := applyKnown(edit, nil, path); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	want := "package a\n\nfunc Sum() int {\n\treturn 42\n}\n"
	if string(got) != want {
		t.Errorf("applyWorkspaceEdit\ngot  %q\nwant %q", got, want)
	}
}

func TestParseActions(t *testing.T) {
	acts := parseActions(json.RawMessage(`[
		{"title":"Organize Imports","kind":"source.organizeImports","edit":{"changes":{}}},
		{"title":"Extract function","command":{"command":"gopls.extract","arguments":[1]}},
		{"title":"Old style","command":"gopls.test","arguments":[2]},
		{"title":"Needs resolve","data":{"x":1}},
		{"noTitle":true}]`))
	if len(acts) != 4 {
		t.Fatalf("got %d actions, want 4", len(acts))
	}

	if acts[0].edit == nil || acts[0].Kind != "source.organizeImports" {
		t.Errorf("literal action: %+v", acts[0])
	}

	if acts[1].cmd == nil || acts[1].cmd.Command != "gopls.extract" {
		t.Errorf("command action: %+v", acts[1])
	}

	if acts[2].cmd == nil || acts[2].cmd.Command != "gopls.test" || acts[2].raw != nil {
		t.Errorf("bare command: %+v", acts[2])
	}

	if acts[3].raw == nil {
		t.Error("an action with data must keep its body for codeAction/resolve")
	}

	if parseActions(json.RawMessage(`null`)) != nil {
		t.Error("null is no actions")
	}
}

func TestApplyWorkspaceEditFiles(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.go")
	mustWrite(t, src, "package a\n\nfunc A() {}\n")
	// What "extract declarations to new file" sends: create a file, fill it,
	// and cut the declaration out of the old one.
	edit := fmt.Sprintf(`{"documentChanges":[
		{"kind":"create","uri":%q},
		{"textDocument":{"uri":%q},"edits":[{"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":0}},"newText":"package a\n\nfunc A() {}\n"}]},
		{"textDocument":{"uri":%q},"edits":[{"range":{"start":{"line":2,"character":0},"end":{"line":3,"character":0}},"newText":""}]}]}`,
		"file://"+filepath.Join(dir, "b.go"), "file://"+filepath.Join(dir, "b.go"), "file://"+src)
	if err := applyKnown(edit, nil, src); err != nil {
		t.Fatal(err)
	}

	if b, err := os.ReadFile(filepath.Join(dir, "b.go")); err != nil || string(b) != "package a\n\nfunc A() {}\n" {
		t.Fatalf("new file = %q, %v", b, err)
	}

	if b, _ := os.ReadFile(src); string(b) != "package a\n\n" {
		t.Fatalf("old file = %q", b)
	}

	// Rename and delete, the other two operations servers send.
	ren := fmt.Sprintf(`{"documentChanges":[{"kind":"rename","oldUri":%q,"newUri":%q}]}`,
		"file://"+filepath.Join(dir, "b.go"), "file://"+filepath.Join(dir, "c.go"))
	if err := applyKnown(ren, nil, filepath.Join(dir, "b.go")); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(dir, "c.go")); err != nil {
		t.Fatalf("rename: %v", err)
	}

	del := fmt.Sprintf(`{"documentChanges":[{"kind":"delete","uri":%q}]}`, "file://"+filepath.Join(dir, "c.go"))
	if err := applyKnown(del, nil, filepath.Join(dir, "c.go")); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(dir, "c.go")); err == nil {
		t.Fatal("delete left the file behind")
	}
}

// TestEditOfReadOnlyFile writes none of a rename's edits when it reaches a
// file that cannot be written, as Go's own source mostly is, also one it moves
// first, or one that is gone since.
func TestEditOfReadOnlyFile(t *testing.T) {
	const src = "package a\n"

	dir := t.TempDir()
	path, locked, moved := filepath.Join(dir, "a.go"), filepath.Join(dir, "strings.go"), filepath.Join(dir, "moved.go")
	mustWrite(t, path, src)
	mustWrite(t, locked, src)

	if err := os.Chmod(locked, 0o444); err != nil {
		t.Fatal(err)
	}

	text := func(path string) string {
		return fmt.Sprintf(`{"textDocument":{"uri":%q},"edits":[{"range":{"start":{"line":0,"character":8},"end":{"line":0,"character":9}},"newText":"b"}]}`, uri(path))
	}

	for name, c := range map[string]struct {
		last string
		want error
	}{
		"read-only":        {text(locked), os.ErrPermission},
		"read-only, moved": {fmt.Sprintf(`{"kind":"rename","oldUri":%q,"newUri":%q},`, uri(locked), uri(moved)) + text(moved), os.ErrPermission},
		"gone":             {text(moved), os.ErrNotExist},
	} {
		if errors.Is(c.want, os.ErrPermission) && os.Geteuid() == 0 { // root writes it anyway
			continue
		}

		if err := applyKnown(`{"documentChanges":[`+text(path)+","+c.last+"]}", nil, path, locked); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}

		if got, _ := os.ReadFile(path); string(got) != src {
			t.Fatalf("%s: the file before it reads %q", name, got)
		}
	}
}

// TestEditOntoExistingFile changes nothing when a later step finds a file in its
// way, and lets one through whose name an earlier step frees.
func TestEditOntoExistingFile(t *testing.T) {
	const src = "package a\n"

	dir := t.TempDir()
	a, b, c := filepath.Join(dir, "a.go"), filepath.Join(dir, "b.go"), filepath.Join(dir, "c.go")

	text := fmt.Sprintf(`{"textDocument":{"uri":%q},"edits":[{"range":{"start":{"line":0,"character":8},"end":{"line":0,"character":9}},"newText":"b"}]}`, uri(a))
	create := fmt.Sprintf(`{"kind":"create","uri":%q}`, uri(c))
	move := fmt.Sprintf(`{"kind":"rename","oldUri":%q,"newUri":%q}`, uri(b), uri(c))
	remove := fmt.Sprintf(`{"kind":"delete","uri":%q}`, uri(c))

	for _, last := range []string{create, move} {
		for _, path := range []string{a, b, c} {
			mustWrite(t, path, src)
		}

		if err := applyKnown(`{"documentChanges":[`+text+","+last+"]}", nil, a, b, c); err == nil || !strings.Contains(err.Error(), "already exists") {
			t.Errorf("%s: %v", last, err)
		}

		if got, _ := os.ReadFile(a); string(got) != src {
			t.Errorf("%s: the file before it reads %q", last, got)
		}

		if err := applyKnown(`{"documentChanges":[`+remove+","+last+"]}", nil, a, b, c); err != nil {
			t.Errorf("%s once its place is free: %v", last, err)
		}
	}
}

// TestEditOutsideRoot changes nothing when an edit reaches a file outside the
// workspace, also through a link in it or to a file it would make.
func TestEditOutsideRoot(t *testing.T) {
	const src = "package a\n"

	root, out := filepath.Join(t.TempDir(), "ws"), t.TempDir()
	in, lib := filepath.Join(root, "a.go"), filepath.Join(out, "lib.go")
	mustWrite(t, in, src)
	mustWrite(t, lib, src)

	for name, to := range map[string]string{"dir": out, "dangling.go": filepath.Join(out, "none.go")} {
		if err := os.Symlink(to, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}

	c := newClient(deaf{io.Discard}, strings.NewReader(""), strings.NewReader(""), nil)
	c.root = root
	c.start = time.Now().Add(time.Minute) // it has read them all

	text := func(path string) string {
		return fmt.Sprintf(`{"textDocument":{"uri":%q},"edits":[{"range":{"start":{"line":0,"character":8},"end":{"line":0,"character":9}},"newText":"b"}]}`, uri(path))
	}
	create := func(path string) string { return fmt.Sprintf(`{"kind":"create","uri":%q}`, uri(path)) }

	for _, last := range []string{
		text(lib), text(filepath.Join(root, "dir", "lib.go")), text(root + "/../" + filepath.Base(root) + "/a.go"),
		create(filepath.Join(out, "new", "x.go")), create(filepath.Join(root, "dir", "x.go")), create(filepath.Join(root, "dangling.go")),
		fmt.Sprintf(`{"kind":"delete","uri":%q}`, uri(lib)),
		fmt.Sprintf(`{"kind":"rename","oldUri":%q,"newUri":%q}`, uri(in), uri(filepath.Join(out, "a.go"))),
	} {
		if err := c.applyWorkspaceEdit(json.RawMessage(`{"documentChanges":[`+text(in)+","+last+"]}"), 0); err == nil {
			t.Errorf("%s went through", last)
		}

		a, _ := os.ReadFile(in)
		b, _ := os.ReadFile(lib)

		if left, _ := os.ReadDir(out); string(a) != src || string(b) != src || len(left) != 1 {
			t.Fatalf("%s: in the workspace %q, outside %q and %d files", last, a, b, len(left))
		}
	}

	if err := c.applyWorkspaceEdit(json.RawMessage(`{"documentChanges":[`+create(filepath.Join(root, "new", "x.go"))+","+text(in)+"]}"), 0); err != nil {
		t.Fatalf("inside it: %v", err)
	}
}

// TestRenameOverEmptiedFile: an agent emptied a file the server has text of.
func TestRenameOverEmptiedFile(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.go"), filepath.Join(dir, "b.go")
	mustWrite(t, a, "func Old() {}\n")
	c := lateServer(t, map[string]string{uri(b): "var B = Old()\n"})
	writeLater(t, b, "")

	if err := c.Rename(a, 0, 5, "New"); err != nil {
		t.Fatal(err)
	}

	if got, _ := os.ReadFile(b); len(got) != 0 {
		t.Fatalf("the empty file reads %q", got)
	}
}

func TestParseCompletion(t *testing.T) {
	raw := `{"isIncomplete":false,"items":[
		{"label":"Tax","sortText":"b"},
		{"label":"Total","detail":"func() int","sortText":"a","insertTextFormat":2,
		 "textEdit":{"range":{"start":{"line":0,"character":2},"end":{"line":0,"character":4}},"newText":"Total()$0"}},
		{"label":"fmt.Println","insertText":"Println(${1:a}, $2)","insertTextFormat":2,"filterText":"Println"},
		{"label":"rune","textEdit":{"insert":{"start":{"line":0,"character":5},"end":{"line":0,"character":6}},
		 "replace":{"start":{"line":0,"character":5},"end":{"line":0,"character":9}},"newText":"rune"}}]}`
	items := parseCompletion(json.RawMessage(raw))

	var labels []string
	for _, it := range items {
		labels = append(labels, it.Label)
	}
	// sortText orders them, the label stands in where there is none.
	if want := []string{"Total", "Tax", "fmt.Println", "rune"}; !slices.Equal(labels, want) {
		t.Fatalf("order = %v, want %v", labels, want)
	}

	if it := items[0]; it.Text != "Total()" || it.Col != 2 || it.Detail != "func() int" || it.Filter != "Total" {
		t.Fatalf("a snippet edit = %+v", it)
	}

	if it := items[1]; it.Text != "Tax" || it.Col != -1 {
		t.Fatalf("a bare label = %+v", it)
	}

	if it := items[2]; it.Text != "Println(a, )" || it.Filter != "Println" {
		t.Fatalf("snippet tab stops = %+v", it)
	}

	if it := items[3]; it.Col != 5 {
		t.Fatalf("an insert/replace edit inserts: %+v", it)
	}

	if items := parseCompletion(json.RawMessage(`[{"label":"x"}]`)); len(items) != 1 || items[0].Text != "x" {
		t.Fatalf("a bare array = %+v", items)
	}

	if items := parseCompletion(json.RawMessage(`null`)); len(items) != 0 {
		t.Fatalf("null = %+v", items)
	}
}

func TestParseSymbols(t *testing.T) {
	// A DocumentSymbol tree: children follow their parent, named after it.
	tree := `[{"name":"Store","kind":23,"range":{"start":{"line":2,"character":0},"end":{"line":5,"character":1}},
		"selectionRange":{"start":{"line":2,"character":5},"end":{"line":2,"character":10}},
		"children":[{"name":"items","kind":8,"range":{"start":{"line":3,"character":1},"end":{"line":3,"character":12}},
			"selectionRange":{"start":{"line":3,"character":1},"end":{"line":3,"character":6}}}]},
		{"name":"main","kind":12,"range":{"start":{"line":7,"character":0},"end":{"line":9,"character":1}},
		"selectionRange":{"start":{"line":7,"character":5},"end":{"line":7,"character":9}}}]`
	got := parseSymbols(json.RawMessage(tree))

	want := []Symbol{
		{Name: "Store", Kind: 23, Line: 2, Col: 5, EndCol: 10, From: 2, To: 5},
		{Name: "items", Container: "Store", Kind: 8, Line: 3, Col: 1, EndCol: 6, From: 3, To: 3},
		{Name: "main", Kind: 12, Line: 7, Col: 5, EndCol: 9, From: 7, To: 9},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("tree = %+v", got)
	}
	// SymbolInformation, out of order: sorted by position.
	flat := `[{"name":"b","kind":6,"containerName":"T","location":{"uri":"file:///a.go","range":{"start":{"line":9,"character":0},"end":{"line":11,"character":1}}}},
		{"name":"a","kind":12,"location":{"uri":"file:///a.go","range":{"start":{"line":1,"character":0},"end":{"line":1,"character":4}}}}]`

	got = parseSymbols(json.RawMessage(flat))
	if len(got) != 2 || got[0].Name != "a" || got[1] != (Symbol{Name: "b", Container: "T", Kind: 6, Line: 9, From: 9, To: 11}) {
		t.Fatalf("flat = %+v", got)
	}

	if parseSymbols(json.RawMessage("null")) != nil {
		t.Fatal("null is no symbols")
	}

	if KindName(12) != "functions" || KindName(23) != "structs" || KindName(99) != "properties" {
		t.Fatalf("kind names: %s %s %s", KindName(12), KindName(23), KindName(99))
	}
}

// TestDiagnostics hands the sink what a server publishes on its own, and
// what a server that pulls answers after each sync, its severity 0 an error.
func TestDiagnostics(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.ts")
	mustWrite(t, file, "let x\n")

	for _, pull := range []bool{false, true} {
		cr, sw := io.Pipe()
		sr, cw := io.Pipe()

		sent := make(chan []any, 1)
		diag := []any{
			map[string]any{
				"range":    map[string]any{"start": map[string]any{"line": 0, "character": 4}, "end": map[string]any{"line": 0, "character": 5}},
				"severity": 2, "message": "unused x", "source": "ts",
			},
			map[string]any{
				"range":   map[string]any{"start": map[string]any{"line": 0, "character": 0}, "end": map[string]any{"line": 0, "character": 0}},
				"message": "no severity",
			},
		}

		go func() {
			r := bufio.NewReader(sr)
			for {
				msg := readMsg(t, r)
				if msg == nil {
					return
				}

				switch msg["method"] {
				case "initialize":
					caps := map[string]any{}
					if pull {
						caps["diagnosticProvider"] = map[string]any{"interFileDependencies": false}
					}

					writeMsg(sw, map[string]any{"jsonrpc": "2.0", "id": msg["id"], "result": map[string]any{"capabilities": caps}})

				case "textDocument/didOpen":
					if !pull {
						writeMsg(sw, map[string]any{
							"jsonrpc": "2.0", "method": "textDocument/publishDiagnostics",
							"params": map[string]any{"uri": uri(file), "diagnostics": diag},
						})
					}

				case "textDocument/diagnostic":
					writeMsg(sw, map[string]any{"jsonrpc": "2.0", "id": msg["id"], "result": map[string]any{"kind": "full", "items": diag}})

				case "textDocument/codeAction":
					ctx, _ := msg["params"].(map[string]any)["context"].(map[string]any)
					ds, _ := ctx["diagnostics"].([]any)

					sent <- ds

					writeMsg(sw, map[string]any{"jsonrpc": "2.0", "id": msg["id"], "result": []any{}})
				}
			}
		}()

		got := make(chan []Diagnostic, 1)
		c := newClient(cw, cr, strings.NewReader(""), func(path string, ds []Diagnostic) {
			if path == file {
				got <- ds
			}
		})

		if err := c.initialize(dir, nil); err != nil {
			t.Fatal(err)
		}

		if err := c.Sync(file, "let x\n"); err != nil {
			t.Fatal(err)
		}

		select {
		case ds := <-got:
			want := []Diagnostic{{0, 4, 0, 5, 2, "unused x", "ts"}, {0, 0, 0, 0, 1, "no severity", ""}}
			if !slices.Equal(ds, want) {
				t.Fatalf("pull %v: diagnostics %+v, want %+v", pull, ds, want)
			}

		case <-time.After(5 * time.Second):
			t.Fatalf("pull %v: no diagnostics", pull)
		}

		// A code action request carries the diagnostics under its range, as
		// the server wrote them, for their quick fixes.
		if _, err := c.Actions(file, 0, 4, 0, 4); err != nil {
			t.Fatal(err)
		}

		if ds := <-sent; len(ds) != 1 || fmt.Sprint(ds[0]) != fmt.Sprint(diag[0]) {
			t.Fatalf("pull %v: the code action's diagnostics %v", pull, ds)
		}

		_ = cw.Close()
		_ = sw.Close()
	}
}

// FuzzSplice: edits a server sends for a text, counted in UTF-16, make of it
// what they make of the text in UTF-16.
func FuzzSplice(f *testing.F) {
	f.Add("one\ntwo 😀 three\n", []byte{0, 1, 0, 6, 2, 1, 3, 0, 2}, "X\nY")
	f.Add("", []byte{0, 0, 0}, "x")

	f.Fuzz(func(t *testing.T, text string, ops []byte, ins string) {
		if !utf8.ValidString(text) || !utf8.ValidString(ins) {
			return
		}

		u := utf16.Encode([]rune(text))
		at := func(off int) (p struct{ Line, Character int }) {
			for _, c := range u[:off] {
				p.Character++

				if c == '\n' {
					p.Line, p.Character = p.Line+1, 0
				}
			}

			return p
		}
		whole := func(off int) int { // not between the halves of a rune
			if off > 0 && off < len(u) && utf16.IsSurrogate(rune(u[off])) && u[off] >= 0xdc00 {
				return off + 1
			}

			return off
		}

		var (
			edits []textEdit
			want  []uint16
			done  int
		)

		for ; len(ops) >= 3 && done < len(u); ops = ops[3:] { // each past the one before
			from := whole(min(done+int(ops[0])%16, len(u)))
			to := whole(min(from+int(ops[1])%8, len(u)))

			var e textEdit

			e.Range.Start, e.Range.End = at(from), at(to)
			if ops[2]%3 > 0 {
				e.NewText = ins
			}

			edits = append(edits, e)
			want = append(append(want, u[done:from]...), utf16.Encode([]rune(e.NewText))...)
			done = to
		}

		want = append(want, u[done:]...)

		if got := splice(text, edits); got != string(utf16.Decode(want)) {
			t.Fatalf("%q with %+v: %q, want %q", text, edits, got, string(utf16.Decode(want)))
		}
	})
}

// FuzzColumns: a rune's column is the same one after it was a server's.
func FuzzColumns(f *testing.F) {
	f.Add("a😀č", 2)

	f.Fuzz(func(t *testing.T, line string, col int) {
		if col < 0 || col > len([]rune(line)) {
			return
		}

		if got := RuneCol(line, UTF16Col(line, col)); got != col {
			t.Fatalf("%d of %q came back as %d", col, line, got)
		}
	})
}
