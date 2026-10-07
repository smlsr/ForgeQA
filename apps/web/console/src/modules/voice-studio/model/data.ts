import { useMemo } from "react";
import type { ZodType, z } from "zod";
import type { Query } from "../../../api/dashboard";
import { useVoiceArtifactSources, useVoiceRoutes, useVoiceScenario, useVoiceScenarios } from "../../../api/voice";
import {
  ArtifactSourcePageSchema,
  RoutePageSchema,
  ScenarioPageSchema,
  ScenarioSchema,
  type ArtifactSource,
  type Scenario,
  type VoiceRoute,
} from "./types";

/** Reads an untyped API answer with a module schema. `undefined` means it did not match. */
export function readAs<S extends ZodType>(schema: S, data: unknown): z.output<S> | undefined {
  if (data === undefined) return undefined;
  const result = schema.safeParse(data);
  return result.success ? result.data : undefined;
}

export function useScenarioList(filter?: Query) {
  const query = useVoiceScenarios(filter);
  const page = useMemo(() => readAs(ScenarioPageSchema, query.data), [query.data]);
  return { query, items: page?.items, nextCursor: page?.nextCursor ?? undefined, malformed: query.data !== undefined && page === undefined };
}

export function useScenarioRecord(id: string) {
  const query = useVoiceScenario(id);
  const scenario: Scenario | undefined = useMemo(() => readAs(ScenarioSchema, query.data), [query.data]);
  return { query, scenario, malformed: query.data !== undefined && scenario === undefined };
}

export function useRouteCatalog() {
  const query = useVoiceRoutes();
  const routes: VoiceRoute[] | undefined = useMemo(() => readAs(RoutePageSchema, query.data)?.items, [query.data]);
  return { query, routes };
}

export function useSourceRegistry() {
  const query = useVoiceArtifactSources();
  const sources: ArtifactSource[] | undefined = useMemo(() => readAs(ArtifactSourcePageSchema, query.data)?.items, [query.data]);
  return { query, sources };
}
