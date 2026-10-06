package common

// WriteScope limits where the authoring worker may write.
type WriteScope struct {
	Allow []string `json:"allow,omitempty" desc:"Globs the worker may write to."`
	Deny  []string `json:"deny,omitempty" desc:"Globs the worker may never write to."`
}

// VoiceConfig holds the voice settings of a project.
type VoiceConfig struct {
	Paths      []string `json:"paths,omitempty" desc:"Repository paths that count as voice surfaces."`
	AreaLabels []string `json:"areaLabels,omitempty" desc:"Area labels that turn voice testing on."`
}

// PipelineConfig holds pipeline switches.
type PipelineConfig struct {
	PlanApproval         bool `json:"planApproval,omitempty" desc:"Require an approver to accept the plan before authoring."`
	RequireAcceptedSteps bool `json:"requireAcceptedSteps,omitempty" desc:"Require accepted test steps before phase C."`
}

// AutoContinue says whether a phase starts the next one.
type AutoContinue struct {
	AtoB bool `json:"AtoB" desc:"Run phase B after phase A passes."`
	BtoC bool `json:"BtoC" desc:"Run phase C after phase B completes."`
}

// PhasesConfig holds phase switches.
type PhasesConfig struct {
	AutoContinue AutoContinue `json:"autoContinue" desc:"Whether a finished phase starts the next."`
}

// ClarificationConfig tunes clarification requests.
type ClarificationConfig struct {
	Mode     ClarificationMode `json:"mode,omitempty" desc:"ask or assume_and_flag."`
	TTLHours int               `json:"ttlHours,omitempty" minimum:"1" desc:"Hours before an open request expires. Default 72."`
}

// AuthoringConfig tunes S07 and S08.
type AuthoringConfig struct {
	Target            AuthoringTarget `json:"target,omitempty" desc:"inline or jira_subtasks."`
	MaxCasesPerTicket int             `json:"maxCasesPerTicket,omitempty" minimum:"1" desc:"Cases per authoring ticket before it is split. Default 12."`
}

// ManualQueueConfig tunes the manual QA queue.
type ManualQueueConfig struct {
	SkipWhen string `json:"skipWhen,omitempty" desc:"Condition that skips manual QA, for example pass_and_no_risk."`
	SLAHours int    `json:"slaHours,omitempty" minimum:"1" desc:"Hours a queue item may wait. Default 24."`
}

// ReportConfig tunes written reports.
type ReportConfig struct {
	CommentPerPass bool `json:"commentPerPass,omitempty" desc:"Write one tracker comment per pass in addition to the living comment."`
}

// JiraConfig tunes tracker write-back.
type JiraConfig struct {
	StepsTarget         StepsTarget       `json:"stepsTarget,omitempty" desc:"Where accepted steps are written."`
	PlanTarget          string            `json:"planTarget,omitempty" desc:"Where the plan is written, for example attachment."`
	ComponentsFromAreas bool              `json:"componentsFromAreas,omitempty" desc:"Set tracker components from area tags."`
	Transitions         map[string]string `json:"transitions,omitempty" desc:"Logical transition name to tracker transition name."`
	Fields              map[string]string `json:"fields,omitempty" desc:"Logical field name to tracker custom field id."`
}

// SkillsConfig selects skills for a project.
type SkillsConfig struct {
	BasePack    []string  `json:"basePack,omitempty" desc:"Skill keys cloned when a project is created."`
	CostCeiling CostClass `json:"costCeiling,omitempty" desc:"Highest cost class skills may have without approval."`
}

// MemoryConfig tunes project memory.
type MemoryConfig struct {
	InjectTokens int      `json:"injectTokens,omitempty" minimum:"0" desc:"Token budget for injected memory. Default 6000."`
	Sync         SyncMode `json:"sync,omitempty" desc:"Whether memory is mirrored to the repository."`
}

// ScoutConfig tunes the scout.
type ScoutConfig struct {
	Nightly bool `json:"nightly,omitempty" desc:"Run the scout every night; nightly runs only propose."`
}

// LibraryConfig tunes the approved test library.
type LibraryConfig struct {
	AutoApproveAfterPasses int `json:"autoApproveAfterPasses,omitempty" minimum:"0" desc:"Passing runs before a candidate is approved. Default 2."`
	RetireAfterFails       int `json:"retireAfterFails,omitempty" minimum:"0" desc:"Consecutive failures before an asset retires. Default 3."`
}

// BriefConfig bounds S03b.
type BriefConfig struct {
	MaxTokens  int `json:"maxTokens,omitempty" minimum:"0" desc:"Token budget. Default 60000."`
	MaxMinutes int `json:"maxMinutes,omitempty" minimum:"0" desc:"Time budget in minutes. Default 10."`
}

// BudgetConfig bounds spend.
type BudgetConfig struct {
	PerRunUsd float64 `json:"perRunUsd,omitempty" minimum:"0" desc:"Spend limit per run in US dollars. Default 25."`
	PerDayUsd float64 `json:"perDayUsd,omitempty" minimum:"0" desc:"Spend limit per day in US dollars."`
}

// EvidenceConfig tunes evidence retention.
type EvidenceConfig struct {
	TTLDays int `json:"ttlDays,omitempty" minimum:"1" desc:"Days evidence is kept. Default 90."`
}

// RecordingConfig tunes screen recording.
type RecordingConfig struct {
	Enabled  bool `json:"enabled,omitempty" desc:"Record UI and voice runs."`
	Chapters bool `json:"chapters,omitempty" desc:"Write WebVTT chapters per step."`
}

// DatasetsConfig tunes synthetic datasets.
type DatasetsConfig struct {
	DefaultRows int `json:"defaultRows,omitempty" minimum:"0" desc:"Rows generated per table when not specified. Default 200."`
}

// Notification routes events to a channel.
type Notification struct {
	Channel   string   `json:"channel" enum:"slack,teams,email,webhook" desc:"Delivery channel."`
	Events    []string `json:"events,omitempty" desc:"Events that trigger it, for example run.finished."`
	TargetRef string   `json:"targetRef" desc:"Secret reference name of the target. Never the URL itself."`
	Enabled   bool     `json:"enabled" desc:"Whether the notification is active."`
}

// ProjectConfig is qa.yaml, stored in qa_projects.settings (schemas/project-config.json).
type ProjectConfig struct {
	ConfigSync    SyncMode             `json:"configSync,omitempty" desc:"Whether config is mirrored to .forge/qa in the repository."`
	WriteScope    *WriteScope          `json:"writeScope,omitempty" desc:"Where authored tests may be written."`
	OpenAPI       []string             `json:"openapi,omitempty" desc:"OpenAPI files or URLs of the project."`
	Voice         *VoiceConfig         `json:"voice,omitempty" desc:"Voice settings."`
	Pipeline      *PipelineConfig      `json:"pipeline,omitempty" desc:"Pipeline switches."`
	Phases        *PhasesConfig        `json:"phases,omitempty" desc:"Phase switches."`
	Clarification *ClarificationConfig `json:"clarification,omitempty" desc:"Clarification settings."`
	Authoring     *AuthoringConfig     `json:"authoring,omitempty" desc:"Authoring settings."`
	ManualQueue   *ManualQueueConfig   `json:"manualQueue,omitempty" desc:"Manual QA queue settings."`
	Report        *ReportConfig        `json:"report,omitempty" desc:"Report settings."`
	Jira          *JiraConfig          `json:"jira,omitempty" desc:"Tracker write-back settings."`
	Skills        *SkillsConfig        `json:"skills,omitempty" desc:"Skill selection settings."`
	Memory        *MemoryConfig        `json:"memory,omitempty" desc:"Memory settings."`
	Scout         *ScoutConfig         `json:"scout,omitempty" desc:"Scout settings."`
	Library       *LibraryConfig       `json:"library,omitempty" desc:"Approved library settings."`
	Learning      *SkillLearning       `json:"learning,omitempty" desc:"Promotion and demotion thresholds."`
	Brief         *BriefConfig         `json:"brief,omitempty" desc:"Code brief budget."`
	Budget        *BudgetConfig        `json:"budget,omitempty" desc:"Spend limits."`
	Evidence      *EvidenceConfig      `json:"evidence,omitempty" desc:"Evidence retention."`
	Recording     *RecordingConfig     `json:"recording,omitempty" desc:"Recording settings."`
	Datasets      *DatasetsConfig      `json:"datasets,omitempty" desc:"Synthetic dataset settings."`
	Notifications []Notification       `json:"notifications,omitempty" desc:"Outbound notifications."`
}

// VoiceThresholds are the voice gates.
type VoiceThresholds struct {
	WERMax   float64 `json:"werMax" minimum:"0" maximum:"1" desc:"Maximum word error rate. Default 0.15."`
	JudgeMin float64 `json:"judgeMin" minimum:"0" maximum:"5" desc:"Minimum judge score. Default 4."`
}

// ACSufficiencyThresholds are the S02 pass marks.
type ACSufficiencyThresholds struct {
	Min  float64 `json:"min" minimum:"0" maximum:"5" desc:"Minimum score of every dimension. Default 3."`
	Mean float64 `json:"mean" minimum:"0" maximum:"5" desc:"Minimum mean score. Default 3.8."`
}

// Thresholds is thresholds.yaml (qa_config_revisions kind=thresholds).
type Thresholds struct {
	CoverageChangedPct    float64                 `json:"coverageChangedPct" minimum:"0" maximum:"100" desc:"Minimum coverage of changed lines, percent."`
	MutationScore         float64                 `json:"mutationScore" minimum:"0" maximum:"100" desc:"Minimum mutation score, percent."`
	AssertionDensityLines int                     `json:"assertionDensityLines" minimum:"1" desc:"At least one assertion per this many lines."`
	Retries               int                     `json:"retries" minimum:"0" desc:"Retries of a failing test, in isolation."`
	A11ySerious           int                     `json:"a11ySerious" minimum:"0" desc:"Allowed serious accessibility violations."`
	SpectralErrors        int                     `json:"spectralErrors" minimum:"0" desc:"Allowed OpenAPI lint errors."`
	APIBreaking           APIBreakingPolicy       `json:"apiBreaking" desc:"block or risk."`
	ZapHigh               int                     `json:"zapHigh" minimum:"0" desc:"Allowed high-severity ZAP findings."`
	SecurityHigh          int                     `json:"securityHigh" minimum:"0" desc:"Allowed high-severity security findings."`
	Voice                 VoiceThresholds         `json:"voice" desc:"Voice gates."`
	ACSufficiency         ACSufficiencyThresholds `json:"acSufficiency" desc:"S02 pass marks."`
	FlakeScoreRisk        float64                 `json:"flakeScoreRisk" minimum:"0" maximum:"1" desc:"Flake score above which a failure is classified flaky."`
	APIFuzzMinutes        int                     `json:"apiFuzzMinutes" minimum:"0" desc:"Time box of API fuzzing."`
	MutationMinutesCap    int                     `json:"mutationMinutesCap" minimum:"0" desc:"Time cap of mutation smoke runs."`
}

// Environment is a named environment with capabilities (qa_environments).
type Environment struct {
	Name         string   `json:"name" desc:"Environment name, for example local-compose."`
	BaseURL      string   `json:"baseUrl,omitempty" desc:"Base URL of the system under test."`
	Capabilities []string `json:"capabilities,omitempty" desc:"Capabilities such as docker, redis, sip or browser."`
	Healthcheck  string   `json:"healthcheck,omitempty" desc:"Health probe URL or command."`
	SeedCommand  string   `json:"seedCommand,omitempty" desc:"Command that seeds test data."`
	SecretRefs   []string `json:"secretRefs,omitempty" desc:"Secret reference names the environment needs."`
	AllowLoad    bool     `json:"allowLoad,omitempty" desc:"Whether load tests may run against it."`
}
