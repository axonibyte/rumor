package wire

import (
	"errors"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

// brokenPipe is a stdin whose every write fails as a pipe with no reader does.
type brokenPipe struct{}

func (brokenPipe) Write([]byte) (int, error) { return 0, syscall.EPIPE }
func (brokenPipe) Close() error              { return nil }

// A FAILED WRITE NAMES THE ADAPTER'S EXIT (rumor#214). An adapter that dies at
// once races the describe write; when it loses, the write fails with a broken
// pipe, and that error carried no exit either. tests/wire cannot force this
// path -- Open writes microseconds after the spawn -- so the session is built
// here around a process that has already exited with status 3 and a stdin that
// refuses the write, which is exactly the state the race leaves.
func TestAFailedWriteNamesTheAdaptersExit(t *testing.T) {
	cmd := exec.Command("/bin/sh", "-c", "exit 3")
	if err := cmd.Start(); err != nil {
		t.Fatalf("starting the stand-in adapter: %v", err)
	}
	s := &Session{
		cmd:      cmd,
		stdin:    brokenPipe{},
		answers:  make(chan answer, 1),
		done:     make(chan struct{}),
		cancel:   func() {},
		timeout:  time.Second,
		launched: time.Now(),
		waited:   make(chan struct{}),
	}
	_, err := s.exchange(DescribeRequest{}, KindDescribe)
	if err == nil {
		t.Fatal("a write into a broken pipe must fail the exchange")
	}
	got := err.Error()
	for _, want := range []string{"writing describe to the adapter failed", "after it was launched", "exit status 3"} {
		if !strings.Contains(got, want) {
			t.Errorf("the write failure lacks %q: %v", want, err)
		}
	}
	if !errors.Is(err, syscall.EPIPE) {
		t.Errorf("the write failure must still wrap the pipe error, so a caller can test for it: %v", err)
	}
}
