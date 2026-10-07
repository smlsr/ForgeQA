package learn

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
)

func refused(runID string, n int) RunFinished {
	return RunFinished{Run: run(runID), Failures: []Failure{{
		CaseID: "c-redis", SkillKey: "gotest-unit", Classification: common.ClassEnvironment,
		Message: fmt.Sprintf("2026-10-0%dT10:%02d:11Z dial tcp: connection refused 127.0.0.1:6379 (request %08x%08x, after %d.4s)", n, n, n*977, n*131, n),
	}}}
}

func TestLearn_AC3_failurePatternDedupedPerSignature(t *testing.T) {
	r := newRig(t, nil)
	ctx := context.Background()
	for i := 1; i <= 4; i++ {
		if _, err := r.OnRunFinished(ctx, refused(fmt.Sprintf("run-%d", i), i)); err != nil {
			t.Fatal(err)
		}
	}
	if created, err := r.Nightly(ctx, projectID); err != nil || len(created) != 0 {
		t.Fatalf("after 4 runs Nightly = %v, %v; want no proposal", created, err)
	}
	if _, err := r.OnRunFinished(ctx, refused("run-5", 5)); err != nil {
		t.Fatal(err)
	}
	created, err := r.Nightly(ctx, projectID)
	if err != nil || len(created) != 1 {
		t.Fatalf("after 5 runs Nightly = %v, %v; want one proposal", created, err)
	}
	p := created[0]
	if p.Kind != KindFailurePattern || len(p.Evidence) != 5 || p.Status != StatusProposed {
		t.Fatalf("proposal = %+v", p)
	}
	if len(p.Draft.Memory) != 1 || p.Draft.Memory[0].Section != common.MemorySectionEnvironments || !strings.Contains(p.Draft.Memory[0].Body, "connection refused 127.0.0.1:6379") {
		t.Errorf("memory suggestion = %+v, want an environments entry naming the signature", p.Draft.Memory)
	}
	if !strings.Contains(p.Draft.Note, "environment") {
		t.Errorf("note = %q, want a strategy note", p.Draft.Note)
	}

	if created, err := r.Nightly(ctx, projectID); err != nil || len(created) != 0 {
		t.Fatalf("second Nightly = %v, %v; want it deduplicated", created, err)
	}
	if _, err := r.OnRunFinished(ctx, refused("run-6", 6)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Nightly(ctx, projectID); err != nil {
		t.Fatal(err)
	}
	props := proposalsOf(t, r, KindFailurePattern)
	if len(props) != 1 || len(props[0].Evidence) != 6 {
		t.Fatalf("proposals = %d with %d evidence, want one with 6", len(props), len(props[0].Evidence))
	}
	if n := len(r.bus.EventsOfType(bus.TypeStrategyProposed)); n != 1 {
		t.Errorf("published %d times, want once", n)
	}
}

func TestLearn_AC3_otherSignaturesAndClassificationsAreSeparate(t *testing.T) {
	r := newRig(t, nil)
	ctx := context.Background()
	for i := 1; i <= 5; i++ {
		rf := refused(fmt.Sprintf("run-%d", i), i)
		rf.Failures = append(rf.Failures,
			Failure{CaseID: "c-flaky", SkillKey: "pw-ui", Classification: common.ClassFlaky, Message: "timeout waiting for #submit"},
			Failure{CaseID: "c-bug", Classification: common.ClassProduct, Message: "expected 200 got 500"},
			Failure{CaseID: "c-def", SkillKey: "gotest-unit", Classification: common.ClassTestDefect, Message: "nil pointer in table setup"},
		)
		if i == 1 {
			rf.Failures = append(rf.Failures, Failure{CaseID: "c-rare", Classification: common.ClassEnvironment, Message: "disk full"})
		}
		if _, err := r.OnRunFinished(ctx, rf); err != nil {
			t.Fatal(err)
		}
	}
	created, err := r.Nightly(ctx, projectID)
	if err != nil {
		t.Fatal(err)
	}
	if len(created) != 3 {
		t.Fatalf("created %d proposals, want 3 (environment, flaky, test_defect; not product, not rare)", len(created))
	}
	byClass := map[string]Proposal{}
	for _, p := range created {
		byClass[p.Draft.Signature] = p
	}
	flaky := byClass["failure:flaky:timeout waiting for #submit"]
	if len(flaky.Draft.Memory) != 1 || flaky.Draft.Memory[0].Section != common.MemorySectionKnownFlakes {
		t.Errorf("flaky draft = %+v, want a known_flakes entry", flaky.Draft)
	}
	if flaky.Draft.StrategyBody == nil || flaky.Draft.StrategyBody.Weights["pw-ui"] != 0.8 {
		t.Errorf("flaky strategy = %+v, want a weight for pw-ui", flaky.Draft.StrategyBody)
	}
	defect := byClass["failure:test_defect:nil pointer in table setup"]
	if defect.Draft.StrategyBody == nil || defect.Draft.StrategyBody.Weights["gotest-unit"] != 0.5 || len(defect.Draft.Memory) != 0 {
		t.Errorf("test defect draft = %+v", defect.Draft)
	}
}

func TestLearn_AC3_signatureIgnoresNoiseKeepsTheHost(t *testing.T) {
	a := Signature("2026-10-07T10:00:00Z dial tcp 10.0.0.5:5432: connect: connection refused after 3.2s (pid 4411) id 3f2a9b7c-1111-4222-8333-944455556666")
	b := Signature("2026-11-01 04:12:59.123+02:00 dial tcp 10.0.0.5:5432: connect: connection refused after 17ms (pid 9) id 0a0b0c0d-aaaa-4bbb-8ccc-ddddeeeeffff")
	if a != b {
		t.Errorf("signatures differ:\n%s\n%s", a, b)
	}
	if other := Signature("dial tcp 10.0.0.6:5432: connect: connection refused"); other == a {
		t.Error("a different host must be a different signature")
	}
	if !strings.Contains(a, "10.0.0.5:5432") {
		t.Errorf("signature %q dropped the host and port", a)
	}
	if s := Signature("token Bearer abcdefghijklmnopqrstuvwxyz0123456789 rejected"); strings.Contains(s, "abcdefghijklmnop") {
		t.Errorf("signature %q leaks the bearer token", s)
	}
}

func TestLearn_AC3_observationsAreIdempotent(t *testing.T) {
	r := newRig(t, nil)
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if _, err := r.OnRunFinished(ctx, refused("run-1", 1)); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := r.store.Failures(ctx, projectID)
	if len(got) != 1 {
		t.Errorf("%d failures stored for one run, want 1", len(got))
	}
}
