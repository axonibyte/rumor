package drive_test

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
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

// waitWithin waits for the driver to exit, BOUNDED, and reports whether it
// did. An unbounded Wait turned a driver hung in Close into a `go test` that
// sat until its own 10m panic and named nothing (rook, coop r13.1/28): the
// verdict has to arrive as this arm's failure, by name, in seconds.
func waitWithin(cmd *exec.Cmd, d time.Duration) bool {
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	select {
	case <-done:
		return true
	case <-time.After(d):
		_ = cmd.Process.Kill()
		<-done
		return false
	}
}

// forkingToy writes a stand-in for `toy` that FORKS before it becomes the toy:
// a `sleep` in the background, its pid written to a file, then `exec` of the
// real toy. So the process the driver starts and records is the toy itself,
// and the sleep is its child -- a GRANDCHILD of the driver, in the toy's
// process group, whose pid the driver never sees.
//
// WHY A GRANDCHILD (quill, coop r13/37 and r13/46): Close kills the toy's
// whole process GROUP, and an arm that watches only the pid the driver
// recorded cannot tell that from killing the toy alone -- narrowing the kill
// from group to child passed green. Only a process in the group that is NOT
// the recorded pid can see the difference. Two commands, not one, because an
// `sh` given a single command execs it and forks nothing.
//
// The stand-in shadows `toy` on the driver's PATH; examples/toy-http is not
// touched, so its byte-equality with examples/toy holds.
func forkingToy(t *testing.T) (binDir, pidFile string) {
	t.Helper()
	binDir = t.TempDir()
	pidFile = filepath.Join(binDir, "grandchild.pid")
	script := "#!/bin/sh\nsleep 600 &\necho $! > '" + pidFile + "'\nexec '" + filepath.Join(suiteDir, "toy") + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(binDir, "toy"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return binDir, pidFile
}

// startDriver spawns `rumor drive http examples/toy-http` with TOY_ADDR unset
// and the forking stand-in first on PATH, asks for one session so the driver
// starts its own toy, and returns the driver, its stdin, the toy's pid and
// state directory as the driver reported them, and the grandchild's pid as
// the stand-in wrote it.
func startDriver(t *testing.T) (*exec.Cmd, io.WriteCloser, int, string, int) {
	t.Helper()
	binDir, pidFile := forkingToy(t)
	cmd := exec.Command(rumorBin, "drive", "http", "../../examples/toy-http")
	cmd.Env = []string{}
	for _, kv := range os.Environ() {
		switch {
		case strings.HasPrefix(kv, "TOY_ADDR="):
		case strings.HasPrefix(kv, "PATH="):
			cmd.Env = append(cmd.Env, "PATH="+binDir+string(os.PathListSeparator)+strings.TrimPrefix(kv, "PATH="))
		default:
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
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = waitWithin(cmd, 10*time.Second) })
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
	// The toy answered the session, so the stand-in has already written the
	// grandchild's pid and exec'd: the file is read once, not polled.
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("the forking stand-in wrote no grandchild pid (%v), so the driver did not start it and the group half cannot be checked", err)
	}
	gpid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || gpid == pid {
		t.Fatalf("the grandchild pid %q is not a process distinct from the toy (pid %d)", raw, pid)
	}
	if !alive(gpid) {
		t.Fatalf("the grandchild (pid %d) is not alive, so this arm would pass for a kill that reached nothing", gpid)
	}
	t.Cleanup(func() { _ = syscall.Kill(gpid, syscall.SIGKILL) })
	return cmd, in, pid, m[2], gpid
}

// A SYSTEM THE DRIVER STARTED DOES NOT OUTLIVE IT, on every exit path (rook,
// coop r13.1/23): stdin closed (the engine's own stop), SIGTERM, and SIGKILL
// past the engine's grace. Each case first asserts the toy AND a grandchild
// it forked are ALIVE, so a driver that started nothing cannot pass it; then
// that the toy's pid is gone with time allowed to pass, and -- for the two
// paths the driver handles itself -- that the GRANDCHILD is gone too (the
// group kill, which the toy's own pid cannot see: quill, coop r13/46) and the
// state directory is removed. The driver's exit is waited on with a bound, so
// a driver hung in Close fails here by name.
//
// WHAT THIS DOES NOT PROVE, for SIGKILL: a SIGKILLed driver runs no Close.
// The parent-death signal kills the toy, its direct child, and reaches
// nothing further, so the GRANDCHILD SURVIVES that path, and so does the state
// directory. Measured, not assumed: the sleep was alive 2s after the driver
// was killed (rook, coop r13, 2026-12-22). Nothing in the driver covers it;
// it is a finding for the room, not a cell this arm can hold, so the SIGKILL
// case asserts the toy only and kills the residue itself.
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
		cmd, in, pid, dir, gpid := startDriver(t)
		c.stop(cmd, in)
		if !waitWithin(cmd, 15*time.Second) {
			t.Errorf("%s: the driver did not exit within 15s of being stopped, so it hung (in Close, if a stop path reached it) and was killed here", c.name)
		}
		if !goneWithin(pid, 5*time.Second) {
			t.Errorf("%s: the toy the driver started (pid %d) is still alive 5s after the driver stopped", c.name, pid)
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
		if c.clean {
			if !goneWithin(gpid, 5*time.Second) {
				t.Errorf("%s: the toy's own child (pid %d, in its process group, not the pid the driver recorded) is still alive 5s after the driver stopped: the driver killed the toy, not its group", c.name, gpid)
			}
			if _, err := os.Stat(dir); !os.IsNotExist(err) {
				t.Errorf("%s: the state directory %s survives the driver (%v)", c.name, dir, err)
			}
		} else {
			_ = syscall.Kill(gpid, syscall.SIGKILL)
			_ = os.RemoveAll(dir)
		}
		proof.Logf(t, "PROOF %s: the toy started by the driver (pid %d) was alive and is gone; its grandchild (pid %d) checked %v, state removed %v", c.name, pid, gpid, c.clean, c.clean)
	}
}
