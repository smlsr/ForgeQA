package applicability

import (
	"context"
	"errors"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

type tableCase struct {
	name     string
	mod      func(*Input)
	planner  Planner
	kind     common.TestKind
	want     bool
	source   Source // empty means rule
	contains string
}

func uiLayer(in *Input)      { in.Ticket.Layer = common.LayerUi }
func backendLayer(in *Input) { in.Ticket.Layer = common.LayerBackend }
func acText(text string) func(*Input) {
	return func(in *Input) { in.Ticket.AcceptanceCriteria = []common.AcceptanceCriterion{ac("AC-1", text)} }
}

func both(fs ...func(*Input)) func(*Input) {
	return func(in *Input) {
		for _, f := range fs {
			f(in)
		}
	}
}

var tableCases = []tableCase{
	{name: "unit is always considered", kind: common.TestKindUnit, want: true, contains: "always"},
	{name: "integration is always considered", kind: common.TestKindIntegration, want: true, contains: "always"},
	{name: "project never turns unit off", mod: func(in *Input) { in.Policy = Policy{common.TestKindUnit: ModeNever} },
		kind: common.TestKindUnit, want: false, source: SourceProjectDefault, contains: "never"},
	{name: "project never beats an api rule", mod: func(in *Input) {
		in.Policy = Policy{common.TestKindApi: ModeNever}
		in.Impact.APIOperations = []common.APIOperationChange{{Method: "GET", Path: "/v1/runs", Change: "added"}}
	}, kind: common.TestKindApi, want: false, source: SourceProjectDefault},

	{name: "api from impacted operations", mod: func(in *Input) {
		in.Impact.APIOperations = []common.APIOperationChange{{Method: "GET", Path: "/v1/runs", Change: "added"}}
	}, kind: common.TestKindApi, want: true, contains: "1 API operation"},
	{name: "api from an OpenAPI document in the repo", mod: func(in *Input) { in.Repo.OpenAPIPresent = true },
		kind: common.TestKindApi, want: true, contains: "OpenAPI"},
	{name: "api from project openapi config", mod: func(in *Input) { in.Config.OpenAPI = []string{"api/openapi/qa.yaml"} },
		kind: common.TestKindApi, want: true, contains: "OpenAPI"},
	{name: "api from a backend ticket with HTTP integrations", mod: both(backendLayer, func(in *Input) { in.Repo.HTTPIntegrations = true }),
		kind: common.TestKindApi, want: true, contains: "HTTP"},
	{name: "api from a backend ticket touching an http integration", mod: both(backendLayer, func(in *Input) { in.Impact.Integrations = []string{"http:billing"} }),
		kind: common.TestKindApi, want: true, contains: "http:billing"},
	{name: "api not for a ui ticket with http integrations", mod: both(uiLayer, func(in *Input) { in.Repo.HTTPIntegrations = true }),
		kind: common.TestKindApi, want: false},

	{name: "contract from a breaking operation", mod: func(in *Input) {
		in.Repo.OpenAPIPresent = true
		in.Impact.APIOperations = []common.APIOperationChange{{Method: "DELETE", Path: "/v1/runs/{id}", Change: "breaking"}}
	}, kind: common.TestKindContract, want: true, contains: "breaking"},
	{name: "contract from consumer tests", mod: func(in *Input) { in.Repo.OpenAPIPresent, in.Repo.ConsumerTests = true, true },
		kind: common.TestKindContract, want: true, contains: "consumer tests"},
	{name: "contract from a breaking apiContract", mod: func(in *Input) {
		in.Repo.OpenAPIPresent = true
		in.Ticket.TechnicalDetails = &common.TechnicalDetails{APIContract: "breaking: GET /v1/runs"}
	}, kind: common.TestKindContract, want: true},
	{name: "contract not for a non-breaking apiContract", mod: func(in *Input) {
		in.Repo.OpenAPIPresent = true
		in.Ticket.TechnicalDetails = &common.TechnicalDetails{APIContract: "non-breaking additive: GET /v1/runs"}
	}, kind: common.TestKindContract, want: false},
	{name: "contract not for an additive change", mod: func(in *Input) { in.Repo.OpenAPIPresent = true },
		kind: common.TestKindContract, want: false},
	{name: "contract needs an OpenAPI document", mod: func(in *Input) {
		in.Repo.ConsumerTests = true
		in.Impact.APIOperations = []common.APIOperationChange{{Method: "GET", Path: "/x", Change: "breaking"}}
	}, kind: common.TestKindContract, want: false, contains: "no OpenAPI"},

	{name: "ui from impacted routes", mod: func(in *Input) { in.Impact.UIRoutes = []string{"/runs", "/runs/:id"} },
		kind: common.TestKindUi, want: true, contains: "2 UI routes"},
	{name: "ui from a full_stack layer", mod: func(in *Input) { in.Ticket.Layer = common.LayerFullStack },
		kind: common.TestKindUi, want: true, contains: "full_stack"},
	{name: "ui not for a backend ticket", mod: backendLayer, kind: common.TestKindUi, want: false, contains: "backend"},
	{name: "visual needs ui and a baseline", mod: both(uiLayer, func(in *Input) { in.Repo.VisualBaseline = true }),
		kind: common.TestKindVisual, want: true, contains: "baseline"},
	{name: "visual from the ticket's own baseline", mod: both(uiLayer, func(in *Input) {
		in.Ticket.UserInterface = &common.UserInterface{VisualBaseline: "ui/screens/05.png"}
	}), kind: common.TestKindVisual, want: true},
	{name: "visual not without a baseline", mod: uiLayer, kind: common.TestKindVisual, want: false, contains: "baseline"},
	{name: "visual not without ui", mod: func(in *Input) { in.Repo.VisualBaseline = true },
		kind: common.TestKindVisual, want: false, contains: "UI tests do not apply"},
	{name: "a11y follows ui", mod: uiLayer, kind: common.TestKindA11y, want: true},
	{name: "a11y not for a backend ticket", mod: backendLayer, kind: common.TestKindA11y, want: false},

	{name: "perf from an NFR with number and unit", mod: func(in *Input) {
		in.Ticket.NFRs = []common.NFR{{ID: "NFR-1", Text: "p95 latency stays under 200 ms"}}
	}, kind: common.TestKindPerf, want: true, contains: "NFR-1"},
	{name: "perf from a throughput NFR", mod: func(in *Input) {
		in.Ticket.NFRs = []common.NFR{{ID: "NFR-1", Text: "Sustains 500 rps"}}
	}, kind: common.TestKindPerf, want: true},
	{name: "perf from a criterion about latency", mod: acText("Given load, when 50 users call, then latency is acceptable."),
		kind: common.TestKindPerf, want: true, contains: "AC-1"},
	{name: "perf not for an NFR without a number", mod: func(in *Input) {
		in.Ticket.NFRs = []common.NFR{{ID: "NFR-1", Text: "Should be fast and reliable"}}
	}, kind: common.TestKindPerf, want: false},

	{name: "security from an auth integration", mod: func(in *Input) { in.Impact.Integrations = []string{"oauth-provider"} },
		kind: common.TestKindSecurity, want: true, contains: "oauth-provider"},
	{name: "security from a payment integration", mod: func(in *Input) { in.Impact.Integrations = []string{"stripe"} },
		kind: common.TestKindSecurity, want: true},
	{name: "security from a criterion", mod: acText("Given a request, when it lacks a token, then access is denied for security."),
		kind: common.TestKindSecurity, want: true, contains: "security"},
	{name: "security always by project", mod: func(in *Input) { in.Policy = Policy{common.TestKindSecurity: ModeAlways} },
		kind: common.TestKindSecurity, want: true, source: SourceProjectDefault, contains: "always"},
	{name: "a proposed criterion does not count", mod: func(in *Input) {
		in.Ticket.AcceptanceCriteria = append(in.Ticket.AcceptanceCriteria, common.AcceptanceCriterion{
			ID: "AC-2", Kind: common.AcKindEdge, Tags: []string{"Proposed"}, Text: "Given an attacker, when injection is tried, then it fails.",
		})
	}, kind: common.TestKindSecurity, want: false},

	{name: "ai from an evals directory", mod: func(in *Input) { in.Repo.EvalsDir = true }, kind: common.TestKindAi, want: true, contains: "evals/"},
	{name: "ai from a criterion about a prompt", mod: acText("Given a prompt, when it is rendered, then variables are filled."),
		kind: common.TestKindAi, want: true, contains: "prompt"},
	{name: "ai not for a data model", mod: acText("Given the data model, when it is saved, then the row exists."),
		kind: common.TestKindAi, want: false},

	{name: "observability from a criterion about metrics", mod: acText("Given a failed call, when it ends, then a metric is incremented."),
		kind: common.TestKindObservability, want: true, contains: "metric"},
	{name: "observability from a collector service", mod: func(in *Input) { in.Repo.ServiceKind = "Collector" },
		kind: common.TestKindObservability, want: true, contains: "collector"},
	{name: "observability from log events on the ticket", mod: func(in *Input) {
		in.Ticket.Logging = &common.LoggingSpec{Events: []common.LogEvent{{Name: "run.started"}}}
	}, kind: common.TestKindObservability, want: true},
	{name: "observability from an alert on the ticket", mod: func(in *Input) {
		in.Ticket.Metrics = &common.MetricsSpec{Alerts: []string{"run-failure-rate"}}
	}, kind: common.TestKindObservability, want: true},
	{name: "observability not for log in", mod: acText("Given a user, when they log in, then the console opens."),
		kind: common.TestKindObservability, want: false},

	{name: "voice from a voice surface", mod: func(in *Input) { in.Impact.VoiceSurfaces = []string{"services/voice/router.go"} },
		kind: common.TestKindVoice, want: true, contains: "services/voice/router.go"},
	{name: "voice surface matched by glob", mod: func(in *Input) {
		in.Impact.VoiceSurfaces = []string{"services/voice/router.go"}
		in.Config.Voice = &common.VoiceConfig{Paths: []string{"services/voice/*.go"}}
	}, kind: common.TestKindVoice, want: true, contains: "services/voice/*.go"},
	{name: "voice from an area label", mod: func(in *Input) {
		in.Config.Voice = &common.VoiceConfig{AreaLabels: []string{"Telephony"}}
		in.Areas = common.AreaTags{Applied: []common.AreaTag{{Area: "telephony", Confidence: 0.9, Source: common.DecisionSourceRule}}}
	}, kind: common.TestKindVoice, want: true, contains: "telephony"},
	{name: "a proposed area label does not turn voice on", mod: func(in *Input) {
		in.Config.Voice = &common.VoiceConfig{AreaLabels: []string{"telephony"}}
		in.Areas = common.AreaTags{Proposed: []common.AreaTag{{Area: "telephony", Confidence: 0.4, Source: common.DecisionSourceModel}}}
	}, kind: common.TestKindVoice, want: false},
	{name: "voice from an area flag", mod: func(in *Input) { in.Repo.AreaVoice = true }, kind: common.TestKindVoice, want: true, contains: "flagged voice"},
	{name: "voice request without a planner stays off", mod: acText("Given a deploy, when we validate with a real call, then it connects."),
		kind: common.TestKindVoice, want: false, contains: "no planner"},
	{name: "voice request the planner declines", planner: always(false), mod: acText("Given a deploy, when we validate with a real call, then it connects."),
		kind: common.TestKindVoice, want: false, source: SourceModel, contains: "did not confirm"},
	{name: "voice request the planner confirms", planner: always(true), mod: acText("Given a deploy, when we validate with a real call, then it connects."),
		kind: common.TestKindVoice, want: true, source: SourceModel, contains: "real call"},
	{name: "a planner error leaves voice off", mod: acText("Given a deploy, when we validate with a real call, then it connects."),
		planner: PlannerFunc(func(context.Context, Question) (Verdict, error) { return Verdict{}, errors.New("down") }),
		kind:    common.TestKindVoice, want: false, contains: "unavailable"},
	{name: "a negated request never reaches the planner", planner: PlannerFunc(func(context.Context, Question) (Verdict, error) {
		panic("planner asked about a negated request")
	}), mod: acText("Given a deploy, when it ships, then no real call is needed."),
		kind: common.TestKindVoice, want: false, contains: "no voice surfaces, no voice area, not requested"},
	{name: "the word voice alone is not a request", planner: always(true), mod: acText("Given the voice of the brand, when text is written, then it is friendly."),
		kind: common.TestKindVoice, want: false, contains: "no voice surfaces"},
	{name: "project never beats a voice surface", mod: func(in *Input) {
		in.Impact.VoiceSurfaces = []string{"services/voice/router.go"}
		in.Policy = Policy{common.TestKindVoice: ModeNever}
	}, kind: common.TestKindVoice, want: false, source: SourceProjectDefault},
	{name: "project never beats the planner", planner: always(true), mod: both(acText("Given a deploy, when we validate with a real call, then it connects."),
		func(in *Input) { in.Policy = Policy{common.TestKindVoice: ModeNever} }),
		kind: common.TestKindVoice, want: false, source: SourceProjectDefault},
	{name: "human enables voice over project never", mod: func(in *Input) {
		in.Policy = Policy{common.TestKindVoice: ModeNever}
		in.Overrides = []Override{{Kind: common.TestKindVoice, Applicable: true, Actor: "user:ana"}}
	}, kind: common.TestKindVoice, want: true, source: SourceHuman, contains: "project default: never"},
	{name: "human disables voice over a surface", mod: func(in *Input) {
		in.Impact.VoiceSurfaces = []string{"services/voice/router.go"}
		in.Overrides = []Override{{Kind: common.TestKindVoice, Applicable: false, Actor: "user:ana"}}
	}, kind: common.TestKindVoice, want: false, source: SourceHuman, contains: "disabled by user:ana"},

	{name: "data from schema entities", mod: func(in *Input) { in.Impact.SchemaEntities = []string{"qa_runs", "qa_stage_results"} },
		kind: common.TestKindData, want: true, contains: "qa_runs"},
	{name: "data from a data migration", mod: func(in *Input) {
		in.Ticket.TechnicalDetails = &common.TechnicalDetails{DataMigration: "db/migrations/005_x.sql adds a column"}
	}, kind: common.TestKindData, want: true, contains: "migration"},
	{name: "data not for migration none", mod: func(in *Input) {
		in.Ticket.TechnicalDetails = &common.TechnicalDetails{DataMigration: "None"}
	}, kind: common.TestKindData, want: false},

	{name: "cli from a changed main package with flags", mod: func(in *Input) {
		in.Repo.CLIPackages = []string{"cmd/forge-qa"}
		in.Impact.Files = []string{"cmd/forge-qa/main.go"}
	}, kind: common.TestKindCli, want: true, contains: "cmd/forge-qa"},
	{name: "cli not for a package without flags", mod: func(in *Input) {
		in.Repo.CLIPackages = []string{"cmd/forge-qa"}
		in.Impact.Files = []string{"cmd/qa-api/main.go"}
	}, kind: common.TestKindCli, want: false},

	{name: "custom from verifier manifests", mod: func(in *Input) { in.Repo.VerifierManifests = true }, kind: common.TestKindCustom, want: true},
	{name: "custom off by default", kind: common.TestKindCustom, want: false},
	{name: "manual from manual steps", mod: func(in *Input) { in.Repo.ManualSteps = true }, kind: common.TestKindManual, want: true},
	{name: "manual off by default", kind: common.TestKindManual, want: false},
}

func TestApplicability_AC5_tableSuite(t *testing.T) {
	if len(tableCases) < 25 {
		t.Fatalf("table has %d fixtures, want at least 25", len(tableCases))
	}
	covered := map[common.TestKind]bool{}
	for _, tc := range tableCases {
		covered[tc.kind] = true
		t.Run(tc.name, func(t *testing.T) {
			in := blank()
			if tc.mod != nil {
				tc.mod(&in)
			}
			var opts []Option
			if tc.planner != nil {
				opts = append(opts, WithPlanner(tc.planner))
			}
			d := mustFind(t, evaluate(t, New(opts...), in), tc.kind)
			if d.Applicable != tc.want {
				t.Errorf("applicable = %v, want %v (reason %q)", d.Applicable, tc.want, d.Reason)
			}
			wantSource := tc.source
			if wantSource == "" {
				wantSource = SourceRule
			}
			if d.Source != wantSource {
				t.Errorf("source = %q, want %q", d.Source, wantSource)
			}
			if d.Reason == "" || !strings.Contains(strings.ToLower(d.Reason), strings.ToLower(tc.contains)) {
				t.Errorf("reason %q does not contain %q", d.Reason, tc.contains)
			}
		})
	}
	for _, k := range common.TestKind("").Values() {
		if !covered[k] {
			t.Errorf("the table has no fixture for %s", k)
		}
	}
}
