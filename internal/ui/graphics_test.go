package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi/kitty"

	"github.com/xseman/pando/internal/proto"
)

// TestKittyImages asks a session for images only once the terminal said it
// draws them and how large its cell is, and passes on what comes, once.
func TestKittyImages(t *testing.T) {
	t.Setenv("TMUX", "")

	m := testModel(t)
	image := "\x1b_Ga=T,U=1,q=2,i=16,c=3,r=2,f=32,s=30,v=40,m=1;AAAA\x1b\\\x1b_Gm=0;BBBB\x1b\\"

	asks := proto.ScreenParams{ID: "s1"}
	m.kitty.want(&asks)

	if asks.Graphics {
		t.Fatal("a terminal that said nothing is asked for images")
	}

	m.Update(uv.KittyGraphicsEvent{Options: kitty.Options{ID: kittyProbe}, Payload: []byte("OK")})
	m.Update(uv.CellSizeEvent{Width: 10, Height: 20})
	m.kitty.want(&asks)

	if want := (proto.ScreenParams{ID: "s1", Graphics: true, CellWidth: 10, CellHeight: 20}); asks != want {
		t.Fatalf("the screen is asked with %+v, want %+v", asks, want)
	}

	msg := screenMsg{id: "s1", scr: proto.Screen{Graphics: image, GraphicsNext: 4}}
	raw, ok := m.kitty.draw(&msg)().(tea.RawMsg)

	if !ok || raw.Msg != image {
		t.Errorf("the terminal is written %q, want the image", raw.Msg)
	}

	if msg.scr.Graphics != "" {
		t.Error("the screen a pane keeps still holds the image")
	}

	m.kitty.want(&asks)

	if asks.GraphicsFrom != 4 {
		t.Errorf("the next screen asks from %d, want 4", asks.GraphicsFrom)
	}

	// tmux hands a command on only inside a passthrough, its ESCs doubled.
	t.Setenv("TMUX", "/tmp/tmux-1000/default,1,0")

	msg = screenMsg{id: "s1", scr: proto.Screen{Graphics: image, GraphicsNext: 5}}
	raw, _ = m.kitty.draw(&msg)().(tea.RawMsg)

	if want := "\x1bPtmux;\x1b\x1b_Ga=T,U=1,q=2,i=16,c=3,r=2,f=32,s=30,v=40,m=1;AAAA\x1b\x1b\\\x1b\\\x1bPtmux;\x1b\x1b_Gm=0;BBBB\x1b\x1b\\\x1b\\"; raw.Msg != want {
		t.Errorf("under tmux the terminal is written %q, want %q", raw.Msg, want)
	}
}
