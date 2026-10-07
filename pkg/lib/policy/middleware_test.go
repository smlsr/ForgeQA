package policy

import (
	"context"
	"errors"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

type failingPolicy struct{}

func (failingPolicy) Evaluate(context.Context, common.PolicyInput) (common.PolicyDecision, error) {
	return common.PolicyDecision{Allow: true}, errors.New("boom")
}

func TestPolicy_Middleware_HooksAllowAndDeny(t *testing.T) {
	root := t.TempDir()
	run := common.PolicyRun{ProjectID: "p1", TicketRef: "ABC-1", Stage: common.StageID("author")}
	mw := NewMiddleware(New(WithOverlay(testOverlay()), WithRoot(root)), run, root)
	ctx := context.Background()

	if err := mw.Write(ctx, "tests/a_test.go"); err != nil {
		t.Errorf("Write in scope: %v", err)
	}
	if err := mw.Exec(ctx, []string{"git", "status"}); err != nil {
		t.Errorf("Exec git status: %v", err)
	}
	if err := mw.Network(ctx, "registry.npmjs.org"); err != nil {
		t.Errorf("Network allowed host: %v", err)
	}

	checks := map[string]error{
		"write":   mw.Write(ctx, "src/main.go"),
		"exec":    mw.Exec(ctx, []string{"git", "push"}),
		"network": mw.Network(ctx, "evil.test"),
		"delete":  mw.Delete(ctx, "tests/a_test.go"),
	}
	for kind, err := range checks {
		var denied *DeniedError
		if !errors.As(err, &denied) || !errors.Is(err, ports.ErrPolicyDenied) {
			t.Errorf("%s: err = %v, want a DeniedError matching ErrPolicyDenied", kind, err)
			continue
		}
		if denied.Input.Kind != kind || denied.Input.Run.TicketRef != "ABC-1" {
			t.Errorf("%s: denied input = %+v, want the run attached", kind, denied.Input)
		}
		if !strings.Contains(err.Error(), kind+" denied") {
			t.Errorf("%s: message %q does not name the kind", kind, err.Error())
		}
	}
}

func TestPolicy_Middleware_EngineFailureIsADenial(t *testing.T) {
	ctx := context.Background()
	mw := NewMiddleware(New(WithRego("package forge.qa\n\nallow if {\n")), common.PolicyRun{}, t.TempDir())
	err := mw.Write(ctx, "tests/a_test.go")
	var denied *DeniedError
	if !errors.As(err, &denied) || denied.Decision.Allow || !hasReason(denied.Decision, "policy_error") || denied.Err == nil {
		t.Fatalf("Write with a broken policy: %v", err)
	}
	if !errors.Is(err, ports.ErrPolicyDenied) {
		t.Error("an engine failure must still match ErrPolicyDenied")
	}

	err = NewMiddleware(failingPolicy{}, common.PolicyRun{}, "").Exec(ctx, []string{"go", "test"})
	if !errors.As(err, &denied) || denied.Decision.Allow {
		t.Errorf("a failing policy that says allow must still be denied: %v", err)
	}

	err = NewMiddleware(nil, common.PolicyRun{}, "").Network(ctx, "x")
	if !errors.As(err, &denied) {
		t.Errorf("a middleware without a policy must deny: %v", err)
	}
	var none *Middleware
	if err := none.Exec(ctx, []string{"go"}); err == nil {
		t.Error("a nil middleware must deny")
	}
	if err := none.Write(ctx, "tests/a_test.go"); err == nil {
		t.Error("a nil middleware must deny writes")
	}
}

func TestPolicy_Middleware_UnresolvablePathIsDenied(t *testing.T) {
	root := t.TempDir()
	mw := NewMiddleware(New(WithOverlay(testOverlay()), WithRoot(root)), common.PolicyRun{}, root)
	err := mw.Write(context.Background(), "tests/a\x00b")
	var denied *DeniedError
	if !errors.As(err, &denied) || !hasReason(denied.Decision, "realpath_error") {
		t.Errorf("Write with an invalid path: %v, want realpath_error", err)
	}
}
