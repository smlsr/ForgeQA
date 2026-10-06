package portstest

import (
	"net/http"
	"net/http/httptest"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// ScmSuite runs the Scm conformance cases. The repository behind newScm must have a branch called main.
func ScmSuite(t T, newScm func() ports.Scm) {
	t.Helper()
	run(t, "get_missing_file_is_not_found", func(t T) {
		_, err := newScm().GetFile(ctx(), "main", "no/such/file.txt")
		wantErr(t, err, ports.ErrNotFound, "GetFile(missing)")
	})
	run(t, "get_unknown_pr_is_not_found", func(t T) {
		_, err := newScm().GetPR(ctx(), "999999")
		wantErr(t, err, ports.ErrNotFound, "GetPR(unknown)")
	})
	run(t, "idempotency_open_pr_same_head_and_base", func(t T) {
		s := newScm()
		fatalIf(t, s.CreateBranch(ctx(), "qa/T-1/pass1", "main"), "CreateBranch")
		fatalIf(t, s.CreateBranch(ctx(), "qa/T-1/pass1", "main"), "CreateBranch again")
		a, err := s.OpenPR(ctx(), "qa/T-1/pass1", "main", "QA: T-1 pass 1", "body")
		fatalIf(t, err, "OpenPR #1")
		b, err := s.OpenPR(ctx(), "qa/T-1/pass1", "main", "QA: T-1 pass 1", "body")
		fatalIf(t, err, "OpenPR #2")
		if a.ID == "" || a.ID != b.ID {
			t.Errorf("idempotency: OpenPR returned ids %q and %q for the same head and base", a.ID, b.ID)
		}
		got, err := s.GetPR(ctx(), a.ID)
		fatalIf(t, err, "GetPR")
		if got.Head != "qa/T-1/pass1" || got.Base != "main" {
			t.Errorf("GetPR = head %q base %q", got.Head, got.Base)
		}
		list, err := s.ListPRs(ctx())
		fatalIf(t, err, "ListPRs")
		var n int
		for _, p := range list {
			if p.ID == a.ID {
				n++
			}
		}
		if n != 1 {
			t.Errorf("ListPRs lists the pull request %d times, want 1", n)
		}
	})
	run(t, "idempotency_upsert_pr_comment_same_marker", func(t T) {
		s := newScm()
		fatalIf(t, s.CreateBranch(ctx(), "qa/T-2/pass1", "main"), "CreateBranch")
		pr, err := s.OpenPR(ctx(), "qa/T-2/pass1", "main", "QA: T-2", "body")
		fatalIf(t, err, "OpenPR")
		a, err := s.UpsertPRComment(ctx(), pr.ID, "qa:verdict", "first")
		fatalIf(t, err, "UpsertPRComment #1")
		b, err := s.UpsertPRComment(ctx(), pr.ID, "qa:verdict", "second")
		fatalIf(t, err, "UpsertPRComment #2")
		if a == "" || a != b {
			t.Errorf("idempotency: the same marker produced comment ids %q and %q", a, b)
		}
		_, err = s.UpsertPRComment(ctx(), "999999", "qa:verdict", "x")
		wantErr(t, err, ports.ErrNotFound, "UpsertPRComment(unknown pr)")
	})
	run(t, "set_status_accepts_the_four_states", func(t T) {
		s := newScm()
		for _, state := range []string{"pending", "success", "failure", "error"} {
			fatalIf(t, s.SetStatus(ctx(), "0123456789abcdef", "forge-qa", state, "https://qa.example/run/1", "desc"), "SetStatus "+state)
		}
	})
	run(t, "webhook_without_valid_signature_is_rejected", func(t T) {
		req := httptest.NewRequest(http.MethodPost, "/hooks/scm", strings.NewReader(`{"action":"opened"}`))
		req.Header.Set("X-Hub-Signature-256", "sha256=00")
		if _, err := newScm().WebhookVerify(ctx(), req); err == nil {
			t.Fatalf("WebhookVerify accepted a request with a bad signature")
		}
	})
	run(t, "probe_reports_ok", func(t T) {
		p, err := newScm().Probe(ctx())
		fatalIf(t, err, "Probe")
		if !p.OK {
			t.Errorf("Probe = %+v, want OK", p)
		}
	})
}
