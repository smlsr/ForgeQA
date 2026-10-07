package bitbucket_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/bitbucket"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

func TestBitbucket_AC4_DCFilesAndBlameUseThe10EndpointsAndMatchCloud(t *testing.T) {
	dc, dcSpy := newDC(t, "dc-files")
	cloud, _ := newCloud(t, "cloud-files-compare")

	dcRoot, err := dc.ListFiles(ctx(), sha3, "")
	if err != nil {
		t.Fatal(err)
	}
	cloudRoot, err := cloud.ListFiles(ctx(), sha3, "")
	if err != nil {
		t.Fatal(err)
	}
	if !sameFiles(dcRoot, cloudRoot) {
		t.Errorf("ListFiles(root): dc %+v, cloud %+v", dcRoot, cloudRoot)
	}
	dcSub, err := dc.ListFiles(ctx(), sha3, "src")
	if err != nil || len(dcSub) != 1 || dcSub[0] != (common.RepoFile{Path: appPath, Size: int64(len(appHead))}) {
		t.Errorf("ListFiles(src) = %+v, %v", dcSub, err)
	}

	dcFile, err := dc.GetFile(ctx(), sha3, appPath)
	if err != nil {
		t.Fatal(err)
	}
	cloudFile, _ := cloud.GetFile(ctx(), sha3, appPath)
	if string(dcFile) != appHead || string(dcFile) != string(cloudFile) {
		t.Errorf("GetFile: dc %q, cloud %q", dcFile, cloudFile)
	}
	if _, err := dc.GetFile(ctx(), sha3, "no/such.txt"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("GetFile(missing) = %v, want ErrNotFound", err)
	}

	dcBlame, err := dc.Blame(ctx(), sha3, appPath)
	if err != nil {
		t.Fatal(err)
	}
	checkBlame(t, dcBlame)
	cloudBlame, _ := cloud.Blame(ctx(), sha3, appPath)
	for i := range dcBlame {
		if dcBlame[i] != cloudBlame[i] {
			t.Errorf("blame line %d: dc %+v, cloud %+v", i+1, dcBlame[i], cloudBlame[i])
		}
	}

	for _, c := range dcSpy.all() {
		if !strings.Contains(c.URL, "/rest/api/1.0/projects/HOS/repos/demo/") || strings.Contains(c.URL, "/2.0/") {
			t.Errorf("request %s %s is not a Data Center 1.0 endpoint", c.Method, c.URL)
		}
	}
	if len(dcSpy.matching("GET", "/browse/"+appPath+"?")) == 0 || len(dcSpy.matching("GET", "/raw/"+appPath)) == 0 {
		t.Errorf("expected browse and raw calls: %+v", dcSpy.all())
	}
	if got := dcSpy.matching("GET", "blame=true"); len(got) != 1 {
		t.Errorf("blame calls = %d, want 1", len(got))
	}
}

func TestBitbucket_AC1_DCGetPRAndUpsertPutsTheExistingCommentWithItsVersion(t *testing.T) {
	a, sp := newDC(t, "dc-pr12")
	d, err := a.GetPRDetail(ctx(), "12")
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "HOS-7 add login" || d.Head != featureBranch || d.HeadSHA != sha3 || d.State != "open" {
		t.Errorf("pull request = %+v", d.PullRequest)
	}
	if len(d.Files) != 2 || d.Files[0].Path != "docs/guide.md" || d.Files[0].Status != "added" || d.Files[1].Status != "modified" {
		t.Errorf("files = %+v", d.Files)
	}
	if len(d.Comments) != 1 || d.Comments[0].ID != "501" || d.Comments[0].Marker != verdictMarker {
		t.Errorf("forge-qa comments = %+v", d.Comments)
	}

	id, err := a.UpsertPRComment(ctx(), "12", verdictMarker, "verdict: pass")
	if err != nil || id != "501" {
		t.Fatalf("upsert = %q, %v", id, err)
	}
	puts := sp.matching("PUT", "/pull-requests/12/comments/501")
	if len(puts) != 1 {
		t.Fatalf("PUT calls = %d: %+v", len(puts), sp.all())
	}
	var body struct {
		Version int
		Text    string
	}
	if err := json.Unmarshal([]byte(puts[0].Body), &body); err != nil {
		t.Fatal(err)
	}
	if body.Version != 3 || body.Text != "<!-- "+verdictMarker+" -->\nverdict: pass" {
		t.Errorf("PUT body = %+v", body)
	}
	if len(sp.matching("POST", "/comments")) != 0 {
		t.Error("a second comment was created")
	}
}

func TestBitbucket_AC1_DCUpsertCreatesWhenNoMarkerMatches(t *testing.T) {
	a, sp := newDC(t, "dc-upsert-new")
	id, err := a.UpsertPRComment(ctx(), "12", "qa:gate", "gate ok")
	if err != nil || id != "600" {
		t.Fatalf("upsert = %q, %v", id, err)
	}
	if len(sp.matching("POST", "/pull-requests/12/comments")) != 1 {
		t.Errorf("calls = %+v", sp.all())
	}
}

func TestBitbucket_AC2_DCSetStatusUsesTheBuildStatusAPIAndRiskIsFailed(t *testing.T) {
	a, sp := newDC(t, "dc-status")
	const link = "https://qa.example.org/console/runs/r-42"
	for _, tc := range []struct{ verdict, want string }{{"pass", "SUCCESSFUL"}, {"fail", "FAILED"}, {"risk", "FAILED"}, {"pending", "INPROGRESS"}} {
		before := len(sp.all())
		if err := a.SetStatus(ctx(), sha3, "forge-qa", tc.verdict, link, "verdict "+tc.verdict); err != nil {
			t.Fatalf("%s: %v", tc.verdict, err)
		}
		if got := len(sp.all()) - before; got != 1 {
			t.Errorf("%s sent %d requests, want 1", tc.verdict, got)
		}
		last := sp.all()[len(sp.all())-1]
		if last.Method != "POST" || !strings.HasSuffix(last.URL, "/rest/build-status/1.0/commits/"+sha3) {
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
}

func TestBitbucket_AC5_DCDiffListBranchesAndOpenPR(t *testing.T) {
	a, sp := newDC(t, "dc-prs")
	d, err := a.Diff(ctx(), sha1, sha3)
	if err != nil {
		t.Fatal(err)
	}
	if d.Patch != fixturePatch {
		t.Errorf("patch = %q", d.Patch)
	}
	want := []common.ChangedFile{
		{Path: "docs/guide.md", Status: "added"}, {Path: appPath, Status: "modified"},
		{Path: "old.txt", Status: "deleted"}, {Path: "b.txt", OldPath: "a.txt", Status: "renamed"},
	}
	if len(d.Files) != len(want) {
		t.Fatalf("diff files = %+v", d.Files)
	}
	for i := range want {
		if d.Files[i] != want[i] {
			t.Errorf("diff file %d = %+v, want %+v", i, d.Files[i], want[i])
		}
	}
	if got := sp.matching("GET", "/compare/diff?from="+sha1+"&to="+sha3); len(got) != 1 {
		t.Errorf("compare calls: %+v", sp.all())
	}

	list, err := a.ListPRs(ctx())
	if err != nil || len(list) != 3 {
		t.Fatalf("ListPRs = %+v, %v", list, err)
	}
	if err := a.CreateBranch(ctx(), "qa/HOS-7/pass1", "main"); err != nil {
		t.Fatal(err)
	}
	if err := a.CreateBranch(ctx(), "qa/HOS-7/pass1", "main"); err != nil {
		t.Errorf("second CreateBranch: %v", err)
	}
	pr, err := a.OpenPR(ctx(), "qa/HOS-7/pass1", "main", "QA: HOS-7", "body")
	if err != nil || pr.ID != "13" || pr.Head != "qa/HOS-7/pass1" || pr.Base != "main" {
		t.Fatalf("OpenPR = %+v, %v", pr, err)
	}
	again, err := a.OpenPR(ctx(), "qa/HOS-7/pass1", "main", "QA: HOS-7", "body")
	if err != nil || again.ID != pr.ID {
		t.Errorf("second OpenPR = %+v, %v", again, err)
	}
}

func TestBitbucket_AC5_DCReviewersAreSentOnOpenPR(t *testing.T) {
	a, sp := newDC(t, "dc-reviewers", func(c *bitbucket.Config) { c.Reviewers = []string{"alice"} })
	if err := a.CreateBranch(ctx(), "qa/HOS-8/pass1", "main"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.OpenPR(ctx(), "qa/HOS-8/pass1", "main", "QA: HOS-8", "body"); err != nil {
		t.Fatal(err)
	}
	posts := sp.matching("POST", "/pull-requests")
	if len(posts) != 1 || !strings.Contains(posts[0].Body, `"reviewers":[{"user":{"name":"alice"}}]`) ||
		!strings.Contains(posts[0].Body, `"id":"refs/heads/qa/HOS-8/pass1"`) {
		t.Errorf("open PR request = %+v", posts)
	}
}

func TestBitbucket_AC4_DCPassesTheScmConformanceSuite(t *testing.T) {
	a, _ := newDC(t, "dc-conformance")
	portstest.ScmSuite(t, func() ports.Scm { return a })
}

func TestBitbucket_AC5_DCProbe(t *testing.T) {
	a, _ := newDC(t, "dc-probe")
	p, err := a.Probe(ctx())
	if err != nil || !p.OK {
		t.Fatalf("Probe = %+v, %v", p, err)
	}
}

func TestBitbucket_AC5_DCConstructorNeedsItsKeys(t *testing.T) {
	h := connectors.NewHTTPClient(connectors.HTTPOptions{})
	if _, err := bitbucket.NewDC(spec(t, bitbucket.KindDC, bitbucket.Config{Repo: "demo"}, h), nil); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("NewDC without baseUrl = %v, want ErrInvalid", err)
	}
	if _, err := bitbucket.NewCloud(spec(t, bitbucket.KindCloud, bitbucket.Config{Repo: "demo"}, h), nil); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("NewCloud without workspace = %v, want ErrInvalid", err)
	}
}
