package ui

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"image"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
)

// noteSizes keeps the images a session's commands show, in pixels and in cells
// (kittyOut.own), and is the command that has the one in the box over the
// screen stay as it is there when they show it again, "" when they do not.
func (k *kittyOut) noteSizes(commands string) string {
	if k.own == nil {
		k.own = map[int]fileImage{}
	}

	again := ""

	for command := range strings.SplitSeq(commands, "\x1b_G") {
		control, payload, _ := strings.Cut(command, ";")
		if !strings.Contains(control, "i=") { // the rest of an image's chunks
			continue
		}

		var options kitty.Options

		_ = options.UnmarshalText([]byte(strings.TrimSuffix(control, "\x1b\\"))) // it never fails

		switch options.Action {
		case kitty.Delete:
			delete(k.own, options.ID)

		case kitty.TransmitAndPut, kitty.Put:
			img := k.own[options.ID]
			img.id, img.cols, img.rows = options.ID, options.Columns, options.Rows

			if options.Action == kitty.TransmitAndPut {
				img.pixels = sentPixels(options, payload)
			}

			k.own[options.ID] = img

			if options.ID == k.boxed.id {
				again = placeCommand(k.boxed)
			}
		}
	}

	return again
}

// sentPixels is the size of the image a command sends: what its options say,
// or a PNG's own header, the first 24 bytes. Zero when it cannot be told. The
// payload is a first chunk, and image/png reads on to a palette past it.
func sentPixels(options kitty.Options, payload string) image.Point {
	if options.Format != kitty.PNG {
		return image.Pt(options.ImageWidth, options.ImageHeight)
	}

	head, _ := base64.StdEncoding.DecodeString(payload[:min(len(payload), 32)]) // cut short, it is no header
	if len(head) < 24 || string(head[12:16]) != "IHDR" {
		return image.Point{}
	}

	return image.Pt(int(binary.BigEndian.Uint32(head[16:])), int(binary.BigEndian.Uint32(head[20:])))
}

// placeCommand is the command that fits img, which the terminal has, to its
// cells: placement 1 replaces the one it was sent with.
func placeCommand(img fileImage) string {
	return fmt.Sprintf("\x1b_Ga=p,U=1,q=2,i=%d,p=1,c=%d,r=%d\x1b\\", img.id, img.cols, img.rows)
}

// imageAt is the image at body cell (x, y) of the session in front, by its id
// in the terminal, 0 for none and in a session that is no agent's:
// terminal-browser draws its whole page as an image, whose clicks are its own.
func (m *Model) imageAt(x, y int) int {
	s, lines := m.session(m.sess), m.term.scr.Lines
	if s == nil || m.term.id != m.sess || !m.harness(s) || y < 0 || y >= len(lines) {
		return 0
	}

	id := placeholderID(lines[y], x)
	if m.kitty.own[id].pixels.X == 0 { // deleted, or of no known size
		return 0
	}

	return id
}

// placeholderID is the id of the image whose placeholder is at cell x of a
// terminal's line, as fileImage.cells writes one, 0 for none.
func placeholderID(line string, x int) int {
	if !strings.ContainsRune(line, kitty.Placeholder) {
		return 0
	}

	row := uv.NewScreenBuffer(x+1, 1)
	uv.NewStyledString(line).Draw(row, row.Bounds())

	cell := row.CellAt(x, 0)
	if cell == nil {
		return 0
	}

	low, indexed := cell.Style.Fg.(ansi.IndexedColor)
	content := []rune(cell.Content)

	if !indexed || len(content) != 4 || content[0] != kitty.Placeholder {
		return 0
	}

	for high := range 256 {
		if kitty.Diacritic(high) == content[3] {
			return high<<24 | int(low)
		}
	}

	return 0
}

// clickImage opens the image at body cell (x, y) in a box on a plain left
// click, ahead of the app, which may take the mouse; false for any other event.
func (m *Model) clickImage(msg tea.MouseMsg, x, y int) bool {
	mo := msg.Mouse()
	if _, click := msg.(tea.MouseClickMsg); !click || mo.Button != tea.MouseLeft || mo.Mod != 0 {
		return false
	}

	id := m.imageAt(x, y)
	if id == 0 {
		return false
	}

	m.modal = &modal{form: &imageBox{img: m.kitty.own[id]}, x: -1}

	return true
}

// overSessionImage reports the pointer on an image a click opens in a box, in
// whichever group is under it.
func (m *Model) overSessionImage() bool {
	p := m.cur
	if m.tiled() {
		p = m.paneAt(m.mouseX, m.mouseY)
	}

	if p == nil {
		return false
	}

	over := false

	m.within(p, func() {
		in := m.inner()
		over = m.overText(m.mouseX, m.mouseY).pane != nil && m.imageAt(m.mouseX-in.x, m.mouseY-in.y) != 0
	})

	return over
}
