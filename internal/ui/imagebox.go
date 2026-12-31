package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// A click opens an image in a box over the whole screen: one an agent shows in
// its session, or an image file's in its tab. The terminal has it already, so
// the box only gives it more cells, and its session or its tab takes them back.

// imageBox is the box with an image, as a modal's form.
type imageBox struct {
	img  fileImage // as its session or its file's tab has it
	file string    // the id of the preview that has the file, "" for an agent's image
	name string    // the file's name, "" for an agent's image, which comes without one
	held bool      // the left button went down since the box opened
}

// imageBox is the box over the screen when it has an image, nil when not.
func (m *Model) imageBox() *imageBox {
	if m.modal == nil {
		return nil
	}

	b, _ := m.modal.form.(*imageBox)

	return b
}

// size leaves 5 columns and 2 rows of the screen in sight on each side, fewer
// on a small one. A placeholder names no more cells than the largest box has.
func (b *imageBox) size(m *Model) (w, h int) {
	return min(max(m.w-10, 40), placeholderCells+4), min(max(m.h-4, 12), placeholderCells+3)
}

// room is the cells of the screen the image has: the box less its frame, a
// blank column inside each side and the row of keys.
func (b *imageBox) room(m *Model) box {
	x, y, w, h, _ := m.modal.rect(m)

	return box{x + 2, y + 1, max(w-4, 1), max(h-3, 1)}
}

// fit is the scale at which all of the image just fits the room.
func (b *imageBox) fit(m *Model) float64 {
	r, cell := b.room(m), m.kitty.cell

	return min(float64(r.w*cell[0])/float64(b.img.pixels.X), float64(r.h*cell[1])/float64(b.img.pixels.Y))
}

// shown is the image of b, which may be nil, in its cells there: every one of
// the room, the terminal scales it to them at its aspect.
func (b *imageBox) shown(m *Model) fileImage {
	if b == nil {
		return fileImage{}
	}

	r := b.room(m)

	return fileImage{id: b.img.id, cols: r.w, rows: r.h}
}

// placeBox is the commands that give the image of the box over the screen its
// cells there, and one whose box closed those of its session; "" when they have
// them.
func (m *Model) placeBox() string {
	was, now := m.kitty.boxed, m.imageBox().shown(m)
	if was == now {
		return ""
	}

	m.kitty.boxed = now
	commands := ""

	if own, ok := m.kitty.own[was.id]; ok && was.id != now.id { // an image file's cells are up to its tab: placeImage
		commands = placeCommand(own)
	}

	if now.id != 0 {
		commands += placeCommand(now)
	}

	return commands
}

// latest is the image as its session or its file's tab has it by now, sent
// again or read anew: the zero one once its agent deleted it. A file being
// read, or whose tab closed, stays as it was.
func (b *imageBox) latest(m *Model) fileImage {
	if b.file == "" {
		return m.kitty.own[b.img.id]
	}

	img := b.img

	m.eachGroup(func() {
		if m.pv.id() == b.file && m.pv.img.cols > 0 {
			img = m.pv.img
		}
	})

	return img
}

// followImage keeps the box over the screen on its image as that is by now,
// and closes it without one.
func (m *Model) followImage() {
	b := m.imageBox()
	if b == nil {
		return
	}

	img := b.latest(m)
	if img.pixels.X == 0 {
		m.modal, m.did = nil, everything
		return
	}

	if img != b.img {
		b.img, m.did = img, everything
	}
}

func (b *imageBox) lines(m *Model, w, _ int) []string {
	title := fmt.Sprintf("%d × %d", b.img.pixels.X, b.img.pixels.Y)
	right := fmt.Sprintf("%.0f%%", 100*b.fit(m))

	if b.name != "" {
		title, right = b.name, title+"   "+right
	}

	edge := frameOf()
	side := edge.st.Render(frameSide)
	out := []string{edge.titled(m, w, title, sg(" "+right+" ", dim))}

	r := b.room(m)

	for _, line := range b.shown(m).cellRuns(r.w, r.h) {
		out = append(out, side+m.fit(" "+line, w-2, "")+side)
	}

	return append(out, side+hintRow(b.hints(), w-2)+side, edge.bottom(w))
}

// hints are the keys that do something now.
func (b *imageBox) hints() string {
	if b.img.play != nil {
		return strings.TrimSpace(b.img.play.hint()) + "  esc close"
	}

	return "esc close"
}

func (b *imageBox) key(m *Model, k tea.KeyPressMsg) tea.Cmd {
	s := k.String()

	switch {
	case s == "esc" || s == "ctrl+c" || s == "q":
		m.modal = nil
	case s == "space" && b.img.play != nil:
		b.img.play.paused = !b.img.play.paused
	}

	return nil
}

// mouse is the pointer anywhere on the screen: a click closes the box. It
// counts once the button is up, so that what is under the box gets no release.
func (b *imageBox) mouse(m *Model, msg tea.MouseMsg) {
	switch msg.(type) {
	case tea.MouseClickMsg:
		b.held = msg.Mouse().Button == tea.MouseLeft

	case tea.MouseReleaseMsg:
		if b.held { // not the release of the click that opened the box
			m.modal = nil
		}
	}
}

func (b *imageBox) click(*Model, int, int) tea.Cmd { return nil } // see mouse

func (b *imageBox) paste(tea.PasteMsg) tea.Cmd { return nil }
