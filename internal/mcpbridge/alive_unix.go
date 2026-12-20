//go:build !windows

package mcpbridge

import (
	"os"
	"syscall"
)

// processAlive reports whether the discovery file's PID is a live process this
// user owns. It gates the bridge before the bearer token is sent. On Unix,
// os.FindProcess always succeeds, so we probe with signal 0 (the null signal):
// the kernel runs its existence and permission checks without delivering
// anything, and EPERM, meaning another user's process, also counts as not
// alive. A PID reused by another of this user's processes still passes.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return p.Signal(syscall.Signal(0)) == nil
}
