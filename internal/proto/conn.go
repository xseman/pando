package proto

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"sync"
	"time"
)

// Conn is a connection to a daemon kept for call after call. A call goes out
// at once, however many still wait for their answers, and the answers come in
// the order of the calls: over ssh one call takes one trip, and a key does not
// wait for the answer to the key before it. A daemon older than Request.Keep
// hangs up after each answer; there every call has a connection of its own
// and waits for the one before.
type Conn struct {
	sock string
	ctx  context.Context // done once closed, which hangs up
	hang context.CancelFunc

	mu   sync.Mutex
	line *line // nil until a daemon keeps one
}

// line is a connection its daemon reads on from.
type line struct {
	net.Conn

	r    *bufio.Reader
	last chan struct{} // closed once the last call sent has its answer
}

// NewConn is a Conn to the daemon listening on sock. It dials at the first
// call, and anew at the next one once the connection broke.
func NewConn(sock string) *Conn {
	ctx, hang := context.WithCancel(context.Background())

	return &Conn{sock: sock, ctx: ctx, hang: hang}
}

// Close hangs up: calls that wait for an answer fail, and so does any after.
func (c *Conn) Close() { c.hang() }

// Call is the package's Call on this connection.
func (c *Conn) Call(method string, params, result any) error {
	return c.Start(method, params)(result)
}

// Start makes a call and returns what waits for its answer, which has to be
// called: the answers behind it wait for their turn.
func (c *Conn) Start(method string, params any) (answer func(result any) error) {
	req, err := newRequest(method, params)
	if err != nil {
		return func(any) error { return err }
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if l := c.line; l != nil && json.NewEncoder(l).Encode(req) == nil { // one the daemon has left takes nothing
		before, done := l.last, make(chan struct{})
		l.last = done

		return func(result any) error {
			defer close(done)

			<-before

			b, err := l.r.ReadBytes('\n')
			if err != nil {
				_ = l.Close() // the next call finds it broken

				return err
			}

			return decode(b, result)
		}
	}

	b, err := c.open(req)

	return func(result any) error {
		if err != nil {
			return err
		}

		return decode(b, result)
	}
}

// open makes call req on a new connection, which becomes the line if the
// daemon keeps it, and returns the response. Callers hold c.mu.
func (c *Conn) open(req Request) ([]byte, error) {
	c.line = nil
	req.Keep = true

	conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(c.ctx, "unix", c.sock)
	if err != nil {
		return nil, err
	}

	hung := context.AfterFunc(c.ctx, func() { _ = conn.Close() })
	l := &line{conn, bufio.NewReaderSize(conn, 32<<10), make(chan struct{})} // a full screen's worth, as readLine
	close(l.last)

	var b []byte
	if err = json.NewEncoder(conn).Encode(req); err == nil {
		b, err = l.r.ReadBytes('\n')
	}

	var resp Response
	if err == nil && json.Unmarshal(b, &resp) == nil && resp.Kept {
		c.line = l

		return b, nil
	}

	hung()

	_ = conn.Close()

	return b, err
}
