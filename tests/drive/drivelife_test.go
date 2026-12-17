package drive_test

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

var startedLine = regexp.MustCompile(`drive http: started \S+ pid (\d+) state (\S+)`)

// alive reports whether a pid names a live process, by signal 0 -- the pid the
// driver RECORDED, never a name another process could share (rook, coop
// r13.1/23).
func alive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}

// goneWithin waits for a pid to stop being alive, allowing time to pass: a kill
// is not instant, and asserting at once would call a dying process a stray.
func goneWithin(pid int, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if !alive(pid) {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return !alive(pid)
}

// startDriver spawns `rumor drive http examples/toy-http` with TOY_ADDR unset,
// asks for one session so the driver starts its own toy, and returns the
// driver, its stdin, and the toy's pid and state directory as the driver
// reported them.
func startDriver(t *testing.T) (*exec.Cmd, io.WriteCloser, int, string) {
	t.Helper()
	cmd := exec.Command(rumorBin, "drive", "http", "../../examples/toy-http")
	cmd.Env = []string{}
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "TOY_ADDR=") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	errp, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	if _, err := io.WriteString(in, `{"kind":"session","contract":"`+wire.ContractVersion+`","id":"s1","actor":"alice","context":"api"}`+"\n"); err != nil {
		t.Fatal(err)
	}
	stderr := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(errp)
		for sc.Scan() {
			if startedLine.MatchString(sc.Text()) {
				stderr <- sc.Text()
				break
			}
		}
		_, _ = io.Copy(io.Discard, errp)
	}()
	line, rerr := bufio.NewReader(out).ReadString('\n')
	if rerr != nil || !strings.Contains(line, `"kind":"error"`) && !strings.Contains(line, `"kind":"session"`) {
		t.Fatalf("the driver answered %q (%v) to a session", line, rerr)
	}
	go func() { _, _ = io.Copy(io.Discard, out) }()
	var started string
	select {
	case started = <-stderr:
	case <-time.After(10 * time.Second):
		t.Fatal("the driver never said which toy it started, so no pid can be checked")
	}
	m := startedLine.FindStringSubmatch(started)
	pid, _ := strconv.Atoi(m[1])
	if !alive(pid) {
		t.Fatalf("the toy the driver reported (pid %d) is not alive, so this arm would pass for a driver that started nothing", pid)
	}
	if _, err := os.Stat(m[2]); err != nil {
		t.Fatalf("the state directory the driver reported (%s) does not exist: %v", m[2], err)
	}
	return cmd, in, pid, m[2]
}

// A SYSTEM THE DRIVER STARTED DOES NOT OUTLIVE IT, on every exit path (rook,
// coop r13.1/23): stdin closed (the engine's own stop), SIGTERM, and SIGKILL
// past the engine's grace. Each case first asserts the toy is ALIVE, by the pid
// the driver recorded, so a driver that started nothing cannot pass it; then
// that the pid is gone with time allowed to pass, and -- for the two paths the
// driver handles itself -- that its state directory is removed. A SIGKILLed
// driver cannot clean up, so for that path only the pid is asserted: the
// parent-death signal is what kills the toy, and the directory is the one
// residue it leaves, said here rather than hidden.
func TestASystemTheDriverStartedDoesNotOutliveIt(t *testing.T) {
	for _, c := range []struct {
		name  string
		stop  func(*exec.Cmd, io.WriteCloser)
		clean bool
	}{
		{"stdin closed", func(_ *exec.Cmd, in io.WriteCloser) { _ = in.Close() }, true},
		{"SIGTERM", func(cmd *exec.Cmd, _ io.WriteCloser) { _ = cmd.Process.Signal(syscall.SIGTERM) }, true},
		{"SIGKILL", func(cmd *exec.Cmd, _ io.WriteCloser) { _ = cmd.Process.Kill() }, false},
	} {
		cmd, in, pid, dir := startDriver(t)
		c.stop(cmd, in)
		_ = cmd.Wait()
		if !goneWithin(pid, 5*time.Second) {
			t.Errorf("%s: the toy the driver started (pid %d) is still alive 5s after the driver stopped", c.name, pid)
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
		if c.clean {
			if _, err := os.Stat(dir); !os.IsNotExist(err) {
				t.Errorf("%s: the state directory %s survives the driver (%v)", c.name, dir, err)
			}
		} else {
			_ = os.RemoveAll(dir)
		}
		proof.Logf(t, "PROOF %s: the toy started by the driver (pid %d) was alive and is gone, state removed %v", c.name, pid, c.clean)
	}
}
