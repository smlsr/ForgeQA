// Command logger-service is a log consumer with no HTTP surface and no UI: it reads lines from
// stdin, writes one JSON line per entry to stdout and a heartbeat line every HEARTBEAT_MS (default
// 1000), and touches HEARTBEAT_FILE on each beat when set. FIXTURE_BUG=1 drops error entries.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"sync"
	"time"
)

func main() {
	every := time.Second
	if ms, err := strconv.Atoi(os.Getenv("HEARTBEAT_MS")); err == nil && ms > 0 {
		every = time.Duration(ms) * time.Millisecond
	}
	var mu sync.Mutex
	out := &lockedWriter{mu: &mu}
	beatFile := os.Getenv("HEARTBEAT_FILE")
	go func() {
		for range time.Tick(every) {
			b, _ := json.Marshal(Heartbeat(time.Now()))
			fmt.Fprintln(out, string(b))
			if beatFile != "" {
				_ = os.WriteFile(beatFile, b, 0o600)
			}
		}
	}()
	if err := Consume(os.Stdin, out, time.Now); err != nil {
		fmt.Fprintln(os.Stderr, "logger-service:", err)
		os.Exit(1)
	}
	select {}
}

type lockedWriter struct{ mu *sync.Mutex }

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return os.Stdout.Write(p)
}
