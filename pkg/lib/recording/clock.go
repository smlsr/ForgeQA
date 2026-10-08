package recording

import "time"

// Timer is a pending AfterFunc call.
type Timer interface {
	// Stop prevents the call if it has not run.
	Stop() bool
}

// Clock is the source of time and the cap timer; tests drive it by hand.
type Clock interface {
	Now() time.Time
	AfterFunc(d time.Duration, f func()) Timer
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

func (realClock) AfterFunc(d time.Duration, f func()) Timer { return time.AfterFunc(d, f) }
