import type { Scenario, ScenarioStatus, VoiceRoute } from "./types";

export function primaryLanguage(tag: string): string {
  return (tag.split(/[-_]/)[0] ?? "").toLowerCase();
}

export interface RouteNeeds {
  features: string[];
  languages: string[];
}

/** Features a route must offer and the language subtags it must speak for a scenario with these languages. */
export function routeNeeds(languages: { caller?: string | undefined; agent?: string | undefined } | undefined, tickedFeatures: readonly string[] = []): RouteNeeds {
  const caller = languages?.caller ? primaryLanguage(languages.caller) : "";
  const agent = languages?.agent ? primaryLanguage(languages.agent) : "";
  const features = new Set(tickedFeatures);
  if (caller !== "" && agent !== "" && caller !== agent) features.add("translation");
  const spoken = new Set([caller, agent].filter((tag) => tag !== ""));
  return { features: [...features], languages: [...spoken] };
}

/** A route that lists no languages does not restrict them, so only its features are checked. */
export function routeProvides(route: VoiceRoute, needs: RouteNeeds): boolean {
  const spoken = route.languages.map(primaryLanguage);
  return needs.features.every((feature) => route.features.includes(feature)) && (spoken.length === 0 || needs.languages.every((language) => spoken.includes(language)));
}

export interface RouteFilter {
  feature?: string | undefined;
  language?: string | undefined;
}

/** The route picker's filters: a route stays when it offers the feature and speaks the language. */
export function filterRoutes(routes: readonly VoiceRoute[], filter: RouteFilter): VoiceRoute[] {
  return routes.filter(
    (route) =>
      (filter.feature === undefined || filter.feature === "" || route.features.includes(filter.feature)) &&
      (filter.language === undefined || filter.language === "" || route.languages.map(primaryLanguage).includes(primaryLanguage(filter.language))),
  );
}

export function featureOptions(routes: readonly VoiceRoute[]): string[] {
  return [...new Set(routes.flatMap((route) => route.features))].sort();
}

export function languageOptions(routes: readonly VoiceRoute[]): string[] {
  return [...new Set(routes.flatMap((route) => route.languages.map(primaryLanguage)))].filter((tag) => tag !== "").sort();
}

/** True when the selected route does not provide what the scenario needs. */
export function needsRoute(routes: readonly VoiceRoute[], dest: string, needs: RouteNeeds): boolean {
  const selected = routes.find((route) => route.dest === dest);
  return selected === undefined || !routeProvides(selected, needs);
}

/** The stored status, or `needs_route` when the scenario's route cannot serve it. */
export function effectiveStatus(scenario: Pick<Scenario, "status" | "route" | "timeline">, routes: readonly VoiceRoute[] | undefined, ticked: readonly string[] = []): ScenarioStatus {
  const stored = scenario.status as ScenarioStatus;
  if (routes === undefined || stored === "promoted") return stored;
  const needs = routeNeeds(scenario.timeline.languages, ticked);
  return needsRoute(routes, scenario.route, needs) ? "needs_route" : stored;
}

export function costLabel(route: Pick<VoiceRoute, "costClass"> | undefined): string {
  return route === undefined ? "" : route.costClass;
}

/** `needs_route` request body defaults: the dest is the scenario name as a route user. */
export function suggestDest(name: string): string {
  const slug = name.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "");
  return slug === "" ? "new-route" : slug;
}
