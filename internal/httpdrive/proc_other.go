//go:build !linux && !freebsd

package httpdrive

import "syscall"

// childAttrs puts a started system in its own process group. This platform
// has no parent-death signal, so a driver killed outright leaves its system
// running; Linux and FreeBSD do not.
func childAttrs() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}
