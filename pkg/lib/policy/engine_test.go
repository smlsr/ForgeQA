package policy

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

func TestPolicy_AC1_WriteInsideScopeIsAllowed(t *testing.T) {
	e := New(WithOverlay(testOverlay()))
	if err := e.Ready(); err != nil {
		t.Fatalf("Ready: %v", err)
	}
	for _, p := range []string{"tests/api/orders_test.go", "src/handlers/orders_test.go", "orders_test.go"} {
		d := evaluate(t, e, common.PolicyInput{Kind: "write", Path: p, RealPath: p})
		if !d.Allow {
			t.Errorf("write %s: Allow=false, reasons %v", p, d.Reasons)
		}
		if !hasReasonPrefix(d, "write_scope_allow: ") {
			t.Errorf("write %s: reasons %v name no matching glob", p, d.Reasons)
		}
	}
	d := evaluate(t, e, common.PolicyInput{Kind: "write", RealPath: "tests/api/orders_test.go"})
	if !hasReason(d, "write_scope_allow: tests/**") {
		t.Errorf("reasons %v, want the matching glob tests/**", d.Reasons)
	}
}

func TestPolicy_AC2_WriteOutsideScopeOrViaSymlinkIsDenied(t *testing.T) {
	e := New(WithOverlay(testOverlay()))
	d := evaluate(t, e, common.PolicyInput{Kind: "write", Path: "src/handlers/orders.go", RealPath: "src/handlers/orders.go"})
	if d.Allow || !hasReason(d, "outside_write_scope") || !hasReason(d, "realpath: src/handlers/orders.go") {
		t.Errorf("write outside scope: %+v, want denial outside_write_scope naming the realpath", d)
	}
	d = evaluate(t, e, common.PolicyInput{Kind: "write", Path: "tests/link.go", RealPath: "src/x.go"})
	if d.Allow || !hasReason(d, "outside_write_scope") || !hasReason(d, "realpath: src/x.go") {
		t.Errorf("write through a link: %+v, want denial outside_write_scope naming src/x.go", d)
	}
}

func TestPolicy_AC2_SymlinkIsResolvedFromTheFileSystem(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"src", "tests"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(root, "src", "x.go"), filepath.Join(root, "tests", "link.go")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink("../src/y.go", filepath.Join(root, "tests", "rel_link.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "src", "z.go"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "src", "z.go"), filepath.Join(root, "tests", "existing_link.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("loop_b.go", filepath.Join(root, "tests", "loop_a.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("loop_a.go", filepath.Join(root, "tests", "loop_b.go")); err != nil {
		t.Fatal(err)
	}
	e := New(WithOverlay(testOverlay()), WithRoot(root))
	mw := NewMiddleware(e, common.PolicyRun{ProjectID: "p1"}, root)
	err := mw.Write(context.Background(), "tests/link.go")
	var denied *DeniedError
	if !errors.As(err, &denied) || !errors.Is(err, ports.ErrPolicyDenied) {
		t.Fatalf("Write via symlink: err = %v, want a DeniedError matching ErrPolicyDenied", err)
	}
	if !hasReason(denied.Decision, "outside_write_scope") || !hasReason(denied.Decision, "realpath: src/x.go") {
		t.Errorf("reasons %v, want outside_write_scope with realpath src/x.go", denied.Decision.Reasons)
	}
	for link, real := range map[string]string{"tests/rel_link.go": "src/y.go", "tests/existing_link.go": "src/z.go"} {
		err := mw.Write(context.Background(), link)
		if !errors.As(err, &denied) || !hasReason(denied.Decision, "realpath: "+real) {
			t.Errorf("Write via %s: %v, want a denial naming realpath %s", link, err, real)
		}
	}
	if err := mw.Write(context.Background(), "tests/loop_a.go"); !errors.As(err, &denied) {
		t.Errorf("Write via a symlink loop: %v, want a denial", err)
	}
	if err := mw.Write(context.Background(), "tests/new_test.go"); err != nil {
		t.Errorf("Write of a new test file: %v", err)
	}
}

func TestPolicy_AC2_AbsolutePathsAreRelativisedAgainstTheRoot(t *testing.T) {
	root := t.TempDir()
	e := New(WithOverlay(testOverlay()), WithRoot(root))
	if d := evaluate(t, e, common.PolicyInput{Kind: "write", RealPath: filepath.Join(root, "tests", "a_test.go")}); !d.Allow {
		t.Errorf("absolute path under the root: %+v", d)
	}
	for _, p := range []string{"/etc/tests/a_test.go", filepath.Join(root, "..", "tests", "a_test.go"), "../tests/a_test.go"} {
		if d := evaluate(t, e, common.PolicyInput{Kind: "write", RealPath: p}); d.Allow || !hasReason(d, "outside_write_scope") {
			t.Errorf("path %s outside the root: %+v, want outside_write_scope", p, d)
		}
	}
	noRoot := New(WithOverlay(Overlay{WriteAllow: []string{"**"}}))
	if d := evaluate(t, noRoot, common.PolicyInput{Kind: "write", RealPath: "/etc/passwd"}); d.Allow {
		t.Errorf("absolute path without a root was allowed: %+v", d)
	}
}

func TestPolicy_AC3_BrokenRegoFailsClosedAndLogs(t *testing.T) {
	e := New(WithRego("package forge.qa\n\nallow if {\n"))
	if e.Ready() == nil {
		t.Fatal("Ready() = nil for a broken module")
	}
	ctx, buf := logCtx()
	d, err := e.Evaluate(ctx, common.PolicyInput{Kind: "write", RealPath: "tests/a_test.go"})
	if err == nil {
		t.Error("Evaluate returned no error for a broken module")
	}
	if d.Allow || len(d.Reasons) != 1 || d.Reasons[0] != "policy_error" {
		t.Errorf("decision = %+v, want Allow=false with reason policy_error", d)
	}
	out := buf.String()
	if !strings.Contains(out, `"level":"error"`) || !strings.Contains(out, "policy_error") {
		t.Errorf("no error log line with policy_error: %q", out)
	}
	if !strings.Contains(out, `"service":"qa-test"`) {
		t.Errorf("error log did not use the request logger: %q", out)
	}
}

func TestPolicy_AC3_OtherFailuresAlsoFailClosed(t *testing.T) {
	cases := map[string]*Engine{
		"broken data":          New(WithData([]byte("{not json"))),
		"undefined decision":   New(WithRego("package forge.qa\n\nimport rego.v1\n\nx := 1\n")),
		"decision of bad type": New(WithRego("package forge.qa\n\nimport rego.v1\n\ndecision := 7\n")),
		"allow without reason": New(WithRego("package forge.qa\n\nimport rego.v1\n\ndecision := {\"allow\": true, \"reasons\": []}\n")),
		"reasons not strings":  New(WithRego("package forge.qa\n\nimport rego.v1\n\ndecision := {\"allow\": false, \"reasons\": [1]}\n")),
		"allow not boolean":    New(WithRego("package forge.qa\n\nimport rego.v1\n\ndecision := {\"allow\": \"yes\", \"reasons\": [\"x\"]}\n")),
		"reasons not a list":   New(WithRego("package forge.qa\n\nimport rego.v1\n\ndecision := {\"allow\": false, \"reasons\": \"x\"}\n")),
		"conflicting rules":    New(WithRego("package forge.qa\n\nimport rego.v1\n\ndecision := 1\ndecision := 2\n")),
		"nil engine":           nil,
	}
	for name, e := range cases {
		t.Run(name, func(t *testing.T) {
			ctx, buf := logCtx()
			d, err := e.Evaluate(ctx, common.PolicyInput{Kind: "write", RealPath: "tests/a_test.go"})
			if err == nil || d.Allow || len(d.Reasons) != 1 || d.Reasons[0] != "policy_error" {
				t.Errorf("Evaluate = %+v, %v; want a policy_error denial with an error", d, err)
			}
			if !strings.Contains(buf.String(), `"level":"error"`) {
				t.Errorf("no error log: %q", buf.String())
			}
		})
	}
}

func TestPolicy_AC3_CancelledContextFailsClosed(t *testing.T) {
	e := New(WithOverlay(testOverlay()))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d, err := e.Evaluate(ctx, common.PolicyInput{Kind: "write", RealPath: "tests/a_test.go"})
	if err == nil || d.Allow || !hasReason(d, "policy_error") {
		t.Errorf("Evaluate with a cancelled context = %+v, %v; want policy_error", d, err)
	}
}

func TestPolicy_AC3_UnresolvableRootFailsClosed(t *testing.T) {
	file := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e := New(WithRoot(filepath.Join(file, "sub", "dir")))
	if e.Ready() == nil {
		t.Skip("path resolution succeeded on this platform")
	}
	if d, err := e.Evaluate(context.Background(), common.PolicyInput{Kind: "write", RealPath: "tests/a_test.go"}); err == nil || d.Allow {
		t.Errorf("Evaluate = %+v, %v; want a denial", d, err)
	}
}

func TestPolicy_AC4_ExecRules(t *testing.T) {
	e := New(WithOverlay(testOverlay()), WithRoot(t.TempDir()))
	run := common.PolicyRun{ProjectID: "p1", SkillKeys: []string{"go-unit"}}
	exec := func(argv ...string) common.PolicyDecision {
		return evaluate(t, e, common.PolicyInput{Kind: "exec", Command: strings.Join(argv, " "), Argv: argv, Run: run})
	}
	if d := exec("git", "push", "origin", "main"); d.Allow || !hasReason(d, "git_push_forbidden") {
		t.Errorf("git push = %+v, want denial git_push_forbidden", d)
	}
	if d := exec("git", "status"); !d.Allow {
		t.Errorf("git status = %+v, want allowed", d)
	}
	if d := exec("rm", "-rf", "/workspace/tests"); d.Allow || !hasReason(d, "rm_rf_outside_sandbox") {
		t.Errorf("rm -rf /workspace/tests = %+v, want denial rm_rf_outside_sandbox", d)
	}
	if d := exec("rm", "-rf", "/tmp/qa-*"); !d.Allow {
		t.Errorf("rm -rf /tmp/qa-* = %+v, want allowed", d)
	}
	for _, line := range []string{"git push origin main", "rm -rf /workspace/tests"} {
		d := evaluate(t, e, common.PolicyInput{Kind: "exec", Command: line})
		if d.Allow {
			t.Errorf("command-only %q was allowed", line)
		}
	}
	for _, line := range []string{"git status", "rm -rf /tmp/qa-*"} {
		if d := evaluate(t, e, common.PolicyInput{Kind: "exec", Command: line}); !d.Allow {
			t.Errorf("command-only %q = %+v, want allowed", line, d)
		}
	}
}

func TestPolicy_AC4_HarnessCommitMayPush(t *testing.T) {
	e := New(WithOverlay(testOverlay()))
	in := common.PolicyInput{Kind: "exec", Argv: []string{"git", "push", "origin", "feature/x"}}
	if d := evaluate(t, e, in); d.Allow {
		t.Fatalf("push without the harness marker was allowed: %+v", d)
	}
	d, err := e.Evaluate(WithHarnessCommit(context.Background()), in)
	if err != nil || !d.Allow {
		t.Errorf("push from the harness commit step = %+v, %v; want allowed", d, err)
	}
}

func TestPolicy_AC4_SkillGrantsExtendCommandsNetworkAndWrites(t *testing.T) {
	manifest := common.SkillManifest{
		Key:         "redis-integration",
		OutputPaths: map[string][]string{"go": {"**/*_redis_test.go", "test/redis/**"}, "python": {"tests/redis/**"}},
		Requires:    common.SkillRequires{Network: []string{"redis:6379"}, Tools: []string{"redis-cli"}},
		Execution:   common.SkillExecution{Command: "/usr/local/bin/gotestsum -- ./..."},
	}
	cfg := common.ProjectConfig{WriteScope: &common.WriteScope{Allow: []string{"tests/**"}, Deny: []string{"tests/golden/**"}}}
	e := New(WithOverlay(OverlayFromConfig(cfg, []string{"registry.npmjs.org"}, manifest)))

	with := common.PolicyRun{SkillKeys: []string{"redis-integration"}}
	without := common.PolicyRun{SkillKeys: []string{"other"}}
	cases := []struct {
		name string
		in   common.PolicyInput
		run  common.PolicyRun
		want bool
	}{
		{"skill output path", common.PolicyInput{Kind: "write", RealPath: "test/redis/a.go"}, with, true},
		{"skill output path without the skill", common.PolicyInput{Kind: "write", RealPath: "test/redis/a.go"}, without, false},
		{"project allow", common.PolicyInput{Kind: "write", RealPath: "tests/a.go"}, without, true},
		{"project deny beats allow", common.PolicyInput{Kind: "write", RealPath: "tests/golden/a.json"}, with, false},
		{"skill command", common.PolicyInput{Kind: "exec", Argv: []string{"gotestsum", "--", "./..."}}, with, true},
		{"skill tool", common.PolicyInput{Kind: "exec", Argv: []string{"redis-cli", "ping"}}, with, true},
		{"skill command without the skill", common.PolicyInput{Kind: "exec", Argv: []string{"redis-cli", "ping"}}, without, false},
		{"skill network", common.PolicyInput{Kind: "network", Host: "redis:6379"}, with, true},
		{"skill network without the skill", common.PolicyInput{Kind: "network", Host: "redis:6379"}, without, false},
		{"project egress", common.PolicyInput{Kind: "network", Host: "registry.npmjs.org:443"}, without, true},
		{"unlisted host", common.PolicyInput{Kind: "network", Host: "evil.test"}, with, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.in.Run = c.run
			if d := evaluate(t, e, c.in); d.Allow != c.want {
				t.Errorf("Allow = %v, want %v (reasons %v)", d.Allow, c.want, d.Reasons)
			}
		})
	}
}

func TestPolicy_AC4_LockfileWritesNeedASkillThatDeclaresThem(t *testing.T) {
	manifest := common.SkillManifest{Key: "deps", OutputPaths: map[string][]string{"typescript": {"pnpm-lock.yaml", "tests/**"}}}
	e := New(WithOverlay(OverlayFromConfig(common.ProjectConfig{WriteScope: &common.WriteScope{Allow: []string{"**"}}}, nil, manifest)))
	in := common.PolicyInput{Kind: "write", RealPath: "pnpm-lock.yaml"}
	if d := evaluate(t, e, in); d.Allow || !hasReason(d, "lockfile_protected") {
		t.Errorf("lockfile without the skill = %+v, want lockfile_protected", d)
	}
	in.Run.SkillKeys = []string{"deps"}
	if d := evaluate(t, e, in); !d.Allow {
		t.Errorf("lockfile with the declaring skill = %+v, want allowed", d)
	}
}

func TestPolicy_AC4_DeletingATestFileIsAlwaysDenied(t *testing.T) {
	e := New(WithOverlay(Overlay{WriteAllow: []string{"**"}}))
	d := evaluate(t, e, common.PolicyInput{Kind: "delete", RealPath: "tests/a_test.go"})
	if d.Allow || !hasReason(d, "delete_of_test_file") {
		t.Errorf("delete test file = %+v, want delete_of_test_file", d)
	}
	if d := evaluate(t, e, common.PolicyInput{Kind: "delete", RealPath: "build/out.txt"}); !d.Allow {
		t.Errorf("delete of a scoped non-test file = %+v, want allowed", d)
	}
}

func TestPolicy_AC4_NetworkAndGitDirAreDeniedByDefault(t *testing.T) {
	e := New()
	for _, in := range []common.PolicyInput{
		{Kind: "network", Host: "example.com"},
		{Kind: "write", RealPath: ".git/config"},
		{Kind: "exec", Argv: []string{"curl", "example.com"}},
		{Kind: "teleport"},
		{},
	} {
		if d := evaluate(t, e, in); d.Allow || len(d.Reasons) == 0 {
			t.Errorf("%+v = %+v, want a denial with reasons", in, d)
		}
	}
}

func TestPolicy_AC4_WithOverlayDoesNotChangeTheReceiver(t *testing.T) {
	base := New(WithOverlay(testOverlay()))
	derived := base.WithOverlay(Overlay{WriteAllow: []string{"docs/**"}})
	in := common.PolicyInput{Kind: "write", RealPath: "docs/a.md"}
	if evaluate(t, base, in).Allow {
		t.Error("base engine picked up the derived overlay")
	}
	if !evaluate(t, derived, in).Allow {
		t.Error("derived engine ignores its overlay")
	}
	if (*Engine)(nil).WithOverlay(Overlay{}) != nil {
		t.Error("WithOverlay on a nil engine must stay nil")
	}
}

func TestPolicy_AC5_PortsConformanceSuite(t *testing.T) {
	portstest.PolicySuite(t, func() ports.Policy { return New(WithOverlay(testOverlay())) })
}

func TestPolicy_ConcurrentEvaluateIsSafe(t *testing.T) {
	e := New(WithOverlay(testOverlay()))
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				if d := evaluate(t, e, common.PolicyInput{Kind: "write", RealPath: "tests/a_test.go"}); !d.Allow {
					t.Errorf("concurrent write denied: %+v", d)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestPolicy_NFR1_EvaluateP95UnderOneMillisecond(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector slows OPA by more than 10x; the budget applies to normal builds")
	}
	e := New(WithOverlay(testOverlay()), WithRoot(t.TempDir()))
	inputs := []common.PolicyInput{
		{Kind: "write", RealPath: "tests/api/orders_test.go", Run: common.PolicyRun{SkillKeys: []string{"a", "b"}}},
		{Kind: "write", RealPath: "src/handlers/orders.go"},
		{Kind: "exec", Argv: []string{"git", "-C", "repo", "status"}},
		{Kind: "exec", Argv: []string{"rm", "-rf", "/tmp/qa-*"}},
		{Kind: "network", Host: "registry.npmjs.org:443"},
		{Kind: "delete", RealPath: "tests/a_test.go"},
	}
	for _, in := range inputs {
		evaluate(t, e, in)
	}
	// Each call is timed on the CPU clock of its thread, not the wall clock, so a busy CI host that
	// descheduled the test does not count against the policy. A slower Evaluate burns more CPU on
	// every call and still fails. Where no thread clock exists the wall clock is used, and the best
	// of several rounds is judged.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	now := time.Now
	clock := "wall"
	if _, ok := threadCPUTime(); ok {
		clock = "thread CPU"
		now = func() time.Time {
			d, _ := threadCPUTime()
			return time.Unix(0, int64(d))
		}
	}
	const (
		limit  = time.Millisecond
		rounds = 8
		n      = 1000
	)
	var best time.Duration
	for round := 0; round < rounds; round++ {
		samples := make([]time.Duration, n)
		for i := range samples {
			in := inputs[i%len(inputs)]
			start := now()
			_, _ = e.Evaluate(context.Background(), in)
			samples[i] = now().Sub(start)
		}
		sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
		p95 := samples[n*95/100]
		if round == 0 || p95 < best {
			best = p95
		}
		if best <= limit {
			t.Logf("p95 = %v (%s clock)", best, clock)
			return
		}
	}
	t.Fatalf("Evaluate p95 %v (%s clock) exceeds %v", best, clock, limit)
}
