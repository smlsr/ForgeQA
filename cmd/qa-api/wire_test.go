package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

func wireEnv(kv ...string) func(string) string {
	m := map[string]string{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return func(k string) string { return m[k] }
}

func TestWire_AC4_devFallsBackToFake(t *testing.T) {
	var logs bytes.Buffer
	deps, err := buildDepsFrom(context.Background(), ports.NewRegistry(), wireEnv("QA_ENV", "dev"), zerolog.New(&logs))
	if err != nil {
		t.Fatalf("buildDepsFrom: %v", err)
	}
	if _, ok := deps.Runs.(*fakes.Runs); !ok {
		t.Fatalf("Deps.Runs = %T, want *fakes.Runs", deps.Runs)
	}
	var found bool
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		var rec map[string]string
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		if rec["message"] == "port_using_fake" && rec["port"] == "runs" && rec["level"] == "warn" && rec["service"] == "qa-api" {
			found = true
		}
	}
	if !found {
		t.Errorf("no warn log port_using_fake names runs:\n%s", logs.String())
	}
}

func TestWire_AC4_prodWithoutImplementationFails(t *testing.T) {
	var logs bytes.Buffer
	_, err := buildDepsFrom(context.Background(), ports.NewRegistry(), wireEnv("QA_ENV", "prod"), zerolog.New(&logs))
	if err == nil || !strings.Contains(err.Error(), "runs") {
		t.Fatalf("err = %v, want a startup error naming runs", err)
	}
	if strings.Contains(logs.String(), "port_using_fake") {
		t.Errorf("a fake was used outside dev:\n%s", logs.String())
	}
}

func TestWire_AC4_buildDepsStartsFromAnEmptyRegistry(t *testing.T) {
	deps, err := buildDeps(context.Background(), wireEnv("QA_ENV", "dev"), zerolog.Nop())
	if err != nil {
		t.Fatalf("buildDeps: %v", err)
	}
	if deps.Runs == nil {
		t.Errorf("Deps.Runs is nil under QA_ENV=dev")
	}
}
