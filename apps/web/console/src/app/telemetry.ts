import * as telemetry from "@forge-qa/platform/telemetry";
import { httpTelemetry } from "@forge-qa/platform/telemetry";
import type { ConsoleConfig } from "../lib/config";

export function initTelemetry(config: Pick<ConsoleConfig, "otlpUrl">): void {
  telemetry.init({ serviceName: "forge-qa-console", ...(config.otlpUrl === undefined ? {} : { otlpUrl: config.otlpUrl }) });
}

export { httpTelemetry };

/** One span per screen view, named by route template so ids never reach the collector. */
export function trackPageView(routeId: string): void {
  telemetry.pageView(routeId);
}

export function trackProjectSwitched(projectId: string | null): void {
  if (projectId !== null) telemetry.event("console.project.switched", { project_id: projectId });
}

/** Messages are redacted by the telemetry wrapper before they leave the browser. */
export function reportError(error: unknown): void {
  telemetry.error(error);
}
