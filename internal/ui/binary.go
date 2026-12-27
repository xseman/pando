package ui

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif" // image.DecodeConfig reads the formats registered
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/xseman/pando/internal/proto"
)

// binaryCard describes a file pando shows no text of: its name, an image's
// format and size or the type its bytes sniff as, its size on disk, and why
// there is no text. head is its first bytes, size its length.
func binaryCard(path string, head []byte, size int64) []string {
	kind, why := "Binary file", "Binary files are shown as info, not text."

	t, params, _ := strings.Cut(http.DetectContentType(head), ";")

	switch c, format, err := image.DecodeConfig(bytes.NewReader(head)); {
	case err == nil:
		kind, why = fmt.Sprintf("%s image %d×%d", strings.ToUpper(format), c.Width, c.Height), "Images are drawn in a terminal with kitty graphics."
	case strings.Contains(params, "utf-16"): // its byte order mark: text, NULs and all
		kind, why = "UTF-16 "+strings.ToUpper(params[len(params)-2:])+" text", "Only UTF-8 text is shown and edited."
	case isVideo(path):
		kind = strings.ToUpper(filepath.Ext(path)[1:]) + " video"
		why = "Videos play without sound, through ffmpeg, in a terminal with kitty graphics."

		if host, _ := proto.SplitHost(path); host != "" {
			why = "Videos on another machine (" + host + ") are not played."
		}

	case t != "application/octet-stream" && !strings.HasPrefix(t, "text/"):
		kind += " · " + t
	}

	return []string{filepath.Base(path), kind, fileSize(size) + " on disk", why}
}

// binaryError is a binaryCard, returned as the error the file's text would be:
// drawn instead of the text, over a button that opens the file elsewhere.
type binaryError string

func (e binaryError) Error() string { return string(e) }

// openDefaultLabel is the binary card's button.
const openDefaultLabel = " Open with Default App "

// fileSize is n bytes as a person reads it, in steps of 1024.
func fileSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}

	f, unit := float64(n)/1024, "KB"
	for _, u := range []string{"MB", "GB", "TB"} {
		if f < 1024 {
			break
		}

		f, unit = f/1024, u
	}

	return fmt.Sprintf("%.1f %s", f, unit)
}
