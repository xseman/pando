package proto

import (
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
)

var wireScreens = []Screen{
	{},
	{Lines: []string{}},
	{Lines: []string{""}, CursorX: 3, CursorY: 4, CursorVisible: true},
	{
		Lines: []string{
			"\x1b[1;38;2;255;0;10m● hello\x1b[m  世界 👨\u200d👩\u200d👧 é",
			"\x1b]8;id=1;http://x/?a=<b>&c\x07link\x1b]8;;\x07 \"quoted\" \\ back",
			"\x00\x01\b\t\n\v\f\r\x1f\x7f",
			"\u2027\u2028\u2029\u202a ─ ═ \u20e2 \U0010EEEE\u0305",
			"bad \xff\xfe \xe2 \xe2\x80 \xed\xa0\x80 \xf0\x9f",
			strings.Repeat("─", 40000),
		},
		CursorStyle: 5, Mouse: true, Scrollback: 10000, AltScreen: true, Cols: 200,
		Cwd: "/home/<x>/\u2028\xff", Pushed: 1 << 40, Graphics: "\x1b_Ga=t\x1b\\", GraphicsNext: 7,
	},
}

// jsonScreen is the response encoding/json writes.
func jsonScreen(tb testing.TB, scr Screen) []byte {
	tb.Helper()

	result, err := json.Marshal(scr)
	if err != nil {
		tb.Fatal(err)
	}

	var b bytes.Buffer
	if err := json.NewEncoder(&b).Encode(Response{Result: result}); err != nil {
		tb.Fatal(err)
	}

	return b.Bytes()
}

func TestAppendScreen(t *testing.T) {
	for _, scr := range wireScreens {
		got, err := AppendScreen([]byte("before"), scr)
		if err != nil {
			t.Fatal(err)
		}

		if want := "before" + string(jsonScreen(t, scr)); string(got) != want {
			t.Errorf("AppendScreen:\n got %.300q\nwant %.300q", got, want)
		}
	}
}

func TestReadScreen(t *testing.T) {
	for i, scr := range wireScreens {
		var want, got Screen

		b := jsonScreen(t, scr)
		if err := readResponse(bytes.NewReader(b), &want); err != nil {
			t.Fatal(err)
		}

		if err := readScreen(iotest.HalfReader(bytes.NewReader(b)), &got); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("screen %d: %v\n got %.300v\nwant %.300v", i, err, got, want)
		}

		if len(scr.Lines) > 0 && !parseScreen(b, &got) {
			t.Errorf("screen %d went to encoding/json", i)
		}
	}
}

func TestReadScreenOther(t *testing.T) {
	for in, want := range map[string]string{
		`{"error":"unknown session"}` + "\n":                          "unknown session",
		`{"result":{"lines":["a"],"cursor_x":1},"error":"no"}` + "\n": "no",
		"":                        io.EOF.Error(),
		`{"result":{"lines":["a"`: io.ErrUnexpectedEOF.Error(),
	} {
		if err := readScreen(strings.NewReader(in), new(Screen)); err == nil || err.Error() != want {
			t.Errorf("readScreen(%q) = %v, want %s", in, err, want)
		}
	}
}

// FuzzReadScreen: whatever a daemon answers, readScreen reads what
// encoding/json does, and AppendScreen writes what it would.
func FuzzReadScreen(f *testing.F) {
	for _, scr := range wireScreens[:3] {
		f.Add(jsonScreen(f, scr))
	}

	f.Add([]byte(`{"result":{"lines":["\u001b[1m\ud83d\ude00\/","b"],"lines":["c"],"cursor_x":1}}` + "\n"))
	f.Add([]byte(`{"result":{"lines":["\ud83d", "\xff"] ,"Cols":3}}` + "\n"))
	f.Add([]byte(`{"result":{"lines":["a"],}}` + "\n"))
	f.Add([]byte("{\"result\":{\"lines\":[\"a\xe2\x94\",\"\x80b\"],\"cursor_x\":1}}\n")) // a character only across two lines

	f.Fuzz(func(t *testing.T, b []byte) {
		var got, want Screen

		if !parseScreen(b, &got) {
			if !reflect.DeepEqual(got, Screen{}) {
				t.Fatalf("a screen not read left %+v", got)
			}

			return
		}

		if err := readResponse(bytes.NewReader(b), &want); err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%v\n got %#v\nwant %#v", err, got, want)
		}

		out, err := AppendScreen(nil, got)
		if err != nil || !bytes.Equal(out, jsonScreen(t, got)) {
			t.Fatalf("%v: AppendScreen wrote %q", err, out)
		}
	})
}
