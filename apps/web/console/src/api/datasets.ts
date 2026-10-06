import {
  getDatasetsByIdResponse,
  getDatasetsResponse,
  postDatasetsResponse,
} from "@forge-qa/contracts/datasets";
import { useQuery } from "@tanstack/react-query";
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

export const datasetsKeys = {
  all: (project: string) => [project, "datasets"] as const,
  list: (project: string, filter: Query = {}) => [project, "datasets", "list", filter] as const,
  detail: (project: string, id: string) => [project, "datasets", "detail", id] as const,
};

const DatasetsPage = withCursor(getDatasetsResponse);

/** URL path of the dataset file. The answer is a download, so pages link to it instead of fetching it as JSON. */
export const datasetDownloadPath = (id: string) => `/v1/datasets/${seg(id)}/download`;

export const datasetsQueries = {
  list: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, datasetsKeys.list(scope.project, filter), {
      path: "/v1/datasets",
      schema: DatasetsPage,
      query: { ...filter },
    }),
  detail: (scope: Scope, id: string) =>
    getQuery(scope, datasetsKeys.detail(scope.project, id), { path: `/v1/datasets/${seg(id)}`, schema: getDatasetsByIdResponse }),
};

export const useDatasets = (filter?: Query) => useQuery(datasetsQueries.list(useScope(), filter));
export const useDataset = (id: string) => useQuery(datasetsQueries.detail(useScope(), id));

/** Generates a synthetic dataset from a seed. */
export const useCreateDataset = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/datasets",
    body: (vars: Json) => vars,
    response: postDatasetsResponse,
    idempotent: true,
    invalidate: (project) => [datasetsKeys.list(project)],
  });
