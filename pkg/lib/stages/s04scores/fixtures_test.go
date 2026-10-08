package s04scores_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline/pipelinetest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s04scores"
)

const issueKey = "FQA-900"

// leafImpact is a one-file change with no callers, schema, API or config.
func leafImpact() common.ImpactSet {
	return common.ImpactSet{Files: []string{"pkg/util/slug.go"}, Symbols: []string{"util.Slug"}}
}

// heavyImpact is a shared-module change with a schema change and a breaking API.
func heavyImpact() common.ImpactSet {
	files := make([]string, 30)
	for i := range files {
		files[i] = fmt.Sprintf("pkg/common/file%02d.go", i)
	}
	return common.ImpactSet{
		Files:          files,
		Symbols:        []string{"common.Run"},
		Services:       []string{"qa-api", "qa-worker", "qa-poller"},
		APIOperations:  []common.APIOperationChange{{Method: "POST", Path: "/v1/runs", Change: "breaking"}},
		SchemaEntities: []string{"qa_runs", "qa_stage_results"},
		Integrations:   []string{"jira", "bitbucket", "slack"},
		SharedModules:  []string{"pkg/common", "pkg/lib/ports"},
		ConfigKeys:     []string{"jira.fields", "budget.perRunUsd"},
	}
}

func testTicket() common.Ticket {
	return common.Ticket{
		Key: issueKey, Summary: "Scores", IssueType: common.IssueTypeStory, Why: "w", What: "w",
		AcceptanceCriteria: []common.AcceptanceCriterion{{ID: "AC-1", Kind: common.AcKindHappy, Text: "Given a, when b, then c."}},
	}
}

// impactStage stands in for S03.
type impactStage struct{ out common.ImpactOutput }

func (impactStage) ID() common.StageID { return common.StageS03 }

func (s impactStage) Run(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
	return pipeline.StageOutput{Output: s.out}, nil
}

type stageRun struct {
	h       *pipelinetest.Harness
	tracker *fakes.Tracker
	bundle  *fakes.BundleWriter
	models  *fakes.Models
	scores  common.ScoresOutput
}

// runStage runs S03 (fixed) and S04 through the in-memory worker.
func runStage(t *testing.T, impact common.ImpactSet, opts s04scores.Options, prepare func(h *pipelinetest.Harness)) stageRun {
	t.Helper()
	h := pipelinetest.RunWith(t, pipelinetest.Options{
		Stages: []common.StageID{common.StageS03, common.StageS04},
		Prepare: func(h *pipelinetest.Harness) {
			h.Deps.Tracker.(*fakes.Tracker).OnGetIssue(issueKey, common.RawIssue{Summary: "Scores"})
			idx := h.Deps.CodeIndex.(*fakes.CodeIndex)
			idx.Define(common.CodeSymbol{Name: "common.Run", File: "pkg/common/run.go"})
			for i := 0; i < 45; i++ {
				name := fmt.Sprintf("caller%02d", i)
				idx.Define(common.CodeSymbol{Name: name, File: fmt.Sprintf("pkg/lib/c%02d.go", i)})
				idx.Refer(name, "common.Run")
			}
			if prepare != nil {
				prepare(h)
			}
		},
	}, testTicket(), impactStage{out: common.ImpactOutput{Impact: impact}}, s04scores.New(opts))
	row, ok := h.Row(common.StageS04)
	if !ok || row.Status != common.StageStatusOk {
		t.Fatalf("S04 row = %+v, ok=%v", row, ok)
	}
	var out common.ScoresOutput
	if err := json.Unmarshal(row.Output, &out); err != nil {
		t.Fatal(err)
	}
	return stageRun{
		h: h, tracker: h.Deps.Tracker.(*fakes.Tracker), bundle: h.Deps.BundleWriter.(*fakes.BundleWriter),
		models: h.Deps.Models.(*fakes.Models), scores: out,
	}
}

func withoutKey(t common.Ticket) common.Ticket {
	t.Key = ""
	return t
}
