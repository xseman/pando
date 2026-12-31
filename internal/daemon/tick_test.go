package daemon

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xseman/pando/internal/proto"
)

// TestTickReadsUnlocked answers clients while the ticker reads what an agent
// runs, which takes a second for a long conversation. A session put to sleep
// meanwhile keeps its model, and Close waits for the read.
func TestTickReadsUnlocked(t *testing.T) {
	needProc(t)

	reading, read := make(chan struct{}), make(chan struct{})
	release := sync.OnceFunc(func() { close(read) })

	var reads atomic.Int32

	subagentReaders["sleep"] = func(int, *proto.Conversation, time.Time) agentRuns {
		if reads.Add(1) == 1 {
			return agentRuns{model: "opus"}
		}

		close(reading)
		<-read
		reads.Add(1)

		return agentRuns{} // its process is gone
	}

	t.Cleanup(func() { delete(subagentReaders, "sleep") })

	d := start(t)()
	defer d.Close()
	defer release()

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": t.TempDir(), "cmd": []string{"sleep", "600"}}, &s)

	<-reading

	asleep := make(chan error, 1)

	go func() { asleep <- proto.Call("session.sleep", map[string]any{"id": s.ID}, nil) }()

	select {
	case err := <-asleep:
		if err != nil {
			t.Fatal(err)
		}

	case <-time.After(10 * time.Second):
		t.Fatal("session.sleep waits for the ticker's read")
	}

	time.AfterFunc(100*time.Millisecond, release)
	d.Close()

	if n := reads.Load(); n != 3 {
		t.Errorf("Close returned before the ticker's read did: %d", n)
	}

	if got := d.sessions[s.ID].info(); got.Status != "asleep" || got.Model != "opus" {
		t.Errorf("the session is %s with model %q, want asleep with opus", got.Status, got.Model)
	}
}
