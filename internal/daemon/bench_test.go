package daemon

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/xseman/pando/internal/proto"
)

// BenchmarkScreenScrolled fetches a page scrolled back into a full
// scrollback, as the TUI does on every screen event while it is scrolled.
func BenchmarkScreenScrolled(b *testing.B) {
	s := testSession(200, 50)

	var out strings.Builder
	for i := range 12000 {
		fmt.Fprintf(&out, "\x1b[38;5;%dmline %d\x1b[0m \x1b[1m%s\x1b[m\r\n", i%255, i, strings.Repeat("word ", 30))
	}

	s.drain(func() { _, _ = s.emu.WriteString(out.String()) })

	b.ReportAllocs()

	for b.Loop() {
		_ = s.screen(proto.ScreenParams{Cols: 200, Rows: 50, Scroll: 30})
	}
}

// BenchmarkOutput feeds a session busy output past a full scrollback, as
// its reader does: the emulator, then the rows scrolled off moved to back.
func BenchmarkOutput(b *testing.B) {
	s := testSession(200, 50)

	var out strings.Builder
	for i := range 100 {
		fmt.Fprintf(&out, "\x1b[38;5;%dm● %d\x1b[0m Thinking about the problem, reading internal/ui/app.go:%d\r\n", i%200+16, i, i)
	}

	chunk := out.String()

	for range scrollMax / 100 {
		s.drain(func() { _, _ = s.emu.WriteString(chunk) })
	}

	b.SetBytes(int64(len(chunk)))
	b.ReportAllocs()

	for b.Loop() {
		s.drain(func() { _, _ = s.emu.WriteString(chunk) })
	}
}

// agentScreen is a full screen the way an agent paints it: 24-bit colors,
// rules, wide characters, bold words and blank rows, cols x rows.
func agentScreen(cols, rows, seed int) string {
	var b strings.Builder

	b.WriteString("\x1b[H")

	for y := range rows {
		if y > 0 {
			b.WriteString("\r\n")
		}

		switch (y + seed) % 8 {
		case 0:
			b.WriteString("\x1b[38;2;136;136;136m" + strings.Repeat("─", cols-1) + "\x1b[39m")
		case 1:
			fmt.Fprintf(&b, "\x1b[38;2;78;186;101m●\x1b[39m \x1b[1mUpdate\x1b[22m(internal/ui/app_%d.go)", y+seed)
		case 2, 3, 4:
			fmt.Fprintf(&b, "\x1b[48;2;2;40;0m\x1b[38;2;80;200;80m %4d +\x1b[38;2;248;248;242m \x1b[38;2;249;38;114mfunc\x1b[38;2;248;248;242m (m *\x1b[38;2;166;226;46mModel\x1b[38;2;248;248;242m) view%d() string { \x1b[38;2;117;113;94m// what it draws\x1b[38;2;248;248;242m \x1b[0m\x1b[48;2;2;40;0m\x1b[K\x1b[49m", 100+y, seed)

			continue

		case 5:
			fmt.Fprintf(&b, "  端末の画面を読む %d 한국어 텍스트 👍 done", seed)
		case 6:
			fmt.Fprintf(&b, "\x1b[2m  ⎿  Read %d lines (ctrl+o to expand)\x1b[22m", seed+y)
		}

		b.WriteString("\x1b[K")
	}

	return b.String()
}

// screenChanges are what an agent writes between two frames, by how much of
// the screen it changes: 48 frames of each, to go round.
var screenChanges = []struct {
	name   string
	frames []string
}{
	{"spinner", frames(func(i int) string {
		return fmt.Sprintf("\x1b7\x1b[45;1H\x1b[38;2;215;119;87m%c\x1b[39m \x1b[38;2;215;119;87mThinking…\x1b[39m \x1b[2m(%ds · ↓ %d tokens)\x1b[22m\x1b[K\x1b8", []rune("·✢✳✶✻✽")[i%6], i%60, i%5000)
	})},
	{"scroll", frames(func(i int) string {
		var b strings.Builder

		b.WriteString("\x1b[50;1H")

		for j := range 3 {
			fmt.Fprintf(&b, "\r\n  \x1b[1mline %d\x1b[22m of an answer that \x1b[38;2;177;185;249m`streams`\x1b[39m in, %d words of it", i*3+j, j)
		}

		return b.String()
	})},
	{"repaint", frames(func(i int) string { return agentScreen(200, 50, i%8) })},
}

func frames(draw func(i int) string) []string {
	all := make([]string, 48)
	for i := range all {
		all[i] = draw(i)
	}

	return all
}

// BenchmarkScreen is one frame of a session on view: the agent's output, then
// the screen a client fetches for it.
func BenchmarkScreen(b *testing.B) {
	for _, change := range screenChanges {
		b.Run(change.name, func(b *testing.B) {
			s := testSession(200, 50)
			s.drain(func() { _, _ = s.emu.WriteString(agentScreen(200, 50, 0)) })
			b.ReportAllocs()

			for i := 0; b.Loop(); i++ {
				s.drain(func() { _, _ = s.emu.WriteString(change.frames[i%48]) })
				_ = s.screen(proto.ScreenParams{Cols: 200, Rows: 50})
			}
		})
	}
}

// BenchmarkScreenCall is BenchmarkScreen as a client sees it: session.screen
// of a running session over the daemon's socket, the reply decoded.
func BenchmarkScreenCall(b *testing.B) {
	d := start(b)()
	b.Cleanup(d.Close)

	var info proto.Session

	call(b, "session.new", proto.SessionSpec{Workspace: b.TempDir(), Agent: "sh", Cmd: []string{"sleep", "600"}}, &info)

	s, err := d.session(info.ID)
	if err != nil {
		b.Fatal(err)
	}

	write := func(text string) {
		s.mu.Lock()
		defer s.mu.Unlock()

		s.drain(func() { _, _ = s.emu.WriteString(text) })
	}

	fetch := func() {
		var scr proto.Screen
		call(b, "session.screen", proto.ScreenParams{ID: info.ID, Cols: 200, Rows: 50}, &scr)

		if len(scr.Lines) != 50 {
			b.Fatalf("%d lines", len(scr.Lines))
		}
	}

	fetch()

	for _, change := range screenChanges {
		b.Run(change.name, func(b *testing.B) {
			write(agentScreen(200, 50, 0))
			b.ReportAllocs()

			for i := 0; b.Loop(); i++ {
				write(change.frames[i%48])
				fetch()
			}
		})
	}
}

// BenchmarkOutputUnseen is a frame of each of sixteen agents at work that
// nobody looks at.
func BenchmarkOutputUnseen(b *testing.B) {
	for _, change := range screenChanges {
		b.Run(change.name, func(b *testing.B) {
			ss := make([]*session, 16)
			for i := range ss {
				ss[i] = testSession(200, 50)
				ss[i].drain(func() { _, _ = ss[i].emu.WriteString(agentScreen(200, 50, i)) })
			}

			b.ReportAllocs()

			for i := 0; b.Loop(); i++ {
				for _, s := range ss {
					s.drain(func() { _, _ = s.emu.WriteString(change.frames[i%48]) })
				}
			}
		})
	}
}

// BenchmarkResize takes a session with a full scrollback to another size and
// back, the screen fetched at each, as a drag of the window's edge does.
func BenchmarkResize(b *testing.B) {
	s := testSession(200, 50)

	for i := range scrollMax / 50 {
		s.drain(func() { _, _ = s.emu.WriteString(agentScreen(200, 50, i) + "\r\n") })
	}

	b.ReportAllocs()

	for b.Loop() {
		_ = s.screen(proto.ScreenParams{Cols: 160, Rows: 44})
		_ = s.screen(proto.ScreenParams{Cols: 200, Rows: 50})
	}
}

// BenchmarkTick classifies the screen of an agent that has just written.
func BenchmarkTick(b *testing.B) {
	s := testSession(200, 50)
	s.exited, s.program = false, "claude"
	s.drain(func() { _, _ = s.emu.WriteString(agentScreen(200, 50, 0)) })

	now := time.Now()

	b.ReportAllocs()

	for i := 0; b.Loop(); i++ {
		s.drain(func() { _, _ = s.emu.WriteString(screenChanges[0].frames[i%48]) })
		s.lastOutput = now.Add(time.Duration(i))
		s.tick(now)
	}
}
