package integrity

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

// The Integrity conformance suite feeds bare patches and a workspace that does
// not exist, so only the checks that need no git history run here.
func TestIntegrity_PortConformance(t *testing.T) {
	portstest.IntegritySuite(t, func() ports.Integrity {
		return NewChecker(Options{Checks: []string{CheckAllowlist, CheckTestRemoved, CheckAssertionDensity, CheckSnapshots, CheckAntiPatterns}})
	})
}

func TestIntegrity_ExecRunner(t *testing.T) {
	r := ExecRunner{Commands: map[string][]string{
		"gremlins": {"sh", "-c", `echo progress; echo "{\"killed\": $(echo "$FORGE_QA_MUTATION_FILES" | wc -l), \"total\": $FORGE_QA_MUTATION_MAX}"`},
		"stryker":  {"sh", "-c", "echo not json"},
		"mutmut":   {"sh", "-c", "sleep 5"},
		"bad":      {"sh", "-c", "exit 3"},
	}}
	res, err := r.Run(context.Background(), MutationRequest{Tool: "gremlins", Workspace: t.TempDir(), Files: []string{"a.go", "b.go"}, MaxMutants: 20})
	if err != nil || res.Killed != 2 || res.Total != 20 {
		t.Fatalf("gremlins: %+v %v", res, err)
	}
	if _, err := r.Run(context.Background(), MutationRequest{Tool: "stryker", Workspace: t.TempDir()}); err == nil || !strings.Contains(err.Error(), "no summary line") {
		t.Errorf("stryker: %v", err)
	}
	if _, err := r.Run(context.Background(), MutationRequest{Tool: "bad", Workspace: t.TempDir()}); err == nil {
		t.Error("a failing tool reported a result")
	}
	if _, err := r.Run(context.Background(), MutationRequest{Tool: "unknown", Workspace: t.TempDir()}); err == nil {
		t.Error("a tool without a command reported a result")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := r.Run(ctx, MutationRequest{Tool: "mutmut", Workspace: t.TempDir()}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("mutmut over the cap: %v", err)
	}
}
