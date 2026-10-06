package portstest

import (
	"encoding/json"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// ModelsSuite runs the Models conformance cases.
func ModelsSuite(t T, newModels func() ports.Models) {
	t.Helper()
	req := common.ModelRequest{Logical: "qa-planner", Messages: []common.ModelMessage{{Role: "user", Content: "say hi"}}}
	run(t, "complete_reports_usage_and_cost", func(t T) {
		resp, err := newModels().Complete(ctx(), req)
		fatalIf(t, err, "Complete")
		if resp.TokensIn < 0 || resp.TokensOut < 0 || resp.CostUsdMicros < 0 {
			t.Errorf("negative usage in %+v", resp)
		}
		if resp.Text == "" && len(resp.JSON) == 0 {
			t.Errorf("a completion has neither text nor json")
		}
	})
	run(t, "complete_without_a_logical_model_is_invalid", func(t T) {
		_, err := newModels().Complete(ctx(), common.ModelRequest{Messages: req.Messages})
		wantErr(t, err, ports.ErrInvalid, "Complete(no logical)")
	})
	run(t, "json_schema_request_returns_valid_json", func(t T) {
		schema := `{"type":"object"}`
		r := req
		r.JSONSchema = &schema
		resp, err := newModels().Complete(ctx(), r)
		fatalIf(t, err, "Complete")
		if !json.Valid(resp.JSON) {
			t.Errorf("JSON %q is not valid", resp.JSON)
		}
	})
	run(t, "embed_returns_one_vector_per_text_of_one_dimension", func(t T) {
		vecs, err := newModels().Embed(ctx(), "qa-embed", []string{"alpha", "beta", "alpha"})
		fatalIf(t, err, "Embed")
		if len(vecs) != 3 {
			t.Fatalf("Embed returned %d vectors for 3 texts", len(vecs))
		}
		if len(vecs[0]) == 0 || len(vecs[0]) != len(vecs[1]) || len(vecs[0]) != len(vecs[2]) {
			t.Fatalf("vector dimensions differ: %d %d %d", len(vecs[0]), len(vecs[1]), len(vecs[2]))
		}
		for i := range vecs[0] {
			if vecs[0][i] != vecs[2][i] {
				t.Fatalf("the same text gave different vectors")
			}
		}
	})
}
