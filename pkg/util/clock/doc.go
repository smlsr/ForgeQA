// Package clock abstracts time so code that sleeps, retries or expires things
// can be tested without waiting.
//
// Production code takes a Clock and uses Real. Tests pass a Fake, whose time
// moves only through Advance, Set or Sleep, so a test that "waits" a minute
// finishes instantly and reads back exactly what was slept.
package clock
