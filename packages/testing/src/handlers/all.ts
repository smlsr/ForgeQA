import type { RequestHandler } from "msw";
import type { MockState } from "../state";
import { approvalsHandlers } from "./approvals";
import { auditHandlers } from "./audit";
import { clarificationsHandlers } from "./clarifications";
import { configHandlers } from "./config";
import { datasetsHandlers } from "./datasets";
import { healthHandlers } from "./health";
import { inventoryHandlers } from "./inventory";
import { libraryHandlers } from "./library";
import { manualHandlers } from "./manual";
import { memoryHandlers } from "./memory";
import { projectsHandlers } from "./projects";
import { repoHandlers } from "./repo";
import { reportsHandlers } from "./reports";
import { runsHandlers } from "./runs";
import { skillsHandlers } from "./skills";
import { stepsHandlers } from "./steps";
import { strategiesHandlers } from "./strategies";
import { tenantsHandlers } from "./tenants";
import { ticketsHandlers } from "./tickets";
import { voiceHandlers } from "./voice";

/** Every handler, one group per resource, all bound to the same state. */
export function createHandlers(state: MockState): RequestHandler[] {
  return [
    ...healthHandlers(state),
    ...projectsHandlers(state),
    ...runsHandlers(state),
    ...ticketsHandlers(state),
    ...stepsHandlers(state),
    ...manualHandlers(state),
    ...approvalsHandlers(state),
    ...clarificationsHandlers(state),
    ...skillsHandlers(state),
    ...strategiesHandlers(state),
    ...memoryHandlers(state),
    ...inventoryHandlers(state),
    ...libraryHandlers(state),
    ...datasetsHandlers(state),
    ...voiceHandlers(state),
    ...repoHandlers(state),
    ...reportsHandlers(state),
    ...auditHandlers(state),
    ...configHandlers(state),
    ...tenantsHandlers(state),
  ];
}
