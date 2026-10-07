import {
  getLibraryByIdResponse,
  getLibraryByIdVersionsResponse,
  getLibraryResponse,
  postLibraryByIdApproveBody,
  postLibraryByIdApproveResponse,
  postLibrarySearchBody,
  postLibrarySearchResponse,
} from "@forge-qa/contracts/library";
import {
  getVerifiersResponse,
  postVerifiersByIdApproveResponse,
  postVerifiersResponse,
} from "@forge-qa/contracts/verifiers";
import { useQuery } from "@tanstack/react-query";
import type { z } from "zod";
import {
  getQuery,
  type Json,
  type Query,
  type Scope,
  seg,
  useApiMutation,
  useScope,
  withCursor,
} from "./dashboard";

export const libraryKeys = {
  all: (project: string) => [project, "library"] as const,
  list: (project: string, filter: Query = {}) => [project, "library", "list", filter] as const,
  detail: (project: string, id: string) => [project, "library", "detail", id] as const,
  versions: (project: string, id: string, filter: Query = {}) => [project, "library", "versions", id, filter] as const,
  verifiers: (project: string, filter: Query = {}) => [project, "library", "verifiers", filter] as const,
};

const LibraryPage = withCursor(getLibraryResponse);
const LibraryVersionsPage = withCursor(getLibraryByIdVersionsResponse);
const VerifiersPage = withCursor(getVerifiersResponse);

export const libraryQueries = {
  list: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, libraryKeys.list(scope.project, filter), {
      path: "/v1/library",
      schema: LibraryPage,
      query: { ...filter },
    }),
  detail: (scope: Scope, id: string) =>
    getQuery(scope, libraryKeys.detail(scope.project, id), { path: `/v1/library/${seg(id)}`, schema: getLibraryByIdResponse }),
  versions: (scope: Scope, id: string, filter: Query = {}) =>
    getQuery(scope, libraryKeys.versions(scope.project, id, filter), {
      path: `/v1/library/${seg(id)}/versions`,
      schema: LibraryVersionsPage,
      query: { ...filter },
    }),
  verifiers: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, libraryKeys.verifiers(scope.project, filter), {
      path: "/v1/verifiers",
      schema: VerifiersPage,
      query: { ...filter },
    }),
};

/** Test assets. Filters: area, skill, ac. */
export const useLibrary = (filter?: Query) => useQuery(libraryQueries.list(useScope(), filter));
export const useLibraryAsset = (id: string) => useQuery(libraryQueries.detail(useScope(), id));
export const useLibraryVersions = (id: string, filter?: Query) => useQuery(libraryQueries.versions(useScope(), id, filter));
/** Verifiers that judge a test asset. */
export const useVerifiers = (filter?: Query) => useQuery(libraryQueries.verifiers(useScope(), filter));

export const useApproveLibraryAsset = () =>
  useApiMutation({
    method: "POST",
    path: (vars: { id: string; body: z.input<typeof postLibraryByIdApproveBody> }) => `/v1/library/${seg(vars.id)}/approve`,
    body: (vars) => vars.body,
    request: postLibraryByIdApproveBody,
    response: postLibraryByIdApproveResponse,
    invalidate: (project, vars) => [libraryKeys.detail(project, vars.id), libraryKeys.versions(project, vars.id), libraryKeys.list(project)],
  });

/** Search is a read sent as POST: it changes no cache. */
export const useSearchLibrary = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/library/search",
    body: (vars: z.input<typeof postLibrarySearchBody>) => vars,
    request: postLibrarySearchBody,
    response: postLibrarySearchResponse,
    invalidate: () => [],
  });

export const useCreateVerifier = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/verifiers",
    body: (vars: Json) => vars,
    response: postVerifiersResponse,
    idempotent: true,
    invalidate: (project) => [libraryKeys.verifiers(project)],
  });

export const useApproveVerifier = () =>
  useApiMutation({
    method: "POST",
    path: (vars: { id: string }) => `/v1/verifiers/${seg(vars.id)}/approve`,
    response: postVerifiersByIdApproveResponse,
    invalidate: (project) => [libraryKeys.verifiers(project)],
  });
