package common

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// enumType is satisfied by every enum declared in enums.go.
type enumType[T any] interface {
	~string
	Valid() bool
	Values() []T
}

type enumCase struct {
	name string
	want []string
	run  func(t *testing.T, want []string)
}

func enumOf[T enumType[T]](name string, want []string, parse func(string) (T, error)) enumCase {
	return enumCase{name: name, want: want, run: func(t *testing.T, want []string) {
		t.Helper()
		var zero T

		got := make([]string, 0, len(want))
		for _, v := range zero.Values() {
			got = append(got, string(v))
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("Values()\n got: %v\nwant: %v", got, want)
		}

		for _, w := range want {
			v, err := parse(w)
			if err != nil || string(v) != w || !v.Valid() {
				t.Fatalf("Parse(%q) = %q, %v; Valid=%v", w, v, err, v.Valid())
			}
			var dec T
			if err := json.Unmarshal([]byte(`"`+w+`"`), &dec); err != nil || string(dec) != w {
				t.Fatalf("Unmarshal(%q) = %q, %v", w, dec, err)
			}
			out, err := json.Marshal(dec)
			if err != nil || string(out) != `"`+w+`"` {
				t.Fatalf("Marshal(%q) = %s, %v", w, out, err)
			}
		}

		for _, bad := range []string{"", "bogus", strings.ToUpper(want[0]) + "x", " " + want[0]} {
			if T(bad).Valid() {
				t.Fatalf("Valid() accepted %q", bad)
			}
			if _, err := parse(bad); err == nil {
				t.Fatalf("Parse(%q) accepted an undeclared value", bad)
			}
		}
		if len(want) > 1 && strings.ToLower(want[0]) != want[0] {
			if T(strings.ToLower(want[0])).Valid() {
				t.Fatalf("Valid() is case-insensitive for %q", want[0])
			}
		}

		var dec T
		err := json.Unmarshal([]byte(`"bogus"`), &dec)
		if err == nil {
			t.Fatal("Unmarshal accepted an undeclared value")
		}
		typeName := reflect.TypeFor[T]().String()
		if !strings.Contains(err.Error(), typeName) || !strings.Contains(err.Error(), `"bogus"`) {
			t.Fatalf("error should name the type %s and the value: %v", typeName, err)
		}
		if err := json.Unmarshal([]byte(`42`), &dec); err == nil {
			t.Fatal("Unmarshal accepted a number")
		}
	}}
}

func enumCases() []enumCase {
	return []enumCase{
		enumOf("Role", []string{"platform_admin", "tenant_admin", "project_admin", "qa", "approver", "viewer"}, ParseRole),
		enumOf("StageID", []string{"S00", "S01", "S02", "S03", "S03b", "S04", "S05", "S06", "S07", "S08", "S09", "S10", "S11"}, ParseStageID),
		enumOf("StageStatus", []string{"ok", "fail", "skipped", "kicked_back", "awaiting"}, ParseStageStatus),
		enumOf("RunMode", []string{"fresh", "retest", "test_fix", "replan", "steps_rework", "regression", "manual_only"}, ParseRunMode),
		enumOf("RunStatus", []string{"queued", "running", "awaiting", "pass", "fail", "risk", "kicked_back", "cancelled", "failed"}, ParseRunStatus),
		enumOf("Phase", []string{"A", "B", "C"}, ParsePhase),
		enumOf("Overall", []string{"pass", "fail", "risk", "kicked_back", "running"}, ParseOverall),
		enumOf("Classification", []string{"product", "environment", "flaky", "infra", "test_defect"}, ParseClassification),
		enumOf("AcStatus", []string{"pass", "fail", "risk", "untested", "blocked", "na"}, ParseAcStatus),
		enumOf("QueueState", []string{"pending", "in_review", "accepted", "rejected", "test_fix"}, ParseQueueState),
		enumOf("WorkState", []string{"queued", "running", "awaiting_clarification", "awaiting_plan_approval", "awaiting_steps_accept", "done", "kicked-back", "waiting-author", "failed"}, ParseWorkState),
		enumOf("SkillDecision", []string{"reuse", "amend", "new", "skip"}, ParseSkillDecision),
		enumOf("TestKind", []string{"unit", "integration", "api", "contract", "ui", "visual", "a11y", "perf", "security", "ai", "observability", "voice", "data", "cli", "custom", "manual"}, ParseTestKind),
		enumOf("Maturity", []string{"proposed", "experimental", "approved", "deprecated"}, ParseMaturity),
		enumOf("ApprovalKind", []string{"plan", "steps", "risk", "costly_skill", "strategy_proposal", "memory", "route_request"}, ParseApprovalKind),
		enumOf("ApprovalState", []string{"pending", "approved", "rejected", "expired"}, ParseApprovalState),
		enumOf("TicketSource", []string{"jira", "pasted", "api", "file", "pr"}, ParseTicketSource),
		enumOf("Trigger", []string{"manual", "webhook", "poll", "schedule"}, ParseTrigger),
		enumOf("Caller", []string{"forge", "cli", "server", "ci"}, ParseCaller),
		enumOf("SandboxKind", []string{"docker", "k8s-job", "forge", "host"}, ParseSandboxKind),
		enumOf("ScmKind", []string{"bitbucket", "bitbucket_dc", "github", "gitlab", "local_fs"}, ParseScmKind),
		enumOf("TrackerKind", []string{"jira_cloud", "jira_dc", "none"}, ParseTrackerKind),
		enumOf("ConnectorKind", []string{"jira_cloud", "jira_dc", "jira_rovo_mcp", "bitbucket", "bitbucket_dc", "github", "gitlab", "local_fs", "object_store", "model_router", "otel", "slack", "teams"}, ParseConnectorKind),
		enumOf("AcKind", []string{"happy", "negative", "edge", "flag_on", "flag_off", "nfr"}, ParseAcKind),
		enumOf("Layer", []string{"ui", "backend", "full_stack"}, ParseLayer),
		enumOf("StepKind", []string{"manual", "automated", "either"}, ParseStepKind),
		enumOf("StepSetStatus", []string{"in_review", "accepted", "superseded", "rejected"}, ParseStepSetStatus),
		enumOf("StepSource", []string{"ai", "ai_rework", "human"}, ParseStepSource),
		enumOf("ClarificationStatus", []string{"open", "answered", "assumed", "expired"}, ParseClarificationStatus),
		enumOf("DecisionSource", []string{"rule", "model", "human"}, ParseDecisionSource),
		enumOf("CasePriority", []string{"P0", "P1", "P2", "P3"}, ParseCasePriority),
		enumOf("TestStatus", []string{"pass", "fail", "skipped", "error"}, ParseTestStatus),
		enumOf("CostClass", []string{"low", "medium", "high"}, ParseCostClass),
		enumOf("Runner", []string{"gotest", "vitest", "jest", "pytest", "junit", "playwright", "schemathesis", "spectral", "oasdiff", "pact", "k6", "zap", "axe", "lostpixel", "promptfoo", "twoway", "cli", "http", "custom"}, ParseRunner),
		enumOf("StrategyStatus", []string{"draft", "active", "retired"}, ParseStrategyStatus),
		enumOf("AssetOrigin", []string{"run", "import", "human"}, ParseAssetOrigin),
		enumOf("AssetApproval", []string{"candidate", "approved", "retired"}, ParseAssetApproval),
		enumOf("AssetKind", []string{"test", "template", "wav", "k6", "dataset", "verifier", "scenario"}, ParseAssetKind),
		enumOf("MemorySection", []string{"purpose", "services", "build_run", "test_commands", "environments", "seed", "data_and_fixtures", "observe", "areas", "conventions", "known_flakes", "glossary", "decisions", "qa_answers", "voice", "strategies", "do_not"}, ParseMemorySection),
		enumOf("MemoryStatus", []string{"active", "proposed", "stale", "retired"}, ParseMemoryStatus),
		enumOf("MemorySourceKind", []string{"human", "scout", "clarification", "run_learning", "import", "onboarding"}, ParseMemorySourceKind),
		enumOf("SyncMode", []string{"store_only", "repo_file", "both"}, ParseSyncMode),
		enumOf("ClarificationMode", []string{"ask", "assume_and_flag"}, ParseClarificationMode),
		enumOf("AuthoringTarget", []string{"inline", "jira_subtasks"}, ParseAuthoringTarget),
		enumOf("StepsTarget", []string{"description_section", "attachment", "comment", "xray", "zephyr"}, ParseStepsTarget),
		enumOf("APIBreakingPolicy", []string{"block", "risk"}, ParseAPIBreakingPolicy),
		enumOf("GateSeverity", []string{"fail", "risk"}, ParseGateSeverity),
		enumOf("ReleaseAudience", []string{"customer", "internal", "both"}, ParseReleaseAudience),
		enumOf("ReleaseVisibility", []string{"announce", "silent"}, ParseReleaseVisibility),
		enumOf("IssueType", []string{"Story", "Bug", "Task", "Spike"}, ParseIssueType),
		enumOf("Priority", []string{"Highest", "High", "Medium", "Low", "Lowest"}, ParsePriority),
	}
}

// One subtest per enum: exact Values(), Valid() rejecting unknowns, Parse, and strict JSON decode.
func TestEnums_AC2_valuesValidParseUnmarshal(t *testing.T) {
	for _, c := range enumCases() {
		t.Run(c.name, func(t *testing.T) { c.run(t, c.want) })
	}
}

func TestEnums_AC2_everyDeclaredEnumIsCovered(t *testing.T) {
	covered := map[string]bool{}
	for _, c := range enumCases() {
		covered[c.name] = true
	}
	for _, s := range Schemas() {
		collectEnumNames(s.Type, map[reflect.Type]bool{}, func(name string) {
			if !covered[name] {
				t.Errorf("enum %s is used in schema %s but has no AC-2 test case", name, s.File)
			}
		})
	}
}

func collectEnumNames(t reflect.Type, seen map[reflect.Type]bool, found func(string)) {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Map {
		t = t.Elem()
	}
	if seen[t] {
		return
	}
	seen[t] = true
	if _, ok := t.MethodByName("Values"); ok {
		found(t.Name())
		return
	}
	if t.Kind() != reflect.Struct {
		return
	}
	for i := 0; i < t.NumField(); i++ {
		collectEnumNames(t.Field(i).Type, seen, found)
	}
}

func TestEnums_AC2_unmarshalErrorNamesTheStructField(t *testing.T) {
	cases := []struct {
		name, doc, dst, field string
	}{
		{"run status", `{"id":"r1","status":"bogus"}`, "Run", "status"},
		{"nested stage result", `{"stage":"S99"}`, "StageResult", "stage"},
		{"ticket ac kind", `{"summary":"s","acceptanceCriteria":[{"id":"AC-1","kind":"sometimes","text":"t"}]}`, "Ticket", "acceptanceCriteria"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var err error
			switch c.dst {
			case "Run":
				var v Run
				err = json.Unmarshal([]byte(c.doc), &v)
			case "StageResult":
				var v StageResult
				err = json.Unmarshal([]byte(c.doc), &v)
			case "Ticket":
				var v Ticket
				err = json.Unmarshal([]byte(c.doc), &v)
			}
			if err == nil {
				t.Fatal("expected an error")
			}
			var ute *json.UnmarshalTypeError
			if !asUnmarshalTypeError(err, &ute) {
				t.Fatalf("want *json.UnmarshalTypeError, got %T: %v", err, err)
			}
			if !strings.Contains(ute.Field, c.field) || ute.Struct != c.dst {
				t.Fatalf("error names struct %q field %q, want %s / %s: %v", ute.Struct, ute.Field, c.dst, c.field, err)
			}
			if !strings.Contains(err.Error(), c.field) {
				t.Fatalf("message does not name the field %q: %v", c.field, err)
			}
		})
	}
}

func asUnmarshalTypeError(err error, target **json.UnmarshalTypeError) bool {
	ute, ok := err.(*json.UnmarshalTypeError)
	if ok {
		*target = ute
	}
	return ok
}

func TestEnums_AC2_valuesReturnsACopy(t *testing.T) {
	vals := StageID("").Values()
	vals[0] = "mutated"
	if StageID("").Values()[0] != StageS00 {
		t.Fatal("Values() exposes the package slice")
	}
}
