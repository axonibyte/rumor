package proof

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Box is this box's state at this second: the UTC time, the kernel's load
// averages and the number of processes this jail sees (rumor#222). It exists
// for a cell that fails on a runner fault, because the fault's subject is the
// box: two binaries sharing no code failed on the driver's own bound in one
// second on sll-driver-01 (fable, coop rumor/2758), and the figures at that
// second are the only ones that can say what the box was doing. A figure that
// cannot be read says so rather than reading as zero.
func Box() string {
	at := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	var load, procs string
	if out, err := exec.Command("sysctl", "-n", "vm.loadavg").Output(); err == nil {
		load = strings.TrimSpace(string(out))
	} else {
		load = fmt.Sprintf("unread (%v)", err)
	}
	if out, err := exec.Command("ps", "-ax", "-o", "pid=").Output(); err == nil {
		procs = fmt.Sprint(len(strings.Fields(string(out))))
	} else {
		procs = fmt.Sprintf("unread (%v)", err)
	}
	return fmt.Sprintf("box at %s: load %s, %s processes in this jail", at, load, procs)
}

// AtRunnerFault returns the box's state, bracketed, when err is or wraps an
// error that reports itself a runner fault, and "" otherwise -- so a cell can
// write t.Fatalf("...: %v%s", err, proof.AtRunnerFault(err)) and print the box
// only beside the fault it describes. It asks for a RunnerFault() method
// through errors.As, the way internal/shrink asks internal/browser's
// DriverBoundError, so it matches no wording and needs no browser type.
func AtRunnerFault(err error) string {
	var rf interface{ RunnerFault() bool }
	if err == nil || !errors.As(err, &rf) || !rf.RunnerFault() {
		return ""
	}
	return " [" + Box() + "]"
}
