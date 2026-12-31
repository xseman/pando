package daemon

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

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

// drawn is placeholder with the high byte of the client's first image ids as
// its third diacritic, as the client gets it.
func drawn(row, col int) string { return placeholder(row, col) + string(kitty.Diacritic(2)) }

// asks is what a client that draws images asks for.
var asks = proto.ScreenParams{Graphics: true, CellWidth: 10, CellHeight: 20}

func TestKittyImage(t *testing.T) {
	k := newKittySession(t, true)
	asks := asks

	k.write("ab\x1b_Gi=7,a=T,f=32,o=z,s=30,v=40,C=1,q=2,m=1;AAAA\x1b\\\x1b_Gm=0;BBBB\x1b\\cd")
	scr := k.screen(asks)

	// 30 by 40 pixels on cells of 10 by 20: three columns, two rows, from the
	// cursor, which C=1 leaves where it was: "cd" lands on the image.
	if got := scr.Graphics; got != "\x1b_Ga=T,U=1,q=2,i=33554448,p=1,c=3,r=2,f=32,o=z,s=30,v=40,m=1;AAAA\x1b\\\x1b_Gm=0;BBBB\x1b\\" {
		t.Errorf("the image for the client's terminal is %q", got)
	}

	if got, want := ansi.Strip(scr.Lines[0]), "abcd"+drawn(0, 2); !strings.HasPrefix(got, want) {
		t.Errorf("the first row is %q, want it to start with %q", got, want)
	}

	if got, want := scr.Lines[1], "  \x1b[38;5;16m"+drawn(1, 0)+drawn(1, 1)+drawn(1, 2); !strings.HasPrefix(got, want) {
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

	if got := k.screen(asks).Graphics; got != "\x1b_Ga=T,U=1,q=2,i=33554448,p=1,c=3,r=2,f=32,s=30,v=40,m=0;CCCC\x1b\\" {
		t.Errorf("the next frame is %q", got)
	}

	k.write("\x1b_Ga=d,d=A,q=2\x1b\\")

	if got := k.screen(asks).Graphics; got != "\x1b_Ga=d,d=I,i=33554448,q=2\x1b\\" {
		t.Errorf("deleting sends %q", got)
	}

	if got := k.screen(proto.ScreenParams{}); got.Graphics != "" || got.GraphicsNext != 0 {
		t.Errorf("a client that draws no images is sent %q, next %d", got.Graphics, got.GraphicsNext)
	}
}

// TestKittyDeleteAgain tells a client of a deleted image once: an app that
// deletes all before each picture would send every one it ever showed.
func TestKittyDeleteAgain(t *testing.T) {
	k := newKittySession(t, true)
	asks := asks

	for range 3 {
		k.write("\x1b_Ga=T,f=32,s=10,v=20,C=1,q=2;AAAA\x1b\\\x1b_Ga=d,d=A,q=2\x1b\\")

		scr := k.screen(asks)
		if n := strings.Count(scr.Graphics, "a=d"); n != 1 {
			t.Errorf("%d deletions sent for the one image deleted since: %q", n, scr.Graphics)
		}

		asks.GraphicsFrom = scr.GraphicsNext
	}
}

// TestKittyImageMovesCursor has an image without C=1 take the cursor past it,
// scrolling the screen where it has no rows left, as kitty does: the shell's
// prompt comes under the picture, not over it.
func TestKittyImageMovesCursor(t *testing.T) {
	k := newKittySession(t, true)

	k.write("\x1b[5;1H\x1b_Ga=T,f=32,s=20,v=60;AAAA\x1b\\$")
	lines := k.screen(asks).Lines

	for row, want := range []string{drawn(0, 0) + drawn(0, 1), drawn(1, 0) + drawn(1, 1), drawn(2, 0) + drawn(2, 1) + "$"} {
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
	scr := k.screen(asks)

	if want := "\x1b_Ga=T,U=1,q=2,i=33554448,p=1,c=3,r=2,f=32,o=z,s=30,v=40,m=0;AAAA\x1b\\"; scr.Graphics != want {
		t.Errorf("the image for the client's terminal is %q, want %q", scr.Graphics, want)
	}

	if want := "\x1b[38;5;16m" + drawn(0, 0) + drawn(0, 1) + drawn(0, 2); !strings.HasPrefix(scr.Lines[0], want) {
		t.Errorf("the app's row is %q, want it to start with %q", scr.Lines[0], want)
	}

	if strings.ContainsRune(scr.Lines[1], kitty.Placeholder) || scr.CursorX != 3 || scr.CursorY != 0 {
		t.Errorf("the daemon set cells or moved the cursor: row 2 %q, cursor %d,%d", scr.Lines[1], scr.CursorX, scr.CursorY)
	}
}

// claudeImage is what claude writes for an image: the image named by its id
// and cells, then the cells, the id as their true color. Its id 2006630 is
// the color 30;158;102.
func claudeImage(cols, rows int) string {
	var out strings.Builder

	fmt.Fprintf(&out, "\x1b_Ga=T,U=1,q=2,f=100,i=2006630,c=%d,r=%d,p=1,m=1;AAAA\x1b\\\x1b_Gm=0,q=2;BBBB\x1b\\", cols, rows)
	fmt.Fprintf(&out, "\x1b_Ga=p,U=1,q=2,i=2006630,c=%d,r=%d,p=1\x1b\\\x1b[38;2;30;158;102m", cols, rows)

	for row := range rows {
		for col := range cols {
			out.WriteString(placeholder(row, col))
		}

		out.WriteString("\r\n")
	}

	return out.String() + "\x1b[m"
}

// TestKittyImageOutOfView has an image that names its cells come while no
// client draws images: the one that opens the session later gets it, also
// where its rows are in the scrollback by then.
func TestKittyImageOutOfView(t *testing.T) {
	k := newKittySession(t, false)
	k.write(claudeImage(3, 2) + strings.Repeat("\r\n", 5))

	params := asks
	params.Scroll = 2
	scr := k.screen(params)

	if want := "\x1b_Ga=T,U=1,q=2,i=33554448,p=1,c=3,r=2,f=100,m=1;AAAA\x1b\\\x1b_Gm=0;BBBB\x1b\\"; scr.Graphics != want {
		t.Errorf("the image for the client's terminal is %q, want %q", scr.Graphics, want)
	}

	for row := range 2 {
		if want := "\x1b[38;5;16m" + drawn(row, 0) + drawn(row, 1) + drawn(row, 2); !strings.HasPrefix(scr.Lines[row], want) {
			t.Errorf("row %d of the scrollback is %q, want it to start with %q", row, scr.Lines[row], want)
		}
	}
}

// TestKittyID has images past the 240 colors a cell's foreground names keep
// ids of their own, outside those of the TUI's image files.
func TestKittyID(t *testing.T) {
	newKittySession(t, true)

	seen := map[int]bool{}

	for range 126 * 240 {
		id := kittyID()
		if low, high := id&0xff, id>>24; seen[id] || low < 16 || high < 2 || high > 127 || id != high<<24|low {
			t.Fatalf("image %d has the id %#x", len(seen), id)
		}

		seen[id] = true
	}
}

// TestKittyResize has an app give its image another size (a=p): the client
// that has the image gets the size alone, one that comes later the image at
// that size.
func TestKittyResize(t *testing.T) {
	const resized = "\x1b_Ga=p,U=1,q=2,i=33554448,p=1,c=6,r=4\x1b\\"

	k := newKittySession(t, true)
	k.write(claudeImage(3, 2))

	has := asks
	has.GraphicsFrom = k.screen(asks).GraphicsNext

	for _, c := range []struct{ name, command, want string }{
		{"the same size", "a=p,U=1,q=2,i=2006630,c=3,r=2,p=1", ""},
		{"an unknown id", "a=p,U=1,q=2,i=5,c=6,r=4,p=1", ""},
		{"no size", "a=p,U=1,q=2,i=2006630,p=1", ""},
		{"at the cursor", "a=p,q=2,i=2006630,c=6,r=4,p=1", ""},
		{"another size", "a=p,U=1,q=2,i=2006630,c=6,r=4,p=1", resized},
	} {
		k.write("\x1b_G" + c.command + "\x1b\\")

		if got := k.screen(has).Graphics; got != c.want {
			t.Errorf("%s: the client is sent %q, want %q", c.name, got, c.want)
		}
	}

	const whole = "\x1b_Ga=T,U=1,q=2,i=33554448,p=1,c=6,r=4,f=100,m=1;AAAA\x1b\\\x1b_Gm=0;BBBB\x1b\\"

	if got := k.screen(asks).Graphics; got != whole {
		t.Errorf("a client that comes later is sent %q, want %q", got, whole)
	}

	// d=i keeps the image for a later a=p, d=I does not.
	k.write("\x1b_Ga=d,d=i,i=2006630\x1b\\")
	has.GraphicsFrom = k.screen(asks).GraphicsNext
	k.write("\x1b_Ga=p,U=1,q=2,i=2006630,c=6,r=4,p=1\x1b\\")

	if got := k.screen(has).Graphics; got != whole {
		t.Errorf("an image shown again after d=i is %q, want %q", got, whole)
	}

	k.write("\x1b_Ga=d,d=I,i=2006630\x1b\\")
	has.GraphicsFrom = k.screen(asks).GraphicsNext
	k.write("\x1b_Ga=p,U=1,q=2,i=2006630,c=6,r=4,p=1\x1b\\")

	if got := k.screen(has).Graphics; got != "" {
		t.Errorf("an image deleted with its data is shown again: %q", got)
	}
}

// TestKittyShortCells has an app leave out the row and column a cell takes
// from the one to its left: the client gets each cell in full, since the
// id's third diacritic comes after them.
func TestKittyShortCells(t *testing.T) {
	const bare = string(kitty.Placeholder)

	k := newKittySession(t, true)
	k.write(claudeImage(3, 2) + "\x1b[1;1H\x1b[38;2;30;158;102m")
	k.write(bare + bare + bare + "\r\n" + bare + string(kitty.Diacritic(1)) + bare + bare)
	lines := k.screen(asks).Lines

	for row := range 2 {
		if want := drawn(row, 0) + drawn(row, 1) + drawn(row, 2); !strings.HasPrefix(ansi.Strip(lines[row]), want) {
			t.Errorf("row %d is %q, want it to start with %q", row, lines[row], want)
		}
	}
}

// TestKittyFile has an app name its PNG by path (t=f), as claude does with a
// large one: it goes to the client inline, and no other file does.
func TestKittyFile(t *testing.T) {
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewGray(image.Rect(0, 0, 30, 40))); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	name := filepath.Join(dir, "picture.png")
	mustWrite(t, name, picture.String())
	mustWrite(t, filepath.Join(dir, "notes.txt"), "not a picture")

	huge := filepath.Join(dir, "huge.png")
	mustWrite(t, huge, picture.String())

	if err := os.Truncate(huge, kittyFileMax+1); err != nil {
		t.Fatal(err)
	}

	t.Chdir(dir)

	inline := "\x1b_Ga=T,U=1,q=2,i=33554448,p=1,c=3,r=2,f=100,m=0;" + base64.StdEncoding.EncodeToString(picture.Bytes()) + "\x1b\\"

	for _, c := range []struct{ name, format, path, want string }{
		{"a PNG", "100", name, inline},
		{"pixels", "32", name, ""},
		{"a relative path", "100", "picture.png", ""},
		{"a directory", "100", dir, ""},
		{"no file", "100", filepath.Join(dir, "gone.png"), ""},
		{"no PNG", "100", filepath.Join(dir, "notes.txt"), ""},
		{"too large", "100", huge, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			k := newKittySession(t, true)
			k.write("\x1b_Ga=T,U=1,q=2,t=f,i=7,f=" + c.format + ";" + base64.StdEncoding.EncodeToString([]byte(c.path)) + "\x1b\\")

			if got := k.screen(asks).Graphics; got != c.want {
				t.Errorf("the client is sent %q, want %q", got, c.want)
			}
		})
	}
}

// TestKittyBlank has a client that draws no images, and session.read, get
// blank cells for them, the first row labeled where the label fits.
func TestKittyBlank(t *testing.T) {
	k := newKittySession(t, true)
	k.write(claudeImage(9, 2) + claudeImage(3, 1) + "end")
	lines := k.screen(proto.ScreenParams{}).Lines

	if got, want := lines[0], "\x1b[39m[image]  "; !strings.Contains(got, want) {
		t.Errorf("the first row is %q, want %q in it: the cells' color is an id", got, want)
	}

	for row, want := range []string{"[image]", "", "", "end"} {
		if got := strings.TrimRight(ansi.Strip(lines[row]), " "); got != want {
			t.Errorf("row %d is %q, want %q", row, got, want)
		}
	}

	if got, want := k.text(false, 0), "[image]"; !strings.HasPrefix(got, want) || strings.ContainsRune(got, kitty.Placeholder) {
		t.Errorf("the screen reads %q as text, want it to start with %q", got, want)
	}

	var row strings.Builder
	for col := range 8 {
		row.WriteString(placeholder(0, col))
	}

	if got, want := kittyBlank("a"+row.String()+row.String()+"b", kittyLabel), "a[image] [image] b"; got != want {
		t.Errorf("two images side by side are %q, want %q", got, want)
	}
}

// TestKittyViewKeepsIdle has a client look at an image over claude's idle
// prompt: the ids its cells get are no text of a turn, so the redraw of the
// footer after it is no work.
func TestKittyViewKeepsIdle(t *testing.T) {
	k := newKittySession(t, true)
	k.program, k.status = "claude", "idle"
	at := time.Now()

	draw := func(output string) {
		at = at.Add(time.Minute)
		k.lastOutput = at
		k.write(output)

		k.exited = false
		k.tick(at)
		k.exited = true // no process for screen to ask
	}

	draw(claudeImage(3, 1) + "\r\n────\r\n❯ \r\n────\r\n← 2 agents")
	k.screen(asks)
	draw("\r← 1 agent ")

	if k.status != "idle" {
		t.Errorf("the session is %s after a client looked at its image, want idle", k.status)
	}
}

// FuzzKittyBlank: whatever cells an app writes, none is left a placeholder
// and the text around them stays in its column.
func FuzzKittyBlank(f *testing.F) {
	f.Add("a" + placeholder(0, 0) + placeholder(0, 1) + "b")
	f.Add(strings.Repeat(string(kitty.Placeholder), 9) + placeholder(0, 0) + "\u0305\n" + placeholder(1, 0))

	columns := func(text string) int {
		n := 0

		for _, r := range text {
			if !unicode.Is(unicode.Mn, r) {
				n++
			}
		}

		return n
	}

	f.Fuzz(func(t *testing.T, text string) {
		got := kittyBlank(text, kittyLabel)
		if strings.ContainsRune(got, kitty.Placeholder) || columns(got) != columns(text) {
			t.Fatalf("%q comes to %q", text, got)
		}
	})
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

	if scr := k.screen(asks); strings.ContainsRune(strings.Join(scr.Lines, ""), kitty.Placeholder) {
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

		if scr := k.screen(asks); scr.Graphics != "" {
			t.Errorf("%q reaches the client's terminal as %q", command, scr.Graphics)
		}
	}

	k.write("\x1b_Ga=T,f=32\x07,o=z\x07,s=30,v=40,q=2;AAAA\x1b\\")

	scr := k.screen(asks)
	if want := "\x1b_Ga=T,U=1,q=2,i=33554448,p=1,c=3,r=2,f=0,s=30,v=40,m=0;AAAA\x1b\\"; scr.Graphics != want {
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
