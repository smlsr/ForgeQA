package common

// SkillApplicability holds the signals the selector matches against the impact set, ticket and memory.
type SkillApplicability struct {
	Signals     []map[string][]string `json:"signals,omitempty" desc:"Signals that raise the score, each a single key such as ac.mentions with its values."`
	VetoSignals []map[string][]string `json:"vetoSignals,omitempty" desc:"Signals that exclude the skill, for example memory.do_not."`
	CostClass   CostClass             `json:"costClass" desc:"low, medium or high; high needs --allow-costly or an approver."`
}

// SkillRequires lists what the environment must provide.
type SkillRequires struct {
	Env     []string `json:"env,omitempty" desc:"Environment capabilities, for example redis or docker."`
	Tools   []string `json:"tools,omitempty" desc:"Binaries in the skill image."`
	Secrets []string `json:"secrets,omitempty" desc:"Secret reference names. Never values."`
	Network []string `json:"network,omitempty" desc:"Hosts and ports the skill reaches."`
}

// SkillExecution tells the runtime how to run the skill.
type SkillExecution struct {
	Runner         Runner `json:"runner" desc:"Execution runner."`
	Image          string `json:"image,omitempty" desc:"Sandbox image."`
	Command        string `json:"command,omitempty" desc:"Command run in the sandbox."`
	TimeoutMinutes int    `json:"timeoutMinutes,omitempty" minimum:"1" desc:"Time limit in minutes."`
	Parallelism    int    `json:"parallelism,omitempty" minimum:"1" desc:"Concurrent suites."`
}

// EvidenceRules names the evidence a result needs to count as proof.
type EvidenceRules struct {
	Required []string `json:"required,omitempty" desc:"Evidence kinds that must exist."`
	Optional []string `json:"optional,omitempty" desc:"Evidence kinds collected when present."`
}

// SkillSelfTest runs the skill against a fixture.
type SkillSelfTest struct {
	Fixture string `json:"fixture" desc:"Fixture repository path."`
	Command string `json:"command" desc:"Command that runs the self-test."`
	Expect  string `json:"expect" enum:"pass,fail" desc:"Expected outcome."`
}

// SkillLearning tunes promotion and demotion.
type SkillLearning struct {
	PromoteAfterGreenRuns int     `json:"promoteAfterGreenRuns,omitempty" minimum:"1" desc:"Green runs before experimental becomes approved."`
	DemoteOnFlakeRate     float64 `json:"demoteOnFlakeRate,omitempty" minimum:"0" maximum:"1" desc:"Flake rate above which the skill is demoted."`
}

// SkillManifest is skill.yaml (FORGEQA/spec/SKILLS.md), validated by schemas/skill.json.
type SkillManifest struct {
	Key                 string              `json:"key" pattern:"^[a-z0-9]+(-[a-z0-9]+)*$" desc:"Unique kebab-case key; equals the folder name."`
	Version             string              `json:"version" pattern:"^\\d+\\.\\d+\\.\\d+" desc:"Semantic version."`
	Maturity            Maturity            `json:"maturity" desc:"Lifecycle state."`
	Title               string              `json:"title" desc:"Short title."`
	Summary             string              `json:"summary,omitempty" desc:"One-sentence summary."`
	Proves              []TestKind          `json:"proves" minItems:"1" desc:"Test kinds the skill can prove."`
	Languages           []string            `json:"languages,omitempty" desc:"Languages the skill supports."`
	Applicability       SkillApplicability  `json:"applicability" desc:"Selection signals."`
	Requires            SkillRequires       `json:"requires,omitempty" desc:"Environment requirements."`
	OutputPaths         map[string][]string `json:"outputPaths,omitempty" desc:"Per language, the globs authored assets may be written to."`
	Execution           SkillExecution      `json:"execution" desc:"How the runtime executes the skill."`
	EvidenceRules       EvidenceRules       `json:"evidenceRules,omitempty" desc:"Evidence a result needs."`
	AssertionVocabulary []string            `json:"assertionVocabulary,omitempty" desc:"Phrases the planner uses when writing expected results."`
	MCPTools            []string            `json:"mcpTools,omitempty" desc:"MCP servers mounted for the authoring worker."`
	MemorySections      []MemorySection     `json:"memorySections,omitempty" desc:"Memory sections injected when authoring with this skill."`
	SelfTest            *SkillSelfTest      `json:"selfTest,omitempty" desc:"Self-test against a fixture."`
	Learning            *SkillLearning      `json:"learning,omitempty" desc:"Promotion and demotion thresholds."`
}

// StrategyScope says when a strategy applies.
type StrategyScope struct {
	Layer []Layer      `json:"layer,omitempty" desc:"Ticket layers that match."`
	Area  []string     `json:"area,omitempty" desc:"Area slugs or globs that match."`
	Not   *StrategyNot `json:"not,omitempty" desc:"Conditions that exclude the strategy."`
}

// StrategyNot is the exclusion part of a StrategyScope.
type StrategyNot struct {
	Area []string `json:"area,omitempty" desc:"Area slugs or globs that exclude the strategy."`
}

// StrategyPin forces a skill for a kind.
type StrategyPin struct {
	Kind     TestKind `json:"kind" desc:"Test kind."`
	SkillKey string   `json:"skillKey" desc:"Skill that is always included for the kind."`
}

// StrategyRegression tunes regression selection.
type StrategyRegression struct {
	IncludeAreas bool `json:"includeAreas,omitempty" desc:"Include tests of the touched areas."`
	MaxTests     int  `json:"maxTests,omitempty" minimum:"0" desc:"Upper bound on selected tests."`
}

// StrategyBody is the JSONB body of qa_strategies, validated by schemas/strategy.json.
type StrategyBody struct {
	Key           string              `json:"key" desc:"Strategy key, unique per project."`
	Title         string              `json:"title" desc:"Strategy title."`
	Status        StrategyStatus      `json:"status" desc:"draft, active or retired."`
	AppliesWhen   *StrategyScope      `json:"appliesWhen,omitempty" desc:"All conditions must match."`
	Weights       map[string]float64  `json:"weights,omitempty" desc:"Multiplier per skill key; 0 means never."`
	Pins          []StrategyPin       `json:"pins,omitempty" desc:"Skills always included for a kind."`
	RequireKinds  []TestKind          `json:"requireKinds,omitempty" desc:"Kinds the plan must contain, or emit a RISK note."`
	ForbidKinds   []TestKind          `json:"forbidKinds,omitempty" desc:"Kinds the plan must not contain."`
	MinCasesPerAC int                 `json:"minCasesPerAc,omitempty" minimum:"0" desc:"Minimum cases per criterion."`
	Regression    *StrategyRegression `json:"regression,omitempty" desc:"Regression selection settings."`
	CostCeiling   CostClass           `json:"costCeiling,omitempty" desc:"Highest cost class the strategy allows."`
}

// AssetProvenance records where a library asset came from.
type AssetProvenance struct {
	RunID     string   `json:"runId,omitempty" desc:"Run that authored the asset."`
	TicketRef string   `json:"ticketRef,omitempty" desc:"Ticket it was authored for."`
	StepsRev  int      `json:"stepsRev,omitempty" minimum:"1" desc:"Step-set revision it implements."`
	ACIDs     []string `json:"acIds,omitempty" desc:"Criteria it proves."`
}

// AssetStats counts how an asset has performed.
type AssetStats struct {
	Uses       int        `json:"uses" minimum:"0" desc:"Times used."`
	Passes     int        `json:"passes" minimum:"0" desc:"Passing runs."`
	Fails      int        `json:"fails" minimum:"0" desc:"Failing runs."`
	Flakes     int        `json:"flakes" minimum:"0" desc:"Flaky runs."`
	LastUsedAt *Timestamp `json:"lastUsedAt,omitempty" desc:"When it was last used (UTC)."`
}

// TestAsset is a qa_test_assets row: a fingerprinted, versioned test in the approved library.
type TestAsset struct {
	ID          string           `json:"id" desc:"Asset id (ULID)."`
	ProjectID   string           `json:"projectId,omitempty" desc:"Project id."`
	SkillKey    string           `json:"skillKey" desc:"Skill that produced it."`
	Path        string           `json:"path" desc:"Repository path."`
	Name        string           `json:"name" desc:"Test or template name."`
	Fingerprint string           `json:"fingerprint,omitempty" desc:"SHA-256 of the normalized content."`
	Origin      AssetOrigin      `json:"origin,omitempty" desc:"How the asset entered the library."`
	Approval    AssetApproval    `json:"approval,omitempty" desc:"Library approval state."`
	Kind        AssetKind        `json:"kind,omitempty" desc:"Asset type."`
	Reusable    bool             `json:"reusable,omitempty" desc:"Whether S05 may reuse it."`
	Retired     bool             `json:"retired,omitempty" desc:"Whether it is retired."`
	ObjectKey   string           `json:"objectKey,omitempty" desc:"Object-store key of binary assets."`
	Provenance  *AssetProvenance `json:"provenance,omitempty" desc:"Where it came from."`
	Stats       *AssetStats      `json:"stats,omitempty" desc:"How it has performed."`
}

// MemorySource records where a memory entry came from.
type MemorySource struct {
	Kind  MemorySourceKind `json:"kind" desc:"Origin of the fact."`
	RunID string           `json:"runId,omitempty" desc:"Run that learned it."`
	Actor string           `json:"actor,omitempty" desc:"Person who entered it."`
	File  string           `json:"file,omitempty" desc:"File it was read from."`
}

// MemoryEntry is a qa_memory_entries row.
type MemoryEntry struct {
	ID         string        `json:"id" desc:"Entry id (ULID)."`
	ProjectID  string        `json:"projectId,omitempty" desc:"Project id."`
	Section    MemorySection `json:"section" desc:"Memory section."`
	Body       string        `json:"body" desc:"The fact, in plain text."`
	Status     MemoryStatus  `json:"status" desc:"active, proposed, stale or retired."`
	Confidence float64       `json:"confidence,omitempty" minimum:"0" maximum:"1" desc:"Confidence from 0 to 1; humans confirm to 1."`
	UseCount   int           `json:"useCount,omitempty" minimum:"0" desc:"Times injected into a prompt."`
	Source     *MemorySource `json:"source,omitempty" desc:"Where the fact came from."`
	Version    int           `json:"version,omitempty" minimum:"1" desc:"Entry version."`
	UpdatedAt  *Timestamp    `json:"updatedAt,omitempty" desc:"Last update (UTC)."`
}

// ScoutProposal is one fact or setting the scout proposes.
type ScoutProposal struct {
	Kind       string  `json:"kind" enum:"memory,area,environment,test_command,connector,skill" desc:"What the proposal would change."`
	Section    string  `json:"section,omitempty" desc:"Memory section, for memory proposals."`
	Body       string  `json:"body" desc:"Proposed content."`
	Confidence float64 `json:"confidence,omitempty" minimum:"0" maximum:"1" desc:"Confidence from 0 to 1."`
}

// ScoutReport is the result of scanning a repository (qa_scout_runs.report).
type ScoutReport struct {
	SCM          ScmKind         `json:"scm" desc:"Source-control kind that was scanned."`
	Repos        []string        `json:"repos,omitempty" desc:"Repositories scanned."`
	Languages    []string        `json:"languages,omitempty" desc:"Languages found."`
	Frameworks   []string        `json:"frameworks,omitempty" desc:"Frameworks found."`
	CIFiles      []string        `json:"ciFiles,omitempty" desc:"CI configuration files."`
	MakeTargets  []string        `json:"makeTargets,omitempty" desc:"Makefile targets."`
	RunCommands  []string        `json:"runCommands,omitempty" desc:"Run commands found in README, AGENTS.md and CONTRIBUTING."`
	Dockerfiles  []string        `json:"dockerfiles,omitempty" desc:"Dockerfiles."`
	ComposeFiles []string        `json:"composeFiles,omitempty" desc:"Compose files."`
	OpenAPIFiles []string        `json:"openapiFiles,omitempty" desc:"OpenAPI files."`
	Migrations   []string        `json:"migrations,omitempty" desc:"Migration directories."`
	EnvExamples  []string        `json:"envExamples,omitempty" desc:"Example env files."`
	TestRoots    []string        `json:"testRoots,omitempty" desc:"Test root directories."`
	VoicePaths   []string        `json:"voicePaths,omitempty" desc:"Paths that look like voice surfaces."`
	Proposals    []ScoutProposal `json:"proposals,omitempty" desc:"Proposed memory entries and settings."`
	CreatedAt    *Timestamp      `json:"createdAt,omitempty" desc:"When the scan ran (UTC)."`
}

// VerifierManifest is tests/tools/<name>/verifier.json, a project-authored verifier.
type VerifierManifest struct {
	Name           string   `json:"name" pattern:"^[a-z0-9]+(-[a-z0-9]+)*$" desc:"Verifier name; equals the folder name."`
	Description    string   `json:"description,omitempty" desc:"What the verifier checks."`
	Command        string   `json:"command" desc:"Command that runs the verifier."`
	TimeoutMinutes int      `json:"timeoutMinutes,omitempty" minimum:"1" desc:"Time limit in minutes."`
	Inputs         []string `json:"inputs,omitempty" desc:"Inputs the verifier reads."`
	Outputs        []string `json:"outputs,omitempty" desc:"Files the verifier writes."`
	Assertions     []string `json:"assertions,omitempty" desc:"What a pass proves."`
	Fingerprint    string   `json:"fingerprint,omitempty" desc:"SHA-256 of the verifier folder."`
	Approved       bool     `json:"approved,omitempty" desc:"Whether a human approved it."`
}

// Dataset is a qa_datasets row: a versioned synthetic dataset.
type Dataset struct {
	ID          string         `json:"id,omitempty" desc:"Dataset id (ULID)."`
	ProjectID   string         `json:"projectId,omitempty" desc:"Project id."`
	Name        string         `json:"name" desc:"Dataset name."`
	Version     int            `json:"version" minimum:"1" desc:"Dataset version."`
	Schema      map[string]any `json:"schema,omitempty" desc:"Row schema the generator follows."`
	Seed        int64          `json:"seed" desc:"Random seed; the same seed yields the same rows."`
	RowCounts   map[string]int `json:"rowCounts,omitempty" desc:"Rows generated per table."`
	ObjectKey   string         `json:"objectKey,omitempty" desc:"Object-store key of the data."`
	Fingerprint string         `json:"fingerprint,omitempty" desc:"SHA-256 of the data."`
	CreatedAt   *Timestamp     `json:"createdAt,omitempty" desc:"When it was generated (UTC)."`
}

// Recording is a qa_recordings row: a screen or voice recording with chapters.
type Recording struct {
	ID          string `json:"id,omitempty" desc:"Recording id (ULID)."`
	RunID       string `json:"runId" desc:"Run id."`
	Kind        string `json:"kind" enum:"browser,desktop,voice" desc:"browser, desktop or voice."`
	ObjectKey   string `json:"objectKey" desc:"Object-store key of the recording."`
	ChaptersKey string `json:"chaptersKey,omitempty" desc:"Object-store key of the WebVTT chapters."`
	DurationMs  int64  `json:"durationMs,omitempty" minimum:"0" desc:"Duration in milliseconds."`
}

// Observation is a qa_observations row: a log, metric, stat or trace assertion.
type Observation struct {
	ID         string `json:"id,omitempty" desc:"Observation id (ULID)."`
	RunID      string `json:"runId" desc:"Run id."`
	CaseID     string `json:"caseId,omitempty" desc:"Case the observation belongs to."`
	Kind       string `json:"kind" enum:"log,metric,stat,trace" desc:"log, metric, stat or trace."`
	Source     string `json:"source" enum:"loki,datadog,prometheus,stdout,file,twoway" desc:"Where the signal was read."`
	Query      string `json:"query,omitempty" desc:"Query that was run."`
	Matched    bool   `json:"matched" desc:"Whether the expectation matched."`
	ExcerptKey string `json:"excerptKey,omitempty" desc:"Object-store key of the matching excerpt."`
}

// Approval is a qa_approvals row.
type Approval struct {
	ID          string        `json:"id" desc:"Approval id (ULID)."`
	ProjectID   string        `json:"projectId,omitempty" desc:"Project id."`
	RunID       string        `json:"runId,omitempty" desc:"Run waiting for the decision."`
	Kind        ApprovalKind  `json:"kind" desc:"What is being approved."`
	Subject     string        `json:"subject" desc:"Id of the thing being approved."`
	State       ApprovalState `json:"state" desc:"pending, approved, rejected or expired."`
	RequestedBy string        `json:"requestedBy,omitempty" desc:"Who or what asked."`
	DecidedBy   string        `json:"decidedBy,omitempty" desc:"Approver who decided."`
	Reason      string        `json:"reason,omitempty" desc:"Reason given with the decision."`
	CreatedAt   *Timestamp    `json:"createdAt,omitempty" desc:"When it was requested (UTC)."`
	DecidedAt   *Timestamp    `json:"decidedAt,omitempty" desc:"When it was decided (UTC)."`
}
