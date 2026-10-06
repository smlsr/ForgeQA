package common

// APIOperationChange is one OpenAPI operation touched by the change.
type APIOperationChange struct {
	Method string `json:"method" desc:"HTTP method."`
	Path   string `json:"path" desc:"Path template."`
	Change string `json:"change" enum:"added,changed,removed,breaking" desc:"added, changed, removed or breaking."`
}

// ImpactSet is what S03 finds the change can affect.
type ImpactSet struct {
	Files          []string             `json:"files,omitempty" desc:"Impacted files."`
	Symbols        []string             `json:"symbols,omitempty" desc:"Impacted symbols."`
	Services       []string             `json:"services,omitempty" desc:"Impacted services."`
	APIOperations  []APIOperationChange `json:"apiOperations,omitempty" desc:"OpenAPI operations added, changed or removed."`
	SchemaEntities []string             `json:"schemaEntities,omitempty" desc:"Tables, models and messages whose schema changes."`
	Integrations   []string             `json:"integrations,omitempty" desc:"Outbound integrations touched."`
	UIRoutes       []string             `json:"uiRoutes,omitempty" desc:"Console or app routes touched."`
	VoiceSurfaces  []string             `json:"voiceSurfaces,omitempty" desc:"Voice routes and surfaces touched."`
	ConfigKeys     []string             `json:"configKeys,omitempty" desc:"Config and flag keys touched."`
	SharedModules  []string             `json:"sharedModules,omitempty" desc:"Shared modules with many dependents."`
}

// AreaTag is one area assigned to a ticket.
type AreaTag struct {
	Area       string         `json:"area" desc:"Area slug."`
	Confidence float64        `json:"confidence" minimum:"0" maximum:"1" desc:"Confidence from 0 to 1. Below 0.6 the tag is only proposed."`
	Source     DecisionSource `json:"source" desc:"rule, model or human."`
}

// AreaTags is the area tagging result of S03.
type AreaTags struct {
	Applied  []AreaTag `json:"applied,omitempty" desc:"Tags applied to the ticket."`
	Proposed []AreaTag `json:"proposed,omitempty" desc:"Tags proposed for a human to confirm."`
}

// ImpactOutput is the S03 output.
type ImpactOutput struct {
	Impact ImpactSet `json:"impact" desc:"Impact set."`
	Areas  AreaTags  `json:"areas" desc:"Area tags."`
}

// BriefStructure is one data structure a tester must understand.
type BriefStructure struct {
	Name   string   `json:"name" desc:"Type or table name."`
	Fields []string `json:"fields,omitempty" desc:"Field names."`
	UsedBy []string `json:"usedBy,omitempty" desc:"Symbols that use it."`
}

// BriefWorkflow is an ordered workflow through the code.
type BriefWorkflow struct {
	Name    string   `json:"name" desc:"Workflow name."`
	Steps   []string `json:"steps,omitempty" desc:"Ordered symbols the workflow passes through."`
	Mermaid string   `json:"mermaid,omitempty" desc:"Mermaid sequence diagram of the workflow."`
}

// BriefHowTo records how to build, run, seed and test.
type BriefHowTo struct {
	Build string `json:"build,omitempty" desc:"Build command."`
	Run   string `json:"run,omitempty" desc:"Run command."`
	Seed  string `json:"seed,omitempty" desc:"Seed command."`
	Test  string `json:"test,omitempty" desc:"Test command."`
}

// CodeBrief is the S03b output: what a tester must understand to validate the criteria.
type CodeBrief struct {
	EntryPoints    []string         `json:"entryPoints,omitempty" desc:"Entry points: handlers, commands, consumers."`
	DataStructures []BriefStructure `json:"dataStructures,omitempty" desc:"Data structures with their fields and users."`
	Workflows      []BriefWorkflow  `json:"workflows,omitempty" desc:"Workflows as ordered symbol steps."`
	Config         []string         `json:"config,omitempty" desc:"Config keys and flags."`
	Integrations   []string         `json:"integrations,omitempty" desc:"Outbound integrations."`
	ExistingTests  []string         `json:"existingTests,omitempty" desc:"Existing tests that cover the area."`
	TestingRisks   []string         `json:"testingRisks,omitempty" desc:"Things that make testing hard or flaky."`
	HowTo          BriefHowTo       `json:"howTo" desc:"How to build, run, seed and test."`
	Unknowns       []string         `json:"unknowns,omitempty" desc:"Facts the brief could not establish; each may become a clarification."`
	Tokens         int              `json:"tokens,omitempty" minimum:"0" desc:"Tokens spent."`
	WallMs         int64            `json:"wallMs,omitempty" minimum:"0" desc:"Wall-clock time in milliseconds."`
}

// ScoreFactor is one weighted input to a complexity score.
type ScoreFactor struct {
	Name   string  `json:"name" desc:"Factor name."`
	Weight float64 `json:"weight" minimum:"0" maximum:"1" desc:"Weight of the factor in the score."`
	Value  float64 `json:"value" minimum:"0" maximum:"1" desc:"Normalized factor value."`
	Detail string  `json:"detail,omitempty" desc:"What was measured."`
}

// ComplexityScore is one S04 score: the sum of weight x value x 100, clamped to 0..100.
type ComplexityScore struct {
	Kind      string        `json:"kind" enum:"task,testing,blastRadius" desc:"task, testing or blastRadius."`
	Score     int           `json:"score" minimum:"0" maximum:"100" desc:"Score from 0 to 100."`
	Factors   []ScoreFactor `json:"factors,omitempty" desc:"Inputs that produced the score."`
	Rationale string        `json:"rationale,omitempty" desc:"Model rationale constrained to the computed factors."`
}

// ScoresOutput is the S04 output.
type ScoresOutput struct {
	Task        ComplexityScore `json:"task" desc:"Task complexity."`
	Testing     ComplexityScore `json:"testing" desc:"Testing complexity."`
	BlastRadius ComplexityScore `json:"blastRadius" desc:"Blast radius."`
}

// CoverageEntry is the S05 decision for one criterion.
type CoverageEntry struct {
	ACID       string        `json:"acId" desc:"Criterion id."`
	Decision   SkillDecision `json:"decision" desc:"reuse, amend, new or skip."`
	AssetID    string        `json:"assetId,omitempty" desc:"Library asset reused or amended."`
	Path       string        `json:"path,omitempty" desc:"Test path reused or amended."`
	SkillKey   string        `json:"skillKey,omitempty" desc:"Skill that will prove the criterion."`
	Similarity float64       `json:"similarity,omitempty" minimum:"0" maximum:"1" desc:"Similarity of the matched asset to the criterion text."`
	Reason     string        `json:"reason,omitempty" desc:"Why the decision was made; required for skip."`
}

// CoverageMap lists the S05 decision per criterion.
type CoverageMap struct {
	Entries []CoverageEntry `json:"entries,omitempty" desc:"One entry per criterion."`
}

// RegressionSelection is the test-impact-analysis selection of S05.
type RegressionSelection struct {
	Tests []string `json:"tests,omitempty" desc:"Tests selected for regression."`
	Areas []string `json:"areas,omitempty" desc:"Area slugs whose tests were included."`
	Pins  []string `json:"pins,omitempty" desc:"Tests pinned by a regression plan."`
}

// ApplicabilityDecision says whether one test kind applies to a run.
type ApplicabilityDecision struct {
	Kind        TestKind       `json:"kind" desc:"Test kind."`
	Applicable  bool           `json:"applicable" desc:"Whether the kind applies."`
	Reason      string         `json:"reason" desc:"Why it applies or not, for example not applicable - no voice surfaces."`
	Source      DecisionSource `json:"source" desc:"rule, model or human."`
	Overridable bool           `json:"overridable,omitempty" desc:"Whether a human may override the decision."`
	Actor       string         `json:"actor,omitempty" desc:"Who overrode the decision."`
}

// InventoryOutput is the S05 output.
type InventoryOutput struct {
	Coverage      CoverageMap             `json:"coverage" desc:"Reuse decision per criterion."`
	Regression    RegressionSelection     `json:"regression" desc:"Regression selection."`
	Applicability []ApplicabilityDecision `json:"applicability,omitempty" desc:"Applicability per test kind."`
}

// StrategyAlternative is a skill that was considered and not picked.
type StrategyAlternative struct {
	SkillKey string  `json:"skillKey" desc:"Skill key."`
	Score    float64 `json:"score" desc:"Score it received."`
	WhyNot   string  `json:"whyNot,omitempty" desc:"Why it was not picked."`
}

// StrategySelection records which skill was chosen for one case and why.
type StrategySelection struct {
	CaseID       string                `json:"caseId" desc:"Test case id."`
	SkillKey     string                `json:"skillKey,omitempty" desc:"Chosen skill. Empty when there is a selection gap."`
	StrategyKey  string                `json:"strategyKey,omitempty" desc:"Strategy that adjusted the weights."`
	Score        float64               `json:"score" desc:"Final score of the chosen skill."`
	Reasons      []string              `json:"reasons,omitempty" desc:"Why the skill was chosen."`
	Alternatives []StrategyAlternative `json:"alternatives,omitempty" desc:"Other candidates and why they lost."`
	Gap          bool                  `json:"gap,omitempty" desc:"True when no skill fit; a strategy proposal and a RISK note follow."`
}

// TestCase is one planned test.
type TestCase struct {
	ID            string        `json:"id" desc:"Case id."`
	ACIDs         []string      `json:"acIds" minItems:"1" desc:"Criteria the case proves."`
	Kind          TestKind      `json:"kind" desc:"Test kind."`
	Target        string        `json:"target,omitempty" desc:"What is under test: endpoint, route, function."`
	Preconditions []string      `json:"preconditions,omitempty" desc:"State required before the case runs."`
	Steps         []string      `json:"steps,omitempty" desc:"Ordered actions."`
	Expected      []string      `json:"expected,omitempty" desc:"Observable results."`
	Data          string        `json:"data,omitempty" desc:"Test data to use. Synthetic only."`
	Environment   string        `json:"environment,omitempty" desc:"Environment the case runs in."`
	SkillKey      string        `json:"skillKey,omitempty" desc:"Skill that executes the case."`
	Priority      CasePriority  `json:"priority,omitempty" desc:"P0 to P3."`
	Decision      SkillDecision `json:"decision,omitempty" desc:"new, reuse or amend."`
	ReuseOf       string        `json:"reuseOf,omitempty" desc:"Asset reused or amended."`
	Path          string        `json:"path,omitempty" desc:"Path the test is written to."`
}

// RTMEntry maps one criterion to the cases that prove it.
type RTMEntry struct {
	ACID    string   `json:"acId" desc:"Criterion id."`
	CaseIDs []string `json:"caseIds" desc:"Cases that prove it."`
}

// PlanEstimates sizes a plan.
type PlanEstimates struct {
	Cases         int   `json:"cases" minimum:"0" desc:"Number of cases."`
	Minutes       int   `json:"minutes,omitempty" minimum:"0" desc:"Estimated execution minutes."`
	CostUsdMicros int64 `json:"costUsdMicros,omitempty" minimum:"0" desc:"Estimated spend in micros of a US dollar."`
}

// TestPlan is the S06 plan.
type TestPlan struct {
	Cases        []TestCase    `json:"cases" minItems:"1" desc:"Planned cases."`
	Regression   []string      `json:"regression,omitempty" desc:"Regression tests included."`
	Environments []string      `json:"environments,omitempty" desc:"Environments used."`
	Data         []string      `json:"data,omitempty" desc:"Datasets used."`
	ExitCriteria []string      `json:"exitCriteria,omitempty" desc:"Conditions that end testing."`
	RTM          []RTMEntry    `json:"rtm,omitempty" desc:"Requirements traceability matrix."`
	Estimates    PlanEstimates `json:"estimates" desc:"Size of the plan."`
}

// Step is one English test step.
type Step struct {
	ID            string   `json:"id" desc:"Step id."`
	ACID          string   `json:"acId" desc:"Criterion the step proves."`
	Order         int      `json:"order" minimum:"1" desc:"Position within the set."`
	Preconditions []string `json:"preconditions,omitempty" desc:"State required before the step."`
	Action        string   `json:"action" desc:"What the tester does."`
	Expected      string   `json:"expected" desc:"What the tester must observe."`
	Data          string   `json:"data,omitempty" desc:"Data to use."`
	Environment   string   `json:"environment,omitempty" desc:"Environment name."`
	Kind          StepKind `json:"kind" desc:"manual, automated or either."`
	ProvedBy      []string `json:"provedBy,omitempty" desc:"Skill keys that prove the step."`
	AutomationRef *string  `json:"automationRef,omitempty" desc:"Path of the automated test, when one exists."`
}

// TestStepSet is a revision of the English test steps (qa_test_step_sets).
type TestStepSet struct {
	ID          string        `json:"id,omitempty" desc:"Step set id (ULID)."`
	RunID       string        `json:"runId,omitempty" desc:"Run that produced the revision."`
	TicketRef   string        `json:"ticketRef,omitempty" desc:"Ticket the steps belong to."`
	Revision    int           `json:"revision" minimum:"1" desc:"Revision number, starting at 1."`
	Status      StepSetStatus `json:"status" desc:"Review state."`
	Source      StepSource    `json:"source" desc:"Who wrote the revision."`
	Instruction string        `json:"instruction,omitempty" desc:"Rework instruction that produced the revision."`
	Steps       []Step        `json:"steps" minItems:"1" desc:"Ordered steps."`
	Notes       string        `json:"notes,omitempty" desc:"Free-form notes."`
	AcceptedBy  string        `json:"acceptedBy,omitempty" desc:"Approver who accepted the revision."`
	AcceptedAt  *Timestamp    `json:"acceptedAt,omitempty" desc:"When it was accepted (UTC)."`
}

// ClarificationQuestion is one numbered question.
type ClarificationQuestion struct {
	N      int      `json:"n" minimum:"1" desc:"Question number; answered with /forge-qa answer n."`
	Text   string   `json:"text" desc:"The question."`
	Why    string   `json:"why,omitempty" desc:"Why the answer is needed."`
	Blocks []string `json:"blocks,omitempty" desc:"Step ids that cannot be written without the answer."`
}

// ClarificationAnswer answers one question.
type ClarificationAnswer struct {
	N    int    `json:"n" minimum:"1" desc:"Question number."`
	Text string `json:"text" desc:"The answer."`
}

// ClarificationRequest is a set of questions the agent needs answered (qa_clarifications).
type ClarificationRequest struct {
	ID        string                  `json:"id,omitempty" desc:"Clarification id (ULID)."`
	RunID     string                  `json:"runId,omitempty" desc:"Run waiting for the answers."`
	Stage     StageID                 `json:"stage,omitempty" desc:"Stage that asked."`
	Questions []ClarificationQuestion `json:"questions" minItems:"1" desc:"Numbered questions."`
	Answers   []ClarificationAnswer   `json:"answers,omitempty" desc:"Answers received so far."`
	Status    ClarificationStatus     `json:"status" desc:"open, answered, assumed or expired."`
	Channels  []string                `json:"channels,omitempty" desc:"Where the questions were delivered: console, jira or slack."`
	ExpiresAt *Timestamp              `json:"expiresAt,omitempty" desc:"When the request expires (UTC)."`
}

// PlanOutput is the S06 output.
type PlanOutput struct {
	Plan          TestPlan              `json:"plan" desc:"Test plan."`
	Steps         TestStepSet           `json:"steps" desc:"English test steps, revision 1 or later."`
	Selections    []StrategySelection   `json:"selections,omitempty" desc:"Skill selection per case."`
	Clarification *ClarificationRequest `json:"clarification,omitempty" desc:"Open questions, when facts are missing."`
}

// TestAuthoringTicket is the S07 work order handed to the authoring worker.
type TestAuthoringTicket struct {
	ID        string   `json:"id,omitempty" desc:"Authoring ticket id."`
	RunID     string   `json:"runId,omitempty" desc:"Run the ticket belongs to."`
	TicketRef string   `json:"ticketRef,omitempty" desc:"Ticket under test."`
	Inputs    []string `json:"inputs" desc:"Plan, steps and brief the author reads."`
	Outputs   []string `json:"outputs" desc:"Exact paths the author may write, inside the write scope."`
	ACs       []string `json:"acs" desc:"Done criteria: each case has a test, integrity passes, suite green."`
	Tests     []string `json:"tests,omitempty" desc:"Case ids to author."`
	SkillKeys []string `json:"skillKeys,omitempty" desc:"Skills the author uses."`
}

// AuthoringTicketsOutput is the S07 output; cases beyond the per-ticket maximum are split.
type AuthoringTicketsOutput struct {
	Tickets []TestAuthoringTicket `json:"tickets" desc:"One ticket per kind or per batch of cases."`
}
