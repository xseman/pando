package ui

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi/kitty"

	"github.com/xseman/pando/internal/proto"
)

// sessionImage is an image as a session's screen has it, 4 by 2 cells.
var sessionImage = fileImage{id: 2<<24 | 200, cols: 4, rows: 2}

// sessionImageModel is a split with session s1 of agent on the right, whose
// app takes the mouse and shows sessionImage from the third column of its
// second row.
func sessionImageModel(t *testing.T, agent string) *Model {
	t.Helper()
	t.Setenv("TMUX", "")

	m := groupsModel(t)
	m.inputs = make(chan proto.InputParams, 8)
	m.kitty.on, m.kitty.cell = true, [2]int{10, 20}
	m.sessions[0].Agent = agent

	press(m, `ctrl+\`)
	m.Update(focusSessionMsg("s1"))

	lines := []string{"a picture:"}
	for _, row := range sessionImage.cells(4, 2) {
		lines = append(lines, "ab"+row+"cd")
	}

	sent := fmt.Sprintf("\x1b_Ga=T,U=1,q=2,i=%d,p=1,c=4,r=2,f=100,m=1;AAAA\x1b\\\x1b_Gm=0;BBBB\x1b\\", sessionImage.id)
	m.Update(screenMsg{id: "s1", scr: proto.Screen{Lines: lines, Cols: 80, CursorVisible: true, Mouse: true, Graphics: sent}, seq: m.term.seq})

	if !m.tiled() || !m.showsSession() || len(m.term.scr.Lines) != 3 {
		t.Fatalf("tiled %v, on screen %v, %d lines", m.tiled(), m.showsSession(), len(m.term.scr.Lines))
	}

	return m
}

// maximizeCommand is what the terminal is told to give sessionImage the whole
// editor area.
func maximizeCommand(m *Model) string {
	in := m.area().main()

	return placeCommand(fileImage{id: sessionImage.id, cols: in.w - 1, rows: in.h})
}

// onSessionImage is a mouse event of button b on the image.
func onSessionImage(m *Model, b tea.MouseButton, mod tea.KeyMod) tea.Mouse {
	return tea.Mouse{X: m.mainX() + 3, Y: m.mainY() + 1, Button: b, Mod: mod}
}

// TestMaximizeSessionImage: a click on an image an agent shows gives it the
// whole editor area over the split, a second one the split back; neither
// reaches the agent, though it takes the mouse.
func TestMaximizeSessionImage(t *testing.T) {
	m := sessionImageModel(t, "claude")
	side, was := m.area(), m.boxOf(m.cur)
	at := onSessionImage(m, tea.MouseLeft, 0)

	_, cmd := m.Update(tea.MouseClickMsg(at))
	m.Update(tea.MouseReleaseMsg(at))

	if !slices.Contains(runAll(cmd), tea.Msg(tea.RawMsg{Msg: maximizeCommand(m)})) {
		t.Fatalf("the terminal is not told %q", maximizeCommand(m))
	}

	out := checkWidths(t, m)
	if n := strings.Count(out, string(kitty.Placeholder)); n != m.kitty.big.cols*m.kitty.big.rows || m.boxOf(m.cur) != side || m.area() != side {
		t.Fatalf("%d placeholder cells of %+v in %+v, want all of %+v:\n%s", n, m.kitty.big, m.boxOf(m.cur), side, out)
	}

	if m.View().Cursor != nil {
		t.Error("the session's cursor shows over the image")
	}

	m.Update(tea.WindowSizeMsg{Width: 170, Height: 44})

	if got := placeCommand(m.kitty.big); got != maximizeCommand(m) {
		t.Errorf("in a larger window the image has %q, want %q", got, maximizeCommand(m))
	}

	m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	m.Update(tea.MouseWheelMsg{X: at.X, Y: at.Y, Button: tea.MouseWheelUp})

	at = tea.Mouse{X: m.mainX() + m.mainW() - 9, Y: m.mainY() + 9, Button: tea.MouseLeft} // over the session, once the split is back
	_, cmd = m.Update(tea.MouseClickMsg(at))
	m.Update(tea.MouseReleaseMsg(at))

	if own := placeCommand(sessionImage); !slices.Contains(runAll(cmd), tea.Msg(tea.RawMsg{Msg: own})) {
		t.Fatalf("the terminal is not told %q", own)
	}

	if !m.tiled() || m.boxOf(m.cur) != was || strings.Count(checkWidths(t, m), string(kitty.Placeholder)) != 8 {
		t.Fatalf("tiled %v, the group at %+v, want %+v with its image", m.tiled(), m.boxOf(m.cur), was)
	}

	if len(m.inputs) > 0 {
		t.Fatalf("the agent gets %+v", *(<-m.inputs).Mouse)
	}
}

// TestSessionImageScrolledBack: an image in the scrollback of an agent that
// leaves the mouse to the terminal maximizes as one on its live screen.
func TestSessionImageScrolledBack(t *testing.T) {
	m := sessionImageModel(t, "claude")
	m.term.scr.Mouse, m.term.scr.Scrollback, m.term.scroll = false, 9, 5

	m.Update(tea.MouseClickMsg(onSessionImage(m, tea.MouseLeft, 0)))

	if m.bigImage.img != sessionImage.id || m.term.selecting {
		t.Fatalf("%+v is maximized, selecting %v", m.bigImage, m.term.selecting)
	}
}

// TestSessionImageClickIsTheApps: what is no plain left click on an image of
// an agent goes to the app.
func TestSessionImageClickIsTheApps(t *testing.T) {
	for _, tc := range []struct {
		name, agent string
		button      tea.MouseButton
		mod         tea.KeyMod
		dx          int
	}{
		{"terminal-browser's page", "browser", tea.MouseLeft, 0, 0},
		{"a shell's image", "shell", tea.MouseLeft, 0, 0},
		{"ctrl+click", "claude", tea.MouseLeft, tea.ModCtrl, 0},
		{"a right click", "claude", tea.MouseRight, 0, 0},
		{"beside the image", "claude", tea.MouseLeft, 0, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := sessionImageModel(t, tc.agent)
			at := onSessionImage(m, tc.button, tc.mod)
			at.X += tc.dx

			m.Update(tea.MouseClickMsg(at))

			if m.bigImage != (imageSpot{}) || len(m.inputs) != 1 {
				t.Fatalf("%+v is maximized, the app gets %d clicks", m.bigImage, len(m.inputs))
			}
		})
	}
}

// TestSessionImageKeys: any key takes the image back, esc only that, another
// one and a paste reach the session too.
func TestSessionImageKeys(t *testing.T) {
	for _, tc := range []struct {
		name string
		msg  tea.Msg
		want int
	}{
		{"esc", keyMsg("esc"), 0},
		{"x", keyMsg("x"), 1},
		{"a paste", tea.PasteMsg{Content: "x"}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := sessionImageModel(t, "claude")
			m.Update(tea.MouseClickMsg(onSessionImage(m, tea.MouseLeft, 0)))
			checkWidths(t, m)

			m.Update(tc.msg)

			if !m.tiled() || len(m.inputs) != tc.want {
				t.Fatalf("tiled %v, the session gets %d inputs, want %d", m.tiled(), len(m.inputs), tc.want)
			}

			if n := strings.Count(checkWidths(t, m), string(kitty.Placeholder)); n != 8 {
				t.Fatalf("%d placeholder cells are drawn, want the session's 8", n)
			}
		})
	}
}

// TestSessionImageLeft: the split comes back once another group, tab or
// session is in front, or the image is deleted.
func TestSessionImageLeft(t *testing.T) {
	deleted := fmt.Sprintf("\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", sessionImage.id)

	for name, leave := range map[string]func(m *Model){
		"another group":      func(m *Model) { m.focusGroup(m.grid.leaves()[0]) },
		"another tab":        func(m *Model) { m.openFile(m.ws+"/src/deep/x.go", false) },
		"the session killed": func(m *Model) { m.Update(sessionsMsg(nil)) },
		"the image deleted": func(m *Model) {
			m.Update(screenMsg{id: "s1", scr: proto.Screen{Graphics: deleted}, seq: -1})
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := sessionImageModel(t, "claude")
			m.Update(tea.MouseClickMsg(onSessionImage(m, tea.MouseLeft, 0)))

			if m.tiled() {
				t.Fatal("the image is not maximized")
			}

			leave(m)
			m.Update(tea.FocusMsg{})

			if m.bigImage != (imageSpot{}) || m.kitty.big != (fileImage{}) {
				t.Fatalf("%+v is still maximized", m.bigImage)
			}

			checkWidths(t, m)
		})
	}
}

// TestSessionImageSentAgain: an image its agent draws again while it is
// maximized stays so, and then goes back to the size it was last given.
func TestSessionImageSentAgain(t *testing.T) {
	m := sessionImageModel(t, "claude")
	m.Update(tea.MouseClickMsg(onSessionImage(m, tea.MouseLeft, 0)))

	resized := fileImage{id: sessionImage.id, cols: 6, rows: 3}
	msg := screenMsg{id: "s1", scr: proto.Screen{Graphics: placeCommand(resized)}}
	raw, _ := m.kitty.draw(&msg)().(tea.RawMsg)

	if want := placeCommand(resized) + maximizeCommand(m); raw.Msg != want {
		t.Fatalf("the terminal is written %q, want %q", raw.Msg, want)
	}

	_, cmd := m.Update(keyMsg("esc"))
	if !slices.Contains(runAll(cmd), tea.Msg(tea.RawMsg{Msg: placeCommand(resized)})) {
		t.Fatalf("the terminal is not told %q", placeCommand(resized))
	}
}

// TestSessionImageKeepsSize: a session is not resized while its image has
// the editor area, else the agent lays itself out anew on both clicks.
func TestSessionImageKeepsSize(t *testing.T) {
	l := fetchModel(t, 2)
	m := l.m

	var sized [][2]int

	l.onScreen = func(p proto.ScreenParams) {
		if p.ID == "s1" && p.Cols > 0 {
			sized = append(sized, [2]int{p.Cols, p.Rows})
		}
	}

	settle := func(cmd tea.Cmd) {
		l.run(cmd)

		for len(l.pending) > 0 {
			l.deliver(0)
		}
	}

	settle(m.fetchScreen())

	m.kitty.own = map[int]image.Point{sessionImage.id: {X: 4, Y: 2}}
	m.bigImage = imageSpot{m.cur, m.sess, sessionImage.id}

	settle(m.fetchScreen())
	l.output(m.sess)
	settle(nil)

	settle(m.closeImage())

	if want := [2]int{m.mainW() - 1, m.mainH()}; len(sized) != 2 || sized[0] != want || sized[1] != want {
		t.Fatalf("the session is sized to %v, want %v before its image and after it", sized, want)
	}
}

// TestSessionImagePointer: the pointer says what a click on the image does,
// in a group without the keyboard too.
func TestSessionImagePointer(t *testing.T) {
	m := sessionImageModel(t, "claude")
	at := onSessionImage(m, tea.MouseNone, 0)

	over := func(want string, x int) {
		t.Helper()
		m.Update(tea.MouseMotionMsg{X: x, Y: at.Y})

		if m.shape != want {
			t.Errorf("over column %d the pointer is %q, want %q", x, m.shape, want)
		}
	}

	over("zoom-in", at.X)
	over("default", at.X+3)

	press(m, "ctrl+1")
	over("zoom-in", at.X)

	press(m, "ctrl+2")
	m.Update(tea.MouseClickMsg(onSessionImage(m, tea.MouseLeft, 0)))
	m.term.find.on = true // it is under the image

	over("zoom-out", at.X+3)
}
