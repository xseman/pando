package ui

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi/kitty"

	"github.com/xseman/pando/internal/proto"
)

// sessionImage is an image as a session's screen has it, 4 by 2 cells.
var sessionImage = fileImage{id: 2<<24 | 200, pixels: image.Pt(400, 300), cols: 4, rows: 2}

// sendSessionImage is the commands that bring sessionImage.
func sendSessionImage(t *testing.T) string {
	t.Helper()

	data, err := encodePNG(image.NewRGBA(image.Rectangle{Max: sessionImage.pixels}))
	if err != nil {
		t.Fatal(err)
	}

	return kittyTransmit(sessionImage, data)
}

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

	m.Update(screenMsg{id: "s1", scr: proto.Screen{Lines: lines, Cols: 80, CursorVisible: true, Mouse: true, Graphics: sendSessionImage(t)}, seq: m.term.seq})

	if !m.tiled() || !m.showsSession() || len(m.term.scr.Lines) != 3 {
		t.Fatalf("tiled %v, on screen %v, %d lines", m.tiled(), m.showsSession(), len(m.term.scr.Lines))
	}

	return m
}

// clickSessionImage opens sessionImage and lets go of the button.
func clickSessionImage(m *Model) tea.Cmd {
	at := onSessionImage(m, tea.MouseLeft, 0)
	_, cmd := m.Update(tea.MouseClickMsg(at))
	m.Update(tea.MouseReleaseMsg(at))

	return cmd
}

// onSessionImage is a mouse event of button b on the image.
func onSessionImage(m *Model, b tea.MouseButton, mod tea.KeyMod) tea.Mouse {
	return tea.Mouse{X: m.mainX() + 3, Y: m.mainY() + 1, Button: b, Mod: mod}
}

// fitCommand is what the terminal is told to show img as large as fits the
// box over the screen: 5 columns and 2 rows of the screen stay in sight on
// each side, then come the frame, its blank columns and the row of keys.
func fitCommand(m *Model, img fileImage) string {
	return placeCommand(fileImage{id: img.id, cols: m.w - 14, rows: m.h - 7})
}

// wrote reports the terminal being written just command by cmd.
func wrote(cmd tea.Cmd, command string) bool {
	return slices.Contains(runAll(cmd), tea.Msg(tea.RawMsg{Msg: command}))
}

// TestSessionImageBox: a click on an image an agent shows opens it in a box
// over the whole screen, a click anywhere closes that; the split under it
// stays, and the agent gets neither click, though it takes the mouse.
func TestSessionImageBox(t *testing.T) {
	m := sessionImageModel(t, "claude")
	was := m.boxOf(m.cur)

	if cmd := clickSessionImage(m); !wrote(cmd, fitCommand(m, sessionImage)) {
		t.Fatalf("the terminal is not told %q", fitCommand(m, sessionImage))
	}

	m.Update(tea.MouseWheelMsg{X: 40, Y: 20, Button: tea.MouseWheelUp}) // a terminal that does not zoom
	press(m, "+", "right")

	out := checkWidths(t, m)
	if strings.Contains(out, "zoom") || !strings.Contains(out, "│ esc close ") {
		t.Fatalf("the box names other keys than esc:\n%s", out)
	}

	if n := strings.Count(out, string(kitty.Placeholder)); n < (m.w-14)*(m.h-7) || !m.tiled() || m.boxOf(m.cur) != was {
		t.Fatalf("%d placeholder cells, the group at %+v, want %+v:\n%s", n, m.boxOf(m.cur), was, out)
	}

	if edge := strings.Split(out, "\n")[2]; !strings.Contains(edge, "╭─ 400 × 300 ─") || !strings.Contains(edge, "─ 220% ─╮") {
		t.Errorf("the box's top edge says %q", edge)
	}

	// tmux drops a frame of over 8 bytes a cell, and the command after it.
	if row := strings.Split(out, "\n")[9]; len(row) > 5*m.w {
		t.Errorf("a row of the image is %d bytes for %d cells", len(row), m.w)
	}

	if m.View().Cursor != nil {
		t.Error("the session's cursor shows over the image")
	}

	if _, cmd := m.Update(tea.WindowSizeMsg{Width: 170, Height: 44}); !wrote(cmd, fitCommand(m, sessionImage)) {
		t.Errorf("in a larger window the terminal is not told %q", fitCommand(m, sessionImage))
	}

	m.Update(tea.MouseClickMsg{X: 1, Y: 1, Button: tea.MouseLeft}) // beside the box
	_, cmd := m.Update(tea.MouseReleaseMsg{X: 1, Y: 1, Button: tea.MouseLeft})

	if !wrote(cmd, fmt.Sprintf("\x1b_Ga=d,d=i,q=2,i=%d,p=2\x1b\\", sessionImage.id)+placeCommand(sessionImage)) {
		t.Fatal("the terminal is not told the size the session gives the image")
	}

	if n := strings.Count(checkWidths(t, m), string(kitty.Placeholder)); m.modal != nil || n != 8 {
		t.Fatalf("the box is open %v over %d placeholder cells, want the session's 8", m.modal != nil, n)
	}

	if len(m.inputs) > 0 {
		t.Fatalf("the agent gets %+v", *(<-m.inputs).Mouse)
	}
}

// TestSessionImageScrolledBack: an image in the scrollback of an agent that
// leaves the mouse to the terminal opens as one on its live screen.
func TestSessionImageScrolledBack(t *testing.T) {
	m := sessionImageModel(t, "claude")
	m.term.scr.Mouse, m.term.scr.Scrollback, m.term.scroll = false, 9, 5

	clickSessionImage(m)

	if b := m.imageBox(); b == nil || b.img != sessionImage || m.term.selecting {
		t.Fatalf("%+v is open, selecting %v", b, m.term.selecting)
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

			if m.modal != nil || len(m.inputs) != 1 {
				t.Fatalf("a box is open %v, the app gets %d clicks", m.modal != nil, len(m.inputs))
			}
		})
	}
}

// TestSessionImageKeys: esc closes the box. No key and no paste goes on to
// the session, whose question the box may hide.
func TestSessionImageKeys(t *testing.T) {
	m := sessionImageModel(t, "claude")
	clickSessionImage(m)

	for _, msg := range []tea.Msg{keyMsg("1"), keyMsg("enter"), keyMsg("space"), tea.PasteMsg{Content: "x"}} {
		m.Update(msg)
	}

	if m.imageBox() == nil {
		t.Fatal("the box closed")
	}

	press(m, "esc")

	if m.modal != nil || len(m.inputs) > 0 {
		t.Fatalf("the box is open %v, the session gets %d inputs", m.modal != nil, len(m.inputs))
	}
}

// TestSessionImageDeleted: the box closes once its agent deleted the image,
// and draws the frame without it.
func TestSessionImageDeleted(t *testing.T) {
	m := sessionImageModel(t, "claude")
	clickSessionImage(m)
	checkWidths(t, m)

	m.Update(screenMsg{id: "s1", scr: proto.Screen{Graphics: fmt.Sprintf("\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", sessionImage.id)}, seq: -1})

	if out := checkWidths(t, m); m.modal != nil || m.kitty.boxed != (boxImage{}) || strings.Contains(out, "esc close") {
		t.Fatalf("the box is open %v, the terminal has %+v:\n%s", m.modal != nil, m.kitty.boxed, out)
	}
}

// TestSessionImageSentAgain: an image its agent draws again while it is in
// the box stays so, and then goes back to the size it was last given.
func TestSessionImageSentAgain(t *testing.T) {
	m := sessionImageModel(t, "claude")
	clickSessionImage(m)

	resized := fileImage{id: sessionImage.id, cols: 6, rows: 3}
	msg := screenMsg{id: "s1", scr: proto.Screen{Graphics: placeCommand(resized)}}
	raw, _ := m.kitty.draw(&msg)().(tea.RawMsg)

	if want := placeCommand(resized) + fitCommand(m, sessionImage); raw.Msg != want {
		t.Fatalf("the terminal is written %q, want %q", raw.Msg, want)
	}

	_, cmd := m.Update(keyMsg("esc"))
	if !wrote(cmd, fmt.Sprintf("\x1b_Ga=d,d=i,q=2,i=%d,p=2\x1b\\", sessionImage.id)+placeCommand(resized)) {
		t.Fatalf("the terminal is not told %q", placeCommand(resized))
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

	click(m, at.X, at.Y, tea.MouseLeft)
	over("zoom-out", at.X+3)
}

// FuzzSentPixels holds the size read from the start of a PNG to image/png.
func FuzzSentPixels(f *testing.F) {
	for _, img := range []image.Image{image.NewRGBA(image.Rect(0, 0, 400, 300)), image.NewPaletted(image.Rect(0, 0, 3, 5000), gifColors)} {
		data, err := encodePNG(img)
		if err != nil {
			f.Fatal(err)
		}

		f.Add(data)
		f.Add(data[:20])
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		got := sentPixels(kitty.Options{Format: kitty.PNG}, base64.StdEncoding.EncodeToString(data))

		if want, err := png.DecodeConfig(bytes.NewReader(data)); err == nil && got != image.Pt(want.Width, want.Height) {
			t.Fatalf("a PNG of %d×%d reads as %v", want.Width, want.Height, got)
		}
	})
}
