package s06plan

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verdict"
)

// Input is the document the planner receives. Every field is data.
type Input struct {
	Ticket             TicketFacts                    `json:"ticket"`
	AcceptanceCriteria []CriterionFacts               `json:"acceptanceCriteria"`
	NFRs               []NFRFacts                     `json:"nfrs,omitempty"`
	Coverage           common.CoverageMap             `json:"coverage"`
	Regression         common.RegressionSelection     `json:"regression"`
	Impact             *common.ImpactSet              `json:"impact,omitempty"`
	Areas              *common.AreaTags               `json:"areas,omitempty"`
	CodeBrief          *common.CodeBrief              `json:"codeBrief,omitempty"`
	Memory             []MemoryFact                   `json:"memory,omitempty"`
	Applicability      []common.ApplicabilityDecision `json:"applicability,omitempty"`
	Environments       []EnvironmentFacts             `json:"environments,omitempty"`
	TestData           string                         `json:"testData,omitempty"`
	Thresholds         common.Thresholds              `json:"thresholds"`
	// ProblemsToFix is set on the second attempt only.
	ProblemsToFix []string `json:"problemsToFix,omitempty"`
	// PreviousAnswer is the answer the problems refer to, on the second attempt only.
	PreviousAnswer json.RawMessage `json:"previousAnswer,omitempty"`

	nfrIDs []string
}

// TicketFacts identifies the ticket under test.
type TicketFacts struct {
	Key     string   `json:"key,omitempty"`
	Summary string   `json:"summary"`
	Layer   string   `json:"layer,omitempty"`
	Labels  []string `json:"labels,omitempty"`
}

// CriterionFacts is one countable criterion.
type CriterionFacts struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// NFRFacts is one NFR with the limits parsed from its text.
type NFRFacts struct {
	ID         string      `json:"id"`
	Text       string      `json:"text"`
	Thresholds []Threshold `json:"thresholds,omitempty"`
}

// MemoryFact is one MEMORY entry injected into the prompt.
type MemoryFact struct {
	Section string `json:"section"`
	Body    string `json:"body"`
}

// EnvironmentFacts is one environment a case may run in.
type EnvironmentFacts struct {
	Name         string   `json:"name"`
	Capabilities []string `json:"capabilities,omitempty"`
}

// countable reports whether a criterion needs a case: the gate ignores the
// proposed and declined ones.
func countable(ac common.AcceptanceCriterion) bool {
	for _, t := range ac.Tags {
		switch strings.ToLower(t) {
		case "proposed", "declined":
			return false
		}
	}
	return true
}

// ids returns every id a case may prove: countable criteria, then NFRs.
func (in *Input) ids() []string {
	var out []string
	for _, ac := range in.AcceptanceCriteria {
		out = append(out, ac.ID)
	}
	return append(out, in.nfrIDs...)
}

// gathered is what the stage reads upstream, besides the planner input.
type gathered struct {
	in        *Input
	inventory common.InventoryOutput
	thresh    []Threshold
	envNames  []string
}

// gather builds the planner input from the ticket and the outputs of S03, S03b and S05.
func (s *Stage) gather(ctx context.Context, rc *pipeline.RunContext) (*gathered, error) {
	run := rc.Run
	if rc.Ticket == nil {
		return nil, fmt.Errorf("s06plan: run %s has no normalized ticket", run.ID)
	}
	var inv common.InventoryOutput
	if _, ok := rc.Output(common.StageS05); !ok {
		return nil, ErrNoInventory
	}
	if err := rc.DecodeOutput(common.StageS05, &inv); err != nil {
		return nil, fmt.Errorf("s06plan: %w", err)
	}
	t := rc.Ticket
	in := &Input{
		Ticket:        TicketFacts{Key: t.Key, Summary: t.Summary, Layer: string(t.Layer), Labels: t.Labels},
		Coverage:      inv.Coverage,
		Regression:    inv.Regression,
		Applicability: slices.Clone(inv.Applicability),
		Thresholds:    verdict.DefaultThresholds(),
	}
	for _, ac := range t.AcceptanceCriteria {
		if countable(ac) {
			in.AcceptanceCriteria = append(in.AcceptanceCriteria, CriterionFacts{ID: ac.ID, Kind: string(ac.Kind), Text: ac.Text})
		}
	}
	if len(in.AcceptanceCriteria) == 0 {
		return nil, fmt.Errorf("s06plan: ticket %s has no countable acceptance criterion", run.TicketRef)
	}
	for _, n := range t.NFRs {
		in.NFRs = append(in.NFRs, NFRFacts{ID: n.ID, Text: n.Text, Thresholds: ParseThresholds(n.ID, n.Text)})
		in.nfrIDs = append(in.nfrIDs, n.ID)
	}
	var impact common.ImpactOutput
	if _, ok := rc.Output(common.StageS03); ok {
		if err := rc.DecodeOutput(common.StageS03, &impact); err != nil {
			return nil, fmt.Errorf("s06plan: %w", err)
		}
		in.Impact, in.Areas = &impact.Impact, &impact.Areas
	}
	if _, ok := rc.Output(common.StageS03b); ok {
		var brief common.CodeBrief
		if err := rc.DecodeOutput(common.StageS03b, &brief); err != nil {
			return nil, fmt.Errorf("s06plan: %w", err)
		}
		in.CodeBrief = &brief
	}
	for _, m := range rc.Memory {
		in.Memory = append(in.Memory, MemoryFact{Section: string(m.Section), Body: m.Body})
	}
	if s.opts.Thresholds != nil {
		var err error
		if in.Thresholds, err = s.opts.Thresholds(ctx, run.ProjectID); err != nil {
			return nil, fmt.Errorf("s06plan: thresholds: %w", err)
		}
	}

	var envs []common.Environment
	if s.opts.Environments != nil {
		var err error
		if envs, err = s.opts.Environments(ctx, run.ProjectID); err != nil {
			return nil, fmt.Errorf("s06plan: environments: %w", err)
		}
	}
	g := &gathered{in: in, inventory: inv, thresh: thresholdsOf(t.AcceptanceCriteria, t.NFRs)}
	seen := map[string]bool{}
	for _, e := range envs {
		if e.Name != "" && !seen[e.Name] {
			seen[e.Name] = true
			in.Environments = append(in.Environments, EnvironmentFacts{Name: e.Name, Capabilities: e.Capabilities})
			g.envNames = append(g.envNames, e.Name)
		}
	}
	if te := t.Environment; te != nil {
		in.TestData = te.TestData
		if te.Name != "" && !seen[te.Name] {
			in.Environments = append(in.Environments, EnvironmentFacts{Name: te.Name})
			g.envNames = append(g.envNames, te.Name)
		}
	}
	return g, nil
}
