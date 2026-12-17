package daemon

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"fmt"
	"image/png"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
)

// Kitty graphics, for an app that draws images in its terminal
// (terminal-browser, icat). The session takes the app's commands out of its
// output: the emulator keeps no images. Where an image goes it sets
// placeholder cells (U+10EEEE, with the image's id as the foreground color
// and the cell's row and column as diacritics), which scroll, clip and get
// overwritten as text does, in the session and in whatever the client draws
// them through. The image itself goes to the client with the screen
// (Screen.Graphics), as the commands that give it to the client's own
// terminal under that id.
//
// An app may set the placeholder cells itself (U=1), naming its image by its
// own id in their true-color foreground; those cells get the client's id
// (kittyPlaced).
//
// ponytail: an image sent inline and shown at once (a=T, t=d) only: not one
// from a file or shared memory, which the query answers no to, nor one sent
// first and placed later (a=t, a=p), nor animation; a part of an image
// (x, y, w, h) shows whole; only a query is answered, not a command that
// shows an image, which an app that sends frames would have to read after
// each. Upgrade when an app that needs one shows up.

const (
	// kittyCommandMax bounds one command, whose payload kitty limits to 4096
	// bytes, and kittyKeep the images a session holds for its clients: past
	// it the oldest go.
	kittyCommandMax = 1 << 20
	kittyKeep       = 64 << 20
	// kittyFirstID and kittyLastID are the ids images get in the client's
	// terminal. A 256-color foreground names one whatever the terminals in
	// between make of true color; the first 16 colors have codes of their own.
	//
	// ponytail: 240 images at a time for the whole daemon, the oldest's cells
	// then show the newest. True-color ids lift that where every terminal on
	// the way passes them.
	kittyFirstID = 16
	kittyLastID  = 255
	// kittyCells is the rows and columns a placeholder can name: kitty's
	// table of diacritics has that many.
	kittyCells = 297
	// kittyFresh is how long after a client asked for a screen with graphics
	// apps are told their images are drawn. The TUI asks every 30 s.
	kittyFresh = time.Minute
)

// kittyStart opens a kitty graphics command: an APC whose body starts with G.
var kittyStart = []byte("\x1b_G")

// kittyViewer is the client that last asked for a screen with graphics: its
// cell in pixels, which apps size their images by, and when it asked. One for
// the process, not a session's: an app asks whether its images are drawn as
// it starts, in a session no client has looked at yet.
var kittyViewer struct {
	sync.Mutex

	cell   [2]int
	at     time.Time
	nextID int
}

// kittySeen records a client that draws images, with its cell in pixels.
func kittySeen(width, height int) {
	if width <= 0 || height <= 0 {
		return
	}

	kittyViewer.Lock()
	defer kittyViewer.Unlock()

	kittyViewer.cell, kittyViewer.at = [2]int{width, height}, time.Now()
}

// kittyCell is the cell of the client that draws images, false when none
// asked lately.
func kittyCell() ([2]int, bool) {
	kittyViewer.Lock()
	defer kittyViewer.Unlock()

	return kittyViewer.cell, time.Since(kittyViewer.at) < kittyFresh
}

// kittyID is the next image id for the client's terminal.
func kittyID() int {
	kittyViewer.Lock()
	defer kittyViewer.Unlock()

	id := kittyFirstID + kittyViewer.nextID
	kittyViewer.nextID = (kittyViewer.nextID + 1) % (kittyLastID - kittyFirstID + 1)

	return id
}

// kittyFilter takes the kitty graphics commands out of a session's output,
// across reads: cvt would drop them, and its parser keeps 64 KiB of a string.
type kittyFilter struct {
	held []byte // the ESC or ESC _ a read ended in, which may open a command
	body []byte // the command a read ended in, so far
	in   bool   // inside a command
	over bool   // which is past kittyCommandMax, and dropped
}

// split hands text the bytes of b outside kitty graphics commands and
// command the body of each command, keys and payload, in the order they came.
// The ESC that ends a command goes on as text with what follows it: an ST
// with no string open does nothing, and any other sequence ends the string
// as it would in a terminal.
func (f *kittyFilter) split(b []byte, text, command func([]byte)) {
	if len(f.held) > 0 {
		b = append(f.held, b...)
		f.held = nil
	}

	for len(b) > 0 {
		if f.in {
			end := bytes.IndexByte(b, ansi.ESC)
			if end < 0 {
				f.keep(b)

				return
			}

			f.keep(b[:end])

			if !f.over {
				command(f.body)
			}

			f.body, f.in, f.over = f.body[:0], false, false
			b = b[end:]
		}

		start := bytes.Index(b, kittyStart)
		if start >= 0 {
			text(b[:start])

			f.in = true
			b = b[start+len(kittyStart):]

			continue
		}

		cut := len(b)
		if bytes.HasSuffix(b, kittyStart[:2]) {
			cut -= 2
		} else if bytes.HasSuffix(b, kittyStart[:1]) {
			cut--
		}

		text(b[:cut])
		f.held = append(f.held, b[cut:]...)

		return
	}
}

func (f *kittyFilter) keep(b []byte) {
	if len(f.body)+len(b) > kittyCommandMax {
		f.over = true

		return
	}

	f.body = append(f.body, b...)
}

// kittyCommand is a command's keys and its payload.
func kittyCommand(body []byte) (map[string]string, []byte) {
	control, payload, _ := bytes.Cut(body, []byte(";"))
	keys := map[string]string{}

	for pair := range strings.SplitSeq(string(control), ",") {
		if key, value, ok := strings.Cut(pair, "="); ok {
			keys[key] = value
		}
	}

	return keys, payload
}

// kittyImages is a session's kitty graphics.
type kittyImages struct {
	filter kittyFilter
	load   *kittyLoad             // the image whose chunks are coming
	images map[string]*kittyImage // the app's images by its id, "#" and the client's id for one it gave none
	placed bool                   // an image came whose cells the app sets itself (U=1)
	seq    int                    // the changes so far: Screen.GraphicsNext
}

// kittyLoad is an image on its way: the keys of its first command and the
// payload of each.
type kittyLoad struct {
	keys   map[string]string
	chunks [][]byte
	size   int
	bad    bool // past kittyKeep, or not base64: dropped
}

// add takes the next chunk of the image. The client's terminal gets the
// payload as written, so it is base64 or the image is dropped: a byte that
// ends a string there would have the rest read as input.
func (l *kittyLoad) add(payload []byte) {
	l.size += len(payload)

	notBase64 := func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '+' && r != '/' && r != '=' || r > unicode.MaxASCII
	}
	if l.bad || l.size > kittyKeep || bytes.ContainsFunc(payload, notBase64) {
		l.bad, l.chunks = true, nil

		return
	}

	l.chunks = append(l.chunks, slices.Clone(payload))
}

// kittyImage is an image as the client's terminal gets it.
type kittyImage struct {
	id   int    // its id there
	seq  int    // the change that made data
	data string // the commands that send and show it, or delete it
}

// kitty runs one kitty graphics command of the app. Callers hold s.mu, inside
// drain.
func (s *session) kitty(body []byte) {
	keys, payload := kittyCommand(body)

	if load := s.gfx.load; load != nil { // an image's chunks follow one another, with no key but m
		load.add(payload)

		if keys["m"] != "1" {
			s.kittyShow()
		}

		return
	}

	_, drawn := kittyCell()

	switch keys["a"] {
	case "q":
		s.reply(kittyAnswer(keys, drawn && cmp.Or(keys["t"], "d") == "d"))

	case "T":
		s.gfx.load = &kittyLoad{keys: keys}
		s.gfx.load.add(payload)

		if keys["m"] != "1" {
			s.kittyShow()
		}

	case "d":
		s.kittyDelete(keys)
	}
}

// reply writes an answer to the app, after anything cvt answered before it.
// Callers hold s.mu.
func (s *session) reply(answer string) {
	_, _ = io.WriteString(s.emu.InputPipe(), answer) // an app that has exited asks nothing
}

// kittyAnswer answers a query that has an id, as kitty does: OK or an error,
// neither with q=2, no OK with q=1.
func kittyAnswer(keys map[string]string, ok bool) string {
	id, err := strconv.Atoi(keys["i"])
	if err != nil || keys["q"] == "2" {
		return ""
	}

	if !ok {
		return fmt.Sprintf("\x1b_Gi=%d;ENOTSUP:pando draws inline images, in a terminal that draws them\x1b\\", id)
	}

	if keys["q"] == "1" {
		return ""
	}

	return fmt.Sprintf("\x1b_Gi=%d;OK\x1b\\", id)
}

// kittyShow takes the image that just came whole: it becomes the commands
// for the client's terminal, and its cells placeholders from the cursor on.
// The cursor ends past the image, scrolling the screen as it goes down, or
// stays with C=1 and the image is cut at the screen's end, as in kitty.
func (s *session) kittyShow() {
	load := s.gfx.load
	s.gfx.load = nil
	keys := load.keys

	if load.bad || cmp.Or(keys["t"], "d") != "d" {
		return
	}

	cell, drawn := kittyCell()

	cols, rows := kittyBox(keys, load.chunks[0], cell)
	if !drawn || cols < 1 || rows < 1 {
		return
	}

	image := s.gfx.images[keys["i"]]
	if image == nil {
		image = &kittyImage{id: kittyID()}
		key := cmp.Or(keys["i"], "#"+strconv.Itoa(image.id))

		if s.gfx.images == nil {
			s.gfx.images = map[string]*kittyImage{}
		}

		s.gfx.images[key] = image
	}

	var data strings.Builder

	// The keys are written anew from what they parse to, not passed on.
	format, _ := strconv.Atoi(cmp.Or(keys["f"], "32"))
	fmt.Fprintf(&data, "\x1b_Ga=T,U=1,q=2,i=%d,c=%d,r=%d,f=%d", image.id, cols, rows, format)

	if keys["o"] == "z" {
		data.WriteString(",o=z")
	}

	width, _ := strconv.Atoi(keys["s"])
	height, _ := strconv.Atoi(keys["v"])

	if width > 0 && height > 0 {
		fmt.Fprintf(&data, ",s=%d,v=%d", width, height)
	}

	for i, chunk := range load.chunks {
		if i > 0 {
			data.WriteString("\x1b_G")
		} else {
			data.WriteByte(',')
		}

		more := 1
		if i == len(load.chunks)-1 {
			more = 0
		}

		fmt.Fprintf(&data, "m=%d;%s\x1b\\", more, chunk)
	}

	s.gfx.seq++
	image.seq, image.data = s.gfx.seq, data.String()
	s.kittyTrim()

	if keys["U"] == "1" { // the app sets the cells, and leaves the cursor where it was
		s.gfx.placed = true

		return
	}

	stay := keys["C"] == "1"
	pos := s.emu.CursorPosition()
	style := uv.Style{Fg: ansi.IndexedColor(image.id)} //nolint:gosec // 16 to 255

	for row := range min(rows, kittyCells) {
		y := s.emu.CursorPosition().Y
		if stay {
			y = pos.Y + row
		}

		if y >= s.emu.Height() {
			break
		}

		for col := 0; col < min(cols, kittyCells) && pos.X+col < s.emu.Width(); col++ {
			content := string([]rune{kitty.Placeholder, kitty.Diacritic(row), kitty.Diacritic(col)})
			s.emu.SetCell(pos.X+col, y, &uv.Cell{Content: content, Width: 1, Style: style})
		}

		if !stay && row < rows-1 {
			_, _ = s.emu.WriteString("\n")
		}
	}

	if !stay {
		_, _ = s.emu.WriteString(ansi.CursorForward(cols))
	}
}

// kittyBox is the cells an image takes: the columns and rows its command
// names, else what its pixels fill of a cell that size. Zero when neither
// says.
func kittyBox(keys map[string]string, first []byte, cell [2]int) (int, int) {
	width, _ := strconv.Atoi(keys["s"])
	height, _ := strconv.Atoi(keys["v"])

	if keys["f"] == "100" { // a PNG says its size itself
		header, err := png.DecodeConfig(base64.NewDecoder(base64.StdEncoding, bytes.NewReader(first)))
		if err == nil {
			width, height = header.Width, header.Height
		}
	}

	cols, _ := strconv.Atoi(keys["c"])
	if cols <= 0 && cell[0] > 0 {
		cols = (max(width, 0) + cell[0] - 1) / cell[0]
	}

	rows, _ := strconv.Atoi(keys["r"])
	if rows <= 0 && cell[1] > 0 {
		rows = (max(height, 0) + cell[1] - 1) / cell[1]
	}

	return cols, rows
}

// kittyPlaced gives the placeholder cells an app set itself (U=1) the id
// their image has in the client's terminal, in place of the app's own in
// their foreground. A cell given one is 256-color, which this passes over.
//
// shortcut: a true-color id only, as terminal-browser and icat write it, not
// the 256-color one an app may write for an id under 256, nor an id's high
// byte as a third diacritic: one would be read back as the client's id.
func (s *session) kittyPlaced() {
	if !s.gfx.placed {
		return
	}

	for y := range s.emu.Height() {
		for x := range s.emu.Width() {
			cell := s.emu.CellAt(x, y)
			if cell == nil || !strings.HasPrefix(cell.Content, string(kitty.Placeholder)) {
				continue
			}

			var appID uint32

			switch fg := cell.Style.Fg.(type) {
			case nil, ansi.BasicColor, ansi.IndexedColor:
				continue
			default:
				r, g, b, _ := fg.RGBA()
				appID = r>>8<<16 | g>>8<<8 | b>>8
			}

			image := s.gfx.images[strconv.FormatUint(uint64(appID), 10)]
			if image == nil {
				continue
			}

			placed := *cell
			placed.Content = string([]rune(cell.Content)[:min(3, utf8.RuneCountInString(cell.Content))]) // the placeholder, row, column
			placed.Style.Fg = ansi.IndexedColor(image.id)                                                //nolint:gosec // 16 to 255
			s.emu.SetCell(x, y, &placed)
		}
	}
}

// kittyDelete deletes the app's images, every one (d=a, as with no d) or the
// one it names (d=i): the client's terminal frees them. The cells stay
// placeholders, of no image, until the app writes over them.
func (s *session) kittyDelete(keys map[string]string) {
	what := strings.ToLower(cmp.Or(keys["d"], "a"))

	for key, image := range s.gfx.images {
		if what == "a" || (what == "i" && key == keys["i"]) {
			s.gfx.seq++
			image.seq, image.data = s.gfx.seq, fmt.Sprintf("\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", image.id)
		}
	}
}

// kittyTrim forgets the oldest images past kittyKeep. A client that has one
// keeps showing it; one that comes later draws its cells empty.
func (s *session) kittyTrim() {
	for {
		var (
			total  int
			oldest string
		)

		for key, image := range s.gfx.images {
			total += len(image.data)

			if oldest == "" || image.seq < s.gfx.images[oldest].seq {
				oldest = key
			}
		}

		if total <= kittyKeep || len(s.gfx.images) < 2 {
			return
		}

		delete(s.gfx.images, oldest)
	}
}

// kittySince is the commands that bring a client's terminal from change from
// to the session's images as they are, and the change that is.
func (s *session) kittySince(from int) (string, int) {
	if from > s.gfx.seq { // another session's count: a wake put this one under the id
		from = 0
	}

	var changed []*kittyImage

	for _, image := range s.gfx.images {
		if image.seq > from {
			changed = append(changed, image)
		}
	}

	slices.SortFunc(changed, func(a, b *kittyImage) int { return a.seq - b.seq })

	var data strings.Builder
	for _, image := range changed {
		data.WriteString(image.data)
	}

	return data.String(), s.gfx.seq
}

// kittyBlank is text with a space for each cell of an image: a reader of
// the screen's text has no use for placeholders.
func kittyBlank(text string) string {
	if !strings.ContainsRune(text, kitty.Placeholder) {
		return text
	}

	var blank strings.Builder

	inImage := false

	for _, r := range text {
		switch {
		case r == kitty.Placeholder:
			inImage = true

			blank.WriteByte(' ')

		case inImage && unicode.Is(unicode.Mn, r): // the cell's row and column
		default:
			inImage = false

			blank.WriteRune(r)
		}
	}

	return blank.String()
}

// windowReport answers an app that asks the size of its cell (XTWINOPS 16)
// or its text area (14) in pixels, which it sizes its images by, with the
// cell of the client that draws them; cvt answers neither.
func (s *session) windowReport(params ansi.Params) bool {
	op, _, _ := params.Param(0, 0)
	cell, drawn := kittyCell()

	switch {
	case !drawn:
		return false
	case op == 14:
		s.reply(fmt.Sprintf("\x1b[4;%d;%dt", s.emu.Height()*cell[1], s.emu.Width()*cell[0]))
	case op == 16:
		s.reply(fmt.Sprintf("\x1b[6;%d;%dt", cell[1], cell[0]))
	default:
		return false
	}

	return true
}
