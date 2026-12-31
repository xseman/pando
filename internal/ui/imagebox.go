package ui

import (
	"cmp"
	"fmt"
	"image"
	"math"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// A click opens an image in a box over the whole screen: one an agent shows in
// its session, or an image file's in its tab. There it is a second placement,
// relative to one cell in the corner of its room, that of an image nobody sees
// (zoomAnchor): the terminal cuts out the part on screen and scales it, so an
// agent's image zooms too, whose pixels only the terminal has. One that cannot
// place it so draws it as its session or its tab does, through placeholder
// cells, which only show all of an image.
//
// ponytail: a moving image does not zoom, as each picture of it takes the
// second placement away; place it with each picture if that is missed.

const (
	// zoomAnchor is the id of the image the one in the box is placed by: that
	// of no image file, whose low byte starts at 16.
	zoomAnchor = fileImageHigh<<24 | 15
	// zoomStep is what + and a notch of the wheel scale an image by.
	zoomStep = 1.25
)

// imageBox is the box with an image, as a modal's form.
type imageBox struct {
	img    fileImage  // as its session or its file's tab has it
	file   string     // the id of the preview that has the file, "" for an agent's image
	name   string     // the file's name, "" for an agent's image, which comes without one
	scale  float64    // the screen's pixels for one of the image's, 0 for as large as fits
	cx, cy float64    // the image's pixel in the middle of the room
	held   *tea.Mouse // where the left button went down or moved the image to, nil while it is up
	moved  bool       // it was a drag, so letting go does not close the box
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

// scaled is the scale the image shows at.
func (b *imageBox) scaled(m *Model) float64 { return cmp.Or(b.scale, b.fit(m)) }

// seen is how much of the image is on screen, in its pixels.
func (b *imageBox) seen(m *Model) (w, h float64) {
	r, cell, scale := b.room(m), m.kitty.cell, b.scaled(m)

	w = min(float64(r.w*cell[0])/scale, float64(b.img.pixels.X))
	h = min(float64(r.h*cell[1])/scale, float64(b.img.pixels.Y))

	return w, h
}

// zooms reports an image that shows closer: one that does not move, in a
// terminal that places an image relative to another.
func (b *imageBox) zooms(m *Model) bool {
	return m.kitty.zooms && b.img.play == nil && m.kitty.cell[0] > 0 && m.kitty.cell[1] > 0
}

// center puts the image's pixel x, y in the middle of the room, or as near it
// as the image's edges stay at the room's.
func (b *imageBox) center(m *Model, x, y float64) {
	w, h := b.seen(m)

	b.cx = min(max(x, w/2), float64(b.img.pixels.X)-w/2)
	b.cy = min(max(y, h/2), float64(b.img.pixels.Y)-h/2)
}

// move brings the part of the image that many cells on into the room.
func (b *imageBox) move(m *Model, cols, rows int) {
	scale := b.scaled(m)

	b.center(m, b.cx+float64(cols*m.kitty.cell[0])/scale, b.cy+float64(rows*m.kitty.cell[1])/scale)
}

// zoom scales the image around the middle of the room: down to as large as
// fits, up to eight times its size, a small one further.
func (b *imageBox) zoom(m *Model, by float64) {
	fit := b.fit(m)
	b.scale = min(b.scaled(m)*by, max(8, 4*fit))

	if b.scale < 1.01*fit { // the steps back down end a hair off it
		b.scale = 0
	}

	b.center(m, b.cx, b.cy)
}

// zoomAt is zoom around the pointer: the pixel under it stays there.
func (b *imageBox) zoomAt(m *Model, by float64, mo tea.Mouse) {
	x, y := b.under(m, mo)
	b.zoom(m, by)
	nowX, nowY := b.under(m, mo)

	b.center(m, b.cx+x-nowX, b.cy+y-nowY)
}

// under is the image's pixel under the pointer.
func (b *imageBox) under(m *Model, mo tea.Mouse) (x, y float64) {
	r, cell, scale := b.room(m), m.kitty.cell, b.scaled(m)
	cols := float64(mo.X-r.x) + 0.5 - float64(r.w)/2 // from the middle of the room
	rows := float64(mo.Y-r.y) + 0.5 - float64(r.h)/2

	return b.cx + cols*float64(cell[0])/scale, b.cy + rows*float64(cell[1])/scale
}

// boxImage is how the terminal has the image of the box over the screen.
type boxImage struct {
	id   int             // zero for no box
	at   box             // the cells it takes, from the corner of the room
	part image.Rectangle // the pixels it shows there, none for all of them through placeholders
}

// shown is how the terminal is to have the image of b, which may be nil.
func (b *imageBox) shown(m *Model) boxImage {
	if b == nil {
		return boxImage{}
	}

	r, cell, scale := b.room(m), m.kitty.cell, b.scaled(m)
	if !b.zooms(m) { // every cell: the terminal scales it to them at its aspect
		return boxImage{id: b.img.id, at: box{w: r.w, h: r.h}}
	}

	round := func(f float64) int { return int(math.Round(f)) }
	w, h := b.seen(m)
	corner := image.Pt(round(b.cx-w/2), round(b.cy-h/2))
	part := image.Rectangle{Min: corner, Max: corner.Add(image.Pt(round(w), round(h)))}

	cols := min(max(round(w*scale/float64(cell[0])), 1), r.w)
	rows := min(max(round(h*scale/float64(cell[1])), 1), r.h)

	return boxImage{b.img.id, box{(r.w - cols) / 2, (r.h - rows) / 2, cols, rows}, part.Intersect(image.Rectangle{Max: b.img.pixels})}
}

// command has the terminal show the image so.
func (i boxImage) command() string {
	if i.part.Empty() {
		return placeCommand(fileImage{id: i.id, cols: i.at.w, rows: i.at.h})
	}

	return fmt.Sprintf("\x1b_Ga=p,q=2,i=%d,p=2,P=%d,Q=1,x=%d,y=%d,w=%d,h=%d,c=%d,r=%d,H=%d,V=%d,z=1\x1b\\",
		i.id, zoomAnchor, i.part.Min.X, i.part.Min.Y, i.part.Dx(), i.part.Dy(), i.at.w, i.at.h, i.at.x, i.at.y)
}

// placeBox is the commands that have the terminal show the image of the box
// over the screen as it is now, and one whose box closed as its session does;
// "" when it has them so.
func (m *Model) placeBox() string {
	was, now := m.kitty.boxed, m.imageBox().shown(m)
	if was == now {
		return ""
	}

	m.kitty.boxed = now
	commands := ""

	if was.id != 0 && was.id != now.id { // its second placement goes, or it would show again by the next image's anchor
		commands = fmt.Sprintf("\x1b_Ga=d,d=i,q=2,i=%d,p=2\x1b\\", was.id)

		if own, ok := m.kitty.own[was.id]; ok { // an image file's cells are up to its tab: placeImage
			commands += placeCommand(own)
		}
	}

	if was.part.Empty() && !now.part.Empty() {
		commands += pixelCommand(zoomAnchor) + placeCommand(fileImage{id: zoomAnchor, cols: 1, rows: 1})
	}

	if now.id != 0 {
		commands += now.command()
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

	if !b.zooms(m) {
		b.scale = 0
		return
	}

	b.zoom(m, 1) // as far as the window and the image have room for by now
}

func (b *imageBox) lines(m *Model, w, _ int) []string {
	title := fmt.Sprintf("%d × %d", b.img.pixels.X, b.img.pixels.Y)
	right := fmt.Sprintf("%.0f%%", 100*b.scaled(m))

	if b.name != "" {
		title, right = b.name, title+"   "+right
	}

	edge := frameOf()
	side := edge.st.Render(frameSide)
	out := []string{edge.titled(m, w, title, sg(" "+right+" ", dim))}

	r := b.room(m)

	picture := fileImage{id: b.img.id, cols: r.w, rows: r.h}.cellRuns(r.w, r.h)
	if b.zooms(m) {
		picture = append(fileImage{id: zoomAnchor, cols: 1, rows: 1}.cells(1, 1), make([]string, r.h-1)...)
	}

	for _, line := range picture {
		out = append(out, side+m.fit(" "+line, w-2, "")+side)
	}

	return append(out, side+hintRow(b.hints(m), w-2)+side, edge.bottom(w))
}

// hints are the keys that do something now.
func (b *imageBox) hints(m *Model) string {
	switch {
	case b.zooms(m):
		return "+ - zoom  ←↑↓→ move  0 fit  esc close"
	case b.img.play != nil:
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
	case !b.zooms(m):
	case s == "+" || s == "=":
		b.zoom(m, zoomStep)
	case s == "-":
		b.zoom(m, 1/zoomStep)
	case s == "0":
		b.scale = 0
	case s == "left":
		b.move(m, -8, 0)
	case s == "right":
		b.move(m, 8, 0)
	case s == "up":
		b.move(m, 0, -4)
	case s == "down":
		b.move(m, 0, 4)
	}

	return nil
}

// mouse is the pointer anywhere on the screen: the wheel zooms, a drag moves
// the image, a click closes the box. A click counts once the button is up, so
// that what is under the box gets no release.
func (b *imageBox) mouse(m *Model, msg tea.MouseMsg) {
	mo := msg.Mouse()

	switch msg.(type) {
	case tea.MouseWheelMsg:
		switch {
		case !b.zooms(m):
		case mo.Button == tea.MouseWheelUp:
			b.zoomAt(m, zoomStep, mo)
		case mo.Button == tea.MouseWheelDown:
			b.zoomAt(m, 1/zoomStep, mo)
		}

	case tea.MouseClickMsg:
		if mo.Button == tea.MouseLeft {
			b.held, b.moved = &mo, false
		}

	case tea.MouseMotionMsg:
		switch {
		case mo.Button != tea.MouseLeft: // let go where nobody told, as over another pane of tmux
			b.held = nil
		case b.held != nil:
			b.move(m, b.held.X-mo.X, b.held.Y-mo.Y)
			b.held, b.moved = &mo, true
		}

	case tea.MouseReleaseMsg:
		if b.held != nil && !b.moved { // not the release of the click that opened the box
			m.modal = nil
		}

		b.held = nil
	}
}

// shape is the pointer's over the box: what the button does.
func (b *imageBox) shape() string {
	switch {
	case b.scale == 0:
		return "zoom-out"
	case b.held != nil:
		return "grabbing"
	}

	return "grab"
}

func (b *imageBox) click(*Model, int, int) tea.Cmd { return nil } // see mouse

func (b *imageBox) paste(tea.PasteMsg) tea.Cmd { return nil }
