//go:build linux || freebsd

package httpdrive

import "syscall"

// childAttrs puts a started system in its own process group, so a stop kills
// a system that forked too, and asks the kernel to kill it when the driver
// dies -- the one exit path the driver cannot clean up after itself, a
// SIGKILL past the engine's stop grace (rook, coop r13.1/23).
func childAttrs() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
}
