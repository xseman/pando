package ui

import (
	"fmt"
	"image"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
)

// An image an agent shows in its session, as a click maximizes it: the
// session's image has the whole editor area as an image file does (bigImage),
// while the session under it keeps its size and its screen.

// noteSizes keeps the cells a session's commands give each image (kittyOut.own)
// and is the command that has the maximized one stay as large as it is when
// they name its size, "" when they do not.
func (k *kittyOut) noteSizes(commands string) string {
	if k.own == nil {
		k.own = map[int]image.Point{}
	}

	again := ""

	for command := range strings.SplitSeq(commands, "\x1b_G") {
		control, _, _ := strings.Cut(command, ";")
		if !strings.Contains(control, "i=") { // the rest of an image's chunks
			continue
		}

		var options kitty.Options

		_ = options.UnmarshalText([]byte(strings.TrimSuffix(control, "\x1b\\"))) // it never fails

		switch options.Action {
		case kitty.Delete:
			delete(k.own, options.ID)

		case kitty.TransmitAndPut, kitty.Put:
			k.own[options.ID] = image.Pt(options.Columns, options.Rows)

			if options.ID == k.big.id {
				again = placeCommand(k.big)
			}
		}
	}

	return again
}

// placeCommand is the command that fits img, which the terminal has, to its
// cells: placement 1 replaces the one it was sent with.
func placeCommand(img fileImage) string {
	return fmt.Sprintf("\x1b_Ga=p,U=1,q=2,i=%d,p=1,c=%d,r=%d\x1b\\", img.id, img.cols, img.rows)
}

// bigSession is the maximized image of the session in front in the cells it
// fills, zero for none: every cell of the editor area, to which the terminal
// scales it at its aspect.
func (m *Model) bigSession() fileImage {
	if m.bigImage.img == 0 {
		return fileImage{}
	}

	return fileImage{id: m.bigImage.img, cols: min(m.pvW(), placeholderCells), rows: min(max(m.mainH(), 1), placeholderCells)}
}

// placeSession is the commands that fit the maximized image of a session to
// the editor area as it is now, and give one maximized no more the size its
// session shows it at; "" when both are so.
func (m *Model) placeSession() string {
	was, now := m.kitty.big, m.bigSession()
	if was == now {
		return ""
	}

	m.kitty.big = now
	commands := ""

	if own, ok := m.kitty.own[was.id]; ok && was.id != now.id {
		commands = placeCommand(fileImage{id: was.id, cols: own.X, rows: own.Y})
	}

	if now.id != 0 {
		commands += placeCommand(now)
	}

	return commands
}

// bigInFront reports the maximized image still what its group shows: the
// file's tab, or the session with the image in it.
func (m *Model) bigInFront() bool {
	if m.bigImage.img == 0 {
		return m.showsPreview() && m.pv.maximized(m)
	}

	_, held := m.kitty.own[m.bigImage.img]

	return held && m.showsSession() && m.session(m.sess) != nil && m.bigImage == imageSpot{m.cur, m.sess, m.bigImage.img}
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
	if _, ok := m.kitty.own[id]; !ok {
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

// clickImage maximizes the image at body cell (x, y) on a plain left click,
// ahead of the app, which may take the mouse; false for any other event.
func (m *Model) clickImage(msg tea.MouseMsg, x, y int) bool {
	mo := msg.Mouse()
	if _, click := msg.(tea.MouseClickMsg); !click || mo.Button != tea.MouseLeft || mo.Mod != 0 {
		return false
	}

	id := m.imageAt(x, y)
	if id == 0 {
		return false
	}

	m.bigImage = imageSpot{m.cur, m.sess, id}
	m.term.followed = true // the release is not the app's either, nor that of the click that takes the image back

	return true
}

// bigMouse is the mouse over a session's maximized image: a left click takes
// it back, the session under it gets nothing.
func (m *Model) bigMouse(msg tea.MouseMsg) tea.Cmd {
	if _, click := msg.(tea.MouseClickMsg); !click || msg.Mouse().Button != tea.MouseLeft {
		return nil
	}

	return m.closeImage()
}

// closeImage takes a session's maximized image back, if one is up: the groups
// under it show again, their sessions at their size.
func (m *Model) closeImage() tea.Cmd {
	if m.bigImage.img == 0 {
		return nil
	}

	m.bigImage = imageSpot{}

	return m.fetchScreen()
}

// overSessionImage reports the pointer on an image a click maximizes or takes
// back, in whichever group is under it.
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
		over = m.overText(m.mouseX, m.mouseY).pane != nil && (m.bigImage.img != 0 || m.imageAt(m.mouseX-in.x, m.mouseY-in.y) != 0)
	})

	return over
}
