package learn

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/sandbox"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verifiers"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

// useVerifier reports that run used the verifier folder, as the W-031 runner does.
func useVerifier(t *testing.T, r *rig, runID, dir string) {
	t.Helper()
	m, err := verifiers.Load(filepath.Join("testdata", "runs", dir))
	if err != nil {
		t.Fatalf("verifiers.Load(%s) = %v", dir, err)
	}
	r.VerifierUsed(context.Background(), verifiers.Usage{
		Manifest: m, Run: sandbox.RunInfo{ProjectID: projectID, RunID: runID}, Outcome: verifiers.OutcomePass,
	})
}

func readZip(t *testing.T, r *rig, key string) map[string]string {
	t.Helper()
	rc, info, err := r.objects.Get(context.Background(), key)
	if err != nil {
		t.Fatalf("object %s: %v", key, err)
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	if info.ContentType != "application/zip" {
		t.Errorf("content type = %q, want application/zip", info.ContentType)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	files := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		files[f.Name] = string(b)
	}
	return files
}

func TestLearn_AC1_repeatedVerifierDraftsSkillZip(t *testing.T) {
	r := newRig(t, nil)
	ctx := context.Background()
	useVerifier(t, r, "run-1", "run-1/sip-header-diff")
	useVerifier(t, r, "run-2", "run-2/sip-header-diff")
	useVerifier(t, r, "run-3", "run-3/sip-header-diff")
	useVerifier(t, r, "run-4", "run-4/csv-row-count")

	created, err := r.Nightly(ctx, projectID)
	if err != nil {
		t.Fatalf("Nightly = %v", err)
	}
	props := proposalsOf(t, r, KindRepeatedVerifier)
	if len(props) != 1 || len(created) != 1 {
		t.Fatalf("proposals = %d (created %d), want exactly one repeated_verifier", len(props), len(created))
	}
	p := props[0]
	if p.Status != StatusProposed || len(p.Evidence) != 3 {
		t.Fatalf("proposal = status %s, %d evidence; want proposed with 3", p.Status, len(p.Evidence))
	}
	runs := []string{}
	for _, ev := range p.Evidence {
		runs = append(runs, ev.RunID)
		if ev.Excerpt == "" {
			t.Errorf("evidence %+v has no excerpt", ev)
		}
	}
	if slices.Compare(runs, []string{"run-1", "run-2", "run-3"}) != 0 {
		t.Errorf("evidence runs = %v, want run-1..run-3 (the csv verifier is not similar)", runs)
	}
	if p.Draft.SkillFolderZipKey == "" || p.Draft.SkillKey != "sip-header-diff" {
		t.Fatalf("draft = %+v, want a zip key for skill sip-header-diff", p.Draft)
	}

	files := readZip(t, r, p.Draft.SkillFolderZipKey)
	for _, want := range []string{"skill.yaml", "SKILL.md", "templates/", "selftest/", "templates/check.py.tmpl", "selftest/selftest.yaml"} {
		if _, ok := files[want]; !ok {
			t.Errorf("zip lacks %s; has %v", want, sortedKeys(files))
		}
	}

	var doc any
	if err := yaml.Unmarshal([]byte(files["skill.yaml"]), &doc); err != nil {
		t.Fatalf("skill.yaml is not yaml: %v", err)
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := jsonschema.Validate("schemas/skill.json", raw); err != nil {
		t.Fatalf("skill.yaml does not validate against schemas/skill.json: %v", err)
	}
	var sk common.SkillManifest
	if err := json.Unmarshal(raw, &sk); err != nil {
		t.Fatal(err)
	}
	if sk.Key != "sip-header-diff" || sk.Maturity != common.MaturityProposed || sk.Execution.Command != "python3 check.py" {
		t.Errorf("skill = key %s maturity %s command %q", sk.Key, sk.Maturity, sk.Execution.Command)
	}
	if sk.SelfTest == nil || sk.SelfTest.Fixture != "fixtures/qa/sip-gateway" {
		t.Errorf("skill selfTest = %+v, want the fixture that used the verifier", sk.SelfTest)
	}
	if !strings.Contains(files["selftest/selftest.yaml"], "fixtures/qa/sip-gateway") {
		t.Errorf("selftest does not reference the fixture:\n%s", files["selftest/selftest.yaml"])
	}
	if !strings.Contains(files["templates/check.py.tmpl"], "VERIFIER_INPUT_EXPECTED") {
		t.Errorf("template does not carry the verifier code:\n%s", files["templates/check.py.tmpl"])
	}
	if !strings.HasPrefix(files["SKILL.md"], "# Skill") {
		t.Errorf("SKILL.md = %q, want the qa-planner text", files["SKILL.md"])
	}

	reqs := r.models.planner()
	if len(reqs) != 1 || reqs[0].Logical != PlannerModel {
		t.Fatalf("model calls = %+v, want one qa-planner call", reqs)
	}
	if prompt := reqs[0].Messages[0].Content; !strings.Contains(prompt, "Diffs the SIP INVITE headers") || !strings.Contains(prompt, "python3 check.py") {
		t.Errorf("SKILL.md prompt lacks the verifier README and usage:\n%s", prompt)
	}

	events := r.bus.EventsOfType(bus.TypeStrategyProposed)
	if len(events) != 1 || events[0].Data["proposalId"] != p.ID || events[0].Data["kind"] != string(KindRepeatedVerifier) {
		t.Errorf("strategy.proposed events = %+v", events)
	}
	if msgs := r.notifier.Messages(); len(msgs) != 1 || msgs[0].Event != EventStrategyProposed || msgs[0].ProjectID != projectID {
		t.Errorf("notifier messages = %+v", msgs)
	}
}

func TestLearn_AC1_repeatedVerifierIsDedupedAndGrows(t *testing.T) {
	r := newRig(t, nil)
	ctx := context.Background()
	for i, dir := range []string{"run-1/sip-header-diff", "run-2/sip-header-diff", "run-3/sip-header-diff"} {
		useVerifier(t, r, []string{"run-1", "run-2", "run-3"}[i], dir)
	}
	if _, err := r.Nightly(ctx, projectID); err != nil {
		t.Fatal(err)
	}
	created, err := r.Nightly(ctx, projectID)
	if err != nil || len(created) != 0 {
		t.Fatalf("second Nightly = %v, %v; want nothing new", created, err)
	}
	if n := len(r.models.planner()); n != 1 {
		t.Errorf("qa-planner called %d times, want 1 (a deduped cluster is not drafted again)", n)
	}
	useVerifier(t, r, "run-5", "run-1/sip-header-diff")
	if _, err := r.Nightly(ctx, projectID); err != nil {
		t.Fatal(err)
	}
	props := proposalsOf(t, r, KindRepeatedVerifier)
	if len(props) != 1 || len(props[0].Evidence) != 4 {
		t.Fatalf("proposals = %d with %d evidence, want one with 4", len(props), len(props[0].Evidence))
	}
	if n := len(r.bus.EventsOfType(bus.TypeStrategyProposed)); n != 1 {
		t.Errorf("strategy.proposed published %d times, want 1", n)
	}
}

func TestLearn_AC1_twoVerifiersFromOneRunAreNotThree(t *testing.T) {
	r := newRig(t, nil)
	useVerifier(t, r, "run-1", "run-1/sip-header-diff")
	useVerifier(t, r, "run-1", "run-1/sip-header-diff")
	useVerifier(t, r, "run-2", "run-2/sip-header-diff")
	created, err := r.Nightly(context.Background(), projectID)
	if err != nil || len(created) != 0 {
		t.Fatalf("Nightly = %v, %v; want no proposal from two runs", created, err)
	}
}

func TestLearn_AC1_modelFailureLeavesNoProposal(t *testing.T) {
	r := newRig(t, nil)
	r.models.failText = context.DeadlineExceeded
	for i, dir := range []string{"run-1/sip-header-diff", "run-2/sip-header-diff", "run-3/sip-header-diff"} {
		useVerifier(t, r, []string{"run-1", "run-2", "run-3"}[i], dir)
	}
	_, err := r.Nightly(context.Background(), projectID)
	if err == nil || !strings.Contains(err.Error(), "SKILL.md") {
		t.Fatalf("Nightly = %v, want an error naming SKILL.md", err)
	}
	if n := len(proposalsOf(t, r, KindRepeatedVerifier)); n != 0 {
		t.Errorf("%d proposals stored after a failed draft", n)
	}
	r.models.failText = nil
	if created, err := r.Nightly(context.Background(), projectID); err != nil || len(created) != 1 {
		t.Fatalf("retry Nightly = %v, %v; want the proposal now", created, err)
	}
}

func TestLearn_AC1_zipIsDeterministic(t *testing.T) {
	cluster := []VerifierSighting{{
		RunID: "run-1", Fixture: "fixtures/qa/x", Manifest: common.VerifierManifest{Name: "a-check", Command: "bash a.sh"},
		Files: map[string]string{"a.sh": "echo hi\n", "README.md": "# a\n"},
	}}
	first, err := buildZip([]string{"templates/"}, map[string][]byte{"b": []byte("1"), "a": []byte("2")})
	if err != nil {
		t.Fatal(err)
	}
	second, _ := buildZip([]string{"templates/"}, map[string][]byte{"a": []byte("2"), "b": []byte("1")})
	if !bytes.Equal(first, second) {
		t.Error("the same files produced different zips")
	}
	if got := skillManifestFor("a-check", cluster); got.SelfTest == nil || got.Execution.Runner != common.RunnerCustom {
		t.Errorf("manifest = %+v", got)
	}
}
