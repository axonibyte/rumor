package httpdrive

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// StartTimeout bounds how long a started system may take to print its
// address. 20s, cmd/toy-adapter's startTimeout and
// internal/rollback/toyrestart's, deliberately: that adapter's own rule is that
// two budgets for one readiness are two answers to "is the system slow or
// stuck", and a driver that gave up first would fail, under load, a run the
// toy's adapter finishes. The arm beside this starts a system that answers
// after 11s.
const StartTimeout = 20 * time.Second

// ensureBase gives the driver an address: the one it was handed, or one a
// declared [http.start] prints. LAZY, so a `describe` -- all `rumor validate`
// asks of an adapter spawned alone -- starts nothing.
func (d *Driver) ensureBase() error {
	if d.base != "" {
		return nil
	}
	if d.b.HTTP == nil || d.b.HTTP.Start == nil {
		return fmt.Errorf("no base address: the environment variable the bindings name in [http].base_env is unset, and they declare no [http.start]")
	}
	st := d.b.HTTP.Start
	dir, err := os.MkdirTemp("", "rumor-drive-*")
	if err != nil {
		return fmt.Errorf("making a state directory: %w", err)
	}
	d.stateDir = dir
	args := make([]string, 0, len(st.Command)+2)
	for _, a := range st.Command {
		if a == "{state}" {
			a = filepath.Join(dir, "state.json")
		}
		args = append(args, a)
	}
	if st.ZoneEnv != "" {
		if z := os.Getenv(st.ZoneEnv); z != "" {
			args = append(args, st.ZoneFlag, z)
		}
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.SysProcAttr = childAttrs()
	out, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("piping %s: %w", args[0], err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting %s: %w", args[0], err)
	}
	d.child = cmd
	// THE PID AND THE DIRECTORY ARE SAID, on stderr, which the contract keeps
	// free text: an arm checks that this exact process is gone, by the pid it
	// recorded and not by a name another process could share (rook, coop
	// r13.1/23).
	fmt.Fprintf(os.Stderr, "drive http: started %s pid %d state %s\n", args[0], cmd.Process.Pid, dir)
	type line struct {
		s   string
		err error
	}
	ch := make(chan line, 1)
	go func() {
		l, rerr := bufio.NewReader(out).ReadString('\n')
		ch <- line{l, rerr}
	}()
	select {
	case l := <-ch:
		if l.err != nil {
			return fmt.Errorf("reading the address %s printed: %w", args[0], l.err)
		}
		addr := AddressOf(l.s)
		if addr == "" {
			return fmt.Errorf("%s printed %q, which names no address", args[0], strings.TrimSpace(l.s))
		}
		d.base = BaseURL(addr)
		return nil
	case <-time.After(StartTimeout):
		return fmt.Errorf("%s printed no address in %s", args[0], StartTimeout)
	}
}

// Close stops a system this driver started and removes its state directory,
// in that order: the system holds its state file open and writes it.
//
// THE WHOLE PROCESS GROUP IS KILLED, so a system that forked goes with it, and
// Close is safe to call twice: once from a signal and again as Run unwinds.
func (d *Driver) Close() {
	d.closing.Do(func() {
		if d.child != nil && d.child.Process != nil {
			_ = syscall.Kill(-d.child.Process.Pid, syscall.SIGKILL)
			_ = d.child.Wait()
		}
		if d.stateDir != "" {
			_ = os.RemoveAll(d.stateDir)
		}
	})
}

// AddressOf is the first field of a line that looks like host:port -- the
// toy adapter's own rule, so the two read a started system's line alike.
func AddressOf(line string) string {
	for _, field := range strings.Fields(line) {
		if strings.Contains(field, ":") && !strings.HasSuffix(field, ":") && !strings.Contains(field, "=") {
			return field
		}
	}
	return ""
}

// BaseURL makes an address a base URL: a bare host:port, as TOY_ADDR and a
// started system's line carry it, gains http://.
func BaseURL(addr string) string {
	if strings.HasPrefix(addr, "http://") || strings.HasPrefix(addr, "https://") {
		return strings.TrimRight(addr, "/")
	}
	return "http://" + strings.TrimRight(addr, "/")
}
