package proto

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// daemonAt listens as a daemon that serves each connection with serve.
func daemonAt(t *testing.T, sock string, serve func(conn net.Conn)) net.Listener {
	t.Helper()

	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}

			go func() {
				serve(conn)

				_ = conn.Close()
			}()
		}
	}()

	return ln
}

// echo is the response that says what req asked.
func echo(req Request) Response {
	return Response{Result: req.Params, Kept: req.Keep}
}

// TestConnGoesAhead: on a kept connection a call goes out before the ones
// ahead of it have their answers, and each gets its own.
func TestConnGoesAhead(t *testing.T) {
	const ahead = 20

	sock := filepath.Join(t.TempDir(), "s")

	daemonAt(t, sock, func(conn net.Conn) {
		dec, enc := json.NewDecoder(conn), json.NewEncoder(conn)

		var first Request
		if dec.Decode(&first) != nil || enc.Encode(echo(first)) != nil {
			return
		}

		reqs := make([]Request, ahead)
		for i := range reqs { // all of them, before the first answer
			if dec.Decode(&reqs[i]) != nil {
				return
			}
		}

		for _, req := range reqs {
			_ = enc.Encode(echo(req)) // the test fails on what it does not get
		}
	})

	c := NewConn(sock)
	defer c.Close()

	var got int
	if err := c.Call("n", -1, &got); err != nil || got != -1 {
		t.Fatalf("the first call: %d, %v", got, err)
	}

	answers := make([]func(any) error, ahead)
	for i := range answers {
		answers[i] = c.Start("n", i)
	}

	for i, answer := range answers {
		if err := answer(&got); err != nil || got != i {
			t.Fatalf("call %d: %d, %v", i, got, err)
		}
	}
}

// TestConnOlderDaemon: one that hangs up after each answer, whatever the
// request says, still answers every call, one at a time.
func TestConnOlderDaemon(t *testing.T) {
	var conns, open atomic.Int32

	sock := filepath.Join(t.TempDir(), "s")

	daemonAt(t, sock, func(conn net.Conn) {
		conns.Add(1)

		if open.Add(1) > 1 {
			t.Error("a call went out with one before it not answered: they could overtake each other")
		}

		var req Request

		_ = json.NewDecoder(conn).Decode(&req) // a broken request gets no answer below

		open.Add(-1)

		_ = json.NewEncoder(conn).Encode(Response{Result: req.Params})
	})

	c := NewConn(sock)
	defer c.Close()

	for i := range 5 {
		var got int
		if err := c.Call("n", i, &got); err != nil || got != i {
			t.Fatalf("call %d: %d, %v", i, got, err)
		}
	}

	if n := conns.Load(); n != 5 {
		t.Fatalf("%d connections for 5 calls", n)
	}
}

// TestConnDialsAnew: a daemon that went away fails the calls it has not
// answered; the next one reaches the daemon that took its place, once.
func TestConnDialsAnew(t *testing.T) {
	var heard atomic.Int32

	sock := filepath.Join(t.TempDir(), "s")
	leave := make(chan struct{})

	ln := daemonAt(t, sock, func(conn net.Conn) {
		var req Request

		_ = json.NewDecoder(conn).Decode(&req) // a broken request gets no answer below
		_ = json.NewEncoder(conn).Encode(echo(req))

		<-leave
	})

	c := NewConn(sock)
	defer c.Close()

	if err := c.Call("n", 1, nil); err != nil {
		t.Fatal(err)
	}

	unanswered := c.Start("n", 2)

	_ = ln.Close()

	close(leave)

	if err := unanswered(nil); err == nil {
		t.Fatal("a call the daemon left without an answer got one")
	}

	daemonAt(t, sock, func(conn net.Conn) {
		for dec := json.NewDecoder(conn); ; {
			var req Request
			if dec.Decode(&req) != nil {
				return
			}

			heard.Add(1) // before the answer, which the count waits for

			if json.NewEncoder(conn).Encode(echo(req)) != nil {
				return
			}
		}
	})

	for i := range 3 {
		var got int
		if err := c.Call("n", i, &got); err != nil || got != i {
			t.Fatalf("call %d to the new daemon: %d, %v", i, got, err)
		}
	}

	if n := heard.Load(); n != 3 {
		t.Fatalf("the new daemon heard %d calls of 3", n)
	}
}

// TestConnClose: closing ends the calls that wait, the very first among them,
// which no kept connection carries yet.
func TestConnClose(t *testing.T) {
	for _, before := range []int{0, 1} {
		t.Run(fmt.Sprint(before, " calls before"), func(t *testing.T) {
			sock := filepath.Join(t.TempDir(), "s")
			asked := make(chan struct{})

			daemonAt(t, sock, func(conn net.Conn) {
				dec := json.NewDecoder(conn)

				for n := 0; ; n++ {
					var req Request
					if dec.Decode(&req) != nil {
						return
					}

					if n == before {
						close(asked)

						continue
					}

					_ = json.NewEncoder(conn).Encode(echo(req)) // the test fails on what it does not get
				}
			})

			c := NewConn(sock)

			for range before {
				if err := c.Call("n", 1, nil); err != nil {
					t.Fatal(err)
				}
			}

			failed := make(chan error, 1)

			go func() { failed <- c.Call("n", 2, nil) }()

			<-asked
			c.Close()

			select {
			case err := <-failed:
				if !errors.Is(err, net.ErrClosed) && !errors.Is(err, io.EOF) {
					t.Fatalf("the waiting call: %v", err)
				}

			case <-time.After(5 * time.Second):
				t.Fatal("a call waits on after the connection closed")
			}

			if err := c.Call("n", 3, nil); err == nil {
				t.Fatal("a closed connection took a call")
			}
		})
	}
}
