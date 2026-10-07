package bitbucket_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/bitbucket"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

func TestBitbucket_AC1_CloudGetPRReturnsFilesAndForgeQAComment(t *testing.T) {
	a, _ := newCloud(t, "cloud-pr12")
	d, err := a.GetPRDetail(ctx(), "12")
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "HOS-7 add login" || d.Head != featureBranch || d.Base != "main" || d.HeadSHA != sha3 || d.State != "open" {
		t.Errorf("pull request = %+v", d.PullRequest)
	}
	if !strings.HasSuffix(d.URL, "/pull-requests/12") {
		t.Errorf("url = %q", d.URL)
	}
	wantFiles := []common.ChangedFile{{Path: "docs/guide.md", Status: "added"}, {Path: appPath, Status: "modified"}}
	if len(d.Files) != 2 || d.Files[0] != wantFiles[0] || d.Files[1] != wantFiles[1] {
		t.Errorf("files = %+v, want %+v", d.Files, wantFiles)
	}
	if len(d.Comments) != 1 || d.Comments[0].ID != "501" || d.Comments[0].Marker != verdictMarker || d.Comments[0].Body != "earlier verdict: pending" {
		t.Errorf("forge-qa comments = %+v, want only #501 (the human comment is not one)", d.Comments)
	}
	pr, err := a.GetPR(ctx(), "12")
	if err != nil || pr.ID != "12" || pr.HeadSHA != sha3 {
		t.Errorf("GetPR = %+v, %v", pr, err)
	}
}

func TestBitbucket_AC1_CloudUpsertUpdatesTheExistingCommentWithPUT(t *testing.T) {
	a, sp := newCloud(t, "cloud-upsert")
	id, err := a.UpsertPRComment(ctx(), "12", verdictMarker, "verdict: pass")
	if err != nil {
		t.Fatal(err)
	}
	if id != "501" {
		t.Errorf("comment id = %q, want the existing 501", id)
	}
	puts := sp.matching("PUT", "/pullrequests/12/comments/501")
	if len(puts) != 1 {
		t.Fatalf("PUT calls = %d, want 1: %+v", len(puts), sp.all())
	}
	var body struct{ Content struct{ Raw string } }
	if err := json.Unmarshal([]byte(puts[0].Body), &body); err != nil {
		t.Fatal(err)
	}
	if body.Content.Raw != "<!-- "+verdictMarker+" -->\nverdict: pass" {
		t.Errorf("PUT body raw = %q", body.Content.Raw)
	}
	if posts := sp.matching("POST", "/comments"); len(posts) != 0 {
		t.Errorf("a second comment was created: %+v", posts)
	}

	again, err := a.UpsertPRComment(ctx(), "12", verdictMarker, "verdict: pass again")
	if err != nil || again != "501" {
		t.Errorf("second upsert = %q, %v", again, err)
	}
}

func TestBitbucket_AC1_CloudUpsertCreatesWhenNoMarkerMatches(t *testing.T) {
	a, sp := newCloud(t, "cloud-upsert-new")
	id, err := a.UpsertPRComment(ctx(), "12", "qa:gate", "gate ok")
	if err != nil {
		t.Fatal(err)
	}
	if id != "600" {
		t.Errorf("new comment id = %q", id)
	}
	if n := len(sp.matching("POST", "/pullrequests/12/comments")); n != 1 {
		t.Errorf("POST calls = %d, want 1", n)
	}
	if _, err := a.UpsertPRComment(ctx(), "12", "has space", "x"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("a marker with a space = %v, want ErrInvalid", err)
	}
	if _, err := a.GetPR(ctx(), "twelve"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("a non-numeric id = %v, want ErrInvalid", err)
	}
}

func TestBitbucket_AC2_CloudSetStatusMapsVerdictsOneRequestEach(t *testing.T) {
	a, sp := newCloud(t, "cloud-status")
	const link = "https://qa.example.org/console/runs/r-42"
	for _, tc := range []struct{ verdict, want string }{{"pass", "SUCCESSFUL"}, {"fail", "FAILED"}, {"risk", "STOPPED"}} {
		before := len(sp.all())
		if err := a.SetStatus(ctx(), sha3, "forge-qa", tc.verdict, link, "verdict "+tc.verdict); err != nil {
			t.Fatalf("%s: %v", tc.verdict, err)
		}
		if got := len(sp.all()) - before; got != 1 {
			t.Errorf("%s sent %d requests, want 1", tc.verdict, got)
		}
		last := sp.all()[len(sp.all())-1]
		if last.Method != "POST" || !strings.HasSuffix(last.URL, "/commit/"+sha3+"/statuses/build") {
			t.Errorf("%s request = %+v", tc.verdict, last)
		}
		var body map[string]string
		if err := json.Unmarshal([]byte(last.Body), &body); err != nil {
			t.Fatal(err)
		}
		if body["state"] != tc.want || body["key"] != "forge-qa" || body["url"] != link || body["description"] != "verdict "+tc.verdict {
			t.Errorf("%s body = %v, want state %s", tc.verdict, body, tc.want)
		}
	}
	if err := a.SetStatus(ctx(), sha3, "forge-qa", "pending", link, ""); err != nil {
		t.Errorf("pending: %v", err)
	}
	if err := a.SetStatus(ctx(), sha3, "forge-qa", "bogus", link, ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("unknown state = %v, want ErrInvalid", err)
	}
}

func TestBitbucket_AC4_CloudFilesBlameAndDiff(t *testing.T) {
	a, sp := newCloud(t, "cloud-files")
	files, err := a.ListFiles(ctx(), sha3, "")
	if err != nil {
		t.Fatal(err)
	}
	want := []common.RepoFile{{Path: "README.md", Size: 7}, {Path: "docs", IsDir: true}, {Path: "src", IsDir: true}}
	if !sameFiles(files, want) {
		t.Errorf("ListFiles(root) = %+v, want %+v", files, want)
	}
	sub, err := a.ListFiles(ctx(), sha3, "src")
	if err != nil || len(sub) != 1 || sub[0].Path != appPath {
		t.Errorf("ListFiles(src) = %+v, %v", sub, err)
	}
	b, err := a.GetFile(ctx(), sha3, appPath)
	if err != nil || string(b) != appHead {
		t.Errorf("GetFile = %q, %v", b, err)
	}
	if _, err := a.GetFile(ctx(), sha3, "no/such.txt"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("GetFile(missing) = %v, want ErrNotFound", err)
	}
	blame, err := a.Blame(ctx(), sha3, appPath)
	if err != nil {
		t.Fatal(err)
	}
	checkBlame(t, blame)
	if got := len(sp.matching("GET", "/filehistory/")); got != 2 {
		t.Errorf("history pages = %d, want 2 (three commits, two per page)", got)
	}

	d, err := a.Diff(ctx(), sha1, sha3)
	if err != nil {
		t.Fatal(err)
	}
	if d.Patch != fixturePatch {
		t.Errorf("patch = %q", d.Patch)
	}
	wantDiff := []common.ChangedFile{
		{Path: "docs/guide.md", Status: "added"}, {Path: appPath, Status: "modified"},
		{Path: "old.txt", Status: "deleted"}, {Path: "b.txt", OldPath: "a.txt", Status: "renamed"},
	}
	if len(d.Files) != len(wantDiff) {
		t.Fatalf("diff files = %+v", d.Files)
	}
	for i := range wantDiff {
		if d.Files[i] != wantDiff[i] {
			t.Errorf("diff file %d = %+v, want %+v", i, d.Files[i], wantDiff[i])
		}
	}
	if len(sp.matching("GET", "/diff/"+sha3+".."+sha1)) != 1 {
		t.Errorf("diff must read head..base: %+v", sp.all())
	}
}

func TestBitbucket_AC5_CloudListPRsOpenPRAndBranches(t *testing.T) {
	a, _ := newCloud(t, "cloud-prs")
	list, err := a.ListPRs(ctx())
	if err != nil || len(list) != 3 {
		t.Fatalf("ListPRs = %+v, %v (three open, two pages)", list, err)
	}
	if err := a.CreateBranch(ctx(), "qa/HOS-7/pass1", "main"); err != nil {
		t.Fatal(err)
	}
	if err := a.CreateBranch(ctx(), "qa/HOS-7/pass1", "main"); err != nil {
		t.Errorf("second CreateBranch: %v", err)
	}
	pr, err := a.OpenPR(ctx(), "qa/HOS-7/pass1", "main", "QA: HOS-7", "body")
	if err != nil || pr.ID != "13" || pr.Head != "qa/HOS-7/pass1" {
		t.Fatalf("OpenPR = %+v, %v", pr, err)
	}
	again, err := a.OpenPR(ctx(), "qa/HOS-7/pass1", "main", "QA: HOS-7", "body")
	if err != nil || again.ID != pr.ID {
		t.Errorf("second OpenPR = %+v, %v, want #%s", again, err, pr.ID)
	}
}

func TestBitbucket_AC5_CloudReviewersAreSentOnOpenPR(t *testing.T) {
	a, sp := newCloud(t, "cloud-reviewers", func(c *bitbucket.Config) { c.Reviewers = []string{"{reviewer-uuid-1}"} })
	if err := a.CreateBranch(ctx(), "qa/HOS-8/pass1", "main"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.OpenPR(ctx(), "qa/HOS-8/pass1", "main", "QA: HOS-8", "body"); err != nil {
		t.Fatal(err)
	}
	posts := sp.matching("POST", "/pullrequests")
	if len(posts) != 1 || !strings.Contains(posts[0].Body, `"reviewers":[{"uuid":"{reviewer-uuid-1}"}]`) {
		t.Errorf("open PR request = %+v", posts)
	}
}

func TestBitbucket_AC5_CloudSearchIsRestrictedToTheRepository(t *testing.T) {
	a, sp := newCloud(t, "cloud-search")
	got, err := a.Search(ctx(), "func c")
	if err != nil || len(got) != 1 || got[0].Path != appPath {
		t.Fatalf("Search = %+v, %v", got, err)
	}
	if reqs := sp.matching("GET", "/workspaces/hos/search/code"); len(reqs) != 1 || !strings.Contains(reqs[0].URL, "repo%3Ademo") {
		t.Errorf("search request = %+v", reqs)
	}
}

func TestBitbucket_AC4_CloudPassesTheScmConformanceSuite(t *testing.T) {
	a, _ := newCloud(t, "cloud-conformance")
	portstest.ScmSuite(t, func() ports.Scm { return a })
}

func TestBitbucket_AC5_CloudProbe(t *testing.T) {
	a, _ := newCloud(t, "cloud-probe")
	p, err := a.Probe(ctx())
	if err != nil || !p.OK {
		t.Fatalf("Probe = %+v, %v", p, err)
	}
}

func TestBitbucket_AC5_CloudProbeReportsAMissingRepository(t *testing.T) {
	a, _ := newCloud(t, "cloud-probe-missing", func(c *bitbucket.Config) { c.Repo = "gone" })
	p, err := a.Probe(ctx())
	if err != nil || p.OK || !strings.Contains(p.Detail, "not found") {
		t.Fatalf("Probe = %+v, %v", p, err)
	}
}

func sameFiles(got, want []common.RepoFile) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func checkBlame(t *testing.T, got []common.BlameLine) {
	t.Helper()
	if len(got) != len(wantBlame) {
		t.Fatalf("blame has %d lines, want %d: %+v", len(got), len(wantBlame), got)
	}
	for i, w := range wantBlame {
		if got[i].Line != i+1 || got[i].Author != w.author || got[i].Commit != w.commit {
			t.Errorf("blame line %d = %+v, want %s %s", i+1, got[i], w.author, w.commit)
		}
	}
}
