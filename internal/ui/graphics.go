package ui

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"

	"github.com/xseman/pando/internal/proto"
)

const (
	// kittyProbe is the id of the query that asks the terminal whether it
	// draws kitty images; its answer names it.
	kittyProbe = 31
	// fileImageHigh is the high byte of the ids an image file the editor
	// shows gets, which a third diacritic names: a session's images (16 to
	// 255) have none, so the two never take each other's id.
	fileImageHigh = 1
	// maxImageBytes caps an image file the editor draws: past it the
	// terminal takes seconds to read the commands.
	maxImageBytes = 32 << 20
	// placeholderCells is the rows and columns a placeholder can name:
	// kitty's table of diacritics has that many.
	placeholderCells = 297
)

// kittyOut is how a session's images reach the terminal the TUI runs in. The
// session's screen has a placeholder cell wherever an image shows, which the
// TUI draws as any cell, so a pane's edge, a scroll and a menu over it cut
// the image as they cut text. The image itself comes with the screen as
// kitty commands, which go to the terminal as they are.
//
// ponytail: images are not deleted when the TUI leaves, the terminal drops
// them as its store fills; a terminal that prints an APC it does not know
// shows the query once, under the first frame.
type kittyOut struct {
	on    bool           // the terminal answered the query: it draws kitty images
	cell  [2]int         // its cell in pixels, once it said
	from  map[string]int // the Screen.GraphicsNext drawn up to, by session
	files int            // the image files sent, whose count picks the next one's id
}

// ask asks the terminal whether it draws kitty images and how many pixels
// its cell has; the answers are a uv.KittyGraphicsEvent and a
// uv.CellSizeEvent. tmux answers for the cell itself.
func (k *kittyOut) ask() tea.Cmd {
	return tea.Raw(passthrough("\x1b_Gi=31,a=q,t=d,f=24,s=1,v=1;AAAA\x1b\\") + "\x1b[16t")
}

// answered takes the terminal's answer to ask, true when it changed what the
// TUI asks of a session.
func (k *kittyOut) answered(msg tea.Msg) bool {
	switch msg := msg.(type) {
	case uv.KittyGraphicsEvent:
		k.on = k.on || (msg.Options.ID == kittyProbe && string(msg.Payload) == "OK")
	case uv.CellSizeEvent:
		k.cell = [2]int{msg.Width, msg.Height}
	}

	return k.on && k.cell[0] > 0 && k.cell[1] > 0
}

// want adds to a screen's params what a terminal that draws images asks for.
func (k *kittyOut) want(p *proto.ScreenParams) {
	if !k.on || k.cell[0] <= 0 || k.cell[1] <= 0 {
		return
	}

	p.Graphics, p.CellWidth, p.CellHeight, p.GraphicsFrom = true, k.cell[0], k.cell[1], k.from[p.ID]
}

// draw writes the images a screen came with to the terminal and takes them
// off the screen, which a terminal pane then keeps.
func (k *kittyOut) draw(msg *screenMsg) tea.Cmd {
	if msg.err != nil || !k.on {
		return nil
	}

	if k.from == nil {
		k.from = map[string]int{}
	}

	k.from[msg.id] = msg.scr.GraphicsNext

	commands := msg.scr.Graphics
	if commands == "" {
		return nil
	}

	msg.scr.Graphics = ""

	return tea.Raw(passthrough(commands))
}

// passthrough wraps kitty commands for the terminal tmux runs in, each in a
// passthrough of its own: tmux drops one longer than its input buffer. It
// needs tmux's allow-passthrough on, and passes the placeholder cells on as
// text.
func passthrough(commands string) string {
	if os.Getenv("TMUX") == "" {
		return commands
	}

	var wrapped strings.Builder

	for command := range strings.SplitAfterSeq(commands, "\x1b\\") {
		if command != "" {
			wrapped.WriteString("\x1bPtmux;" + strings.ReplaceAll(command, "\x1b", "\x1b\x1b") + "\x1b\\")
		}
	}

	return wrapped.String()
}

// fileImage is an image file the editor has the terminal draw: its id there
// and the cells it fills, which the terminal fits the image into.
type fileImage struct{ id, cols, rows int }

// imageMsg brings the commands that give the terminal image file path, and
// the cells it takes.
type imageMsg struct {
	path     string
	img      fileImage
	commands string
}

// image reads image file path into the commands that draw it in at most w
// by h cells, nil when the terminal draws no images. A file that is no
// image, or past maxImageBytes, comes to nothing.
//
// shortcut: the cells are fitted to the editor when the file loads, a resize
// cuts the image or leaves room around it; place it anew (a=p) on a resize
// if that is missed.
func (k *kittyOut) image(path string, w, h int) tea.Cmd {
	if !k.on || k.cell[0] <= 0 || k.cell[1] <= 0 || onHost(path) || w < 1 || h < 1 {
		return nil
	}

	k.files++
	id := fileImageHigh<<24 | (16 + k.files%240)
	cell := k.cell

	return func() tea.Msg {
		if st, err := os.Stat(path); err != nil || st.Size() > maxImageBytes {
			return nil
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}

		config, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return nil
		}

		if format != "png" { // f=100 is the one compressed format kitty reads
			decoded, _, err := image.Decode(bytes.NewReader(data))
			if err != nil {
				return nil
			}

			var encoded bytes.Buffer
			if err := png.Encode(&encoded, decoded); err != nil {
				return nil
			}

			data = encoded.Bytes()
		}

		img := fitImage(config, cell, w, h)
		img.id = id

		return imageMsg{path: path, img: img, commands: kittyTransmit(img, data)}
	}
}

// fitImage is the cells an image of config's size takes in cells of cell
// pixels: as many as its pixels fill, scaled down to w by h.
func fitImage(config image.Config, cell [2]int, w, h int) fileImage {
	cols := (config.Width + cell[0] - 1) / cell[0]
	rows := (config.Height + cell[1] - 1) / cell[1]

	if cols > w {
		cols, rows = w, max(rows*w/cols, 1)
	}

	if rows > h {
		cols, rows = max(cols*h/rows, 1), h
	}

	return fileImage{cols: min(cols, placeholderCells), rows: min(rows, placeholderCells)}
}

// kittyTransmit is the commands that send PNG data as img, shown through
// placeholder cells (U=1), in chunks of kitty's 4096 bytes.
func kittyTransmit(img fileImage, data []byte) string {
	var out strings.Builder

	encoded := base64.StdEncoding.EncodeToString(data)

	fmt.Fprintf(&out, "\x1b_Ga=T,U=1,q=2,i=%d,c=%d,r=%d,f=100,", img.id, img.cols, img.rows)

	for at := 0; at < len(encoded); at += 4096 {
		if at > 0 {
			out.WriteString("\x1b_G")
		}

		end := min(at+4096, len(encoded))
		fmt.Fprintf(&out, "m=%d;%s\x1b\\", b2i(end < len(encoded)), encoded[at:end])
	}

	return out.String()
}

// cells are the placeholder rows that show img, at most w columns and h
// rows of it: the id's low byte as a 256-color foreground, the row, the
// column and the id's high byte as diacritics.
func (img fileImage) cells(w, h int) []string {
	style := lipgloss.NewStyle().Foreground(ansi.IndexedColor(img.id & 0xff)) //nolint:gosec // 16 to 255
	high := kitty.Diacritic(img.id >> 24)

	var out []string

	for row := range min(img.rows, h) {
		var line strings.Builder

		for col := range min(img.cols, w) {
			line.WriteString(string([]rune{kitty.Placeholder, kitty.Diacritic(row), kitty.Diacritic(col), high}))
		}

		out = append(out, style.Render(line.String()))
	}

	return out
}

// showImage has the terminal draw the image a binary card is about, under
// its button, once per card.
func (p *preview) showImage(m *Model) tea.Cmd {
	if !p.bin || p.img.id != 0 || p.kind != pvFile {
		return nil
	}

	top := strings.Count(p.err, "\n") + 5 // the rows view draws over it: a blank, the card's lines, a blank, the button, a blank

	return m.kitty.image(p.path, m.pvW()-2, m.pvH()-top)
}
