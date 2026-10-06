package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// LibrarySuite runs the Library conformance cases.
func LibrarySuite(t T, newLibrary func() ports.Library) {
	t.Helper()
	const project = "01PROJ"
	asset := common.TestAsset{ProjectID: project, SkillKey: "gotest", Path: "tests/retry_test.go", Name: "TestRetry_AC1_delivers", Fingerprint: "fp-1", Kind: common.AssetKindTest, Reusable: true}
	run(t, "idempotency_register_same_fingerprint", func(t T) {
		l := newLibrary()
		a, err := l.Register(ctx(), asset)
		fatalIf(t, err, "Register #1")
		b, err := l.Register(ctx(), asset)
		fatalIf(t, err, "Register #2")
		if a.ID == "" || a.ID != b.ID {
			t.Errorf("idempotency: the same fingerprint produced assets %q and %q", a.ID, b.ID)
		}
	})
	run(t, "a_new_asset_is_a_candidate_and_is_not_offered_for_reuse", func(t T) {
		l := newLibrary()
		a, err := l.Register(ctx(), asset)
		fatalIf(t, err, "Register")
		if a.Approval != common.AssetApprovalCandidate {
			t.Errorf("approval = %q, want candidate", a.Approval)
		}
		got, err := l.ForReuse(ctx(), project, nil, "gotest", "delivers the event")
		fatalIf(t, err, "ForReuse")
		for _, g := range got {
			if g.ID == a.ID {
				t.Errorf("a candidate asset was offered for reuse")
			}
		}
	})
	run(t, "record_result_on_an_unknown_asset_is_not_found", func(t T) {
		wantErr(t, newLibrary().RecordResult(ctx(), "01NONE", true), ports.ErrNotFound, "RecordResult(unknown)")
	})
	run(t, "record_result_counts_uses", func(t T) {
		l := newLibrary()
		a, err := l.Register(ctx(), asset)
		fatalIf(t, err, "Register")
		fatalIf(t, l.RecordResult(ctx(), a.ID, true), "RecordResult pass")
		fatalIf(t, l.RecordResult(ctx(), a.ID, false), "RecordResult fail")
		found, err := l.Search(ctx(), project, "TestRetry")
		fatalIf(t, err, "Search")
		for _, f := range found {
			if f.ID == a.ID {
				if f.Stats == nil || f.Stats.Uses != 2 || f.Stats.Passes != 1 || f.Stats.Fails != 1 {
					t.Errorf("stats = %+v, want 2 uses, 1 pass, 1 fail", f.Stats)
				}
				return
			}
		}
		t.Errorf("Search(TestRetry) did not return the asset")
	})
	run(t, "search_is_scoped_to_the_project", func(t T) {
		l := newLibrary()
		_, err := l.Register(ctx(), asset)
		fatalIf(t, err, "Register")
		found, err := l.Search(ctx(), "01OTHER", "TestRetry")
		fatalIf(t, err, "Search")
		if len(found) != 0 {
			t.Errorf("Search in another project returned %d assets", len(found))
		}
	})
}
