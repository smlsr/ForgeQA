import {
  getInventoryResponse,
  postInventoryRebuildResponse,
  putInventoryByFileIdAcmapBody,
  putInventoryByFileIdAcmapResponse,
} from "@forge-qa/contracts/inventory";
import { useQuery } from "@tanstack/react-query";
import type { z } from "zod";
import {
  getQuery,
  type Query,
  type Scope,
  seg,
  useApiMutation,
  useScope,
  withCursor,
} from "./dashboard";

export const inventoryKeys = {
  all: (project: string) => [project, "inventory"] as const,
  list: (project: string, filter: Query = {}) => [project, "inventory", "list", filter] as const,
};

const InventoryPage = withCursor(getInventoryResponse);

export const inventoryQueries = {
  list: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, inventoryKeys.list(scope.project, filter), {
      path: "/v1/inventory",
      schema: InventoryPage,
      query: { ...filter },
    }),
};

/** Test files found in the repository, with their AC mapping. */
export const useInventory = (filter?: Query) => useQuery(inventoryQueries.list(useScope(), filter));

/** Scans the repository again. */
export const useRebuildInventory = () =>
  useApiMutation<void, typeof postInventoryRebuildResponse>({
    method: "POST",
    path: () => "/v1/inventory/rebuild",
    response: postInventoryRebuildResponse,
    idempotent: true,
    invalidate: (project) => [inventoryKeys.all(project)],
  });

export const useSaveAcMap = () =>
  useApiMutation({
    method: "PUT",
    path: (vars: { fileId: string; body: z.input<typeof putInventoryByFileIdAcmapBody> }) => `/v1/inventory/${seg(vars.fileId)}/acmap`,
    body: (vars) => vars.body,
    request: putInventoryByFileIdAcmapBody,
    response: putInventoryByFileIdAcmapResponse,
    invalidate: (project) => [inventoryKeys.list(project)],
  });
