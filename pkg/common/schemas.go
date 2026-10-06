package common

import (
	"reflect"
	"sort"
)

// SchemaSpec binds a JSON Schema file under schemas/ to the Go type it is generated from.
type SchemaSpec struct {
	File        string       // File name under schemas/, for example ticket.json.
	Title       string       // Human title written to the schema.
	Description string       // What a document of this schema is.
	Type        reflect.Type // Go type the schema is generated from.
}

func spec[T any](file, title, description string) SchemaSpec {
	return SchemaSpec{File: file, Title: title, Description: description, Type: reflect.TypeFor[T]()}
}

// Schemas returns every schema under schemas/ sorted by file name. A JSONB write
// path names one of these files and validates the payload with pkg/util/jsonschema.
func Schemas() []SchemaSpec {
	specs := []SchemaSpec{
		spec[ApplicabilityDecision]("applicability.json", "ApplicabilityDecision", "Whether one test kind applies to a run (S05a)."),
		spec[Bundle]("bundle.json", "Bundle", "RunBundle index: every evidence file of a run with its hash."),
		spec[ClarificationRequest]("clarification.json", "ClarificationRequest", "Numbered questions the agent needs answered (qa_clarifications)."),
		spec[CodeBrief]("code-brief.json", "CodeBrief", "S03b output: what a tester must understand to validate the criteria."),
		spec[Dataset]("dataset.json", "Dataset", "A versioned synthetic dataset (qa_datasets)."),
		spec[LedgerEntry]("ledger.json", "LedgerEntry", "Tokens, spend and wall time of one unit of work (qa_work_ledger)."),
		spec[ProjectConfig]("project-config.json", "ProjectConfig", "Project configuration, qa.yaml (qa_projects.settings)."),
		spec[RunRequest]("run-request.json", "RunRequest", "Request to start a run (S00 input)."),
		spec[ScoutReport]("scout-report.json", "ScoutReport", "Result of scanning a repository (qa_scout_runs.report)."),
		spec[SkillManifest]("skill.json", "SkillManifest", "Skill manifest, skill.yaml, converted to JSON."),
		spec[IntakeResult]("stage-S00.json", "Stage S00 output", "Intake and lock result."),
		spec[CompletenessReport]("stage-S01.json", "Stage S01 output", "Completeness gate result."),
		spec[AcAssessment]("stage-S02.json", "Stage S02 output", "Acceptance-criteria sufficiency result."),
		spec[ImpactOutput]("stage-S03.json", "Stage S03 output", "Impact set and area tags."),
		spec[CodeBrief]("stage-S03b.json", "Stage S03b output", "Code brief."),
		spec[ScoresOutput]("stage-S04.json", "Stage S04 output", "Task, testing and blast-radius scores."),
		spec[InventoryOutput]("stage-S05.json", "Stage S05 output", "Coverage map, regression selection and applicability."),
		spec[PlanOutput]("stage-S06.json", "Stage S06 output", "Test plan, English steps, skill selections and clarifications."),
		spec[AuthoringTicketsOutput]("stage-S07.json", "Stage S07 output", "Authoring tickets."),
		spec[AuthoringResult]("stage-S08.json", "Stage S08 output", "Authoring result with integrity checks."),
		spec[ExecutionResult]("stage-S09.json", "Stage S09 output", "Execution result."),
		spec[Verdict]("stage-S10.json", "Stage S10 output", "Verdict."),
		spec[ReportResult]("stage-S11.json", "Stage S11 output", "What was written where."),
		spec[StrategyBody]("strategy.json", "StrategyBody", "Skill-selection strategy (qa_strategies.body)."),
		spec[StrategySelection]("strategy-selection.json", "StrategySelection", "Which skill was chosen for a case and why."),
		spec[TestStepSet]("test-step-set.json", "TestStepSet", "A revision of the English test steps (qa_test_step_sets)."),
		spec[Thresholds]("thresholds.json", "Thresholds", "Quality-gate thresholds, thresholds.yaml."),
		spec[Ticket]("ticket.json", "Ticket", "Normalized ticket produced by the one template parser."),
		spec[TwowayTemplate]("twoway-template.json", "TwowayTemplate", "Compiled twoway voice test template."),
		spec[VerifierManifest]("verifier-manifest.json", "VerifierManifest", "Project-authored custom verifier, tests/tools/<name>/verifier.json."),
		spec[Verdict]("verdict.json", "Verdict", "Run verdict (qa_verdicts.payload, 10-verdict.json)."),
		spec[VoiceScenario]("voice-scenario.json", "VoiceScenario", "Voice test scenario (qa_voice_scenarios.timeline)."),
	}
	sort.Slice(specs, func(i, j int) bool { return specs[i].File < specs[j].File })
	return specs
}
