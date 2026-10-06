import { parseRun } from "@forge-qa/contracts/run";
import { http } from "@forge-qa/platform/http";

export const server = [parseRun, http];
