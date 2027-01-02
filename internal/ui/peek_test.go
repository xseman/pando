package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unsafe"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/lsp"
)

// TestPeekTiny: an editor of one row has none for the References.
func TestPeekTiny(t *testing.T) {
	m, _ := editorModel(t, "a.go", "package a\n\nvar a = 1\n")
	m.openPeek("References", []lsp.Location{{Path: m.pv.path, Line: 2, Col: 4, EndLine: 2, EndCol: 5}})

	for h := 9; h > 2; h-- {
		m.Update(tea.WindowSizeMsg{Width: 120, Height: h})
		checkWidths(t, m)
	}
}

// TestPeek opens references inline, under the cursor's line: the selected
// hit's source beside the hits grouped by file, the text below the widget
// past it, the keys the widget's, ⏎ going there and closing it.
func TestPeek(t *testing.T) {
	m := testModelSized(t, 120, 40)
	code := filepath.Join(m.ws, "src", "deep", "x.go")
	doc := filepath.Join(m.ws, "README.md")

	var lines []string
	for i := range 30 {
		lines = append(lines, fmt.Sprintf("// line%02d", i))
	}

	mustWrite(t, code, "package x\n"+strings.Join(lines, "\n")+"\n")
	fire(m, m.openFile(code, false))
	m.focus = onMain
	m.pv.gotoLine(m, 5, 0) // the line with // line04

	m.openPeek("References", []lsp.Location{
		{Path: code, Line: 0, Col: 8, EndLine: 0, EndCol: 9},
		{Path: doc, Line: 0, Col: 2, EndLine: 0, EndCol: 4},
	})

	if m.peekH() < 6 || len(m.refs.rows) != 4 || m.refs.l.sel != 1 || m.focus != onMain || m.termOpen() {
		t.Fatalf("peek: h=%d rows=%d sel=%d focus %d", m.peekH(), len(m.refs.rows), m.refs.l.sel, m.focus)
	}

	out := strings.Split(checkWidths(t, m), "\n")
	top := slices.IndexFunc(out, func(l string) bool { return strings.Contains(l, "References (2)") })

	// Under the cursor's line, past a rule, which another closes over the
	// next line.
	if top < 2 || !strings.Contains(out[top], "README.md") || !strings.Contains(out[top-2], "line04") || !strings.Contains(out[top+m.peekH()-1], "line05") ||
		strings.Trim(ansi.Cut(out[top-1], m.mainX(), m.mainX()+m.pvW()), "▁") != "" || strings.Trim(ansi.Cut(out[top+m.peekH()-2], m.mainX(), m.mainX()+m.pvW()), "▔") != "" {
		t.Fatalf("not under the cursor's line, the next line past it:\n%s", strings.Join(out, "\n"))
	}

	if !strings.Contains(strings.Join(out, "\n"), "o open and stay") {
		t.Fatal("the footer has the References' keys")
	}

	row := ansi.Cut(out[top+1], m.mainX(), m.w)

	src, list, _ := strings.Cut(row, "│")
	if !strings.Contains(src, "# hi") || !strings.Contains(list, "README.md") || strings.Contains(list, "README.md .") {
		t.Fatalf("peek row: source %q, list %q", src, list)
	}

	// The selected hit hangs off its file's chevron, the guide lit.
	_, hit, _ := strings.Cut(m.refs.view(m, 100, 8)[3], dim.Render("│"))
	if lead, lit := treeLead(t, []string{hit}, "# hi"); lead != " │  " || lit != 0 {
		t.Fatalf("peek hit: %q lit %d", lead, lit)
	}

	// A hit under the mouse lights; a click under the widget lands on the
	// text it shows there.
	m.Update(tea.MouseMotionMsg{X: m.mainX() + m.mainW() - 5, Y: top + 3})

	if m.refs.hov != 2 || !strings.Contains(m.View().Content, bgParams(pal.hoverBg)) {
		t.Fatalf("hover: %d", m.refs.hov)
	}

	// Keys belong to the widget while it is open.
	press(m, "down")

	if m.refs.l.sel != 2 {
		t.Fatalf("down: sel=%d", m.refs.l.sel)
	}

	press(m, "left")

	if !m.refs.closed[code] || len(m.refs.rows) != 3 {
		t.Fatalf("left folds: rows=%d", len(m.refs.rows))
	}

	press(m, "right", "down", "enter")

	if m.refs != nil || !strings.HasSuffix(m.pv.path, "x.go") || m.pv.cur != (pos{0, 9}) {
		t.Fatalf("enter opens and closes: refs=%v path=%s cur=%+v", m.refs, m.pv.path, m.pv.cur)
	}
	// The definition of a single location opens straight away.
	fire(m, m.onLSP(lspMsg{locs: []lsp.Location{{Path: doc, Line: 0, Col: 2, EndLine: 0, EndCol: 4}}}))

	if !strings.HasSuffix(m.pv.path, "README.md") || m.refs != nil {
		t.Fatalf("one definition opens it: %s", m.pv.path)
	}

	if cmd := m.onLSP(lspMsg{refs: true}); cmd == nil {
		t.Fatal("no results flashes")
	}

	// ✕ in its header closes it; esc too.
	m.openPeek("References", []lsp.Location{{Path: doc, Line: 0, Col: 2, EndLine: 0, EndCol: 4}})

	out = strings.Split(checkWidths(t, m), "\n")
	top = slices.IndexFunc(out, func(l string) bool { return strings.Contains(l, "References (1)") })
	click(m, m.mainX()+m.mainW()-2, top, tea.MouseLeft)

	if m.refs != nil {
		t.Fatal("✕ closes the peek")
	}

	m.openPeek("References", []lsp.Location{{Path: doc, Line: 0, Col: 2, EndLine: 0, EndCol: 4}})
	press(m, "esc")

	if m.refs != nil {
		t.Fatal("esc closes the peek")
	}
}

// TestPeekIndented highlights the match on an indented line where it is in the
// source pane, though the list drops the indent, and names no folder for a
// file at the workspace's root.
func TestPeekIndented(t *testing.T) {
	m := testModelSized(t, 120, 30)
	code := filepath.Join(m.ws, "main.go")
	mustWrite(t, code, "package main\n\nfunc main() {\n\tfmt.Println(s.Total())\n}\n")
	m.pv, m.preview, m.focus = preview{kind: pvFile, path: code}, true, onMain
	m.openPeek("References", []lsp.Location{{Path: code, Line: 3, Col: 15, EndLine: 3, EndCol: 20}})

	hl := matchStyle(style{}).Render("Total")

	if src := m.refs.source(60, 10); !slices.ContainsFunc(src, func(l string) bool { return strings.Contains(l, hl) }) {
		t.Fatalf("the source pane does not highlight Total: %q", src)
	}

	if row := ansi.Strip(m.refs.renderRow(m, 1, 40, false, nil)); !strings.HasPrefix(row, "  fmt.Println(s.Total())") {
		t.Fatalf("list row %q", row)
	}

	out := strings.Split(checkWidths(t, m), "\n")
	top := slices.IndexFunc(out, func(l string) bool { return strings.Contains(l, "References (1)") })

	head, file := ansi.Strip(out[max(top, 0)]), ansi.Strip(m.refs.renderRow(m, 0, 40, false, nil))
	if !strings.Contains(head, "main.go  — References (1)") || strings.Contains(file, " .") {
		t.Fatalf("a root file shows a folder: header %q, row %q", head, file)
	}
}

func TestLspCommand(t *testing.T) {
	m := testModel(t)

	m.st.Settings.LSP = map[string][]string{"zig": {"zls"}, "typescript": {"my-ts-server"}}
	for path, want := range map[string]string{
		"a/b.go":  "gopls",        // a default
		"a/b.zig": "zls",          // a language pando knows nothing about, by extension
		"a/b.ts":  "my-ts-server", // a default replaced by language id
		"a/b.zzz": "",             // nothing configured
	} {
		lang, argv := m.lspCommand(path)

		got := ""
		if len(argv) > 0 {
			got = argv[0]
		}

		if got != want {
			t.Errorf("%s → %q (%s), want %q", path, got, lang, want)
		}
	}

	if lang, _ := m.lspCommand("a/b.zig"); lang != "zig" {
		t.Errorf("unknown extensions are their own language id: %q", lang)
	}
}

func TestLocalServer(t *testing.T) {
	gitOnly(t) // no TypeScript 7 tsc of the machine's to fall back to (TestGlobalTSC)

	m := testModel(t)
	root := t.TempDir()
	mustInit(t, root)

	bin := func(dir string) string {
		t.Helper()

		p := filepath.Join(root, dir, "node_modules", ".bin", "typescript-language-server")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}

		return p
	}
	file := filepath.Join(root, "packages", "web", "src", "app.ts")
	// Nothing installed in the project: the name, found on PATH.
	if _, argv := m.lspCommand(file); argv[0] != "typescript-language-server" || argv[1] != "--stdio" {
		t.Fatalf("no node_modules: %q", argv)
	}

	top := bin("")
	if _, argv := m.lspCommand(file); argv[0] != top || argv[1] != "--stdio" {
		t.Fatalf("the repository's copy: %q", argv)
	}
	// The nearest node_modules wins, as in a monorepo package.
	near := bin(filepath.Join("packages", "web"))
	if _, argv := m.lspCommand(file); argv[0] != near {
		t.Fatalf("the package's copy: %q, want %s", argv, near)
	}
	// TypeScript 7 in the package: its own tsc is the server, even over an
	// installed typescript-language-server, which cannot drive it.
	web := filepath.Join(root, "packages", "web", "node_modules")
	for _, f := range []string{"typescript/package.json", ".bin/tsc"} {
		if err := os.MkdirAll(filepath.Join(web, filepath.Dir(f)), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filepath.Join(web, f), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	if _, argv := m.lspCommand(file); argv[0] != filepath.Join(web, ".bin", "tsc") || argv[1] != "--lsp" {
		t.Fatalf("typescript 7: %q", argv)
	}
	// An older TypeScript has tsserver.js: typescript-language-server again.
	mustWrite(t, filepath.Join(web, "typescript", "lib", "tsserver.js"), "")

	if _, argv := m.lspCommand(file); argv[0] != near {
		t.Fatalf("typescript 5: %q", argv)
	}
	// TypeScript 7 without its bin linked: no tsc from PATH, which may be old.
	mustRemove(t, filepath.Join(web, "typescript", "lib", "tsserver.js"))
	mustRemove(t, filepath.Join(web, ".bin", "tsc"))

	if _, argv := m.lspCommand(file); argv[0] != near {
		t.Fatalf("typescript 7 without tsc: %q", argv)
	}
	// typescript-language-server is told where the package's TypeScript is,
	// which it would only look for in the workspace root; none, nothing.
	if opts := serverOptions(root, file, []string{"typescript-language-server"}); opts != nil {
		t.Fatalf("no tsserver.js: %v", opts)
	}

	server := filepath.Join(web, "typescript", "lib", "tsserver.js")
	mustWrite(t, server, "")

	opts := serverOptions(root, file, []string{"/usr/bin/typescript-language-server", "--stdio"})
	if ts, _ := opts["tsserver"].(map[string]any); ts["path"] != server {
		t.Fatalf("options %v, want tsserver.path %s", opts, server)
	}

	if opts := serverOptions(root, file, []string{"gopls"}); opts != nil {
		t.Fatalf("gopls got %v", opts)
	}
	// A path in config is used as written.
	m.st.Settings.LSP = map[string][]string{"ts": {"/opt/tsls", "--stdio"}}
	if _, argv := m.lspCommand(file); argv[0] != "/opt/tsls" {
		t.Fatalf("configured path: %q", argv)
	}

	if defaultServers["typescript"][0] != "typescript-language-server" {
		t.Fatal("the defaults table must not be rewritten")
	}
}

// TestCommittedTools opens and saves a file of a repository that has its own
// gopls and gofmt in git, which run neither; as npm install leaves them they do.
func TestCommittedTools(t *testing.T) {
	for _, c := range []struct {
		committed bool
		want      string
	}{{true, ""}, {false, "gopls\ngofmt\n"}} {
		m, _ := editorModel(t, "a.go", "package a\n")
		m.st.Settings.Diags, m.st.Settings.FmtSave = true, true
		mustInit(t, m.ws)

		ran := filepath.Join(t.TempDir(), "ran")
		for _, name := range []string{"gopls", "gofmt"} {
			mustTool(t, filepath.Join(m.ws, "node_modules", ".bin", name), "echo "+name+" >>'"+ran+"'")
		}

		if c.committed {
			mustGit(t, m.ws, "add", "node_modules")
		}

		press(m, "x")
		m.onDiagTick(m.diagSeq)()
		m.pv.save(m, false)

		if b, _ := os.ReadFile(ran); string(b) != c.want {
			t.Errorf("committed %v: ran %q, want %q", c.committed, b, c.want)
		}
	}
}

// mustTool writes a shell script that can be run.
func mustTool(t *testing.T, path, script string) {
	t.Helper()
	mustWrite(t, path, "#!/bin/sh\n"+script+"\n")

	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

// TestInstalledAbove: a worktree inside the main checkout has no node_modules
// of its own and uses the checkout's, also past one its branch has in git. A
// branch that adds the checkout's to git ends it.
func TestInstalledAbove(t *testing.T) {
	root := t.TempDir()
	mustInit(t, root)

	tool := filepath.Join(root, "node_modules", ".bin", "prettier")
	mustTool(t, tool, "")

	tree := filepath.Join(root, ".claude", "worktrees", "x")
	mustMkdir(t, tree)
	mustInit(t, tree)
	mustTool(t, filepath.Join(tree, "node_modules", ".bin", "prettier"), "")
	mustGit(t, tree, "add", "node_modules")

	file, argv := filepath.Join(tree, "src", "a.ts"), []string{"prettier"}
	if got := localBin(file, argv); got[0] != tool {
		t.Fatalf("the checkout's: %q", got)
	}

	mustGit(t, root, "add", "node_modules")

	if got := localBin(file, argv); got[0] != "prettier" {
		t.Fatalf("one in git by now: %q", got)
	}
}

// gitOnly leaves git alone on the PATH, in the folder it returns.
func gitOnly(t *testing.T) string {
	t.Helper()

	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}

	bin := t.TempDir()
	if err := os.Symlink(gitBin, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", bin)

	return bin
}

// TestInstalledAfterInit: a node_modules in no repository counts from the
// moment there is one, before anything is in its index.
func TestInstalledAfterInit(t *testing.T) {
	root := t.TempDir()
	tool := filepath.Join(root, "node_modules", ".bin", "prettier")
	mustTool(t, tool, "")

	file, argv := filepath.Join(root, "a.ts"), []string{"prettier"}
	if got := localBin(file, argv); got[0] != "prettier" {
		t.Fatalf("in no repository: %q", got)
	}

	mustInit(t, root)

	if got := localBin(file, argv); got[0] != tool {
		t.Fatalf("after git init: %q", got)
	}
}

// TestStrayTypeScript: typescript-language-server runs the TypeScript it finds
// from the workspace up. Where nobody is known to have installed that one, it
// is given the one on the PATH, and does not start without.
func TestStrayTypeScript(t *testing.T) {
	bin := gitOnly(t)
	global := filepath.Join(t.TempDir(), "node_modules", "typescript")
	argv := []string{"/opt/typescript-language-server", "--stdio"}
	typescript := func(dir string) string {
		mustWrite(t, filepath.Join(dir, "package.json"), `{"version":"5.9.3"}`)
		mustWrite(t, filepath.Join(dir, "lib", "tsserver.js"), "")

		return filepath.Join(dir, "lib", "tsserver.js")
	}

	for name, c := range map[string]struct {
		in    string // where the TypeScript is, from the workspace
		git   bool
		track bool
	}{
		"committed":          {"node_modules", true, true},
		"Yarn's SDK":         {".yarn/sdks", true, true},
		"above, in no git":   {"../node_modules", true, false},
		"a folder in no git": {"node_modules", false, false},
	} {
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "app")
			mustMkdir(t, root)

			stray := filepath.Join(root, c.in, "typescript")
			typescript(stray)

			if c.git {
				mustInit(t, root)
			}

			if c.track {
				mustGit(t, root, "add", ".")
			}

			var p lspPool

			file := filepath.Join(root, "web", "a.js")
			if _, err := p.get(root, file, "javascript", argv); err == nil || !strings.Contains(err.Error(), "would run "+stray) {
				t.Fatalf("none on the PATH: %v", err)
			}

			server := typescript(global)
			mustTool(t, filepath.Join(global, "bin", "tsc"), "")

			if err := os.Symlink(filepath.Join(global, "bin", "tsc"), filepath.Join(bin, "tsc")); err != nil {
				t.Fatal(err)
			}

			defer mustRemove(t, filepath.Join(bin, "tsc"))

			if opts := serverOptions(root, file, argv); !reflect.DeepEqual(opts, map[string]any{"tsserver": map[string]any{"path": server}}) {
				t.Fatalf("one on the PATH: %v", opts)
			}

			if !c.git {
				return
			}

			for _, in := range []string{".vscode/pnpify", "web/node_modules"} { // generated, and the package's own nearer still
				server = typescript(filepath.Join(root, in, "typescript"))
				if opts := serverOptions(root, file, argv); !reflect.DeepEqual(opts, map[string]any{"tsserver": map[string]any{"path": server}}) {
					t.Fatalf("installed in %s: %v", in, opts)
				}
			}
		})
	}
}

func TestCodeActions(t *testing.T) {
	m := testModelSized(t, 120, 30)
	code := filepath.Join(m.ws, "src", "deep", "x.go")
	m.pv, m.preview, m.focus = preview{kind: pvFile, path: code, ready: true, plain: [][]rune{[]rune("package x")}}, true, onMain

	// The menu offers it wherever a server is configured, and [keys] can bind it.
	if !slices.ContainsFunc(m.commands(), func(it item) bool { return commandID(it.label) == "editor.quickFix" }) {
		t.Fatal("Editor: Quick fix… is missing from the commands")
	}

	// No server for the language: the flash says what to put in config.toml.
	m.st.Settings.LSP = map[string][]string{"go": {}}
	defaultServers["go"] = nil

	t.Cleanup(func() { defaultServers["go"] = []string{"gopls"} })

	cmd := m.pv.key(m, keyMsg("."))

	msg, _ := cmd().(flashMsg)
	if !strings.Contains(msg.text, "no language server for .go") {
		t.Fatalf("flash = %q", msg.text)
	}

	// An empty answer says so rather than opening an empty menu.
	cmd = m.onActions(actionsMsg{root: m.ws, path: m.pv.path})

	msg, _ = cmd().(flashMsg)
	if m.modal != nil || !strings.Contains(msg.text, "no code actions") {
		t.Fatalf("empty actions: modal=%v flash=%q", m.modal, msg.text)
	}
	// The menu opens under the cursor line, its actions under their group.
	m.onActions(actionsMsg{root: m.ws, path: m.pv.path, acts: []lsp.Action{
		{Title: "Browse documentation", Kind: "source.doc"},
		{Title: "Extract function", Kind: "refactor.extract.function"},
	}})

	if m.modal == nil {
		t.Fatal("no menu")
	}

	var labels []string
	for _, it := range m.modal.items {
		labels = append(labels, ansi.Strip(it.label))
	}

	want := []string{"Extract", "Extract function", "More actions…", "Browse documentation"}
	if !slices.Equal(labels, want) {
		t.Fatalf("menu rows = %q, want %q", labels, want)
	}

	if m.modal.l.sel != 1 {
		t.Fatalf("the first action is selected, not the heading: sel=%d", m.modal.l.sel)
	}

	if x, y := m.lightbulb(0); m.modal.x != x || m.modal.y != y || y <= 1 {
		t.Fatalf("menu at %d,%d, want the row under the cursor %d,%d", m.modal.x, m.modal.y, x, y)
	}
}

func TestRenameSymbol(t *testing.T) {
	m := testModelSized(t, 120, 30)
	code := filepath.Join(m.ws, "src", "deep", "x.go")
	m.pv, m.preview, m.focus = preview{
		kind: pvFile, path: code, ready: true,
		plain: [][]rune{[]rune("package x"), []rune("func Total() int {")}, cur: pos{1, 7},
	}, true, onMain

	// F2 opens a prompt carrying the identifier under the cursor.
	press(m, "f2")

	if m.modal == nil || m.modal.input.Value() != "Total" {
		t.Fatalf("rename prompt = %v", m.modal != nil)
	}
	// It is inline: the box opens at the start of the symbol, not centred.
	if x, y := m.lightbulb(m.pv.cur.col - 5 + 3); m.modal.x != x || m.modal.y != y {
		t.Fatalf("rename box at %d,%d, want the symbol at %d,%d", m.modal.x, m.modal.y, x, y)
	}
	// The same name, or none, is a no-op.
	if cmd := m.modal.submit(m, "Total"); cmd != nil {
		t.Fatal("renaming to the same name does nothing")
	}

	if a, b := wordRange([]rune("a.b_c2 d"), 3); a != 2 || b != 6 {
		t.Fatalf("wordRange = %d,%d, want 2,6", a, b)
	}

	if a, b := wordRange([]rune("  "), 1); a != b {
		t.Fatalf("wordRange on blanks = %d,%d, want an empty range", a, b)
	}

	if !slices.ContainsFunc(m.commands(), func(it item) bool { return commandID(it.label) == "editor.renameSymbol" }) {
		t.Fatal("Editor: Rename symbol… is missing from the commands")
	}
}

func TestFindInFile(t *testing.T) {
	m := testModelSized(t, 120, 30)
	code := filepath.Join(m.ws, "src", "deep", "x.go")
	lines := []string{"package x", "", "func Total() int { return 0 }", "// total again", "var x = Total"}
	styled := make([]string, len(lines))

	plain := make([][]rune, len(lines))
	for i, l := range lines {
		styled[i], plain[i] = l, []rune(l)
	}

	m.pv, m.preview, m.focus = preview{kind: pvFile, path: code, ready: true, lines: styled, plain: plain}, true, onMain

	// ⌃f opens the box; typing collects the matches, case-insensitively.
	press(m, "ctrl+f")

	if !m.pv.find.editing || !m.typing() {
		t.Fatal("ctrl+f focuses the find box")
	}

	press(m, "t", "o", "t", "a", "l")

	if len(m.pv.hits) != 3 || m.pv.hit != 0 {
		t.Fatalf("hits = %+v hit=%d", m.pv.hits, m.pv.hit)
	}
	// The match is selected, so the cursor and the status follow it.
	if a, b, ok := m.pv.selection(); !ok || a != (pos{2, 5}) || b != (pos{2, 10}) {
		t.Fatalf("selection = %+v..%+v (%v)", a, b, ok)
	}

	if got := m.pv.findStatus(); got != "1 of 3" {
		t.Fatalf("status = %q", got)
	}

	out := checkWidths(t, m)
	if !strings.Contains(out, "1 of 3") {
		t.Fatalf("the footer shows the count:\n%s", out)
	}
	// ⏎ walks forward and wraps, esc closes the box but keeps the matches.
	press(m, "enter")

	if a, _, _ := m.pv.selection(); a.line != 3 {
		t.Fatalf("enter goes to the next match: %+v", a)
	}

	press(m, "enter", "enter")

	if m.pv.hit != 0 || m.pv.findStatus() != "1 of 3" {
		t.Fatalf("enter wraps: hit=%d", m.pv.hit)
	}

	press(m, "esc")

	if m.pv.find.on || m.typing() {
		t.Fatal("esc closes the find box")
	}
	// F3 keeps walking the matches with the box closed, as VS Code does.
	press(m, "f3")

	if m.pv.hit != 1 {
		t.Fatalf("f3 goes to the next match, hit=%d", m.pv.hit)
	}

	press(m, "shift+f3")

	if m.pv.hit != 0 {
		t.Fatalf("shift+f3 goes back, hit=%d", m.pv.hit)
	}
	// A query with no matches says so rather than jumping anywhere.
	press(m, "ctrl+f")
	m.pv.find.input.SetValue("zzz")
	m.pv.refind(m)

	if len(m.pv.hits) != 0 || m.pv.findStatus() != "No results" {
		t.Fatalf("no results: %+v %q", m.pv.hits, m.pv.findStatus())
	}

	// The toggles: match case, whole word, regular expression (⌥c ⌥w ⌥r).
	m.pv.find.input.SetValue("total")
	press(m, "alt+c")

	if len(m.pv.hits) != 1 || m.pv.hits[0].at.line != 3 {
		t.Fatalf("match case: %+v", m.pv.hits)
	}

	press(m, "alt+c")
	m.pv.find.input.SetValue("tota")
	press(m, "alt+w")

	if len(m.pv.hits) != 0 {
		t.Fatalf("whole word: %+v", m.pv.hits)
	}

	press(m, "alt+w", "alt+r")
	m.pv.find.input.SetValue(`T.tal\b`)
	m.pv.refind(m)

	if len(m.pv.hits) != 3 || m.pv.hits[0].end-m.pv.hits[0].at.col != 5 {
		t.Fatalf("regex: %+v", m.pv.hits)
	}
	// The widget floats at the top right; matches carry find's colors, the
	// current one its own.
	view := m.View().Content
	x0, bw, ok := m.pv.findRect(m)

	top := strings.Split(ansi.Strip(view), "\n")[m.mainY()+1]
	if !ok || !strings.Contains(ansi.Cut(top, m.mainX()+x0, m.mainX()+x0+bw), "Aa") || !strings.Contains(top, " of 3") {
		t.Fatalf("widget row %q", top)
	}

	if !strings.Contains(view, bgParams(pal.findHitBg)) || !strings.Contains(view, bgParams(pal.findMatchBg)) {
		t.Fatal("matches are not painted")
	}

	checkWidths(t, m)
	// Its buttons click: regex off again, then ✕ closes.
	_, acts := m.pv.findActs(bw)
	click(m, m.mainX()+x0+acts[2].x+1, m.mainY()+1, tea.MouseLeft)

	if m.pv.findRegex {
		t.Fatal("clicking .* did not turn the regex off")
	}

	click(m, m.mainX()+x0+acts[5].x+1, m.mainY()+1, tea.MouseLeft)

	if m.pv.find.on {
		t.Fatal("clicking ✕ did not close the widget")
	}
}

// TestFindFollowsEdits keeps the matches in step with the text: an edit or a
// reload recollects them instead of dropping them.
func TestFindFollowsEdits(t *testing.T) {
	m, _ := editorModel(t, "a.go", "total\nx\ntotal\n")
	press(m, "ctrl+f", "t", "o", "t", "a", "l")

	if len(m.pv.hits) != 2 || m.pv.findStatus() != "1 of 2" {
		t.Fatalf("hits %+v %q", m.pv.hits, m.pv.findStatus())
	}

	m.pv.editRaw(m, pos{1, 0}, pos{1, 1}, "total")

	if len(m.pv.hits) != 3 || m.pv.findStatus() != "1 of 3" {
		t.Fatalf("after an edit: %+v %q", m.pv.hits, m.pv.findStatus())
	}

	m.pv.refreshAll()

	if len(m.pv.hits) != 3 {
		t.Fatalf("after a full refresh: %+v", m.pv.hits)
	}
}

// TestReplaceInFile is the find widget's replace box: ⌃h opens it, ⏎ in it
// replaces the current match and moves on, ⌃⌥⏎ replaces every match as one
// undo step, AB keeps the case and $1 expands in regex mode.
func TestReplaceInFile(t *testing.T) {
	m, _ := editorModel(t, "a.go", "Total\nx\ntotal TOTAL\n")
	press(m, "ctrl+h")

	if !m.pv.find.editing || !m.pv.replOn || m.pv.repl.Focused() {
		t.Fatalf("ctrl+h opens the replace box with the caret in the empty query: editing=%v on=%v repl=%v",
			m.pv.find.editing, m.pv.replOn, m.pv.repl.Focused())
	}

	press(m, "t", "o", "t", "a", "l", "tab")

	if !m.pv.repl.Focused() || len(m.pv.hits) != 3 {
		t.Fatalf("tab moves to the replacement: focused=%v hits=%+v", m.pv.repl.Focused(), m.pv.hits)
	}

	press(m, "s", "u", "m")

	if len(m.pv.hits) != 3 || m.pv.repl.Value() != "sum" {
		t.Fatalf("typing a replacement leaves the matches alone: %+v %q", m.pv.hits, m.pv.repl.Value())
	}
	// The widget shows both rows; the second holds the replacement and AB.
	view := ansi.Strip(m.View().Content)
	x0, bw, ok := m.pv.findRect(m)
	rows := strings.Split(view, "\n")

	repl := ansi.Cut(rows[m.mainY()+2], m.mainX()+x0, m.mainX()+x0+bw)
	if !ok || m.pv.findH() != 4 || !strings.Contains(repl, "sum") || !strings.Contains(repl, "AB") {
		t.Fatalf("replace row %q", repl)
	}

	checkWidths(t, m)

	// ⏎ replaces the current match and selects the next one.
	press(m, "enter")

	if got := m.pv.text(); got != "sum\nx\ntotal TOTAL\n" {
		t.Fatalf("replace one: %q", got)
	}

	if len(m.pv.hits) != 2 || m.pv.hit != 0 || m.pv.hits[0].at.line != 2 {
		t.Fatalf("after the replacement the next match is current: hit=%d %+v", m.pv.hit, m.pv.hits)
	}
	// Preserve case copies the match's case; replace all is one undo step.
	press(m, "alt+p", "ctrl+alt+enter")

	if got := m.pv.text(); got != "sum\nx\nsum SUM\n" {
		t.Fatalf("replace all with preserve case: %q", got)
	}

	if len(m.pv.hits) != 0 || m.pv.findStatus() != "No results" {
		t.Fatalf("nothing left to find: %+v %q", m.pv.hits, m.pv.findStatus())
	}

	press(m, "esc", "ctrl+z")

	if got := m.pv.text(); got != "sum\nx\ntotal TOTAL\n" {
		t.Fatalf("undo takes replace all back in one step: %q", got)
	}
	// Regex mode expands groups; a tab in the line stays a tab.
	m.pv.editRaw(m, pos{1, 0}, pos{1, 1}, "\tfoo(1)")
	press(m, "ctrl+h")

	if !m.pv.repl.Focused() {
		t.Fatal("ctrl+h with a query goes to the replacement")
	}

	m.pv.find.input.SetValue(`foo\((\d)\)`)
	m.pv.findRegex, m.pv.findPreserve = true, false
	m.pv.refind(m)
	m.pv.repl.SetValue("bar[$1]")
	press(m, "enter")

	if got := m.pv.text(); got != "sum\n\tbar[1]\ntotal TOTAL\n" {
		t.Fatalf("regex replace: %q", got)
	}
	// The chevron closes the box; a click in the replace row reopens focus there.
	click(m, m.mainX()+x0+1, m.mainY()+1, tea.MouseLeft)

	if m.pv.replOn || m.pv.repl.Focused() || !m.pv.find.editing {
		t.Fatalf("the chevron closes the replace box: on=%v", m.pv.replOn)
	}

	click(m, m.mainX()+x0+1, m.mainY()+1, tea.MouseLeft)

	if !m.pv.replOn || !m.pv.repl.Focused() {
		t.Fatal("the chevron opens it again")
	}

	if !hasCommand(m, "editor.replace") {
		t.Fatal("Editor: Replace is missing from the commands")
	}
}

// TestReplacePartOfCharacter: a match that is a part of a character shows as
// all of it and is replaced alone, one at a time as all at once.
func TestReplacePartOfCharacter(t *testing.T) {
	for _, c := range []struct{ text, find, with, want string }{
		{"\tcafe\u0301 x", "e", "a", "\tcafa\u0301 x"},
		{"👍🏽 x", "👍", "👎", "👎🏽 x"},
		{"cafe\u0301 x", "\u0301", "", "cafe x"},
	} {
		for _, replace := range []func(*preview, *Model) tea.Cmd{(*preview).replaceOne, (*preview).replaceAll} {
			m, _ := editorModel(t, "a.txt", c.text)
			m.pv.startReplace(m)
			m.pv.find.input.SetValue(c.find)
			m.pv.repl.SetValue(c.with)
			m.pv.refind(m)
			replace(&m.pv, m)

			if got := m.pv.buf.text(); got != c.want {
				t.Errorf("%q with %q for %q is %q, want %q", c.text, c.with, c.find, got, c.want)
			}
		}
	}
}

// TestReplaceReadOnly keeps replace away from what cannot be edited.
func TestReplaceReadOnly(t *testing.T) {
	m := testModelSized(t, 120, 30)
	lines := []string{"total", "total"}

	styled, plain := make([]string, 2), make([][]rune, 2)
	for i, l := range lines {
		styled[i], plain[i] = l, []rune(l)
	}

	m.pv, m.preview, m.focus = preview{kind: pvFile, path: filepath.Join(m.ws, "x.go"), ready: true, lines: styled, plain: plain}, true, onMain
	press(m, "ctrl+h")

	if m.pv.find.on || m.pv.replOn {
		t.Fatal("ctrl+h does nothing without a buffer")
	}

	press(m, "ctrl+f", "ctrl+h")

	if m.pv.replOn || m.pv.findH() != 3 {
		t.Fatal("the widget of a read-only file has no replace box")
	}

	if hasCommand(m, "editor.replace") {
		t.Fatal("Editor: Replace offered on a read-only file")
	}
}

func TestPeekLongLine(t *testing.T) {
	m := testModelSized(t, 120, 30)
	code := filepath.Join(m.ws, "store.go")
	mustWrite(t, code, "package main\n\nfunc (s *Store) TotalWithTaxes() int { return 0 }\n")
	m.pv, m.preview, m.focus = preview{kind: pvFile, path: code}, true, onMain
	m.openPeek("References", []lsp.Location{{Path: code, Line: 2, Col: 16, EndLine: 2, EndCol: 30}})

	hl := matchStyle(style{}).Render("TotalWithTaxes")

	row := m.refs.renderRow(m, 1, 34, false, nil)
	if plain := ansi.Strip(row); !strings.HasPrefix(plain, "  …*Store) TotalWithTaxes") || !strings.Contains(row, hl) {
		t.Fatalf("a long line keeps its match whole: %q", plain)
	}

	if plain := ansi.Strip(m.refs.renderRow(m, 1, 80, false, nil)); !strings.HasPrefix(plain, "  func (s *Store) TotalWithTaxes") {
		t.Fatalf("a line that fits is not cut: %q", plain)
	}
}

func TestPeekKeepsCursor(t *testing.T) {
	m := testModelSized(t, 120, 30)
	code := filepath.Join(m.ws, "long.go")
	mustWrite(t, code, strings.Repeat("x := 1\n", 80))
	fire(m, m.openFileAt(code, 40, 0, 0, false))
	m.openPeek("References", []lsp.Location{{Path: code, Line: 40, Col: 0, EndLine: 40, EndCol: 1}})

	if k := m.pv.cursorRow(m.pvW()) - m.pv.top; k < 0 || k != m.peekRow() {
		t.Fatalf("the peek opens right under the cursor's line: row %d, peek under %d", k, m.peekRow())
	}

	// The source pane's line numbers line up with the editor's above it.
	out := strings.Split(checkWidths(t, m), "\n")
	top := slices.IndexFunc(out, func(l string) bool { return strings.Contains(l, "References (1)") })
	src, _, _ := strings.Cut(ansi.Strip(ansi.Cut(out[top+1], m.mainX(), m.w)), "│")
	ed := ansi.Strip(ansi.Cut(out[top-2], m.mainX(), m.w)) // over the rule

	if lead := func(s string) int { return len(s) - len(strings.TrimLeft(s, " ")) }; lead(src) != lead(ed) {
		t.Fatalf("source pane %q, editor %q", src, ed)
	}
}

// TestFindNarrow draws the find widget in every width an editor group takes,
// its buttons where a click finds them: it used to vanish under 38 columns
// and keep the keyboard.
func TestFindNarrow(t *testing.T) {
	m, _ := editorModel(t, "a.txt", "total\ntotal\n")
	press(m, "ctrl+h")
	m.pv.find.input.SetValue("tot")

	for bw := findW; bw >= findMinW; bw-- {
		field, acts := m.pv.findActs(bw)
		row := findRow(field, acts, findLook{input: &m.pv.find.input, lead: "  ", status: "1 of 2"})

		if w := ansi.StringWidth(row); w != bw {
			t.Fatalf("%d wide: the row takes %d: %q", bw, w, ansi.Strip(row))
		}

		for _, a := range append(acts, m.pv.replActs(field, bw)...) {
			if a.w > 0 && (a.x < findBoxText+field || a.x+a.w > bw-1) {
				t.Fatalf("%d wide: %q at %d", bw, a.tip, a.x)
			}
		}
	}

	m.Update(tea.WindowSizeMsg{Width: 30, Height: 30})

	x0, bw, ok := m.pv.findRect(m)

	view := strings.Split(checkWidths(t, m), "\n")
	if row := ansi.Cut(view[m.mainY()+1], m.mainX()+x0, m.mainX()+x0+bw); !ok || bw >= findCountW || !strings.HasPrefix(ansi.Strip(row), "│") {
		t.Fatalf("%d wide: %q", bw, ansi.Strip(row))
	}
}

// TestPeekLineOnce: a minified file is one line, whose text the list keeps once
// for all the references on it.
func TestPeekLineOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "min.js")
	mustWrite(t, path, "var a=1;a=a+1\nvar b\n")

	var locs []lsp.Location
	for _, col := range []int{4, 8, 10} {
		locs = append(locs, lsp.Location{Path: path, Col: col, EndCol: col + 1})
	}

	got := buildPeek("References", locs, nil).files[0].locs
	for i, loc := range got {
		if loc.text != "var a=1;a=a+1" || unsafe.StringData(loc.text) != unsafe.StringData(got[0].text) {
			t.Errorf("reference %d keeps %q of its own", i, loc.text)
		}
	}
}

// TestPeekLargeFile: of a long file only the lines around the hit are colored,
// or the frame that shows it takes seconds; the numbers stay the file's.
func TestPeekLargeFile(t *testing.T) {
	m := testModelSized(t, 160, 40)
	path := filepath.Join(m.ws, "gen.go")

	var src strings.Builder
	for i := range 25000 {
		fmt.Fprintf(&src, "var V%d = 1\n\n", 2*i+1) // on the line it is named after
	}

	mustWrite(t, path, src.String())

	var locs []lsp.Location
	for _, line := range []int{1, 2000, 2600, 30000, 49998} {
		locs = append(locs, lsp.Location{Path: path, Line: line, EndLine: line})
	}

	m.openPeek("References", locs)

	for i, loc := range locs {
		m.refs.l.sel = i + 1
		out := ansi.Strip(strings.Join(m.refs.source(60, 20), "\n"))

		n := loc.Line + 1 - loc.Line%2
		if want := fmt.Sprintf("%d var V%d = 1", n, n); !strings.Contains(out, want) {
			t.Errorf("line %d: no %q in\n%s", loc.Line, want, out)
		}

		if n := len(m.refs.src); n > maxPreviewLines {
			t.Errorf("line %d: %d lines colored for the 20 on screen", loc.Line, n)
		}
	}
}
