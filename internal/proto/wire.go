package proto

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"unicode/utf8"
)

// A screen crosses the socket up to 60 times a second for every session in
// view, nearly all of it its lines. encoding/json goes over them four times on
// each side, so what follows writes and reads them itself, in one pass and to
// the same bytes, and leaves it the other fields.

const (
	nullLines   = `{"lines":null,`
	resultLines = `{"result":{"lines":[`
)

// AppendScreen appends the response carrying scr to dst: what a [json.Encoder]
// writes of a [Response] with scr as its result.
func AppendScreen(dst []byte, scr Screen) ([]byte, error) {
	lines := scr.Lines
	scr.Lines = nil

	rest, err := json.Marshal(scr)
	if err != nil {
		return dst, err
	}

	if lines == nil {
		dst = append(dst, `{"result":`...)
		dst = append(dst, rest...)

		return append(dst, "}\n"...), nil
	}

	size := len(rest) + len(resultLines)
	for _, line := range lines {
		size += len(line) + len(line)/4 + 3 // an escape character takes six bytes
	}

	dst = append(slices.Grow(dst, size), resultLines...)

	for i, line := range lines {
		if i > 0 {
			dst = append(dst, ',')
		}

		dst = appendString(dst, line)
	}

	dst = append(dst, "],"...)
	dst = append(dst, rest[len(nullLines):]...)

	return append(dst, "}\n"...), nil
}

// escaped marks the bytes that JSON, as encoding/json writes it, escapes in a
// string. 0xE2 starts U+2028 and U+2029, which it escapes too.
var escaped = func() (t [256]bool) {
	for c := range 0x20 {
		t[c] = true
	}

	for _, c := range []byte{'"', '\\', '<', '>', '&', 0xE2} {
		t[c] = true
	}

	return t
}()

// appendString appends s as a JSON string.
func appendString(dst []byte, s string) []byte {
	const hex = "0123456789abcdef"

	if !utf8.ValidString(s) { // ToValidUTF8 would make one mark of a run of bad bytes
		b, _ := json.Marshal(s) // a string always marshals

		return append(dst, b...)
	}

	dst = append(dst, '"')
	from := 0

	for i := 0; i < len(s); i++ {
		c := s[i]
		if !escaped[c] {
			continue
		}

		if c == 0xE2 && (s[i+1] != 0x80 || s[i+2]&^1 != 0xA8) {
			i += 2

			continue
		}

		dst = append(dst, s[from:i]...)

		switch c {
		case '"', '\\':
			dst = append(dst, '\\', c)
		case '\b':
			dst = append(dst, `\b`...)
		case '\f':
			dst = append(dst, `\f`...)
		case '\n':
			dst = append(dst, `\n`...)
		case '\r':
			dst = append(dst, `\r`...)
		case '\t':
			dst = append(dst, `\t`...)
		case 0xE2:
			dst = append(dst, `\u202`...)
			dst = append(dst, hex[s[i+2]&0xF])
			i += 2

		default:
			dst = append(dst, `\u00`...)
			dst = append(dst, hex[c>>4], hex[c&0xF])
		}

		from = i + 1
	}

	dst = append(dst, s[from:]...)

	return append(dst, '"')
}

// readScreen reads the response to session.screen from r into scr.
func readScreen(r io.Reader, scr *Screen) error {
	b, err := readLine(r)
	if err != nil {
		return err
	}

	return decode(b, scr)
}

// decode reads the response b into result, or whole into a *Response.
func decode(b []byte, result any) error {
	switch v := result.(type) {
	case *Response:
		return json.Unmarshal(b, v)
	case *Screen:
		if parseScreen(b, v) {
			return nil
		}
	}

	return readResponse(bytes.NewReader(b), result)
}

// readLine reads up to the newline that ends a response, or to the end of r.
func readLine(r io.Reader) ([]byte, error) {
	b := make([]byte, 0, 32<<10) // a full screen's worth

	for {
		n, err := r.Read(b[len(b):cap(b)])
		b = b[:len(b)+n]

		switch {
		case n > 0 && b[len(b)-1] == '\n':
			return b, nil
		case errors.Is(err, io.EOF):
			return b, nil
		case err != nil:
			return nil, err
		case len(b) == cap(b):
			b = append(b, 0)[:len(b)]
		}
	}
}

// parseScreen reads a response as AppendScreen writes it into scr. It reports
// false, with scr as it was, for one it does not know, such as an error:
// encoding/json reads those.
func parseScreen(b []byte, scr *Screen) bool {
	b, ok := bytes.CutPrefix(b, []byte(resultLines))
	if !ok {
		return false
	}

	// The text of all lines goes into one string and the lines are cut from
	// it, as they come and go together.
	var (
		text = make([]byte, 0, len(b))
		ends = make([]int, 0, 64)
	)

	for {
		if text, b, ok = parseString(text, b); !ok || len(b) < 2 {
			return false
		}

		ends = append(ends, len(text))

		if b[0] == ']' {
			break
		}

		if b[0] != ',' {
			return false
		}

		b = b[1:]
	}

	// b is ],"cursor_x":0,…}} and a newline: the fields after the lines.
	rest, ok := bytes.CutSuffix(b[1:], []byte("}\n"))
	if !ok || !bytes.HasPrefix(rest, []byte(`,"`)) {
		return false
	}

	got := *scr
	got.Lines = make([]string, len(ends))
	all, from := string(text), 0

	for i, end := range ends {
		if got.Lines[i] = all[from:end]; !utf8.ValidString(got.Lines[i]) {
			return false
		}

		from = end
	}

	if json.Unmarshal(append([]byte{'{'}, rest[1:]...), &got) != nil {
		return false
	}

	*scr = got

	return true
}

// parseString appends the JSON string b starts with to text, and returns what
// follows it. It reports false for an escape AppendScreen does not write.
func parseString(text, b []byte) (_, rest []byte, ok bool) {
	if len(b) == 0 || b[0] != '"' {
		return text, b, false
	}

	from := 1

	for i := 1; i < len(b); i++ {
		c := b[i]
		if c != '"' && c != '\\' && c >= 0x20 {
			continue
		}

		text = append(text, b[from:i]...)

		if c == '"' {
			return text, b[i+1:], true
		}

		if c != '\\' || i+1 >= len(b) {
			return text, b, false
		}

		i++

		switch b[i] {
		case '"', '\\':
			text = append(text, b[i])
		case 'b':
			text = append(text, '\b')
		case 'f':
			text = append(text, '\f')
		case 'n':
			text = append(text, '\n')
		case 'r':
			text = append(text, '\r')
		case 't':
			text = append(text, '\t')
		case 'u':
			if i+4 >= len(b) {
				return text, b, false
			}

			r, err := strconv.ParseUint(string(b[i+1:i+5]), 16, 16)
			if err != nil || !utf8.ValidRune(rune(r)) { // half of a surrogate pair
				return text, b, false
			}

			text = utf8.AppendRune(text, rune(r))
			i += 4

		default:
			return text, b, false
		}

		from = i + 1
	}

	return text, b, false
}
