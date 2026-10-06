package portstest

import (
	"encoding/json"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// ApprovalsSuite runs the Approvals conformance cases.
func ApprovalsSuite(t T, newApprovals func() ports.Approvals) {
	t.Helper()
	req := common.ApprovalRequest{ProjectID: "01PROJ", RunID: "01RUN", Kind: common.ApprovalKindPlan, Subject: "plan rev 1", Payload: json.RawMessage(`{"rev":1}`), RequestedBy: "system"}
	run(t, "request_opens_a_pending_approval_and_await_reports_awaiting", func(t T) {
		a := newApprovals()
		got, err := a.Request(ctx(), req)
		fatalIf(t, err, "Request")
		if got.ID == "" || got.State != common.ApprovalPending || got.Kind != common.ApprovalKindPlan || got.ProjectID != "01PROJ" {
			t.Fatalf("Request = %+v", got)
		}
		waiting, err := a.Await(ctx(), got.ID)
		wantErr(t, err, ports.ErrAwaiting, "Await(pending)")
		if waiting.ID != got.ID {
			t.Errorf("Await returned approval %q with ErrAwaiting, want %q", waiting.ID, got.ID)
		}
	})
	run(t, "decide_approves_and_await_then_returns_the_decision", func(t T) {
		a := newApprovals()
		got, err := a.Request(ctx(), req)
		fatalIf(t, err, "Request")
		dec, err := a.Decide(ctx(), got.ID, common.ApprovalDecision{Approve: true, Actor: "alice", Reason: "looks right"})
		fatalIf(t, err, "Decide")
		if dec.State != common.ApprovalApproved || dec.DecidedBy != "alice" {
			t.Errorf("Decide = state %q by %q", dec.State, dec.DecidedBy)
		}
		done, err := a.Await(ctx(), got.ID)
		fatalIf(t, err, "Await(decided)")
		if done.State != common.ApprovalApproved {
			t.Errorf("Await = state %q", done.State)
		}
	})
	run(t, "a_rejection_is_recorded", func(t T) {
		a := newApprovals()
		got, err := a.Request(ctx(), req)
		fatalIf(t, err, "Request")
		dec, err := a.Decide(ctx(), got.ID, common.ApprovalDecision{Approve: false, Actor: "bob", Reason: "scope too wide"})
		fatalIf(t, err, "Decide")
		if dec.State != common.ApprovalRejected || dec.Reason != "scope too wide" {
			t.Errorf("Decide = state %q reason %q", dec.State, dec.Reason)
		}
	})
	run(t, "a_second_decision_is_refused", func(t T) {
		a := newApprovals()
		got, err := a.Request(ctx(), req)
		fatalIf(t, err, "Request")
		_, err = a.Decide(ctx(), got.ID, common.ApprovalDecision{Approve: true, Actor: "alice"})
		fatalIf(t, err, "Decide #1")
		_, err = a.Decide(ctx(), got.ID, common.ApprovalDecision{Approve: false, Actor: "bob"})
		wantErr(t, err, ports.ErrAlreadyDecided, "Decide #2")
	})
	run(t, "unknown_ids_are_not_found", func(t T) {
		a := newApprovals()
		_, err := a.Decide(ctx(), "01NONE", common.ApprovalDecision{Approve: true, Actor: "alice"})
		wantErr(t, err, ports.ErrNotFound, "Decide(unknown)")
		_, err = a.Await(ctx(), "01NONE")
		wantErr(t, err, ports.ErrNotFound, "Await(unknown)")
	})
}
