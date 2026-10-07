package common

import (
	"encoding/json"
	"testing"
	"time"
)

func TestTimestamp_marshalsRFC3339UTC(t *testing.T) {
	zone := time.FixedZone("x", 5*3600+1800)
	ts := NewTimestamp(time.Date(2026, 10, 6, 23, 30, 15, 500_000_000, zone))
	out, err := json.Marshal(ts)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != `"2026-10-06T18:00:15.5Z"` {
		t.Fatalf("got %s", out)
	}
	// A Timestamp built directly from a non-UTC time still marshals as UTC.
	out, _ = json.Marshal(Timestamp{time.Date(2026, 1, 1, 1, 0, 0, 0, zone)})
	if string(out) != `"2025-12-31T19:30:00Z"` {
		t.Fatalf("got %s", out)
	}
}

func TestTimestamp_unmarshalConvertsToUTC(t *testing.T) {
	var ts Timestamp
	if err := json.Unmarshal([]byte(`"2026-10-06T20:00:00+02:00"`), &ts); err != nil {
		t.Fatal(err)
	}
	if ts.Location() != time.UTC || ts.Hour() != 18 {
		t.Fatalf("got %s", ts.Time)
	}
	for _, bad := range []string{`"yesterday"`, `12`, `"2026-10-06"`} {
		if err := json.Unmarshal([]byte(bad), &ts); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}

func TestTimestamp_optionalFieldOmitted(t *testing.T) {
	out, err := json.Marshal(Run{ID: "r", ProjectID: "p", TicketRef: "T-1", Pass: 1, Mode: RunModeFresh, Status: RunStatusQueued})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(out, &m)
	if _, has := m["startedAt"]; has {
		t.Fatalf("startedAt should be omitted: %s", out)
	}
}
