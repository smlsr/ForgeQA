package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var fixed = time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)

func runLines(t *testing.T, in string) []Entry {
	t.Helper()
	var out bytes.Buffer
	if err := Consume(strings.NewReader(in), &out, func() time.Time { return fixed }); err != nil {
		t.Fatal(err)
	}
	var entries []Entry
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if l == "" {
			continue
		}
		var e Entry
		if err := json.Unmarshal([]byte(l), &e); err != nil {
			t.Fatalf("stdout line %q is not JSON: %v", l, err)
		}
		entries = append(entries, e)
	}
	return entries
}

// @ac AC-1
func TestLogger_AC1_WritesOneJSONLinePerEntry(t *testing.T) {
	got := runLines(t, `{"level":"warn","msg":"slow"}`+"\n"+`{"level":"info","msg":"ready"}`+"\n")
	if len(got) != 2 || got[0].Level != "warn" || got[1].Msg != "ready" || got[0].Service != "logger-service" || got[0].TS != "2026-01-05T09:00:00Z" {
		t.Fatalf("entries = %+v", got)
	}
}

// @ac AC-2
func TestLogger_AC2_ErrorEntriesAreKept(t *testing.T) {
	got := runLines(t, `{"level":"error","msg":"disk full"}`+"\n")
	if len(got) != 1 || got[0].Level != "error" {
		t.Fatalf("error entry lost: %+v", got)
	}
}

// @ac AC-3
func TestLogger_AC3_PlainTextAndUnknownLevelsBecomeInfo(t *testing.T) {
	got := runLines(t, "just text\n"+`{"level":"LOUD","msg":"x"}`+"\n\n")
	if len(got) != 2 || got[0].Level != "info" || got[0].Msg != "just text" || got[1].Level != "info" {
		t.Fatalf("entries = %+v", got)
	}
}

// @ac AC-4
func TestLogger_AC4_HeartbeatIsAnInfoEntry(t *testing.T) {
	if hb := Heartbeat(fixed); hb.Level != "info" || hb.Msg != "heartbeat" {
		t.Fatalf("heartbeat = %+v", hb)
	}
}

func TestFlaky_SinkOrdering(t *testing.T) {
	if os.Getenv("FIXTURE_FLAKY") != "1" {
		t.Skip("set FIXTURE_FLAKY=1 to enable the flaky test")
	}
	marker := filepath.Join(os.TempDir(), "logger-service-flaky.marker")
	if _, err := os.Stat(marker); err != nil {
		if werr := os.WriteFile(marker, nil, 0o600); werr != nil {
			t.Fatal(werr)
		}
		t.Fatal("first attempt fails by design; the retry passes")
	}
	_ = os.Remove(marker)
}
