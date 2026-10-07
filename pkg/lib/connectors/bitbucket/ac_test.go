package bitbucket_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/bitbucket"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

func TestBitbucket_AC1_GetPRFromCassetteAndUpsertUpdatesInPlace(t *testing.T) {
	for _, kind := range allKinds {
		t.Run(kind, func(t *testing.T) {
			a, cap := recorded(t, kind, kind+"_pr12")
			ctx := context.Background()

			d, err := a.GetPRDetail(ctx, "12")
			if err != nil {
				t.Fatal(err)
			}
			if d.ID != "12" || d.Title != "HOS-7 Add fmt import" || d.Head != "feature/HOS-7-fmt" || d.Base != "main" || d.HeadSHA != sha3 || d.State != "open" {
				t.Errorf("pull request = %+v", d.PullRequest)
			}
			if d.TicketKey != "HOS-7" {
				t.Errorf("ticket key = %q, want HOS-7", d.TicketKey)
			}
			wantFiles := []common.ChangedFile{{Path: "src/main.go", Status: "modified"}, {Path: "docs/guide.md", Status: "added"}}
			if !reflect.DeepEqual(d.Files, wantFiles) {
				t.Errorf("files = %+v, want %+v", d.Files, wantFiles)
			}
			if len(d.Comments) != 1 || d.Comments[0].ID != "301" || d.Comments[0].Marker != "qa:verdict" {
				t.Fatalf("forge-qa comments = %+v, want only #301 with marker qa:verdict (the human comment is not one)", d.Comments)
			}
			if pr, err := a.GetPR(ctx, "12"); err != nil || pr.HeadSHA != sha3 {
				t.Errorf("GetPR = %+v, %v", pr, err)
			}

			cap.reset()
			id, err := a.UpsertPRComment(ctx, "12", "qa:verdict", "Verdict: PASS")
			if err != nil {
				t.Fatal(err)
			}
			if id != "301" {
				t.Errorf("comment id = %q, want the existing #301", id)
			}
			puts := cap.matching(http.MethodPut, "/comments/301")
			if len(puts) != 1 {
				t.Fatalf("PUT of the existing comment: %d requests, want 1 (%+v)", len(puts), cap.all())
			}
			if !strings.Contains(puts[0].Body, "Verdict: PASS") || !strings.Contains(puts[0].Body, "forge-qa-marker: qa:verdict") {
				t.Errorf("PUT body = %s", puts[0].Body)
			}
			if posts := cap.matching(http.MethodPost, "/comments"); len(posts) != 0 {
				t.Errorf("a second comment was created: %+v", posts)
			}

			cap.reset()
			other, err := a.UpsertPRComment(ctx, "12", "qa:other", "Another body")
			if err != nil {
				t.Fatal(err)
			}
			if other == "" || other == "301" {
				t.Errorf("a new marker must add a comment, got id %q", other)
			}
			if posts := cap.matching(http.MethodPost, "/comments"); len(posts) != 1 {
				t.Errorf("new marker: %d POSTs, want 1", len(posts))
			}
		})
	}
}

func TestBitbucket_AC1_UpsertWithUnchangedBodySendsNoWrite(t *testing.T) {
	for _, kind := range allKinds {
		t.Run(kind, func(t *testing.T) {
			a, _, cap := live(t, kind)
			ctx := context.Background()
			first, err := a.UpsertPRComment(ctx, "12", "qa:verdict", "same body")
			if err != nil {
				t.Fatal(err)
			}
			cap.reset()
			second, err := a.UpsertPRComment(ctx, "12", "qa:verdict", "same body")
			if err != nil || second != first {
				t.Fatalf("second upsert = %q, %v; want %q", second, err, first)
			}
			for _, r := range cap.all() {
				if r.Method != http.MethodGet {
					t.Errorf("unchanged body sent %s %s", r.Method, r.Path)
				}
			}
		})
	}
}

func TestBitbucket_AC1_DataCenterUpdateSendsTheCommentVersion(t *testing.T) {
	a, h, cap := live(t, kindDC)
	h.comments[12][0].version = 3
	if _, err := a.UpsertPRComment(context.Background(), "12", "qa:verdict", "x"); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	puts := cap.matching(http.MethodPut, "/comments/301")
	if len(puts) != 1 || mustJSON(t, puts[0].Body)["version"] != float64(3) {
		t.Errorf("PUT = %+v, want one request carrying version 3", puts)
	}
	if got := h.comments[12][0].version; got != 4 {
		t.Errorf("version = %d, want it bumped to 4", got)
	}
}

func TestBitbucket_AC2_SetStatusMapsVerdictsOneRequestEach(t *testing.T) {
	const runURL = "https://qa.example.test/runs/r-1"
	cases := map[string][]struct{ state, native, desc string }{
		kindCloud: {
			{"success", "SUCCESSFUL", "verdict pass"},
			{"failure", "FAILED", "verdict fail"},
			{"error", "STOPPED", "verdict risk"},
		},
		kindDC: {
			{"success", "SUCCESSFUL", "verdict pass"},
			{"failure", "FAILED", "verdict fail"},
			{"error", "FAILED", "risk: verdict risk"},
		},
	}
	for _, kind := range allKinds {
		t.Run(kind, func(t *testing.T) {
			a, cap := recorded(t, kind, kind+"_status")
			ctx := context.Background()
			verdicts := map[string]string{"success": "verdict pass", "failure": "verdict fail", "error": "verdict risk"}
			for _, c := range cases[kind] {
				if err := a.SetStatus(ctx, sha3, "forge-qa", c.state, runURL, verdicts[c.state]); err != nil {
					t.Fatalf("SetStatus %s: %v", c.state, err)
				}
			}
			reqs := cap.all()
			if len(reqs) != 3 {
				t.Fatalf("%d requests for 3 statuses, want one each: %+v", len(reqs), reqs)
			}
			for i, c := range cases[kind] {
				r := reqs[i]
				if r.Method != http.MethodPost || !strings.Contains(r.Path, sha3) {
					t.Errorf("request %d = %s %s", i, r.Method, r.Path)
				}
				if kind == kindCloud && !strings.HasSuffix(r.Path, "/commit/"+sha3+"/statuses/build") {
					t.Errorf("cloud status path = %s", r.Path)
				}
				if kind == kindDC && !strings.HasSuffix(r.Path, "/rest/build-status/1.0/commits/"+sha3) {
					t.Errorf("data center status path = %s", r.Path)
				}
				body := mustJSON(t, r.Body)
				if body["state"] != c.native || body["key"] != "forge-qa" || body["url"] != runURL || body["description"] != c.desc {
					t.Errorf("request %d body = %s, want state %s and the run url", i, r.Body, c.native)
				}
				if r.Auth != "Bearer "+fixtureToken {
					t.Errorf("request %d authorization header is not the connector credential", i)
				}
			}
		})
	}
}

func TestBitbucket_AC2_StateAliasesLimitsAndErrors(t *testing.T) {
	for _, kind := range allKinds {
		t.Run(kind, func(t *testing.T) {
			a, h, _ := live(t, kind)
			ctx := context.Background()
			for _, state := range []string{"pending", "pass", "fail", "risk", "SUCCESSFUL", "FAILED", "INPROGRESS", "STOPPED"} {
				if err := a.SetStatus(ctx, sha3, "", state, "https://qa.example.test/r", "d"); err != nil {
					t.Errorf("SetStatus(%q): %v", state, err)
				}
			}
			want := []string{"INPROGRESS", "SUCCESSFUL", "FAILED", "STOPPED", "SUCCESSFUL", "FAILED", "INPROGRESS", "STOPPED"}
			if kind == kindDC {
				want = []string{"INPROGRESS", "SUCCESSFUL", "FAILED", "FAILED", "SUCCESSFUL", "FAILED", "INPROGRESS", "FAILED"}
			}
			for i, st := range h.statuses {
				if st["state"] != want[i] || st["key"] != "forge-qa" {
					t.Errorf("status %d = %v, want %s with the default key", i, st, want[i])
				}
			}
			if err := a.SetStatus(ctx, sha3, "forge-qa", "banana", "https://qa.example.test/r", ""); !errors.Is(err, ports.ErrInvalid) {
				t.Errorf("unknown state err = %v, want ErrInvalid", err)
			}
			if err := a.SetStatus(ctx, sha3, "forge-qa", "success", "", ""); !errors.Is(err, ports.ErrInvalid) {
				t.Errorf("empty url err = %v, want ErrInvalid", err)
			}
			if err := a.SetStatus(ctx, "", "forge-qa", "success", "https://qa.example.test/r", ""); !errors.Is(err, ports.ErrInvalid) {
				t.Errorf("empty sha err = %v, want ErrInvalid", err)
			}
			before := len(h.statuses)
			long := strings.Repeat("é", 300) + " token=Bearer abcdefghijklmnopqrstuvwxyz0123456789"
			if err := a.SetStatus(ctx, sha3, "forge-qa", "success", "https://qa.example.test/r", long); err != nil {
				t.Fatal(err)
			}
			desc, _ := h.statuses[before]["description"].(string)
			if len([]rune(desc)) > 255 || len(desc) > 255 || strings.Contains(desc, "abcdefghijklmnopqrstuvwxyz") {
				t.Errorf("description = %d bytes %q, want at most 255 bytes and redacted", len(desc), desc)
			}
		})
	}
}

func hookRequest(t testing.TB, secret, event string, body []byte) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/hooks/scm", strings.NewReader(string(body)))
	req.Header.Set("X-Event-Key", event)
	if secret != "" {
		req.Header.Set("X-Hub-Signature", bitbucket.Sign(secret, body))
	}
	return req
}

func cloudPRHook(t testing.TB, extra map[string]any) []byte {
	t.Helper()
	m := newModel()
	payload := map[string]any{
		"actor":       map[string]any{"display_name": "Ann Author"},
		"repository":  map[string]any{"full_name": "acme/app"},
		"pullrequest": fakeCloud{m}.cloudPR(m.prs[0]),
	}
	for k, v := range extra {
		payload[k] = v
	}
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func dcPRHook(t testing.TB, event string, extra map[string]any) []byte {
	t.Helper()
	m := newModel()
	payload := map[string]any{
		"eventKey":    event,
		"actor":       map[string]any{"name": "ann", "displayName": "Ann Author"},
		"repository":  map[string]any{"slug": "app", "project": map[string]any{"key": "HOS"}},
		"pullRequest": fakeDC{m}.dcPR(m.prs[0]),
	}
	for k, v := range extra {
		payload[k] = v
	}
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBitbucket_AC3_InvalidSignatureIsRejectedBeforeParsing(t *testing.T) {
	for _, kind := range allKinds {
		t.Run(kind, func(t *testing.T) {
			a, _, _ := live(t, kind)
			garbage := []byte("{ this is not json")
			good := cloudPRHook(t, nil)
			cases := map[string]*http.Request{
				"wrong secret": hookRequest(t, "another-webhook-secret", "pullrequest:updated", good),
				"unsigned":     hookRequest(t, "", "pullrequest:updated", good),
				"garbage body": hookRequest(t, "another-webhook-secret", "pullrequest:updated", garbage),
				"not sha256 prefix": func() *http.Request {
					r := hookRequest(t, "", "x", good)
					r.Header.Set("X-Hub-Signature", "sha1=abcd")
					return r
				}(),
				"not hex": func() *http.Request {
					r := hookRequest(t, "", "x", good)
					r.Header.Set("X-Hub-Signature", "sha256=zz")
					return r
				}(),
				"tampered body": func() *http.Request {
					r := hookRequest(t, "", "pullrequest:updated", append(append([]byte{}, good...), ' '))
					r.Header.Set("X-Hub-Signature", bitbucket.Sign(fixtureHook, good))
					return r
				}(),
			}
			for name, req := range cases {
				ev, err := a.VerifyWebhook(context.Background(), req)
				if !errors.Is(err, bitbucket.ErrBadSignature) {
					t.Errorf("%s: err = %v, want ErrBadSignature", name, err)
				}
				if ev != (bitbucket.Event{}) {
					t.Errorf("%s: event %+v was returned for a bad signature", name, ev)
				}
			}
			req := hookRequest(t, "another-webhook-secret", "pullrequest:updated", good)
			if _, err := a.WebhookVerify(context.Background(), req); !errors.Is(err, bitbucket.ErrBadSignature) {
				t.Errorf("WebhookVerify err = %v, want ErrBadSignature", err)
			}
		})
	}
}

func TestBitbucket_AC3_ValidSignatureReturnsTheEvent(t *testing.T) {
	ctx := context.Background()
	want := bitbucket.Event{
		Kind: bitbucket.KindPRUpdated, Repo: "acme/app", PRID: "12", HeadSHA: sha3,
		Branch: "feature/HOS-7-fmt", Base: "main", TicketKey: "HOS-7", Actor: "Ann Author",
	}
	t.Run(kindCloud, func(t *testing.T) {
		a, _, _ := live(t, kindCloud)
		ev, err := a.VerifyWebhook(ctx, hookRequest(t, fixtureHook, "pullrequest:updated", cloudPRHook(t, nil)))
		if err != nil || ev != want {
			t.Fatalf("event = %+v, %v\nwant    %+v", ev, err, want)
		}
		pe, err := a.WebhookVerify(ctx, hookRequest(t, fixtureHook, "pullrequest:updated", cloudPRHook(t, nil)))
		wantPort := common.ScmEvent{Kind: "pr_updated", Repo: "acme/app", PRID: "12", Ref: "feature/HOS-7-fmt", SHA: sha3, Actor: "Ann Author"}
		if err != nil || pe != wantPort {
			t.Errorf("port event = %+v, %v; want %+v", pe, err, wantPort)
		}
	})
	t.Run(kindDC, func(t *testing.T) {
		a, _, _ := live(t, kindDC)
		w := want
		w.Repo = "HOS/app"
		ev, err := a.VerifyWebhook(ctx, hookRequest(t, fixtureHook, "pr:from_ref_updated", dcPRHook(t, "pr:from_ref_updated", nil)))
		if err != nil || ev != w {
			t.Fatalf("event = %+v, %v\nwant    %+v", ev, err, w)
		}
		// The event key may come from the payload when the header is absent.
		req := hookRequest(t, fixtureHook, "", dcPRHook(t, "pr:from_ref_updated", nil))
		if ev, err := a.VerifyWebhook(ctx, req); err != nil || ev.Kind != bitbucket.KindPRUpdated {
			t.Errorf("payload event key: %+v, %v", ev, err)
		}
	})
}

func TestBitbucket_AC3_SignedButUnparsablePayloadIsInvalidNotBadSignature(t *testing.T) {
	a, _, _ := live(t, kindCloud)
	_, err := a.VerifyWebhook(context.Background(), hookRequest(t, fixtureHook, "pullrequest:updated", []byte("{nope")))
	if !errors.Is(err, ports.ErrInvalid) || errors.Is(err, bitbucket.ErrBadSignature) {
		t.Errorf("err = %v, want ErrInvalid", err)
	}
}

func TestBitbucket_AC3_WebhookSecretIsRequiredAndResolvedPerCall(t *testing.T) {
	cfg := cloudConfig()
	delete(cfg, "webhookSecretRef")
	a := newAdapterWith(t, kindCloud, cfg, handlerTransport{newHost(kindCloud).h})
	_, err := a.VerifyWebhook(context.Background(), hookRequest(t, fixtureHook, "pullrequest:updated", cloudPRHook(t, nil)))
	if !errors.Is(err, bitbucket.ErrNoWebhookSecret) {
		t.Errorf("no ref: err = %v, want ErrNoWebhookSecret", err)
	}

	cfg = cloudConfig()
	cfg["webhookSecretRef"] = "env:MISSING"
	a = newAdapterWith(t, kindCloud, cfg, handlerTransport{newHost(kindCloud).h})
	_, err = a.VerifyWebhook(context.Background(), hookRequest(t, fixtureHook, "pullrequest:updated", cloudPRHook(t, nil)))
	if err == nil || errors.Is(err, bitbucket.ErrBadSignature) || !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unresolvable ref: err = %v, want the resolver error", err)
	}
}

func TestBitbucket_AC3_EventKindsAndCommands(t *testing.T) {
	ctx := context.Background()
	comment := func(text string) map[string]any {
		return map[string]any{"comment": map[string]any{"id": 77, "content": map[string]any{"raw": text}}}
	}
	cloudCases := []struct {
		name, key string
		extra     map[string]any
		kind      string
		command   string
		ignored   bool
	}{
		{"created", "pullrequest:created", nil, bitbucket.KindPROpened, "", false},
		{"fulfilled", "pullrequest:fulfilled", nil, bitbucket.KindPRMerged, "", false},
		{"rejected", "pullrequest:rejected", nil, bitbucket.KindPRDeclined, "", false},
		{"command", "pullrequest:comment_created", comment("/forge-qa rerun"), bitbucket.KindComment, "rerun", false},
		{"bare command", "pullrequest:comment_created", comment("  /forge-qa  "), bitbucket.KindComment, "", false},
		{"not a command", "pullrequest:comment_created", comment("looks good"), "", "", true},
		{"similar prefix", "pullrequest:comment_created", comment("/forge-qa-other"), "", "", true},
		{"unknown event", "pullrequest:approved", nil, "", "", true},
	}
	a, _, _ := live(t, kindCloud)
	for _, c := range cloudCases {
		ev, err := a.VerifyWebhook(ctx, hookRequest(t, fixtureHook, c.key, cloudPRHook(t, c.extra)))
		if c.ignored {
			if !errors.Is(err, bitbucket.ErrIgnoredEvent) {
				t.Errorf("cloud %s: err = %v, want ErrIgnoredEvent", c.name, err)
			}
			continue
		}
		if err != nil || ev.Kind != c.kind || ev.Command != c.command {
			t.Errorf("cloud %s: %+v, %v", c.name, ev, err)
		}
	}
	push := map[string]any{"push": map[string]any{"changes": []any{
		map[string]any{"new": nil},
		map[string]any{"new": map[string]any{"type": "branch", "name": "bugfix/hos-9-typo", "target": map[string]any{"hash": sha2}}},
	}}}
	pushBody, _ := json.Marshal(map[string]any{"repository": map[string]any{"full_name": "acme/app"}, "actor": map[string]any{"nickname": "ann"}, "push": push["push"]})
	ev, err := a.VerifyWebhook(ctx, hookRequest(t, fixtureHook, "repo:push", pushBody))
	if err != nil || ev.Kind != bitbucket.KindPush || ev.Branch != "bugfix/hos-9-typo" || ev.HeadSHA != sha2 || ev.TicketKey != "HOS-9" || ev.Actor != "ann" {
		t.Errorf("cloud push: %+v, %v", ev, err)
	}
	deleted, _ := json.Marshal(map[string]any{"push": map[string]any{"changes": []any{map[string]any{"new": nil}}}})
	if _, err := a.VerifyWebhook(ctx, hookRequest(t, fixtureHook, "repo:push", deleted)); !errors.Is(err, bitbucket.ErrIgnoredEvent) {
		t.Errorf("branch deletion err = %v, want ErrIgnoredEvent", err)
	}

	dcA, _, _ := live(t, kindDC)
	dcComment := func(text string) map[string]any {
		return map[string]any{"comment": map[string]any{"id": 77, "text": text}}
	}
	for _, c := range []struct {
		key     string
		extra   map[string]any
		kind    string
		command string
		ignored bool
	}{
		{"pr:opened", nil, bitbucket.KindPROpened, "", false},
		{"pr:modified", nil, bitbucket.KindPRUpdated, "", false},
		{"pr:merged", nil, bitbucket.KindPRMerged, "", false},
		{"pr:declined", nil, bitbucket.KindPRDeclined, "", false},
		{"pr:comment:added", dcComment("/forge-qa status now"), bitbucket.KindComment, "status now", false},
		{"pr:comment:added", dcComment("nice"), "", "", true},
		{"pr:reviewer:approved", nil, "", "", true},
	} {
		ev, err := dcA.VerifyWebhook(ctx, hookRequest(t, fixtureHook, c.key, dcPRHook(t, c.key, c.extra)))
		if c.ignored {
			if !errors.Is(err, bitbucket.ErrIgnoredEvent) {
				t.Errorf("dc %s: err = %v, want ErrIgnoredEvent", c.key, err)
			}
			continue
		}
		if err != nil || ev.Kind != c.kind || ev.Command != c.command {
			t.Errorf("dc %s: %+v, %v", c.key, ev, err)
		}
	}
	dcPush, _ := json.Marshal(map[string]any{
		"eventKey":   "repo:refs_changed",
		"repository": map[string]any{"slug": "app", "project": map[string]any{"key": "HOS"}},
		"changes": []any{
			map[string]any{"ref": map[string]any{"displayId": "v1", "type": "TAG"}, "toHash": sha1, "type": "ADD"},
			map[string]any{"ref": map[string]any{"displayId": "feature/HOS-12-x", "type": "BRANCH"}, "toHash": sha2, "type": "UPDATE"},
		},
	})
	ev, err = dcA.VerifyWebhook(ctx, hookRequest(t, fixtureHook, "repo:refs_changed", dcPush))
	if err != nil || ev.Kind != bitbucket.KindPush || ev.Branch != "feature/HOS-12-x" || ev.HeadSHA != sha2 || ev.TicketKey != "HOS-12" || ev.Repo != "HOS/app" {
		t.Errorf("dc push: %+v, %v", ev, err)
	}
}

func TestBitbucket_AC4_DataCenterReadsUse10EndpointsAndMatchCloudShape(t *testing.T) {
	type readout struct {
		Root, Src []common.RepoFile
		File      string
		Blame     []common.BlameLine
	}
	ctx := context.Background()
	results := map[string]readout{}
	caps := map[string]*capture{}
	for _, kind := range allKinds {
		t.Run(kind, func(t *testing.T) {
			a, cap := recorded(t, kind, kind+"_read")
			var r readout
			var err error
			if r.Root, err = a.ListFiles(ctx, "main", ""); err != nil {
				t.Fatal(err)
			}
			if r.Src, err = a.ListFiles(ctx, "main", "src"); err != nil {
				t.Fatal(err)
			}
			data, err := a.GetFile(ctx, "main", "src/main.go")
			if err != nil {
				t.Fatal(err)
			}
			r.File = string(data)
			if r.Blame, err = a.Blame(ctx, "main", "src/main.go"); err != nil {
				t.Fatal(err)
			}
			if _, err := a.GetFile(ctx, "main", "no/such.go"); !errors.Is(err, ports.ErrNotFound) {
				t.Errorf("missing file err = %v, want ErrNotFound", err)
			}
			results[kind], caps[kind] = r, cap
		})
	}
	cloud, dcr := results[kindCloud], results[kindDC]
	if !reflect.DeepEqual(cloud, dcr) {
		t.Errorf("Cloud and Data Center disagree:\ncloud %+v\ndc    %+v", cloud, dcr)
	}
	wantRoot := []common.RepoFile{{Path: "README.md", Size: 10}, {Path: "docs", IsDir: true}, {Path: "src", IsDir: true}}
	if !reflect.DeepEqual(dcr.Root, wantRoot) {
		t.Errorf("root listing = %+v, want %+v", dcr.Root, wantRoot)
	}
	if dcr.File != mainV3 {
		t.Errorf("file = %q", dcr.File)
	}
	wantBlame := []common.BlameLine{
		{Line: 1, Author: "Ann Author", Commit: sha1}, {Line: 2, Author: "Ann Author", Commit: sha1},
		{Line: 3, Author: "Bob Builder", Commit: sha2}, {Line: 4, Author: "Bob Builder", Commit: sha2},
		{Line: 5, Author: "Carol Coder", Commit: sha3},
	}
	if !reflect.DeepEqual(dcr.Blame, wantBlame) {
		t.Errorf("blame = %+v, want %+v", dcr.Blame, wantBlame)
	}
	for _, r := range caps[kindDC].all() {
		if !strings.HasPrefix(r.Path, "/stash/rest/api/1.0/projects/HOS/repos/app") {
			t.Errorf("data center call outside the 1.0 API: %s", r.Path)
		}
	}
	if n := len(caps[kindDC].matching(http.MethodGet, "/raw/src/main.go")); n != 1 {
		t.Errorf("raw calls = %d, want 1 (data center reads file content through /raw)", n)
	}
	blame := 0
	for _, r := range caps[kindDC].all() {
		if strings.Contains(r.Path, "/browse/src/main.go") && strings.Contains(r.Query, "blame=true") {
			blame++
		}
	}
	if blame != 1 {
		t.Errorf("blame calls = %d, want 1 browse request with blame=true", blame)
	}
	for _, r := range caps[kindCloud].all() {
		if !strings.HasPrefix(r.Path, "/2.0/repositories/acme/app") {
			t.Errorf("cloud call outside the 2.0 API: %s", r.Path)
		}
	}
}

func TestBitbucket_AC4_ConformanceSuitePassesForCloudAndDC(t *testing.T) {
	for _, kind := range allKinds {
		t.Run(kind, func(t *testing.T) {
			portstest.ScmSuite(t, func() ports.Scm {
				a, _, _ := live(t, kind)
				return a
			})
		})
	}
}
