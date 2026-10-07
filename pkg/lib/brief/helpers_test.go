package brief_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/brief"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

// scripted is a Researcher that plays back steps. The usage of every Next call
// is use; Finalize returns final.
type scripted struct {
	mu        sync.Mutex
	steps     []brief.Step
	use       brief.Usage
	final     brief.Brief
	finalErr  error
	finalUse  brief.Usage
	onNext    func()
	turns     []brief.Turn
	finalized int
}

func (s *scripted) Next(_ context.Context, t brief.Turn) (brief.Step, brief.Usage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.turns = append(s.turns, t)
	if s.onNext != nil {
		s.onNext()
	}
	if len(s.steps) == 0 {
		return brief.Step{}, s.use, brief.ErrBadAction
	}
	st := s.steps[0]
	s.steps = s.steps[1:]
	return st, s.use, nil
}

func (s *scripted) Finalize(_ context.Context, _ brief.Turn) (brief.Brief, brief.Usage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.finalized++
	return s.final, s.finalUse, s.finalErr
}

func call(name string, args any) brief.Step {
	raw, _ := json.Marshal(args)
	return brief.Step{Call: &brief.ToolCall{Name: name, Args: raw}}
}

func final(b brief.Brief) brief.Step { return brief.Step{Final: &b} }

// loopingCalls returns n identical search calls.
func loopingCalls(n int) []brief.Step {
	out := make([]brief.Step, n)
	for i := range out {
		out[i] = call(brief.ToolSearch, map[string]string{"pattern": "x"})
	}
	return out
}

const projectID = "p-hos"

func session(t testing.TB, sb *fakes.Sandbox) ports.Session {
	t.Helper()
	s, err := sb.Start(context.Background(), common.SandboxSpec{Image: "skill-base", ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close(context.Background()) })
	return s
}

func task(acs ...string) brief.Task {
	tk := common.Ticket{Key: "HOS-77", Summary: "Logger"}
	for _, id := range acs {
		tk.AcceptanceCriteria = append(tk.AcceptanceCriteria, common.AcceptanceCriterion{ID: id, Kind: common.AcKindHappy, Text: "Given x when y then " + id})
	}
	return brief.Task{RunID: "r-1", ProjectID: projectID, Ticket: tk}
}

func validBrief() brief.Brief {
	return brief.Brief{
		EntryPoints: []string{"Consume (consumer.go:24)"},
		Workflows: []brief.Workflow{{Name: "order", StepRefs: []brief.StepRef{
			{Symbol: "Consume", File: "consumer.go", Line: 24}, {Symbol: "Service.Handle", File: "service.go", Line: 40}, {Symbol: "pgStore.Save", File: "store.go", Line: 26},
		}, Mermaid: "sequenceDiagram\n  Consume->>Service: Handle"}},
		HowTo: brief.HowTo{Test: "make test", Run: "make run", Sources: map[string]string{"test": "memory"}},
	}
}
