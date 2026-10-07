package bus

// Event types published on the qa-bus. Each constant equals the topic name and
// the CloudEvents type. The list is the table in
// docs/technical/contracts/BUS_EVENTS.md; TestBus_AC3_TypesMatchBusEventsDoc
// fails when the two differ.
const (
	// TypeRunStarted is published when: POST /v1/runs 202.
	TypeRunStarted = "com.forgeqa.run.started"
	// TypeStageCompleted is published when: each stage end.
	TypeStageCompleted = "com.forgeqa.stage.completed"
	// TypeRunAwaiting is published when: run parks (clarification / plan approval / steps accept / costly skill).
	TypeRunAwaiting = "com.forgeqa.run.awaiting"
	// TypeRunResumed is published when: answer / approval / accept resumes.
	TypeRunResumed = "com.forgeqa.run.resumed"
	// TypeRunFinished is published when: S11 done.
	TypeRunFinished = "com.forgeqa.run.finished"
	// TypeRunKickedBack is published when: S01/S02 fail or FAIL disposition.
	TypeRunKickedBack = "com.forgeqa.run.kicked_back"
	// TypeQueueEnqueued is published when: pass/risk and queue on.
	TypeQueueEnqueued = "com.forgeqa.queue.enqueued"
	// TypeQueueDecided is published when: submit / accept / reject.
	TypeQueueDecided = "com.forgeqa.queue.decided"
	// TypeQueueSlaBreached is published when: sla_due_at passed, state pending.
	TypeQueueSlaBreached = "com.forgeqa.queue.sla_breached"
	// TypeStepsRevised is published when: new TestStepSet revision.
	TypeStepsRevised = "com.forgeqa.steps.revised"
	// TypeStepsAccepted is published when: approver accepts.
	TypeStepsAccepted = "com.forgeqa.steps.accepted"
	// TypeClarificationRequested is published when: S03b/S06 question.
	TypeClarificationRequested = "com.forgeqa.clarification.requested"
	// TypeClarificationAnswered is published when: answer received.
	TypeClarificationAnswered = "com.forgeqa.clarification.answered"
	// TypeApprovalRequested is published when: plan / risk / costly skill / proposal / route request.
	TypeApprovalRequested = "com.forgeqa.approval.requested"
	// TypeApprovalDecided is published when: approve / reject.
	TypeApprovalDecided = "com.forgeqa.approval.decided"
	// TypeMemoryProposed is published when: new proposed entry.
	TypeMemoryProposed = "com.forgeqa.memory.proposed"
	// TypeMemoryConfirmed is published when: human confirm / reject.
	TypeMemoryConfirmed = "com.forgeqa.memory.confirmed"
	// TypeStrategyProposed is published when: proposal created.
	TypeStrategyProposed = "com.forgeqa.strategy.proposed"
	// TypeStrategyDecided is published when: approve / reject.
	TypeStrategyDecided = "com.forgeqa.strategy.decided"
	// TypeAssetRegistered is published when: S08/S11 asset.
	TypeAssetRegistered = "com.forgeqa.asset.registered"
	// TypeAssetApproved is published when: approval / auto-approval / retire.
	TypeAssetApproved = "com.forgeqa.asset.approved"
	// TypeScoutFinished is published when: scout report ready.
	TypeScoutFinished = "com.forgeqa.scout.finished"
	// TypeScoutRequested is published when: POST /v1/scout accepted a scout run.
	TypeScoutRequested = "com.forgeqa.scout.requested"
	// TypeIntakeReceived is published when: Jira/SCM event accepted.
	TypeIntakeReceived = "com.forgeqa.intake.received"
	// TypeRegressionScheduled is published when: cron fires.
	TypeRegressionScheduled = "com.forgeqa.regression.scheduled"
	// TypeLedgerAppended is published when: each model/skill call.
	TypeLedgerAppended = "com.forgeqa.ledger.appended"
	// TypeConfigRevised is published when: config/secret_ref/strategy change.
	TypeConfigRevised = "com.forgeqa.config.revised"
	// TypeSkillChanged is published when: enable/disable/pin/import/deprecate.
	TypeSkillChanged = "com.forgeqa.skill.changed"
)

// TypeSpec describes one event type: who publishes it, who consumes it and
// which data keys every event must (Required) or may (Optional) carry.
type TypeSpec struct {
	// Publishers are the processes that publish the type.
	Publishers []string
	// Subscribers are the processes and roles that consume the type.
	Subscribers []string
	// Required data keys; Publish refuses an event that lacks one.
	Required []string
	// Optional data keys, listed with a trailing ? in BUS_EVENTS.md.
	Optional []string
}

// Catalog maps every event type to its TypeSpec. Publish refuses a type that
// is not a key of this map.
var Catalog = map[string]TypeSpec{
	TypeRunStarted:             {Publishers: []string{"qa-api", "qa-poller", "qa-cli"}, Subscribers: []string{"qa-worker"}, Required: []string{"runId", "projectId", "ticketRef", "pass", "mode", "phase"}, Optional: []string{"fromStage"}},
	TypeStageCompleted:         {Publishers: []string{"qa-worker"}, Subscribers: []string{"qa-api"}, Required: []string{"runId", "stage", "status", "costUsdMicros"}},
	TypeRunAwaiting:            {Publishers: []string{"qa-worker"}, Subscribers: []string{"qa-api", "qa-poller", "notifier"}, Required: []string{"runId", "projectId", "reason"}, Optional: []string{"approvalId", "clarificationId"}},
	TypeRunResumed:             {Publishers: []string{"qa-api"}, Subscribers: []string{"qa-worker"}, Required: []string{"runId", "fromStage", "actor"}},
	TypeRunFinished:            {Publishers: []string{"qa-worker"}, Subscribers: []string{"qa-api", "qa-poller", "notifier", "learner"}, Required: []string{"runId", "overall", "projectId", "ticketRef", "pass"}, Optional: []string{"prRef"}},
	TypeRunKickedBack:          {Publishers: []string{"qa-worker"}, Subscribers: []string{"qa-poller", "notifier"}, Required: []string{"runId", "projectId", "ticketRef", "reason", "missing"}},
	TypeQueueEnqueued:          {Publishers: []string{"qa-worker"}, Subscribers: []string{"qa-api", "notifier"}, Required: []string{"queueId", "runId", "projectId", "overall", "slaDueAt"}},
	TypeQueueDecided:           {Publishers: []string{"qa-api"}, Subscribers: []string{"qa-poller", "learner"}, Required: []string{"queueId", "runId", "state", "overall", "actor"}},
	TypeQueueSlaBreached:       {Publishers: []string{"qa-poller"}, Subscribers: []string{"notifier"}, Required: []string{"queueId", "runId", "projectId"}},
	TypeStepsRevised:           {Publishers: []string{"qa-worker", "qa-api"}, Subscribers: []string{"qa-api", "qa-poller"}, Required: []string{"stepSetId", "runId", "ticketRef", "revision", "source"}},
	TypeStepsAccepted:          {Publishers: []string{"qa-api"}, Subscribers: []string{"qa-poller", "qa-worker"}, Required: []string{"stepSetId", "runId", "ticketRef", "revision", "actor"}},
	TypeClarificationRequested: {Publishers: []string{"qa-worker"}, Subscribers: []string{"qa-api", "qa-poller", "notifier"}, Required: []string{"clarificationId", "runId", "projectId", "ticketRef", "questionCount"}},
	TypeClarificationAnswered:  {Publishers: []string{"qa-api", "qa-poller"}, Subscribers: []string{"qa-worker", "memory"}, Required: []string{"clarificationId", "runId", "n", "actor"}},
	TypeApprovalRequested:      {Publishers: []string{"qa-worker", "qa-api"}, Subscribers: []string{"qa-api", "notifier", "qa-poller"}, Required: []string{"approvalId", "kind", "projectId", "subject"}, Optional: []string{"runId"}},
	TypeApprovalDecided:        {Publishers: []string{"qa-api"}, Subscribers: []string{"qa-worker", "learner"}, Required: []string{"approvalId", "kind", "state", "actor"}},
	TypeMemoryProposed:         {Publishers: []string{"qa-worker"}, Subscribers: []string{"qa-api"}, Required: []string{"projectId", "entryId", "section", "sourceKind"}},
	TypeMemoryConfirmed:        {Publishers: []string{"qa-api"}, Subscribers: []string{"learner"}, Required: []string{"projectId", "entryId", "status", "actor"}},
	TypeStrategyProposed:       {Publishers: []string{"learner"}, Subscribers: []string{"qa-api", "notifier"}, Required: []string{"proposalId", "projectId", "kind"}},
	TypeStrategyDecided:        {Publishers: []string{"qa-api"}, Subscribers: []string{"qa-worker"}, Required: []string{"proposalId", "projectId", "status", "actor"}},
	TypeAssetRegistered:        {Publishers: []string{"qa-worker"}, Subscribers: []string{"qa-api"}, Required: []string{"assetId", "projectId", "skillKey", "approval"}},
	TypeAssetApproved:          {Publishers: []string{"qa-api", "learner"}, Subscribers: []string{"qa-api"}, Required: []string{"assetId", "projectId", "approval", "actor"}},
	TypeScoutFinished:          {Publishers: []string{"qa-worker"}, Subscribers: []string{"qa-api", "notifier"}, Required: []string{"scoutRunId", "projectId", "proposalCount"}},
	TypeScoutRequested:         {Publishers: []string{"qa-api"}, Subscribers: []string{"qa-worker"}, Required: []string{"scoutRunId", "projectId", "actor"}, Optional: []string{"repos", "full"}},
	TypeIntakeReceived:         {Publishers: []string{"qa-api", "qa-poller"}, Subscribers: []string{"qa-api"}, Required: []string{"source", "event", "projectId"}, Optional: []string{"ticketRef", "prRef"}},
	TypeRegressionScheduled:    {Publishers: []string{"qa-poller"}, Subscribers: []string{"qa-worker"}, Required: []string{"planId", "projectId", "runId"}},
	TypeLedgerAppended:         {Publishers: []string{"qa-worker"}, Subscribers: []string{"qa-api"}, Required: []string{"projectId", "runId", "kind", "costUsdMicros"}},
	TypeConfigRevised:          {Publishers: []string{"qa-api"}, Subscribers: []string{"qa-worker", "qa-poller"}, Required: []string{"projectId", "revisionId", "kind", "actor"}},
	TypeSkillChanged:           {Publishers: []string{"qa-api"}, Subscribers: []string{"qa-worker"}, Required: []string{"projectId", "skillKey", "action"}},
}
