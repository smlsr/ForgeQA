package models

import "gorm.io/gorm/schema"

// MasterTables are the only tables allowed to carry a tenant_id column. Every
// other table reaches its tenant through project_id (or a parent foreign key)
// and the row level security policies of db/migrations/005_rls.sql.
var MasterTables = []string{"qa_tenants", "qa_projects", "qa_audit", "qa_api_keys"}

// All returns a pointer to a zero value of every model, one per table of the
// schema, in the order the migrations create the areas. Tests and tooling range
// over it instead of listing models by hand.
func All() []schema.Tabler {
	return []schema.Tabler{
		&Tenant{},
		&Project{},
		&ProjectMember{},
		&APIKey{},
		&Connector{},
		&SecretRef{},
		&ConfigRevision{},
		&Environment{},
		&ModelRoute{},
		&Schedule{},
		&Notification{},
		&Audit{},
		&Lock{},
		&Skill{},
		&ProjectSkill{},
		&Strategy{},
		&StrategySelection{},
		&StrategyProposal{},
		&CustomVerifier{},
		&SkillSelfTest{},
		&MemoryEntry{},
		&Area{},
		&TestAsset{},
		&TestAssetVersion{},
		&Dataset{},
		&InventoryFile{},
		&InventoryACMap{},
		&RegressionPlan{},
		&RegressionRun{},
		&VoiceScenario{},
		&VoiceRoute{},
		&VoiceArtifactSource{},
		&TicketLocal{},
		&Run{},
		&StageResult{},
		&RunCase{},
		&Verdict{},
		&WorkLedger{},
		&WorkQueueItem{},
		&Artifact{},
		&OutputRender{},
		&PlanApproval{},
		&ScoutRun{},
		&TestStepSet{},
		&StepComment{},
		&CodeBrief{},
		&Clarification{},
		&Approval{},
		&Applicability{},
		&Recording{},
		&Observation{},
		&ManualQueueItem{},
		&ManualReview{},
		&ManualACResult{},
		&ManualEvidence{},
		&WebhookDelivery{},
		&BusDedupe{},
		&ChangelogEntry{},
		&IdempotencyKey{},
		&SecretValue{},
	}
}
