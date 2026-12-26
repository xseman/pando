package ui

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

var (
	red, green, blue = color.RGBA{R: 255, A: 255}, color.RGBA{G: 255, A: 255}, color.RGBA{B: 255, A: 255}
	gifColors        = color.Palette{color.RGBA{}, red, green, blue}
)

// gifFile is a 4×1 GIF: red, then a pixel each of its own disposal.
func gifFile(tb testing.TB) string {
	tb.Helper()

	dot := func(x0, x1 int, index uint8) *image.Paletted {
		frame := image.NewPaletted(image.Rect(x0, 0, x1, 1), gifColors)
		for i := range frame.Pix {
			frame.Pix[i] = index
		}

		return frame
	}

	var b bytes.Buffer

	err := gif.EncodeAll(&b, &gif.GIF{
		Image:    []*image.Paletted{dot(0, 4, 1), dot(1, 2, 3), dot(2, 3, 3), dot(3, 4, 2)},
		Delay:    []int{0, 5, 1, 2},
		Disposal: []byte{gif.DisposalNone, gif.DisposalPrevious, gif.DisposalBackground, gif.DisposalNone},
	})
	if err != nil {
		tb.Fatal(err)
	}

	return b.String()
}

// TestGIFPictures: a GIF's frames are laid one over another as their disposal
// says, shown as long as a browser shows them, and start over on nothing.
func TestGIFPictures(t *testing.T) {
	var none color.RGBA

	want := []struct {
		row   [4]color.RGBA
		shows time.Duration
	}{
		{[4]color.RGBA{red, red, red, red}, 100 * time.Millisecond},
		{[4]color.RGBA{red, blue, red, red}, 50 * time.Millisecond},
		{[4]color.RGBA{red, red, blue, red}, 100 * time.Millisecond},
		{[4]color.RGBA{red, red, none, green}, 20 * time.Millisecond},
	}

	n := 0

	for pic, shows := range pictures("a.gif", []byte(gifFile(t)), image.Pt(100, 100)) {
		var row [4]color.RGBA
		for x := range row {
			row[x] = pic.RGBAAt(x, 0)
		}

		if w := want[n%len(want)]; row != w.row || shows != w.shows {
			t.Fatalf("picture %d is %v for %v, want %v for %v", n, row, shows, w.row, w.shows)
		}

		n++
		if n == 2*len(want)+1 {
			return
		}
	}

	t.Fatalf("the GIF ends after %d pictures", n)
}

// TestPicturesOfWhatMoves: one frame is a still image, as is one whose canvas
// takes too much memory; an APNG is told from a PNG by its frames.
func TestPicturesOfWhatMoves(t *testing.T) {
	var one, still bytes.Buffer
	if err := gif.Encode(&one, image.NewPaletted(image.Rect(0, 0, 4, 1), gifColors), nil); err != nil {
		t.Fatal(err)
	}

	if err := png.Encode(&still, image.NewRGBA(image.Rect(0, 0, 4, 1))); err != nil {
		t.Fatal(err)
	}

	large := []byte(gifFile(t))
	copy(large[6:10], "\xff\xff\xff\xff")

	animated := func(frames uint32) []byte { // IHDR ends at byte 33
		control := binary.BigEndian.AppendUint32([]byte("\x00\x00\x00\x08acTL"), frames)
		return bytes.Join([][]byte{still.Bytes()[:33], control, still.Bytes()[33:]}, make([]byte, 0))
	}

	for name, tt := range map[string]struct {
		path  string
		data  []byte
		moves bool
	}{
		"GIF":               {"a.gif", []byte(gifFile(t)), true},
		"GIF of one frame":  {"a.gif", one.Bytes(), false},
		"large GIF":         {"a.gif", large, false},
		"PNG":               {"a.png", still.Bytes(), false},
		"APNG":              {"a.png", animated(2), true},
		"APNG of one frame": {"a.png", animated(1), false},
		"video":             {"A.MP4", nil, true},
		"TypeScript":        {"a.ts", []byte("let a = 1"), false},
	} {
		if moves := pictures(tt.path, tt.data, image.Pt(100, 100)) != nil; moves != tt.moves {
			t.Errorf("%s: moves %v, want %v", name, moves, tt.moves)
		}
	}
}

// TestGIFOnItsCanvas: the first picture of a GIF whose frame is smaller than
// its canvas is the whole canvas, one that moves or not: the cells are counted
// from it, and the next picture lies in the same place.
func TestGIFOnItsCanvas(t *testing.T) {
	dot := image.NewPaletted(image.Rect(20, 10, 40, 30), gifColors)
	for i := range dot.Pix {
		dot.Pix[i] = 1
	}

	for name, frames := range map[string]int{"still.gif": 1, "moving.gif": 2} {
		file := gif.GIF{Config: image.Config{ColorModel: gifColors, Width: 80, Height: 60}}
		for range frames {
			file.Image, file.Delay = append(file.Image, dot), append(file.Delay, 10)
		}

		var b bytes.Buffer
		if err := gif.EncodeAll(&b, &file); err != nil {
			t.Fatal(err)
		}

		r := newScreenRig(t, testModelSized(t, 100, 30), name, b.String(), false)
		if len(r.stills) != 1 || r.m.pv.img.pixels != image.Pt(80, 60) {
			t.Fatalf("%s: %d stills of %v, want one of the canvas", name, len(r.stills), r.m.pv.img.pixels)
		}

		_, payload, _ := strings.Cut(r.stills[0], ";")

		sent, err := png.Decode(base64.NewDecoder(base64.StdEncoding, strings.NewReader(strings.TrimSuffix(payload, "\x1b\\"))))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		_, _, _, around := sent.At(0, 0).RGBA()
		if at := color.RGBAModel.Convert(sent.At(20, 10)); sent.Bounds() != image.Rect(0, 0, 80, 60) || around != 0 || at != red {
			t.Errorf("%s is sent as %v, %v where its frame starts and alpha %d around", name, sent.Bounds(), at, around)
		}
	}
}

// FuzzGIFParts holds the splitter to image/gif: a GIF that decodes has as many
// parts as frames, and each part decodes alone to its frame.
func FuzzGIFParts(f *testing.F) {
	file := gifFile(f)
	at := 13 + gifPalette(file[10])

	f.Add([]byte(file))
	f.Add([]byte(file[:at] + "!\xfe\x03abc\x00!\x01\x0c0123456789ab\x02hi\x00!\xff\x0bNETSCAPE2.0\x03\x01\x00\x00\x00" + file[at:]))
	f.Add([]byte(file[:at] + "!\xff\x00\x02ab\x00!\xf9\x04\x05\x01\x00\x07\x00!\xf9\x04\x00\x02\x00\x00\x00" + file[at:]))

	f.Fuzz(func(t *testing.T, data []byte) {
		config, err := gif.DecodeConfig(bytes.NewReader(data))
		if err != nil || config.Width*config.Height > 1<<16 { // each frame may take as much
			return
		}

		whole, err := gif.DecodeAll(bytes.NewReader(data))
		head, frames := gifParts(data)
		n := 0

		for part := range frames {
			if err != nil { // only that it ends
				continue
			}

			if n == len(whole.Image) {
				t.Fatalf("more parts than the %d frames", n)
			}

			one, err := gif.DecodeAll(io.MultiReader(bytes.NewReader(head), bytes.NewReader(part), strings.NewReader(";")))
			if err != nil || len(one.Image) != 1 {
				t.Fatalf("part %d is no GIF of one frame: %v", n, err)
			}

			if !reflect.DeepEqual(one.Image[0], whole.Image[n]) || one.Delay[0] != whole.Delay[n] {
				t.Fatalf("part %d is not frame %d", n, n)
			}

			// image/gif hands a frame's disposal on to one that names none,
			// though it is, as the delay it clears, for one frame alone.
			handedOn := n > 0 && one.Disposal[0] == 0 && whole.Disposal[n] == whole.Disposal[n-1]
			if one.Disposal[0] != whole.Disposal[n] && !handedOn {
				t.Fatalf("part %d is disposed of by %d, frame %d by %d", n, one.Disposal[0], n, whole.Disposal[n])
			}

			n++
		}

		if err == nil && n != len(whole.Image) {
			t.Fatalf("%d parts of %d frames", n, len(whole.Image))
		}
	})
}

// screenRig is a model and the terminal it runs in, which reads each picture
// from its file and deletes it.
type screenRig struct {
	m      *Model
	next   tea.Cmd  // what the player does next
	stills []string // the commands that sent a PNG
	drawn  []string // the pixels of the pictures read from files
}

// newScreenRig opens file name with text in a terminal that draws images, and
// reads them from files if it is on this machine.
func newScreenRig(t *testing.T, m *Model, name, text string, here bool) *screenRig {
	t.Helper()
	t.Setenv("TMUX", "")
	t.Setenv("TMPDIR", t.TempDir())

	r := &screenRig{m: m}
	m.kitty.on, m.kitty.file, m.kitty.cell = true, here, [2]int{10, 20}

	path := filepath.Join(m.ws, name)
	mustWrite(t, path, text)
	r.run(t, m.openFileAt(path, 0, 0, 0, false))

	return r
}

// run runs cmd and hands Update what it brings, but for a player's next step,
// which waits in next.
func (r *screenRig) run(t *testing.T, cmd tea.Cmd) {
	t.Helper()

	if cmd == nil {
		return
	}

	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			r.run(t, c)
		}

	case tea.RawMsg:
		command := fmt.Sprint(msg.Msg)
		control, payload, _ := strings.Cut(command, ";")

		if strings.HasSuffix(control, ",t=t") {
			name, _ := base64.StdEncoding.DecodeString(strings.TrimSuffix(payload, "\x1b\\"))
			payload = mustRead(t, string(name))
			mustRemove(t, string(name))
		}

		switch {
		case strings.Contains(control, "f=100"):
			r.stills = append(r.stills, command)
		case strings.Contains(control, "f=32"):
			r.drawn = append(r.drawn, payload)
		}

	case previewMsg, imageMsg:
		_, cmd := r.m.Update(msg)
		r.run(t, cmd)

	case playMsg:
		_, r.next = r.m.Update(msg)
	}
}

// play lets the player go on n times and returns the pictures it drew.
func (r *screenRig) play(t *testing.T, n int) []string {
	t.Helper()

	r.drawn = nil

	for range n {
		next := r.next
		r.next = nil
		r.run(t, next)
	}

	return r.drawn
}

// fakeFFmpeg puts an ffmpeg first in PATH that writes 4×2 pictures, whose
// pixels are blanks, exclamation marks twice and newlines, on and on. It
// returns what reads its process, 0 before it ran.
func fakeFFmpeg(t *testing.T) (process func() int) {
	t.Helper()

	bin := t.TempDir()
	pid := filepath.Join(bin, "pid")

	script := "#!/bin/sh\necho $$ > " + pid + "\nn='\n'\nn=$n$n$n$n$n$n$n$n\n" +
		"head='P7\\nWIDTH 4\\nHEIGHT 2\\nDEPTH 4\\nMAXVAL 255\\nTUPLTYPE RGB_ALPHA\\nENDHDR\\n%s'\n" +
		"while :; do for p in '" + strings.Repeat(" ", 32) + "' " + strings.Repeat("!", 32) + " " + strings.Repeat("!", 32) + " \"$n$n$n$n\"; do\n" +
		"printf \"$head\" \"$p\" || exit\ndone; done\n"
	mustWrite(t, filepath.Join(bin, "ffmpeg"), script)

	if err := os.Chmod(filepath.Join(bin, "ffmpeg"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	return func() int {
		text, _ := os.ReadFile(pid) // none yet
		n, _ := strconv.Atoi(strings.TrimSpace(string(text)))

		return n
	}
}

// alive reports process pid there, a zombie too.
func alive(pid int) bool {
	p, err := os.FindProcess(pid)
	return err == nil && p.Signal(syscall.Signal(0)) == nil
}

const video = "\x00\x00\x00\x18ftypmp42\x00"

// TestPlayVideo: a video shows its first picture as an image does, then each
// that differs from a file, as its RGBA pixels; space pauses it, and closing
// its tab ends ffmpeg.
func TestPlayVideo(t *testing.T) {
	process := fakeFFmpeg(t)
	r := newScreenRig(t, testModelSized(t, 100, 30), "clip.mp4", video, true)
	m := r.m

	if len(r.stills) != 1 || m.pv.img.pixels != image.Pt(4, 2) || m.pv.img.play == nil {
		t.Fatalf("%d stills sent, the image %+v, want the first picture", len(r.stills), m.pv.img)
	}

	m.focus = onMain

	if out := checkWidths(t, m); !strings.Contains(out, "MP4 video") || !strings.Contains(out, " o  space pause") {
		t.Fatalf("the card of a video that plays:\n%s", out)
	}

	marks, newlines := strings.Repeat("!", 32), strings.Repeat("\n", 32)
	if got := r.play(t, 3); !reflect.DeepEqual(got, []string{marks, newlines}) {
		t.Fatalf("three steps draw %q, want the two pictures that differ", got)
	}

	m.Update(playMsg{from: m.pv.img.play})

	if m.due != (frameChange{}) {
		t.Errorf("a picture draws the frame anew: %+v", m.due)
	}

	press(m, "space")

	if out := checkWidths(t, m); !strings.Contains(out, " o  space play") {
		t.Fatalf("the card of a paused video:\n%s", out)
	}

	r.play(t, 2) // the picture under way

	if got := r.play(t, 2); got != nil {
		t.Fatalf("a paused video draws %q", got)
	}

	press(m, "space")

	if got := r.play(t, 5); len(got) == 0 {
		t.Fatal("space does not bring it on again")
	}

	if !alive(process()) {
		t.Fatal("ffmpeg is gone while its video plays")
	}

	press(m, "ctrl+w")
	r.play(t, 3)

	if r.next != nil || alive(process()) {
		t.Fatalf("the tab closed: a step is due %v, ffmpeg runs %v", r.next != nil, alive(process()))
	}

	if left, err := os.ReadDir(os.TempDir()); err != nil || len(left) > 0 {
		t.Fatalf("pictures left over: %v (%v)", left, err)
	}
}

// TestPlayVideoOverSSH: a terminal that reads no files keeps the first
// picture, and ffmpeg ends; so does one whose video comes to an editor that
// left.
func TestPlayVideoOverSSH(t *testing.T) {
	process := fakeFFmpeg(t)
	r := newScreenRig(t, testModelSized(t, 100, 30), "clip.mp4", video, false)

	if len(r.stills) != 1 || r.drawn != nil || r.next != nil || r.m.pv.img.play != nil || alive(process()) {
		t.Fatalf("%d stills, pictures %q, the image %+v, ffmpeg runs %v", len(r.stills), r.drawn, r.m.pv.img, alive(process()))
	}

	if out := checkWidths(t, r.m); strings.Contains(out, "space") {
		t.Fatalf("a video that stands still names the key that pauses it:\n%s", out)
	}

	r.m.focus, r.m.pv.img = onMain, fileImage{}
	late := r.m.pv.showImage(r.m)
	press(r.m, "ctrl+w")
	r.run(t, late)

	if len(r.stills) != 1 || alive(process()) {
		t.Fatalf("a video that comes late: %d stills, ffmpeg runs %v", len(r.stills), alive(process()))
	}
}

// TestVideoWithoutFFmpeg leaves the card, and does not look for ffmpeg again
// each time the card loads.
func TestVideoWithoutFFmpeg(t *testing.T) {
	m := testModelSized(t, 100, 30)
	t.Setenv("PATH", t.TempDir())

	r := newScreenRig(t, m, "clip.mp4", video, true)

	if out := checkWidths(t, m); len(r.stills) != 0 || !strings.Contains(out, "through ffmpeg") || strings.Contains(out, "space") {
		t.Fatalf("%d stills, the card:\n%s", len(r.stills), out)
	}

	if m.pv.showImage(m) != nil {
		t.Error("the card asks for the video again")
	}
}

// TestPlayOffScreen: a GIF stands while its group is hidden or a session is in
// front of it, and goes on after.
func TestPlayOffScreen(t *testing.T) {
	m := groupsModel(t)
	press(m, `ctrl+\`)

	r := newScreenRig(t, m, "a.gif", gifFile(t), true)
	left, right := m.grid.leaves()[0], m.grid.leaves()[1]

	plays := func(how string, want bool) {
		t.Helper()
		r.play(t, 2) // what was under way, or the last look at it standing

		if got := len(r.play(t, 2)) > 0; got != want {
			t.Fatalf("%s: plays %v, want %v", how, got, want)
		}
	}

	plays("in front", true)

	m.focusGroup(left)
	plays("beside the active group", true)

	m.toggleMaxGroup()
	plays("behind a maximized group", false)

	m.toggleMaxGroup()
	plays("the split back", true)

	m.focusGroup(right)
	m.sess, m.preview = "s1", false

	plays("behind a session", false)

	m.preview = true

	plays("over the session again", true)
}

// A GIF cut short in its first frame has no picture: reading it ends.
func TestCutGIF(t *testing.T) {
	var b bytes.Buffer
	if err := gif.Encode(&b, image.NewPaletted(image.Rect(0, 0, 60, 40), gifColors), nil); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)

	go func() {
		_, _, err := stillImage(b.Bytes()[:b.Len()-3])
		done <- err
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a picture of a GIF without one")
		}

	case <-time.After(5 * time.Second):
		t.Fatal("reading it never ends")
	}
}
