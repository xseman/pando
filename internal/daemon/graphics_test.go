package daemon

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
	"github.com/xseman/pando/internal/proto"
)

// kittySession is a session whose app writes through the kitty filter, as
// the output reader does, and whose replies to the app are kept.
type kittySession struct {
	*session

	mu      sync.Mutex
	replies bytes.Buffer
}

// newKittySession starts one, with a client that draws images on cells of 10
// by 20 pixels when drawn is set, and none otherwise.
func newKittySession(t *testing.T, drawn bool) *kittySession {
	t.Helper()

	forget := func() {
		kittyViewer.Lock()
		kittyViewer.cell, kittyViewer.at, kittyViewer.nextID = [2]int{}, time.Time{}, 0
		kittyViewer.Unlock()
	}

	forget()
	t.Cleanup(forget)

	if drawn {
		kittySeen(10, 20)
	}

	k := &kittySession{session: testSession(20, 6)}
	k.emu.RegisterCsiHandler('t', k.windowReport)

	go func() {
		buf := make([]byte, 1024)

		for {
			n, err := k.emu.Read(buf)

			k.mu.Lock()
			k.replies.Write(buf[:n])
			k.mu.Unlock()

			if err != nil {
				return
			}
		}
	}()

	return k
}

func (k *kittySession) write(output string) {
	text := func(b []byte) { _, _ = k.emu.Write(b) }

	k.drain(func() { k.gfx.filter.split([]byte(output), text, k.kitty) })
}

// replied waits for the app to be told want, and forgets it.
func (k *kittySession) replied(t *testing.T, want string) {
	t.Helper()

	waitFor(t, "the reply "+want, func() bool {
		k.mu.Lock()
		defer k.mu.Unlock()

		return k.replies.String() == want
	})

	k.mu.Lock()
	k.replies.Reset()
	k.mu.Unlock()
}

// placeholder is the cell of an image at row and col of it.
func placeholder(row, col int) string {
	return string([]rune{kitty.Placeholder, kitty.Diacritic(row), kitty.Diacritic(col)})
}

func TestKittyImage(t *testing.T) {
	k := newKittySession(t, true)
	asks := proto.ScreenParams{Graphics: true, CellWidth: 10, CellHeight: 20}

	k.write("ab\x1b_Gi=7,a=T,f=32,o=z,s=30,v=40,C=1,q=2,m=1;AAAA\x1b\\\x1b_Gm=0;BBBB\x1b\\cd")
	scr := k.screen(asks)

	// 30 by 40 pixels on cells of 10 by 20: three columns, two rows, from the
	// cursor, which C=1 leaves where it was: "cd" lands on the image.
	if got := scr.Graphics; got != "\x1b_Ga=T,U=1,q=2,i=16,c=3,r=2,f=32,o=z,s=30,v=40,m=1;AAAA\x1b\\\x1b_Gm=0;BBBB\x1b\\" {
		t.Errorf("the image for the client's terminal is %q", got)
	}

	if got, want := ansi.Strip(scr.Lines[0]), "abcd"+placeholder(0, 2); !strings.HasPrefix(got, want) {
		t.Errorf("the first row is %q, want it to start with %q", got, want)
	}

	if got, want := scr.Lines[1], "  \x1b[38;5;16m"+placeholder(1, 0)+placeholder(1, 1)+placeholder(1, 2); !strings.HasPrefix(got, want) {
		t.Errorf("the second row is %q, want it to start with %q", got, want)
	}

	if got := k.text(false, 0); got != "abcd" {
		t.Errorf("the screen reads %q as text, want the image's cells blank", got)
	}

	asks.GraphicsFrom = scr.GraphicsNext
	if again := k.screen(asks); again.Graphics != "" || again.GraphicsNext != scr.GraphicsNext {
		t.Errorf("a client that drew it is sent %q again, next %d", again.Graphics, again.GraphicsNext)
	}

	// A new frame under the app's id keeps the client's id, so the cells
	// already on screen show it.
	k.write("\x1b[1;3H\x1b_Gi=7,a=T,f=32,s=30,v=40,C=1,q=2;CCCC\x1b\\")

	if got := k.screen(asks).Graphics; got != "\x1b_Ga=T,U=1,q=2,i=16,c=3,r=2,f=32,s=30,v=40,m=0;CCCC\x1b\\" {
		t.Errorf("the next frame is %q", got)
	}

	k.write("\x1b_Ga=d,d=A,q=2\x1b\\")

	if got := k.screen(asks).Graphics; got != "\x1b_Ga=d,d=I,i=16,q=2\x1b\\" {
		t.Errorf("deleting sends %q", got)
	}

	if got := k.screen(proto.ScreenParams{}); got.Graphics != "" || got.GraphicsNext != 0 {
		t.Errorf("a client that draws no images is sent %q, next %d", got.Graphics, got.GraphicsNext)
	}
}

// TestKittyImageMovesCursor has an image without C=1 take the cursor past it,
// scrolling the screen where it has no rows left, as kitty does: the shell's
// prompt comes under the picture, not over it.
func TestKittyImageMovesCursor(t *testing.T) {
	k := newKittySession(t, true)

	k.write("\x1b[5;1H\x1b_Ga=T,f=32,s=20,v=60;AAAA\x1b\\$")
	lines := k.screen(proto.ScreenParams{}).Lines

	for row, want := range []string{placeholder(0, 0) + placeholder(0, 1), placeholder(1, 0) + placeholder(1, 1), placeholder(2, 0) + placeholder(2, 1) + "$"} {
		if got := strings.TrimRight(ansi.Strip(lines[3+row]), " "); got != want {
			t.Errorf("row %d is %q, want %q", 3+row, got, want)
		}
	}
}

// TestKittyImagePlaced has an app set the cells itself (U=1), as
// terminal-browser does, naming its image by its own id in true color: the
// cells name the client's id, and the daemon sets none of its own.
func TestKittyImagePlaced(t *testing.T) {
	k := newKittySession(t, true)

	k.write("\x1b_Ga=T,f=32,o=z,s=30,v=40,t=d,i=2006630,U=1,c=3,r=2,q=2;AAAA\x1b\\")
	k.write("\x1b[38;2;30;158;102m\x1b[1;1H" + placeholder(0, 0) + placeholder(0, 1) + placeholder(0, 2))
	scr := k.screen(proto.ScreenParams{Graphics: true, CellWidth: 10, CellHeight: 20})

	if want := "\x1b_Ga=T,U=1,q=2,i=16,c=3,r=2,f=32,o=z,s=30,v=40,m=0;AAAA\x1b\\"; scr.Graphics != want {
		t.Errorf("the image for the client's terminal is %q, want %q", scr.Graphics, want)
	}

	if want := "\x1b[38;5;16m" + placeholder(0, 0) + placeholder(0, 1) + placeholder(0, 2); !strings.HasPrefix(scr.Lines[0], want) {
		t.Errorf("the app's row is %q, want it to start with %q", scr.Lines[0], want)
	}

	if strings.ContainsRune(scr.Lines[1], kitty.Placeholder) || scr.CursorX != 3 || scr.CursorY != 0 {
		t.Errorf("the daemon set cells or moved the cursor: row 2 %q, cursor %d,%d", scr.Lines[1], scr.CursorX, scr.CursorY)
	}
}

func TestKittyQuery(t *testing.T) {
	const inline, shared, cell = "\x1b_Gi=31,a=q,t=d,f=24,s=1,v=1;AAAA\x1b\\", "\x1b_Gi=32,a=q,t=s,f=32,s=1,v=1;L3g\x1b\\", "\x1b[16t\x1b[14t"

	k := newKittySession(t, true)

	k.write(inline)
	k.replied(t, "\x1b_Gi=31;OK\x1b\\")

	// Shared memory is on the app's machine, which a client may not be.
	k.write(shared)
	k.replied(t, "\x1b_Gi=32;ENOTSUP:pando draws inline images, in a terminal that draws them\x1b\\")

	k.write(cell)
	k.replied(t, "\x1b[6;20;10t\x1b[4;120;200t")

	k = newKittySession(t, false)

	k.write(inline + "\x1b_Gi=7,a=T,f=32,s=30,v=40;AAAA\x1b\\")
	k.replied(t, "\x1b_Gi=31;ENOTSUP:pando draws inline images, in a terminal that draws them\x1b\\")

	if scr := k.screen(proto.ScreenParams{}); strings.ContainsRune(strings.Join(scr.Lines, ""), kitty.Placeholder) {
		t.Error("an image no client draws left placeholders on the screen")
	}
}

// TestKittyImageUnsafe drops an image that would write more than an image
// to the client's terminal: a byte that ends the command there, a size that
// is no size.
func TestKittyImageUnsafe(t *testing.T) {
	k := newKittySession(t, true)

	for _, command := range []string{
		"\x1b_Ga=T,f=32,s=30,v=40,q=2,m=1;AAAA\x1b\\\x1b_Gm=0;BB\x18rm -rf\x1b\\",
		"\x1b_Ga=T,f=32,s=30,v=40,q=2;AA\x9c\x1b\\",
		"\x1b_Ga=T,f=32,s=-30,v=40,q=2;AAAA\x1b\\",
		"\x1b_Ga=T,f=32,s=9223372036854775807,v=40,q=2;AAAA\x1b\\",
	} {
		k.write(command)

		if scr := k.screen(proto.ScreenParams{Graphics: true, CellWidth: 10, CellHeight: 20}); scr.Graphics != "" {
			t.Errorf("%q reaches the client's terminal as %q", command, scr.Graphics)
		}
	}

	k.write("\x1b_Ga=T,f=32\x07,o=z\x07,s=30,v=40,q=2;AAAA\x1b\\")

	scr := k.screen(proto.ScreenParams{Graphics: true, CellWidth: 10, CellHeight: 20})
	if want := "\x1b_Ga=T,U=1,q=2,i=16,c=3,r=2,f=0,s=30,v=40,m=0;AAAA\x1b\\"; scr.Graphics != want {
		t.Errorf("keys with a control byte reach the client's terminal as %q, want %q", scr.Graphics, want)
	}
}

// TestKittyKeep keeps a session's images under kittyKeep, the oldest going
// first: an app that shows picture after picture must not grow the daemon.
func TestKittyKeep(t *testing.T) {
	k := newKittySession(t, true)
	payload := strings.Repeat("A", kittyCommandMax/2)

	for range 2*kittyKeep/len(payload) + 2 {
		k.write("\x1b_Ga=T,f=32,s=10,v=20,C=1,q=2;" + payload + "\x1b\\")
	}

	total := 0
	for _, image := range k.gfx.images {
		total += len(image.data)
	}

	if total > kittyKeep || len(k.gfx.images) == 0 {
		t.Errorf("the session keeps %d images of %d bytes, over %d", len(k.gfx.images), total, kittyKeep)
	}
}

// splitKitty runs reads through one filter and returns what the emulator and
// the session got of them.
func splitKitty(reads ...[]byte) (string, []string) {
	var (
		filter   kittyFilter
		text     bytes.Buffer
		commands []string
	)

	for _, read := range reads {
		filter.split(read, func(b []byte) { text.Write(b) }, func(b []byte) { commands = append(commands, string(b)) })
	}

	return text.String(), commands
}

func TestKittyFilter(t *testing.T) {
	text, commands := splitKitty([]byte("a\x1b_Gi=1;AA\x1b\\b\x1b_other\x1b\\c\x1b[1m\x1b_Gm=0;BB\x1b[2m"))

	// Another APC and the ST of each command are the emulator's; a command a
	// sequence cuts short ends there, as a string does in a terminal.
	if want := "a\x1b\\b\x1b_other\x1b\\c\x1b[1m\x1b[2m"; text != want {
		t.Errorf("the emulator got %q, want %q", text, want)
	}

	if want := []string{"i=1;AA", "m=0;BB"}; !equalStrings(commands, want) {
		t.Errorf("the commands are %q, want %q", commands, want)
	}

	_, commands = splitKitty([]byte("\x1b_G" + strings.Repeat("A", kittyCommandMax+1) + "\x1b\\\x1b_Gi=2\x1b\\"))
	if want := []string{"i=2"}; !equalStrings(commands, want) {
		t.Errorf("after a command past the limit the commands are %q, want %q", commands, want)
	}
}

func equalStrings(a, b []string) bool {
	return strings.Join(a, "\x00") == strings.Join(b, "\x00") && len(a) == len(b)
}

// FuzzKittyFilter cuts the output where a read may end: the emulator and the
// session must get what they get of it whole.
func FuzzKittyFilter(f *testing.F) {
	f.Add([]byte("a\x1b_Gi=1,a=T,m=1;AAAA\x1b\\\x1b_Gm=0;BBBB\x1b\\b"), 3)
	f.Add([]byte("\x1b_other\x1b\\\x1b\x1b_\x1b_G\x1b_G;\x1b"), 9)
	f.Add([]byte("text \x1b[1mbold\x1b[m \x1b_"), 20)

	f.Fuzz(func(t *testing.T, b []byte, at int) {
		cut := (at%(len(b)+1) + len(b) + 1) % (len(b) + 1)

		text, commands := splitKitty(b)
		cutText, cutCommands := splitKitty(bytes.Clone(b[:cut]), bytes.Clone(b[cut:]))

		// What a read ends in is held for the next one, so the whole may lack
		// the last ESC or ESC _ either way, never differ before it.
		if text != cutText || !equalStrings(commands, cutCommands) {
			t.Fatalf("cut at %d: text %q, commands %q; whole: text %q, commands %q", cut, cutText, cutCommands, text, commands)
		}
	})
}

// TestPixelMouse sends an app that asked for the mouse in pixels (1016, as
// terminal-browser does) the middle of the cell clicked, in the pixels it was
// told a cell has, and cells again once it turns that off.
func TestPixelMouse(t *testing.T) {
	k := newKittySession(t, true)
	k.emu.SetCallbacks(cvt.Callbacks{
		EnableMode:  func(m ansi.Mode) { k.setMode(m, true) },
		DisableMode: func(m ansi.Mode) { k.setMode(m, false) },
	})

	click := proto.InputParams{Mouse: &proto.Mouse{Kind: "click", X: 4, Y: 2, Button: int(uv.MouseLeft)}}

	k.write("\x1b[?1003h\x1b[?1006h\x1b[?1016h")

	if err := k.input(click); err != nil {
		t.Fatal(err)
	}

	k.replied(t, "\x1b[<0;46;51M") // 4*10+5 and 2*20+10, one-based

	k.write("\x1b[?1016l")

	if err := k.input(click); err != nil {
		t.Fatal(err)
	}

	k.replied(t, "\x1b[<0;5;3M")
}
