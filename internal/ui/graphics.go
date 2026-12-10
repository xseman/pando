package ui

import (
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/xseman/pando/internal/proto"
)

// kittyProbe is the id of the query that asks the terminal whether it draws
// kitty images; its answer names it.
const kittyProbe = 31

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
	on   bool           // the terminal answered the query: it draws kitty images
	cell [2]int         // its cell in pixels, once it said
	from map[string]int // the Screen.GraphicsNext drawn up to, by session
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
