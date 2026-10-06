import {
  getMemoryEntriesResponse,
  getMemoryRenderResponse,
  getMemoryResponse,
  postMemoryEntriesByIdConfirmBody,
  postMemoryEntriesByIdConfirmResponse,
  postMemoryEntriesResponse,
  postMemoryImportResponse,
  postMemoryResponse,
  postMemorySyncBody,
  postMemorySyncResponse,
  putMemoryEntriesByIdResponse,
} from "@forge-qa/contracts/memory";
import { useQuery } from "@tanstack/react-query";
import type { z } from "zod";
import {
  getQuery,
  type Json,
  type Query,
  type Scope,
  seg,
  useApiMutation,
  useDeleteMutation,
  useScope,
  withCursor,
} from "./dashboard";

export const memoryKeys = {
  all: (project: string) => [project, "memory"] as const,
  overview: (project: string) => [project, "memory", "overview"] as const,
  entries: (project: string, filter: Query = {}) => [project, "memory", "entries", filter] as const,
  render: (project: string) => [project, "memory", "render"] as const,
};

const MemoryEntriesPage = withCursor(getMemoryEntriesResponse);

export const memoryQueries = {
  overview: (scope: Scope) =>
    getQuery(scope, memoryKeys.overview(scope.project), { path: "/v1/memory", schema: getMemoryResponse }),
  entries: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, memoryKeys.entries(scope.project, filter), {
      path: "/v1/memory/entries",
      schema: MemoryEntriesPage,
      query: { ...filter },
    }),
  render: (scope: Scope) =>
    getQuery(scope, memoryKeys.render(scope.project), { path: "/v1/memory/render", schema: getMemoryRenderResponse }),
};

/** Project memory: counts and the latest entries. */
export const useMemory = () => useQuery(memoryQueries.overview(useScope()));
export const useMemoryEntries = (filter?: Query) => useQuery(memoryQueries.entries(useScope(), filter));
/** The memory file as the pipeline reads it. */
export const useMemoryRender = () => useQuery(memoryQueries.render(useScope()));

export const useWriteMemory = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/memory",
    body: (vars: Json) => vars,
    response: postMemoryResponse,
    idempotent: true,
    invalidate: (project) => [memoryKeys.all(project)],
  });

export const useCreateMemoryEntry = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/memory/entries",
    body: (vars: Json) => vars,
    response: postMemoryEntriesResponse,
    idempotent: true,
    invalidate: (project) => [memoryKeys.all(project)],
  });

export const useUpdateMemoryEntry = () =>
  useApiMutation({
    method: "PUT",
    path: (vars: { id: string; body: Json }) => `/v1/memory/entries/${seg(vars.id)}`,
    body: (vars) => vars.body,
    response: putMemoryEntriesByIdResponse,
    invalidate: (project) => [memoryKeys.all(project)],
  });

export const useDeleteMemoryEntry = () =>
  useDeleteMutation({
    path: (vars: { id: string }) => `/v1/memory/entries/${seg(vars.id)}`,
    invalidate: (project) => [memoryKeys.all(project)],
  });

export const useConfirmMemoryEntry = () =>
  useApiMutation({
    method: "POST",
    path: (vars: { id: string; body: z.input<typeof postMemoryEntriesByIdConfirmBody> }) => `/v1/memory/entries/${seg(vars.id)}/confirm`,
    body: (vars) => vars.body,
    request: postMemoryEntriesByIdConfirmBody,
    response: postMemoryEntriesByIdConfirmResponse,
    invalidate: (project) => [memoryKeys.all(project)],
  });

export const useImportMemory = () =>
  useApiMutation<void, typeof postMemoryImportResponse>({
    method: "POST",
    path: () => "/v1/memory/import",
    response: postMemoryImportResponse,
    idempotent: true,
    invalidate: (project) => [memoryKeys.all(project)],
  });

export const useSyncMemory = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/memory/sync",
    body: (vars: z.input<typeof postMemorySyncBody>) => vars,
    request: postMemorySyncBody,
    response: postMemorySyncResponse,
    idempotent: true,
    invalidate: (project) => [memoryKeys.all(project)],
  });
