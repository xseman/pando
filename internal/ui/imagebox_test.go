package ui

import (
	"fmt"
	"image"
	"math"
	"math/rand/v2"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi/kitty"
)

// zoomModel is sessionImageModel in a terminal that zooms.
func zoomModel(t *testing.T) *Model {
	t.Helper()

	m := sessionImageModel(t, "claude")
	m.kitty.zooms = true

	return m
}

// zoomCommand is what the terminal is told to show part of sessionImage in the
// cells at of the box's room.
func zoomCommand(part image.Rectangle, at box) string {
	return fmt.Sprintf("\x1b_Ga=p,q=2,i=%d,p=2,P=%d,Q=1,x=%d,y=%d,w=%d,h=%d,c=%d,r=%d,H=%d,V=%d,z=1\x1b\\",
		sessionImage.id, zoomAnchor, part.Min.X, part.Min.Y, part.Dx(), part.Dy(), at.w, at.h, at.x, at.y)
}

// TestZoomImage: the wheel zooms where the pointer is and a drag moves the
// image, which the terminal cuts out and places by the one cell of it on
// screen. 0 is all of the image again, and closing the box takes it away.
func TestZoomImage(t *testing.T) {
	m := zoomModel(t)
	corner := tea.Mouse{X: 7, Y: 3, Button: tea.MouseWheelUp} // the first cell of a room of 146 by 33 cells, 1460 by 660 pixels
	anchor := pixelCommand(zoomAnchor) + placeCommand(fileImage{id: zoomAnchor, cols: 1, rows: 1})
	fits := zoomCommand(image.Rect(0, 0, 400, 300), box{29, 0, 88, 33})

	if cmd := clickSessionImage(m); !wrote(cmd, anchor+fits) {
		t.Fatalf("the terminal is not told %q", anchor+fits)
	}

	if out := checkWidths(t, m); !strings.Contains(out, "+ - zoom   ←↑↓→ move   0 fit   esc close") || strings.Count(out, string(kitty.Placeholder)) > 1+4*2 {
		t.Fatalf("the box does not name its keys, or draws the image by more than a cell:\n%s", out)
	}

	drag := func() tea.Cmd {
		m.Update(tea.MouseClickMsg{X: 60, Y: 20, Button: tea.MouseLeft})
		_, cmd := m.Update(tea.MouseMotionMsg{X: 50, Y: 10, Button: tea.MouseLeft})

		return cmd
	}

	drag()
	m.Update(tea.MouseReleaseMsg{X: 50, Y: 10, Button: tea.MouseLeft})
	m.Update(tea.MouseWheelMsg{X: 7, Y: 3, Button: tea.MouseWheelLeft})

	if m.imageBox() == nil || m.imageBox().scale != 0 {
		t.Fatal("a drag of all the image closes the box, or a sideways wheel zooms")
	}

	_, cmd := m.Update(tea.MouseWheelMsg(corner))
	if want := zoomCommand(image.Rect(0, 1, 400, 241), box{18, 0, 110, 33}); !wrote(cmd, want) {
		t.Fatalf("the terminal is written %q, want %q", runAll(cmd), want)
	}

	if out := checkWidths(t, m); !strings.Contains(out, " 275% ") {
		t.Errorf("one step from 220%% the edge says\n%s", strings.Split(out, "\n")[2])
	}

	_, cmd = m.Update(tea.MouseWheelMsg(corner))
	if want := zoomCommand(image.Rect(0, 2, 400, 194), box{4, 0, 138, 33}); !wrote(cmd, want) {
		t.Fatalf("the terminal is written %q, want %q", runAll(cmd), want)
	}

	cmd = drag() // 10 rows are 58 of its pixels
	if want := zoomCommand(image.Rect(0, 60, 400, 252), box{4, 0, 138, 33}); !wrote(cmd, want) || m.shape != "grabbing" {
		t.Fatalf("the terminal is written %q, want %q; the pointer is %q", runAll(cmd), want, m.shape)
	}

	if _, cmd = m.Update(tea.MouseMotionMsg{X: 50, Y: 30}); len(runAll(cmd)) != 1 || m.shape != "grab" { // the pointer's shape alone
		t.Fatalf("with the button up the image moves on: %q, the pointer is %q", runAll(cmd), m.shape)
	}

	if _, cmd = m.Update(keyMsg("0")); !wrote(cmd, fits) {
		t.Fatalf("the terminal is written %q, want %q", runAll(cmd), fits)
	}

	press(m, "+", "esc")

	if m.modal != nil || m.kitty.boxed != (boxImage{}) {
		t.Fatalf("esc leaves %+v", m.kitty.boxed)
	}
}

// TestZoomKeepsImage: whatever the wheel, a drag, a key and the window do,
// what shows is a part of the image at its aspect inside the room, and as
// large as fits at least.
func TestZoomKeepsImage(t *testing.T) {
	m := zoomModel(t)
	clickSessionImage(m)

	r := rand.New(rand.NewPCG(1, 2))
	keys := []string{"+", "-", "0", "left", "right", "up", "down"}
	zoomed := 0

	for i := range 2000 {
		mo := tea.Mouse{X: r.IntN(m.w), Y: r.IntN(m.h), Button: tea.MouseWheelUp}

		switch r.IntN(8) {
		case 0:
			mo.Button = tea.MouseWheelDown
			m.Update(tea.MouseWheelMsg(mo))

		case 1:
			m.Update(tea.WindowSizeMsg{Width: 30 + r.IntN(200), Height: 8 + r.IntN(60)})
		case 2, 3:
			m.Update(tea.MouseWheelMsg(mo))
		case 4:
			mo.Button = tea.MouseLeft
			m.Update(tea.MouseClickMsg(mo))

			mo.X, mo.Y = r.IntN(m.w), r.IntN(m.h)
			m.Update(tea.MouseMotionMsg(mo))

			m.imageBox().held = nil // let go, but for the click that closes the box

		default:
			press(m, keys[r.IntN(len(keys))])
		}

		b, at, part := m.imageBox(), m.kitty.boxed.at, m.kitty.boxed.part
		room, whole := b.room(m), image.Rectangle{Max: sessionImage.pixels}

		if at.x < 0 || at.y < 0 || at.w < 1 || at.h < 1 || at.x+at.w > room.w || at.y+at.h > room.h || part.Empty() || !part.In(whole) {
			t.Fatalf("step %d: %v of the image in %+v of a room of %d by %d", i, part, at, room.w, room.h)
		}

		if b.scale == 0 && part != whole || b.scale > 0 && b.scale < b.fit(m) {
			t.Fatalf("step %d: %v at %v, which fits at %v", i, part, b.scale, b.fit(m))
		}

		// A cell is 10 by 20 pixels: neither side is off by one of them, or of the image's.
		scale := b.scaled(m)
		if w, h := float64(part.Dx())*scale, float64(part.Dy())*scale; math.Abs(w-float64(10*at.w)) > 10+scale || math.Abs(h-float64(20*at.h)) > 20+scale {
			t.Fatalf("step %d: %v by %v pixels in %+v", i, w, h, at)
		}

		zoomed += b2i(b.scale > 0)
	}

	if zoomed < 500 {
		t.Fatalf("only %d steps were zoomed", zoomed)
	}
}

// TestZoomProbe: a terminal zooms when it misses the parent the probe names;
// tmux may type its answer.
func TestZoomProbe(t *testing.T) {
	t.Setenv("TMUX", "")
	t.Setenv("TMPDIR", t.TempDir()) // the file query's file, which no terminal reads here

	m := testModel(t)
	_, cmd := m.Update(uv.KittyGraphicsEvent{Options: kitty.Options{ID: kittyProbe}, Payload: []byte("OK")})

	if asked := fmt.Sprint(runAll(cmd)); !strings.Contains(asked, pixelCommand(kittyZoomProbe)+fmt.Sprintf("\x1b_Ga=p,i=%d,P=", kittyZoomProbe)) {
		t.Fatalf("the terminal is asked %q", asked)
	}

	answer := func(payload string) {
		m.Update(uv.KittyGraphicsEvent{Options: kitty.Options{ID: kittyZoomProbe}, Payload: []byte(payload)})
	}

	answer("OK")

	if m.kitty.zooms {
		t.Error("a terminal that shows the probe zooms")
	}

	answer("ENOPARENT: parent image not found")

	if !m.kitty.zooms {
		t.Error("a terminal that misses the parent does not zoom")
	}

	answer("OK")
	m.Update(tea.KeyPressMsg{Code: '_', Mod: tea.ModAlt})

	for _, r := range fmt.Sprintf("Gi=%d;ENOPARENT: parent image not found", kittyZoomProbe) {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}

	m.Update(tea.KeyPressMsg{Code: '\\', Mod: tea.ModAlt})

	if !m.kitty.zooms {
		t.Error("the answer tmux typed out is lost")
	}
}

// TestFileImageBox: a click on an image file opens it in the box under its
// name; it goes back to its tab's size after, and a file read anew meanwhile
// shows in the box.
func TestFileImageBox(t *testing.T) {
	m := testModelSized(t, 100, 30)
	picture := func(w, h int) string {
		data, err := encodePNG(image.NewRGBA(image.Rect(0, 0, w, h)))
		if err != nil {
			t.Fatal(err)
		}

		return string(data)
	}

	r := newScreenRig(t, m, "pic.png", picture(60, 40), false)
	x, y := m.mainX()+2, m.mainY()+m.pv.imageTop()
	tab := m.pv.img

	click(m, x-1, y, tea.MouseLeft)

	if m.modal != nil || tab.cols != 6 || tab.rows != 2 {
		t.Fatalf("a click beside an image of %+v opens a box %v", tab, m.modal != nil)
	}

	m.Update(tea.MouseMotionMsg{X: x, Y: y})

	if m.shape != "zoom-in" {
		t.Errorf("over the image the pointer is %q", m.shape)
	}

	if _, cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}); !wrote(cmd, fitCommand(m, tab)) {
		t.Fatalf("the terminal is written %q, want %q", runAll(cmd), fitCommand(m, tab))
	}

	m.Update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})

	if edge := strings.Split(checkWidths(t, m), "\n")[2]; !strings.Contains(edge, "╭─ pic.png ─") || !strings.Contains(edge, "─ 60 × 40   1150% ─╮") {
		t.Errorf("the box's top edge says %q", edge)
	}

	m.Update(uv.CellSizeEvent{}) // a terminal that does not know its cell's size
	checkWidths(t, m)
	m.Update(uv.CellSizeEvent{Width: 10, Height: 20})

	mustWrite(t, filepath.Join(m.ws, "pic.png"), picture(80, 90))
	r.run(t, m.pv.load(m))

	if b := m.imageBox(); b == nil || b.img.pixels != image.Pt(80, 90) || b.img.id == tab.id || m.kitty.boxed.id != b.img.id {
		t.Fatalf("the box shows %+v, the terminal %+v", b, m.kitty.boxed)
	}

	press(m, "esc")

	if m.modal != nil || m.pv.img.cols != 8 || m.pv.img.rows != 5 {
		t.Fatalf("back in its tab the image has %+v", m.pv.img)
	}
}

// TestPlayInBox: a GIF goes on in the box, each picture as large as fits, and
// space pauses it there too; it does not zoom.
func TestPlayInBox(t *testing.T) {
	r := newScreenRig(t, testModelSized(t, 100, 30), "a.gif", gifFile(t), true)
	m := r.m
	m.kitty.zooms = true

	click(m, m.mainX()+2, m.mainY()+m.pv.imageTop(), tea.MouseLeft)

	if out := checkWidths(t, m); !strings.Contains(out, "space pause   esc close") || strings.Contains(out, "zoom") {
		t.Fatalf("the box of a GIF:\n%s", out)
	}

	r.play(t, 2)

	if m.pv.img.cols != m.w-14 || m.pv.img.rows != m.h-7 || len(r.drawn) == 0 {
		t.Fatalf("%d pictures are drawn in %+v", len(r.drawn), m.pv.img)
	}

	press(m, "space")

	if !m.pv.img.play.paused || !strings.Contains(checkWidths(t, m), "space play") {
		t.Fatal("space does not pause it")
	}
}
