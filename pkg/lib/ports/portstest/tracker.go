package portstest

import (
	"bytes"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// TrackerSuite runs the Tracker conformance cases against implementations built by newTracker.
func TrackerSuite(t T, newTracker func() ports.Tracker) {
	t.Helper()
	create := func(t T, tr ports.Tracker, summary string) string {
		t.Helper()
		key, err := tr.CreateIssue(ctx(), map[string]any{"summary": summary, "description": "body of " + summary})
		fatalIf(t, err, "CreateIssue")
		if key == "" {
			t.Fatalf("CreateIssue returned an empty key")
		}
		return key
	}
	run(t, "create_then_get_round_trips", func(t T) {
		tr := newTracker()
		key := create(t, tr, "Round trip")
		got, err := tr.GetIssue(ctx(), key)
		fatalIf(t, err, "GetIssue")
		if got.Key != key || got.Summary != "Round trip" {
			t.Fatalf("GetIssue = key %q summary %q, want %q %q", got.Key, got.Summary, key, "Round trip")
		}
	})
	run(t, "get_unknown_issue_is_not_found", func(t T) {
		_, err := newTracker().GetIssue(ctx(), "NOPE-999999")
		wantErr(t, err, ports.ErrNotFound, "GetIssue(unknown)")
	})
	run(t, "idempotency_upsert_comment_same_marker", func(t T) {
		tr := newTracker()
		key := create(t, tr, "Comments")
		first, err := tr.UpsertComment(ctx(), key, "qa:gate", "first body")
		fatalIf(t, err, "UpsertComment #1")
		second, err := tr.UpsertComment(ctx(), key, "qa:gate", "second body")
		fatalIf(t, err, "UpsertComment #2")
		if first != second {
			t.Errorf("idempotency: the same marker produced comment ids %q and %q; it must update one comment", first, second)
		}
		comments, err := tr.ListComments(ctx(), key, time.Time{})
		fatalIf(t, err, "ListComments")
		var withMarker int
		for _, c := range comments {
			if c.Marker == "qa:gate" {
				withMarker++
				if c.Body != "second body" {
					t.Errorf("idempotency: the comment body is %q, want the latest %q", c.Body, "second body")
				}
			}
		}
		if withMarker != 1 {
			t.Errorf("idempotency: %d comments carry marker qa:gate, want exactly 1", withMarker)
		}
	})
	run(t, "upsert_comment_distinct_markers_make_distinct_comments", func(t T) {
		tr := newTracker()
		key := create(t, tr, "Two markers")
		a, err := tr.UpsertComment(ctx(), key, "qa:a", "a")
		fatalIf(t, err, "UpsertComment a")
		b, err := tr.UpsertComment(ctx(), key, "qa:b", "b")
		fatalIf(t, err, "UpsertComment b")
		if a == b {
			t.Errorf("markers qa:a and qa:b share comment id %q", a)
		}
	})
	run(t, "list_comments_since_filters_by_time", func(t T) {
		tr := newTracker()
		key := create(t, tr, "Since")
		_, err := tr.UpsertComment(ctx(), key, "qa:one", "one")
		fatalIf(t, err, "UpsertComment")
		all, err := tr.ListComments(ctx(), key, time.Time{})
		fatalIf(t, err, "ListComments(zero)")
		if len(all) != 1 {
			t.Fatalf("ListComments(zero) = %d comments, want 1", len(all))
		}
		later, err := tr.ListComments(ctx(), key, time.Now().Add(24*time.Hour))
		fatalIf(t, err, "ListComments(future)")
		if len(later) != 0 {
			t.Errorf("ListComments(future) = %d comments, want 0", len(later))
		}
	})
	run(t, "update_description_replaces_text", func(t T) {
		tr := newTracker()
		key := create(t, tr, "Description")
		fatalIf(t, tr.UpdateDescription(ctx(), key, "## New\ntext"), "UpdateDescription")
		got, err := tr.GetIssue(ctx(), key)
		fatalIf(t, err, "GetIssue")
		if got.Description != "## New\ntext" {
			t.Errorf("description = %q", got.Description)
		}
	})
	run(t, "set_labels_adds_and_removes_only_the_named", func(t T) {
		tr := newTracker()
		key := create(t, tr, "Labels")
		fatalIf(t, tr.SetLabels(ctx(), key, []string{"qa:pass", "area:api"}, nil), "SetLabels add")
		fatalIf(t, tr.SetLabels(ctx(), key, []string{"qa:risk"}, []string{"qa:pass"}), "SetLabels swap")
		got, err := tr.GetIssue(ctx(), key)
		fatalIf(t, err, "GetIssue")
		if !contains(got.Labels, "qa:risk") || !contains(got.Labels, "area:api") || contains(got.Labels, "qa:pass") {
			t.Errorf("labels = %v, want qa:risk and area:api without qa:pass", got.Labels)
		}
	})
	run(t, "transition_changes_status", func(t T) {
		tr := newTracker()
		key := create(t, tr, "Transition")
		fatalIf(t, tr.Transition(ctx(), key, "Done"), "Transition")
		got, err := tr.GetIssue(ctx(), key)
		fatalIf(t, err, "GetIssue")
		if got.Status != "Done" {
			t.Errorf("status = %q, want Done", got.Status)
		}
	})
	run(t, "add_attachment_twice_by_name_is_accepted", func(t T) {
		tr := newTracker()
		key := create(t, tr, "Attachments")
		fatalIf(t, tr.AddAttachment(ctx(), key, "plan.json", bytes.NewReader([]byte(`{"v":1}`))), "AddAttachment #1")
		fatalIf(t, tr.AddAttachment(ctx(), key, "plan.json", bytes.NewReader([]byte(`{"v":2}`))), "AddAttachment #2")
	})
	run(t, "idempotency_create_subtask_by_forge_task_id", func(t T) {
		tr := newTracker()
		parent := create(t, tr, "Parent")
		fields := map[string]any{"summary": "Write tests", "forgeTaskId": "task-1"}
		a, err := tr.CreateSubtask(ctx(), parent, fields)
		fatalIf(t, err, "CreateSubtask #1")
		b, err := tr.CreateSubtask(ctx(), parent, fields)
		fatalIf(t, err, "CreateSubtask #2")
		if a != b {
			t.Errorf("idempotency: forgeTaskId task-1 produced subtasks %q and %q", a, b)
		}
		c, err := tr.CreateSubtask(ctx(), parent, map[string]any{"summary": "Other", "forgeTaskId": "task-2"})
		fatalIf(t, err, "CreateSubtask other")
		if c == a {
			t.Errorf("a different forgeTaskId returned the same subtask %q", c)
		}
	})
	run(t, "search_finds_created_issue", func(t T) {
		tr := newTracker()
		key := create(t, tr, "Needle in haystack")
		found, err := tr.Search(ctx(), "Needle")
		fatalIf(t, err, "Search")
		var keys []string
		for _, f := range found {
			keys = append(keys, f.Key)
		}
		if !contains(keys, key) {
			t.Errorf("Search(Needle) = %v, want it to include %s", keys, key)
		}
	})
	run(t, "probe_reports_ok", func(t T) {
		p, err := newTracker().Probe(ctx())
		fatalIf(t, err, "Probe")
		if !p.OK {
			t.Errorf("Probe = %+v, want OK", p)
		}
	})
}
