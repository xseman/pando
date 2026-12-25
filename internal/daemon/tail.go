package daemon

import (
	"bufio"
	"io"
	"os"
)

// tail is how far a log its agent appends to was read, in bytes.
type tail int64

// read hands take each whole line appended since the last read: the ticker
// asks every half second, and a transcript runs to megabytes. A file that
// shrank was rewritten: reset forgets what its lines said, and it is read
// again from the start.
// ponytail: a log is read whole once, tens of megabytes on the tick that first
// sees a long conversation.
func (t *tail) read(path string, reset func(), take func(line []byte)) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }() // read only: nothing to lose

	st, err := f.Stat()
	if err != nil || st.Size() == int64(*t) {
		return
	}

	if st.Size() < int64(*t) {
		*t = 0

		reset()
	}

	if _, err := f.Seek(int64(*t), io.SeekStart); err != nil {
		return
	}

	for r := bufio.NewReader(f); ; {
		line, err := r.ReadBytes('\n')
		if err != nil { // a line still being written: it is read whole next time
			return
		}

		*t += tail(len(line))
		take(line)
	}
}
