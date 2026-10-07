package applicability

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

func ctx() context.Context { return context.Background() }

func ac(id, text string) common.AcceptanceCriterion {
	return common.AcceptanceCriterion{ID: id, Kind: common.AcKindHappy, Text: text}
}

// blank is a ticket and impact set that trip no rule except unit and integration.
func blank() Input {
	return Input{
		Run: common.Run{ID: "run-1", ProjectID: "proj-1", TicketRef: "HOS-1", Pass: 1},
		Ticket: common.Ticket{
			Summary:   "Parse a value",
			IssueType: common.IssueTypeStory,
			Why:       "A value is parsed.",
			What:      "Parse a value.",
			AcceptanceCriteria: []common.AcceptanceCriterion{
				ac("AC-1", "Given a value, when parsed, then it is returned."),
			},
		},
		Impact: common.ImpactSet{Files: []string{"pkg/util/parse/parse.go"}},
	}
}

// loggerFixture is the hos-77 logger-service ticket (acceptance query Q8).
func loggerFixture() Input {
	return Input{
		Run: common.Run{ID: "run-77", ProjectID: "proj-1", TicketRef: "HOS-77", Pass: 1},
		Ticket: common.Ticket{
			Key:       "HOS-77",
			Summary:   "Logger service writes redacted JSON lines",
			IssueType: common.IssueTypeStory,
			Layer:     common.LayerBackend,
			Why:       "Operators read the service log during an incident and must never see a secret in it.",
			What:      "The logger service writes one JSON line per event and redacts bearer tokens before writing.",
			AcceptanceCriteria: []common.AcceptanceCriterion{
				ac("AC-1", "Given a log line carrying a bearer token, when it is written, then the token is replaced by a redaction marker."),
				ac("AC-2", "Given a burst of 1000 events, when they are flushed, then the lines appear in order."),
			},
		},
		Impact: common.ImpactSet{
			Files:    []string{"pkg/util/log/log.go", "pkg/util/log/writer.go"},
			Symbols:  []string{"log.Write"},
			Services: []string{"logger-service"},
		},
		Repo: RepoFacts{ServiceKind: "logger"},
	}
}

// voiceFixture is the hos-42 voice ticket: its impact set names a voice surface
// that voice.paths covers.
func voiceFixture() Input {
	return Input{
		Run: common.Run{ID: "run-42", ProjectID: "proj-1", TicketRef: "HOS-42", Pass: 1},
		Ticket: common.Ticket{
			Key:       "HOS-42",
			Summary:   "Voice router transfers a caller to the Spanish queue",
			IssueType: common.IssueTypeStory,
			Layer:     common.LayerBackend,
			Why:       "Spanish callers wait too long in the English queue.",
			What:      "The router detects the caller language and transfers the call.",
			AcceptanceCriteria: []common.AcceptanceCriterion{
				ac("AC-1", "Given a Spanish caller, when the router answers, then the caller is transferred to the Spanish queue."),
			},
		},
		Impact: common.ImpactSet{
			Files:         []string{"services/voice/router.go"},
			VoiceSurfaces: []string{"services/voice/router.go"},
		},
		Config: common.ProjectConfig{Voice: &common.VoiceConfig{Paths: []string{"services/voice/"}}},
	}
}

// skillKinds is the downstream fixture for S06/S08: which test kind each skill
// proves. Selection never offers a skill whose kind is not applicable.
var skillKinds = map[string]common.TestKind{
	"gotest":                common.TestKindUnit,
	"go-integration":        common.TestKindIntegration,
	"http-api":              common.TestKindApi,
	"playwright-ui":         common.TestKindUi,
	"visual-snapshot":       common.TestKindVisual,
	"axe-a11y":              common.TestKindA11y,
	"k6-load":               common.TestKindPerf,
	"twoway-voice-e2e":      common.TestKindVoice,
	"structured-log-assert": common.TestKindObservability,
}

// casesFor returns the skills S06 may plan cases with, given the decisions.
func casesFor(ds []Decision) []string {
	var out []string
	for skill, kind := range skillKinds {
		if d, ok := Find(ds, kind); ok && d.Applicable {
			out = append(out, skill)
		}
	}
	return out
}

func always(ok bool) Planner {
	return PlannerFunc(func(context.Context, Question) (Verdict, error) {
		return Verdict{Applicable: ok, Reason: "scripted"}, nil
	})
}
