package ui

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"path/filepath"
	"strings"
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
	commands := "\x1b_Ga=T,U=1,q=2,i=16,c=3,r=2,f=32,s=30,v=40,m=1;AAAA\x1b\\\x1b_Gm=0;BBBB\x1b\\"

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

	msg := screenMsg{id: "s1", scr: proto.Screen{Graphics: commands, GraphicsNext: 4}}
	raw, ok := m.kitty.draw(&msg)().(tea.RawMsg)

	if !ok || raw.Msg != commands {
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

	msg = screenMsg{id: "s1", scr: proto.Screen{Graphics: commands, GraphicsNext: 5}}
	raw, _ = m.kitty.draw(&msg)().(tea.RawMsg)

	if want := "\x1bPtmux;\x1b\x1b_Ga=T,U=1,q=2,i=16,c=3,r=2,f=32,s=30,v=40,m=1;AAAA\x1b\x1b\\\x1b\\\x1bPtmux;\x1b\x1b_Gm=0;BBBB\x1b\x1b\\\x1b\\"; raw.Msg != want {
		t.Errorf("under tmux the terminal is written %q, want %q", raw.Msg, want)
	}
}

// TestFileImage: an commands file opens as its card with the commands drawn under
// it, in a terminal that draws kitty images: sent once as PNG, whatever the
// file's format, and shown in placeholder cells fitted to the editor.
func TestFileImage(t *testing.T) {
	t.Setenv("TMUX", "")

	m := testModelSized(t, 100, 30)

	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 300, 2000)), nil); err != nil {
		t.Fatal(err)
	}

	pic := filepath.Join(m.ws, "pic.jpg")
	mustWrite(t, pic, b.String())

	var raw []string

	update := func(msg tea.Msg) { // and what it brings, an image's commands taken out
		_, cmd := m.Update(msg)
		for _, msg := range runAll(cmd) {
			if img, ok := msg.(imageMsg); ok {
				_, cmd := m.Update(img)
				sent, _ := cmd().(tea.RawMsg)
				raw = append(raw, fmt.Sprint(sent.Msg))
			}
		}
	}

	// It opens before the terminal said it draws images, as pando FILE can.
	for _, msg := range runAll(m.openFileAt(pic, 0, 0, 0, false)) {
		update(msg)
	}

	update(uv.KittyGraphicsEvent{Options: kitty.Options{ID: kittyProbe}, Payload: []byte("OK")})
	update(uv.CellSizeEvent{Width: 10, Height: 20})
	update(uv.CellSizeEvent{Width: 10, Height: 20}) // asked again later: sent once all the same

	if len(raw) != 1 {
		t.Fatalf("the terminal is sent %d images, want 1", len(raw))
	}

	var payload strings.Builder

	for _, command := range strings.Split(strings.TrimSuffix(raw[0], "\x1b\\"), "\x1b\\") {
		_, data, _ := strings.Cut(command, ";")
		payload.WriteString(data)
	}

	sent, err := png.DecodeConfig(base64.NewDecoder(base64.StdEncoding, strings.NewReader(payload.String())))
	if err != nil || sent.Width != 300 || sent.Height != 2000 {
		t.Fatalf("the terminal is sent %+v (%v), want a 300×2000 PNG", sent, err)
	}

	img := m.pv.img
	if want := fmt.Sprintf("\x1b_Ga=T,U=1,q=2,i=%d,c=%d,r=%d,f=100,m=1;", img.id, img.cols, img.rows); !strings.HasPrefix(raw[0], want) {
		t.Fatalf("the image is sent as %.60q, want %q", raw[0], want)
	}

	if img.id>>24 != fileImageHigh || img.rows != m.pvH()-strings.Count(m.pv.err, "\n")-5 || img.cols != 30*img.rows/100 {
		t.Fatalf("the image takes %+v in an editor %d rows high, want its height filled at its aspect", img, m.pvH())
	}

	out := checkWidths(t, m)
	if n := strings.Count(out, string(kitty.Placeholder)); n != img.rows*img.cols {
		t.Fatalf("the editor draws %d placeholder cells, want %d:\n%s", n, img.rows*img.cols, out)
	}
}
