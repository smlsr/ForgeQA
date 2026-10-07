import type { Seed, SeedProject } from "../seed";
import { seedApprovals, type ApprovalRow } from "./approvals";
import { seedAudit, type AuditRow } from "./audit";
import { seedClarifications, type ClarificationRow } from "./clarifications";
import { seedConfigRevisions, seedConfigs, type ConfigRevisionRow, type ConfigRow } from "./config";
import { seedDatasets, type DatasetRow } from "./datasets";
import { seedInventory, type InventoryRow } from "./inventory";
import { seedLibrary, type LibraryRow } from "./library";
import { seedEvidence, seedManualItems, seedWorkItems, type EvidenceRow, type ManualItemRow, type WorkItemRow } from "./manual";
import { seedMemoryEntries, type MemoryEntryRow } from "./memory";
import { seedProjects, seedTenants, type TenantRow } from "./projects";
import { seedRepoTree, type RepoEntryRow } from "./repo";
import { seedLedger, type LedgerRow } from "./reports";
import { extraRunRows, runFailRow, runPassRow, type RunRow } from "./runs";
import { seedSkills, type SkillRow } from "./skills";
import { seedStepComments, seedStepSets, type StepCommentRow, type StepSetRow } from "./steps";
import { seedProposals, seedSelections, seedStrategies, type ProposalRow, type StrategyRow } from "./strategies";
import { seedTickets, type TicketRow } from "./tickets";
import { seedVoiceRoutes, seedVoiceScenarios, type VoiceScenarioRow } from "./voice";
import type { Row } from "./common";

/** Every collection the handlers read and write. A fresh store is built from the seed on every reset. */
export interface Store {
  tenants: TenantRow[];
  projects: SeedProject[];
  runs: RunRow[];
  tickets: TicketRow[];
  stepSets: StepSetRow[];
  stepComments: StepCommentRow[];
  manualItems: ManualItemRow[];
  evidence: EvidenceRow[];
  workItems: WorkItemRow[];
  approvals: ApprovalRow[];
  clarifications: ClarificationRow[];
  skills: SkillRow[];
  strategies: StrategyRow[];
  proposals: ProposalRow[];
  selections: Row[];
  memoryEntries: MemoryEntryRow[];
  inventory: InventoryRow[];
  library: LibraryRow[];
  datasets: DatasetRow[];
  voiceScenarios: VoiceScenarioRow[];
  voiceRoutes: Row[];
  repoTree: RepoEntryRow[];
  ledger: LedgerRow[];
  audit: AuditRow[];
  configs: ConfigRow[];
  configRevisions: ConfigRevisionRow[];
}

export function createStore(seed: Seed): Store {
  return {
    tenants: seedTenants(seed),
    projects: seedProjects(seed),
    runs: [runPassRow(seed), runFailRow(seed), ...extraRunRows()],
    tickets: seedTickets(),
    stepSets: seedStepSets(),
    stepComments: seedStepComments(),
    manualItems: seedManualItems(),
    evidence: seedEvidence(),
    workItems: seedWorkItems(),
    approvals: seedApprovals(),
    clarifications: seedClarifications(),
    skills: seedSkills(),
    strategies: seedStrategies(),
    proposals: seedProposals(),
    selections: seedSelections(),
    memoryEntries: seedMemoryEntries(),
    inventory: seedInventory(),
    library: seedLibrary(),
    datasets: seedDatasets(),
    voiceScenarios: seedVoiceScenarios(),
    voiceRoutes: seedVoiceRoutes(),
    repoTree: seedRepoTree(),
    ledger: seedLedger(),
    audit: seedAudit(),
    configs: seedConfigs(),
    configRevisions: seedConfigRevisions(),
  };
}
