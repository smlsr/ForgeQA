package skills

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

func selfTestSkill(t *testing.T, expect string) (*Runtime, common.SkillManifest, *fakes.Sandbox) {
	t.Helper()
	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, "fixtures", "qa", "svc", "main.go"), "package main")
	writeFile(t, filepath.Join(repo, "fixtures", "qa", "svc", "sub", "x_test.go"), "package main")
	writeFile(t, filepath.Join(repo, "fixtures", "qa", "svc", ".git", "HEAD"), "x")
	writeFile(t, filepath.Join(repo, "fixtures", "qa", "svc", "node_modules", "m.js"), "x")
	extra := "selfTest:\n  fixture: fixtures/qa/svc\n  command: make selftest\n  expect: " + expect + "\n"
	reg, _, _ := loaded(t, skillSpec{key: "self-test", extra: extra})
	sb := fakes.NewSandbox()
	return NewRuntime(reg, RuntimeOptions{Sandbox: sb, RepoRoot: repo, SandboxEnv: map[string]string{"GOFLAGS": "-mod=mod"}}), manifest(t, reg, "self-test"), sb
}

func TestSkills_AC6_selfTestCopiesTheFixtureRunsTheCommandAndReportsPass(t *testing.T) {
	rt, m, sb := selfTestSkill(t, "pass")
	res, err := rt.SelfTest(context.Background(), m)
	if err != nil {
		t.Fatalf("SelfTest: %v", err)
	}
	if res.SkillKey != "self-test" || res.Status != common.TestStatusPass || len(res.Tests) != 1 || res.Tests[0].Name != "selftest self-test" {
		t.Errorf("result = %+v", res)
	}
	var written []string
	for _, c := range sb.CallsTo("WriteFile") {
		written = append(written, c.Args[0])
	}
	if strings.Join(written, ",") != "fixtures/qa/svc/main.go,fixtures/qa/svc/sub/x_test.go" {
		t.Errorf("copied files = %v: .git and node_modules must be skipped", written)
	}
	if lines := execLines(sb); len(lines) != 1 || lines[0] != "sh -c make selftest" {
		t.Errorf("commands = %v", lines)
	}
	if n := len(sb.CallsTo("Close")); n != 1 {
		t.Errorf("Close calls = %d", n)
	}
	if starts := sb.CallsTo("Start"); len(starts) != 1 || starts[0].Args[0] != "ghcr.io/forge-qa/skill-go:1" {
		t.Errorf("Start = %+v", starts)
	}
}

func TestSkills_AC6_selfTestFailsWhenTheOutcomeIsNotTheExpectedOne(t *testing.T) {
	rt, m, sb := selfTestSkill(t, "pass")
	sb.OnExec("sh -c", common.ExecOutput{ExitCode: 2, Stderr: "FAIL"})
	rep, err := rt.SelfTestReport(context.Background(), m)
	if err != nil || rep.Suite.Status != common.TestStatusFail || rep.ExitCode != 2 || rep.Stderr != "FAIL" {
		t.Fatalf("report = %+v, %v", rep, err)
	}

	rt, m, sb = selfTestSkill(t, "fail")
	sb.OnExec("sh -c", common.ExecOutput{ExitCode: 1})
	if res, err := rt.SelfTest(context.Background(), m); err != nil || res.Status != common.TestStatusPass {
		t.Errorf("expect fail and exit 1 must pass: %+v, %v", res, err)
	}
	rt, m, _ = selfTestSkill(t, "fail")
	if res, _ := rt.SelfTest(context.Background(), m); res.Status != common.TestStatusFail {
		t.Errorf("expect fail but exit 0 must fail: %+v", res)
	}
}

func TestSkills_AC6_selfTestErrorsAreReportedNotHidden(t *testing.T) {
	rt, m, sb := selfTestSkill(t, "pass")
	sb.FailWith("Exec", ports.ErrClosed)
	res, err := rt.SelfTest(context.Background(), m)
	if !errors.Is(err, ports.ErrClosed) || res.Status != common.TestStatusError {
		t.Errorf("result = %+v, error = %v", res, err)
	}

	reg, _, _ := loaded(t, skillSpec{key: "no-self"}, skillSpec{key: "bad-fix", extra: "selfTest:\n  fixture: ../outside\n  command: x\n  expect: pass\n"},
		skillSpec{key: "gone-fix", extra: "selfTest:\n  fixture: fixtures/gone\n  command: x\n  expect: pass\n"})
	rt = NewRuntime(reg, RuntimeOptions{Sandbox: fakes.NewSandbox(), RepoRoot: t.TempDir()})
	for key, want := range map[string]error{"no-self": ports.ErrInvalid, "bad-fix": ports.ErrInvalid, "gone-fix": ports.ErrInvalid} {
		if _, err := rt.SelfTest(context.Background(), manifest(t, reg, key)); !errors.Is(err, want) {
			t.Errorf("%s: error = %v, want %v", key, err, want)
		}
	}
	if _, err := rt.SelfTest(context.Background(), common.SkillManifest{Key: "ghost"}); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown skill: %v", err)
	}
}

func TestSkills_AC6_selfTestRefusesATamperedSkill(t *testing.T) {
	rt, m, sb := selfTestSkill(t, "pass")
	sk, _ := rt.reg.Get("self-test")
	writeFile(t, filepath.Join(sk.Dir, "SKILL.md"), "changed")
	if _, err := rt.SelfTest(context.Background(), m); !errors.Is(err, ErrDigestMismatch) || sb.Sessions() != 0 {
		t.Errorf("error = %v, sessions = %d", err, sb.Sessions())
	}
}

func TestSkills_AC6_portAdaptsRegistryAndRuntime(t *testing.T) {
	ctx := scopeCtx(projectA, common.TestKindUnit)
	reg, _, _ := loaded(t, skillSpec{key: "port-test"})
	enable(t, reg, projectA, "port-test")
	sb := fakes.NewSandbox().WithBaseFiles(map[string]string{"junit.xml": junitPass})
	var port ports.Skills = NewPort(reg, NewRuntime(reg, RuntimeOptions{Sandbox: sb}))
	list, err := port.ForProject(ctx, projectA)
	if err != nil || keyList(list) != "port-test" {
		t.Fatalf("ForProject = %v, %v", list, err)
	}
	if ok, _ := port.Enabled(ctx, projectA, "port-test"); !ok {
		t.Error("Enabled = false")
	}
	if ok, _ := port.Enabled(ctx, projectA, "other"); ok {
		t.Error("Enabled(other) = true")
	}
	c := common.TestCase{ID: "case-9", ACIDs: []string{"AC-9"}, Kind: common.TestKindUnit}
	ticket, err := port.Author(ctx, list[0], c)
	if err != nil {
		t.Fatalf("Author: %v", err)
	}
	if ticket.RunID != "run-1" || ticket.TicketRef != "HOS-1" || strings.Join(ticket.Tests, ",") != "case-9" || strings.Join(ticket.SkillKeys, ",") != "port-test" ||
		len(ticket.Outputs) != 1 || ticket.Outputs[0] != "**/*_scratch_test.go" || ticket.Inputs[0] != FileSkillMD || len(ticket.ACs) != 3 || !strings.Contains(ticket.ACs[0], "case-9") {
		t.Errorf("ticket = %+v", ticket)
	}
	res, err := port.Execute(ctx, nil, list[0], nil)
	if err != nil || res.Status != common.TestStatusPass {
		t.Errorf("Execute = %+v, %v", res, err)
	}
	if _, err := port.SelfTest(ctx, list[0]); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("SelfTest of a skill without selfTest: %v", err)
	}
}
