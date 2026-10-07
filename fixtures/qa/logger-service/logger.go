package main

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"strings"
	"time"
)

// Entry is one structured log line.
type Entry struct {
	TS      string `json:"ts"`
	Level   string `json:"level"`
	Msg     string `json:"msg"`
	Service string `json:"service"`
}

var levels = map[string]bool{"debug": true, "info": true, "warn": true, "error": true}

// Normalize turns one input line {"level","msg"} into an Entry. A line that is not JSON becomes an info entry with the line as message. An unknown level becomes info. FIXTURE_BUG=1 simulates the bug/drop-errors branch: error entries are dropped.
func Normalize(line string, now time.Time) (Entry, bool) {
	e := Entry{TS: now.UTC().Format(time.RFC3339), Service: "logger-service"}
	var in struct{ Level, Msg string }
	if err := json.Unmarshal([]byte(line), &in); err != nil {
		e.Level, e.Msg = "info", strings.TrimSpace(line)
	} else {
		e.Level, e.Msg = strings.ToLower(in.Level), in.Msg
	}
	if !levels[e.Level] {
		e.Level = "info"
	}
	if os.Getenv("FIXTURE_BUG") == "1" && e.Level == "error" {
		return Entry{}, false
	}
	return e, e.Msg != ""
}

// Consume reads lines until r ends and writes one JSON line per entry to w.
func Consume(r io.Reader, w io.Writer, now func() time.Time) error {
	enc := json.NewEncoder(w)
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		if e, ok := Normalize(sc.Text(), now()); ok {
			if err := enc.Encode(e); err != nil {
				return err
			}
		}
	}
	return sc.Err()
}

// Heartbeat returns the entry written on every heartbeat tick.
func Heartbeat(now time.Time) Entry {
	return Entry{TS: now.UTC().Format(time.RFC3339), Level: "info", Msg: "heartbeat", Service: "logger-service"}
}
