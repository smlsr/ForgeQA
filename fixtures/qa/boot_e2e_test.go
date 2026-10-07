//go:build e2e

package qafixtures

import (
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestFixtures_AC3_E2E_AllSixRespondWithinNinetySeconds boots every fixture with docker compose and polls the
// healthchecks. Run it with: go test -tags e2e ./fixtures/qa -run AC3_E2E -timeout 15m
func TestFixtures_AC3_E2E_AllSixRespondWithinNinetySeconds(t *testing.T) {
	script, err := filepath.Abs(filepath.Join(root, "fixtures/qa/fixtures.sh"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = exec.Command(script, "down").Run() })
	if out, err := exec.Command(script, "up").CombinedOutput(); err != nil {
		t.Fatalf("fixtures.sh up: %v\n%s", err, out)
	}
	start := time.Now()
	out, err := exec.Command(script, "health").CombinedOutput()
	if err != nil {
		t.Fatalf("fixtures.sh health: %v\n%s", err, out)
	}
	if took := time.Since(start); took > 90*time.Second {
		t.Fatalf("healthchecks took %s, want at most 90 s\n%s", took, out)
	}
}
