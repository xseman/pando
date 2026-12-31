package ui

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi/kitty"

	"github.com/xseman/pando/internal/proto"
)

// TestKittyImages asks a session for images only once the terminal said it
// draws them and how large its cell is, and passes on what comes, once.
func TestKittyImages(t *testing.T) {
	t.Setenv("TMUX", "")
	t.Setenv("TMPDIR", t.TempDir()) // the file query's file, which no terminal reads here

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

	// tmux hands a command on only inside a passthrough, its ESCs doubled:
	// one for a frame's chunks, as tmux resets the terminal after each.
	t.Setenv("TMUX", "/tmp/tmux-1000/default,1,0")

	msg = screenMsg{id: "s1", scr: proto.Screen{Graphics: commands, GraphicsNext: 5}}
	raw, _ = m.kitty.draw(&msg)().(tea.RawMsg)

	if want := "\x1bPtmux;\x1b\x1b_Ga=T,U=1,q=2,i=16,c=3,r=2,f=32,s=30,v=40,m=1;AAAA\x1b\x1b\\\x1b\x1b_Gm=0;BBBB\x1b\x1b\\\x1b\\"; raw.Msg != want {
		t.Errorf("under tmux the terminal is written %q, want %q", raw.Msg, want)
	}
}

// TestKittyAnswerTyped: tmux with extended keys types an answer out that comes
// after the first frame; it counts, and no key of it runs. Long after a query
// the same keys are the user's.
func TestKittyAnswerTyped(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())

	m := testModel(t)
	m.kitty.ask()
	m.Update(uv.CellSizeEvent{Width: 10, Height: 20})

	answer := []tea.KeyPressMsg{{Code: '_', Mod: tea.ModAlt}}
	for _, r := range "Gi=31;OK" {
		answer = append(answer, tea.KeyPressMsg{Code: r, Text: string(r)})
	}

	answer = append(answer, tea.KeyPressMsg{Code: '\\', Mod: tea.ModAlt})

	for _, k := range answer[:len(answer)-1] {
		if event, took := m.kitty.typedAnswer(k); event != nil || !took {
			t.Fatalf("%s of the answer is taken for a key", k)
		}
	}

	m.Update(answer[len(answer)-1])

	if !m.kitty.on {
		t.Fatal("the answer tmux typed out is lost")
	}

	m.kitty.typedAnswer(answer[0])

	if _, took := m.kitty.typedAnswer(tea.KeyPressMsg{Code: 'x', Text: "x"}); took {
		t.Error("a key that is no answer is swallowed")
	}

	m.kitty.asked = time.Now().Add(-2 * kittyAnswerWait)

	if _, took := m.kitty.typedAnswer(answer[0]); took {
		t.Error("⌥_ is swallowed with no query out")
	}
}

// TestKittyImagesViaFiles: a terminal on this machine that answers the file
// query reads each image from a temporary file, which it deletes, in place
// of the payload inline; a delete, and an image with no file, go as they came.
func TestKittyImagesViaFiles(t *testing.T) {
	t.Setenv("TMUX", "")
	t.Setenv("TMPDIR", t.TempDir())

	m := testModel(t)
	_, cmd := m.Update(uv.KittyGraphicsEvent{Options: kitty.Options{ID: kittyProbe}, Payload: []byte("OK")})

	var query string

	for _, msg := range runAll(cmd) {
		if raw, ok := msg.(tea.RawMsg); ok && strings.Contains(fmt.Sprint(raw.Msg), "a=q,t=t") {
			query = fmt.Sprint(raw.Msg)
		}
	}

	probe := m.kitty.probe
	if want := fmt.Sprintf("\x1b_Gi=%d,a=q,t=t,f=24,s=1,v=1;%s\x1b\\", kittyFileProbe, base64.StdEncoding.EncodeToString([]byte(probe))); query != want {
		t.Fatalf("the terminal is asked %q, want %q", query, want)
	}

	if mustRead(t, probe) != "\x00\x00\x00" {
		t.Fatal("the query's file holds no pixel")
	}

	m.Update(uv.KittyGraphicsEvent{Options: kitty.Options{ID: kittyFileProbe}, Payload: []byte("OK")})

	if !m.kitty.file {
		t.Fatal("a terminal that read the file gets images inline")
	}

	if _, err := os.Stat(probe); !os.IsNotExist(err) {
		t.Errorf("the query's file is left over: %v", err)
	}

	frame := base64.StdEncoding.EncodeToString([]byte("pixels of one frame"))
	remove := "\x1b_Ga=d,d=I,i=17,q=2\x1b\\"
	commands := remove + "\x1b_Ga=T,U=1,q=2,i=16,c=3,r=2,f=32,o=z,m=1;" + frame[:8] + "\x1b\\\x1b_Gm=0;" + frame[8:] + "\x1b\\"
	msg := screenMsg{id: "s1", scr: proto.Screen{Graphics: commands}}
	raw, _ := m.kitty.draw(&msg)().(tea.RawMsg)

	rest, ok := strings.CutPrefix(fmt.Sprint(raw.Msg), remove+"\x1b_Ga=T,U=1,q=2,i=16,c=3,r=2,f=32,o=z,t=t;")
	if !ok {
		t.Fatalf("the terminal is written %q, want the delete and the image from a file", raw.Msg)
	}

	name, _ := base64.StdEncoding.DecodeString(strings.TrimSuffix(rest, "\x1b\\"))
	if got := mustRead(t, string(name)); got != "pixels of one frame" {
		t.Fatalf("the image's file holds %q, want the frame", got)
	}

	broken := "\x1b_Ga=T,U=1,q=2,i=16,c=3,r=2,f=32,m=0;not base64!\x1b\\"
	msg = screenMsg{id: "s1", scr: proto.Screen{Graphics: broken}}
	raw, _ = m.kitty.draw(&msg)().(tea.RawMsg)

	if raw.Msg != broken {
		t.Errorf("an image whose payload decodes to no file is written %q, want it inline", raw.Msg)
	}

	m.kitty.forgetSent(time.Now())

	if _, err := os.Stat(string(name)); !os.IsNotExist(err) {
		t.Errorf("an image file the terminal did not read is left over: %v", err)
	}
}

// TestFileImage: an commands file opens as its card with the commands drawn under
// it, in a terminal that draws kitty images: sent once as PNG, whatever the
// file's format, and shown in placeholder cells fitted to the editor.
func TestFileImage(t *testing.T) {
	t.Setenv("TMUX", "")
	t.Setenv("TMPDIR", t.TempDir()) // the file query's file, which no terminal reads here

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
	if want := fmt.Sprintf("\x1b_Ga=T,U=1,q=2,i=%d,p=1,c=%d,r=%d,f=100,m=1;", img.id, img.cols, img.rows); !strings.HasPrefix(raw[0], want) {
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

// TestHostImage: a host's image is read over ssh, whole, for the terminal to
// draw, one past maxImageBytes is not sent, and a video there only says it is
// not played.
func TestHostImage(t *testing.T) {
	t.Setenv("TMUX", "")

	bin, dir := t.TempDir(), t.TempDir()
	mustWrite(t, filepath.Join(bin, "ssh"), "#!/bin/sh\nfor a; do last=$a; done\nexec sh -c \"$last\"\n") // the host shares this disk

	if err := os.Chmod(filepath.Join(bin, "ssh"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	noise := image.NewRGBA(image.Rect(0, 0, 800, 600))
	_, _ = rand.NewChaCha8([32]byte{}).Read(noise.Pix)

	var b bytes.Buffer
	if err := png.Encode(&b, noise); err != nil || b.Len() <= maxPreviewBytes {
		t.Fatalf("a PNG of %d bytes (%v), want more than fs.read gives", b.Len(), err)
	}

	pic, large := filepath.Join(dir, "it's a pic.png"), filepath.Join(dir, "large.png")
	mustWrite(t, pic, b.String())
	mustWrite(t, large, b.String())

	if err := os.Truncate(large, maxImageBytes+1); err != nil {
		t.Fatal(err)
	}

	k := kittyOut{on: true, cell: [2]int{10, 20}}
	area := box{w: 100, h: 30}

	msg, ok := k.image("box:"+pic, 1, 80, 20, area)().(imageMsg)
	if !ok || msg.img.pixels != image.Pt(800, 600) || msg.commands != kittyTransmit(msg.img, b.Bytes()) {
		t.Fatalf("the host's image comes as %+v, want all of it", msg.img)
	}

	if msg := k.image("box:"+large, 1, 80, 20, area)(); msg != nil {
		t.Fatalf("an image past the cap comes as %T", msg)
	}

	if k.image("box:/w/clip.mp4", 1, 80, 20, area) != nil {
		t.Fatal("a host's video is read")
	}

	if card := strings.Join(binaryCard("box:/w/clip.mp4", []byte{0}, 1), "\n"); !strings.Contains(card, "Videos on another machine (box) are not played") {
		t.Fatalf("the card of a host's video:\n%s", card)
	}
}

// TestHugeImage: a small file that claims a picture of gigabytes is not
// decoded, a photo as large as a phone takes is.
func TestHugeImage(t *testing.T) {
	var bomb, photo bytes.Buffer
	if err := gif.Encode(&bomb, image.NewPaletted(image.Rect(0, 0, 8, 8), gifColors), nil); err != nil {
		t.Fatal(err)
	}

	if err := jpeg.Encode(&photo, image.NewGray(image.Rect(0, 0, 4000, 3000)), nil); err != nil {
		t.Fatal(err)
	}

	canvas := bomb.Bytes()[len("GIF89a"):]
	binary.LittleEndian.PutUint16(canvas, 60000)
	binary.LittleEndian.PutUint16(canvas[2:], 60000)

	if size, _, err := stillImage(bomb.Bytes()); err == nil {
		t.Errorf("a GIF of 60000 by 60000 pixels was decoded, as %v", size)
	}

	if size, _, err := stillImage(photo.Bytes()); err != nil || size != image.Pt(4000, 3000) {
		t.Errorf("a photo of 12 megapixels: %v, %v", size, err)
	}
}

// TestMaximizeImage: a click on an image file gives it the whole editor, the
// panel as wide as it was, a second one the card back; in either it is fitted
// anew when the editor's size changes.
func TestMaximizeImage(t *testing.T) {
	t.Setenv("TMUX", "")

	m := testModelSized(t, 100, 30)
	m.kitty.on, m.kitty.cell = true, [2]int{10, 20}

	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 60, 40))); err != nil {
		t.Fatal(err)
	}

	pic := filepath.Join(m.ws, "pic.png")
	mustWrite(t, pic, b.String())

	for _, msg := range runAll(m.openFileAt(pic, 0, 0, 0, false)) {
		_, cmd := m.Update(msg)
		for _, msg := range runAll(cmd) {
			m.Update(msg)
		}
	}

	shows := func(cols, rows int) {
		t.Helper()

		out := checkWidths(t, m)
		if n := strings.Count(out, string(kitty.Placeholder)); n != cols*rows || m.pv.img.cols != cols {
			t.Fatalf("%d placeholder cells of %+v, want %d×%d:\n%s", n, m.pv.img, cols, rows, out)
		}

		if card := strings.Contains(out, "on disk"); card == m.pv.maximized(m) {
			t.Fatalf("the card shows: %v, the image maximized: %v", card, m.pv.maximized(m))
		}
	}

	shows(6, 2)

	side, x, y := m.mainX(), m.mainX()+2, m.mainY()+m.pv.imageTop()

	click(m, x-1, y, tea.MouseLeft) // beside it
	shows(6, 2)

	_, cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	shows(m.pvW(), m.pvH())

	want := fmt.Sprintf("\x1b_Ga=p,U=1,q=2,i=%d,p=1,c=%d,r=%d\x1b\\", m.pv.img.id, m.pvW(), m.pvH())
	if !slices.Contains(runAll(cmd), tea.Msg(tea.RawMsg{Msg: want})) {
		t.Fatalf("the terminal is not told %q", want)
	}

	if m.mainX() != side {
		t.Fatalf("the panel's width moved the editor from %d to %d", side, m.mainX())
	}

	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	shows(m.pvW(), m.pvH())

	m.Update(uv.CellSizeEvent{}) // a terminal that does not know its cell's size
	shows(m.pvW(), m.pvH())
	m.Update(uv.CellSizeEvent{Width: 10, Height: 20})

	click(m, m.mainX()+9, m.mainY(), tea.MouseLeft) // past the divider, which a press on the first cell takes
	shows(6, 2)
}

// TestMaximizeImageInSplit: a maximized image covers the groups beside its
// own, and the split comes back as it was with a second click, or once
// another tab or group is in front.
func TestMaximizeImageInSplit(t *testing.T) {
	t.Setenv("TMUX", "")

	m := groupsModel(t)
	m.kitty.on, m.kitty.cell = true, [2]int{10, 20}

	press(m, `ctrl+\`)

	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 60, 40))); err != nil {
		t.Fatal(err)
	}

	pic := filepath.Join(m.ws, "pic.png")
	mustWrite(t, pic, b.String())

	for _, msg := range runAll(m.openFileAt(pic, 0, 0, 0, false)) {
		_, cmd := m.Update(msg)
		for _, msg := range runAll(cmd) {
			m.Update(msg)
		}
	}

	left, right := m.grid.leaves()[0], m.grid.leaves()[1]
	was := m.boxOf(right)

	maximize := func() {
		t.Helper()
		click(m, m.mainX()+2, m.mainY()+m.pv.imageTop(), tea.MouseLeft)

		if m.boxOf(m.cur) != m.area() || m.pv.img.cols != m.pvW() {
			t.Fatalf("the image has %+v at %d columns, want all of %+v", m.boxOf(m.cur), m.pv.img.cols, m.area())
		}

		checkWidths(t, m)
	}

	split := func(how string, front *pane) {
		t.Helper()
		checkWidths(t, m)

		if !m.tiled() || m.boxOf(right) != was || m.cur != front {
			t.Fatalf("%s: tiled %v, the group at %+v, want %+v", how, m.tiled(), m.boxOf(right), was)
		}
	}

	maximize()
	click(m, m.mainX()+9, m.mainY(), tea.MouseLeft)
	split("a second click", right)

	if m.pv.path != pic || m.pv.img.cols != 6 {
		t.Fatalf("back in its tab: %q at %d columns", m.pv.path, m.pv.img.cols)
	}

	maximize()
	press(m, "ctrl+1")
	split("the other group", left)

	press(m, "ctrl+2")
	maximize()
	press(m, "ctrl+tab")
	split("another tab", right)
}
