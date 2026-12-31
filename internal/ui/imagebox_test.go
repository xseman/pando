package ui

import (
	"image"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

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
// space pauses it there too.
func TestPlayInBox(t *testing.T) {
	r := newScreenRig(t, testModelSized(t, 100, 30), "a.gif", gifFile(t), true)
	m := r.m

	click(m, m.mainX()+2, m.mainY()+m.pv.imageTop(), tea.MouseLeft)

	if out := checkWidths(t, m); !strings.Contains(out, "space pause   esc close") {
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
