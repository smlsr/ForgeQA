//go:build linux

package policy

import (
	"syscall"
	"time"
	"unsafe"
)

const clockThreadCPUTimeID = 3

// threadCPUTime returns the CPU time consumed by the calling OS thread. The caller must hold
// runtime.LockOSThread so that both readings of a measurement come from the same thread.
// Unlike wall-clock time it does not grow while the scheduler runs another process, which is
// what makes a latency budget checkable on a loaded CI runner.
func threadCPUTime() (time.Duration, bool) {
	var ts syscall.Timespec
	_, _, errno := syscall.Syscall(syscall.SYS_CLOCK_GETTIME, clockThreadCPUTimeID, uintptr(unsafe.Pointer(&ts)), 0)
	if errno != 0 {
		return 0, false
	}
	return time.Duration(ts.Nano()), true
}
