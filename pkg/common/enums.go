package common

import "slices"

// Role names carried in Claims.Roles; a route allow-list is a set of these.
type Role string

// Declared Role values.
const (
	RolePlatformAdmin Role = "platform_admin"
	RoleTenantAdmin   Role = "tenant_admin"
	RoleProjectAdmin  Role = "project_admin"
	RoleQa            Role = "qa"
	RoleApprover      Role = "approver"
	RoleViewer        Role = "viewer"
)

var roleValues = []Role{RolePlatformAdmin, RoleTenantAdmin, RoleProjectAdmin, RoleQa, RoleApprover, RoleViewer}

// Values returns every valid Role in declaration order.
func (Role) Values() []Role { return slices.Clone(roleValues) }

// Valid reports whether the value is a declared Role.
func (v Role) Valid() bool { return slices.Contains(roleValues, v) }

// ParseRole converts s to a Role or returns an error listing the allowed values.
func ParseRole(s string) (Role, error) { return parseEnum(s, roleValues) }

// UnmarshalJSON rejects any value that is not a declared Role.
func (v *Role) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, roleValues) }

// StageID names a pipeline stage (FORGEQA/spec/PIPELINE.md).
type StageID string

// Declared StageID values.
const (
	StageS00  StageID = "S00"
	StageS01  StageID = "S01"
	StageS02  StageID = "S02"
	StageS03  StageID = "S03"
	StageS03b StageID = "S03b"
	StageS04  StageID = "S04"
	StageS05  StageID = "S05"
	StageS06  StageID = "S06"
	StageS07  StageID = "S07"
	StageS08  StageID = "S08"
	StageS09  StageID = "S09"
	StageS10  StageID = "S10"
	StageS11  StageID = "S11"
)

var stageIDValues = []StageID{StageS00, StageS01, StageS02, StageS03, StageS03b, StageS04, StageS05, StageS06, StageS07, StageS08, StageS09, StageS10, StageS11}

// Values returns every valid StageID in declaration order.
func (StageID) Values() []StageID { return slices.Clone(stageIDValues) }

// Valid reports whether the value is a declared StageID.
func (v StageID) Valid() bool { return slices.Contains(stageIDValues, v) }

// ParseStageID converts s to a StageID or returns an error listing the allowed values.
func ParseStageID(s string) (StageID, error) { return parseEnum(s, stageIDValues) }

// UnmarshalJSON rejects any value that is not a declared StageID.
func (v *StageID) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, stageIDValues) }

// StageStatus is the outcome stored in qa_stage_results.status.
type StageStatus string

// Declared StageStatus values.
const (
	StageStatusOk         StageStatus = "ok"
	StageStatusFail       StageStatus = "fail"
	StageStatusSkipped    StageStatus = "skipped"
	StageStatusKickedBack StageStatus = "kicked_back"
	StageStatusAwaiting   StageStatus = "awaiting"
)

var stageStatusValues = []StageStatus{StageStatusOk, StageStatusFail, StageStatusSkipped, StageStatusKickedBack, StageStatusAwaiting}

// Values returns every valid StageStatus in declaration order.
func (StageStatus) Values() []StageStatus { return slices.Clone(stageStatusValues) }

// Valid reports whether the value is a declared StageStatus.
func (v StageStatus) Valid() bool { return slices.Contains(stageStatusValues, v) }

// ParseStageStatus converts s to a StageStatus or returns an error listing the allowed values.
func ParseStageStatus(s string) (StageStatus, error) { return parseEnum(s, stageStatusValues) }

// UnmarshalJSON rejects any value that is not a declared StageStatus.
func (v *StageStatus) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, stageStatusValues)
}

// RunMode is qa_runs.mode: why and where a run starts.
type RunMode string

// Declared RunMode values.
const (
	RunModeFresh       RunMode = "fresh"
	RunModeRetest      RunMode = "retest"
	RunModeTestFix     RunMode = "test_fix"
	RunModeReplan      RunMode = "replan"
	RunModeStepsRework RunMode = "steps_rework"
	RunModeRegression  RunMode = "regression"
	RunModeManualOnly  RunMode = "manual_only"
)

var runModeValues = []RunMode{RunModeFresh, RunModeRetest, RunModeTestFix, RunModeReplan, RunModeStepsRework, RunModeRegression, RunModeManualOnly}

// Values returns every valid RunMode in declaration order.
func (RunMode) Values() []RunMode { return slices.Clone(runModeValues) }

// Valid reports whether the value is a declared RunMode.
func (v RunMode) Valid() bool { return slices.Contains(runModeValues, v) }

// ParseRunMode converts s to a RunMode or returns an error listing the allowed values.
func ParseRunMode(s string) (RunMode, error) { return parseEnum(s, runModeValues) }

// UnmarshalJSON rejects any value that is not a declared RunMode.
func (v *RunMode) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, runModeValues) }

// RunStatus is qa_runs.status.
type RunStatus string

// Declared RunStatus values.
const (
	RunStatusQueued     RunStatus = "queued"
	RunStatusRunning    RunStatus = "running"
	RunStatusAwaiting   RunStatus = "awaiting"
	RunStatusPass       RunStatus = "pass"
	RunStatusFail       RunStatus = "fail"
	RunStatusRisk       RunStatus = "risk"
	RunStatusKickedBack RunStatus = "kicked_back"
	RunStatusCancelled  RunStatus = "cancelled"
	RunStatusFailed     RunStatus = "failed"
)

var runStatusValues = []RunStatus{RunStatusQueued, RunStatusRunning, RunStatusAwaiting, RunStatusPass, RunStatusFail, RunStatusRisk, RunStatusKickedBack, RunStatusCancelled, RunStatusFailed}

// Values returns every valid RunStatus in declaration order.
func (RunStatus) Values() []RunStatus { return slices.Clone(runStatusValues) }

// Valid reports whether the value is a declared RunStatus.
func (v RunStatus) Valid() bool { return slices.Contains(runStatusValues, v) }

// ParseRunStatus converts s to a RunStatus or returns an error listing the allowed values.
func ParseRunStatus(s string) (RunStatus, error) { return parseEnum(s, runStatusValues) }

// UnmarshalJSON rejects any value that is not a declared RunStatus.
func (v *RunStatus) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, runStatusValues) }

// Phase groups stages: A ticket quality, B test design, C verification.
type Phase string

// Declared Phase values.
const (
	PhaseA Phase = "A"
	PhaseB Phase = "B"
	PhaseC Phase = "C"
)

var phaseValues = []Phase{PhaseA, PhaseB, PhaseC}

// Values returns every valid Phase in declaration order.
func (Phase) Values() []Phase { return slices.Clone(phaseValues) }

// Valid reports whether the value is a declared Phase.
func (v Phase) Valid() bool { return slices.Contains(phaseValues, v) }

// ParsePhase converts s to a Phase or returns an error listing the allowed values.
func ParsePhase(s string) (Phase, error) { return parseEnum(s, phaseValues) }

// UnmarshalJSON rejects any value that is not a declared Phase.
func (v *Phase) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, phaseValues) }

// Overall is the verdict outcome of a run.
type Overall string

// Declared Overall values.
const (
	OverallPass       Overall = "pass"
	OverallFail       Overall = "fail"
	OverallRisk       Overall = "risk"
	OverallKickedBack Overall = "kicked_back"
	OverallRunning    Overall = "running"
)

var overallValues = []Overall{OverallPass, OverallFail, OverallRisk, OverallKickedBack, OverallRunning}

// Values returns every valid Overall in declaration order.
func (Overall) Values() []Overall { return slices.Clone(overallValues) }

// Valid reports whether the value is a declared Overall.
func (v Overall) Valid() bool { return slices.Contains(overallValues, v) }

// ParseOverall converts s to a Overall or returns an error listing the allowed values.
func ParseOverall(s string) (Overall, error) { return parseEnum(s, overallValues) }

// UnmarshalJSON rejects any value that is not a declared Overall.
func (v *Overall) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, overallValues) }

// Classification explains why a test failed (S10).
type Classification string

// Declared Classification values.
const (
	ClassProduct     Classification = "product"
	ClassEnvironment Classification = "environment"
	ClassFlaky       Classification = "flaky"
	ClassInfra       Classification = "infra"
	ClassTestDefect  Classification = "test_defect"
)

var classificationValues = []Classification{ClassProduct, ClassEnvironment, ClassFlaky, ClassInfra, ClassTestDefect}

// Values returns every valid Classification in declaration order.
func (Classification) Values() []Classification { return slices.Clone(classificationValues) }

// Valid reports whether the value is a declared Classification.
func (v Classification) Valid() bool { return slices.Contains(classificationValues, v) }

// ParseClassification converts s to a Classification or returns an error listing the allowed values.
func ParseClassification(s string) (Classification, error) { return parseEnum(s, classificationValues) }

// UnmarshalJSON rejects any value that is not a declared Classification.
func (v *Classification) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, classificationValues)
}

// AcStatus is the per-acceptance-criterion result.
type AcStatus string

// Declared AcStatus values.
const (
	AcStatusPass     AcStatus = "pass"
	AcStatusFail     AcStatus = "fail"
	AcStatusRisk     AcStatus = "risk"
	AcStatusUntested AcStatus = "untested"
	AcStatusBlocked  AcStatus = "blocked"
	AcStatusNa       AcStatus = "na"
)

var acStatusValues = []AcStatus{AcStatusPass, AcStatusFail, AcStatusRisk, AcStatusUntested, AcStatusBlocked, AcStatusNa}

// Values returns every valid AcStatus in declaration order.
func (AcStatus) Values() []AcStatus { return slices.Clone(acStatusValues) }

// Valid reports whether the value is a declared AcStatus.
func (v AcStatus) Valid() bool { return slices.Contains(acStatusValues, v) }

// ParseAcStatus converts s to a AcStatus or returns an error listing the allowed values.
func ParseAcStatus(s string) (AcStatus, error) { return parseEnum(s, acStatusValues) }

// UnmarshalJSON rejects any value that is not a declared AcStatus.
func (v *AcStatus) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, acStatusValues) }

// QueueState is qa_manual_queue.state.
type QueueState string

// Declared QueueState values.
const (
	QueuePending  QueueState = "pending"
	QueueInReview QueueState = "in_review"
	QueueAccepted QueueState = "accepted"
	QueueRejected QueueState = "rejected"
	QueueTestFix  QueueState = "test_fix"
)

var queueStateValues = []QueueState{QueuePending, QueueInReview, QueueAccepted, QueueRejected, QueueTestFix}

// Values returns every valid QueueState in declaration order.
func (QueueState) Values() []QueueState { return slices.Clone(queueStateValues) }

// Valid reports whether the value is a declared QueueState.
func (v QueueState) Valid() bool { return slices.Contains(queueStateValues, v) }

// ParseQueueState converts s to a QueueState or returns an error listing the allowed values.
func ParseQueueState(s string) (QueueState, error) { return parseEnum(s, queueStateValues) }

// UnmarshalJSON rejects any value that is not a declared QueueState.
func (v *QueueState) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, queueStateValues)
}

// WorkState is qa_work_queue.state.
type WorkState string

// Declared WorkState values.
const (
	WorkStateQueued                WorkState = "queued"
	WorkStateRunning               WorkState = "running"
	WorkStateAwaitingClarification WorkState = "awaiting_clarification"
	WorkStateAwaitingPlanApproval  WorkState = "awaiting_plan_approval"
	WorkStateAwaitingStepsAccept   WorkState = "awaiting_steps_accept"
	WorkStateDone                  WorkState = "done"
	WorkStateKickedBack            WorkState = "kicked-back"
	WorkStateWaitingAuthor         WorkState = "waiting-author"
	WorkStateFailed                WorkState = "failed"
)

var workStateValues = []WorkState{WorkStateQueued, WorkStateRunning, WorkStateAwaitingClarification, WorkStateAwaitingPlanApproval, WorkStateAwaitingStepsAccept, WorkStateDone, WorkStateKickedBack, WorkStateWaitingAuthor, WorkStateFailed}

// Values returns every valid WorkState in declaration order.
func (WorkState) Values() []WorkState { return slices.Clone(workStateValues) }

// Valid reports whether the value is a declared WorkState.
func (v WorkState) Valid() bool { return slices.Contains(workStateValues, v) }

// ParseWorkState converts s to a WorkState or returns an error listing the allowed values.
func ParseWorkState(s string) (WorkState, error) { return parseEnum(s, workStateValues) }

// UnmarshalJSON rejects any value that is not a declared WorkState.
func (v *WorkState) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, workStateValues) }

// SkillDecision is what S05 decides per acceptance criterion about existing tests.
type SkillDecision string

// Declared SkillDecision values.
const (
	DecisionReuse SkillDecision = "reuse"
	DecisionAmend SkillDecision = "amend"
	DecisionNew   SkillDecision = "new"
	DecisionSkip  SkillDecision = "skip"
)

var skillDecisionValues = []SkillDecision{DecisionReuse, DecisionAmend, DecisionNew, DecisionSkip}

// Values returns every valid SkillDecision in declaration order.
func (SkillDecision) Values() []SkillDecision { return slices.Clone(skillDecisionValues) }

// Valid reports whether the value is a declared SkillDecision.
func (v SkillDecision) Valid() bool { return slices.Contains(skillDecisionValues, v) }

// ParseSkillDecision converts s to a SkillDecision or returns an error listing the allowed values.
func ParseSkillDecision(s string) (SkillDecision, error) { return parseEnum(s, skillDecisionValues) }

// UnmarshalJSON rejects any value that is not a declared SkillDecision.
func (v *SkillDecision) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, skillDecisionValues)
}

// TestKind is the applicability vocabulary shared by skills, strategies and plans.
type TestKind string

// Declared TestKind values.
const (
	TestKindUnit          TestKind = "unit"
	TestKindIntegration   TestKind = "integration"
	TestKindApi           TestKind = "api"
	TestKindContract      TestKind = "contract"
	TestKindUi            TestKind = "ui"
	TestKindVisual        TestKind = "visual"
	TestKindA11y          TestKind = "a11y"
	TestKindPerf          TestKind = "perf"
	TestKindSecurity      TestKind = "security"
	TestKindAi            TestKind = "ai"
	TestKindObservability TestKind = "observability"
	TestKindVoice         TestKind = "voice"
	TestKindData          TestKind = "data"
	TestKindCli           TestKind = "cli"
	TestKindCustom        TestKind = "custom"
	TestKindManual        TestKind = "manual"
)

var testKindValues = []TestKind{TestKindUnit, TestKindIntegration, TestKindApi, TestKindContract, TestKindUi, TestKindVisual, TestKindA11y, TestKindPerf, TestKindSecurity, TestKindAi, TestKindObservability, TestKindVoice, TestKindData, TestKindCli, TestKindCustom, TestKindManual}

// Values returns every valid TestKind in declaration order.
func (TestKind) Values() []TestKind { return slices.Clone(testKindValues) }

// Valid reports whether the value is a declared TestKind.
func (v TestKind) Valid() bool { return slices.Contains(testKindValues, v) }

// ParseTestKind converts s to a TestKind or returns an error listing the allowed values.
func ParseTestKind(s string) (TestKind, error) { return parseEnum(s, testKindValues) }

// UnmarshalJSON rejects any value that is not a declared TestKind.
func (v *TestKind) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, testKindValues) }

// Maturity is the lifecycle of a skill.
type Maturity string

// Declared Maturity values.
const (
	MaturityProposed     Maturity = "proposed"
	MaturityExperimental Maturity = "experimental"
	MaturityApproved     Maturity = "approved"
	MaturityDeprecated   Maturity = "deprecated"
)

var maturityValues = []Maturity{MaturityProposed, MaturityExperimental, MaturityApproved, MaturityDeprecated}

// Values returns every valid Maturity in declaration order.
func (Maturity) Values() []Maturity { return slices.Clone(maturityValues) }

// Valid reports whether the value is a declared Maturity.
func (v Maturity) Valid() bool { return slices.Contains(maturityValues, v) }

// ParseMaturity converts s to a Maturity or returns an error listing the allowed values.
func ParseMaturity(s string) (Maturity, error) { return parseEnum(s, maturityValues) }

// UnmarshalJSON rejects any value that is not a declared Maturity.
func (v *Maturity) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, maturityValues) }

// ApprovalKind is what a qa_approvals row asks a human to decide.
type ApprovalKind string

// Declared ApprovalKind values.
const (
	ApprovalKindPlan             ApprovalKind = "plan"
	ApprovalKindSteps            ApprovalKind = "steps"
	ApprovalKindRisk             ApprovalKind = "risk"
	ApprovalKindCostlySkill      ApprovalKind = "costly_skill"
	ApprovalKindStrategyProposal ApprovalKind = "strategy_proposal"
	ApprovalKindMemory           ApprovalKind = "memory"
	ApprovalKindRouteRequest     ApprovalKind = "route_request"
)

var approvalKindValues = []ApprovalKind{ApprovalKindPlan, ApprovalKindSteps, ApprovalKindRisk, ApprovalKindCostlySkill, ApprovalKindStrategyProposal, ApprovalKindMemory, ApprovalKindRouteRequest}

// Values returns every valid ApprovalKind in declaration order.
func (ApprovalKind) Values() []ApprovalKind { return slices.Clone(approvalKindValues) }

// Valid reports whether the value is a declared ApprovalKind.
func (v ApprovalKind) Valid() bool { return slices.Contains(approvalKindValues, v) }

// ParseApprovalKind converts s to a ApprovalKind or returns an error listing the allowed values.
func ParseApprovalKind(s string) (ApprovalKind, error) { return parseEnum(s, approvalKindValues) }

// UnmarshalJSON rejects any value that is not a declared ApprovalKind.
func (v *ApprovalKind) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, approvalKindValues)
}

// ApprovalState is qa_approvals.state.
type ApprovalState string

// Declared ApprovalState values.
const (
	ApprovalPending  ApprovalState = "pending"
	ApprovalApproved ApprovalState = "approved"
	ApprovalRejected ApprovalState = "rejected"
	ApprovalExpired  ApprovalState = "expired"
)

var approvalStateValues = []ApprovalState{ApprovalPending, ApprovalApproved, ApprovalRejected, ApprovalExpired}

// Values returns every valid ApprovalState in declaration order.
func (ApprovalState) Values() []ApprovalState { return slices.Clone(approvalStateValues) }

// Valid reports whether the value is a declared ApprovalState.
func (v ApprovalState) Valid() bool { return slices.Contains(approvalStateValues, v) }

// ParseApprovalState converts s to a ApprovalState or returns an error listing the allowed values.
func ParseApprovalState(s string) (ApprovalState, error) { return parseEnum(s, approvalStateValues) }

// UnmarshalJSON rejects any value that is not a declared ApprovalState.
func (v *ApprovalState) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, approvalStateValues)
}

// TicketSource is where a normalized ticket came from.
type TicketSource string

// Declared TicketSource values.
const (
	TicketSourceJira   TicketSource = "jira"
	TicketSourcePasted TicketSource = "pasted"
	TicketSourceApi    TicketSource = "api"
	TicketSourceFile   TicketSource = "file"
	TicketSourcePr     TicketSource = "pr"
)

var ticketSourceValues = []TicketSource{TicketSourceJira, TicketSourcePasted, TicketSourceApi, TicketSourceFile, TicketSourcePr}

// Values returns every valid TicketSource in declaration order.
func (TicketSource) Values() []TicketSource { return slices.Clone(ticketSourceValues) }

// Valid reports whether the value is a declared TicketSource.
func (v TicketSource) Valid() bool { return slices.Contains(ticketSourceValues, v) }

// ParseTicketSource converts s to a TicketSource or returns an error listing the allowed values.
func ParseTicketSource(s string) (TicketSource, error) { return parseEnum(s, ticketSourceValues) }

// UnmarshalJSON rejects any value that is not a declared TicketSource.
func (v *TicketSource) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, ticketSourceValues)
}

// Trigger is how a run was started.
type Trigger string

// Declared Trigger values.
const (
	TriggerManual   Trigger = "manual"
	TriggerWebhook  Trigger = "webhook"
	TriggerPoll     Trigger = "poll"
	TriggerSchedule Trigger = "schedule"
)

var triggerValues = []Trigger{TriggerManual, TriggerWebhook, TriggerPoll, TriggerSchedule}

// Values returns every valid Trigger in declaration order.
func (Trigger) Values() []Trigger { return slices.Clone(triggerValues) }

// Valid reports whether the value is a declared Trigger.
func (v Trigger) Valid() bool { return slices.Contains(triggerValues, v) }

// ParseTrigger converts s to a Trigger or returns an error listing the allowed values.
func ParseTrigger(s string) (Trigger, error) { return parseEnum(s, triggerValues) }

// UnmarshalJSON rejects any value that is not a declared Trigger.
func (v *Trigger) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, triggerValues) }

// Caller is the surface that started a run.
type Caller string

// Declared Caller values.
const (
	CallerForge  Caller = "forge"
	CallerCli    Caller = "cli"
	CallerServer Caller = "server"
	CallerCi     Caller = "ci"
)

var callerValues = []Caller{CallerForge, CallerCli, CallerServer, CallerCi}

// Values returns every valid Caller in declaration order.
func (Caller) Values() []Caller { return slices.Clone(callerValues) }

// Valid reports whether the value is a declared Caller.
func (v Caller) Valid() bool { return slices.Contains(callerValues, v) }

// ParseCaller converts s to a Caller or returns an error listing the allowed values.
func ParseCaller(s string) (Caller, error) { return parseEnum(s, callerValues) }

// UnmarshalJSON rejects any value that is not a declared Caller.
func (v *Caller) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, callerValues) }

// SandboxKind selects the sandbox that runs skills.
type SandboxKind string

// Declared SandboxKind values.
const (
	SandboxDocker SandboxKind = "docker"
	SandboxK8sJob SandboxKind = "k8s-job"
	SandboxForge  SandboxKind = "forge"
	SandboxHost   SandboxKind = "host"
)

var sandboxKindValues = []SandboxKind{SandboxDocker, SandboxK8sJob, SandboxForge, SandboxHost}

// Values returns every valid SandboxKind in declaration order.
func (SandboxKind) Values() []SandboxKind { return slices.Clone(sandboxKindValues) }

// Valid reports whether the value is a declared SandboxKind.
func (v SandboxKind) Valid() bool { return slices.Contains(sandboxKindValues, v) }

// ParseSandboxKind converts s to a SandboxKind or returns an error listing the allowed values.
func ParseSandboxKind(s string) (SandboxKind, error) { return parseEnum(s, sandboxKindValues) }

// UnmarshalJSON rejects any value that is not a declared SandboxKind.
func (v *SandboxKind) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, sandboxKindValues)
}

// ScmKind is the source-control connector kind of a project.
type ScmKind string

// Declared ScmKind values.
const (
	ScmBitbucket   ScmKind = "bitbucket"
	ScmBitbucketDc ScmKind = "bitbucket_dc"
	ScmGithub      ScmKind = "github"
	ScmGitlab      ScmKind = "gitlab"
	ScmLocalFs     ScmKind = "local_fs"
)

var scmKindValues = []ScmKind{ScmBitbucket, ScmBitbucketDc, ScmGithub, ScmGitlab, ScmLocalFs}

// Values returns every valid ScmKind in declaration order.
func (ScmKind) Values() []ScmKind { return slices.Clone(scmKindValues) }

// Valid reports whether the value is a declared ScmKind.
func (v ScmKind) Valid() bool { return slices.Contains(scmKindValues, v) }

// ParseScmKind converts s to a ScmKind or returns an error listing the allowed values.
func ParseScmKind(s string) (ScmKind, error) { return parseEnum(s, scmKindValues) }

// UnmarshalJSON rejects any value that is not a declared ScmKind.
func (v *ScmKind) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, scmKindValues) }

// TrackerKind is the issue-tracker connector kind of a project.
type TrackerKind string

// Declared TrackerKind values.
const (
	TrackerJiraCloud TrackerKind = "jira_cloud"
	TrackerJiraDc    TrackerKind = "jira_dc"
	TrackerNone      TrackerKind = "none"
)

var trackerKindValues = []TrackerKind{TrackerJiraCloud, TrackerJiraDc, TrackerNone}

// Values returns every valid TrackerKind in declaration order.
func (TrackerKind) Values() []TrackerKind { return slices.Clone(trackerKindValues) }

// Valid reports whether the value is a declared TrackerKind.
func (v TrackerKind) Valid() bool { return slices.Contains(trackerKindValues, v) }

// ParseTrackerKind converts s to a TrackerKind or returns an error listing the allowed values.
func ParseTrackerKind(s string) (TrackerKind, error) { return parseEnum(s, trackerKindValues) }

// UnmarshalJSON rejects any value that is not a declared TrackerKind.
func (v *TrackerKind) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, trackerKindValues)
}

// ConnectorKind is qa_connectors.kind.
type ConnectorKind string

// Declared ConnectorKind values.
const (
	ConnectorJiraCloud   ConnectorKind = "jira_cloud"
	ConnectorJiraDc      ConnectorKind = "jira_dc"
	ConnectorJiraRovoMcp ConnectorKind = "jira_rovo_mcp"
	ConnectorBitbucket   ConnectorKind = "bitbucket"
	ConnectorBitbucketDc ConnectorKind = "bitbucket_dc"
	ConnectorGithub      ConnectorKind = "github"
	ConnectorGitlab      ConnectorKind = "gitlab"
	ConnectorLocalFs     ConnectorKind = "local_fs"
	ConnectorObjectStore ConnectorKind = "object_store"
	ConnectorModelRouter ConnectorKind = "model_router"
	ConnectorOtel        ConnectorKind = "otel"
	ConnectorSlack       ConnectorKind = "slack"
	ConnectorTeams       ConnectorKind = "teams"
)

var connectorKindValues = []ConnectorKind{ConnectorJiraCloud, ConnectorJiraDc, ConnectorJiraRovoMcp, ConnectorBitbucket, ConnectorBitbucketDc, ConnectorGithub, ConnectorGitlab, ConnectorLocalFs, ConnectorObjectStore, ConnectorModelRouter, ConnectorOtel, ConnectorSlack, ConnectorTeams}

// Values returns every valid ConnectorKind in declaration order.
func (ConnectorKind) Values() []ConnectorKind { return slices.Clone(connectorKindValues) }

// Valid reports whether the value is a declared ConnectorKind.
func (v ConnectorKind) Valid() bool { return slices.Contains(connectorKindValues, v) }

// ParseConnectorKind converts s to a ConnectorKind or returns an error listing the allowed values.
func ParseConnectorKind(s string) (ConnectorKind, error) { return parseEnum(s, connectorKindValues) }

// UnmarshalJSON rejects any value that is not a declared ConnectorKind.
func (v *ConnectorKind) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, connectorKindValues)
}

// AcKind classifies an acceptance criterion.
type AcKind string

// Declared AcKind values.
const (
	AcKindHappy    AcKind = "happy"
	AcKindNegative AcKind = "negative"
	AcKindEdge     AcKind = "edge"
	AcKindFlagOn   AcKind = "flag_on"
	AcKindFlagOff  AcKind = "flag_off"
	AcKindNfr      AcKind = "nfr"
)

var acKindValues = []AcKind{AcKindHappy, AcKindNegative, AcKindEdge, AcKindFlagOn, AcKindFlagOff, AcKindNfr}

// Values returns every valid AcKind in declaration order.
func (AcKind) Values() []AcKind { return slices.Clone(acKindValues) }

// Valid reports whether the value is a declared AcKind.
func (v AcKind) Valid() bool { return slices.Contains(acKindValues, v) }

// ParseAcKind converts s to a AcKind or returns an error listing the allowed values.
func ParseAcKind(s string) (AcKind, error) { return parseEnum(s, acKindValues) }

// UnmarshalJSON rejects any value that is not a declared AcKind.
func (v *AcKind) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, acKindValues) }

// Layer says which side of the stack a ticket changes.
type Layer string

// Declared Layer values.
const (
	LayerUi        Layer = "ui"
	LayerBackend   Layer = "backend"
	LayerFullStack Layer = "full_stack"
)

var layerValues = []Layer{LayerUi, LayerBackend, LayerFullStack}

// Values returns every valid Layer in declaration order.
func (Layer) Values() []Layer { return slices.Clone(layerValues) }

// Valid reports whether the value is a declared Layer.
func (v Layer) Valid() bool { return slices.Contains(layerValues, v) }

// ParseLayer converts s to a Layer or returns an error listing the allowed values.
func ParseLayer(s string) (Layer, error) { return parseEnum(s, layerValues) }

// UnmarshalJSON rejects any value that is not a declared Layer.
func (v *Layer) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, layerValues) }

// StepKind says who executes a test step.
type StepKind string

// Declared StepKind values.
const (
	StepKindManual    StepKind = "manual"
	StepKindAutomated StepKind = "automated"
	StepKindEither    StepKind = "either"
)

var stepKindValues = []StepKind{StepKindManual, StepKindAutomated, StepKindEither}

// Values returns every valid StepKind in declaration order.
func (StepKind) Values() []StepKind { return slices.Clone(stepKindValues) }

// Valid reports whether the value is a declared StepKind.
func (v StepKind) Valid() bool { return slices.Contains(stepKindValues, v) }

// ParseStepKind converts s to a StepKind or returns an error listing the allowed values.
func ParseStepKind(s string) (StepKind, error) { return parseEnum(s, stepKindValues) }

// UnmarshalJSON rejects any value that is not a declared StepKind.
func (v *StepKind) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, stepKindValues) }

// StepSetStatus is the review state of a test-step revision.
type StepSetStatus string

// Declared StepSetStatus values.
const (
	StepSetStatusInReview   StepSetStatus = "in_review"
	StepSetStatusAccepted   StepSetStatus = "accepted"
	StepSetStatusSuperseded StepSetStatus = "superseded"
	StepSetStatusRejected   StepSetStatus = "rejected"
)

var stepSetStatusValues = []StepSetStatus{StepSetStatusInReview, StepSetStatusAccepted, StepSetStatusSuperseded, StepSetStatusRejected}

// Values returns every valid StepSetStatus in declaration order.
func (StepSetStatus) Values() []StepSetStatus { return slices.Clone(stepSetStatusValues) }

// Valid reports whether the value is a declared StepSetStatus.
func (v StepSetStatus) Valid() bool { return slices.Contains(stepSetStatusValues, v) }

// ParseStepSetStatus converts s to a StepSetStatus or returns an error listing the allowed values.
func ParseStepSetStatus(s string) (StepSetStatus, error) { return parseEnum(s, stepSetStatusValues) }

// UnmarshalJSON rejects any value that is not a declared StepSetStatus.
func (v *StepSetStatus) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, stepSetStatusValues)
}

// StepSource says who wrote a test-step revision.
type StepSource string

// Declared StepSource values.
const (
	StepSourceAi       StepSource = "ai"
	StepSourceAiRework StepSource = "ai_rework"
	StepSourceHuman    StepSource = "human"
)

var stepSourceValues = []StepSource{StepSourceAi, StepSourceAiRework, StepSourceHuman}

// Values returns every valid StepSource in declaration order.
func (StepSource) Values() []StepSource { return slices.Clone(stepSourceValues) }

// Valid reports whether the value is a declared StepSource.
func (v StepSource) Valid() bool { return slices.Contains(stepSourceValues, v) }

// ParseStepSource converts s to a StepSource or returns an error listing the allowed values.
func ParseStepSource(s string) (StepSource, error) { return parseEnum(s, stepSourceValues) }

// UnmarshalJSON rejects any value that is not a declared StepSource.
func (v *StepSource) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, stepSourceValues)
}

// ClarificationStatus is qa_clarifications.status.
type ClarificationStatus string

// Declared ClarificationStatus values.
const (
	ClarificationStatusOpen     ClarificationStatus = "open"
	ClarificationStatusAnswered ClarificationStatus = "answered"
	ClarificationStatusAssumed  ClarificationStatus = "assumed"
	ClarificationStatusExpired  ClarificationStatus = "expired"
)

var clarificationStatusValues = []ClarificationStatus{ClarificationStatusOpen, ClarificationStatusAnswered, ClarificationStatusAssumed, ClarificationStatusExpired}

// Values returns every valid ClarificationStatus in declaration order.
func (ClarificationStatus) Values() []ClarificationStatus {
	return slices.Clone(clarificationStatusValues)
}

// Valid reports whether the value is a declared ClarificationStatus.
func (v ClarificationStatus) Valid() bool { return slices.Contains(clarificationStatusValues, v) }

// ParseClarificationStatus converts s to a ClarificationStatus or returns an error listing the allowed values.
func ParseClarificationStatus(s string) (ClarificationStatus, error) {
	return parseEnum(s, clarificationStatusValues)
}

// UnmarshalJSON rejects any value that is not a declared ClarificationStatus.
func (v *ClarificationStatus) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, clarificationStatusValues)
}

// DecisionSource says what made a decision.
type DecisionSource string

// Declared DecisionSource values.
const (
	DecisionSourceRule  DecisionSource = "rule"
	DecisionSourceModel DecisionSource = "model"
	DecisionSourceHuman DecisionSource = "human"
)

var decisionSourceValues = []DecisionSource{DecisionSourceRule, DecisionSourceModel, DecisionSourceHuman}

// Values returns every valid DecisionSource in declaration order.
func (DecisionSource) Values() []DecisionSource { return slices.Clone(decisionSourceValues) }

// Valid reports whether the value is a declared DecisionSource.
func (v DecisionSource) Valid() bool { return slices.Contains(decisionSourceValues, v) }

// ParseDecisionSource converts s to a DecisionSource or returns an error listing the allowed values.
func ParseDecisionSource(s string) (DecisionSource, error) { return parseEnum(s, decisionSourceValues) }

// UnmarshalJSON rejects any value that is not a declared DecisionSource.
func (v *DecisionSource) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, decisionSourceValues)
}

// CasePriority orders test cases, P0 first.
type CasePriority string

// Declared CasePriority values.
const (
	CasePriorityP0 CasePriority = "P0"
	CasePriorityP1 CasePriority = "P1"
	CasePriorityP2 CasePriority = "P2"
	CasePriorityP3 CasePriority = "P3"
)

var casePriorityValues = []CasePriority{CasePriorityP0, CasePriorityP1, CasePriorityP2, CasePriorityP3}

// Values returns every valid CasePriority in declaration order.
func (CasePriority) Values() []CasePriority { return slices.Clone(casePriorityValues) }

// Valid reports whether the value is a declared CasePriority.
func (v CasePriority) Valid() bool { return slices.Contains(casePriorityValues, v) }

// ParseCasePriority converts s to a CasePriority or returns an error listing the allowed values.
func ParseCasePriority(s string) (CasePriority, error) { return parseEnum(s, casePriorityValues) }

// UnmarshalJSON rejects any value that is not a declared CasePriority.
func (v *CasePriority) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, casePriorityValues)
}

// TestStatus is the outcome of one executed test or suite.
type TestStatus string

// Declared TestStatus values.
const (
	TestStatusPass    TestStatus = "pass"
	TestStatusFail    TestStatus = "fail"
	TestStatusSkipped TestStatus = "skipped"
	TestStatusError   TestStatus = "error"
)

var testStatusValues = []TestStatus{TestStatusPass, TestStatusFail, TestStatusSkipped, TestStatusError}

// Values returns every valid TestStatus in declaration order.
func (TestStatus) Values() []TestStatus { return slices.Clone(testStatusValues) }

// Valid reports whether the value is a declared TestStatus.
func (v TestStatus) Valid() bool { return slices.Contains(testStatusValues, v) }

// ParseTestStatus converts s to a TestStatus or returns an error listing the allowed values.
func ParseTestStatus(s string) (TestStatus, error) { return parseEnum(s, testStatusValues) }

// UnmarshalJSON rejects any value that is not a declared TestStatus.
func (v *TestStatus) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, testStatusValues)
}

// CostClass is how expensive a skill is to run.
type CostClass string

// Declared CostClass values.
const (
	CostClassLow    CostClass = "low"
	CostClassMedium CostClass = "medium"
	CostClassHigh   CostClass = "high"
)

var costClassValues = []CostClass{CostClassLow, CostClassMedium, CostClassHigh}

// Values returns every valid CostClass in declaration order.
func (CostClass) Values() []CostClass { return slices.Clone(costClassValues) }

// Valid reports whether the value is a declared CostClass.
func (v CostClass) Valid() bool { return slices.Contains(costClassValues, v) }

// ParseCostClass converts s to a CostClass or returns an error listing the allowed values.
func ParseCostClass(s string) (CostClass, error) { return parseEnum(s, costClassValues) }

// UnmarshalJSON rejects any value that is not a declared CostClass.
func (v *CostClass) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, costClassValues) }

// Runner is the execution runner a skill manifest may name.
type Runner string

// Declared Runner values.
const (
	RunnerGotest       Runner = "gotest"
	RunnerVitest       Runner = "vitest"
	RunnerJest         Runner = "jest"
	RunnerPytest       Runner = "pytest"
	RunnerJunit        Runner = "junit"
	RunnerPlaywright   Runner = "playwright"
	RunnerSchemathesis Runner = "schemathesis"
	RunnerSpectral     Runner = "spectral"
	RunnerOasdiff      Runner = "oasdiff"
	RunnerPact         Runner = "pact"
	RunnerK6           Runner = "k6"
	RunnerZap          Runner = "zap"
	RunnerAxe          Runner = "axe"
	RunnerLostpixel    Runner = "lostpixel"
	RunnerPromptfoo    Runner = "promptfoo"
	RunnerTwoway       Runner = "twoway"
	RunnerCli          Runner = "cli"
	RunnerHttp         Runner = "http"
	RunnerCustom       Runner = "custom"
)

var runnerValues = []Runner{RunnerGotest, RunnerVitest, RunnerJest, RunnerPytest, RunnerJunit, RunnerPlaywright, RunnerSchemathesis, RunnerSpectral, RunnerOasdiff, RunnerPact, RunnerK6, RunnerZap, RunnerAxe, RunnerLostpixel, RunnerPromptfoo, RunnerTwoway, RunnerCli, RunnerHttp, RunnerCustom}

// Values returns every valid Runner in declaration order.
func (Runner) Values() []Runner { return slices.Clone(runnerValues) }

// Valid reports whether the value is a declared Runner.
func (v Runner) Valid() bool { return slices.Contains(runnerValues, v) }

// ParseRunner converts s to a Runner or returns an error listing the allowed values.
func ParseRunner(s string) (Runner, error) { return parseEnum(s, runnerValues) }

// UnmarshalJSON rejects any value that is not a declared Runner.
func (v *Runner) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, runnerValues) }

// StrategyStatus is the lifecycle of a strategy.
type StrategyStatus string

// Declared StrategyStatus values.
const (
	StrategyStatusDraft   StrategyStatus = "draft"
	StrategyStatusActive  StrategyStatus = "active"
	StrategyStatusRetired StrategyStatus = "retired"
)

var strategyStatusValues = []StrategyStatus{StrategyStatusDraft, StrategyStatusActive, StrategyStatusRetired}

// Values returns every valid StrategyStatus in declaration order.
func (StrategyStatus) Values() []StrategyStatus { return slices.Clone(strategyStatusValues) }

// Valid reports whether the value is a declared StrategyStatus.
func (v StrategyStatus) Valid() bool { return slices.Contains(strategyStatusValues, v) }

// ParseStrategyStatus converts s to a StrategyStatus or returns an error listing the allowed values.
func ParseStrategyStatus(s string) (StrategyStatus, error) { return parseEnum(s, strategyStatusValues) }

// UnmarshalJSON rejects any value that is not a declared StrategyStatus.
func (v *StrategyStatus) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, strategyStatusValues)
}

// AssetOrigin says how a test asset entered the library.
type AssetOrigin string

// Declared AssetOrigin values.
const (
	AssetOriginRun    AssetOrigin = "run"
	AssetOriginImport AssetOrigin = "import"
	AssetOriginHuman  AssetOrigin = "human"
)

var assetOriginValues = []AssetOrigin{AssetOriginRun, AssetOriginImport, AssetOriginHuman}

// Values returns every valid AssetOrigin in declaration order.
func (AssetOrigin) Values() []AssetOrigin { return slices.Clone(assetOriginValues) }

// Valid reports whether the value is a declared AssetOrigin.
func (v AssetOrigin) Valid() bool { return slices.Contains(assetOriginValues, v) }

// ParseAssetOrigin converts s to a AssetOrigin or returns an error listing the allowed values.
func ParseAssetOrigin(s string) (AssetOrigin, error) { return parseEnum(s, assetOriginValues) }

// UnmarshalJSON rejects any value that is not a declared AssetOrigin.
func (v *AssetOrigin) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, assetOriginValues)
}

// AssetApproval is the library approval state of a test asset.
type AssetApproval string

// Declared AssetApproval values.
const (
	AssetApprovalCandidate AssetApproval = "candidate"
	AssetApprovalApproved  AssetApproval = "approved"
	AssetApprovalRetired   AssetApproval = "retired"
)

var assetApprovalValues = []AssetApproval{AssetApprovalCandidate, AssetApprovalApproved, AssetApprovalRetired}

// Values returns every valid AssetApproval in declaration order.
func (AssetApproval) Values() []AssetApproval { return slices.Clone(assetApprovalValues) }

// Valid reports whether the value is a declared AssetApproval.
func (v AssetApproval) Valid() bool { return slices.Contains(assetApprovalValues, v) }

// ParseAssetApproval converts s to a AssetApproval or returns an error listing the allowed values.
func ParseAssetApproval(s string) (AssetApproval, error) { return parseEnum(s, assetApprovalValues) }

// UnmarshalJSON rejects any value that is not a declared AssetApproval.
func (v *AssetApproval) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, assetApprovalValues)
}

// AssetKind is the type of a registered test asset.
type AssetKind string

// Declared AssetKind values.
const (
	AssetKindTest     AssetKind = "test"
	AssetKindTemplate AssetKind = "template"
	AssetKindWav      AssetKind = "wav"
	AssetKindK6       AssetKind = "k6"
	AssetKindDataset  AssetKind = "dataset"
	AssetKindVerifier AssetKind = "verifier"
	AssetKindScenario AssetKind = "scenario"
)

var assetKindValues = []AssetKind{AssetKindTest, AssetKindTemplate, AssetKindWav, AssetKindK6, AssetKindDataset, AssetKindVerifier, AssetKindScenario}

// Values returns every valid AssetKind in declaration order.
func (AssetKind) Values() []AssetKind { return slices.Clone(assetKindValues) }

// Valid reports whether the value is a declared AssetKind.
func (v AssetKind) Valid() bool { return slices.Contains(assetKindValues, v) }

// ParseAssetKind converts s to a AssetKind or returns an error listing the allowed values.
func ParseAssetKind(s string) (AssetKind, error) { return parseEnum(s, assetKindValues) }

// UnmarshalJSON rejects any value that is not a declared AssetKind.
func (v *AssetKind) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, assetKindValues) }

// MemorySection is a fixed section of a project MEMORY (FORGEQA/spec/MEMORY.md).
type MemorySection string

// Declared MemorySection values.
const (
	MemorySectionPurpose         MemorySection = "purpose"
	MemorySectionServices        MemorySection = "services"
	MemorySectionBuildRun        MemorySection = "build_run"
	MemorySectionTestCommands    MemorySection = "test_commands"
	MemorySectionEnvironments    MemorySection = "environments"
	MemorySectionSeed            MemorySection = "seed"
	MemorySectionDataAndFixtures MemorySection = "data_and_fixtures"
	MemorySectionObserve         MemorySection = "observe"
	MemorySectionAreas           MemorySection = "areas"
	MemorySectionConventions     MemorySection = "conventions"
	MemorySectionKnownFlakes     MemorySection = "known_flakes"
	MemorySectionGlossary        MemorySection = "glossary"
	MemorySectionDecisions       MemorySection = "decisions"
	MemorySectionQaAnswers       MemorySection = "qa_answers"
	MemorySectionVoice           MemorySection = "voice"
	MemorySectionStrategies      MemorySection = "strategies"
	MemorySectionDoNot           MemorySection = "do_not"
)

var memorySectionValues = []MemorySection{MemorySectionPurpose, MemorySectionServices, MemorySectionBuildRun, MemorySectionTestCommands, MemorySectionEnvironments, MemorySectionSeed, MemorySectionDataAndFixtures, MemorySectionObserve, MemorySectionAreas, MemorySectionConventions, MemorySectionKnownFlakes, MemorySectionGlossary, MemorySectionDecisions, MemorySectionQaAnswers, MemorySectionVoice, MemorySectionStrategies, MemorySectionDoNot}

// Values returns every valid MemorySection in declaration order.
func (MemorySection) Values() []MemorySection { return slices.Clone(memorySectionValues) }

// Valid reports whether the value is a declared MemorySection.
func (v MemorySection) Valid() bool { return slices.Contains(memorySectionValues, v) }

// ParseMemorySection converts s to a MemorySection or returns an error listing the allowed values.
func ParseMemorySection(s string) (MemorySection, error) { return parseEnum(s, memorySectionValues) }

// UnmarshalJSON rejects any value that is not a declared MemorySection.
func (v *MemorySection) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, memorySectionValues)
}

// MemoryStatus is the lifecycle of a memory entry.
type MemoryStatus string

// Declared MemoryStatus values.
const (
	MemoryStatusActive   MemoryStatus = "active"
	MemoryStatusProposed MemoryStatus = "proposed"
	MemoryStatusStale    MemoryStatus = "stale"
	MemoryStatusRetired  MemoryStatus = "retired"
)

var memoryStatusValues = []MemoryStatus{MemoryStatusActive, MemoryStatusProposed, MemoryStatusStale, MemoryStatusRetired}

// Values returns every valid MemoryStatus in declaration order.
func (MemoryStatus) Values() []MemoryStatus { return slices.Clone(memoryStatusValues) }

// Valid reports whether the value is a declared MemoryStatus.
func (v MemoryStatus) Valid() bool { return slices.Contains(memoryStatusValues, v) }

// ParseMemoryStatus converts s to a MemoryStatus or returns an error listing the allowed values.
func ParseMemoryStatus(s string) (MemoryStatus, error) { return parseEnum(s, memoryStatusValues) }

// UnmarshalJSON rejects any value that is not a declared MemoryStatus.
func (v *MemoryStatus) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, memoryStatusValues)
}

// MemorySourceKind says where a memory entry came from.
type MemorySourceKind string

// Declared MemorySourceKind values.
const (
	MemorySourceKindHuman         MemorySourceKind = "human"
	MemorySourceKindScout         MemorySourceKind = "scout"
	MemorySourceKindClarification MemorySourceKind = "clarification"
	MemorySourceKindRunLearning   MemorySourceKind = "run_learning"
	MemorySourceKindImport        MemorySourceKind = "import"
	MemorySourceKindOnboarding    MemorySourceKind = "onboarding"
)

var memorySourceKindValues = []MemorySourceKind{MemorySourceKindHuman, MemorySourceKindScout, MemorySourceKindClarification, MemorySourceKindRunLearning, MemorySourceKindImport, MemorySourceKindOnboarding}

// Values returns every valid MemorySourceKind in declaration order.
func (MemorySourceKind) Values() []MemorySourceKind { return slices.Clone(memorySourceKindValues) }

// Valid reports whether the value is a declared MemorySourceKind.
func (v MemorySourceKind) Valid() bool { return slices.Contains(memorySourceKindValues, v) }

// ParseMemorySourceKind converts s to a MemorySourceKind or returns an error listing the allowed values.
func ParseMemorySourceKind(s string) (MemorySourceKind, error) {
	return parseEnum(s, memorySourceKindValues)
}

// UnmarshalJSON rejects any value that is not a declared MemorySourceKind.
func (v *MemorySourceKind) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, memorySourceKindValues)
}

// SyncMode says whether config or memory is mirrored to the repository.
type SyncMode string

// Declared SyncMode values.
const (
	SyncModeStoreOnly SyncMode = "store_only"
	SyncModeRepoFile  SyncMode = "repo_file"
	SyncModeBoth      SyncMode = "both"
)

var syncModeValues = []SyncMode{SyncModeStoreOnly, SyncModeRepoFile, SyncModeBoth}

// Values returns every valid SyncMode in declaration order.
func (SyncMode) Values() []SyncMode { return slices.Clone(syncModeValues) }

// Valid reports whether the value is a declared SyncMode.
func (v SyncMode) Valid() bool { return slices.Contains(syncModeValues, v) }

// ParseSyncMode converts s to a SyncMode or returns an error listing the allowed values.
func ParseSyncMode(s string) (SyncMode, error) { return parseEnum(s, syncModeValues) }

// UnmarshalJSON rejects any value that is not a declared SyncMode.
func (v *SyncMode) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, syncModeValues) }

// ClarificationMode says how unattended runs treat open questions.
type ClarificationMode string

// Declared ClarificationMode values.
const (
	ClarificationModeAsk           ClarificationMode = "ask"
	ClarificationModeAssumeAndFlag ClarificationMode = "assume_and_flag"
)

var clarificationModeValues = []ClarificationMode{ClarificationModeAsk, ClarificationModeAssumeAndFlag}

// Values returns every valid ClarificationMode in declaration order.
func (ClarificationMode) Values() []ClarificationMode { return slices.Clone(clarificationModeValues) }

// Valid reports whether the value is a declared ClarificationMode.
func (v ClarificationMode) Valid() bool { return slices.Contains(clarificationModeValues, v) }

// ParseClarificationMode converts s to a ClarificationMode or returns an error listing the allowed values.
func ParseClarificationMode(s string) (ClarificationMode, error) {
	return parseEnum(s, clarificationModeValues)
}

// UnmarshalJSON rejects any value that is not a declared ClarificationMode.
func (v *ClarificationMode) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, clarificationModeValues)
}

// AuthoringTarget says where S07 hands the authoring ticket.
type AuthoringTarget string

// Declared AuthoringTarget values.
const (
	AuthoringTargetInline       AuthoringTarget = "inline"
	AuthoringTargetJiraSubtasks AuthoringTarget = "jira_subtasks"
)

var authoringTargetValues = []AuthoringTarget{AuthoringTargetInline, AuthoringTargetJiraSubtasks}

// Values returns every valid AuthoringTarget in declaration order.
func (AuthoringTarget) Values() []AuthoringTarget { return slices.Clone(authoringTargetValues) }

// Valid reports whether the value is a declared AuthoringTarget.
func (v AuthoringTarget) Valid() bool { return slices.Contains(authoringTargetValues, v) }

// ParseAuthoringTarget converts s to a AuthoringTarget or returns an error listing the allowed values.
func ParseAuthoringTarget(s string) (AuthoringTarget, error) {
	return parseEnum(s, authoringTargetValues)
}

// UnmarshalJSON rejects any value that is not a declared AuthoringTarget.
func (v *AuthoringTarget) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, authoringTargetValues)
}

// StepsTarget says where accepted test steps are written in the tracker.
type StepsTarget string

// Declared StepsTarget values.
const (
	StepsTargetDescriptionSection StepsTarget = "description_section"
	StepsTargetAttachment         StepsTarget = "attachment"
	StepsTargetComment            StepsTarget = "comment"
	StepsTargetXray               StepsTarget = "xray"
	StepsTargetZephyr             StepsTarget = "zephyr"
)

var stepsTargetValues = []StepsTarget{StepsTargetDescriptionSection, StepsTargetAttachment, StepsTargetComment, StepsTargetXray, StepsTargetZephyr}

// Values returns every valid StepsTarget in declaration order.
func (StepsTarget) Values() []StepsTarget { return slices.Clone(stepsTargetValues) }

// Valid reports whether the value is a declared StepsTarget.
func (v StepsTarget) Valid() bool { return slices.Contains(stepsTargetValues, v) }

// ParseStepsTarget converts s to a StepsTarget or returns an error listing the allowed values.
func ParseStepsTarget(s string) (StepsTarget, error) { return parseEnum(s, stepsTargetValues) }

// UnmarshalJSON rejects any value that is not a declared StepsTarget.
func (v *StepsTarget) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, stepsTargetValues)
}

// ApiBreakingPolicy says what a breaking API change does to the verdict.
type ApiBreakingPolicy string

// Declared ApiBreakingPolicy values.
const (
	ApiBreakingPolicyBlock ApiBreakingPolicy = "block"
	ApiBreakingPolicyRisk  ApiBreakingPolicy = "risk"
)

var apiBreakingPolicyValues = []ApiBreakingPolicy{ApiBreakingPolicyBlock, ApiBreakingPolicyRisk}

// Values returns every valid ApiBreakingPolicy in declaration order.
func (ApiBreakingPolicy) Values() []ApiBreakingPolicy { return slices.Clone(apiBreakingPolicyValues) }

// Valid reports whether the value is a declared ApiBreakingPolicy.
func (v ApiBreakingPolicy) Valid() bool { return slices.Contains(apiBreakingPolicyValues, v) }

// ParseApiBreakingPolicy converts s to a ApiBreakingPolicy or returns an error listing the allowed values.
func ParseApiBreakingPolicy(s string) (ApiBreakingPolicy, error) {
	return parseEnum(s, apiBreakingPolicyValues)
}

// UnmarshalJSON rejects any value that is not a declared ApiBreakingPolicy.
func (v *ApiBreakingPolicy) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, apiBreakingPolicyValues)
}

// GateSeverity says what a failed quality gate does to the verdict.
type GateSeverity string

// Declared GateSeverity values.
const (
	GateSeverityFail GateSeverity = "fail"
	GateSeverityRisk GateSeverity = "risk"
)

var gateSeverityValues = []GateSeverity{GateSeverityFail, GateSeverityRisk}

// Values returns every valid GateSeverity in declaration order.
func (GateSeverity) Values() []GateSeverity { return slices.Clone(gateSeverityValues) }

// Valid reports whether the value is a declared GateSeverity.
func (v GateSeverity) Valid() bool { return slices.Contains(gateSeverityValues, v) }

// ParseGateSeverity converts s to a GateSeverity or returns an error listing the allowed values.
func ParseGateSeverity(s string) (GateSeverity, error) { return parseEnum(s, gateSeverityValues) }

// UnmarshalJSON rejects any value that is not a declared GateSeverity.
func (v *GateSeverity) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, gateSeverityValues)
}

// ReleaseAudience says who a release note is for.
type ReleaseAudience string

// Declared ReleaseAudience values.
const (
	ReleaseAudienceCustomer ReleaseAudience = "customer"
	ReleaseAudienceInternal ReleaseAudience = "internal"
	ReleaseAudienceBoth     ReleaseAudience = "both"
)

var releaseAudienceValues = []ReleaseAudience{ReleaseAudienceCustomer, ReleaseAudienceInternal, ReleaseAudienceBoth}

// Values returns every valid ReleaseAudience in declaration order.
func (ReleaseAudience) Values() []ReleaseAudience { return slices.Clone(releaseAudienceValues) }

// Valid reports whether the value is a declared ReleaseAudience.
func (v ReleaseAudience) Valid() bool { return slices.Contains(releaseAudienceValues, v) }

// ParseReleaseAudience converts s to a ReleaseAudience or returns an error listing the allowed values.
func ParseReleaseAudience(s string) (ReleaseAudience, error) {
	return parseEnum(s, releaseAudienceValues)
}

// UnmarshalJSON rejects any value that is not a declared ReleaseAudience.
func (v *ReleaseAudience) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, releaseAudienceValues)
}

// ReleaseVisibility says whether a release note is announced.
type ReleaseVisibility string

// Declared ReleaseVisibility values.
const (
	ReleaseVisibilityAnnounce ReleaseVisibility = "announce"
	ReleaseVisibilitySilent   ReleaseVisibility = "silent"
)

var releaseVisibilityValues = []ReleaseVisibility{ReleaseVisibilityAnnounce, ReleaseVisibilitySilent}

// Values returns every valid ReleaseVisibility in declaration order.
func (ReleaseVisibility) Values() []ReleaseVisibility { return slices.Clone(releaseVisibilityValues) }

// Valid reports whether the value is a declared ReleaseVisibility.
func (v ReleaseVisibility) Valid() bool { return slices.Contains(releaseVisibilityValues, v) }

// ParseReleaseVisibility converts s to a ReleaseVisibility or returns an error listing the allowed values.
func ParseReleaseVisibility(s string) (ReleaseVisibility, error) {
	return parseEnum(s, releaseVisibilityValues)
}

// UnmarshalJSON rejects any value that is not a declared ReleaseVisibility.
func (v *ReleaseVisibility) UnmarshalJSON(data []byte) error {
	return unmarshalEnum(data, v, releaseVisibilityValues)
}

// IssueType is the tracker issue type of a ticket.
type IssueType string

// Declared IssueType values.
const (
	IssueTypeStory IssueType = "Story"
	IssueTypeBug   IssueType = "Bug"
	IssueTypeTask  IssueType = "Task"
	IssueTypeSpike IssueType = "Spike"
)

var issueTypeValues = []IssueType{IssueTypeStory, IssueTypeBug, IssueTypeTask, IssueTypeSpike}

// Values returns every valid IssueType in declaration order.
func (IssueType) Values() []IssueType { return slices.Clone(issueTypeValues) }

// Valid reports whether the value is a declared IssueType.
func (v IssueType) Valid() bool { return slices.Contains(issueTypeValues, v) }

// ParseIssueType converts s to a IssueType or returns an error listing the allowed values.
func ParseIssueType(s string) (IssueType, error) { return parseEnum(s, issueTypeValues) }

// UnmarshalJSON rejects any value that is not a declared IssueType.
func (v *IssueType) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, issueTypeValues) }

// Priority is the tracker priority of a ticket.
type Priority string

// Declared Priority values.
const (
	PriorityHighest Priority = "Highest"
	PriorityHigh    Priority = "High"
	PriorityMedium  Priority = "Medium"
	PriorityLow     Priority = "Low"
	PriorityLowest  Priority = "Lowest"
)

var priorityValues = []Priority{PriorityHighest, PriorityHigh, PriorityMedium, PriorityLow, PriorityLowest}

// Values returns every valid Priority in declaration order.
func (Priority) Values() []Priority { return slices.Clone(priorityValues) }

// Valid reports whether the value is a declared Priority.
func (v Priority) Valid() bool { return slices.Contains(priorityValues, v) }

// ParsePriority converts s to a Priority or returns an error listing the allowed values.
func ParsePriority(s string) (Priority, error) { return parseEnum(s, priorityValues) }

// UnmarshalJSON rejects any value that is not a declared Priority.
func (v *Priority) UnmarshalJSON(data []byte) error { return unmarshalEnum(data, v, priorityValues) }
