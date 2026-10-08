package s08author

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/harness"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

func checkNamed(t *testing.T, checks []common.IntegrityCheck, name string) common.IntegrityCheck {
	t.Helper()
	for _, c := range checks {
		if c.Check == name {
			return c
		}
	}
	t.Fatalf("no integrity check %q in %+v", name, checks)
	return common.IntegrityCheck{}
}

func mustValidateOutput(t *testing.T, out AuthoringResult) {
	t.Helper()
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := jsonschema.Validate("stage-S08", raw); err != nil {
		t.Fatalf("output does not satisfy schemas/stage-S08.json: %v\n%s", err, raw)
	}
}

func TestS08_AC1_fakeHarnessAddsRedisTestAndOpensPR(t *testing.T) {
	const testPath = "tests/redis/retention_ac1_test.go"
	fake := harness.NewFake(harness.Script{
		Files: map[string]string{testPath: testSource("redis", "TestRedis_AC1_retentionKeepsRecentEntries", okBody)},
		Result: &common.HarnessResult{
			Summary: "added retention test", FilesChanged: []string{testPath}, TestsAdded: []string{testPath},
		},
		Usage: harness.Usage{TokensIn: 900, TokensOut: 300, CostUsdMicros: 4200},
	})
	r := newRig(t, rigOptions{harness: fake})
	res, err := r.worker.Author(context.Background(), r.input("HOS-77", 1))
	if err != nil {
		t.Fatalf("Author: %v", err)
	}
	defer r.worker.Cleanup(res)
	out := res.Output
	if res.Status != common.StageStatusOk || out.Outcome != OutcomePass {
		t.Fatalf("status %s outcome %s reason %q detail %q", res.Status, out.Outcome, out.Reason, out.Detail)
	}

	// the subset ran in the sandbox and passed
	if cmds := r.sb.commands(); !contains(cmds, "go test ./tests/redis/... => 0") {
		t.Errorf("sandbox commands %v lack `go test ./tests/redis/...` with exit 0", cmds)
	}
	// integrity passed, every check
	if len(out.Integrity) == 0 {
		t.Fatal("no integrity checks in the result")
	}
	for _, c := range out.Integrity {
		if !c.Passed {
			t.Errorf("integrity %s failed: %s", c.Check, c.Details)
		}
	}
	if !checkNamed(t, out.Integrity, "allowlist").Passed || !checkNamed(t, out.Integrity, "post_hoc_diff").Passed {
		t.Error("allowlist and post_hoc_diff must pass")
	}
	// the result lists the file
	if len(out.TestsAdded) != 1 || out.TestsAdded[0] != testPath || len(out.FilesChanged) != 1 {
		t.Errorf("TestsAdded %v FilesChanged %v, want just %s", out.TestsAdded, out.FilesChanged, testPath)
	}
	mustValidateOutput(t, out)

	// branch qa/HOS-77/pass1: exactly one commit, both trailers
	const branch = "qa/HOS-77/pass1"
	if out.Branch != branch {
		t.Errorf("Branch = %q, want %q", out.Branch, branch)
	}
	if n := git(t, r.bare, "rev-list", "--count", "main.."+branch); n != "1" {
		t.Errorf("the branch has %s commits beyond main, want 1", n)
	}
	if got := git(t, r.bare, "log", "-1", "--format=%(trailers:key=Forge-Ticket,valueonly)", branch); got != "HOS-77" {
		t.Errorf("Forge-Ticket trailer = %q, want HOS-77", got)
	}
	if got := git(t, r.bare, "log", "-1", "--format=%(trailers:key=Forge-QA-Pass,valueonly)", branch); got != "1" {
		t.Errorf("Forge-QA-Pass trailer = %q, want 1", got)
	}
	if got := git(t, r.bare, "diff", "--name-only", "main", branch); got != testPath {
		t.Errorf("the commit changes %q, want only %s", got, testPath)
	}
	// the SCM has the branch and the pull request
	prs, _ := r.scm.ListPRs(context.Background())
	if len(prs) != 1 || prs[0].Head != branch || prs[0].Base != "main" || prs[0].Title != "QA: HOS-77 pass 1" {
		t.Fatalf("pull requests = %+v", prs)
	}
	if out.PRURL != prs[0].URL {
		t.Errorf("PRURL = %q, want %q", out.PRURL, prs[0].URL)
	}
	body, ok := r.scm.PRComment(prs[0].ID, "forge-qa:s08:HOS-77")
	if !ok || !strings.Contains(body, "Plan: 1 case for AC-1.") || !strings.Contains(body, testPath) {
		t.Errorf("PR comment = %q", body)
	}
	// the cost is ledgered, the candidate is registered, the patch is stored
	if got := r.ledger.Total("01RUN"); got != 4200 {
		t.Errorf("ledger total = %d, want 4200", got)
	}
	if e := r.ledger.Entries()[0]; e.Kind != "model" || e.Model != "qa-author" || e.Stage != common.StageS08 || e.TokensIn != 900 {
		t.Errorf("ledger entry = %+v", e)
	}
	assets, _ := r.lib.Search(context.Background(), "p-hos", "retention_ac1")
	if len(assets) != 1 || assets[0].Approval != common.AssetApprovalCandidate || assets[0].Origin != common.AssetOriginRun ||
		assets[0].SkillKey != "redis-inject" || assets[0].Provenance.TicketRef != "HOS-77" || assets[0].Provenance.ACIDs[0] != "AC-1" {
		t.Errorf("library candidates = %+v", assets)
	}
	patch, ok := r.bundle.File("01RUN", "diff.patch")
	if !ok || !strings.Contains(string(patch), testPath) || strings.Contains(string(patch), ".qa-task") || strings.Contains(string(patch), "RESULT.json") {
		t.Errorf("diff.patch = %q (found %v)", patch, ok)
	}
	if out.DiffKey == "" || out.DiffKey == "diff.patch" {
		t.Errorf("DiffKey = %q, want the evidence key", out.DiffKey)
	}
	// the task the harness got carried the skill and the rules
	task := fake.Tasks()[0]
	if _, ok := task.Files[".qa-task/skills/redis-inject/SKILL.md"]; !ok || !strings.Contains(task.Instructions, "tests/redis/**") && !strings.Contains(task.Instructions, "tests/**") {
		t.Errorf("task = %v / %s", task.SkillKeys, task.Instructions)
	}
}

func TestS08_AC2_policyDeniesSourceWriteAndRunFailsWithWriteScopeViolation(t *testing.T) {
	fake := harness.NewFake(harness.Script{
		Files: map[string]string{
			"src/consumer.go":                   "package src\n\nfunc Consume() {}\n",
			"tests/redis/retention_ac1_test.go": testSource("redis", "TestRedis_AC1_x", okBody),
		},
		Usage: harness.Usage{CostUsdMicros: 77},
	})
	r := newRig(t, rigOptions{harness: fake}) // the host sandbox enforces the write scope as its policy
	res, err := r.worker.Author(context.Background(), r.input("HOS-77", 1))
	if err != nil {
		t.Fatalf("Author: %v", err)
	}
	defer r.worker.Cleanup(res)
	assertViolation(t, r, res)
	tb := checkNamed(t, res.Output.Integrity, "tool_boundary")
	if tb.Passed || !strings.Contains(tb.Details, "src/consumer.go") {
		t.Errorf("tool_boundary = %+v, want a failure naming src/consumer.go", tb)
	}
	if _, err := os.Stat(filepath.Join(res.Workdir, "src", "consumer.go")); err == nil {
		t.Error("src/consumer.go reached the checkout")
	}
	if _, err := os.Stat(filepath.Join(res.Workdir, "tests", "redis", "retention_ac1_test.go")); err == nil {
		t.Error("the legitimate test was kept: the whole authored change must be reverted")
	}
}

func TestS08_AC2_postHocDiffCatchesSourceWriteWithoutPolicy(t *testing.T) {
	fake := harness.NewFake(harness.Script{
		Files: map[string]string{"src/consumer.go": "package src\n\nfunc Consume() {}\n"},
	})
	// no policy at the tool boundary: only the post-hoc checks stand
	r := newRig(t, rigOptions{harness: fake, policy: allowAll{}})
	res, err := r.worker.Author(context.Background(), r.input("HOS-77", 1))
	if err != nil {
		t.Fatalf("Author: %v", err)
	}
	defer r.worker.Cleanup(res)
	assertViolation(t, r, res)
	for _, name := range []string{"allowlist", "post_hoc_diff"} {
		c := checkNamed(t, res.Output.Integrity, name)
		if c.Passed || !strings.Contains(c.Details, "src/consumer.go") {
			t.Errorf("%s = %+v, want a failure naming src/consumer.go", name, c)
		}
	}
	if _, err := os.Stat(filepath.Join(res.Workdir, "src", "consumer.go")); err == nil {
		t.Error("src/consumer.go was not reverted in the checkout")
	}
	if cmds := r.sb.commands(); len(cmds) != 0 {
		t.Errorf("the subset ran on an out-of-scope change: %v", cmds)
	}
}

func assertViolation(t *testing.T, r *rig, res Result) {
	t.Helper()
	if res.Status != common.StageStatusFail || res.Output.Outcome != OutcomeFail || res.Output.Reason != ReasonWriteScope {
		t.Fatalf("status %s outcome %s reason %q detail %q, want fail/%s", res.Status, res.Output.Outcome, res.Output.Reason, res.Output.Detail, ReasonWriteScope)
	}
	if got := git(t, r.bare, "branch", "--list", "qa/*"); got != "" {
		t.Errorf("a QA branch reached the remote: %q", got)
	}
	if pushed := r.git.pushed(); len(pushed) != 0 {
		t.Errorf("pushes = %v, want none", pushed)
	}
	if len(r.scm.CallsTo("CreateBranch"))+len(r.scm.CallsTo("OpenPR")) != 0 {
		t.Errorf("the SCM was written: %v", r.scm.Calls())
	}
	if prs, _ := r.scm.ListPRs(context.Background()); len(prs) != 0 {
		t.Errorf("pull requests = %+v", prs)
	}
	if res.Output.Commit != "" || res.Output.PRURL != "" || res.Output.Branch != "" {
		t.Errorf("output names a commit, PR or branch: %+v", res.Output)
	}
	mustValidateOutput(t, res.Output)
}

func TestS08_AC3_missingResultJSONFailsNoResultAndLedgersCost(t *testing.T) {
	fake := harness.NewFake(harness.Script{
		Files:    map[string]string{"tests/redis/a_ac1_test.go": testSource("redis", "TestRedis_AC1_a", okBody)},
		NoResult: true,
		Usage:    harness.Usage{TokensIn: 10, TokensOut: 20, CostUsdMicros: 1234},
	})
	r := newRig(t, rigOptions{harness: fake})
	res, err := r.worker.Author(context.Background(), r.input("HOS-77", 1))
	if err != nil {
		t.Fatal(err)
	}
	defer r.worker.Cleanup(res)
	if res.Status != common.StageStatusFail || res.Output.Reason != ReasonNoResult {
		t.Fatalf("status %s reason %q, want fail/%s", res.Status, res.Output.Reason, ReasonNoResult)
	}
	entries := r.ledger.Entries()
	if len(entries) != 1 || entries[0].CostUsdMicros != 1234 || entries[0].Model != "qa-author" || entries[0].RunID != "01RUN" {
		t.Errorf("ledger = %+v, want one qa-author entry of 1234", entries)
	}
	if res.Output.CostUsdMicros != 1234 {
		t.Errorf("result cost = %d, want 1234", res.Output.CostUsdMicros)
	}
	if got := git(t, r.bare, "branch", "--list", "qa/*"); got != "" {
		t.Errorf("a QA branch reached the remote: %q", got)
	}
	mustValidateOutput(t, res.Output)
}

const ordersAC1 = `package api

import "testing"

// @ac AC-1
// @area orders
func TestOrders_AC1_total(t *testing.T) {
	if 1+1 != 2 {
		t.Fatal("sum")
	}
}
`

const ordersAC2 = `package api

import "testing"

// @ac AC-2
// @area orders
func TestOrders_AC2_discount(t *testing.T) {
	if 10-1 != 9 {
		t.Fatal("discount")
	}
}
`

func TestS08_AC4_testFixScopeFailsAndRevertsExtraFileAsRisk(t *testing.T) {
	const ac1, ac2 = "tests/api/orders_ac1_test.go", "tests/api/orders_ac2_test.go"
	amendedAC2 := strings.Replace(ordersAC2, "10-1 != 9", "10-2 != 8", 1)
	amendedAC1 := strings.Replace(ordersAC1, "1+1 != 2", "2+2 != 4", 1)
	fake := harness.NewFake(harness.Script{
		Files:  map[string]string{ac2: amendedAC2, ac1: amendedAC1},
		Result: &common.HarnessResult{Summary: "fixed AC-2", TestsAmended: []string{ac2, ac1}},
	})
	r := newRig(t, rigOptions{harness: fake, extra: map[string]string{ac1: ordersAC1, ac2: ordersAC2}})
	in := r.input("HOS-78", 2, harness.SkillBundle{
		Manifest: common.SkillManifest{Key: "gotest-unit", OutputPaths: map[string][]string{"go": {"tests/api/**"}}, Execution: common.SkillExecution{Runner: common.RunnerGotest}},
		SkillMD:  "# gotest-unit",
	})
	in.Run.Mode = common.RunModeTestFix
	in.Instruction = "AC-2 discount expectation is wrong; fix it"
	in.ScopeFiles = []string{ac2}
	res, err := r.worker.Author(context.Background(), in)
	if err != nil {
		t.Fatalf("Author: %v", err)
	}
	defer r.worker.Cleanup(res)
	out := res.Output
	if res.Status != common.StageStatusOk || out.Outcome != OutcomeRisk || out.Reason != ReasonScopeReverted {
		t.Fatalf("status %s outcome %s reason %q detail %q, want ok/risk/%s", res.Status, out.Outcome, out.Reason, out.Detail, ReasonScopeReverted)
	}
	scope := checkNamed(t, out.Integrity, "scope")
	if scope.Passed || !strings.Contains(scope.Details, ac1) {
		t.Errorf("scope = %+v, want a failure naming %s", scope, ac1)
	}
	if strings.Contains(scope.Details, ac2) {
		t.Errorf("scope names the in-scope file %s: %s", ac2, scope.Details)
	}
	if len(out.Reverted) != 1 || out.Reverted[0] != ac1 {
		t.Errorf("Reverted = %v, want [%s]", out.Reverted, ac1)
	}
	// the out-of-scope file is back to what main has; the in-scope one carries the fix
	got, _ := os.ReadFile(filepath.Join(res.Workdir, ac1))
	if string(got) != ordersAC1 {
		t.Errorf("%s was not reverted:\n%s", ac1, got)
	}
	// only the in-scope file is committed, on the pass-2 branch
	if names := git(t, r.bare, "diff", "--name-only", "main", "qa/HOS-78/pass2"); names != ac2 {
		t.Errorf("the commit changes %q, want only %s", names, ac2)
	}
	if len(out.TestsAmended) != 1 || out.TestsAmended[0] != ac2 || len(out.TestsAdded) != 0 {
		t.Errorf("TestsAmended %v TestsAdded %v", out.TestsAmended, out.TestsAdded)
	}
	if got := git(t, r.bare, "log", "-1", "--format=%(trailers:key=Forge-QA-Pass,valueonly)", "qa/HOS-78/pass2"); got != "2" {
		t.Errorf("Forge-QA-Pass = %q, want 2", got)
	}
	if patch, _ := r.bundle.File("01RUN", "diff.patch"); !strings.Contains(string(patch), ac2) || strings.Contains(string(patch), ac1) {
		t.Errorf("diff.patch must carry only the in-scope file:\n%s", patch)
	}
	mustValidateOutput(t, out)
}

func TestS08_AC4_testFixNeedsItsScopeFiles(t *testing.T) {
	r := newRig(t, rigOptions{harness: harness.NewFake(harness.Script{})})
	in := r.input("HOS-78", 2)
	in.Run.Mode = common.RunModeTestFix
	if _, err := r.worker.Author(context.Background(), in); err == nil {
		t.Error("test_fix without scope files was accepted")
	}
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
