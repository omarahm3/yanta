//go:build windows

package mcpbridge

import "os"

// processAlive reports whether the discovery file's PID is a live process. It
// gates the bridge before the bearer token is sent. On Windows, os.FindProcess
// opens the process handle and returns an error once the process is gone, so a
// nil error means it is alive. We release the handle immediately since we only
// needed the liveness answer.
//
// ponytail: the process owner is not checked, so another user's live process
// with a reused PID passes; compare the process token SID if that matters.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	_ = p.Release()
	return true
}
