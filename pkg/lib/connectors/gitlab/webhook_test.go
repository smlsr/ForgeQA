package gitlab_test

import (
	"errors"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/gitlab"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func mrHook(action string) map[string]any {
	return map[string]any{
		"object_kind": "merge_request",
		"user":        map[string]string{"username": "alice"},
		"project":     map[string]string{"path_with_namespace": testProject},
		"object_attributes": map[string]any{
			"iid": 5, "title": "Add login", "description": "Closes HOS-3", "source_branch": branchFeat, "target_branch": "main",
			"action": action, "last_commit": map[string]string{"id": shaFeature},
		},
	}
}

func noteHook(noteable, note string, system bool) map[string]any {
	return map[string]any{
		"object_kind": "note",
		"user":        map[string]string{"username": "bob"},
		"project":     map[string]string{"path_with_namespace": testProject},
		"object_attributes": map[string]any{
			"note": note, "noteable_type": noteable, "system": system,
		},
		"merge_request": map[string]any{
			"iid": 5, "title": "Add login", "source_branch": branchFeat, "last_commit": map[string]string{"id": shaFeature},
		},
	}
}

func TestGitlab_AC3_MergeRequestActionsMapToEventKinds(t *testing.T) {
	a := newAdapter(t, nil, gitlab.Config{})
	cases := []struct{ action, kind string }{
		{"open", "pr_opened"}, {"reopen", "pr_opened"}, {"update", "pr_updated"}, {"merge", "pr_updated"},
	}
	for _, c := range cases {
		ev, err := a.VerifyWebhook(ctx, hookRequest(t, webhookSecret, mrHook(c.action)))
		if err != nil {
			t.Fatalf("%s: %v", c.action, err)
		}
		if ev.Kind != c.kind || ev.Action != c.action || ev.PRID != "5" || ev.SHA != shaFeature || ev.Ref != branchFeat || ev.TicketKey != "FQA-12" {
			t.Errorf("%s: event = %+v, want kind %s", c.action, ev, c.kind)
		}
	}
	for _, action := range []string{"close", "approved", "unapproval", ""} {
		if _, err := a.VerifyWebhook(ctx, hookRequest(t, webhookSecret, mrHook(action))); !errors.Is(err, gitlab.ErrIgnoredEvent) {
			t.Errorf("action %q err = %v, want ErrIgnoredEvent", action, err)
		}
	}
}

func TestGitlab_AC3_TicketKeyFallsBackToTitleThenDescription(t *testing.T) {
	a := newAdapter(t, nil, gitlab.Config{})
	hook := mrHook("update")
	attrs := hook["object_attributes"].(map[string]any)
	attrs["source_branch"] = "hotfix/login"
	ev, err := a.VerifyWebhook(ctx, hookRequest(t, webhookSecret, hook))
	mustNil(t, err, "no key in the branch")
	if ev.TicketKey != "HOS-3" {
		t.Errorf("key = %q, want HOS-3 from the description", ev.TicketKey)
	}
	attrs["description"] = ""
	ev, err = a.VerifyWebhook(ctx, hookRequest(t, webhookSecret, hook))
	mustNil(t, err, "no key anywhere")
	if ev.TicketKey != "" {
		t.Errorf("key = %q, want none", ev.TicketKey)
	}
}

func TestGitlab_AC3_PushToABranchIsAPushEvent(t *testing.T) {
	a := newAdapter(t, nil, gitlab.Config{})
	push := map[string]any{
		"object_kind": "push", "ref": "refs/heads/" + branchFeat, "after": shaFeature, "checkout_sha": shaFeature,
		"user_username": "carol", "project": map[string]string{"path_with_namespace": testProject},
		"commits": []map[string]string{{"message": "wip"}},
	}
	ev, err := a.VerifyWebhook(ctx, hookRequest(t, webhookSecret, push))
	mustNil(t, err, "push")
	want := common.ScmEvent{Kind: "push", Repo: testProject, Ref: branchFeat, SHA: shaFeature, Actor: "carol"}
	if ev.ScmEvent != want || ev.TicketKey != "FQA-12" {
		t.Errorf("push event = %+v, want %+v with key FQA-12", ev, want)
	}

	push["ref"], push["commits"], push["checkout_sha"] = "refs/heads/main", []map[string]string{{"message": "Merge FQA-40 work"}}, ""
	ev, err = a.VerifyWebhook(ctx, hookRequest(t, webhookSecret, push))
	mustNil(t, err, "push to main")
	if ev.SHA != shaFeature || ev.TicketKey != "FQA-40" {
		t.Errorf("push to main = %+v, want the after sha and the key from the commit message", ev)
	}

	for name, p := range map[string]map[string]any{
		"tag":            {"object_kind": "push", "ref": "refs/tags/v1", "after": shaFeature},
		"branch deleted": {"object_kind": "push", "ref": "refs/heads/old", "after": strings.Repeat("0", 40)},
		"tag push hook":  {"object_kind": "tag_push", "ref": "refs/tags/v1"},
		"pipeline":       {"object_kind": "pipeline"},
	} {
		if _, err := a.VerifyWebhook(ctx, hookRequest(t, webhookSecret, p)); !errors.Is(err, gitlab.ErrIgnoredEvent) {
			t.Errorf("%s err = %v, want ErrIgnoredEvent", name, err)
		}
	}
}

func TestGitlab_AC3_NoteWithAForgeQACommandIsAComment(t *testing.T) {
	a := newAdapter(t, nil, gitlab.Config{})
	ev, err := a.VerifyWebhook(ctx, hookRequest(t, webhookSecret, noteHook("MergeRequest", "  /forge-qa rerun pass 2\nthanks", false)))
	mustNil(t, err, "command note")
	want := common.ScmEvent{Kind: "comment", Repo: testProject, PRID: "5", Ref: branchFeat, SHA: shaFeature, Actor: "bob"}
	if ev.ScmEvent != want || ev.Command != "rerun pass 2" || ev.TicketKey != "FQA-12" {
		t.Errorf("comment event = %+v, want %+v, command %q", ev, want, "rerun pass 2")
	}
	bare, err := a.VerifyWebhook(ctx, hookRequest(t, webhookSecret, noteHook("MergeRequest", "/forge-qa", false)))
	mustNil(t, err, "bare command")
	if bare.Command != "" || bare.Kind != "comment" {
		t.Errorf("bare command event = %+v", bare)
	}

	for name, h := range map[string]map[string]any{
		"plain comment":           noteHook("MergeRequest", "looks good", false),
		"similar word":            noteHook("MergeRequest", "/forge-qatest", false),
		"command mid-text":        noteHook("MergeRequest", "please /forge-qa run", false),
		"note on an issue":        noteHook("Issue", "/forge-qa run", false),
		"note on a commit":        noteHook("Commit", "/forge-qa run", false),
		"system note":             noteHook("MergeRequest", "/forge-qa run", true),
		"unknown noteable":        noteHook("", "/forge-qa run", false),
		"merge request lowercase": noteHook("mergerequest", "/forge-qa run", false),
	} {
		if _, err := a.VerifyWebhook(ctx, hookRequest(t, webhookSecret, h)); !errors.Is(err, gitlab.ErrIgnoredEvent) {
			t.Errorf("%s err = %v, want ErrIgnoredEvent", name, err)
		}
	}
}

func TestGitlab_AC3_MalformedAndOversizedBodiesAreInvalid(t *testing.T) {
	a := newAdapter(t, nil, gitlab.Config{})
	if _, err := a.VerifyWebhook(ctx, hookRequest(t, webhookSecret, "{not json")); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("malformed body err = %v, want ErrInvalid", err)
	}
	big := `{"object_kind":"push","x":"` + strings.Repeat("a", 10<<20) + `"}`
	if _, err := a.VerifyWebhook(ctx, hookRequest(t, webhookSecret, big)); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("oversized body err = %v, want ErrInvalid", err)
	}
}
