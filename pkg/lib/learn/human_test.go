package learn

import (
	"context"
	"errors"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func TestLearn_Human_textBecomesAStrategyDraft(t *testing.T) {
	r := newRig(t, nil)
	r.models.jsonOut = `{"summary":"Always run k6 for search endpoints","strategy":{"key":"search-perf","title":"Search endpoints need perf","pins":[{"kind":"perf","skillKey":"k6-perf"}]}}`
	ctx := context.Background()
	p, err := r.ProposeHuman(ctx, HumanRequest{ProjectID: projectID, Actor: "ana", Text: "  always load test search endpoints  "})
	if err != nil {
		t.Fatalf("ProposeHuman = %v", err)
	}
	if p.Kind != KindHuman || p.Status != StatusProposed || p.Draft.StrategyBody == nil || p.Draft.StrategyBody.Status != common.StrategyStatusDraft {
		t.Fatalf("proposal = %+v", p)
	}
	if len(p.Evidence) != 1 || p.Evidence[0].Excerpt != "always load test search endpoints" {
		t.Errorf("evidence = %+v, want the request text", p.Evidence)
	}
	reqs := r.models.planner()
	if len(reqs) != 1 || reqs[0].Logical != PlannerModel || reqs[0].JSONSchema == nil {
		t.Errorf("model calls = %+v, want one structured qa-planner call", reqs)
	}
	if n := len(r.bus.EventsOfType(bus.TypeStrategyProposed)); n != 1 {
		t.Errorf("published %d times", n)
	}
	again, err := r.ProposeHuman(ctx, HumanRequest{ProjectID: projectID, Text: "Always load test search endpoints"})
	if err != nil || again.ID != p.ID || len(r.models.planner()) != 1 {
		t.Errorf("same text again = %+v, %v; want the open proposal without a model call", again, err)
	}
}

func TestLearn_Human_textBecomesASkillOutline(t *testing.T) {
	r := newRig(t, nil)
	r.models.jsonOut = `{"summary":"A skill for gRPC contract checks","skillOutline":"# grpc-contract\n- when to use\n"}`
	p, err := r.ProposeHuman(context.Background(), HumanRequest{ProjectID: projectID, Text: "we need grpc contract tests"})
	if err != nil || !strings.HasPrefix(p.Draft.Outline, "# grpc-contract") || p.Draft.StrategyBody != nil {
		t.Fatalf("proposal = %+v, %v", p, err)
	}
}

func TestLearn_Human_badInputAndBadDrafts(t *testing.T) {
	r := newRig(t, nil)
	ctx := context.Background()
	if _, err := r.ProposeHuman(ctx, HumanRequest{ProjectID: projectID, Text: " "}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty text = %v, want ErrInvalid", err)
	}
	for name, out := range map[string]string{
		"neither":          `{"summary":"x"}`,
		"not json":         `nope`,
		"invalid strategy": `{"summary":"x","strategy":{"key":"k","pins":[{"kind":"perf","skillKey":"k6-perf"}]}}`,
	} {
		r.models.jsonOut = out
		if _, err := r.ProposeHuman(ctx, HumanRequest{ProjectID: projectID, Text: "text " + name}); err == nil {
			t.Errorf("%s: ProposeHuman succeeded", name)
		}
	}
	if n := len(proposalsOf(t, r, KindHuman)); n != 0 {
		t.Errorf("%d proposals stored from bad drafts", n)
	}
	bare, _ := New(Deps{Store: r.store})
	if _, err := bare.ProposeHuman(ctx, HumanRequest{ProjectID: projectID, Text: "x"}); !errors.Is(err, ports.ErrInvalidState) {
		t.Errorf("no models = %v, want ErrInvalidState", err)
	}
}
