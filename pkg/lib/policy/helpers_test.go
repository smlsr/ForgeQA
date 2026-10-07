package policy

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

func testOverlay() Overlay {
	return Overlay{
		WriteAllow:  []string{"tests/**", "**/*_test.go"},
		EgressAllow: []string{"registry.npmjs.org"},
	}
}

func evaluate(t *testing.T, e *Engine, in common.PolicyInput) common.PolicyDecision {
	t.Helper()
	d, err := e.Evaluate(context.Background(), in)
	if err != nil {
		t.Fatalf("Evaluate(%+v): %v", in, err)
	}
	return d
}

func hasReason(d common.PolicyDecision, want string) bool { return slices.Contains(d.Reasons, want) }

func hasReasonPrefix(d common.PolicyDecision, prefix string) bool {
	return slices.ContainsFunc(d.Reasons, func(r string) bool { return strings.HasPrefix(r, prefix) })
}

func logCtx() (context.Context, *bytes.Buffer) {
	var buf bytes.Buffer
	l := log.New("qa-test", "policy", log.WithOutput(&buf), log.WithLevel(zerolog.DebugLevel))
	return log.WithCtx(context.Background(), l), &buf
}
