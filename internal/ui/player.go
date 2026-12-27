package ui

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"hash/maphash"
	"image"
	"image/draw"
	"image/gif"
	"io"
	"iter"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

const (
	// playCheck is how often a player that stands is looked at again, and the
	// longest a step sleeps through a picture that stays: a pause, a closed
	// tab and an answer to the file query are noticed that soon.
	playCheck = 250 * time.Millisecond
	// playReadWait is how long a picture waits for the terminal to read the
	// one before it. One that reads none (a tmux pane out of view drops the
	// commands) gets a picture a second, so its files stay few.
	playReadWait = time.Second
	// videoStall is how long ffmpeg may take for a picture.
	videoStall = 10 * time.Second
	// videoRate is the pictures a second ffmpeg is asked for, before it scales
	// them: those dropped from a faster video cost no scaling.
	videoRate = 30
	// videoThreads caps what ffmpeg decodes at once: each thread holds whole
	// pictures, on 16 cores twice the memory for a 4K video that plays the same.
	videoThreads = "4"
	// maxVideoSide caps a picture's side in pixels: 8 MB of RGBA in 16:9.
	maxVideoSide = 1920
	// pamHead heads each picture ffmpeg writes.
	pamHead = "P7\nWIDTH %d\nHEIGHT %d\nDEPTH 4\nMAXVAL 255\nTUPLTYPE RGB_ALPHA\nENDHDR\n"
)

// videoExts are the files played through ffmpeg. No .ts, which is TypeScript.
var videoExts = []string{".mp4", ".m4v", ".mov", ".webm", ".mkv", ".avi", ".ogv", ".mpg", ".mpeg"}

func isVideo(path string) bool {
	return slices.Contains(videoExts, strings.ToLower(filepath.Ext(path)))
}

// pictures are the pictures of a file that moves, over and over, each with how
// long it shows, nil for a file that does not move. A picture is good until
// the next one is asked for: they share their pixels, whose alpha is straight,
// as kitty reads it. data is an image file's content, room the pixels a video
// is scaled down to.
func pictures(path string, data []byte, room image.Point) iter.Seq2[*image.RGBA, time.Duration] {
	if isVideo(path) {
		return videoPictures(path, room)
	}

	config, format, err := image.DecodeConfig(bytes.NewReader(data))

	switch {
	case err != nil:
		return nil
	case format == "gif" && movingGIF(data) && fitsMemory(config):
		return gifPictures(data, image.Rect(0, 0, config.Width, config.Height))
	case format == "png" && movingPNG(data) && !onHost(path): // ffmpeg reads the file itself
		return videoPictures(path, room)
	}

	return nil
}

// movingPNG reports an APNG: more than one frame in the acTL chunk, which
// stands before the pixels.
func movingPNG(data []byte) bool {
	head, _, _ := bytes.Cut(data, []byte("IDAT"))
	_, frames, _ := bytes.Cut(head, []byte("acTL"))

	return len(frames) >= 4 && binary.BigEndian.Uint32(frames) > 1
}

// movingGIF reports a GIF of more than one frame.
func movingGIF(data []byte) bool {
	_, frames := gifParts(data)
	n := 0

	for range frames {
		n++
		if n > 1 {
			return true
		}
	}

	return false
}

// gifParts splits a GIF into its head, the global palette included, and its
// frames, each an image with the extensions before it: head, frame and a
// trailer are a GIF of that frame alone. The frames end at the trailer or at
// the first block that is broken or cut short.
func gifParts(data []byte) (head []byte, frames iter.Seq[[]byte]) {
	n := 13
	if len(data) >= n {
		n += gifPalette(data[10])
	}

	n = min(n, len(data))
	head, blocks := data[:n], data[n:]

	return head, func(yield func([]byte) bool) {
		from, at := 0, 0

		for {
			n := gifBlock(blocks[at:])
			if n == 0 {
				return
			}

			drawn := blocks[at] == ','
			at += n

			if !drawn {
				continue
			}

			if !yield(blocks[from:at]) {
				return
			}

			from = at
		}
	}
}

// gifPalette is the bytes of the palette the flags of a GIF's screen or of an
// image announce.
func gifPalette(flags byte) int {
	if flags&0x80 == 0 {
		return 0
	}

	return 3 << (flags&7 + 1)
}

// gifBlock is the length of the image or extension b starts with, 0 for
// neither. What comes before its data blocks is as long as image/gif reads
// it, whatever an extension says of itself.
func gifBlock(b []byte) int {
	if len(b) < 10 { // an image, or an extension and the image it is for, is longer
		return 0
	}

	n := 2

	switch {
	case b[0] == ',': // its place, flags and palette, the size of its codes
		n = 11 + gifPalette(b[9])
	case b[0] != '!':
		return 0
	case b[1] == 0x01: // plain text
		n += 13
	case b[1] == 0xff: // an application's, its name first
		n += 1 + int(b[2])
	}

	for n < len(b) {
		size := int(b[n])
		n += 1 + size

		if size == 0 {
			return n
		}
	}

	return 0
}

// gifPictures are a GIF's pictures, decoded a frame at a time: gif.DecodeAll
// on the whole of a long one takes gigabytes. They end at a frame that does
// not decode, and there are none in a GIF cut short in its first one.
func gifPictures(data []byte, bounds image.Rectangle) iter.Seq2[*image.RGBA, time.Duration] {
	return func(yield func(*image.RGBA, time.Duration) bool) {
		head, frames := gifParts(data)
		canvas, before := image.NewRGBA(bounds), image.NewRGBA(bounds)

		for drawn := true; drawn; {
			drawn = false

			clear(canvas.Pix)

			for part := range frames {
				one, err := gif.DecodeAll(io.MultiReader(bytes.NewReader(head), bytes.NewReader(part), strings.NewReader(";")))
				if err != nil {
					return
				}

				frame, disposal, shows := one.Image[0], one.Disposal[0], time.Duration(one.Delay[0])*10*time.Millisecond
				if shows < 20*time.Millisecond { // as browsers have it
					shows = 100 * time.Millisecond
				}

				if disposal == gif.DisposalPrevious {
					copy(before.Pix, canvas.Pix)
				}

				draw.Draw(canvas, frame.Rect, frame, frame.Rect.Min, draw.Over)

				drawn = true

				if !yield(canvas, shows) {
					return
				}

				switch disposal {
				case gif.DisposalBackground: // to nothing, as browsers do, not to the background color
					draw.Draw(canvas, frame.Rect, image.Transparent, image.Point{}, draw.Src)
				case gif.DisposalPrevious:
					copy(canvas.Pix, before.Pix)
				}
			}
		}
	}
}

// videoPictures are the pictures ffmpeg makes of a file, scaled down to room,
// none without ffmpeg. It waits while nobody reads them.
func videoPictures(path string, room image.Point) iter.Seq2[*image.RGBA, time.Duration] {
	return func(yield func(*image.RGBA, time.Duration) bool) {
		ctx, kill := context.WithCancel(context.Background())
		defer kill()

		cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-v", "quiet", "-threads", videoThreads, "-stream_loop", "-1", "-i", path,
			"-vf", fmt.Sprintf("fps=%d,scale=w='min(iw,%d)':h='min(ih,%d)':force_original_aspect_ratio=decrease", videoRate, room.X, room.Y),
			"-pix_fmt", "rgba", "-c:v", "pam", "-f", "image2pipe", "-")

		out, err := cmd.StdoutPipe()
		if err != nil {
			return
		}

		if err := cmd.Start(); err != nil {
			return
		}

		defer func() {
			kill()

			_ = cmd.Wait() // killed, or it said what it had to by ending
		}()

		in, pic := bufio.NewReader(out), &image.RGBA{}

		for {
			stall := time.AfterFunc(videoStall, kill)
			pic, err = readPicture(in, room, pic)

			stall.Stop()

			if err != nil || !yield(pic, time.Second/videoRate) {
				return
			}
		}
	}
}

// readPicture reads the next picture, at most room large, into pic when it has
// its size, else into a new one.
func readPicture(in *bufio.Reader, room image.Point, pic *image.RGBA) (*image.RGBA, error) {
	var size image.Point
	if _, err := fmt.Fscanf(in, pamHead, &size.X, &size.Y); err != nil {
		return nil, err
	}

	if size.X < 1 || size.Y < 1 || size.X > room.X || size.Y > room.Y {
		return nil, fmt.Errorf("a picture of %v, want at most %v", size, room)
	}

	if pic.Rect.Size() != size {
		pic = image.NewRGBA(image.Rectangle{Max: size})
	}

	_, err := io.ReadFull(in, pic.Pix)

	return pic, err
}

// playback plays the pictures of an image file. One step or one playMsg of it is
// under way at a time, from its imageMsg until Update stops it: only that one
// touches it, but for paused, which is Update's.
type playback struct {
	next   func() (*image.RGBA, time.Duration, bool)
	stop   func()
	due    time.Time // when the next picture shows
	seed   maphash.Seed
	sum    uint64 // of the last picture's pixels
	file   string // the last picture's
	paused bool
}

// playMsg is what a step of a player came to: a picture in file, "" when it
// looks as the last one or none was due, over when there are no more.
type playMsg struct {
	from *playback
	file string
	size image.Point
	over bool
}

// startPlayback plays seq and returns its first picture, nil for none.
func startPlayback(seq iter.Seq2[*image.RGBA, time.Duration]) (*playback, *image.RGBA) {
	next, stop := iter.Pull2(seq)

	first, shows, ok := next()
	if !ok {
		return nil, nil
	}

	p := &playback{next: next, stop: stop, due: time.Now().Add(shows), seed: maphash.MakeSeed()}
	p.sum = maphash.Bytes(p.seed, first.Pix)

	return p, first
}

// step brings the next picture once it is due. One that is late moves those
// after it: none is skipped, and none is caught up on after a pause.
func (p *playback) step() tea.Msg {
	if time.Until(p.due) > playCheck {
		time.Sleep(playCheck)

		return playMsg{from: p}
	}

	pic, shows, ok := p.next()
	if !ok {
		return playMsg{from: p, over: true}
	}

	if wait := time.Until(p.due); wait > 0 {
		time.Sleep(wait)
	} else {
		p.due = time.Now()
	}

	p.due = p.due.Add(shows)

	sum := maphash.Bytes(p.seed, pic.Pix)
	if sum == p.sum {
		return playMsg{from: p}
	}

	p.awaitRead()

	file, err := writeImageFile(pic.Pix)
	if err != nil {
		return playMsg{from: p, over: true}
	}

	p.sum, p.file = sum, file

	return playMsg{from: p, file: file, size: pic.Rect.Size()}
}

// awaitRead waits until the terminal read the last picture, whose file it
// deletes then, playReadWait at most.
func (p *playback) awaitRead() {
	for end := time.Now().Add(playReadWait); p.file != "" && time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		if _, err := os.Stat(p.file); err != nil {
			return
		}
	}
}

// onPlay shows the picture a player brought and has it bring the next one, or
// looks at it again later while it stands: paused, off screen, or the terminal
// not having said yet whether it reads files. One whose editor is gone, which
// has no more pictures or whose terminal reads no files ends.
func (m *Model) onPlay(msg playMsg) tea.Cmd {
	var (
		img    fileImage
		shown  = m.shownPanes() // before eachGroup, which puts each group in m.cur
		stands = !m.kitty.file || msg.from.paused || m.termRows() == m.panelH()
		ends   = msg.over || !m.kitty.file && m.kitty.probe == ""
	)

	m.eachGroup(func() {
		if m.pv.img.play != msg.from {
			return
		}

		img = m.pv.img
		stands = stands || !m.showsPreview() || !slices.Contains(shown, m.cur)

		if ends { // its last picture stays, the card's hint goes
			m.pv.img.play, m.did = nil, everything
		}
	})

	if ends || img.play == nil {
		return msg.from.end(msg.file)
	}

	var show tea.Cmd

	if msg.file != "" {
		m.kitty.forgetSent(time.Now().Add(-kittyFileKeep))
		m.kitty.sent = append(m.kitty.sent, sentFile{msg.file, time.Now()})
		show = tea.Raw(passthrough(fmt.Sprintf("\x1b_Ga=T,U=1,q=2,i=%d,p=1,c=%d,r=%d,f=32,s=%d,v=%d,t=t;%s\x1b\\",
			img.id, img.cols, img.rows, msg.size.X, msg.size.Y, base64.StdEncoding.EncodeToString([]byte(msg.file)))))
	}

	if stands {
		return tea.Batch(show, tea.Tick(playCheck, func(time.Time) tea.Msg { return playMsg{from: msg.from} }))
	}

	return tea.Batch(show, msg.from.step)
}

// hint is the key that pauses p as the card shows it, "" for no playback.
func (p *playback) hint() string {
	if p == nil {
		return ""
	}

	return "  space " + ifElse(p.paused, "play", "pause")
}

// end stops p, off the event loop as it waits for ffmpeg, and removes file, a
// picture no terminal is told of.
func (p *playback) end(file string) tea.Cmd {
	return func() tea.Msg {
		p.stop()

		_ = os.Remove(file) // "" for none

		return nil
	}
}
