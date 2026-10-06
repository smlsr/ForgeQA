//go:build !linux

package policy

import "time"

// threadCPUTime has no portable per-thread CPU clock outside Linux; the budget test falls back
// to wall-clock time there.
func threadCPUTime() (time.Duration, bool) { return 0, false }
