package ui

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"

	"github.com/xseman/pando/internal/proto"
)

const (
	// kittyProbe is the id of the query that asks the terminal whether it
	// draws kitty images, kittyFileProbe of the one that asks whether it reads
	// them from a file, and kittyZoomProbe of the image that finds out whether
	// it places one relative to another; their answers name them.
	kittyProbe     = 31
	kittyFileProbe = 32
	kittyZoomProbe = fileImageHigh<<24 | 14
	// kittyFileKeep is how long an image file waits for the terminal to read
	// and delete it: one it never reads (a tmux pane out of view drops the
	// command) goes after it, so the files cannot fill the temporary
	// directory.
	kittyFileKeep = 5 * time.Second
	// kittyAnswerWait is how long after a query keys may be its answer, see
	// typedAnswer.
	kittyAnswerWait = 5 * time.Second
	// passthroughMax bounds one tmux passthrough, well under tmux's
	// input-buffer-size (1 MiB by default), past which tmux drops it.
	passthroughMax = 256 << 10
	// fileImageHigh is the high byte of the ids an image file the editor
	// shows gets, which a third diacritic names: a session's images (16 to
	// 255) have none, so the two never take each other's id.
	fileImageHigh = 1
	// maxImageBytes caps an image file the editor draws: past it the
	// terminal takes seconds to read the commands.
	maxImageBytes = 32 << 20
	// maxStillPixels caps the pixels of a still image the editor decodes, 134
	// million: a GIF of a few MB can hold ones that take gigabytes. fitsMemory
	// is no cap for it: at 8 million it would refuse a photo from a phone,
	// which has 12 to 108.
	maxStillPixels = 1 << 27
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
	on    bool              // the terminal answered the query: it draws kitty images
	file  bool              // it reads an image from a temporary file of this machine too (t=t)
	zooms bool              // it places an image relative to another, which imageBox zooms by
	probe string            // the file the query for file names, until it answers
	sent  []sentFile        // the image files written for it, until it surely read them
	cell  [2]int            // its cell in pixels, once it said
	from  map[string]int    // the Screen.GraphicsNext drawn up to, by session
	files int               // the image files sent, whose count picks the next one's id
	own   map[int]fileImage // the images of sessions with the cells each takes there, by id
	boxed boxImage          // the image of the box over the screen, zero for none
	asked time.Time         // the last query
	typed string            // the answer tmux is typing out, see typedAnswer
}

// ask asks the terminal whether it draws kitty images and how many pixels
// its cell has; the answers are a uv.KittyGraphicsEvent and a
// uv.CellSizeEvent. tmux answers for the cell itself.
func (k *kittyOut) ask() tea.Cmd {
	k.asked = time.Now()

	return tea.Raw(passthrough("\x1b_Gi=31,a=q,t=d,f=24,s=1,v=1;AAAA\x1b\\") + "\x1b[16t")
}

// askMore asks a terminal that just said it draws kitty images whether it
// reads one from a temporary file as well (one on this machine does, one over
// SSH finds no such file), and whether it places one relative to another. One
// that does misses the parent the probe names, an older one looks for none and
// shows the probe, which nobody sees, until the last command. The answers are
// uv.KittyGraphicsEvents too. It asks anew with each resize, as ask does: a
// tmux client of another machine that attaches resizes the TUI.
func (k *kittyOut) askMore(msg tea.Msg) tea.Cmd {
	event, ok := msg.(uv.KittyGraphicsEvent)
	if !ok || event.Options.ID != kittyProbe || string(event.Payload) != "OK" || k.probe != "" { // one query at a time
		return nil
	}

	path, err := writeImageFile([]byte{0, 0, 0}) // one pixel, f=24
	if err != nil {
		return nil
	}

	k.probe, k.asked = path, time.Now()
	reads := fmt.Sprintf("\x1b_Gi=%d,a=q,t=t,f=24,s=1,v=1;%s\x1b\\", kittyFileProbe, base64.StdEncoding.EncodeToString([]byte(path)))
	places := fmt.Sprintf("\x1b_Ga=p,i=%d,P=%d,Q=1,C=1\x1b\\\x1b_Ga=d,d=I,q=2,i=%d\x1b\\", kittyZoomProbe, math.MaxInt32, kittyZoomProbe)

	return tea.Raw(passthrough(reads + pixelCommand(kittyZoomProbe) + places))
}

// pixelCommand gives the terminal an image of one clear pixel, as id.
func pixelCommand(id int) string {
	return fmt.Sprintf("\x1b_Ga=t,q=2,i=%d,f=32,s=1,v=1;AAAAAA==\x1b\\", id)
}

// typedAnswer takes the keys tmux with extended keys makes of an answer that
// comes after the first frame: ⌥_, the answer's text, ⌥\. The last one gives
// the event the answer is without tmux; the others, true alone.
//
// shortcut: ⌥_ pressed right after a start or a resize is lost, replay it if
// that is missed.
func (k *kittyOut) typedAnswer(key tea.KeyPressMsg) (tea.Msg, bool) {
	s := key.String()

	switch {
	case time.Since(k.asked) > kittyAnswerWait:
		k.typed = ""
		return nil, false

	case s == "alt+_":
		k.typed = "_"
		return nil, true

	case k.typed == "":
		return nil, false

	case s == "alt+\\":
		id, payload, _ := strings.Cut(strings.TrimPrefix(k.typed, "_Gi="), ";")
		k.typed = ""

		n, _ := strconv.Atoi(id) // 0, no query's id, when it is no answer

		return uv.KittyGraphicsEvent{Options: kitty.Options{ID: n}, Payload: []byte(payload)}, true

	case key.Text == "" || !strings.HasPrefix(k.typed+key.Text, "_G"): // the user's own
		k.typed = ""
		return nil, false
	}

	k.typed += key.Text

	return nil, true
}

// forgetProbe removes the file query's file: the terminal deleted it if it
// read it, else it is left over.
func (k *kittyOut) forgetProbe() {
	if k.probe != "" {
		_ = os.Remove(k.probe) // gone once the terminal read it
	}

	k.probe = ""
}

// answered takes the terminal's answer to ask, true when it changed what the
// TUI asks of a session.
func (k *kittyOut) answered(msg tea.Msg) bool {
	switch msg := msg.(type) {
	case uv.KittyGraphicsEvent:
		switch msg.Options.ID {
		case kittyProbe:
			k.on = k.on || string(msg.Payload) == "OK"
		case kittyFileProbe:
			k.file = string(msg.Payload) == "OK"
			k.forgetProbe()

		case kittyZoomProbe:
			k.zooms = strings.HasPrefix(string(msg.Payload), "ENOPARENT")
		}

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

	if !kittyOnly(commands) {
		return nil
	}

	return tea.Raw(k.write(commands + k.noteSizes(commands)))
}

// kittyOnly reports commands as a daemon makes them, whole kitty commands with
// the image in them and nothing else. A session's come from its host, and go to
// the terminal as they are: one with a t= has it open a file here.
func kittyOnly(commands string) bool {
	for command := range strings.SplitAfterSeq(commands, "\x1b\\") {
		if command == "" {
			continue
		}

		if !strings.HasPrefix(command, "\x1b_G") || command[asciiEnd(command, len("\x1b_G")):] != "\x1b\\" {
			return false
		}

		keys, _, _ := strings.Cut(command[len("\x1b_G"):], ";")
		for key := range strings.SplitSeq(keys, ",") {
			if k, v, _ := strings.Cut(key, "="); strings.TrimSpace(k) == "t" && v != "d" {
				return false
			}
		}
	}

	return true
}

// write is kitty commands as the terminal gets them: each image from a file
// where it reads one, through tmux in as few passthroughs as fit.
func (k *kittyOut) write(commands string) string {
	if k.file {
		commands = k.viaFiles(commands)
	}

	return passthrough(commands)
}

// sentFile is an image file written for the terminal, and when.
type sentFile struct {
	path string
	at   time.Time
}

// viaFiles has the terminal read each image commands send from a temporary
// file (t=t), which it deletes once read, in place of the payload in the
// commands: a frame of a browser is ~100 KB of base64 inline, which every
// layer on the way (tmux, the terminal's parser) handles byte by byte, and
// ~100 bytes this way, as the terminal gets it from terminal-browser with no
// pando between. A command that sends no image, and an image whose file is
// not written, go as they came.
func (k *kittyOut) viaFiles(commands string) string {
	k.forgetSent(time.Now().Add(-kittyFileKeep))

	var out, inline, payload strings.Builder

	keys := ""

	for command := range strings.SplitAfterSeq(commands, "\x1b\\") {
		body := strings.TrimSuffix(strings.TrimPrefix(command, "\x1b_G"), "\x1b\\")
		control, data, _ := strings.Cut(body, ";")
		fields := strings.Split(control, ",")

		if keys == "" && !slices.Contains(fields, "a=T") {
			out.WriteString(command)

			continue
		}

		if keys == "" {
			keys = control
		}

		inline.WriteString(command)
		payload.WriteString(data)

		if slices.Contains(fields, "m=1") { // more chunks follow
			continue
		}

		out.WriteString(k.viaFile(keys, payload.String(), inline.String()))
		keys = ""

		inline.Reset()
		payload.Reset()
	}

	out.WriteString(inline.String()) // an image whose last chunk did not come

	return out.String()
}

// viaFile is the command that has the terminal read an image of the keys
// from a file holding the payload, base64 in the commands inline, which it
// falls back to.
func (k *kittyOut) viaFile(keys, payload, inline string) string {
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return inline
	}

	path, err := writeImageFile(data)
	if err != nil {
		return inline
	}

	k.sent = append(k.sent, sentFile{path, time.Now()})
	fields := slices.DeleteFunc(strings.Split(keys, ","), func(field string) bool { return strings.HasPrefix(field, "m=") })
	name := base64.StdEncoding.EncodeToString([]byte(path))

	return "\x1b_G" + strings.Join(append(fields, "t=t"), ",") + ";" + name + "\x1b\\"
}

// forgetSent removes the image files written before cutoff: the terminal
// deleted those it read.
func (k *kittyOut) forgetSent(cutoff time.Time) {
	kept := k.sent[:0]

	for _, file := range k.sent {
		if file.at.After(cutoff) {
			kept = append(kept, file)

			continue
		}

		_ = os.Remove(file.path) // gone once the terminal read it
	}

	k.sent = kept
}

// writeImageFile writes data to a new temporary file a terminal reads an
// image from and deletes (t=t): kitty and Ghostty take one only in a
// temporary directory and with tty-graphics-protocol in its name.
func writeImageFile(data []byte) (string, error) {
	f, err := os.CreateTemp("", "pando-tty-graphics-protocol-*")
	if err != nil {
		return "", err
	}

	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}

	if err != nil {
		_ = os.Remove(f.Name()) // half written: no terminal gets its name

		return "", err
	}

	return f.Name(), nil
}

// passthrough wraps kitty commands for the terminal tmux runs in, as many in
// one passthrough as passthroughMax lets: tmux resets the terminal's cursor
// and mouse modes after each, outside a synchronized update, which shows as
// flicker hundreds of times a second when every 4 KB chunk of a frame came
// in its own. It needs tmux's allow-passthrough on, and passes the
// placeholder cells on as text.
func passthrough(commands string) string {
	if os.Getenv("TMUX") == "" {
		return commands
	}

	var wrapped, group strings.Builder

	flush := func() {
		if group.Len() > 0 {
			wrapped.WriteString("\x1bPtmux;" + group.String() + "\x1b\\")
			group.Reset()
		}
	}

	for command := range strings.SplitAfterSeq(commands, "\x1b\\") {
		escaped := strings.ReplaceAll(command, "\x1b", "\x1b\x1b")
		if group.Len()+len(escaped) > passthroughMax {
			flush()
		}

		group.WriteString(escaped)
	}

	flush()

	return wrapped.String()
}

// fileImage is an image file the editor has the terminal draw: its id there,
// its size in pixels and the cells it fills, which the terminal fits the
// image into; no cells until it is read.
type fileImage struct {
	id         int
	pixels     image.Point
	cols, rows int
	play       *playback // what moves it, nil for a still one
}

// imageMsg brings the commands that give the terminal image img.
type imageMsg struct {
	img      fileImage
	commands string
}

// image reads image or video file path into the commands that draw it, or the
// first picture of one that moves, as image id in at most w by h cells; screen
// is the cells it can be enlarged to. It is nil when the terminal draws no
// images or the editor has no room. A file that is no image, or past
// maxImageBytes, and a host's video come to nothing.
func (k *kittyOut) image(path string, id, w, h int, screen box) tea.Cmd {
	if !k.on || k.cell[0] <= 0 || k.cell[1] <= 0 || w <= 0 || h <= 0 || onHost(path) && isVideo(path) {
		return nil
	}

	cell := k.cell
	room := image.Pt(min(screen.w*cell[0], maxVideoSide), min(screen.h*cell[1], maxVideoSide))

	return func() tea.Msg {
		var (
			data  []byte
			first *image.RGBA
			err   error
		)

		if !isVideo(path) {
			if data, err = imageData(path); err != nil {
				return nil
			}
		}

		img := fileImage{id: id}

		if moving := pictures(path, data, room); moving != nil {
			img.play, first = startPlayback(moving)
		}

		if img.play != nil {
			img.pixels = first.Rect.Size()
			data, err = encodePNG((*image.NRGBA)(first)) // its alpha is straight
		} else {
			img.pixels, data, err = stillImage(data)
		}

		if err != nil {
			return nil
		}

		img.cols, img.rows = fitImage(img.pixels, cell, w, h)

		return imageMsg{img: img, commands: kittyTransmit(img, data)}
	}
}

// imageData is image file path's content, a host's read over ssh into memory
// alone: fs.read gives only a file's head. One past maxImageBytes is an error,
// told before any of it is sent.
func imageData(path string) ([]byte, error) {
	if host, file := proto.SplitHost(path); host != "" {
		file = proto.Quote(file)

		return proto.SSH(host, fmt.Sprintf("[ $(wc -c < %s) -le %d ] && cat < %s", file, maxImageBytes, file)).Output()
	}

	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}

	if st.Size() > maxImageBytes {
		return nil, fmt.Errorf("%s is over %s", path, fileSize(maxImageBytes))
	}

	return os.ReadFile(path)
}

// stillImage is an image file's content as PNG, the one compressed format
// kitty reads (f=100), and its size in pixels. A GIF is its first frame where
// it lies on the canvas, or alone when the canvas is too large.
func stillImage(data []byte) (image.Point, []byte, error) {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return image.Point{}, nil, err
	}

	if format == "png" {
		return image.Pt(config.Width, config.Height), data, nil
	}

	if config.Width*config.Height > maxStillPixels {
		return image.Point{}, nil, fmt.Errorf("%d by %d pixels are too many to decode", config.Width, config.Height)
	}

	if format == "gif" && fitsMemory(config) {
		for first := range gifPictures(data, image.Rect(0, 0, config.Width, config.Height)) {
			data, err = encodePNG(first)

			return first.Rect.Size(), data, err
		}
	}

	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return image.Point{}, nil, err
	}

	data, err = encodePNG(decoded)

	return decoded.Bounds().Size(), data, err
}

// fitsMemory reports an image whose pixels take maxImageBytes at most.
func fitsMemory(config image.Config) bool { return config.Width*config.Height*4 <= maxImageBytes }

func encodePNG(img image.Image) ([]byte, error) {
	var encoded bytes.Buffer

	err := png.Encode(&encoded, img)

	return encoded.Bytes(), err
}

// fitImage is the columns and rows an image of size pixels takes in cells of
// cell pixels: as many as its pixels fill, scaled down to w by h.
func fitImage(pixels image.Point, cell [2]int, w, h int) (cols, rows int) {
	cols = (pixels.X + cell[0] - 1) / cell[0]
	rows = (pixels.Y + cell[1] - 1) / cell[1]

	if cols > w {
		cols, rows = w, max(rows*w/cols, 1)
	}

	if rows > h {
		cols, rows = max(cols*h/rows, 1), h
	}

	return min(cols, placeholderCells), min(rows, placeholderCells)
}

// kittyTransmit is the commands that send PNG data as img, shown through
// placeholder cells (U=1), in chunks of kitty's 4096 bytes. Its placement is
// number 1 (p=1), which placeImage replaces.
func kittyTransmit(img fileImage, data []byte) string {
	var out strings.Builder

	encoded := base64.StdEncoding.EncodeToString(data)

	fmt.Fprintf(&out, "\x1b_Ga=T,U=1,q=2,i=%d,p=1,c=%d,r=%d,f=100,", img.id, img.cols, img.rows)

	for at := 0; at < len(encoded); at += 4096 {
		if at > 0 {
			out.WriteString("\x1b_G")
		}

		end := min(at+4096, len(encoded))
		fmt.Fprintf(&out, "m=%d;%s\x1b\\", b2i(end < len(encoded)), encoded[at:end])
	}

	return out.String()
}

// ink is the color of img's placeholders, the id's low byte.
func (img fileImage) ink() style {
	return plain.Foreground(inkOf(ansi.IndexedColor(img.id & 0xff))) //nolint:gosec // 16 to 255
}

// cells are the placeholder rows that show img, at most w columns and h
// rows of it: the id's low byte as a 256-color foreground, the row, the
// column and the id's high byte as diacritics.
func (img fileImage) cells(w, h int) []string {
	style := img.ink()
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

// cellRuns is cells for an image nothing covers a part of: only the first
// placeholder of a row says which one it is, the terminal counts on from it.
// That is 4 bytes a cell instead of 11: over 8 for each cell of its window
// tmux drops what a frame draws, and for 100 ms the commands after it.
func (img fileImage) cellRuns(w, h int) []string {
	out := img.cells(1, h)
	rest := img.ink().Render(strings.Repeat(string(kitty.Placeholder), min(img.cols, w)-1))

	for i := range out {
		out[i] += rest
	}

	return out
}

// showImage has the terminal draw the image a binary card is about, under
// its button, once per card: the card loads anew every tick, and each try at a
// video is an ffmpeg. Its id is new each time, so an answer that comes late, or
// for another group's editor, is told apart.
func (p *preview) showImage(m *Model) tea.Cmd {
	if !p.bin || p.img.id != 0 || p.kind != pvFile {
		return nil
	}

	id := fileImageHigh<<24 | (16 + (m.kitty.files+1)%240)

	cmd := m.kitty.image(p.path, id, m.pvW()-2, max(m.pvH()-p.imageTop(), 1), box{w: m.w, h: m.h})
	if cmd != nil {
		m.kitty.files++
		p.img.id = id
	}

	return cmd
}

// imageTop is the rows view draws over the image: a blank, the card's lines,
// a blank, the button, a blank.
func (p *preview) imageTop() int { return strings.Count(p.err, "\n") + 5 }

// overImage reports body cell x, y on the image, which a click opens in a box.
func (p *preview) overImage(m *Model, x, y int) bool {
	at := image.Rect(0, 0, p.img.cols, p.img.rows).Add(image.Pt(2, p.imageTop()))

	return p.bin && p.err != "" && image.Pt(x, y).In(at.Intersect(image.Rect(0, 0, m.pvW(), m.pvH())))
}

// placeImage is the command that fits the image to the editor as it is now, ""
// when it fits, or while the box over the screen has it: a picture of one that
// moves then comes in the box's cells.
func (p *preview) placeImage(m *Model) string {
	if !p.bin || p.img.cols == 0 {
		return ""
	}

	if boxed := m.kitty.boxed; boxed.id == p.img.id {
		if boxed.part.Empty() {
			p.img.cols, p.img.rows = boxed.at.w, boxed.at.h
		}

		return ""
	}

	cols, rows := fitImage(p.img.pixels, m.kitty.cell, m.pvW()-2, max(m.pvH()-p.imageTop(), 1))

	if cols == p.img.cols && rows == p.img.rows {
		return ""
	}

	p.img.cols, p.img.rows = cols, rows

	return placeCommand(p.img)
}

// placeImages fits the images on screen to their editors and to the box over
// them, whatever changed their size: a click, the window, a divider.
func (m *Model) placeImages() tea.Cmd {
	if !m.kitty.on || m.kitty.cell[0] <= 0 || m.kitty.cell[1] <= 0 {
		return nil
	}

	commands := m.placeBox()

	m.eachGroup(func() { commands += m.pv.placeImage(m) })

	if commands == "" {
		return nil
	}

	return tea.Raw(m.kitty.write(commands))
}
